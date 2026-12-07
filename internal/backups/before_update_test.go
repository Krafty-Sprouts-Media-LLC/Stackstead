// #96 (review of #1489): a MariaDB or MySQL database's update waits for its
// normal backup, through every storage of its policy; a backup already
// running is waited for first, then one of its own is taken; a failed one
// says why; with no policy there is none to take.
package backups_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

func TestBackupBeforeUpdate(t *testing.T) {
	backups.SetUpdatePoll(10 * time.Millisecond)
	t.Cleanup(func() { backups.SetUpdatePoll(2 * time.Second) })
	x := newSched(t)
	x.secondStorage(t, "second-bucket")
	x.f.online[x.server] = false // nothing runs: the runs end as the test says
	ctx := context.Background()

	// openRuns waits for n runs of the update's own, queued.
	openRuns := func(n int) []backups.Run {
		t.Helper()
		var out []backups.Run
		for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			out = out[:0]
			for _, r := range x.runs(t, x.app) {
				if r.Trigger == backups.TriggerUpdate && r.Status == backups.RunQueued {
					out = append(out, r)
				}
			}
			if len(out) == n {
				return out
			}
		}
		t.Fatalf("%d update runs queued, want %d", len(out), n)
		return nil
	}
	start := func() <-chan error {
		done := make(chan error, 1)
		go func() { done <- x.d.BackupBeforeUpdate(ctx, x.ws, x.app) }()
		return done
	}
	waiting := func(done <-chan error) {
		t.Helper()
		select {
		case err := <-done:
			t.Fatalf("returned before its backups ended: %v", err)
		case <-time.After(100 * time.Millisecond):
		}
	}

	// A Back up now still running: waited for, then the update's own.
	if _, err := x.exec(t, developer, "backup.run", map[string]any{"serviceId": x.app}); err != nil {
		t.Fatal(err)
	}
	done := start()
	waiting(done)
	for _, r := range x.runs(t, x.app) {
		if r.Trigger == backups.TriggerUpdate {
			t.Fatal("queued its own beside a backup already open")
		}
		if err := backups.FinishRun(ctx, x.pool, r.ID, backups.RunSucceeded, "", "abc12345", 10); err != nil {
			t.Fatal(err)
		}
	}
	runs := openRuns(2) // one per storage
	if err := backups.FinishRun(ctx, x.pool, runs[0].ID, backups.RunSucceeded, "", "abc12345", 10); err != nil {
		t.Fatal(err)
	}
	waiting(done) // the second storage still copies
	if err := backups.FinishRun(ctx, x.pool, runs[1].ID, backups.RunSucceeded, "", "def12345", 10); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("after both succeeded: %v", err)
	}

	// One fails: it says why.
	done = start()
	runs = openRuns(2)
	if err := backups.FinishRun(ctx, x.pool, runs[0].ID, backups.RunFailed, "the bucket is full", "", 0); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "the bucket is full") {
		t.Fatalf("after a failure: %v", err)
	}
	if err := backups.FinishRun(ctx, x.pool, runs[1].ID, backups.RunSucceeded, "", "abc12345", 10); err != nil {
		t.Fatal(err)
	}

	// No policy: there is none to take.
	if err := x.d.BackupBeforeUpdate(ctx, x.ws, uuid.Must(uuid.NewV7())); !errors.Is(err, deploys.ErrNoBackupPolicy) {
		t.Fatalf("with no policy: %v", err)
	}
}
