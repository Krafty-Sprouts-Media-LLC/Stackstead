// #1340: a deploy token's read of a deployment says how each part is now:
// healthy, starting, unhealthy with the check's first line, or stopped.
package api_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestDeployToken_ReadsEachPartsHealth(t *testing.T) {
	e := newHealthyEnv(t)
	owner, ws := e.admin()
	_, env, svc, _ := e.project(t, owner, ws)
	_, tok := e.deployToken(t, owner, ws, svc)
	// A secret the app's health check might print: it never shows.
	if code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/variables",
		map[string]any{"name": "DB_PASSWORD", "value": "hunter2-very-secret", "secret": true}); code != 200 {
		t.Fatalf("set secret = %d %v", code, out)
	}
	if code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/environments/"+env+"/variables",
		map[string]any{"name": "DB_HOST", "value": "inner-db-host-77"}); code != 200 {
		t.Fatalf("set plain value = %d %v", code, out)
	}
	code, byHand := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/services/"+svc+"/deploy", map[string]any{"tag": "v1"})
	if code != 200 {
		t.Fatalf("deploy = %d %v", code, byHand)
	}
	id := byHand["deploymentId"].(string)
	part := func() map[string]any {
		t.Helper()
		var got map[string]any
		for range 100 {
			code, out := e.ciGet(t, tok, "/api/v1/deploy/"+id)
			if code != 200 {
				t.Fatalf("read = %d %v", code, out)
			}
			got = out
			if out["status"] == "succeeded" {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		parts, _ := got["parts"].([]any)
		if len(parts) != 1 {
			t.Fatalf("parts = %v", got)
		}
		return parts[0].(map[string]any)
	}
	if p := part(); p["health"] != "unknown" || p["lastSeenAt"] != nil {
		t.Fatalf("before the helper reported: %v, want unknown", p)
	}

	var server uuid.UUID
	if err := e.deps.Pool.QueryRow(context.Background(), `select server_id from environments where id = $1`, env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	report := func(cs ...proto.ContainerState) {
		t.Helper()
		body, _ := json.Marshal(proto.Actual{Services: []proto.ActualService{{ID: svc, Containers: cs}}})
		e.deps.Engine.HandleMessage(context.Background(), server, proto.Envelope{Type: proto.TypeActual, Body: body})
	}

	report(proto.ContainerState{Name: "web-1", ServiceID: svc, State: "running"})
	if p := part(); p["health"] != "healthy" || p["lastSeenAt"] == nil || p["reason"] != nil {
		t.Fatalf("running: %v, want healthy and when", p)
	}
	report(proto.ContainerState{Name: "web-1", ServiceID: svc, State: "running", Health: "starting"})
	if p := part(); p["health"] != "starting" {
		t.Fatalf("starting: %v", p)
	}
	long := "connection refused for postgres://app:hunter2-very-secret@inner-db-host-77:5432 " + strings.Repeat("x", 400) + "\nsecond line of the check"
	report(proto.ContainerState{Name: "web-1", ServiceID: svc, State: "running", Health: "unhealthy", HealthOutput: long})
	p := part()
	reason, _ := p["reason"].(string)
	if p["health"] != "unhealthy" || !strings.HasPrefix(reason, "connection refused") || strings.Contains(reason, "hunter2") || strings.Contains(reason, "inner-db-host") ||
		strings.Contains(reason, "second line") || len([]rune(reason)) > 201 {
		t.Fatalf("unhealthy: %v", p)
	}
	// A secret cut in two at 200 characters keeps no visible start (#1126).
	cut := strings.Repeat("y", 190) + " hunter2-very-secret and more"
	report(proto.ContainerState{Name: "web-1", ServiceID: svc, State: "running", Health: "unhealthy", HealthOutput: proto.HealthLine(cut)})
	if p := part(); strings.Contains(p["reason"].(string), "hunter") || !strings.HasSuffix(p["reason"].(string), "…") {
		t.Fatalf("cut secret: %v", p)
	}
	// An older helper sends no output: the reason still says what is wrong.
	report(proto.ContainerState{Name: "web-1", ServiceID: svc, State: "running", Health: "unhealthy"})
	if p := part(); p["health"] != "unhealthy" || p["reason"] == "" || p["reason"] == nil {
		t.Fatalf("unhealthy without output: %v", p)
	}
	report(proto.ContainerState{Name: "web-1", ServiceID: svc, State: "exited", ExitCode: 1})
	if p := part(); p["health"] != "stopped" || p["reason"] != nil {
		t.Fatalf("exited: %v, want stopped, not unhealthy", p)
	}
	report()
	if p := part(); p["health"] != "stopped" {
		t.Fatalf("no copies: %v, want stopped", p)
	}
	// Review of #1346: when the part's values can't be loaded, an app's line
	// that happens to start like our own sentences is not shown either.
	if _, err := e.deps.Pool.Exec(context.Background(), `update variables set live_value_sealed = '\x00'::bytea where name = 'DB_PASSWORD' and environment_id = $1`, env); err != nil {
		t.Fatal(err)
	}
	report(proto.ContainerState{Name: "web-1", ServiceID: svc, State: "running", Health: "unhealthy", HealthOutput: "It failed: password=hunter2"})
	if p := part(); p["reason"] != "Its health check fails." {
		t.Fatalf("app line while values can't be hidden: %v, want the fixed sentence", p)
	}
	report(proto.ContainerState{Name: "web-1", ServiceID: svc, State: "restarting", ExitCode: 3})
	if p := part(); p["health"] != "unhealthy" || p["reason"] != "It keeps restarting (last exit code 3)." {
		t.Fatalf("restarting while values can't be hidden: %v, want our own sentence", p)
	}
}

func TestHealthLine_FirstLineCapped(t *testing.T) {
	if got := proto.HealthLine("  \n  curl: (7) refused \nmore"); got != "curl: (7) refused" {
		t.Fatalf("got %q", got)
	}
	got := proto.HealthLine(strings.Repeat("é", 300))
	if body, ok := strings.CutSuffix(got, proto.LineCutMark); !ok || len([]rune(body)) != 200 {
		t.Fatalf("cut line = %q", got)
	}
	if again := proto.HealthLine(got); again != got {
		t.Fatalf("a cut line was cut again: %q", again)
	}
}
