//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package main

import (
	"os/exec"
	"syscall"
)

// detachBrowser puts the browser launcher in its own session. Without this,
// Ctrl+C sent to the foreground process group (make run -> workoverlord ->
// xdg-open -> fresh browser) also terminates the freshly opened browser.
func detachBrowser(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
