// Tests for list_backup_runs and stackstead_version (#1952, #1903): what
// is wrong with backups across servers, in one answer, narrowed to the apps
// the caller may see; and Stackstead's own version and the update that is ready.
package investigate_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/investigate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

func (w *world) storage(t *testing.T) uuid.UUID {
	t.Helper()
	id := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed)
		values ($1, $2, 'B2', 'e', 'b', 'k', '\x00')`, id, w.ws); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *world) run(t *testing.T, svc, storage uuid.UUID, part, status, reason string, queued time.Time) {
	t.Helper()
	var started, finished *time.Time
	switch status {
	case "running":
		started = &queued
	case "failed", "skipped", "succeeded":
		started, finished = &queued, &queued
	}
	if _, err := w.pool.Exec(context.Background(), `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, reason, queued_at, started_at, finished_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`, uuid.New(), w.ws, svc, storage, w.server, part, status, reason, queued, started, finished); err != nil {
		t.Fatal(err)
	}
}

func TestListBackupRunsAcrossServersOnlyVisible(t *testing.T) {
	w := newWorld(t)
	st := w.storage(t)
	reason := "Skipped: the server was busy or offline for over 2 hours, so this backup did not start."
	w.run(t, w.web, st, "volumes", "skipped", reason, w.now.Add(-time.Hour))
	w.run(t, w.other, st, "volumes", "skipped", reason, w.now.Add(-time.Hour))
	w.run(t, w.other, st, "database", "failed", "dump failed for b-web", w.now.Add(-2*time.Hour))
	w.run(t, w.web, st, "settings", "running", "", w.now.Add(-time.Minute))
	w.run(t, w.other, st, "settings", "queued", "", w.now)
	w.run(t, w.web, st, "database", "succeeded", "", w.now.Add(-3*time.Hour))

	out, err := w.ask(owner, all, "list_backup_runs", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(out["runs"].([]any)); n != 6 {
		t.Fatalf("an owner reads %d runs, want 6", n)
	}
	groups := out["byReason"].([]any)
	if len(groups) != 2 {
		t.Fatalf("byReason = %v; want the shared skip reason and the one failure", groups)
	}
	if g := groups[0].(map[string]any); g["parts"].(float64) != 2 || len(g["services"].([]any)) != 2 || g["untrusted_reason"] != reason {
		t.Fatalf("the biggest group = %v; want both parts under one reason", g)
	}
	now := out["now"].([]any)
	if len(now) != 1 || now[0].(map[string]any)["server"] != "main-01" || now[0].(map[string]any)["waiting"].(float64) != 1 || len(now[0].(map[string]any)["running"].([]any)) != 1 {
		t.Fatalf("now = %v", now)
	}

	// A developer limited to app A reads A's runs only, and nothing that names B.
	out, err = w.ask(w.dev, all, "list_backup_runs", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "b-web") || strings.Contains(string(raw), "dump failed") {
		t.Fatalf("a developer limited to A reads %s", raw)
	}
	if n := len(out["runs"].([]any)); n != 3 {
		t.Fatalf("a developer reads %d runs, want A's 3", n)
	}
	if now := out["now"].([]any); len(now) != 1 || now[0].(map[string]any)["waiting"].(float64) != 0 {
		t.Fatalf("now = %v; B's queued run is not A's to see", now)
	}
	if _, err := w.ask(w.dev, all, "list_backup_runs", map[string]any{"service": w.other.String()}); err == nil {
		t.Fatal("another project's service is not found")
	}
	if _, err := w.ask(owner, all, "list_backup_runs", map[string]any{"status": "bogus"}); err == nil {
		t.Fatal("an unknown status is refused")
	}
	out, _ = w.ask(owner, all, "list_backup_runs", map[string]any{"status": "failed"})
	if n := len(out["runs"].([]any)); n != 1 {
		t.Fatalf("failed runs = %d, want 1", n)
	}
}

// A skip reason that names an app the person may not see says so in plain words (#1952).
func TestListBackupRunsHidesReasonNamingOtherApps(t *testing.T) {
	w := newWorld(t)
	st := w.storage(t)
	w.run(t, w.web, st, "volumes", "skipped", "Skipped: b-web's database base backup had been running on main-01 since 03:00 UTC", w.now.Add(-time.Hour))
	out, err := w.ask(w.dev, all, "list_backup_runs", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	if strings.Contains(string(raw), "b-web") || !strings.Contains(string(raw), "Skipped: another app's database base backup had been running on main-01 since 03:00 UTC") {
		t.Fatalf("a developer limited to A reads %s", raw)
	}
	// A failure that happens to name another app is not a skip behind a job: it stays whole.
	w.run(t, w.web, st, "database", "failed", "could not reach b-web", w.now.Add(-2*time.Hour))
	if out, _ = w.ask(w.dev, all, "list_backup_runs", map[string]any{"status": "failed"}); !strings.Contains(string(mustJSON(out)), "could not reach b-web") {
		t.Fatalf("a failed run's reason was reworded: %s", mustJSON(out))
	}
	out, _ = w.ask(owner, all, "list_backup_runs", map[string]any{})
	if raw, _ := json.Marshal(out); !strings.Contains(string(raw), "b-web's database base backup") {
		t.Fatalf("an owner reads %s; the reason stays whole", raw)
	}
}

func mustJSON(v any) []byte { b, _ := json.Marshal(v); return b }

func TestListAlertsGroupGivesIDAndVisibleParts(t *testing.T) {
	w := newWorld(t)
	st := w.storage(t)
	reason := "Skipped: b-web's database base backup had been running on main-01 since 03:00 UTC"
	w.run(t, w.web, st, "volumes", "skipped", reason, w.now)
	w.run(t, w.other, st, "volumes", "skipped", reason, w.now)
	id := uuid.New()
	if _, err := w.pool.Exec(context.Background(), `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo, detail, server_id, cause_strength, cause_text)
		values ($1, $2, 'backup-group', 'server', $3, 'main-01', 'action', $4, 't', 'w', 'x', 'y', $5, $6, 'known', $5)`,
		id, w.ws, uuid.New(), w.now.Add(-time.Hour), reason, w.server); err != nil {
		t.Fatal(err)
	}
	read := func(a actions.Actor) map[string]any {
		out, err := w.ask(a, all, "list_alerts", map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		return out["alerts"].([]any)[0].(map[string]any)
	}
	got := read(w.dev)
	if got["id"] != id.String() || got["server"] != "main-01" {
		t.Fatalf("alert = %v; want its id and server", got)
	}
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), "b-web") || len(got["parts"].([]any)) != 1 {
		t.Fatalf("a developer limited to A reads %s", raw)
	}
	if !strings.HasPrefix(got["title"].(string), "Backups skipped") || !strings.Contains(got["untrusted_cause"].(string), "Skipped: another app's database base backup") {
		t.Fatalf("title %q, cause %q; a skip stays a skip with the other app unnamed", got["title"], got["untrusted_cause"])
	}
	if parts := read(owner)["parts"].([]any); len(parts) != 2 {
		t.Fatalf("an owner reads %v; want the whole group", parts)
	}
}

// #1958: asked about one part, list_alerts gives the grouped backup alert that
// holds it, and not a group on the same server that does not.
func TestListAlertsForOnePartGivesItsGroup(t *testing.T) {
	w := newWorld(t)
	st := w.storage(t)
	reason := "Skipped: the server was busy."
	w.run(t, w.web, st, "volumes", "skipped", reason, w.now)
	if _, err := w.pool.Exec(context.Background(), `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo, detail, server_id)
		values ($1, $2, 'backup-group', 'server', $3, 'main-01', 'action', $4, 't', 'w', 'x', 'y', $5, $6)`,
		uuid.New(), w.ws, uuid.New(), w.now.Add(-time.Hour), reason, w.server); err != nil {
		t.Fatal(err)
	}
	count := func(svc uuid.UUID) int {
		out, err := w.ask(owner, all, "list_alerts", map[string]any{"service": svc.String()})
		if err != nil {
			t.Fatal(err)
		}
		return len(out["alerts"].([]any))
	}
	if n := count(w.web); n != 1 {
		t.Fatalf("asked about web: %d alerts; want its group", n)
	}
	if n := count(w.other); n != 0 {
		t.Fatalf("asked about a part not in the group: %d alerts; want none", n)
	}
}

func TestStacksteadVersion(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	checked := w.now.Add(-time.Hour)
	st := update.State{Running: "1.14.3", Channel: "final", CheckedAt: &checked, Auto: true,
		Offer: &update.Manifest{Version: "1.14.4", Date: "2026-12-12", Changelog: "Fixes the thing."},
		Last:  &update.Result{Version: "1.14.3", From: "1.14.2", Outcome: "updated", At: checked, Output: "SECRET INSTALLER OUTPUT"}}
	reg := actions.NewRegistry(w.pool)
	investigate.Register(reg, investigate.Deps{Pool: w.pool, Box: w.box, Now: func() time.Time { return w.now },
		Update: func(context.Context) (update.State, error) { return st, nil }})
	if _, err := w.pool.Exec(ctx, `update servers set agent_version = '1.14.2' where id = $1`, w.server); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name, public_ip, agent_version) values ($1, $2, 'hidden-01', '198.51.100.10', '1.14.3')`, uuid.New(), w.ws); err != nil {
		t.Fatal(err)
	}
	ask := func(a actions.Actor) map[string]any {
		out, err := reg.Ask(ctx, "stackstead_version", actions.Call{Actor: a, WorkspaceID: w.ws, Input: []byte(`{}`), Scope: all})
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(out)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
	admin := owner
	admin.InstanceAdmin = true
	got := ask(admin)
	if got["running"] != "1.14.3" || got["readyVersion"] != "1.14.4" || got["newerReady"] != true || got["channel"] != "final" || got["checkedAt"] == nil || got["untrusted_release_notes"] != "Fixes the thing." {
		t.Fatalf("an instance admin reads %v", got)
	}
	if last := got["lastUpdate"].(map[string]any); last["outcome"] != "updated" {
		t.Fatalf("lastUpdate = %v", last)
	}
	if raw, _ := json.Marshal(got); strings.Contains(string(raw), "SECRET INSTALLER OUTPUT") {
		t.Fatalf("the installer's output is not for the model: %s", raw)
	}
	helpers := got["helpers"].([]any)
	if len(helpers) != 1 || helpers[0].(map[string]any)["server"] != "main-01" || helpers[0].(map[string]any)["behind"] != true {
		t.Fatalf("helpers = %v; want only the server that runs something the caller sees, behind", helpers)
	}
	dev := ask(w.dev)
	if dev["newerReady"] != true || dev["running"] != "1.14.3" {
		t.Fatalf("a developer reads %v", dev)
	}
	for _, k := range []string{"readyVersion", "readyDate", "checkedAt", "channel", "untrusted_release_notes", "lastUpdate", "autoUpdate"} {
		if _, ok := dev[k]; ok {
			t.Fatalf("a person who is not an instance admin reads %s", k)
		}
	}
}

