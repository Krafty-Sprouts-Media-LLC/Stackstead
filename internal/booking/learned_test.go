// Tests for what a part books from the owner's own parts of its kind, at its
// whole limit when asked, and at once when it gets busy (#2034).
package booking_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
)

const press = "ghcr.io/krafty-sprouts-media-llc/stacksteadpress:1.2.2"

// partBooks is what one copy of the part books now (booking.Part).
func (w *world) partBooks(svc uuid.UUID) int64 {
	w.t.Helper()
	var b int64
	if err := w.pool.QueryRow(context.Background(), `select `+booking.Part("s", "e")+` from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&b); err != nil {
		w.t.Fatal(err)
	}
	return b
}

// site adds another app (its own environment) on the same server.
func (w *world) site(name string) uuid.UUID {
	w.t.Helper()
	p, e := uuid.New(), uuid.New()
	w.exec(`insert into projects (id, workspace_id, name) values ($1, $2, $3)`, p, w.ws, name)
	w.exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, e, w.ws, p, w.server)
	return e
}

// measured stores a measured booking on svc, as the hourly refresh would.
func (w *world) measured(svc uuid.UUID, booked int64) {
	w.exec(`update services set booked_bytes = $2::bigint, booked_peak_bytes = $2::bigint * 4 / 5, booked_why = 'measured', booked_at = now() where id = $1`, svc, booked)
}

func TestANewPartBooksWhatTheOwnersOwnPartsOfItsKindBook(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	// Another StacksteadPress site: its web part, measured at 320 MB.
	otherSite := w.site("animalofthings")
	other := w.part(otherSite, "web", press, `{"memoryBytes": 536870912}`, false)
	w.measured(other, 320*mib)
	// The same image under another name, and another workspace's web part, teach nothing.
	w.measured(w.part(otherSite, "worker", press, `{"memoryBytes": 268435456}`, false), 200*mib)
	ws2, srv2, env2, p2 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	w.exec(`insert into workspaces (id, name) values ($1, 'Other')`, ws2)
	w.exec(`insert into servers (id, workspace_id, name, mem_total_bytes) values ($1, $2, 'x', 1)`, srv2, ws2)
	w.exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'X')`, p2, ws2)
	w.exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env2, ws2, p2, srv2)
	far := uuid.New()
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, booked_bytes, booked_peak_bytes, booked_why)
		values ($1, $2, $3, 'app', 'web', $4, '{}', '{}', $5, $5, 'measured')`, far, ws2, env2, press, 900*mib)

	// A new site's web part, 512 MB limit, no history: what the other site's web books, not half its limit.
	fresh := w.part(w.env, "web", press, `{"memoryBytes": 536870912}`, false)
	if got := w.partBooks(fresh); got != 320*mib {
		t.Fatalf("a new web part books %d MB, want 320 (the owner's other web part)", got/mib)
	}
	b, err := booking.Of(ctx, w.pool, fresh)
	if err != nil || b.Why != "yours" || b.Bytes != 320*mib {
		t.Fatalf("Of = %+v, %v; want 320 MB, yours", b, err)
	}
	// Never above its own limit.
	small := w.part(w.site("small"), "web", press, `{"memoryBytes": 268435456}`, false)
	if got := w.partBooks(small); got != 256*mib {
		t.Fatalf("a web part with a 256 MB limit books %d MB", got/mib)
	}
	// Once it has its own day, its own peak counts.
	w.measured(fresh, 192*mib)
	if got := w.partBooks(fresh); got > 256*mib {
		t.Fatalf("measured part books %d MB, want its own measure", got/mib)
	}
	// A preview's part learns from nobody: half its preview limit, as before.
	pv := w.part(w.pr, "web", press, `{"memoryBytes": 536870912}`, false)
	if got := w.partBooks(pv); got == 320*mib {
		t.Fatal("a preview's part learned from the owner's parts")
	}

	learned, err := booking.Learned(ctx, w.pool, w.ws)
	if err != nil {
		t.Fatal(err)
	}
	if got := learned[booking.Key(press, "WEB")]; got != 320*mib {
		t.Fatalf("Learned web = %d MB, want 320 (most of the owner's measured web parts)", got/mib)
	}
	if got := learned[booking.Key(press, "worker")]; got != 200*mib {
		t.Fatalf("Learned worker = %d MB", got/mib)
	}
}

func TestKeepItsFullSizeBooksTheWholeLimit(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	video := w.part(w.env, "worker-video", "ghcr.io/x/video:1", `{"memoryBytes": 3221225472}`, false)
	w.measured(video, 256*mib)
	before := w.onServer()
	w.exec(`update services set book_full = true where id = $1`, video)
	if got := w.partBooks(video); got != 3072*mib {
		t.Fatalf("kept at its full size, it books %d MB, want 3072", got/mib)
	}
	if after := w.onServer(); after-before != 3072*mib-256*mib {
		t.Fatalf("the server's sum rose by %d MB", (after-before)/mib)
	}
	b, err := booking.Of(ctx, w.pool, video)
	if err != nil || b.Why != "full" || b.Bytes != 3072*mib {
		t.Fatalf("Of = %+v, %v", b, err)
	}
	// No limit: nothing to keep, it books as before.
	free := w.part(w.env, "nolimit", "ghcr.io/x/a:1", `{}`, false)
	w.measured(free, 128*mib)
	w.exec(`update services set book_full = true where id = $1`, free)
	if got := w.partBooks(free); got != 128*mib {
		t.Fatalf("no limit, kept full: books %d MB", got/mib)
	}
}

func TestABusyPartBooksWhatItUsesNowAtOnce(t *testing.T) {
	w := setup(t)
	web := w.part(w.env, "web", "ghcr.io/x/a:1", `{"memoryBytes": 1073741824}`, false)
	w.measured(web, 320*mib)
	// Using 700 MB now, before the hourly refresh: 700 and a quarter, to 64 MB.
	w.exec(`insert into container_samples (service_id, server_id, at, mem_bytes) values ($1, $2, now() - interval '10 seconds', $3)`, web, w.server, 700*mib)
	if got := w.partBooks(web); got != 896*mib {
		t.Fatalf("busy now, it books %d MB, want 896", got/mib)
	}
	// Never above its limit.
	w.exec(`insert into container_samples (service_id, server_id, at, mem_bytes) values ($1, $2, now() - interval '5 seconds', $3)`, web, w.server, 1000*mib)
	if got := w.partBooks(web); got != 1024*mib {
		t.Fatalf("near its limit, it books %d MB, want its 1024 MB limit", got/mib)
	}
	// An old sample does not hold it up: down follows the refresh only.
	quiet := w.part(w.env, "quiet", "ghcr.io/x/a:1", `{"memoryBytes": 1073741824}`, false)
	w.measured(quiet, 320*mib)
	w.exec(`insert into container_samples (service_id, server_id, at, mem_bytes) values ($1, $2, now() - $3::interval, $4)`, quiet, w.server, (booking.LiveWindow + time.Minute).String(), 900*mib)
	if got := w.partBooks(quiet); got != 320*mib {
		t.Fatalf("an old busy sample still counts: %d MB", got/mib)
	}
}
