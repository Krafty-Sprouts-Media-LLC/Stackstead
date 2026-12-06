// #1306 step 4d: a preview answers only at its Stackstead address, over
// HTTPS, behind the preview password (always for an outside pull request),
// and never to search engines.
package previews_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// routesOf are the routes the server sends for part svc.
func (fl *follow) routesOf(t *testing.T, svc uuid.UUID) []proto.Route {
	t.Helper()
	routes, err := domains.Routes(context.Background(), fl.pool, fl.srv, []proto.DesiredService{{ID: svc.String()}})
	if err != nil {
		t.Fatal(err)
	}
	return routes
}

func (fl *follow) hash(t *testing.T) string {
	t.Helper()
	var h string
	if err := fl.pool.QueryRow(context.Background(), `select password_hash from preview_rules where project_id = $1`, fl.project).Scan(&h); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestAddress_PreviewAsksItsPasswordAndIsNoindex(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	_, web := fl.copyOf(t, 12)
	if _, err := fl.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{port}', '80') where id = any($1)`, []uuid.UUID{web.ID, fl.web}); err != nil {
		t.Fatal(err)
	}
	// An own domain added to the copy by hand is never served (no own
	// domains on a preview).
	if _, err := fl.pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, 'pr.example.com')`, uuid.Must(uuid.NewV7()), fl.ws, web.ID); err != nil {
		t.Fatal(err)
	}
	r := fl.routesOf(t, web.ID)
	if len(r) != 1 || !slices.Equal(r[0].Hosts, []string{"web-pr-12.shop.app"}) || !r[0].ForceHTTPS || !r[0].NoIndex {
		t.Fatalf("routes %+v", r)
	}
	if r[0].BasicAuth == nil || r[0].BasicAuth.Username != "preview" || r[0].BasicAuth.PasswordHash != fl.hash(t) {
		t.Fatalf("the preview does not ask for its password: %+v", r[0].BasicAuth)
	}

	// The rule off: an inside pull request's preview is open, still noindex.
	fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "password": false})
	if r := fl.routesOf(t, web.ID); len(r) != 1 || r[0].BasicAuth != nil || !r[0].NoIndex {
		t.Fatalf("password off: %+v", r)
	}
	// An outside pull request's preview asks for it whatever the rule says.
	if _, err := fl.pool.Exec(ctx, `update previews set outside = true where number = 12`); err != nil {
		t.Fatal(err)
	}
	if r := fl.routesOf(t, web.ID); len(r) != 1 || r[0].BasicAuth == nil || r[0].BasicAuth.PasswordHash != fl.hash(t) {
		t.Fatalf("outside without the password: %+v", r)
	}
	// No password made: no route at all, never an open one.
	if _, err := fl.pool.Exec(ctx, `update preview_rules set password_hash = '' where project_id = $1`, fl.project); err != nil {
		t.Fatal(err)
	}
	if r := fl.routesOf(t, web.ID); len(r) != 0 {
		t.Fatalf("served without its password: %+v", r)
	}
	// An ordinary copy is untouched.
	if r := fl.routesOf(t, fl.web); len(r) == 0 || r[0].NoIndex {
		t.Fatalf("staging's routes: %+v", r)
	}
}

// Changing the password, or whether it is asked, tells the servers running
// the app's previews at once.
func TestAddress_PasswordChangeTellsTheServers(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	fl.pushed = nil
	out := fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "newPassword": true})
	if out["password"] == "" || !slices.Equal(fl.pushed, []uuid.UUID{fl.srv}) {
		t.Fatalf("new password: %v, told %v", out["password"], fl.pushed)
	}
	fl.pushed = nil
	fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "maxOpen": 2})
	if len(fl.pushed) != 0 {
		t.Fatalf("told for another rule: %v", fl.pushed)
	}
}
