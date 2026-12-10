//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import (
	"strings"
	"testing"
)

func TestBrowserLaunchIsDetached(t *testing.T) {
	cmd := browserCommand("http://127.0.0.1:8080")
	detachBrowser(cmd)
	if cmd.SysProcAttr == nil || !cmd.SysProcAttr.Setsid {
		t.Fatalf("browser launcher must start in its own session: %+v", cmd.SysProcAttr)
	}
	if !strings.Contains(strings.Join(cmd.Args, " "), "http://127.0.0.1:8080") {
		t.Fatalf("browser command must carry the URL: %v", cmd.Args)
	}
}
