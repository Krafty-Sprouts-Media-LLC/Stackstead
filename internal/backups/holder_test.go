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
// that app reads "another app's" instead.
func TestHideHolder(t *testing.T) {
	const held = "Skipped: ingenuary's database base backup had been running on biokpo since 03:00 UTC, so this backup could not start."
	if got := backups.HideHolder(held, nil); got != held {
		t.Fatalf("an owner (every name visible) read %q; want the reason as stored", got)
	}
	seeAll := map[string]bool{"ingenuary": true, "shop": true}
	if got := backups.HideHolder(held, seeAll); got != held {
		t.Fatalf("a reader who sees the holder read %q", got)
	}
	got := backups.HideHolder(held, map[string]bool{"shop": true})
	want := "Skipped: another app's database base backup had been running on biokpo since 03:00 UTC, so this backup could not start."
	if got != want {
		t.Fatalf("limited reader read %q; want %q", got, want)
	}
	if got := backups.HideHolder("Skipped: a backup had been running on biokpo since 03:00 UTC", map[string]bool{}); got != "Skipped: a backup had been running on biokpo since 03:00 UTC" {
		t.Fatalf("a reason with no app name changed: %q", got)
	}
	in := "The last try: " + held
	if got := backups.HideHolder(in, map[string]bool{"shop": true}); got != "The last try: "+want {
		t.Fatalf("embedded reason read %q", got)
	}
}

// A developer limited to another app reads "another app's" in the runs and the
// coverage; an owner reads the name.
func TestSkippedReasonNamesNoHiddenApp(t *testing.T) {
	w := newWorld(t) // Shop's shop-web is the holder
	ctx := context.Background()
	p, err := w.exec(t, owner, "project.create", map[string]any{"name": "Blog"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := w.exec(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": w.server})
	if err != nil {
		t.Fatal(err)
	}
	w.env = e["id"].(uuid.UUID)
	blog := w.service(t, "blog-web")
	st := w.storage(t, "b2")
	const held = "Skipped: shop-web's backup had been running on main-01 since 03:00 UTC, so this backup could not start."
	r := backups.Run{WorkspaceID: w.ws, ServiceID: blog, StorageID: st.ID, ServerID: w.server, Part: "volumes", Trigger: "schedule"}
	if _, err := backups.QueueRun(ctx, w.pool, &r); err != nil {
		t.Fatal(err)
	}
	if err := backups.FinishRun(ctx, w.pool, r.ID, backups.RunSkipped, held, "", 0); err != nil {
		t.Fatal(err)
	}
	user := uuid.Must(uuid.NewV7())
	for _, q := range []string{
		`insert into users (id, email, password_hash) values ($1, 'dev@example.com', 'x')`,
		`insert into memberships (workspace_id, user_id, role, projects_limited) values ($2, $1, 'developer', true)`,
		`insert into member_projects (workspace_id, user_id, project_id) values ($2, $1, $3)`,
	} {
		args := []any{user, w.ws, p["id"]}[:strings.Count(q, "$")]
		if _, err := w.pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	dev := actions.Actor{Kind: actions.ActorPerson, Label: "dev@example.com", Role: tenancy.RoleDeveloper, UserID: user}
	reasons := func(a actions.Actor) (runs string, cov string) {
		rs, err := backups.RunsFor(ctx, w.pool, w.ws, a, backups.RunFilter{ServiceID: &blog})
		if err != nil || len(rs) != 1 {
			t.Fatalf("runs for %s = %v, %v", a.Label, rs, err)
		}
		cs, err := backups.Coverage(ctx, w.pool, w.ws, a, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			if c.ServiceID == blog {
				cov = c.Reason
			}
		}
		return rs[0].Reason, cov
	}
	runs, _ := reasons(owner)
	if runs != held {
		t.Fatalf("owner read runs %q; want the name", runs)
	}
	runs, cov := reasons(dev)
	if strings.Contains(runs, "shop-web") || !strings.Contains(runs, "another app's backup had been running") ||
		strings.Contains(cov, "shop-web") {
		t.Fatalf("limited developer read runs %q, coverage %q; want another app's", runs, cov)
	}
}
