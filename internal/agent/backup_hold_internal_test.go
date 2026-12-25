package agent

import (
	"testing"
	"time"
)

// #2234: a new version waits for a running backup, and not for ever.
func TestBackupHoldsAnUpdateForAWhile(t *testing.T) {
	r, err := NewReconciler(nil, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	hold := r.BackupHold(func() time.Time { return now })
	if hold() != "" {
		t.Fatal("held with nothing running")
	}
	r.backupSlot <- struct{}{}
	if hold() == "" {
		t.Fatal("not held while a backup runs")
	}
	now = now.Add(backupHoldMost - time.Minute)
	if hold() == "" {
		t.Fatal("let go too soon")
	}
	now = now.Add(time.Minute)
	if why := hold(); why != "" {
		t.Fatalf("held for ever: %s", why)
	}
	<-r.backupSlot
	if hold() != "" {
		t.Fatal("held after it ended")
	}
	r.backupSlot <- struct{}{}
	if hold() == "" {
		t.Fatal("the next backup does not count from its own start")
	}
}
