// Tests for a deployment's steps over HTTP: the list, a step's whole log,
// and the log followed live (stored lines first, then new ones as they come).
package api_test

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"

	"github.com/google/uuid"
)

// sseEvent is one Server-Sent Event.
type sseEvent struct {
	name string
	data map[string]any
}

// follow opens path as an event stream and returns its events as they come.
// The channel closes when the stream ends.
func (e *env) follow(c *http.Client, path string) (<-chan sseEvent, func()) {
	e.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+path, nil)
	res, err := c.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		e.t.Fatalf("follow %s = %d %s", path, res.StatusCode, res.Header.Get("Content-Type"))
	}
	out := make(chan sseEvent, 16)
	go func() {
		defer close(out)
		defer func() { _ = res.Body.Close() }()
		sc := bufio.NewScanner(res.Body)
		var ev sseEvent
		for sc.Scan() {
			line := sc.Text()
			switch {
			case strings.HasPrefix(line, "event: "):
				ev.name = strings.TrimPrefix(line, "event: ")
			case strings.HasPrefix(line, "data: "):
				_ = json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &ev.data)
			case line == "" && ev.name != "":
				if ev.name != "ping" {
					out <- ev
				}
				ev = sseEvent{}
			}
		}
	}()
	return out, cancel
}

func next(t *testing.T, events <-chan sseEvent) sseEvent {
	t.Helper()
	select {
	case ev, ok := <-events:
		if !ok {
			t.Fatal("the stream ended")
		}
		return ev
	case <-time.After(5 * time.Second):
		t.Fatal("no event within 5 seconds")
	}
	return sseEvent{}
}

func lines(ev sseEvent) string {
	var out []string
	for _, l := range ev.data["lines"].([]any) {
		out = append(out, l.(string))
	}
	return strings.Join(out, "|")
}

func TestStepLog_SSEReplaysThenFollows(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, envID, svc, _ := e.project(t, owner, ws)
	ctx := context.Background()
	dep := uuid.Must(uuid.NewV7())
	if _, err := e.deps.Pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger) values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard')`,
		dep, ws, envID, svc); err != nil {
		t.Fatal(err)
	}
	steps := e.deps.Engine.Steps()
	key := "build:" + svc
	if err := steps.Begin(ctx, dep, "clone"); err != nil {
		t.Fatal(err)
	}
	_ = steps.Begin(ctx, dep, key)
	_ = steps.Running(ctx, dep, key)
	_ = steps.Append(ctx, dep, key, []string{"#1 one", "#2 two"})
	base := "/api/v1/workspaces/" + ws + "/deployments/" + dep.String()

	code, out := e.do(owner, "GET", base+"/steps", nil)
	list, _ := out["steps"].([]any)
	if code != 200 || len(list) != 2 {
		t.Fatalf("steps = %d %v", code, out)
	}
	if b := list[1].(map[string]any); b["key"] != key || b["state"] != "running" || b["runAt"] == nil || b["startedAt"] == nil {
		t.Fatalf("build step = %v", b)
	}
	if w := list[0].(map[string]any); w["state"] != "waiting" || w["runAt"] != nil {
		t.Fatalf("clone step = %v", w)
	}

	// The whole log, as text to read or save.
	if got := e.raw(owner, base+"/steps/"+key+"/log"); got != "#1 one\n#2 two\n" {
		t.Fatalf("log = %q", got)
	}

	// Followed: the stored lines, then each new batch, then the end.
	events, stop := e.follow(owner, base+"/steps/"+key+"/log?follow=true")
	defer stop()
	if ev := next(t, events); ev.name != "lines" || lines(ev) != "#1 one|#2 two" {
		t.Fatalf("first event %v", ev)
	}
	_ = steps.Append(ctx, dep, key, []string{"#3 three"})
	if ev := next(t, events); ev.name != "lines" || lines(ev) != "#3 three" {
		t.Fatalf("second event %v", ev)
	}
	_ = steps.Finish(ctx, dep, key, deploys.StepSucceeded, "")
	if ev := next(t, events); ev.name != "end" || ev.data["state"] != "succeeded" {
		t.Fatalf("last event %v", ev)
	}
	select {
	case _, ok := <-events:
		if ok {
			t.Fatal("the stream went on after the step ended")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stream did not end with the step")
	}

	// A step that ended is replayed and ends at once.
	events, stop2 := e.follow(owner, base+"/steps/"+key+"/log?follow=true")
	defer stop2()
	if ev := next(t, events); lines(ev) != "#1 one|#2 two|#3 three" {
		t.Fatalf("replay %v", ev)
	}
	if ev := next(t, events); ev.name != "end" {
		t.Fatalf("after the replay %v", ev)
	}

	// A deployment that is not this workspace's, and a step that never began.
	if code, _ := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/deployments/"+uuid.NewString()+"/steps", nil); code != 404 {
		t.Fatalf("an unknown deployment's steps = %d, want 404", code)
	}
	if code, _ := e.do(owner, "GET", base+"/steps/release/log", nil); code != 404 {
		t.Fatalf("a step that never began = %d, want 404", code)
	}
}
