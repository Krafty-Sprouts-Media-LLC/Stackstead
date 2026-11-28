// Closing a command's connection lets the command end first: Close ends the
// input, waits for the output to finish and only then closes the attach.
// Closing it earlier is what made dockerd log "exec attach failed: broken
// pipe" at every measurement of the build cache (#889).
package docker

import (
	"io"
	"sync"
	"testing"
	"time"
)

func TestExecConnCloseWaitsForTheCommandToEnd(t *testing.T) {
	var mu sync.Mutex
	var order []string
	note := func(s string) { mu.Lock(); order = append(order, s); mu.Unlock() }
	ended := make(chan struct{})
	pr, _ := io.Pipe()
	c := &execConn{
		out:        pr,
		close:      func() { note("attach closed") },
		closeWrite: func() error { note("input closed"); return nil },
		ended:      ended,
	}
	go func() {
		time.Sleep(50 * time.Millisecond)
		note("command ended")
		close(ended)
	}()
	_ = c.Close()
	mu.Lock()
	defer mu.Unlock()
	want := []string{"input closed", "command ended", "attach closed"}
	if len(order) != len(want) {
		t.Fatalf("order = %v, want %v", order, want)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order = %v, want %v", order, want)
		}
	}
}
