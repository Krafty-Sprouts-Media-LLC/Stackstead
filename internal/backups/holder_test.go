package backups_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// A skipped backup's reason names what held the slot; a reader who cannot see
// that app reads "another app's" instead: an allow-list, so a name stays hidden
// after its service was renamed or deleted.
func TestHideHolder(t *testing.T) {
	const tail = " had been running on biokpo since 03:00 UTC, so this backup could not start."
	held := func(who, what string) string { return "Skipped: " + who + "'s " + what + tail }
	hidden := func(what string) string { return "Skipped: another app's " + what + tail }
	shop := map[string]bool{"shop": true}
	cases := []struct {
		name    string
		in      string
		visible map[string]bool
		want    string
	}{
		{"an owner reads it as stored", held("ingenuary", "database base backup"), nil, held("ingenuary", "database base backup")},
		{"a reader who sees the holder", held("shop", "backup"), shop, held("shop", "backup")},
		{"a reader who does not", held("ingenuary", "database base backup"), shop, hidden("database base backup")},
		{"renamed or deleted after the skip: no visible service has the name", held("old-name", "backup"), shop, hidden("backup")},
		{"removal of a database's old changes, hidden", held("ingenuary", "removal of a database's old changes"), shop, hidden("removal of a database's old changes")},
		{"removal of a database's old changes, visible", held("shop", "removal of a database's old changes"), shop, held("shop", "removal of a database's old changes")},
		{"no name", "Skipped: a removal of a database's old changes" + tail, shop, "Skipped: a removal of a database's old changes" + tail},
		{"embedded", "The last try: " + held("ingenuary", "backup"), shop, "The last try: " + hidden("backup")},
	}
	for _, c := range cases {
		if got := backups.HideHolder(c.in, c.visible); got != c.want {
			t.Errorf("%s: read %q; want %q", c.name, got, c.want)
		}
	}
}

