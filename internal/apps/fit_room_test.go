// Tests for fitting an app by the server's measured room (#2050): what the
// server really used this week, the margin, a "Tight" warning that still
// lets the app go there, a limit larger than the server, an app just added,
// and a server that never said its memory.
package apps

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/room"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// biokpo's memory: 11.4 GB.
const biokpo = int64(12240000000)

type fitWorld struct {
	t       *testing.T
	pool    *pgxpool.Pool
	ws, srv uuid.UUID
	env     uuid.UUID
	ctx     context.Context
}

func newFitWorld(t *testing.T, total *int64) *fitWorld {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &fitWorld{t: t, pool: pool, ws: ws.ID, srv: uuid.New(), env: uuid.New(), ctx: ctx}
	w.exec(`insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, last_seen_at) values ($1, $2, 'biokpo', 6, $3, now())`, w.srv, w.ws, total)
	proj := uuid.New()
	w.exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'biobele')`, proj, w.ws)
	w.exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, w.env, w.ws, proj, w.srv)
	return w
}

func (w *fitWorld) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(w.ctx, sql, args...); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
}

// used records the server's memory use: its highest minute this week.
func (w *fitWorld) used(bytes int64) {
	w.t.Helper()
	w.exec(`insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum) values (60, 'server', $1, 'mem', $2, $3, $3, $3)`,
		w.srv.String(), time.Now().UTC().Add(-3*time.Hour).Truncate(time.Minute), float64(bytes))
}

func (w *fitWorld) fit(p Proposal) ServerFit {
	w.t.Helper()
	fs, err := Fits(w.ctx, w.pool, w.ws, p)
	if err != nil || len(fs) != 1 {
		w.t.Fatalf("fits %+v, %v", fs, err)
	}
	return fs[0]
}

func ptr(n int64) *int64 { return &n }

// TemeCMS's seven parts at the measured limits (3.2 GB), as Add app proposes them.
func teme() Proposal {
	p := Proposal{Name: "teme"}
	for _, x := range []struct {
		name     string
		ceiling  int
		database bool
	}{{"web", 1024, false}, {"worker", 256, false}, {"worker-long", 512, false}, {"scheduler", 512, false}, {"installer", 512, false}, {"updater", 128, false}, {"postgres", 256, true}} {
		part := Part{Name: x.name, Kind: KindImage, Image: "ghcr.io/temecms/teme", MemoryMB: x.ceiling}
		if x.database {
			part = Part{Name: x.name, Kind: KindDatabase, Engine: "postgres", MemoryMB: x.ceiling}
		}
		p.Parts = append(p.Parts, part)
	}
	return p
}

// biokpo as the owner saw it: about 7.2 GB used at its most, so about 3 GB of room.
func TestFitsCountsWhatTheServerReallyUses(t *testing.T) {
	w := newFitWorld(t, ptr(biokpo))
	w.used(7400 << 20)
	f := w.fit(teme())
	margin := room.Margin(biokpo)
	if want := int((biokpo - margin - 7400<<20) >> 20); f.FreeMB != want || f.UsedMB != 7400 || f.MarginMB != int(margin>>20) {
		t.Fatalf("room %d used %d margin %d MB, want room %d", f.FreeMB, f.UsedMB, f.MarginMB, want)
	}
	if f.NeedMB != 3200 || f.CeilingMB != 3200 {
		t.Fatalf("need %d ceilings %d MB, want the limits, 3200", f.NeedMB, f.CeilingMB)
	}
	// 3200 MB of limits in 3105 MB of room: tight, said, still allowed.
	if !f.Fits || !f.Tight || f.Why != "Tight: its limits add up to 3.1 GB, and biokpo has 3.0 GB of room. It can go here; it may run short when every app is busy." {
		t.Fatalf("%+v", f)
	}
	// A small app fits outright.
	small := w.fit(Proposal{Name: "happy", Parts: []Part{{Name: "app", Kind: KindImage, Image: "x", MemoryMB: 256}}})
	if !small.Fits || small.Tight || small.Why != "Fits." {
		t.Fatalf("%+v", small)
	}
}

// Builds are what the margin is kept for: a build's memory does not count
// twice, when the helper says what the builder used.
func TestFitsLeavesBuildsOut(t *testing.T) {
	w := newFitWorld(t, ptr(biokpo))
	at := time.Now().UTC().Add(-time.Hour).Truncate(time.Minute)
	w.exec(`insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum) values
		(60, 'server', $1, 'mem', $2, $3, $3, $3), (60, 'server', $1, 'mem_apps', $2, $4, $4, $4)`,
		w.srv.String(), at, float64(9000<<20), float64(6000<<20))
	if f := w.fit(teme()); f.UsedMB != 6000 {
		t.Fatalf("used %d MB, want 6000: the build's 3000 MB left out", f.UsedMB)
	}
}

func TestFitsRefusesACeilingLargerThanTheServer(t *testing.T) {
	w := newFitWorld(t, ptr(biokpo))
	f := w.fit(Proposal{Name: "render", Parts: []Part{{Name: "worker", Kind: KindImage, Image: "x", MemoryMB: 12 * 1024}}})
	if f.Fits || f.Why != "Does not fit: worker may use up to 12 GB, more than biokpo can give." {
		t.Fatalf("%+v", f)
	}
}

// An app added a moment ago is not in the server's measure yet: its limits
// count until it is, so a second app added straight after sees it.
func TestFitsSeesAnAppJustAdded(t *testing.T) {
	w := newFitWorld(t, ptr(biokpo))
	before := w.fit(teme())
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, status) values ($1, $2, $3, 'app', 'web', 'x', '{"memoryBytes": 1073741824}', 'new')`,
		uuid.New(), w.ws, w.env)
	after := w.fit(teme())
	if before.FreeMB-after.FreeMB != 1024 {
		t.Fatalf("room %d MB before, %d after a 1 GB part was added: want 1024 less", before.FreeMB, after.FreeMB)
	}
}

// A server that never said its memory waits.
func TestFitsWaitsForAServerThatNeverReported(t *testing.T) {
	w := newFitWorld(t, nil)
	f := w.fit(Proposal{Name: "tiny", Parts: []Part{{Name: "web", Kind: KindImage, Image: "x", MemoryMB: 128}}})
	if f.Fits || f.Why != "Waiting: biokpo has not said yet how much memory it has." {
		t.Fatalf("%+v", f)
	}
}

// A part's copies each count their limit, a scheduled part one copy, and a
// part left out is not made.
func TestProposalCountsCopiesAndOneForASchedule(t *testing.T) {
	planned := func(replicas int, schedule string) *compose.PlannedService {
		return &compose.PlannedService{Settings: services.Settings{Replicas: replicas, Schedule: schedule}}
	}
	p := Proposal{Parts: []Part{
		{Name: "web", Kind: KindImage, Image: "x", MemoryMB: 512, Planned: planned(3, "")},
		{Name: "cron", Kind: KindImage, Image: "x", MemoryMB: 2048, Planned: planned(1, "*/5 * * * *")},
		{Name: "proxy", Kind: KindLeftOut, MemoryMB: 64},
	}}
	p.FillCopies()
	if got := p.CeilingMB(); got != 3*512+2048 {
		t.Fatalf("limits %d MB", got)
	}
	if n, mb := p.LargestCeiling(); n != "cron" || mb != 2048 {
		t.Fatalf("largest %s %d", n, mb)
	}
	if p.Parts[0].Copies != 3 || p.Parts[1].Copies != 1 {
		t.Fatalf("parts %+v", p.Parts)
	}
}
