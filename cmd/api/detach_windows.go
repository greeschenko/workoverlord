//go:build windows

package main

import (
	"os/exec"
	"syscall"
)

// detachBrowser gives rundll32 its own process group so a Ctrl+C in the
// server console is not delivered to the browser it launches.
func detachBrowser(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
