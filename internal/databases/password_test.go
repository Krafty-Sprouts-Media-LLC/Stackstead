// Tests for changing an app's database password without cutting it off:
// the second user made and proved, the app started again with it, the
// first removed; when the start fails, the app back on the first user,
// which still works, and the second removed (Review Focus 2); admins and
// owners only, one change at a time, and no password in Activity.
package databases_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// restarter starts the app again: it records the address the app would
// start with, and fails when told to.
type restarter struct {
	w    *usersWorld
	t    *testing.T
	urls []string
	err  error
}

func (r *restarter) RestartWithVariables(_ context.Context, ws, id uuid.UUID, label string) error {
	if ws != r.w.ws || id != r.w.web || !strings.Contains(label, "new database user") {
		r.t.Errorf("restart %s %s %q", ws, id, label)
	}
	r.urls = append(r.urls, r.w.url(r.t))
	return r.err
}

// change asks for a password change as a and runs it to the end.
func (w *usersWorld) change(t *testing.T, a actions.Actor) error {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"databaseId": w.db, "serviceId": w.web})
	out, err := w.reg.Execute(context.Background(), "database.user.password", actions.Call{Actor: a, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		return err
	}
	w.u.ChangePassword(context.Background(), out.(databases.PasswordChange))
	return nil
}

func (w *usersWorld) activityText(t *testing.T) string {
	t.Helper()
	var all string
	_ = w.pool.QueryRow(context.Background(), `select coalesce(string_agg(summary || coalesce(detail::text, ''), ' | ' order by id), '') from activity`).Scan(&all)
	return all
}

func linkedWorld(t *testing.T) (*usersWorld, *restarter, string) {
	t.Helper()
	w := newUsersWorld(t)
	r := &restarter{w: w, t: t}
	w.u.Restart = r
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	old := w.url(t)
	if !strings.HasPrefix(old, "postgresql://shop_web:") {
		t.Fatalf("before = %s", old)
	}
	w.h.reset()
	return w, r, old
}

func TestPasswordChangeTakesTurns(t *testing.T) {
	w, r, old := linkedWorld(t)
	if err := w.change(t, admin); err != nil {
		t.Fatal(err)
	}
	if got := w.h.ops(); got != "make shop_web_b, prove shop_web_b, prove shop_web_b, drop shop_web" {
		t.Fatalf("jobs = %s", got)
	}
	newPw := w.h.jobs[0].Password
	if len(r.urls) != 1 || r.urls[0] != "postgresql://shop_web_b:"+newPw+"@orders-db:5432/app" || w.url(t) != r.urls[0] {
		t.Fatalf("the app started with %v, now %s", r.urls, w.url(t))
	}
	us := w.users(t)
	if len(us) != 1 || us[0].Name != "shop_web_b" || !us[0].Active || us[0].ProvedAt == nil {
		t.Fatalf("users = %+v", us)
	}
	oldPw := strings.TrimSuffix(strings.TrimPrefix(old, "postgresql://shop_web:"), "@orders-db:5432/app")
	all := w.activityText(t)
	for _, want := range []string{
		"Changing the password of shop_web, web’s user in orders-db: a second user takes over",
		"Changed the password: web now signs in as shop_web_b, with a new password. shop_web was removed.",
	} {
		if !strings.Contains(all, want) {
			t.Fatalf("activity lacks %q: %s", want, all)
		}
	}
	if strings.Contains(all, newPw) || strings.Contains(all, oldPw) {
		t.Fatal("a password reached Activity")
	}

	// The next change takes the first name back.
	w.h.reset()
	if err := w.change(t, admin); err != nil {
		t.Fatal(err)
	}
	if got := w.h.ops(); got != "make shop_web, prove shop_web, prove shop_web, drop shop_web_b" {
		t.Fatalf("second change = %s", got)
	}
	if us := w.users(t); len(us) != 1 || us[0].Name != "shop_web" {
		t.Fatalf("users = %+v", us)
	}
}

