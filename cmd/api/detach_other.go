//go:build !linux && !darwin && !freebsd && !netbsd && !openbsd && !dragonfly && !windows

package main

import "os/exec"

// detachBrowser is a no-op on platforms where the launcher already runs
// independently (or where SysProcAttr has no session/process-group controls).
func detachBrowser(_ *exec.Cmd) {}
