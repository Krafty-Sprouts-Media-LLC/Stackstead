// Tests for fitting an app by what its parts book, not their ceilings
// (#1619): the margin, a ceiling larger than a server, an app still
// deploying, and a server that never said its memory.
package apps

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// biokposerver's memory: 11.4 GB.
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
	w.exec(`insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, last_seen_at) values ($1, $2, 'biokposerver', 4, $3, now())`, w.srv, w.ws, total)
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

// deployed adds a running part with a week of hour peaks at peakMB.
func (w *fitWorld) deployed(name string, ceilingMB, peakMB int64) {
	w.t.Helper()
	id := uuid.New()
	s := `{"memoryBytes": ` + itoa(ceilingMB*mb) + `}`
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, status) values ($1, $2, $3, 'app', $4, 'x', $5, $5, 'running')`,
		id, w.ws, w.env, name, s)
	now := time.Now().UTC().Truncate(time.Hour)
	for h := 1; h <= 7*24-2; h++ {
		w.exec(`insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, samples) values ($1, $2, 'c1', $3, 3600, $4, $5, $5, 60)`,
			id, w.srv, now.Add(-8*24*time.Hour), now.Add(-time.Duration(h)*time.Hour), peakMB*mb)
	}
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

// biobele's parts: ceilings as Add app proposed them (6.5 GB in all), and
// peaks a little under what such workers use idle.
func biobele(w *fitWorld) {
	for _, x := range []struct {
		name          string
		ceiling, peak int64
	}{{"web", 1024, 300}, {"worker-light", 512, 150}, {"worker-graphics", 1024, 250}, {"worker-video", 3072, 400}, {"worker-audio", 512, 150}, {"postgres", 512, 150}} {
		w.deployed(x.name, x.ceiling, x.peak)
	}
}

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

func TestFitsCountsBookingsNotCeilings(t *testing.T) {
	w := newFitWorld(t, ptr(biokpo))
	biobele(w)
	if err := booking.Refresh(w.ctx, w.pool, time.Now().UTC().Truncate(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var booked int64
	if err := w.pool.QueryRow(w.ctx, `select `+booking.OnServer("$1::uuid"), w.srv).Scan(&booked); err != nil {
		t.Fatal(err)
	}
	f := w.fit(teme())
	if !f.Fits {
		t.Fatalf("TemeCMS beside biobele on 11.4 GB does not fit: %+v", f)
	}
	if want := int((biokpo - booking.Margin(biokpo) - booked) >> 20); f.FreeMB != want || f.BookedMB != int(booked>>20) || f.MarginMB != int(booking.Margin(biokpo)>>20) {
		t.Fatalf("free %d booked %d margin %d MB, want free %d", f.FreeMB, f.BookedMB, f.MarginMB, want)
	}
	if f.CeilingMB != 3200 {
		t.Fatalf("ceilings %d MB, want 3200", f.CeilingMB)
	}
	// What the new app books, by the rule: half each ceiling, the
	// database its measured figure.
	if f.NeedMB != 512+128+256+256+256+128+170 {
		t.Fatalf("TemeCMS books %d MB", f.NeedMB)
	}
}

func TestFitsKeepsTheMargin(t *testing.T) {
	w := newFitWorld(t, ptr(4<<30))
	// 4 GB less the 1 GB margin leaves 3072 MB: parts booking half their
	// ceilings, 3073 MB in all, do not fit.
	p := Proposal{Name: "big", Parts: []Part{{Name: "web", Kind: KindImage, Image: "x", MemoryMB: 3000},
		{Name: "w2", Kind: KindImage, Image: "x", MemoryMB: 2000}, {Name: "w3", Kind: KindImage, Image: "x", MemoryMB: 1146}}}
	f := w.fit(p)
	if f.NeedMB != 1500+1000+573 || f.FreeMB != 3072 || f.Fits {
		t.Fatalf("%+v", f)
	}
	if !strings.Contains(f.Why, "biokposerver") || !strings.Contains(f.Why, "kept free for the system and builds") {
		t.Fatalf("why = %q", f.Why)
	}
	p.Parts[2].MemoryMB = 1144
	if f := w.fit(p); !f.Fits {
		t.Fatalf("booking exactly what is free does not fit: %+v", f)
	}
}

func TestFitsRefusesACeilingLargerThanTheServer(t *testing.T) {
	w := newFitWorld(t, ptr(biokpo))
	f := w.fit(Proposal{Name: "render", Parts: []Part{{Name: "worker", Kind: KindImage, Image: "x", MemoryMB: 12 * 1024}}})
	if f.Fits || f.Why != "Does not fit: worker may use up to 12 GB, more than biokposerver can give." {
		t.Fatalf("%+v", f)
	}
}

// Review Focus 3: an app added a moment ago, not yet deployed, books on its
// server, so a second app added back to back sees it.
func TestFitsSeesAnAppStillDeploying(t *testing.T) {
	w := newFitWorld(t, ptr(biokpo))
	before := w.fit(teme())
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, status) values ($1, $2, $3, 'app', 'web', 'x', '{"memoryBytes": 1073741824}', 'new')`,
		uuid.New(), w.ws, w.env)
	after := w.fit(teme())
	if before.FreeMB-after.FreeMB != 512 {
		t.Fatalf("free %d MB before, %d after a 1 GB part was added: want 512 less", before.FreeMB, after.FreeMB)
	}
}