// Review Focus 2: the start fails half way; the app ends on the old user,
// which still works, and the new one is removed.
func TestPasswordChangeRestartFails(t *testing.T) {
	w, r, old := linkedWorld(t)
	r.err = errors.New("web did not pass its health check in 2 minutes")
	if err := w.change(t, admin); err != nil {
		t.Fatal(err)
	}
	if got := w.h.ops(); got != "make shop_web_b, prove shop_web_b, drop shop_web_b" {
		t.Fatalf("jobs = %s", got)
	}
	if w.url(t) != old {
		t.Fatalf("after a failed start the address is %s, want the old one", w.url(t))
	}
	if us := w.users(t); len(us) != 1 || us[0].Name != "shop_web" || !us[0].Active {
		t.Fatalf("users = %+v", us)
	}
	if all := w.activityText(t); !strings.Contains(all, "Could not start web again with the new password: web did not pass its health check in 2 minutes. web keeps signing in as shop_web, which still works. shop_web_b was removed.") {
		t.Fatalf("activity = %s", all)
	}
	// Nothing is left changing: another change may start.
	r.err = nil
	w.h.reset()
	if err := w.change(t, admin); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(w.url(t), "postgresql://shop_web_b:") {
		t.Fatalf("after a second try = %s", w.url(t))
	}
}

func TestPasswordChangeNewUserCannotSignIn(t *testing.T) {
	w, r, old := linkedWorld(t)
	w.h.signInErr = "password authentication failed"
	if err := w.change(t, admin); err != nil {
		t.Fatal(err)
	}
	if got := w.h.ops(); got != "make shop_web_b, prove shop_web_b, drop shop_web_b" || len(r.urls) != 0 || w.url(t) != old {
		t.Fatalf("jobs = %s, restarts %d, url %s", got, len(r.urls), w.url(t))
	}
	if all := w.activityText(t); !strings.Contains(all, "shop_web_b could not sign in from web’s network: password authentication failed. web keeps signing in as shop_web, which still works.") {
		t.Fatalf("activity = %s", all)
	}
}

func TestPasswordChangeLeavesAStrangersUserAlone(t *testing.T) {
	w, r, old := linkedWorld(t)
	w.h.taken["shop_web_b"] = true
	if err := w.change(t, admin); err != nil {
		t.Fatal(err)
	}
	if got := w.h.ops(); got != "make shop_web_b" || len(r.urls) != 0 || w.url(t) != old {
		t.Fatalf("jobs = %s", got)
	}
	if all := w.activityText(t); !strings.Contains(all, "orders-db already has a user named shop_web_b that Stackstead did not make, so it was left alone.") {
		t.Fatalf("activity = %s", all)
	}
}

func TestPasswordChangeWhoMay(t *testing.T) {
	w, _, _ := linkedWorld(t)
	dev := admin
	dev.Role = tenancy.RoleDeveloper
	if err := w.change(t, dev); err == nil {
		t.Fatal("a developer changed a password")
	}
	agent := admin
	agent.Kind = actions.ActorAssistant
	if err := w.change(t, agent); err == nil {
		t.Fatal("an assistant changed a password")
	}
	// One change at a time.
	raw, _ := json.Marshal(map[string]any{"databaseId": w.db, "serviceId": w.web})
	call := actions.Call{Actor: admin, WorkspaceID: w.ws, Input: raw}
	if _, err := w.reg.Execute(context.Background(), "database.user.password", call); err != nil {
		t.Fatal(err)
	}
	if _, err := w.reg.Execute(context.Background(), "database.user.password", call); err == nil || !strings.Contains(err.Error(), "is changing now") {
		t.Fatalf("a second change at once = %v", err)
	}
}

func TestLinkedUsersSaysWhoSignsInAsWhom(t *testing.T) {
	w, _, _ := linkedWorld(t)
	list, err := databases.LinkedUsers(context.Background(), w.pool, w.ws, w.db)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].PartName != "web" || list[0].User == nil || list[0].User.Name != "shop_web" || list[0].OwnAddress || list[0].Changing {
		t.Fatalf("list = %+v", list)
	}
	raw, _ := json.Marshal(list)
	if strings.Contains(string(raw), "assword") {
		t.Fatalf("a password in the list: %s", raw)
	}
}

