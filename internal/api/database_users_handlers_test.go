// Tests for a database's users through the control server: the list shows
// each linked app and no password; a password change is for admins and
// owners, answers at once and is handed to the background.
package api_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
)

type fakeDBUsers struct {
	done chan databases.PasswordChange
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
