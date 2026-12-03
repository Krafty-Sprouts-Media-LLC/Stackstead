// Tests for Stackstead's own logs in the dashboard (#880): the control
// server's log for instance admins only, a server's helper log for admins
// and owners of its workspace, and secrets hidden in both.
package api_test

import (
	"context"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// refusingJobs answers every job as a helper older than 1.6.1 does.
type refusingJobs struct{}

func (refusingJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	return proto.JobResult{ID: j.ID, Step: string(j.Kind), Message: `This helper does not know the step "ownLogSearch". Update the helper.`}, nil
}

func ownRange() string {
	now := time.Now()
	return "?from=" + url.QueryEscape(now.Add(-time.Hour).Format(time.RFC3339)) + "&to=" + url.QueryEscape(now.Add(time.Hour).Format(time.RFC3339))
}

// lineTexts are the texts of a page's lines.
func lineTexts(out map[string]any) []string {
	var got []string
	lines, _ := out["lines"].([]any)
	for _, l := range lines {
		m, _ := l.(map[string]any)
		s, _ := m["text"].(string)
		got = append(got, s)
	}
	return got
}

func TestControlLog_InstanceAdminsOnlyAndMasked(t *testing.T) {
	own := logkeep.NewOwn(t.TempDir(), "control server")
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.LogJobs = &fakeLogJobs{}
		d.OwnLog = own
		d.OwnSecrets = []string{"pg-password-123"}
	})
	c, ws := e.admin()
	_, envID, svc, _ := e.project(t, c, ws)
	e.do(c, "POST", "/api/v1/workspaces/"+ws+"/environments/"+envID+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "sk_live_hidden_value", "secret": true, "serviceId": svc})
	_, _ = own.Write([]byte("Could not reach the database with password " + "pg-password-123" + "\n"))
	_, _ = own.Write([]byte("A deploy wrote sk_live_hidden_value in its error\n"))
	_, _ = own.Write([]byte("Stackstead control server v1.6.1 starting\n"))
	_ = own.Store.Flush()

	code, out := e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange(), nil)
	got := strings.Join(lineTexts(out), "\n")
	if code != 200 || !strings.Contains(got, "starting") {
		t.Fatalf("control log = %d %v", code, out)
	}
	if strings.Contains(got, "pg-password-123") || strings.Contains(got, "sk_live_hidden_value") {
		t.Fatalf("a secret left the control server: %s", got)
	}
	if b, ok := out["buckets"].([]any); !ok || len(b) == 0 {
		t.Fatalf("no chart counts: %v", out["buckets"])
	}
	// Found by text, and the lines around one.
	code, out = e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange()+"&q=deploy", nil)
	lines, _ := out["lines"].([]any)
	if code != 200 || len(lines) != 1 {
		t.Fatalf("find = %d %v", code, out)
	}
	cursor := lines[0].(map[string]any)["cursor"].(string)
	code, out = e.do(c, "GET", "/api/v1/admin/control/logs/around?cursor="+url.QueryEscape(cursor), nil)
	if around := lineTexts(out); code != 200 || len(around) != 3 || strings.Contains(strings.Join(around, ""), "sk_live_hidden_value") {
		t.Fatalf("around = %d %v", code, out)
	}

	// Someone who is not an instance admin, even a workspace owner, is refused.
	owner, _ := e.join(c, ws, "owner2@example.com", "owner")
	if code, _ := e.do(owner, "GET", "/api/v1/admin/control/logs"+ownRange(), nil); code != 403 {
		t.Fatalf("workspace owner read the control log: %d", code)
	}
}

func TestControlLog_NoneKept(t *testing.T) {
	e := newServerEnvChange(t, nil, nil)
	c, _ := e.admin()
	if code, out := e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange(), nil); code != 503 {
		t.Fatalf("no log kept = %d %v, want 503", code, out)
	}
}

func TestHelperLog_AdminsSearchItMasked(t *testing.T) {
	jobs := &fakeLogJobs{}
	e := newLogSearchEnv(t, jobs)
	c, ws := e.admin()
	_, envID, svc, _ := e.project(t, c, ws)
	e.do(c, "POST", "/api/v1/workspaces/"+ws+"/environments/"+envID+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "sk_live_hidden_value", "secret": true, "serviceId": svc})
	var server string
	if err := e.deps.Pool.QueryRow(context.Background(), `select server_id::text from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	jobs.mu.Lock()
	jobs.page = proto.LogPage{Lines: []proto.LogLine{{At: time.Now(), Text: "Could not pull: the registry said sk_live_hidden_value is wrong", Cursor: "2026-12-03.4"}}}
	jobs.mu.Unlock()
	base := "/api/v1/workspaces/" + ws + "/servers/" + server + "/logs"
	code, out := e.do(c, "GET", base+ownRange()+"&q=pull&min=warn", nil)
	got := strings.Join(lineTexts(out), "")
	if code != 200 || !strings.Contains(got, "Could not pull") || strings.Contains(got, "sk_live_hidden_value") {
		t.Fatalf("helper log = %d %v", code, out)
	}
	jobs.mu.Lock()
	j := jobs.last
	jobs.mu.Unlock()
	if j.Kind != proto.JobOwnLogSearch || j.Logs == nil || j.Logs.Text != "pull" || j.Logs.MinLevel != "warn" || j.Logs.Buckets == 0 {
		t.Fatalf("job = %+v %+v", j, j.Logs)
	}
	if code, _ := e.do(c, "GET", base+"/around?cursor=2026-12-03.4", nil); code != 200 {
		t.Fatalf("around = %d", code)
	}
	jobs.mu.Lock()
	j = jobs.last
	jobs.mu.Unlock()
	if j.Kind != proto.JobOwnLogAround || j.Logs.Around != "2026-12-03.4" {
		t.Fatalf("around job = %+v", j.Logs)
	}
	// Developers and viewers are refused; another workspace's server is not found.
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "GET", base+ownRange(), nil); code != 403 {
		t.Fatalf("developer = %d, want 403", code)
	}
	if code, _ := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers/"+uuid.NewString()+"/logs"+ownRange(), nil); code != 404 {
		t.Fatalf("unknown server = %d, want 404", code)
	}
}

func TestHelperLog_OlderHelperSaysUpdate(t *testing.T) {
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = refusingJobs{} })
	c, ws := e.admin()
	srv := e.addServer(t, ws, "old-01", nil)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/servers/"+srv.String()+"/logs"+ownRange(), nil)
	er, _ := out["error"].(map[string]any)
	if msg, _ := er["message"].(string); code != 422 || !strings.Contains(msg, "older than Stackstead 1.6.1") {
		t.Fatalf("older helper = %d %v", code, out)
	}
}