// A person who sees none of a group's apps is not told how many parts it holds (#1952).
func TestListAlertsGroupCountsOnlyVisibleParts(t *testing.T) {
	w := newWorld(t)
	st := w.storage(t)
	reason := "Skipped: the server was busy or offline for over 2 hours, so this backup did not start."
	w.run(t, w.other, st, "volumes", "skipped", reason, w.now)
	if _, err := w.pool.Exec(context.Background(), `insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, title, what, matters, todo, detail, server_id)
		values ($1, $2, 'backup-group', 'server', $3, 'main-01', 'action', $4, 't', 'w', 'x', 'y', $5, $6)`,
		uuid.New(), w.ws, uuid.New(), w.now.Add(-time.Hour), reason, w.server); err != nil {
		t.Fatal(err)
	}
	out, err := w.ask(w.dev, all, "list_alerts", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if raw := mustJSON(out); strings.Contains(string(raw), "1 part") || strings.Contains(string(raw), "app") {
		t.Fatalf("a developer who sees none of the group reads %s", raw)
	}
}

// The reason is text stored when the skip happened: renaming or deleting the app it names
// later must not make it readable (#1952).
func TestListBackupRunsReasonOfRenamedOrDeletedApp(t *testing.T) {
	for _, how := range []string{"rename", "delete"} {
		t.Run(how, func(t *testing.T) {
			w := newWorld(t)
			st := w.storage(t)
			w.run(t, w.web, st, "volumes", "skipped", "Skipped: b-web's database base backup had been running on main-01 since 03:00 UTC", w.now.Add(-time.Hour))
			q := `update services set name = 'shop' where id = $1`
			if how == "delete" {
				q = `delete from services where id = $1`
			}
			if _, err := w.pool.Exec(context.Background(), q, w.other); err != nil {
				t.Fatal(err)
			}
			out, err := w.ask(w.dev, all, "list_backup_runs", map[string]any{})
			if err != nil {
				t.Fatal(err)
			}
			if raw := mustJSON(out); strings.Contains(string(raw), "b-web") || !strings.Contains(string(raw), "another app's database base backup") {
				t.Fatalf("a developer limited to A reads %s", raw)
			}
		})
	}
}

// Names that contain each other: only an exact name of an app the reader sees stays (#1952).
func TestListBackupRunsNameBoundaries(t *testing.T) {
	w := newWorld(t)
	st := w.storage(t)
	ctx := context.Background()
	// A's service is "web"; B's is "b-web": a reason naming "b-web" must not be kept because "web" is visible.
	if _, err := w.pool.Exec(ctx, `update services set name = 'web' where id = $1`, w.web); err != nil {
		t.Fatal(err)
	}
	w.run(t, w.web, st, "volumes", "skipped", "Skipped: b-web's database base backup had been running on main-01 since 03:00 UTC", w.now.Add(-time.Hour))
	w.run(t, w.web, st, "database", "skipped", "Skipped: web's database base backup had been running on main-01 since 03:00 UTC", w.now.Add(-2*time.Hour))
	out, _ := w.ask(w.dev, all, "list_backup_runs", map[string]any{})
	raw := string(mustJSON(out))
	if strings.Contains(raw, "b-web") || !strings.Contains(raw, "Skipped: web's database base backup") || !strings.Contains(raw, "Skipped: another app's database base backup") {
		t.Fatalf("a developer limited to A reads %s", raw)
	}
	// The reverse: A's service is "b-web", B's is "web": a reason naming "web" is hidden.
	if _, err := w.pool.Exec(ctx, `update services set name = 'b-web' where id = $1`, w.web); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update services set name = 'web' where id = $1`, w.other); err != nil {
		t.Fatal(err)
	}
	out, _ = w.ask(w.dev, all, "list_backup_runs", map[string]any{})
	raw = string(mustJSON(out))
	if strings.Contains(raw, "Skipped: web's") || !strings.Contains(raw, "Skipped: b-web's database base backup") {
		t.Fatalf("a developer limited to A reads %s", raw)
	}
}
