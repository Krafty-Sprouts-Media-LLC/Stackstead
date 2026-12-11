// Tests that a minor update never moves a PostgreSQL database onto another
// Debian release (#1656): a database made before 1.11.4 follows a plain tag,
// so the update reads the release it runs now from the database, pins it
// (18-bookworm or 18-trixie), and only then updates. If the release can't be
// told, nothing is changed and the owner is told the risk.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// pinWorld is an engine whose helpers read a database's version() and whose
// registry pins every tag to sha256:bb.
func pinWorld(t *testing.T, f *fixture, version string, caps bool) (*deploys.Engine, *fakeHelper) {
	t.Helper()
	h := newHelper()
	h.pgVersion = version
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

func TestUpdatePinsTheDebianReleaseFirst(t *testing.T) {
	for _, c := range []struct{ version, base string }{
		{"PostgreSQL 18.1 (Debian 18.1-1.pgdg12+2) on x86_64-pc-linux-gnu", "bookworm"},
		{"PostgreSQL 18.1 (Debian 18.1-1.pgdg13+2) on x86_64-pc-linux-gnu", "trixie"},
	} {
		t.Run(c.base, func(t *testing.T) {
			f := setup(t)
			e, h := pinWorld(t, f, c.version, true)
			ctx := context.Background()
			db := oldDatabase(t, f, "db", "postgres")
			admin := dev
			admin.Role = tenancy.RoleAdmin
			if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '18.1', '18.2', '18@sha256:aa')`, db); err != nil {
				t.Fatal(err)
			}
			out, err := f.call(admin, "database.update", map[string]any{"databaseId": db})
			if err != nil {
				t.Fatal(err)
			}
			wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
			defer cancel()
			if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
				t.Fatalf("deploy = %+v %v", d, err)
			}
			steps := h.kinds()
			about, snap, start := slices.Index(steps, string(proto.JobDBQuery)), slices.Index(steps, "snapshot"), slices.Index(steps, "start")
			if about < 0 || snap < 0 || start < 0 || about > snap || snap > start {
				t.Fatalf("steps = %v, want the release read, then a snapshot, then the start", steps)
			}
			des := h.lastDesired()
			if len(des.Services) != 1 || !strings.HasPrefix(des.Services[0].Image, "postgres:18-"+c.base+"@sha256:") {
				t.Fatalf("desired = %+v, want the image on 18-%s", des.Services, c.base)
			}
			s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
			if !strings.HasPrefix(s.LiveTag, "18-"+c.base+"@sha256:") || dbSettings(t, s.LiveSettings.Database).Base != c.base {
				t.Fatalf("live tag %q, base %q", s.LiveTag, dbSettings(t, s.LiveSettings.Database).Base)
			}
			if dbSettings(t, s.Settings.Database).Base != c.base {
				t.Fatalf("staged base %q: a later deploy would go back to the plain tag", dbSettings(t, s.Settings.Database).Base)
			}
		})
	}
}

func TestUpdateRefusesWhenTheReleaseCannotBeTold(t *testing.T) {
	for name, c := range map[string]struct {
		version string
		caps    bool
	}{
		"no release in version()": {"PostgreSQL 18.1 on x86_64-pc-linux-musl", true},
		"an unknown release":      {"PostgreSQL 18.1 (Debian 18.1-1.pgdg99+1) on x86_64-pc-linux-gnu", true},
		"an older helper":         {"PostgreSQL 18.1 (Debian 18.1-1.pgdg12+2) on x86_64-pc-linux-gnu", false},
	} {
		t.Run(name, func(t *testing.T) {
			f := setup(t)
			_, h := pinWorld(t, f, c.version, c.caps)
			ctx := context.Background()
			db := oldDatabase(t, f, "db", "postgres")
			admin := dev
			admin.Role = tenancy.RoleAdmin
			if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '18.1', '18.2', '18@sha256:aa')`, db); err != nil {
				t.Fatal(err)
			}
			_, err := f.call(admin, "database.update", map[string]any{"databaseId": db})
			if err == nil || !strings.Contains(err.Error(), "Debian release") || !strings.Contains(err.Error(), "dump") {
				t.Fatalf("err = %v, want the risk and the dump-and-restore way", err)
			}
			if slices.Contains(h.kinds(), "start") || slices.Contains(h.kinds(), "snapshot") {
				t.Fatalf("steps = %v: something ran", h.kinds())
			}
			s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
			if s.LiveTag != "18" || dbSettings(t, s.LiveSettings.Database).Base != "" {
				t.Fatalf("live tag %q changed", s.LiveTag)
			}
		})
	}
}

func TestUpdateOfAPinnedDatabaseReadsNothing(t *testing.T) {
	f := setup(t)
	e, h := pinWorld(t, f, "", true)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin
	if _, err := f.pool.Exec(ctx, `update services set tag = '18-trixie', live_tag = '18-trixie',
		settings = jsonb_set(settings, '{database,base}', '"trixie"'), live_settings = jsonb_set(live_settings, '{database,base}', '"trixie"') where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '18.1', '18.2', '18-trixie@sha256:aa')`, db); err != nil {
		t.Fatal(err)
	}
	out, err := f.call(admin, "database.update", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	if slices.Contains(h.kinds(), string(proto.JobDBQuery)) {
		t.Fatalf("steps = %v: a pinned database was asked its release", h.kinds())
	}
}

// Review of #1656: the decision to pin follows what runs (live settings),
// not what is staged: a release staged but not live is still pinned.
func TestUpdatePinsWhenOnlyTheStagedSettingsNameARelease(t *testing.T) {
	f := setup(t)
	e, h := pinWorld(t, f, "PostgreSQL 18.1 (Debian 18.1-1.pgdg12+2) on x86_64-pc-linux-gnu", true)
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin
	if _, err := f.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database,base}', '"trixie"') where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '18.1', '18.2', '18@sha256:aa')`, db); err != nil {
		t.Fatal(err)
	}
	out, err := f.call(admin, "database.update", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	if !slices.Contains(h.kinds(), string(proto.JobDBQuery)) {
		t.Fatalf("steps = %v: the release was not read", h.kinds())
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
	if !strings.HasPrefix(s.LiveTag, "18-bookworm@") || dbSettings(t, s.LiveSettings.Database).Base != "bookworm" {
		t.Fatalf("live tag %q, base %q: pinned to the running release", s.LiveTag, dbSettings(t, s.LiveSettings.Database).Base)
	}
}

// Review of #1656: why the helper could not read the release (a stopped
// database, say) is said, not hidden.
func TestUpdateSaysWhyTheHelperCouldNotReadTheRelease(t *testing.T) {
	f := setup(t)
	_, h := pinWorld(t, f, "", true)
	h.fail[proto.JobDBQuery] = "The database is not running, so its version cannot be read."
	ctx := context.Background()
	db := oldDatabase(t, f, "db", "postgres")
	admin := dev
	admin.Role = tenancy.RoleAdmin
	if _, err := f.pool.Exec(ctx, `insert into database_versions (service_id, running, newest, newest_ref) values ($1, '18.1', '18.2', '18@sha256:aa')`, db); err != nil {
		t.Fatal(err)
	}
	_, err := f.call(admin, "database.update", map[string]any{"databaseId": db})
	if err == nil || !strings.Contains(err.Error(), "The database is not running") || !strings.Contains(err.Error(), "dump") {
		t.Fatalf("err = %v, want the helper's reason and the dump way", err)
	}
}
