// #2055: a volume a server could not remove is kept and asked for again
// until it is gone, never given up after a few seconds.
package backups_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestAVolumeNotRemovedIsAskedForAgain(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	d := w.withBackups(t, f)
	ctx := context.Background()
	f.mu.Lock()
	f.online[w.server] = true
	f.mu.Unlock()
	refuse := true
	f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobVolumeRemove {
			return proto.JobResult{}, false
		}
		if refuse {
			return proto.JobResult{OK: false}, true
		}
		return proto.JobResult{OK: true}, true
	}
	vols := []string{"ss-vol-aaaa-wordpress-rekojwc", "ss-vol-aaaa-wordpress-redkcdt"}
	d.RemoveVolumes(ctx, w.ws, w.server, vols)
	kept := func() int {
		var n int
		if err := w.pool.QueryRow(ctx, `select count(*) from volume_removals where server_id = $1`, w.server).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if kept() != 2 {
		t.Fatalf("%d volumes kept to remove later; want 2", kept())
	}
	// Not due yet: nothing is asked.
	before := f.byKind[proto.JobVolumeRemove]
	if err := d.RetryRemovals(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	if f.byKind[proto.JobVolumeRemove] != before {
		t.Fatal("asked again before the wait was over")
	}
	// Due, still refused: kept, and waits again.
	if err := d.RetryRemovals(ctx, time.Now().Add(16*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if f.byKind[proto.JobVolumeRemove] != before+1 || kept() != 2 {
		t.Fatalf("asked %d times, %d kept", f.byKind[proto.JobVolumeRemove]-before, kept())
	}
	var tries int
	_ = w.pool.QueryRow(ctx, `select max(tries) from volume_removals`).Scan(&tries)
	if tries != 1 {
		t.Fatalf("tries %d; want 1", tries)
	}
	// Due again, and the server removes them: done.
	refuse = false
	if err := d.RetryRemovals(ctx, time.Now().Add(40*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if kept() != 0 {
		t.Fatalf("%d volumes still kept after the server removed them", kept())
	}
}
