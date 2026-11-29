// Tests for the last lines of copies that stopped (#960): masked like every
// output, developers and above only, scoped to the workspace, 7 days.
package api_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestStoppedCopiesAreMaskedAndScoped(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	proj, envID, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws
	e.do(c, "POST", base+"/environments/"+envID+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "sk_live_hidden_value", "secret": true, "serviceId": svc})
	ctx := context.Background()
	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select server_id from environments where id = $1`, envID).Scan(&server); err != nil {
		t.Fatal(err)
	}
	code := 1
	now := time.Now().UTC()
	if err := metrics.InsertStoppedCopies(ctx, e.deps.Pool, server, []proto.StoppedCopy{
		{ServiceID: svc, Container: "ss-1-aaaaaaaa-2", At: now.Add(-time.Hour), ExitCode: &code, Lines: []proto.LogLine{
			{At: now.Add(-time.Hour), Text: "connecting with sk_live_hidden_value"},
			{At: now.Add(-time.Hour), Text: "Error: could not connect, exiting"},
		}},
	}); err != nil {
		t.Fatal(err)
	}
	// A copy from 8 days ago is past its 7 days and is not shown even before the nightly clean-up.
	if _, err := e.deps.Pool.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, lines, bytes)
		values ($1, 'ss-1-aaaaaaaa-1', $2, $3, '[{"at":"2026-01-01T00:00:00Z","text":"too old"}]', 7)`, svc, now.Add(-8*24*time.Hour), server); err != nil {
		t.Fatal(err)
	}
	path := base + "/projects/" + proj + "/logs/stopped?env=production"
	raw := e.raw(c, path)
	if strings.Contains(raw, "sk_live_hidden_value") || strings.Contains(raw, "too old") {
		t.Fatalf("answer shows a secret or a copy older than 7 days: %s", raw)
	}
	code2, out := e.do(c, "GET", path, nil)
	copies, _ := out["copies"].([]any)
	if code2 != 200 || len(copies) != 1 {
		t.Fatalf("stopped = %d %v, want one copy", code2, out)
	}
	cp := copies[0].(map[string]any)
	lines := cp["lines"].([]any)
	if cp["part"] != "web" || cp["copy"] != float64(2) || cp["exitCode"] != float64(1) || len(lines) != 2 ||
		!strings.Contains(lines[0].(map[string]any)["text"].(string), "[hidden]") || lines[1].(map[string]any)["level"] != "error" {
		t.Fatalf("copy = %v", cp)
	}
	// A viewer cannot read output.
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "GET", path, nil); code != 403 {
		t.Fatalf("viewer = %d, want 403", code)
	}
	// An app of another workspace is not found.
	if code, _ := e.do(c, "GET", base+"/projects/"+uuid.NewString()+"/logs/stopped", nil); code != 404 {
		t.Fatalf("unknown app = %d, want 404", code)
	}
}
