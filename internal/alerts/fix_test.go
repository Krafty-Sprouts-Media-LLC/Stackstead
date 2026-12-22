// Tests for an alert's fix in place (#850): which sizes a part is offered,
// when a memory fix or a build fix is drawn at all, and that it follows the
// cause found and not the alert's kind alone.
package alerts_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
)

func sizes(f []alerts.FixSize) (out []int) {
	for _, s := range f {
		out = append(out, s.MB)
	}
	return out
}

func suggested(f []alerts.FixSize) int {
	for _, s := range f {
		if s.Suggested {
			return s.MB
		}
	}
	return 0
}

// The sizes are the current one, then up to three above it that the server
// has room for; the suggestion is the first of at least twice the current.
func TestMemoryChoices(t *testing.T) {
	got := alerts.MemoryChoices(512, 4000)
	if want := []int{512, 768, 1024, 2048}; len(got) != 4 || got[0].MB != want[0] || got[1].MB != want[1] || got[2].MB != want[2] || got[3].MB != want[3] {
		t.Fatalf("sizes %v", sizes(got))
	}
	if !got[0].Current || suggested(got) != 1024 {
		t.Fatalf("current %v suggested %d", got[0], suggested(got))
	}
	// Only sizes whose extra memory fits: 700 MB free is room for +512, not +1536.
	if got := alerts.MemoryChoices(512, 700); len(got) != 3 || got[2].MB != 1024 || suggested(got) != 1024 {
		t.Fatalf("700 free: %v", sizes(got))
	}
	// Nothing reaches twice the current: the largest offered is suggested.
	if got := alerts.MemoryChoices(768, 300); len(got) != 2 || suggested(got) != 1024 {
		t.Fatalf("300 free: %v suggested %d", sizes(got), suggested(got))
	}
	// No room above the current size: no fix.
	if got := alerts.MemoryChoices(1024, 100); got != nil {
		t.Fatalf("no room, yet %v", sizes(got))
	}
	if got := alerts.MemoryChoices(3072, 9000); got != nil {
		t.Fatalf("already the largest, yet %v", sizes(got))
	}
}

// A part that ran out of memory is offered sizes the server has room for;
// one with no limit, or a crash that was not about memory, is offered none.
func TestFixMemoryFollowsTheCause(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	st := servers.NewStore(w.pool)
	if _, err := w.pool.Exec(ctx, `update servers set mem_total_bytes = $2 where id = $1`, w.server, int64(4)*gb); err != nil {
		t.Fatal(err)
	}
	// With a 512 MB limit the part has the room it needs to go up.
	if _, err := w.pool.Exec(ctx, `update services set live_settings = live_settings || '{"memoryBytes": 536870912}' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindCrashing, w.svc, "out of memory")
	if f == nil || f.Kind != alerts.FixMemory || f.Service != "shop-web" || f.Server != "edge-01" || f.CurrentMB != 512 {
		t.Fatalf("fix %+v", f)
	}
	if got := sizes(f.Sizes); len(got) != 4 || got[1] != 768 || suggested(f.Sizes) != 1024 {
		t.Fatalf("sizes %v suggested %d", got, suggested(f.Sizes))
	}
	// A database's memory is changed another way, so the fix says it is one (#1992).
	if f.Database {
		t.Fatalf("an app's fix says it is a database: %+v", f)
	}
	if _, err := w.pool.Exec(ctx, `update services set kind = 'database' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	if f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindCrashing, w.svc, "out of memory"); f == nil || !f.Database {
		t.Fatalf("a database's fix does not say so: %+v", f)
	}
	if _, err := w.pool.Exec(ctx, `update services set kind = 'app' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	if f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindStopped, w.svc, "memory at its limit"); f == nil || f.Kind != alerts.FixMemory {
		t.Fatalf("memory at its limit: %+v", f)
	}
	// Another cause, or another kind: none.
	for _, c := range []struct{ kind, short string }{
		{alerts.KindCrashing, "command not found"},
		{alerts.KindSiteDown, "out of memory"},
		{alerts.KindDeployFailed, "out of memory"},
	} {
		if f := alerts.FixFor(ctx, w.pool, st, w.ws, c.kind, w.svc, c.short); f != nil {
			t.Fatalf("%s/%s offered %+v", c.kind, c.short, f)
		}
	}
	// No limit set: the server's memory ran out, not a setting, so no fix.
	if _, err := w.pool.Exec(ctx, `update services set live_settings = live_settings - 'memoryBytes' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	if f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindCrashing, w.svc, "out of memory"); f != nil {
		t.Fatalf("no limit, yet %+v", f)
	}
	// Others on the server use its memory: no size fits above the current one.
	if _, err := w.pool.Exec(ctx, `update services set live_settings = live_settings || '{"memoryBytes": 3758096384}' where id = $1`, w.svc); err != nil {
		t.Fatal(err)
	}
	if f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindCrashing, w.svc, "out of memory"); f != nil {
		t.Fatalf("no room, yet %+v", f)
	}
}

