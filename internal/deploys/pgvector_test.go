// Tests for turning pgvector on in a database that runs without it (#1453):
// owners and admins only; the image is pgvector's on the Debian release the
// database runs on now, read from the database itself; a snapshot comes
// first; a failed start leaves everything as it was; a database that has
// not started gets the image for its first start, with no deploy.
package deploys_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// vectorEngine is an engine whose servers' helpers make pgvector's
// extension (caps) and whose registry pins every tag to sha256:bb.
func vectorEngine(t *testing.T, f *fixture, caps bool) (*deploys.Engine, *fakeHelper) {
	t.Helper()
	h := newHelper()
	h.pgVersion = "PostgreSQL 18.1 (Debian 18.1-1.pgdg12+2) on x86_64-pc-linux-gnu, compiled by gcc"
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		PGVector: func(uuid.UUID) bool { return caps },
		Digest:   func(context.Context, uuid.UUID, string) (string, error) { return "sha256:bb", nil }})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	return e, h
}

func dbSettings(t *testing.T, raw json.RawMessage) databases.Settings {
	t.Helper()
	var d databases.Settings
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPGVectorOnRunsItsImageOnTheSameDebian(t *testing.T) {
	f := setup(t)
	e, h := vectorEngine(t, f, true)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin

	if _, err := f.call(dev, "database.pgvector.on", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("a developer turned pgvector on")
	}
	// A newer official image was found before: its digest is not pgvector's.
	if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '18.1', '18.2', '18@sha256:aa')`, db); err != nil {
		t.Fatal(err)
	}
	out, err := f.call(admin, "database.pgvector.on", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	steps := h.kinds()
	about, snap, start := slices.Index(steps, string(proto.JobDBQuery)), slices.Index(steps, "snapshot"), slices.Index(steps, "start")
	if about < 0 || snap < 0 || start < 0 || about > snap || snap > start {
		t.Fatalf("steps = %v, want the version read, then a snapshot, then the start", steps)
	}
	// It ran on Debian 12 (pgdg12): pgvector's bookworm image, so its text
	// sorts as before.
	if des := h.lastDesired(); len(des.Services) != 1 || des.Services[0].Image != "pgvector/pgvector:pg18-bookworm@sha256:bb" {
		t.Fatalf("desired = %+v", des.Services)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
	if s.Image != "pgvector/pgvector" || s.LiveImage != "pgvector/pgvector" || s.Tag != "pg18-bookworm@sha256:bb" || s.LiveTag != s.Tag {
		t.Fatalf("image %s:%s live %s:%s", s.Image, s.Tag, s.LiveImage, s.LiveTag)
	}
	for _, raw := range []json.RawMessage{s.Settings.Database, s.LiveSettings.Database} {
		if got := dbSettings(t, raw); !slices.Equal(got.Extensions, []string{"pgvector"}) || got.Base != "bookworm" || got.Version != "18" {
			t.Fatalf("settings = %+v", got)
		}
	}
	deadline := time.Now().Add(5 * time.Second)
	var summary string
	for time.Now().Before(deadline) && !strings.HasPrefix(summary, "Turned on") {
		_ = f.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.pgvector.on' order by at desc limit 1`, f.ws).Scan(&summary)
		time.Sleep(20 * time.Millisecond)
	}
	if summary != "Turned on pgvector in db. Its app can use the vector type now." {
		t.Fatalf("activity = %q", summary)
	}
	if _, err := f.call(admin, "database.update", map[string]any{"databaseId": db}); err == nil {
		t.Fatal("updated to the official image's digest after pgvector was turned on")
	}
	if _, err := f.call(admin, "database.pgvector.on", map[string]any{"databaseId": db}); err == nil || !strings.Contains(err.Error(), "has pgvector already") {
		t.Fatalf("turned on twice: %v", err)
	}
}

