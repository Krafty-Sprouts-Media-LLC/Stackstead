// Tests for a database's users through the control server: the list shows
// each linked app and no password; a password change is for admins and
// owners, answers at once and is handed to the background.
package api_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

type fakeDBUsers struct {
	done    chan databases.PasswordChange
	retried []uuid.UUID
	retry   error
	given   []uuid.UUID
	giveErr error
}

func (f *fakeDBUsers) Retry(_ context.Context, _, _, app uuid.UUID) error {
	f.retried = append(f.retried, app)
	return f.retry
}

func (f *fakeDBUsers) Give(_ context.Context, _, _, app uuid.UUID) error {
	f.given = append(f.given, app)
	return f.giveErr
}

func (f *fakeDBUsers) ChangePassword(_ context.Context, pc databases.PasswordChange) {
	f.done <- pc
}

func TestDatabaseUsersThroughTheServer(t *testing.T) {
	users := &fakeDBUsers{done: make(chan databases.PasswordChange, 1)}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.DBUsers = users })
	c, ws := e.admin()
	_, env, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/link", map[string]any{"serviceIds": []string{web}}); code != 200 {
		t.Fatalf("link = %d %v", code, out)
	}
	code, out := e.do(c, "GET", base+"/databases/"+db+"/users", nil)
	list, _ := out["users"].([]any)
	if code != 200 || len(list) != 1 || list[0].(map[string]any)["user"] != nil {
		t.Fatalf("users = %d %v", code, out)
	}
	// No user yet: nothing to change.
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/users/"+web+"/password", nil); code != 422 {
		t.Fatalf("change with no user = %d %v", code, out)
	}
	ctx := context.Background()
	if _, err := e.deps.Pool.Exec(ctx, `insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed, made_at, proved_at)
		values ($1, $2, $3, $4, 'shop_web', '\x00', now(), now())`, uuid.Must(uuid.NewV7()), ws, db, web); err != nil {
		t.Fatal(err)
	}
	_, out = e.do(c, "GET", base+"/databases/"+db+"/users", nil)
	if raw := strings.ToLower(toJSON(out)); !strings.Contains(raw, `"name":"shop_web"`) || strings.Contains(raw, "password") {
		t.Fatalf("users = %s", raw)
	}

	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "POST", base+"/databases/"+db+"/users/"+web+"/password", nil); code != 403 {
		t.Fatalf("developer = %d", code)
	}
	code, out = e.do(c, "POST", base+"/databases/"+db+"/users/"+web+"/password", nil)
	if code != 202 || out["user"] != "shop_web" {
		t.Fatalf("change = %d %v", code, out)
	}
	if pc := <-users.done; pc.Name != "shop_web" || pc.DBName != "app-db" {
		t.Fatalf("handed over %+v", pc)
	}
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/users/"+web+"/password", nil); code != 422 || !strings.Contains(toJSON(out), "is changing now") {
		t.Fatalf("a second change at once = %d %v", code, out)
	}
}

func toJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// Try again (#909): admins and owners only, for a part that is linked; it
// answers when the try is over, with the reason when it failed.
func TestDatabaseUserTryAgain(t *testing.T) {
	users := &fakeDBUsers{done: make(chan databases.PasswordChange, 1)}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.DBUsers = users })
	c, ws := e.admin()
	_, env, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	url := base + "/databases/" + db + "/users/" + web + "/retry"
	if code, out := e.do(c, "POST", url, nil); code != 422 {
		t.Fatalf("not linked = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/link", map[string]any{"serviceIds": []string{web}}); code != 200 {
		t.Fatalf("link = %d %v", code, out)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "POST", url, nil); code != 403 {
		t.Fatalf("developer = %d", code)
	}
	if code, out := e.do(c, "POST", url, nil); code != 200 || out["ok"] != true || len(users.retried) != 1 || users.retried[0].String() != web {
		t.Fatalf("try again = %d %v %v", code, out, users.retried)
	}
	users.retry = errors.New("The database did not accept the user's password.")
	if code, out := e.do(c, "POST", url, nil); code != 200 || out["ok"] != false || !strings.Contains(toJSON(out), "did not accept") {
		t.Fatalf("a failed try = %d %v", code, out)
	}
}

