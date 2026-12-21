// Command api runs the WorkOverlord HTTP API and serves the embedded web
// client as one binary, deployable locally, in Docker, or on a VPS.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strings"
	"syscall"
	"time"

	"workoverlord/config"
	"workoverlord/internal/application"
	httpapi "workoverlord/internal/delivery/http"
	mcpapi "workoverlord/internal/delivery/mcp"
	"workoverlord/internal/domain"
	"workoverlord/internal/linkpreview"
	"workoverlord/internal/opencode"
	"workoverlord/internal/repository"
	"workoverlord/internal/storage/disk"
	"workoverlord/internal/storage/sqlite"
)

// version is injected at build time with
// -ldflags "-X main.version=v1.2.3"; plain go build/test keeps "dev".
var version = "dev"

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func versionText() string {
	if v := strings.TrimSpace(version); v != "" {
		return "workoverlord " + v
	}
	return "workoverlord dev"
}

func main() {
	noOpen := flag.Bool("no-open", false, "do not open the browser on start")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Println(versionText())
		return
	}

	cfg := config.Load()
	url := browserURL(cfg.Addr)

	// Bind explicitly so a second launch can detect the already-running
	// instance: in that case just open the browser and exit successfully.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		if isAddressInUse(err) && healthy(url) {
			log.Printf("workoverlord is already running at %s", url)
			if !*noOpen {
				openBrowser(url)
			}
			return
		}
		log.Fatalf("listen %s: %v", cfg.Addr, err)
	}

	store, err := sqlite.Open(cfg.DBPath)
	if err != nil {
		log.Fatalf("storage: %v", err)
	}
	defer store.Close()
	log.Printf("storage: sqlite at %s", cfg.DBPath)

	blobs := disk.New(cfg.BlobDir)
	defer blobs.Close()
	log.Printf("blobs: disk dir %s", cfg.BlobDir)

	var previewer repository.LinkPreviewer
	switch cfg.LinkPreview {
	case "off", "none":
		log.Printf("link previews: disabled")
	case "stub":
		previewer = linkpreview.Stub{}
		log.Printf("link previews: stub")
	default:
		previewer = linkpreview.New()
		log.Printf("link previews: enabled (SSRF-safe fetcher)")
	}

	agentTier := domain.AITier(cfg.MCPTier)
	if !agentTier.Valid() {
		log.Printf("mcp: invalid MCP_TIER %q — using cloud (public-only)", cfg.MCPTier)
		agentTier = domain.AITierCloud
	}
	hub := application.NewChangeHub()
	mcpDisabled := cfg.MCPDisabled
	if !mcpDisabled && cfg.MCPToken == "" && !isLoopbackAddr(cfg.Addr) {
		mcpDisabled = true
		log.Printf("mcp: disabled (non-loopback ADDR requires MCP_TOKEN)")
	}
	chatMgr := opencode.NewManager(opencode.Config{
		Bin:       cfg.OpenCodeBin,
		Workspace: cfg.ChatDir,
		MCPURL:    browserURL(cfg.Addr) + "/mcp",
		MCPToken:  cfg.MCPToken,
		Disabled:  cfg.ChatDisabled || mcpDisabled,
	})
	defer chatMgr.Stop()
	if mcpDisabled {
		log.Printf("chat: disabled (MCP is disabled)")
	} else if cfg.ChatDisabled {
		log.Printf("chat: disabled by CHAT_DISABLED")
	} else {
		log.Printf("chat: OpenCode backend configured (workspace %s)", cfg.ChatDir)
	}
	backupInterval := time.Duration(cfg.BackupIntervalHours) * time.Hour
	svc := application.New(application.WithChangeNotifications(store, hub), blobs,
		application.WithMaxUploadBytes(cfg.MaxUploadBytes),
		application.WithAttachmentPurgeGrace(time.Duration(cfg.AttachmentPurgeGraceDays)*24*time.Hour),
		application.WithLinkPreviewer(previewer),
		application.WithAgentTier(agentTier),
		application.WithAgentWrite(cfg.MCPWrite),
		application.WithChatBackend(chatMgr),
		application.WithAutoBackups(cfg.BackupDir, backupInterval, cfg.BackupKeep))
	var stopAutoBackups func()
	if backupInterval > 0 {
		stop, err := svc.Backup.StartAutoBackups(context.Background(), log.Printf)
		if err != nil {
			log.Printf("backups: automatic disabled (%v)", err)
		} else {
			stopAutoBackups = stop
			log.Printf("backups: automatic every %dh into %s (keep=%d)",
				cfg.BackupIntervalHours, cfg.BackupDir, cfg.BackupKeep)
		}
	} else {
		log.Printf("backups: automatic disabled (BACKUP_INTERVAL_HOURS=0)")
	}
	if stopAutoBackups != nil {
		defer stopAutoBackups()
	}

	var mcpHandler http.Handler
	if mcpDisabled {
		mcpHandler = mcpapi.NewHandler(svc.Agent, mcpapi.Config{Disabled: true})
		log.Printf("mcp: disabled")
	} else {
		mcpHandler = mcpapi.NewHandler(svc.Agent, mcpapi.Config{Token: cfg.MCPToken})
		mode := "loopback-only"
		if cfg.MCPToken != "" {
			mode = "bearer-token"
		}
		log.Printf("mcp: enabled at /mcp (%s, tier=%s, writes=%v)", mode, agentTier, cfg.MCPWrite)
	}
	srv := &http.Server{
		Handler:           httpapi.NewHandler(svc, httpapi.WithMCP(mcpHandler), httpapi.WithEventHub(hub)),
		ReadHeaderTimeout: 5 * time.Second,
	}
	srv.RegisterOnShutdown(hub.Close)

	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("serve: %v", err)
		}
	}()
	log.Printf("workoverlord listening on %s (%s)", cfg.Addr, url)
	if !*noOpen {
		openBrowser(url)
	}

	// Graceful shutdown on SIGINT/SIGTERM (Docker stop, Ctrl+C, systemd).
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop
	log.Printf("shutting down…")
	if stopAutoBackups != nil {
		stopAutoBackups()
	}
	// Stop the managed OpenCode child first: it may hold an MCP connection
	// open to this server, which would otherwise delay Shutdown until timeout.
	chatMgr.Stop()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("shutdown: %v", err)
	}
}

// browserURL turns a listen address into a URL a local browser can open.
func browserURL(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "http://" + addr
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, port)
}

func isAddressInUse(err error) bool {
	if errors.Is(err, syscall.EADDRINUSE) {
		return true
	}
	return strings.Contains(strings.ToLower(err.Error()), "address already in use")
}

// healthy reports whether the address already serves our health endpoint.
func healthy(url string) bool {
	client := &http.Client{Timeout: 700 * time.Millisecond}
	resp, err := client.Get(url + "/healthz")
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}

// browserCommand builds the OS-specific command that opens url.
func browserCommand(url string) *exec.Cmd {
	switch runtime.GOOS {
	case "darwin":
		return exec.Command("open", url)
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		return exec.Command("xdg-open", url)
	}
}

// openBrowser launches the default browser; on failure it logs the URL so the
// user can open it manually (headless servers, minimal containers). The
// launcher is detached from the server's process group, so Ctrl+C stops the
// server but leaves the browser open.
func openBrowser(url string) {
	cmd := browserCommand(url)
	detachBrowser(cmd)
	if err := cmd.Start(); err != nil {
		log.Printf("open %s in your browser (could not launch one: %v)", url, err)
		return
	}
	go func() { _ = cmd.Wait() }()
}
