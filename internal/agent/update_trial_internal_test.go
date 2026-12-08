package agent

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func trialBin(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "stackstead-agent")
	_ = os.WriteFile(bin, []byte("new helper"), 0o755)
	_ = os.WriteFile(bin+".previous", []byte("old helper"), 0o755)
	return bin
}

// TestWatchTrialWaitsOutAHold: a version on trial held from going back
// goes back once the hold ends, and stays if it connects first (review of
// #1598).
func TestWatchTrialWaitsOutAHold(t *testing.T) {
	logf := func(string, ...any) {}
	var held atomic.Bool
	held.Store(true)
	bin := trialBin(t)
	u := Updater{BinPath: bin, Held: func() string {
		if held.Load() {
			return "held"
		}
		return ""
	}}
	done := make(chan bool, 1)
	go func() { done <- u.watchTrial(context.Background(), nil, time.Millisecond, time.Millisecond, logf) }()
	time.Sleep(30 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("the trial ended while held")
	default:
	}
	held.Store(false)
	select {
	case restart := <-done:
		if !restart {
			t.Fatal("no restart after going back")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the trial never went back once the hold ended")
	}
	if b, _ := os.ReadFile(bin); string(b) != "old helper" {
		t.Fatalf("helper = %q", b)
	}

	// Held, then it connects: it stays, and its trial is over.
	bin = trialBin(t)
	u.BinPath = bin
	held.Store(true)
	connected := make(chan struct{}, 1)
	go func() {
		done <- u.watchTrial(context.Background(), connected, time.Millisecond, time.Millisecond, logf)
	}()
	time.Sleep(30 * time.Millisecond)
	connected <- struct{}{}
	select {
	case restart := <-done:
		if restart {
			t.Fatal("restarted after connecting")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("connecting did not end the trial")
	}
	if u.OnTrial() {
		t.Fatal("still on trial after connecting")
	}
	if b, _ := os.ReadFile(bin); string(b) != "new helper" {
		t.Fatalf("helper = %q", b)
	}
}