// A user a change could not remove is removed once nothing runs with it.
func TestLeftBehindUserRemovedLater(t *testing.T) {
	w, _, _ := linkedWorld(t)
	w.h.mu.Lock()
	w.h.dropErr = "the server is busy"
	w.h.mu.Unlock()
	if err := w.change(t, admin); err != nil {
		t.Fatal(err)
	}
	if all := w.activityText(t); !strings.Contains(all, "shop_web could not be removed yet") {
		t.Fatalf("activity = %s", all)
	}
	w.h.mu.Lock()
	w.h.dropErr = ""
	w.h.mu.Unlock()
	w.h.reset()
	// The app's part was deployed again after the user stopped being used.
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, tag, status, started_by, started_at)
		values ($1, $2, $3, $4, $5, 'refresh', 'x', 'succeeded', 'Stackstead', now() + interval '1 second')`,
		uuid.Must(uuid.NewV7()), w.ws, w.env, w.web, []uuid.UUID{w.web}); err != nil {
		t.Fatal(err)
	}
	w.tick(t)
	if got := w.h.ops(); !strings.Contains(got, "drop shop_web") || strings.Contains(got, "drop shop_web_b") {
		t.Fatalf("jobs = %s", got)
	}
	if us := w.users(t); len(us) != 1 || us[0].Name != "shop_web_b" {
		t.Fatalf("users = %+v", us)
	}
}

// Review of #96: a MariaDB or MySQL password change makes its second user
// on the app's own database, which exists and holds its data. That make is
// on kept databases, so the check that a new link's database is new does
// not refuse it.
func TestPasswordChangeMySQLLike(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	r := &restarter{w: w, t: t}
	w.u.Restart = r
	_, _ = w.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', '{"engine":"mariadb","version":"12.3"}') where id = $1`, w.db)
	w.h.mu.Lock()
	w.h.dbs = map[string]bool{}
	w.h.mu.Unlock()
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	_ = w.url(t)
	if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err != nil {
		t.Fatal(err)
	}
	if !w.h.dbs["shop_web"] {
		t.Fatalf("the app's database was not made: %v", w.h.dbs)
	}
	w.h.reset()
	if err := w.change(t, admin); err != nil {
		t.Fatal(err)
	}
	if got := w.h.ops(); got != "make shop_web_b, prove shop_web_b, prove shop_web_b, drop shop_web" {
		t.Fatalf("jobs = %s; activity %s", got, w.activityText(t))
	}
	if j := w.h.jobs[0]; !j.KeptDatabases || len(j.Databases) != 1 || j.Databases[0] != "shop_web" {
		t.Fatalf("the second user's make = %+v", j)
	}
	if len(r.urls) != 1 || !strings.HasPrefix(r.urls[0], "mysql://shop_web_b:") || !strings.HasSuffix(r.urls[0], "/shop_web") {
		t.Fatalf("the app started with %v", r.urls)
	}
	if all := w.activityText(t); !strings.Contains(all, "Changed the password: web now signs in as shop_web_b") {
		t.Fatalf("activity: %s", all)
	}
}

// #1463 item 6, #1442 item 5: during a password change the user it replaces
// still exists, and copies still running sign in with it until it is
// removed. A restore or a move makes every such user again, not only the
// one in use, so those copies keep working.
func TestPartUsersIncludesTheUserAChangeReplaces(t *testing.T) {
	w, _, _ := linkedWorld(t)
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `update database_users set active = false, retired_at = now() where name = 'shop_web'`); err != nil {
		t.Fatal(err)
	}
	var db uuid.UUID
	if err := w.pool.QueryRow(ctx, `select database_id from database_users where name = 'shop_web'`).Scan(&db); err != nil {
		t.Fatal(err)
	}
	users, err := databases.PartUsers(ctx, w.pool, w.box, db)
	if err != nil {
		t.Fatal(err)
	}
	if len(users) != 1 || users[0].Name != "shop_web" || users[0].Password == "" {
		t.Fatalf("users made again = %+v, want shop_web with its password", users)
	}
}
