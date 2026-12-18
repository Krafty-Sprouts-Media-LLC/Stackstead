// Activity for a member who sees only some apps (private security item, 2.0.5):
// entries about another app, its parts, deploys, domains, notes and alerts are
// left out; the workspace's own entries are not.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
)

func TestActivityShowsOnlyAppsTheReaderCanSee(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("set projects = %d %v", code, out)
	}
	ctx := context.Background()
	w := uuid.MustParse(ws)
	var server string
	_ = e.deps.Pool.QueryRow(ctx, `select id::text from servers where workspace_id = $1`, ws).Scan(&server)
	for _, x := range []activity.Entry{
		{TargetKind: "service", TargetID: svc, Summary: "HIDDEN-SERVICE restarted"},
		{TargetKind: "project", TargetID: other["id"].(string), Summary: "SEEN-PROJECT renamed"},
		{TargetKind: "server", TargetID: server, Summary: "HIDDEN-GROUP main-01 skipped backups for shop", Detail: map[string]any{"kind": "backup-group"}},
		{TargetKind: "workspace", TargetID: ws, Summary: "SEEN-WORKSPACE settings changed"},
		{TargetKind: "uptime-check", TargetID: uuid.NewString(), Summary: "HIDDEN-UNKNOWN check"},
	} {
		x.WorkspaceID, x.ActorKind, x.ActorLabel, x.Action = &w, "system", "test", "test.entry"
		if err := activity.Insert(ctx, e.deps.Pool, x); err != nil {
			t.Fatal(err)
		}
	}
	text := func(c *http.Client) string {
		_, out := e.do(c, "GET", base+"/activity?limit=200", nil)
		b, _ := json.Marshal(out)
		return string(b)
	}
	if got := text(c); !strings.Contains(got, "HIDDEN-SERVICE") || !strings.Contains(got, "HIDDEN-GROUP") {
		t.Fatalf("the admin does not read every entry: %s", got)
	}
	got := text(dev)
	for _, hidden := range []string{"HIDDEN-SERVICE", "HIDDEN-GROUP", "HIDDEN-UNKNOWN"} {
		if strings.Contains(got, hidden) {
			t.Errorf("the limited developer reads %s", hidden)
		}
	}
	for _, seen := range []string{"SEEN-PROJECT", "SEEN-WORKSPACE"} {
		if !strings.Contains(got, seen) {
			t.Errorf("the limited developer does not read %s", seen)
		}
	}
}