// A build killed for memory is offered 2 GB, when that raises the build
// memory and is at most half the server; a failed deploy for another reason
// is offered none.
func TestFixBuildMemory(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	st := servers.NewStore(w.pool)
	set := func(total int64, saved string) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, `update servers set mem_total_bytes = $2, cpu_count = 2, disk_total_bytes = $3, build_limits = nullif($4, '')::jsonb where id = $1`,
			w.server, total, int64(80)*gb, saved); err != nil {
			t.Fatal(err)
		}
	}
	const short = "the build ran out of memory"
	set(int64(8)*gb, `{"memoryBytes": 1073741824}`)
	f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindDeployFailed, w.svc, short)
	if f == nil || f.Kind != alerts.FixBuildMemory || f.CurrentMB != 1024 || f.ToMB != 2048 || f.Server != "edge-01" || f.Service != "shop-web" {
		t.Fatalf("fix %+v", f)
	}
	if f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindDeployFailed, w.svc, "the disk is full"); f != nil {
		t.Fatalf("another cause, yet %+v", f)
	}
	if f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindCrashing, w.svc, short); f != nil {
		t.Fatalf("another kind, yet %+v", f)
	}
	// Already 2 GB or more: it would not raise anything.
	set(int64(8)*gb, `{"memoryBytes": 2147483648}`)
	if f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindDeployFailed, w.svc, short); f != nil {
		t.Fatalf("already 2 GB, yet %+v", f)
	}
	// A 3 GB server: 2 GB is more than half of it, so builds are not offered it.
	set(int64(3)*gb, `{"memoryBytes": 536870912}`)
	if f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindDeployFailed, w.svc, short); f != nil {
		t.Fatalf("2 GB on a 3 GB server, yet %+v", f)
	}
}

// #2050: the sizes offered reach as far as the server's room for new apps
// allows, from what the server really uses: another part's 3 GB limit holds
// nothing when the server used 512 MB at its most.
func TestFixMemoryCountsWhatIsReallyUsed(t *testing.T) {
	w := newRWorld(t)
	ctx := context.Background()
	st := servers.NewStore(w.pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`update servers set mem_total_bytes = $2 where id = $1`, w.server, int64(4)*gb)
	exec(`update services set live_settings = live_settings || '{"memoryBytes": 536870912}', created_at = now() - interval '1 day' where id = $1`, w.svc)
	exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, status, created_at)
		select $2, workspace_id, environment_id, 'app', 'render', 'x', '{"memoryBytes": 3221225472}', '{"memoryBytes": 3221225472}', 'running', now() - interval '1 day' from services where id = $1`, w.svc, uuid.New())
	exec(`insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum) values (60, 'server', $1, 'mem', now() - interval '1 hour', $2, $2, $2)`,
		w.server.String(), float64(512<<20))
	f := alerts.FixFor(ctx, w.pool, st, w.ws, alerts.KindCrashing, w.svc, "out of memory")
	if f == nil || !slices.Contains(sizes(f.Sizes), 2048) {
		t.Fatalf("fix %+v: render's 3 GB limit counted, not the 512 MB the server uses", f)
	}
}
