//go:build !windows

// Stopping a process with its children on Linux and macOS: each command gets
// its own process group, and the whole group is signalled.
package main

import (
	"os/exec"
	"syscall"
)

// prepare puts c in a new process group, so killTree can reach its children.
func prepare(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// killTree stops c and every process in its group.
func killTree(c *exec.Cmd) {
	if c.Process == nil {
		return
	}
	_ = syscall.Kill(-c.Process.Pid, syscall.SIGTERM)
}