// A developer limited to another app reads "another app's" in the runs and the
// coverage; an owner reads the name; a hidden service renamed since still reads
// "another app's".
func TestSkippedReasonNamesNoHiddenApp(t *testing.T) {
	h := newHolderWorld(t)
	ctx := context.Background()
	st := h.storage(t, "b2")
	const held = "Skipped: shop-web's backup had been running on main-01 since 03:00 UTC, so this backup could not start."
	r := backups.Run{WorkspaceID: h.ws, ServiceID: h.blog, StorageID: st.ID, ServerID: h.server, Part: "volumes", Trigger: "schedule"}
	if _, err := backups.QueueRun(ctx, h.pool, &r); err != nil {
		t.Fatal(err)
	}
	if err := backups.FinishRun(ctx, h.pool, r.ID, backups.RunSkipped, held, "", 0); err != nil {
		t.Fatal(err)
	}
	read := func(a actions.Actor) string {
		rs, err := backups.RunsFor(ctx, h.pool, h.ws, a, backups.RunFilter{ServiceID: &h.blog})
		if err != nil || len(rs) != 1 {
			t.Fatalf("runs for %s = %v, %v", a.Label, rs, err)
		}
		return rs[0].Reason
	}
	if got := read(owner); got != held {
		t.Fatalf("owner read %q; want the name", got)
	}
	const want = "Skipped: another app's backup had been running on main-01 since 03:00 UTC, so this backup could not start."
	if got := read(h.dev); got != want {
		t.Fatalf("limited developer read %q; want %q", got, want)
	}
	if _, err := h.pool.Exec(ctx, `update services set name = 'shop-web-2' where id = $1`, h.app); err != nil {
		t.Fatal(err)
	}
	if got := read(h.dev); got != want {
		t.Fatalf("after the hidden service was renamed the developer read %q", got)
	}
	// Blog follows a policy, so its coverage says why its last backup was
	// skipped, and that sentence is checked too (#1967: it was not before).
	p := backups.Policy{WorkspaceID: h.ws, Name: "Daily", Every: "day", At: "03:00", KeepDaily: 7, StorageIDs: []uuid.UUID{st.ID}}
	if err := backups.SavePolicy(ctx, h.pool, &p); err != nil {
		t.Fatal(err)
	}
	// Its settings were skipped the same night, for the same reason.
	sr := backups.Run{WorkspaceID: h.ws, ServiceID: h.blog, StorageID: st.ID, ServerID: h.server, Part: "settings", Trigger: "schedule"}
	if _, err := backups.QueueRun(ctx, h.pool, &sr); err != nil {
		t.Fatal(err)
	}
	if err := backups.FinishRun(ctx, h.pool, sr.ID, backups.RunSkipped, held, "", 0); err != nil {
		t.Fatal(err)
	}
	if _, err := h.pool.Exec(ctx, `insert into service_backup (service_id, policy_id, parts) values ($1, $2, '{settings}')
		on conflict (service_id) do update set policy_id = excluded.policy_id, parts = excluded.parts`, h.blog, p.ID); err != nil {
		t.Fatal(err)
	}
	cs, err := backups.Coverage(ctx, h.pool, h.ws, h.dev, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	said := false
	for _, c := range cs {
		if strings.Contains(c.Reason, "shop-web") {
			t.Fatalf("coverage reason %q names the hidden app", c.Reason)
		}
		said = said || strings.Contains(c.Reason, "another app's")
	}
	if !said {
		t.Fatalf("no coverage reason says the skip at all: %+v", cs)
	}
}

// holderWorld is Shop (holder shop-web) and Blog (blog-web), with a developer
// limited to Blog.
type holderWorld struct {
	*world
	blog, blogProject uuid.UUID
	dev               actions.Actor
}

func newHolderWorld(t *testing.T) *holderWorld {
	t.Helper()
	ctx := context.Background()
	w := newWorld(t)
	p, err := w.exec(t, owner, "project.create", map[string]any{"name": "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := w.exec(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": w.server})
	if err != nil {
		t.Fatal(err)
	}
	w.env = e["id"].(uuid.UUID)
	h := &holderWorld{world: w, blog: w.service(t, "blog-web"), blogProject: p["id"].(uuid.UUID)}
	user := uuid.Must(uuid.NewV7())
	for _, q := range []string{
		`insert into users (id, email, password_hash) values ($1, 'dev@example.com', 'x')`,
		`insert into memberships (workspace_id, user_id, role, projects_limited) values ($2, $1, 'developer', true)`,
		`insert into member_projects (workspace_id, user_id, project_id) values ($2, $1, $3)`,
	} {
		args := []any{user, w.ws, h.blogProject}[:strings.Count(q, "$")]
		if _, err := w.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	h.dev = actions.Actor{Kind: actions.ActorPerson, Label: "dev@example.com", Role: tenancy.RoleDeveloper, UserID: user}
	return h
}

// Restore tests are the limited developer's own apps' only (#1943 review).
func TestTestsStatusIsScopedToVisibleApps(t *testing.T) {
	h := newHolderWorld(t)
	ctx := context.Background()
	now := time.Now()
	for i, svc := range []uuid.UUID{h.app, h.blog} {
		if _, err := h.pool.Exec(ctx, `insert into restore_tests (id, workspace_id, service_id, part, state, reason, started_at, ended_at)
			values ($1, $2, $3, 'volumes', 'failed', $4, $5, $5)`, uuid.Must(uuid.NewV7()), h.ws, svc, []string{"shop reason", "blog reason"}[i], now.Add(time.Duration(i)*-time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := backups.TestsOf(ctx, h.pool, h.ws, owner)
	if err != nil || got.Last == nil || len(got.Parts) != 2 {
		t.Fatalf("owner: %+v, %v; want both apps' tests", got, err)
	}
	got, err = backups.TestsOf(ctx, h.pool, h.ws, h.dev)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Parts) != 1 || got.Parts[0].ServiceID != h.blog || got.Last == nil || got.Last.ServiceID != h.blog {
		t.Fatalf("limited developer: %+v; want only Blog's test (last the newest of Blog's, not Shop's)", got)
	}
}

// A service's size is its parts' newest successful backups, however many
// runs came since, with the parts not measured counted apart (#1947 review).
func TestCoverageSizesFromNewestRunOfEachPart(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	st := w.storage(t, "b2")
	backsUp(t, w, w.app, "volumes", "database", "settings")
	at := time.Now()
	mk := func(part string, age time.Duration, added int64, source *int64) {
		r := backups.Run{WorkspaceID: w.ws, ServiceID: w.app, StorageID: st.ID, ServerID: w.server, Part: part, Trigger: "schedule"}
		if _, err := backups.QueueRun(ctx, w.pool, &r); err != nil {
			t.Fatal(err)
		}
		if err := backups.FinishRunAt(ctx, w.pool, r.ID, backups.RunSucceeded, "", "abcd1234", added, at.Add(-age)); err != nil {
			t.Fatal(err)
		}
		if source != nil {
			if err := backups.SetSourceBytes(ctx, w.pool, r.ID, *source); err != nil {
				t.Fatal(err)
			}
		}
	}
	n := func(v int64) *int64 { return &v }
	// volumes: an old big run, then a newer smaller one (newest wins).
	mk("volumes", 30*time.Hour, 900, n(900<<20))
	mk("volumes", 20*time.Hour, 5, n(400<<20))
	// database: many hourly runs, the newest measured.
	for i := range 600 {
		mk("database", time.Duration(i+1)*time.Minute, 1, n(1<<20))
	}
	mk("database", 0, 2, n(12<<20))
	got := coverageOf(t, w, owner)
	if got.SizeBytes != 412<<20 || got.Unmeasured != 0 {
		t.Fatalf("size %d unmeasured %d; want 412 MB and none", got.SizeBytes, got.Unmeasured)
	}
	// A part whose newest backup has no size recorded.
	mk("settings", 0, 3, nil)
	got = coverageOf(t, w, owner)
	if got.SizeBytes != 412<<20 || got.Unmeasured != 1 {
		t.Fatalf("size %d unmeasured %d; want the same 412 MB and 1 not measured", got.SizeBytes, got.Unmeasured)
	}
}

func coverageOf(t *testing.T, w *world, a actions.Actor) backups.ServiceCoverage {
	t.Helper()
	cs, err := backups.Coverage(context.Background(), w.pool, w.ws, a, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range cs {
		if c.ServiceID == w.app {
			return c
		}
	}
	t.Fatal("no coverage for the app")
	return backups.ServiceCoverage{}
}

// #1967: a part the service no longer backs up leaves the total; its last
// backup is not counted for ever.
func TestCoverageSizeLeavesOutAPartNoLongerBackedUp(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	st := w.storage(t, "b2")
	backsUp(t, w, w.app, "volumes", "settings")
	for _, part := range []string{"volumes", "settings"} {
		r := backups.Run{WorkspaceID: w.ws, ServiceID: w.app, StorageID: st.ID, ServerID: w.server, Part: part, Trigger: "schedule"}
		if _, err := backups.QueueRun(ctx, w.pool, &r); err != nil {
			t.Fatal(err)
		}
		if err := backups.FinishRunAt(ctx, w.pool, r.ID, backups.RunSucceeded, "", "abcd1234", 1, time.Now()); err != nil {
			t.Fatal(err)
		}
		if err := backups.SetSourceBytes(ctx, w.pool, r.ID, 100<<20); err != nil {
			t.Fatal(err)
		}
	}
	if got := coverageOf(t, w, owner); got.SizeBytes != 200<<20 {
		t.Fatalf("size %d; want both parts, 200 MB", got.SizeBytes)
	}
	if _, err := w.pool.Exec(ctx, `update service_backup set parts = array['volumes'] where service_id = $1`, w.app); err != nil {
		t.Fatal(err)
	}
	if got := coverageOf(t, w, owner); got.SizeBytes != 100<<20 {
		t.Fatalf("size %d; want only volumes, 100 MB, once settings is no longer backed up", got.SizeBytes)
	}
}

// backsUp attaches the workspace's default policy to svc for parts, as a real
// service that has backups has it.
func backsUp(t *testing.T, w *world, svc uuid.UUID, parts ...string) {
	t.Helper()
	p := backups.Policy{WorkspaceID: w.ws, Name: "Daily " + svc.String()[:8], Every: "day", At: "03:00", KeepDaily: 7}
	if err := backups.SavePolicy(context.Background(), w.pool, &p); err != nil {
		t.Fatal(err)
	}
	policy := p.ID
	if _, err := w.pool.Exec(context.Background(), `insert into service_backup (service_id, policy_id, parts) values ($1, $2, $3)
		on conflict (service_id) do update set parts = excluded.parts`, svc, policy, parts); err != nil {
		t.Fatal(err)
	}
}
