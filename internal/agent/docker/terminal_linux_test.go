package docker

import (
	"errors"
	"os"
	"os/exec"
	"testing"
	"time"
)

// #584: a shell whose fd 0 is a pipe is not read as a terminal, and the
// check does not wait on it.
func TestTtyEchoRefusesAPipe(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = w.Close() }()
	cmd := exec.Command("sleep", "5")
	cmd.Stdin = r
	if err := cmd.Start(); err != nil {
		t.Skip("no sleep here")
	}
	_ = r.Close()
	defer func() { _ = cmd.Process.Kill(); _ = cmd.Wait() }()
	done := make(chan error, 1)
	go func() { _, err := ttyEcho(cmd.Process.Pid); done <- err }()
	select {
	case err := <-done:
		if !errors.Is(err, errNotPty) {
			t.Fatalf("err = %v, want errNotPty", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("the echo check waited on a pipe")
	}
}