// The variables list a part gets says which values Stackstead set for it,
// so the app's Overview counts them (#909: it always said 0).
func TestServiceVariablesListWhatStacksteadSets(t *testing.T) {
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.Automatic = func(context.Context, db.Querier, services.Service) (map[string]variables.Automatic, error) {
			return map[string]variables.Automatic{"DATABASE_URL": {Value: "postgresql://x", Secret: true}}, nil
		}
	})
	c, ws := e.admin()
	_, _, web, _ := e.project(t, c, ws)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+web+"/variables", nil)
	if code != 200 || !strings.Contains(toJSON(out), `"name":"DATABASE_URL"`) || !strings.Contains(toJSON(out), `"source":"automatic"`) {
		t.Fatalf("variables = %d %v", code, out)
	}
}

// Giving to the data role records how it went (#1395 item 4): the action's own
// row only says it started, so a line follows for the end, worked or not.
func TestDatabaseUserGiveRecordsTheOutcome(t *testing.T) {
	users := &fakeDBUsers{done: make(chan databases.PasswordChange, 1)}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.DBUsers = users })
	c, ws := e.admin()
	_, env, web, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, d := e.do(c, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "app-db", "engine": "postgres", "version": "18"})
	db := d["id"].(string)
	if code, out := e.do(c, "POST", base+"/databases/"+db+"/link", map[string]any{"serviceIds": []string{web}}); code != 200 {
		t.Fatalf("link = %d %v", code, out)
	}
	if _, err := e.deps.Pool.Exec(context.Background(), `insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed, made_at, proved_at)
		values ($1, $2, $3, $4, 'shop_web', '\x00', now(), now())`, uuid.Must(uuid.NewV7()), ws, db, web); err != nil {
		t.Fatal(err)
	}
	url := base + "/databases/" + db + "/users/" + web + "/give"
	lines := func() []string {
		rows, err := e.deps.Pool.Query(context.Background(), `select summary from activity where workspace_id = $1 and action = 'database.user.give' order by at, id`, ws)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var x string
			if err := rows.Scan(&x); err != nil {
				t.Fatal(err)
			}
			out = append(out, x)
		}
		return out
	}

	if code, out := e.do(c, "POST", url, nil); code != 200 || out["ok"] != true {
		t.Fatalf("give = %d %v", code, out)
	}
	got := lines()
	if len(got) != 2 || !strings.HasPrefix(got[0], "Started giving") || !strings.HasPrefix(got[1], "Gave what") {
		t.Fatalf("a give that worked left %q", got)
	}

	users.giveErr = errors.New("the server did not answer")
	if code, out := e.do(c, "POST", url, nil); code != 200 || out["ok"] != false {
		t.Fatalf("a failed give = %d %v", code, out)
	}
	got = lines()
	if len(got) != 4 || !strings.HasPrefix(got[2], "Started giving") || !strings.HasPrefix(got[3], "Could not give") || !strings.Contains(got[3], "the server did not answer") {
		t.Fatalf("a give that failed left %q", got)
	}
}

// #1463 item 4: looking at a part's variables changes nothing. Filling in
// what Stackstead sets can record a database user for a link; the look
// does it in a transaction that is rolled back.
func TestServiceVariablesLookWritesNothing(t *testing.T) {
	var ws string
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.Automatic = func(ctx context.Context, q db.Querier, _ services.Service) (map[string]variables.Automatic, error) {
			if _, err := q.Exec(ctx, `update workspaces set name = 'written by a look' where id = $1`, ws); err != nil {
				return nil, err
			}
			return map[string]variables.Automatic{"DATABASE_URL": {Value: "mysql://x", Secret: true}}, nil
		}
	})
	c, w := e.admin()
	ws = w
	_, _, web, _ := e.project(t, c, ws)
	if code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+web+"/variables", nil); code != 200 || !strings.Contains(toJSON(out), `"name":"DATABASE_URL"`) {
		t.Fatalf("variables = %d %v", code, out)
	}
	var name string
	if err := e.deps.Pool.QueryRow(context.Background(), `select name from workspaces where id = $1`, ws).Scan(&name); err != nil || name == "written by a look" {
		t.Fatalf("the look wrote: workspace name %q (%v)", name, err)
	}
}
