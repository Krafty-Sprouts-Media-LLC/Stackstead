// #1095: Back up now shows that it runs and how it ended, and a second
// press while it runs starts nothing.
package backups_test

import (
	"context"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
)

func TestBackUpNowCannotStartTwice(t *testing.T) {
	x := newSched(t)
	x.secondStorage(t, "second-bucket")
	x.f.online[x.server] = false // nothing runs: the runs stay as we set them
	out, err := x.exec(t, developer, "backup.run", map[string]any{"serviceId": x.app})
	if err != nil || out["queued"] != 2 {
		t.Fatalf("first press = %v, %v", out, err)
	}
	runs := x.runs(t, x.app)
	// One storage is done, the other still copying.
	if err := backups.FinishRun(context.Background(), x.pool, runs[0].ID, backups.RunSucceeded, "", "abc12345", 10); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(context.Background(), `update backup_runs set status = 'running' where id = $1`, runs[1].ID); err != nil {
		t.Fatal(err)
	}
	out, err = x.exec(t, developer, "backup.run", map[string]any{"serviceId": x.app})
	if err != nil || out["alreadyQueued"] != true {
		t.Fatalf("second press while running = %v, %v", out, err)
	}
	if n := len(x.runs(t, x.app)); n != 2 {
		t.Fatalf("runs = %d after a second press, want 2", n)
	}
}

func TestCoverageSaysBackUpNowRunsThenEnds(t *testing.T) {
	x := newSched(t)
	x.setNow(at(2, 0))
	x.f.online[x.server] = false
	if c := x.coverage(t, x.app); c.Now != nil {
		t.Fatalf("before any backup, now = %+v", c.Now)
	}
	if _, err := x.exec(t, developer, "backup.run", map[string]any{"serviceId": x.app}); err != nil {
		t.Fatal(err)
	}
	c := x.coverage(t, x.app)
	if c.Now == nil || c.Now.State != "running" || c.Now.Since == nil {
		t.Fatalf("while queued, now = %+v", c.Now)
	}
	x.f.online[x.server] = true
	x.tick(t, at(2, 1))
	c = x.coverage(t, x.app)
	if c.Now == nil || c.Now.State != "done" || c.Now.At == nil || c.Now.Bytes != 100 {
		t.Fatalf("after it ran, now = %+v", c.Now)
	}
	x.setNow(at(2, 30))
	if c := x.coverage(t, x.app); c.Now != nil {
		t.Fatalf("half an hour later, now = %+v", c.Now)
	}
}
