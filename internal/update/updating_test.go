package update

// Updating (#1778): what any member is told about the control server. A
// switch the root one-shot took is updating only while it may still
// restart this server; one refused, or failed, is not, however long ago.

import (
	"testing"
	"time"
)

func TestUpdatingEndsWithTheSwitchWait(t *testing.T) {
	s := &Starter{}
	if s.Updating() {
		t.Fatal("idle reads updating")
	}
	s.running = true
	if !s.Updating() {
		t.Fatal("a start under way reads idle")
	}
	s.running = false
	s.progress = Progress{Version: "v2", Step: "updating"}
	s.switchedAt = time.Now()
	if !s.Updating() {
		t.Fatal("a fresh switch reads idle")
	}
	s.switchedAt = time.Now().Add(-switchWait - time.Minute)
	if s.Updating() {
		t.Fatal("a switch that never restarted this server reads updating forever")
	}
	s.switchedAt = time.Now()
	s.progress.Error = "refused"
	if s.Updating() {
		t.Fatal("a failed switch reads updating")
	}
}