// Review Focus 4: a server that never said its memory waits; it never fits
// with margin sums on 0.
func TestFitsWaitsForAServerThatNeverReported(t *testing.T) {
	w := newFitWorld(t, nil)
	f := w.fit(Proposal{Name: "tiny", Parts: []Part{{Name: "web", Kind: KindImage, Image: "x", MemoryMB: 128}}})
	if f.Fits || f.Why != "Waiting: biokposerver has not said yet how much memory it has." {
		t.Fatalf("%+v", f)
	}
}

// A part's copies book each, a scheduled part books one copy (it needs
// its memory free whenever it runs, #1724), and a part left out is not made.
func TestProposalBooksCopiesAndOneForASchedule(t *testing.T) {
	planned := func(replicas int, schedule string) *compose.PlannedService {
		return &compose.PlannedService{Settings: services.Settings{Replicas: replicas, Schedule: schedule}}
	}
	p := Proposal{Parts: []Part{
		{Name: "web", Kind: KindImage, Image: "x", MemoryMB: 512, Planned: planned(3, "")},
		{Name: "cron", Kind: KindImage, Image: "x", MemoryMB: 2048, Planned: planned(1, "*/5 * * * *")},
		{Name: "proxy", Kind: KindLeftOut, MemoryMB: 64},
	}}
	p.FillBooking()
	if got := p.BookMB(); got != 3*256+1024 {
		t.Fatalf("books %d MB, want 3 copies × 256 and the job's 1024", got)
	}
	if got := p.CeilingMB(); got != 3*512+2048 {
		t.Fatalf("ceilings %d MB", got)
	}
	if n, mb := p.LargestCeiling(); n != "cron" || mb != 2048 {
		t.Fatalf("largest %s %d", n, mb)
	}
	if p.Parts[0].Copies != 3 || p.Parts[1].Copies != 1 || p.Parts[0].EstimateMB != 0 {
		t.Fatalf("parts %+v", p.Parts)
	}
	// A part only in a profile is left out, and says what it books once kept.
	p.Parts = append(p.Parts, Part{Name: "extra", Kind: KindLeftOut, KeepAs: KindImage, Image: "x", MemoryMB: 512, Planned: planned(2, "")})
	p.FillBooking()
	if p.BookMB() != 3*256+1024 || p.Parts[3].Copies != 2 {
		t.Fatalf("books %d MB, extra %+v", p.BookMB(), p.Parts[3])
	}
}

// #1733: a Postgres-family image books by how it is made, as the server
// will count it: 170 MB as a Stackstead database, half its ceiling as a
// plain part (its image is not postgres). The page is told both.
func TestEstimateFollowsHowThePartIsMade(t *testing.T) {
	p := Proposal{Parts: []Part{
		{Name: "db", Kind: KindDatabase, Engine: "postgres", Image: "pgvector/pgvector:pg17", MemoryMB: 1024},
		{Name: "vec", Kind: KindImage, Engine: "postgres", Image: "pgvector/pgvector:pg17", MemoryMB: 1024},
		{Name: "pg", Kind: KindImage, Engine: "postgres", Image: "postgres:18", MemoryMB: 1024},
	}}
	p.FillBooking()
	if got := []int{p.Parts[0].BookMB(), p.Parts[1].BookMB(), p.Parts[2].BookMB()}; got[0] != 170 || got[1] != 512 || got[2] != 170 {
		t.Fatalf("books %v, want 170 as a database, 512 as plain pgvector, 170 as plain postgres", got)
	}
	for _, x := range p.Parts {
		if x.EstimateDatabaseMB != 170 {
			t.Errorf("%s: as a database %d", x.Name, x.EstimateDatabaseMB)
		}
	}
	if p.Parts[0].EstimateMB != 170 || p.Parts[1].EstimateMB != 0 || p.Parts[1].EstimatePlainMB != 0 || p.Parts[2].EstimatePlainMB != 170 {
		t.Fatalf("parts %+v", p.Parts)
	}
}
