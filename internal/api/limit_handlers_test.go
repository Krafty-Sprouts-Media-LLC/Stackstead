// Tests for an app's limits through the API (Phase 8 rest, task 8): developers
// set them, viewers read them, a bad one is refused with a message.
package api_test

import (
	"context"
	"testing"
)

func TestAppLimitsAPI(t *testing.T) {
	e := newAlertEnv(t)
	c, ws := e.admin()
	project, _, svc, _ := e.project(t, c, ws)
	_, _ = e.deps.Pool.Exec(context.Background(), `update services set settings = jsonb_set(settings, '{port}', '80') where id = $1`, svc)
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	viewer, _ := e.join(c, ws, "view@example.com", "viewer")
	base := "/api/v1/workspaces/" + ws + "/projects/" + project + "/limits"

	code, out := e.do(dev, "POST", base, map[string]any{"measure": "requests", "direction": "above", "value": 580, "minutes": 5, "level": "today"})
	id, _ := out["id"].(string)
	if code != 200 || id == "" {
		t.Fatalf("add = %d %v", code, out)
	}
	code, out = e.do(viewer, "GET", base, nil)
	list, _ := out["limits"].([]any)
	if code != 200 || len(list) != 1 {
		t.Fatalf("viewer list = %d %v", code, out)
	}
	if line := list[0].(map[string]any)["line"]; line != "Requests above 580 a minute for 5 minutes, Tell me today" {
		t.Fatalf("line = %v", line)
	}
	if code, _ := e.do(viewer, "POST", base, map[string]any{"measure": "requests", "direction": "above", "value": 1, "minutes": 5, "level": "today"}); code != 403 {
		t.Fatalf("viewer add = %d, want 403", code)
	}
	if code, _ := e.do(viewer, "DELETE", base+"/"+id, nil); code != 403 {
		t.Fatalf("viewer remove = %d, want 403", code)
	}
	if code, out := e.do(dev, "PUT", base+"/"+id, map[string]any{"value": 700, "level": "wake"}); code != 200 {
		t.Fatalf("change = %d %v", code, out)
	}
	_, out = e.do(dev, "GET", base, nil)
	if line := out["limits"].([]any)[0].(map[string]any)["line"]; line != "Requests above 700 a minute for 5 minutes, Wake me" {
		t.Fatalf("line after change = %v", line)
	}
	if code, _ := e.do(dev, "POST", base, map[string]any{"measure": "requests", "direction": "sideways", "value": 1, "minutes": 5, "level": "today"}); code != 422 {
		t.Fatalf("bad direction = %d, want 422", code)
	}
	if code, _ := e.do(dev, "DELETE", base+"/"+id, nil); code != 200 {
		t.Fatalf("remove = %d", code)
	}
	if _, out = e.do(dev, "GET", base, nil); len(out["limits"].([]any)) != 0 {
		t.Fatalf("limits after remove = %v", out)
	}
}
