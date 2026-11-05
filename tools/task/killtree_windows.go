// Stopping a process with its children on Windows (npm starts node, which a
// plain Kill would leave running).
package main

import (
	"os/exec"
	"strconv"
)

// prepare is a no-op on Windows: taskkill /T finds the children itself.
func prepare(*exec.Cmd) {}

// killTree stops c and every process it started.
func killTree(c *exec.Cmd) {
	if c.Process == nil {
		return
	}
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(c.Process.Pid)).Run()
}