func TestPGVectorOnThatDoesNotStartPutsNothingBack(t *testing.T) {
	f := setup(t)
	e, h := vectorEngine(t, f, true)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	h.mu.Lock()
	h.fail[proto.JobStart] = "the container exited"
	h.mu.Unlock()
	out, err := f.call(owner, "database.pgvector.on", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusFailed {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	s, _ := services.Get(ctx, f.pool, owner, f.ws, db)
	if s.Image != "postgres" || s.Tag != "18" || s.LiveImage != "postgres" || s.LiveTag != "18" {
		t.Fatalf("image %s:%s live %s:%s, want postgres:18 as before", s.Image, s.Tag, s.LiveImage, s.LiveTag)
	}
	for _, raw := range []json.RawMessage{s.Settings.Database, s.LiveSettings.Database} {
		if got := dbSettings(t, raw); len(got.Extensions) != 0 || got.Base != "" {
			t.Fatalf("settings = %+v", got)
		}
	}
}

func TestPGVectorOnRefusals(t *testing.T) {
	f := setup(t)
	vectorEngine(t, f, false)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	refused := func(id uuid.UUID, want string) {
		t.Helper()
		if _, err := f.call(owner, "database.pgvector.on", map[string]any{"databaseId": id}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want %q", err, want)
		}
	}
	// An older helper neither reads the version nor makes the extension.
	refused(db, "Update this server's helper first")

	f2 := setup(t)
	_, h2 := vectorEngine(t, f2, true)
	db2 := oldDatabase(t, f2, "db", "postgres")
	h2.pgVersion = "PostgreSQL 18.1 (Debian 18.1-1.pgdg14+1) on x86_64-pc-linux-gnu"
	if _, err := f2.call(owner, "database.pgvector.on", map[string]any{"databaseId": db2}); err == nil || !strings.Contains(err.Error(), "Debian 14") {
		t.Fatalf("err = %v, want Debian 14 refused", err)
	}
	h2.pgVersion = "PostgreSQL 18.1 on x86_64-pc-linux-musl"
	if _, err := f2.call(owner, "database.pgvector.on", map[string]any{"databaseId": db2}); err == nil || !strings.Contains(err.Error(), "Could not tell") {
		t.Fatalf("err = %v, want an unknown release refused", err)
	}
	s, _ := services.Get(ctx, f2.pool, owner, f2.ws, db2)
	if s.Image != "postgres" || s.Tag != "18" || slices.Contains(h2.kinds(), "start") {
		t.Fatalf("changed after a refusal: %s:%s steps %v", s.Image, s.Tag, h2.kinds())
	}
	redis := oldDatabase(t, f2, "cache", "redis")
	if _, err := f2.call(owner, "database.pgvector.on", map[string]any{"databaseId": redis}); err == nil || !strings.Contains(err.Error(), "not PostgreSQL") {
		t.Fatalf("err = %v, want Redis refused", err)
	}
}

func TestPGVectorOnBeforeTheFirstStart(t *testing.T) {
	f := setup(t)
	_, h := vectorEngine(t, f, false)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	if _, err := f.pool.Exec(ctx, `update services set live_settings = null, live_image = null, live_tag = null where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(owner, "database.pgvector.on", map[string]any{"databaseId": db}); err != nil {
		t.Fatal(err)
	}
	s, _ := services.Get(ctx, f.pool, owner, f.ws, db)
	if got := dbSettings(t, s.Settings.Database); s.Image != "pgvector/pgvector" || s.Tag != "pg18-trixie" || got.Base != "trixie" || !slices.Equal(got.Extensions, []string{"pgvector"}) {
		t.Fatalf("image %s:%s settings %+v", s.Image, s.Tag, got)
	}
	if len(h.kinds()) != 0 {
		t.Fatalf("steps = %v, want none before the first start", h.kinds())
	}
}

// Review of #1484: a database rolled back to a deployment from before
// pgvector was turned on would run the official image on data that holds
// the extension. The rollback is refused, and nothing changes.
func TestPGVectorOnCannotBeRolledBack(t *testing.T) {
	f := setup(t)
	e, h := vectorEngine(t, f, true)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	// A deployment of it on the official image, before pgvector.
	first, err := f.call(owner, "database.statements.on", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	before, err := e.Wait(wctx, first["deploymentId"].(uuid.UUID))
	if err != nil || before.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %+v %v", before, err)
	}
	out, err := f.call(owner, "database.pgvector.on", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("turn on = %+v %v", d, err)
	}
	starts := len(slices.DeleteFunc(h.kinds(), func(k string) bool { return k != "start" }))
	for _, who := range []string{"developer", "owner"} {
		a := dev
		if who == "owner" {
			a = owner
		}
		_, err := f.call(a, "deploy.rollback", map[string]any{"deploymentId": before.ID})
		if err == nil || !strings.Contains(err.Error(), "pgvector can't be turned off") {
			t.Fatalf("%s's rollback past Turn on = %v", who, err)
		}
	}
	if n := len(slices.DeleteFunc(h.kinds(), func(k string) bool { return k != "start" })); n != starts {
		t.Fatalf("a refused rollback started something: %d starts, was %d", n, starts)
	}
	s, _ := services.Get(ctx, f.pool, owner, f.ws, db)
	if s.Image != "pgvector/pgvector" || s.LiveImage != "pgvector/pgvector" || !strings.HasPrefix(s.LiveTag, "pg18-bookworm") {
		t.Fatalf("image %s live %s:%s", s.Image, s.LiveImage, s.LiveTag)
	}
	if got := dbSettings(t, s.LiveSettings.Database); !slices.Equal(got.Extensions, []string{"pgvector"}) {
		t.Fatalf("live settings = %+v", got)
	}
}
