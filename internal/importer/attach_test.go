// Tests for a move into an app Add an app made (plan 2026-11-21-add-an-app-
// data-from-dokploy, Task 1): pairing Dokploy's items with the app's parts,
// and attaching them so copy and switch fill those parts.
package importer

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

var (
	webID, workerID, pgID, redisID = uuid.New(), uuid.New(), uuid.New(), uuid.New()
	telemaParts                    = []AppPart{
		{ServiceID: webID, Name: "web", Kind: "app"},
		{ServiceID: workerID, Name: "worker", Kind: "app"},
		{ServiceID: pgID, Name: "postgres", Kind: "database", Engine: "postgres"},
		{ServiceID: redisID, Name: "redis", Kind: "database", Engine: "redis"},
	}
	telemaReport = Report{Items: []Item{
		{Key: "application:a1", Kind: "application", Name: "telema-web", Becomes: Becomes{Kind: "app"}, Grade: Comes},
		{Key: "application:a2", Kind: "application", Name: "telema-worker", Becomes: Becomes{Kind: "app"}, Grade: Comes},
		{Key: "postgres:d1", Kind: "postgres", Name: "telema-db", Becomes: Becomes{Kind: "database", Engine: "postgres", Version: "18", User: "telema", DBName: "telema"}, Grade: Comes},
		{Key: "postgres:pg", Kind: "postgres", Name: "maps-db", Becomes: Becomes{Kind: "app", Engine: "postgres"}, Grade: Comes},
		{Key: "redis:r1", Kind: "redis", Name: "telema-redis", Becomes: Becomes{Kind: "database", Engine: "redis", Version: "8"}, Grade: Comes},
		{Key: "mysql:m1", Kind: "mysql", Name: "old-db", Becomes: Becomes{Kind: "app"}, Grade: Comes},
		{Key: "compose:c1", Kind: "compose", Name: "tools", Becomes: Becomes{Kind: "compose"}, Grade: Comes},
	}}
)

func paired(ps []Pairing) map[string]*uuid.UUID {
	m := map[string]*uuid.UUID{}
	for _, p := range ps {
		m[p.ItemKey] = p.ServiceID
	}
	return m
}

func TestMatchTelema(t *testing.T) {
	m := paired(Match(telemaReport, telemaParts))
	for key, want := range map[string]uuid.UUID{"application:a1": webID, "application:a2": workerID, "postgres:d1": pgID, "redis:r1": redisID} {
		if m[key] == nil || *m[key] != want {
			t.Errorf("%s paired with %v, want %s", key, m[key], want)
		}
	}
	if m["compose:c1"] != nil || m["mysql:m1"] != nil || m["postgres:pg"] != nil {
		t.Fatalf("a stack or a MySQL was paired: %v %v", m["compose:c1"], m["mysql:m1"])
	}
}

// aworld is a workspace with Telema made by Add an app, and a move into it.
type aworld struct {
	pool    *pgxpool.Pool
	box     *secrets.Box
	ws      uuid.UUID
	project uuid.UUID
	server  uuid.UUID
	move    Move
}

