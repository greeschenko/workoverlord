//go:build windows

package main

import (
	"syscall"
	"testing"
)

func TestBrowserLaunchIsDetached(t *testing.T) {
	cmd := browserCommand("http://127.0.0.1:8080")
	detachBrowser(cmd)
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.CreationFlags&syscall.CREATE_NEW_PROCESS_GROUP == 0 {
		t.Fatalf("browser launcher must get its own process group: %+v", cmd.SysProcAttr)
	}
}
