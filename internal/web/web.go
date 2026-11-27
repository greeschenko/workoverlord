// Package web serves the compiled single-page client. The production build
// embeds client/dist into the Go binary, so one executable is the whole
// application; HandlerFS exists so the serving rules are testable without a
// build.
package web

import (
	"bytes"
	"embed"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"time"
)

//go:embed all:dist
var embedded embed.FS

// Handler serves the embedded client. The `dist` directory always contains at
// least a committed .keep file, so a fresh clone compiles; when the real build
// is missing the handler answers 503 with a build hint.
func Handler() http.Handler {
	sub, err := fs.Sub(embedded, "dist")
	if err != nil {
		panic("web: embedded dist missing: " + err.Error())
	}
	return HandlerFS(sub)
}

// HandlerFS serves an SPA from fsys (rooted at the dist directory).
func HandlerFS(fsys fs.FS) http.Handler {
	return &spaHandler{fsys: fsys}
}

type spaHandler struct {
	fsys fs.FS
}

func (h *spaHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		http.NotFound(w, r)
		return
	}

	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if name == "" || strings.HasSuffix(r.URL.Path, "/") {
		name = path.Join(name, "index.html")
	}

	data, err := fs.ReadFile(h.fsys, name)
	if err != nil || name == ".keep" {
		// Unknown client route (or the placeholder file): serve the shell.
		data, err = fs.ReadFile(h.fsys, "index.html")
		if err != nil {
			http.Error(w, "client not built: run make build", http.StatusServiceUnavailable)
			return
		}
		name = "index.html"
	}

	w.Header().Set("Content-Type", contentType(name, data))
	if name == "index.html" {
		w.Header().Set("Cache-Control", "no-cache")
	} else if strings.HasPrefix(name, "assets/") {
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

func contentType(name string, data []byte) string {
	if ct := mime.TypeByExtension(path.Ext(name)); ct != "" {
		return ct
	}
	return http.DetectContentType(data)
}
