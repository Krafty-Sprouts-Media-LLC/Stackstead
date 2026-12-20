// Tests for the stored bookings and the per-server sum (#1619), against a
// real Stackstead database.
package booking_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
)

const mib = int64(1 << 20)

type world struct {
	t                   *testing.T
	pool                *pgxpool.Pool
	ws, server, env, pr uuid.UUID
	now                 time.Time
}

func setup(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, pool: dbtest.New(t), ws: uuid.New(), server: uuid.New(), env: uuid.New(), pr: uuid.New(),
		now: time.Now().UTC().Truncate(time.Hour)}
	p := uuid.New()
	w.exec(`insert into workspaces (id, name) values ($1, 'W')`, w.ws)
	w.exec(`insert into servers (id, workspace_id, name, mem_total_bytes) values ($1, $2, 'apps-01', 12240000000)`, w.server, w.ws)
	w.exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, p, w.ws)
	w.exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, w.env, w.ws, p, w.server)
	w.exec(`insert into environments (id, workspace_id, project_id, name, server_id, pull_request) values ($1, $2, $3, 'pr-1', $4, 1)`, w.pr, w.ws, p, w.server)
	return w
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
}

// part adds a service: settings as given, live_settings the same unless queued.
func (w *world) part(env uuid.UUID, name, image, settings string, queued bool) uuid.UUID {
	w.t.Helper()
	id := uuid.New()
	live := any(settings)
	if queued {
		live = nil
	}
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings) values ($1, $2, $3, 'app', $4, $5, $6, $7)`,
		id, w.ws, env, name, image, settings, live)
	return id
}

// hours adds hour rows of one copy's memory peaks, newest last, ending an
// hour before now.
func (w *world) hours(svc uuid.UUID, copy string, peaks ...int64) {
	w.t.Helper()
	for i, p := range peaks {
		at := w.now.Add(-time.Duration(len(peaks)-i) * time.Hour)
		w.exec(`insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, samples) values ($1, $2, $3, $4, 3600, $5, $6, $6, 60)`,
			svc, w.server, copy, w.now.Add(-30*24*time.Hour), at, p)
	}
}

type stored struct {
	bytes, peak *int64
	why         *string
}

func (w *world) stored(svc uuid.UUID) stored {
	w.t.Helper()
	var s stored
	if err := w.pool.QueryRow(context.Background(), `select booked_bytes, booked_peak_bytes, booked_why from services where id = $1`, svc).Scan(&s.bytes, &s.peak, &s.why); err != nil {
		w.t.Fatal(err)
	}
	return s
}

func (w *world) refresh() {
	w.t.Helper()
	if err := booking.Refresh(context.Background(), w.pool, w.now); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) onServer() int64 {
	w.t.Helper()
	var b int64
	if err := w.pool.QueryRow(context.Background(), `select `+booking.OnServer("$1::uuid"), w.server).Scan(&b); err != nil {
		w.t.Fatal(err)
	}
	return b
}

func flat(n int, b int64) []int64 {
	out := make([]int64, n)
	for i := range out {
		out[i] = b
	}
	return out
}

func TestRefreshBooksTheWeeksPeak(t *testing.T) {
	w := setup(t)
	svc := w.part(w.env, "web", "app", `{"memoryBytes": 1073741824}`, false)
	h := flat(72, 100*mib)
	h[40] = 336 * mib
	w.hours(svc, "c1", h...)
	w.refresh()
	s := w.stored(svc)
	if s.bytes == nil || *s.bytes != 448*mib || *s.why != "measured" || *s.peak != 336*mib {
		t.Fatalf("stored %+v, want 448 MiB measured from 336 MiB", s)
	}
}

func TestRefreshUsesPerCopyPeaks(t *testing.T) {
	w := setup(t)
	svc := w.part(w.env, "web", "app", `{"memoryBytes": 1073741824, "replicas": 2}`, false)
	w.hours(svc, "c1", flat(30, 200*mib)...)
	w.hours(svc, "c2", flat(30, 200*mib)...)
	w.refresh()
	if s := w.stored(svc); *s.bytes != 256*mib {
		t.Fatalf("booked %d MiB, want 256 per copy", *s.bytes/mib)
	}
	if got := w.onServer(); got != 512*mib {
		t.Fatalf("server books %d MiB, want 2 copies × 256", got/mib)
	}
}

func TestRefreshIgnoresOlderThanAWeek(t *testing.T) {
	w := setup(t)
	svc := w.part(w.env, "web", "app", `{"memoryBytes": 1073741824}`, false)
	h := flat(8*24, 100*mib)
	h[0] = 800 * mib // 8 days ago
	w.hours(svc, "c1", h...)
	w.refresh()
	if s := w.stored(svc); *s.bytes != 128*mib {
		t.Fatalf("booked %d MiB, want 128 (100 × 1.25, up to 64)", *s.bytes/mib)
	}
}

// Review Focus 1: a server whose helper stopped sending keeps its parts'
// bookings; a missing sample never drops a part to its starting estimate.
func TestRefreshKeepsBookingWhenSamplesStop(t *testing.T) {
	w := setup(t)
	svc := w.part(w.env, "web", "app", `{"memoryBytes": 1073741824}`, false)
	h := append(flat(48, 336*mib), flat(30, 0)...)[:48]
	for i := range h {
		at := w.now.Add(-time.Duration(78-i) * time.Hour) // the newest 30 hours have none
		w.exec(`insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, samples) values ($1, $2, 'c1', $3, 3600, $4, $5, $5, 60)`,
			svc, w.server, w.now.Add(-30*24*time.Hour), at, h[i])
	}
	w.refresh()
	if s := w.stored(svc); *s.bytes < 448*mib {
		t.Fatalf("booked %d MiB after samples stopped, want at least 448", *s.bytes/mib)
	}
	// Nothing at all in the week: the stored booking stays.
	w.exec(`delete from copy_memory where service_id = $1`, svc)
	w.refresh()
	if s := w.stored(svc); *s.bytes != 448*mib || *s.why != "measured" {
		t.Fatalf("booked %d MiB %q with no samples, want the stored 448 measured", *s.bytes/mib, *s.why)
	}
	if got := w.onServer(); got != 448*mib {
		t.Fatalf("server books %d MiB, want the stored 448", got/mib)
	}
}

// A helper that goes offline (Review Focus 1): no new samples come, so the
// week's window slides past the old peak. The booking must not fall, as if
// the part had used less, while nothing measured it.
func TestRefreshKeepsThePeakWhileTheHelperIsOffline(t *testing.T) {
	w := setup(t)
	svc := w.part(w.env, "web", "app", `{"memoryBytes": 2147483648}`, false)
	h := flat(7*24, 200*mib)
	h[24] = 1024 * mib // six days ago
	w.hours(svc, "c1", h...)
	w.refresh()
	if s := w.stored(svc); *s.bytes != 1280*mib {
		t.Fatalf("booked %d MiB, want 1280", *s.bytes/mib)
	}
	w.now = w.now.Add(25 * time.Hour) // offline: no rows since
	w.refresh()
	if s := w.stored(svc); *s.bytes != 1280*mib || *s.peak != 1024*mib {
		t.Fatalf("booked %d MiB after a day offline, want the 1280 it had", *s.bytes/mib)
	}
	if got := w.onServer(); got != 1280*mib {
		t.Fatalf("server books %d MiB, want 1280", got/mib)
	}
	// Back online, using more: a higher peak from stale-free rows still counts.
	w.hours(svc, "c1", 1536*mib)
	w.refresh()
	if s := w.stored(svc); *s.bytes != 1920*mib {
		t.Fatalf("booked %d MiB back online at 1.5 GiB, want 1920", *s.bytes/mib)
	}
}

// A helper offline with a higher peak in its last rows still raises the
// booking: only lowering waits for fresh samples.
func TestRefreshRaisesFromStaleRows(t *testing.T) {
	w := setup(t)
	svc := w.part(w.env, "web", "app", `{"memoryBytes": 2147483648}`, false)
	w.hours(svc, "c1", flat(48, 200*mib)...)
	w.refresh()
	w.exec(`update copy_memory set peak_bytes = $2 where service_id = $1 and at = $3`, svc, 512*mib, w.now.Add(-time.Hour))
	w.now = w.now.Add(5 * time.Hour)
	w.refresh()
	if s := w.stored(svc); *s.bytes != 640*mib {
		t.Fatalf("booked %d MiB, want 640 from the stale 512 MiB peak", *s.bytes/mib)
	}
}

// A deployed part with 2 copies, a queued one, a paused one and a scheduled
// one (Review Focus 5) on one server. A scheduled part books one copy, as
// it needs its memory whenever it runs (#1724), and its deployed schedule
// counts, not one saved and not yet deployed.
func TestServerSQLCountsQueuedAndCopies(t *testing.T) {
	w := setup(t)
	web := w.part(w.env, "web", "app", `{"memoryBytes": 1073741824, "replicas": 2}`, false)
	w.hours(web, "c1", flat(72, 336*mib)...)
	w.hours(web, "c2", flat(72, 300*mib)...)
	w.part(w.env, "queued", "app", `{"memoryBytes": 536870912}`, true)
	w.part(w.env, "paused", "app", `{"memoryBytes": 536870912, "paused": true}`, false)
	w.part(w.env, "cron", "app", `{"memoryBytes": 536870912, "schedule": "* * * * *"}`, false)
	w.refresh()
	// web's two copies are busiest together at 636 MB in an hour, 15 % more
	// 768 MB; a server never counts less than its largest part's whole
	// booking, both copies' 896 MB (#2039).
	if got, want := w.onServer(), 2*448*mib+256*mib+256*mib; got != want {
		t.Fatalf("server books %d MiB, want %d", got/mib, want/mib)
	}
	// A running part given a schedule, not yet deployed, still books its copies.
	run := w.part(w.env, "runs", "app", `{"memoryBytes": 536870912, "replicas": 2}`, false)
	w.exec(`update services set settings = settings || '{"schedule": "0 * * * *"}' where id = $1`, run)
	w.refresh()
	if got, want := w.onServer(), 2*448*mib+256*mib+256*mib+2*256*mib; got != want {
		t.Fatalf("server books %d MiB, want %d", got/mib, want/mib)
	}
}

// The per-server SQL and Book agree on every part, so Add app's proposal
// (Book in Go) and a server's sum (SQL) are the one rule: a new part's
// kind, half its ceiling, no ceiling, a lowered and a raised ceiling after
// the last refresh, and a preview capped at its preview ceiling.
func TestServerSQLIsBook(t *testing.T) {
	w := setup(t)
	type c struct {
		env      uuid.UUID
		image    string
		settings string
		peak     int64
		after    string // settings after the refresh
	}
	cases := []c{
		{w.env, "wordpress:6", `{"memoryBytes": 536870912}`, 0, ""},
		{w.env, "app", `{"memoryBytes": 1073741824}`, 0, ""},
		{w.env, "app", `{}`, 0, ""},
		{w.env, "app", `{"memoryBytes": 100663296}`, 0, ""},
		{w.env, "app", `{"memoryBytes": 1073741824}`, 700 * mib, `{"memoryBytes": 536870912}`},
		{w.env, "app", `{"memoryBytes": 536870912}`, 700 * mib, `{"memoryBytes": 2147483648}`},
		{w.env, "app", `{}`, 900 * mib, ""},
		{w.pr, "wordpress:6", `{"memoryBytes": 4294967296}`, 0, ""},
		{w.pr, "app", `{}`, 0, ""},
	}
	var ids []uuid.UUID
	for _, x := range cases {
		id := w.part(x.env, uuid.NewString()[:8], x.image, x.settings, false)
		ids = append(ids, id)
		if x.peak > 0 {
			w.hours(id, "c1", flat(48, x.peak)...)
		}
	}
	w.refresh()
	for i, x := range cases {
		if x.after != "" {
			w.exec(`update services set settings = $2, live_settings = $2 where id = $1`, ids[i], x.after)
		}
	}
	var want int64
	for i, x := range cases {
		var ceiling int64
		var paused, preview bool
		var image, engine string
		if err := w.pool.QueryRow(context.Background(), `select coalesce((live_settings->>'memoryBytes')::bigint, 0), false, e.pull_request is not null, s.image, ''
			from services s join environments e on e.id = s.environment_id where s.id = $1`, ids[i]).Scan(&ceiling, &paused, &preview, &image, &engine); err != nil {
			t.Fatal(err)
		}
		var h *booking.History
		if x.peak > 0 {
			h = &booking.History{PeakBytes: x.peak, Span: 48 * time.Hour}
		}
		b := booking.ForNew(ceiling, preview, image, engine, h)
		want += b
		var got int64
		if err := w.pool.QueryRow(context.Background(), `select `+booking.Part("s", "e")+` from services s join environments e on e.id = s.environment_id where s.id = $1`, ids[i]).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != b {
			t.Errorf("case %d (%s %s, peak %d MiB): SQL books %d MiB, Book %d MiB", i, x.image, x.settings, x.peak/mib, got/mib, b/mib)
		}
	}
	if got := w.onServer(); got != want {
		t.Errorf("server books %d MiB, the parts %d MiB", got/mib, want/mib)
	}
}

// Of says what a part books now and why, by the same rule as the server's
// sum: measured from its stored peak, capped by a ceiling lowered since.
func TestOfSaysWhyAndFollowsTheCeiling(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	web := w.part(w.env, "web", "app", `{"memoryBytes": 1073741824}`, false)
	w.hours(web, "c1", flat(48, 336*mib)...)
	db := w.part(w.env, "db", "postgres:18", `{"memoryBytes": 536870912}`, false)
	w.refresh()
	b, err := booking.Of(ctx, w.pool, web)
	if err != nil || b.Bytes != 448*mib || b.Why != "measured" || b.PeakBytes == nil || *b.PeakBytes != 336*mib {
		t.Fatalf("web %+v, %v", b, err)
	}
	if b, err := booking.Of(ctx, w.pool, db); err != nil || b.Bytes != 170*mib || b.Why != "kind" || b.PeakBytes != nil {
		t.Fatalf("db %+v, %v", b, err)
	}
	w.exec(`update services set live_settings = live_settings || '{"memoryBytes": 402653184}' where id = $1`, web)
	if b, _ := booking.Of(ctx, w.pool, web); b.Bytes != 384*mib || b.Why != "measured" {
		t.Fatalf("after the ceiling was lowered to 384 MiB: %+v", b)
	}
}

// A part counts as measured after a day of samples, not after its first
// and last hour rows are a day apart (#1723): two hours a day apart (paused,
// then resumed) are two hours, and a first hour sampled for 5 minutes is
// 5 minutes.
func TestRefreshMeasuresByTheHoursSampled(t *testing.T) {
	w := setup(t)
	row := func(svc uuid.UUID, copy string, ago time.Duration, minutes int) {
		w.exec(`insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, samples) values ($1, $2, $3, $4, 3600, $5, $6, $6, $7)`,
			svc, w.server, copy, w.now.Add(-30*24*time.Hour), w.now.Add(-ago), 300*mib, minutes)
	}
	resumed := w.part(w.env, "resumed", "app", `{"memoryBytes": 1073741824}`, false)
	row(resumed, "c1", 30*time.Hour, 60)
	row(resumed, "c1", time.Hour, 60)
	early := w.part(w.env, "early", "app", `{"memoryBytes": 1073741824}`, false)
	row(early, "c1", 24*time.Hour, 5) // its first hour: 5 minutes of it
	for h := 23; h >= 1; h-- {
		row(early, "c1", time.Duration(h)*time.Hour, 60)
	}
	// Two copies sampled over the same 24 hours are a day, not two.
	day := w.part(w.env, "day", "app", `{"memoryBytes": 1073741824, "replicas": 2}`, false)
	for h := 24; h >= 1; h-- {
		row(day, "c1", time.Duration(h)*time.Hour, 60)
		row(day, "c2", time.Duration(h)*time.Hour, 60)
	}
	w.refresh()
	// A part still learning stores nothing: it books its starting estimate.
	for _, x := range []struct {
		svc      uuid.UUID
		name     string
		measured bool
	}{{resumed, "resumed", false}, {early, "early", false}, {day, "day", true}} {
		s := w.stored(x.svc)
		if got := s.why != nil && *s.why == "measured"; got != x.measured {
			t.Errorf("%s measured = %v, want %v (%+v)", x.name, got, x.measured, s)
		}
	}
}

// A move's or restore's copy books on the server it runs on, its restore's
// server, not on the server of the environment it sits in (#1725); a copy
// whose restore names no server runs beside its part.
func TestServerSQLBooksACopyWhereItRuns(t *testing.T) {
	w := setup(t)
	b := uuid.New()
	w.exec(`insert into servers (id, workspace_id, name, mem_total_bytes) values ($1, $2, 'apps-02', 12240000000)`, b, w.ws)
	storage := uuid.New()
	w.exec(`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 'r2', 'https://x.example', 'b', 'k', '\x00')`, storage, w.ws)
	live := w.part(w.env, "db", "postgres:18", `{"memoryBytes": 536870912}`, false)
	onB := uuid.New()
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, restore_of) values ($1, $2, $3, 'app', 'db-restore-ab', 'postgres:18', '{"memoryBytes": 536870912}', $4)`, onB, w.ws, w.env, live)
	w.exec(`insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, detail) values ($1, $2, $3, $4, now(), '{database}', 'preparing', jsonb_build_object($5::text, $6::text), jsonb_build_object('server', $7::text))`,
		uuid.New(), w.ws, live, storage, live.String(), onB.String(), b.String())
	beside := uuid.New()
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, restore_of) values ($1, $2, $3, 'app', 'db-restore-cd', 'postgres:18', '{"memoryBytes": 536870912}', $4)`, beside, w.ws, w.env, live)
	w.exec(`insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, detail) values ($1, $2, $3, $4, now(), '{database}', 'preparing', jsonb_build_object($5::text, $6::text), '{}')`,
		uuid.New(), w.ws, live, storage, live.String(), beside.String())
	var onA, onBBytes, one int64
	ctx := context.Background()
	if err := w.pool.QueryRow(ctx, `select `+booking.Part("s", "e")+` from services s join environments e on e.id = s.environment_id where s.id = $1`, live).Scan(&one); err != nil {
		t.Fatal(err)
	}
	if err := w.pool.QueryRow(ctx, `select `+booking.OnServer("$1::uuid")+`, `+booking.OnServer("$2::uuid"), w.server, b).Scan(&onA, &onBBytes); err != nil {
		t.Fatal(err)
	}
	if onA != 2*one || onBBytes != one {
		t.Fatalf("apps-01 books %d MiB, apps-02 %d MiB; want the part and the copy beside it (%d each) on apps-01, the moved copy on apps-02", onA/mib, onBBytes/mib, one/mib)
	}
}

// #1727: memory reported by a server in another workspace never counts
// toward a part's booking.
func TestRefreshIgnoresAnotherWorkspacesServer(t *testing.T) {
	w := setup(t)
	other, otherServer := uuid.New(), uuid.New()
	w.exec(`insert into workspaces (id, name) values ($1, 'Other')`, other)
	w.exec(`insert into servers (id, workspace_id, name, mem_total_bytes) values ($1, $2, 'theirs', 12240000000)`, otherServer, other)
	svc := w.part(w.env, "web", "nginx", `{"replicas":1,"memoryMb":1024}`, false)
	for i := range 48 {
		at := w.now.Add(-time.Duration(48-i) * time.Hour)
		w.exec(`insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, samples) values ($1, $2, 'c1', $3, 3600, $4, $5, $5, 60)`,
			svc, otherServer, w.now.Add(-30*24*time.Hour), at, 900*mib)
	}
	w.refresh()
	if s := w.stored(svc); s.why != nil && *s.why == "measured" || s.peak != nil {
		t.Fatalf("booked from another workspace's server: %+v", s)
	}
	// The same rows from its own workspace's server do count.
	w.exec(`update copy_memory set server_id = $1 where service_id = $2`, w.server, svc)
	w.refresh()
	if s := w.stored(svc); s.peak == nil || *s.peak != 900*mib {
		t.Fatalf("its own server's rows: %+v", s)
	}
}
