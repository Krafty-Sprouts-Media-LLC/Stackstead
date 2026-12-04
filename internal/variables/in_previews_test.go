// #1306 [R6], decided by the owner on 2026-12-04 ("as proposed"): a secret
// reaches a preview only when it is marked "In previews". The switch is off
// by default, is never offered on the production copy, and turning it on
// widens who can read the value, so it needs the role that can reveal it.
package variables_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// staging gives the fixture's app a second copy, which is not production.
func (f *fixture) staging(t *testing.T) uuid.UUID {
	t.Helper()
	var project, srv uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `select project_id, server_id from environments where id = $1`, f.env).Scan(&project, &srv); err != nil {
		t.Fatal(err)
	}
	return f.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": project, "name": "staging", "serverId": srv})["id"].(uuid.UUID)
}

func (f *fixture) listed(t *testing.T, env uuid.UUID, name string) variables.Entry {
	t.Helper()
	list, err := variables.List(context.Background(), f.pool, f.box, as(tenancy.RoleOwner), f.ws, env)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range list {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("%s not listed", name)
	return variables.Entry{}
}

func TestInPreviews_OffByDefaultAndOnNeedsAnAdmin(t *testing.T) {
	f := setup(t)
	stg := f.staging(t)
	id := f.must(t, as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": stg, "name": "STRIPE_KEY", "value": "test-abcdefgh12345", "secret": true})["id"].(uuid.UUID)
	if f.listed(t, stg, "STRIPE_KEY").InPreviews {
		t.Fatal("a new secret is in previews")
	}
	if _, err := f.exec(as(tenancy.RoleDeveloper), "variable.in_previews", map[string]any{"id": id, "on": true}); err == nil {
		t.Fatal("a developer let a secret into previews")
	}
	f.must(t, as(tenancy.RoleAdmin), "variable.in_previews", map[string]any{"id": id, "on": true})
	if !f.listed(t, stg, "STRIPE_KEY").InPreviews {
		t.Fatal("not marked after an admin turned it on")
	}
	var said string
	_ = f.pool.QueryRow(context.Background(), `select summary from activity where action = 'variable.in_previews' order by at desc limit 1`).Scan(&said)
	if !strings.Contains(said, "STRIPE_KEY") || !strings.Contains(said, "previews") {
		t.Fatalf("activity = %q", said)
	}
	// Turning it off narrows who reads it: open to developers.
	f.must(t, as(tenancy.RoleDeveloper), "variable.in_previews", map[string]any{"id": id, "on": false})
	if f.listed(t, stg, "STRIPE_KEY").InPreviews {
		t.Fatal("still marked after a developer turned it off")
	}
}

func TestInPreviews_NeverOnProductionOrPlainValues(t *testing.T) {
	f := setup(t)
	stg := f.staging(t)
	// The fixture's first copy is production (marked by the first-copy trigger).
	prod := f.set(t, map[string]any{"name": "STRIPE_KEY", "value": "live-abcdefgh12345", "secret": true})
	if _, err := f.exec(as(tenancy.RoleOwner), "variable.in_previews", map[string]any{"id": prod, "on": true}); err == nil ||
		!strings.Contains(err.Error(), "Production") {
		t.Fatalf("production secret in previews: %v", err)
	}
	plain := f.must(t, as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": stg, "name": "LOG_LEVEL", "value": "debug"})["id"].(uuid.UUID)
	if _, err := f.exec(as(tenancy.RoleOwner), "variable.in_previews", map[string]any{"id": plain, "on": true}); err == nil {
		t.Fatal("a plain value was marked: plain values follow the pull request's trust, not this switch")
	}
}

// Whatever moves the mark, the copy it lands on keeps no secret in previews:
// here the production copy is deleted and the mark moves on by itself
// (review of step 2).
func TestInPreviews_LeavesWhenTheMarkArrivesAnyWay(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	stg := f.staging(t)
	id := f.must(t, as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": stg, "name": "STRIPE_KEY", "value": "test-abcdefgh12345", "secret": true})["id"].(uuid.UUID)
	f.must(t, as(tenancy.RoleAdmin), "variable.in_previews", map[string]any{"id": id, "on": true})
	for _, q := range []string{`delete from variables where environment_id = $1`, `delete from services where environment_id = $1`, `delete from environments where id = $1`} {
		if _, err := f.pool.Exec(ctx, q, f.env); err != nil {
			t.Fatal(err)
		}
	}
	var marked uuid.UUID
	var in bool
	_ = f.pool.QueryRow(ctx, `select p.production_env_id, v.in_previews from variables v join environments e on e.id = v.environment_id join projects p on p.id = e.project_id where v.id = $1`, id).Scan(&marked, &in)
	if marked != stg || in {
		t.Fatalf("mark %s, in previews %v: production's secret is in previews", marked, in)
	}
	// And the database refuses marking one of production's own.
	if _, err := f.pool.Exec(ctx, `update variables set in_previews = true where id = $1`, id); err == nil {
		t.Fatal("the database let a production secret into previews")
	}
}

// A secret made plain leaves previews, so making it a secret again never
// lets it back in unasked (review of step 2).
func TestInPreviews_LeavesWhenNoLongerASecret(t *testing.T) {
	f := setup(t)
	stg := f.staging(t)
	id := f.must(t, as(tenancy.RoleDeveloper), "variable.set", map[string]any{"environmentId": stg, "name": "TOKEN", "value": "abcdefgh12345678", "secret": true})["id"].(uuid.UUID)
	f.must(t, as(tenancy.RoleAdmin), "variable.in_previews", map[string]any{"id": id, "on": true})
	f.must(t, as(tenancy.RoleAdmin), "variable.set", map[string]any{"environmentId": stg, "name": "TOKEN", "value": "abcdefgh12345678", "secret": false})
	f.must(t, as(tenancy.RoleAdmin), "variable.set", map[string]any{"environmentId": stg, "name": "TOKEN", "value": "abcdefgh12345678", "secret": true})
	if f.listed(t, stg, "TOKEN").InPreviews {
		t.Fatal("back in previews without an admin turning it on")
	}
}