func newAWorld(t *testing.T) *aworld {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &aworld{pool: pool, box: box, ws: ws.ID, project: uuid.New(), server: uuid.New()}
	env := uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'apps-01', '198.51.100.20')`, []any{w.server, w.ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Telema')`, []any{w.project, w.ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, w.ws, w.project, w.server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings) values
			($1, $5, $6, 'app', 'web', '', '{}'), ($2, $5, $6, 'app', 'worker', '', '{}'),
			($3, $5, $6, 'database', 'postgres', 'postgres', '{"database": {"engine": "postgres", "version": "18"}}'),
			($4, $5, $6, 'database', 'redis', 'redis', '{"database": {"engine": "redis", "version": "8"}}')`,
			[]any{webID, workerID, pgID, redisID, w.ws, env}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	w.move = w.newMove(t)
	return w
}

func (w *aworld) newMove(t *testing.T) Move {
	t.Helper()
	id := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into import_moves (id, workspace_id, dokploy_url, ssh_public, dokploy_project_id, project_name,
		target_server_id, state, into_project_id) values ($1, $2, 'https://dokploy.example.com', 'ssh-ed25519 AAAA', 'p1', 'Telema', $3, 'planned', $4)`,
		id, w.ws, w.server, w.project); err != nil {
		t.Fatal(err)
	}
	m, err := GetMove(context.Background(), w.pool, w.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func (w *aworld) attach(t *testing.T, m Move, choice map[string]string) error {
	t.Helper()
	ctx := context.Background()
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := attachTo(ctx, tx, w.box, m, telemaReport, choice, nil); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func TestAttachSetsServiceIDs(t *testing.T) {
	w := newAWorld(t)
	ctx := context.Background()
	parts, err := AppParts(ctx, w.pool, w.ws, w.project)
	if err != nil || len(parts) != 4 {
		t.Fatalf("parts %+v %v", parts, err)
	}
	choice := map[string]string{}
	for _, p := range Match(telemaReport, parts) {
		if p.ServiceID != nil {
			choice[p.ItemKey] = p.ServiceID.String()
		}
	}
	if err := w.attach(t, w.move, choice); err != nil {
		t.Fatal(err)
	}
	var svc *uuid.UUID
	_ = w.pool.QueryRow(ctx, `select service_id from import_items where move_id = $1 and key = 'postgres:d1'`, w.move.ID).Scan(&svc)
	if svc == nil || *svc != pgID {
		t.Fatalf("postgres item service %v", svc)
	}
	var state string
	_ = w.pool.QueryRow(ctx, `select state from import_items where move_id = $1 and key = 'compose:c1'`, w.move.ID).Scan(&state)
	if state != "stays" {
		t.Fatalf("unpaired item state %q", state)
	}
	var fromLast bool
	_ = w.pool.QueryRow(ctx, `select coalesce((becomes ->> 'FromLastBuild')::boolean, false) from import_items where move_id = $1 and key = 'application:a1'`, w.move.ID).Scan(&fromLast)
	if fromLast {
		t.Fatal("an application paired with a part built from Git would copy Dokploy's image")
	}
	m, _ := GetMove(ctx, w.pool, w.ws, w.move.ID)
	if m.ProjectID == nil || *m.ProjectID != w.project {
		t.Fatalf("move project %v", m.ProjectID)
	}
	// Review C1: the app's PostgreSQL takes Dokploy's user and database,
	// so the copy is restored where the app reads.
	var user, dbname string
	_ = w.pool.QueryRow(ctx, `select settings -> 'database' ->> 'user', settings -> 'database' ->> 'dbName' from services where id = $1`, pgID).Scan(&user, &dbname)
	if user != "telema" || dbname != "telema" {
		t.Fatalf("postgres part user %q database %q, want telema", user, dbname)
	}
}

// Review C2: a Dokploy database Stackstead does not run (postgis, say: it
// comes over as an app) cannot fill a database part.
func TestAttachRefusesAnUnmanagedDatabase(t *testing.T) {
	w := newAWorld(t)
	if err := w.attach(t, w.move, map[string]string{"postgres:pg": pgID.String()}); err == nil || !strings.Contains(err.Error(), "cannot take") {
		t.Fatalf("err = %v", err)
	}
}

// Review I5: a second move cannot pair with an app another move has paired,
// even before it copies.
func TestAttachRefusedWhileAnotherIsPaired(t *testing.T) {
	w := newAWorld(t)
	if _, err := w.pool.Exec(context.Background(), `update import_moves set project_id = $2 where id = $1`, w.move.ID, w.project); err != nil {
		t.Fatal(err)
	}
	second := w.newMove(t)
	if err := w.attach(t, second, map[string]string{"redis:r1": redisID.String()}); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("err = %v", err)
	}
}

// Review I2: an application's volume fills the part's volume at the same
// mount path; one with no such volume is said and not copied.
func TestAttachVolumesByMountPath(t *testing.T) {
	w := newAWorld(t)
	ctx := context.Background()
	_, _ = w.pool.Exec(ctx, `update services set settings = '{"volumes": [{"name": "web-uploads", "path": "/app/uploads"}]}' where id = $1`, webID)
	rep := Report{Items: []Item{{Key: "application:a1", Kind: "application", Name: "telema-web", Grade: Comes, Becomes: Becomes{Kind: "app",
		Volumes: []VolumePlan{{Name: "telema-web-1", MountPath: "/app/uploads", FromName: "telema-uploads"}, {Name: "telema-web-2", MountPath: "/tmp/cache", FromName: "cache"}}}}}}
	tx, _ := w.pool.Begin(ctx)
	if err := attachTo(ctx, tx, w.box, w.move, rep, map[string]string{"application:a1": webID.String()}, nil); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	var becomes []byte
	var note string
	_ = w.pool.QueryRow(ctx, `select becomes, note from import_items where key = 'application:a1'`).Scan(&becomes, &note)
	if !strings.Contains(string(becomes), `"web-uploads"`) || strings.Contains(string(becomes), "cache") || !strings.Contains(note, "/tmp/cache") {
		t.Fatalf("becomes %s note %q", becomes, note)
	}
}

func TestAttachRefusesTwoOntoOne(t *testing.T) {
	w := newAWorld(t)
	err := w.attach(t, w.move, map[string]string{"application:a1": webID.String(), "application:a2": webID.String()})
	if err == nil || !strings.Contains(err.Error(), "web takes one") {
		t.Fatalf("err = %v", err)
	}
	if err := w.attach(t, w.move, map[string]string{"redis:r1": pgID.String()}); err == nil || !strings.Contains(err.Error(), "cannot take") {
		t.Fatalf("kind err = %v", err)
	}
}

func TestAttachOnlyOnce(t *testing.T) {
	w := newAWorld(t)
	if _, err := w.pool.Exec(context.Background(), `update import_moves set project_id = $2, state = 'copying' where id = $1`, w.move.ID, w.project); err != nil {
		t.Fatal(err)
	}
	second := w.newMove(t)
	if err := w.attach(t, second, map[string]string{"postgres:d1": pgID.String()}); err == nil || !strings.Contains(err.Error(), "already") {
		t.Fatalf("err = %v", err)
	}
}

func TestAttachTargetsTheAppsServer(t *testing.T) {
	w := newAWorld(t)
	ctx := context.Background()
	got, err := intoTarget(ctx, w.pool, w.ws, w.project, uuid.Nil)
	if err != nil || got != w.server {
		t.Fatalf("target %v %v", got, err)
	}
	if _, err := intoTarget(ctx, w.pool, w.ws, w.project, uuid.New()); err == nil || !strings.Contains(err.Error(), "runs on apps-01") {
		t.Fatalf("err = %v", err)
	}
}

// #1306 step 1: an import into an app fills its production copy, not its
// oldest one, and copies to that copy's server.
func TestAttachFillsTheProductionCopy(t *testing.T) {
	w := newAWorld(t)
	ctx := context.Background()
	other, env, web := uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'live-01', '198.51.100.21')`, []any{other, w.ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id, created_at) values ($1, $2, $3, 'live', $4, now() + interval '1 hour')`, []any{env, w.ws, w.project, other}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings) values ($1, $2, $3, 'app', 'site', '', '{}')`, []any{web, w.ws, env}},
		{`update projects set production_env_id = $2 where id = $1`, []any{w.project, env}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	parts, err := AppParts(ctx, w.pool, w.ws, w.project)
	if err != nil || len(parts) != 1 || parts[0].ServiceID != web {
		t.Fatalf("parts %+v %v, want the live copy's site", parts, err)
	}
	if got, err := intoTarget(ctx, w.pool, w.ws, w.project, uuid.Nil); err != nil || got != other {
		t.Fatalf("target %v %v, want live-01", got, err)
	}
}
