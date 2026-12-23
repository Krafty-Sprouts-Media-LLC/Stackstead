// #2055: a volume a server could not remove is kept and asked for again
// until it is gone, never given up after a few seconds.
package backups_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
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
	if f.byKind[proto.JobVolumeRemove] != before+2 || kept() != 2 {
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

// #2084: a volume that waits to be removed may be wanted again: an import fills
// its part's own volume, the same one on its second try. It is never removed
// while a part uses it.
func TestAWaitingVolumeInUseIsNotRemoved(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	d := w.withBackups(t, f)
	ctx := context.Background()
	f.mu.Lock()
	f.online[w.server] = true
	f.mu.Unlock()
	var env uuid.UUID
	if err := w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.app).Scan(&env); err != nil {
		t.Fatal(err)
	}
	used, free := deploys.VolumeName(env, "data"), "ss-vol-aaaa-copy"
	refused := map[string]bool{used: true, free: true}
	var asked []string
	f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobVolumeRemove {
			return proto.JobResult{}, false
		}
		asked = append(asked, j.Backup.Volumes...)
		return proto.JobResult{OK: !refused[j.Backup.Volumes[0]]}, true
	}
	d.RemoveVolumes(ctx, w.ws, w.server, []string{used, free})
	listed := func() []string {
		rows, _ := w.pool.Query(ctx, `select volume from volume_removals order by volume`)
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	set := func(settings string) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, `update services set settings = settings || $2::jsonb, live_settings = null where id = $1`, w.app, settings); err != nil {
			t.Fatal(err)
		}
	}
	later := time.Now()
	retry := func() {
		t.Helper()
		asked = nil
		later = later.Add(16 * time.Minute)
		if err := d.RetryRemovals(ctx, later); err != nil {
			t.Fatal(err)
		}
	}
	refused[free] = false

	// After a failed import its part is held stopped: the volume waits, and
	// the free one beside it goes.
	set(`{"volumes": [{"name": "data", "path": "/var/lib/mysql"}], "paused": true, "held": true}`)
	retry()
	if !slices.Equal(asked, []string{free}) || !slices.Equal(listed(), []string{used}) {
		t.Fatalf("held: asked %v, listed %v", asked, listed())
	}
	// The import worked on its second try: it holds live data. Even with the
	// server willing, it is not asked for, and it leaves the list.
	refused[used] = false
	set(`{"paused": false, "held": false}`)
	retry()
	if len(asked) != 0 || len(listed()) != 0 {
		t.Fatalf("live: asked %v, listed %v", asked, listed())
	}
}
