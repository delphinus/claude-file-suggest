//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// refreshDetached starts a process rebuilding the cache, detached, and
// returns without waiting. It runs in a new session, so it survives Claude
// Code stopping this process. Its standard streams are not connected, so
// that Claude Code does not wait for the end of the output.
func refreshDetached(cwd string) {
	self, err := os.Executable()
	if err != nil {
		return
	}
	c := exec.Command(self, "--refresh", cwd)
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if c.Start() == nil {
		_ = c.Process.Release()
	}
}
