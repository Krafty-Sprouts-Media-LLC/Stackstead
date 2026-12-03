// Tests for migration 00089 (review of #1221): what Add an app saved for the
// whole environment of an app it made is limited to the parts it made, so a
// part added later never reads it. Anything else is left as it is.
package variables_test

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// v7At is a version 7 id made at t.
func v7At(t time.Time) uuid.UUID {
	id := uuid.Must(uuid.NewV7())
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(t.UnixMilli()))
	copy(id[:6], ms[2:])
	return id
}

func TestMigration_AddAnAppValuesAreForItsParts(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 88); err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	made := time.Now().Add(-48 * time.Hour).Truncate(time.Microsecond)
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	server := id()
	exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, server, ws.ID)
	// app: made by Add an app; hand: a project made by hand.
	app, appEnv, hand, handEnv := id(), id(), id(), id()
	exec(`insert into projects (id, workspace_id, name, created_at) values ($1, $2, 'Shop', $3), ($4, $2, 'Hand', $3)`, app, ws.ID, made, hand)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id, created_at) values ($1, $2, $3, 'production', $4, $5), ($6, $2, $7, 'production', $4, $5)`,
		appEnv, ws.ID, app, server, made, handEnv, hand)
	exec(`insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary) values ($1, 'person', 'K', 'app.create', 'project', $2, 'Added the app Shop from me/shop on main-01: web, worker, postgres')`, ws.ID, app.String())
	// gone: made by Add an app, but its web was deleted and made again by hand.
	gone, goneEnv := id(), id()
	exec(`insert into projects (id, workspace_id, name, created_at) values ($1, $2, 'Gone', $3)`, gone, ws.ID, made)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id, created_at) values ($1, $2, $3, 'production', $4, $5)`, goneEnv, ws.ID, gone, server, made)
	exec(`insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary) values ($1, 'person', 'K', 'app.create', 'project', $2, 'Added the app Gone from me/gone on main-01: web, worker')`, ws.ID, gone.String())
	web, worker, db1, cron, handWeb := id(), id(), id(), id(), id()
	part := func(svc, env uuid.UUID, kind, name string, at time.Time) {
		exec(`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, created_at) values ($1, $2, $3, $4, $5, 'x', '1', '{}', $6)`, svc, ws.ID, env, kind, name, at)
	}
	part(web, appEnv, "app", "web", made)
	part(worker, appEnv, "app", "worker", made)
	part(db1, appEnv, "database", "postgres", made)
	part(cron, appEnv, "app", "cron", made.Add(time.Hour)) // New service, later
	part(handWeb, handEnv, "app", "web", made)
	part(id(), goneEnv, "app", "worker", made)
	part(id(), goneEnv, "app", "web", made.Add(time.Hour)) // made again by hand
	// The app's first deploy, 30 s after Add an app: a value after it is the person's.
	exec(`insert into deployments (id, workspace_id, environment_id, trigger, status, created_at) values ($1, $2, $3, 'dashboard', 'succeeded', $4)`, id(), ws.ID, appEnv, made.Add(30*time.Second))
	meta := `{"version":1,"expand":true}`
	variable := func(vid, env uuid.UUID, svc *uuid.UUID, name, next string, live *string) {
		exec(`insert into variables (id, workspace_id, environment_id, service_id, name, next, live) values ($1, $2, $3, $4, $5, $6, $7)`, vid, ws.ID, env, svc, name, next, live)
	}
	auth, later, own, handAuth, limited, deleted := v7At(made.Add(2*time.Second)), v7At(made.Add(time.Hour)), v7At(made.Add(time.Second)), v7At(made.Add(time.Second)), v7At(made.Add(time.Second)), v7At(made.Add(time.Second))
	live := meta
	variable(auth, appEnv, nil, "BETTER_AUTH_URL", meta, &live)                                       // Add an app's, deployed
	variable(later, appEnv, nil, "LOG_LEVEL", meta, nil)                                              // the person's, later
	variable(own, appEnv, &web, "PORT", meta, nil)                                                    // a part's own
	variable(handAuth, handEnv, nil, "BETTER_AUTH_URL", meta, nil)                                    // a project made by hand
	variable(limited, appEnv, nil, "SITE_URL", `{"version":1,"limitedTo":["`+web.String()+`"]}`, nil) // limited already
	exec(`insert into variables (id, workspace_id, environment_id, name, next, live) values ($1, $2, $3, 'GONE', null, $4)`, deleted, ws.ID, appEnv, meta)
	soon, goneAuth := v7At(made.Add(time.Minute)), v7At(made.Add(time.Second))
	variable(soon, appEnv, nil, "MAIL_FROM", meta, nil)            // the person's, after the first deploy
	variable(goneAuth, goneEnv, nil, "BETTER_AUTH_URL", meta, nil) // an app with a part made again

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	limitOf := func(vid uuid.UUID, col string) []string {
		t.Helper()
		var raw []byte
		if err := pool.QueryRow(ctx, `select `+col+` from variables where id = $1`, vid).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if raw == nil {
			return nil
		}
		var m struct {
			LimitedTo []string `json:"limitedTo"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		slices.Sort(m.LimitedTo)
		return m.LimitedTo
	}
	want := []string{web.String(), worker.String()}
	slices.Sort(want)
	for _, col := range []string{"next", "live"} {
		if got := limitOf(auth, col); !slices.Equal(got, want) {
			t.Errorf("BETTER_AUTH_URL %s limitedTo = %v, want the app's parts %v", col, got, want)
		}
	}
	for name, vid := range map[string]uuid.UUID{"LOG_LEVEL": later, "PORT": own, "hand BETTER_AUTH_URL": handAuth, "MAIL_FROM": soon, "gone BETTER_AUTH_URL": goneAuth} {
		if got := limitOf(vid, "next"); got != nil {
			t.Errorf("%s limitedTo = %v, want it left as it was", name, got)
		}
	}
	if got := limitOf(limited, "next"); !slices.Equal(got, []string{web.String()}) {
		t.Errorf("SITE_URL limitedTo = %v, want it left as it was", got)
	}
	if got := limitOf(deleted, "live"); got != nil {
		t.Errorf("GONE live limitedTo = %v, want a staged delete left as it was", got)
	}
}

// #1242: a part already in the app's deploy group is one of the app's parts,
// so the values Add an app limited to the parts it made reach it too.
func TestMigration_AppValuesReachPartsInItsGroup(t *testing.T) {
	ctx := context.Background()
	pool, err := db.Open(ctx, dbtest.URL(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.MigrateTo(ctx, pool, 89); err != nil {
		t.Fatal(err)
	}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	if err != nil {
		t.Fatal(err)
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	made := time.Now().Add(-48 * time.Hour).Truncate(time.Microsecond)
	id := func() uuid.UUID { return uuid.Must(uuid.NewV7()) }
	server, app, env, group := id(), id(), id(), id()
	exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, server, ws.ID)
	exec(`insert into projects (id, workspace_id, name, created_at) values ($1, $2, 'Shop', $3)`, app, ws.ID, made)
	exec(`insert into environments (id, workspace_id, project_id, name, server_id, created_at) values ($1, $2, $3, 'production', $4, $5)`, env, ws.ID, app, server, made)
	exec(`insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary) values ($1, 'person', 'K', 'app.create', 'project', $2, 'Added the app Shop from me/shop on main-01: web, worker')`, ws.ID, app.String())
	exec(`insert into deploy_groups (id, workspace_id, environment_id, name, created_at) values ($1, $2, $3, 'Shop', $4)`, group, ws.ID, env, made)
	web, worker, joined, cron := id(), id(), id(), id()
	part := func(svc uuid.UUID, name string, g *uuid.UUID, at time.Time) {
		exec(`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, group_id, created_at) values ($1, $2, $3, 'app', $4, 'x', '1', '{}', $5, $6)`, svc, ws.ID, env, name, g, at)
	}
	part(web, "web", &group, made)
	part(worker, "worker", &group, made)
	part(joined, "mailer", &group, made.Add(time.Hour)) // Add a part, then joined the group
	part(cron, "cron", nil, made.Add(time.Hour))        // New service, in no group
	made2 := []string{web.String(), worker.String()}
	slices.Sort(made2)
	limit := `{"version":1,"limitedTo":["` + made2[0] + `","` + made2[1] + `"]}`
	hand := `{"version":1,"limitedTo":["` + web.String() + `"]}`
	// Add an app made BETTER_AUTH_URL with the app; its id says so (00098).
	auth, byHand, staged := v7At(made.Add(time.Second)), id(), id()
	exec(`insert into variables (id, workspace_id, environment_id, name, next, live) values ($1, $2, $3, 'BETTER_AUTH_URL', $4, $4)`, auth, ws.ID, env, limit)
	exec(`insert into variables (id, workspace_id, environment_id, name, next, live) values ($1, $2, $3, 'SITE_URL', $4, null)`, byHand, ws.ID, env, hand)
	exec(`insert into variables (id, workspace_id, environment_id, name, next, live) values ($1, $2, $3, 'GONE', null, $4)`, staged, ws.ID, env, limit)
	// #1244: also limited to a part outside the app's group, so by hand.
	wider := id()
	exec(`insert into variables (id, workspace_id, environment_id, name, next, live) values ($1, $2, $3, 'WIDER', $4, null)`, wider, ws.ID, env,
		`{"version":1,"limitedTo":["`+web.String()+`","`+worker.String()+`","`+cron.String()+`"]}`)

	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	limitOf := func(vid uuid.UUID, col string) []string {
		t.Helper()
		var raw []byte
		if err := pool.QueryRow(ctx, `select `+col+` from variables where id = $1`, vid).Scan(&raw); err != nil {
			t.Fatal(err)
		}
		if raw == nil {
			return nil
		}
		var m struct {
			LimitedTo []string `json:"limitedTo"`
		}
		if err := json.Unmarshal(raw, &m); err != nil {
			t.Fatal(err)
		}
		slices.Sort(m.LimitedTo)
		return m.LimitedTo
	}
	want := []string{web.String(), worker.String(), joined.String()}
	slices.Sort(want)
	for _, col := range []string{"next", "live"} {
		if got := limitOf(auth, col); !slices.Equal(got, want) {
			t.Errorf("BETTER_AUTH_URL %s limitedTo = %v, want the group's parts %v (not the cron)", col, got, want)
		}
	}
	if got := limitOf(byHand, "next"); !slices.Equal(got, []string{web.String()}) {
		t.Errorf("SITE_URL limitedTo = %v, want a value limited by hand left as it was", got)
	}
	if got := limitOf(staged, "live"); !slices.Equal(got, made2) {
		t.Errorf("GONE live limitedTo = %v, want a staged delete left as it was", got)
	}
	// #1244: the values Add an app made are marked as the app's, staged and
	// live; a value limited by hand is not.
	forApp := func(vid uuid.UUID, col string) bool {
		t.Helper()
		var b *bool
		if err := pool.QueryRow(ctx, `select (`+col+`->>'forApp')::boolean from variables where id = $1`, vid).Scan(&b); err != nil {
			t.Fatal(err)
		}
		return b != nil && *b
	}
	if !forApp(auth, "next") || !forApp(auth, "live") {
		t.Errorf("BETTER_AUTH_URL is not marked as the app's value (next %v, live %v)", forApp(auth, "next"), forApp(auth, "live"))
	}
	for name, vid := range map[string]uuid.UUID{"SITE_URL": byHand, "WIDER": wider} {
		if forApp(vid, "next") {
			t.Errorf("%s, limited by hand, is marked as the app's value", name)
		}
	}

}
