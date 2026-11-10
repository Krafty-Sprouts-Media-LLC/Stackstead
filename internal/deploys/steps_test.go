// Tests for a deployment's steps: waiting kept apart from running, and each
// step's log, with secrets hidden and a very long log cut in the middle.
package deploys_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"

	"github.com/google/uuid"
)

// newDeployment inserts a deployment of the web service, as a deploy would.
func (f *fixture) newDeployment(t *testing.T) uuid.UUID {
	t.Helper()
	id := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(context.Background(),
		`insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger) values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard')`,
		id, f.ws, f.env, f.web); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSteps_WaitingSeparateFromRunning(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	s := deploys.NewSteps(f.pool, f.box)
	dep := f.newDeployment(t)
	build := "build:" + f.web.String()

	if err := s.Begin(ctx, dep, "clone"); err != nil {
		t.Fatal(err)
	}
	if err := s.Begin(ctx, dep, build); err != nil {
		t.Fatal(err)
	}
	steps, err := s.List(ctx, dep)
	if err != nil || len(steps) != 2 || steps[0].Key != "clone" || steps[1].Key != build {
		t.Fatalf("steps %+v, %v", steps, err)
	}
	if b := steps[1]; b.State != deploys.StepWaiting || b.RunAt != nil || b.FinishedAt != nil || b.StartedAt.IsZero() {
		t.Fatalf("a step that has not run yet: %+v", b)
	}

	time.Sleep(20 * time.Millisecond) // waiting takes time
	if err := s.Running(ctx, dep, build); err != nil {
		t.Fatal(err)
	}
	steps, _ = s.List(ctx, dep)
	b := steps[1]
	if b.State != deploys.StepRunning || b.RunAt == nil || !b.RunAt.After(b.StartedAt) {
		t.Fatalf("a running step: %+v", b)
	}
	ranAt := *b.RunAt
	if err := s.Running(ctx, dep, build); err != nil { // said twice: it started once
		t.Fatal(err)
	}
	if err := s.Finish(ctx, dep, build, deploys.StepSucceeded, ""); err != nil {
		t.Fatal(err)
	}
	// A step can fail while it still waits: it never ran.
	if err := s.Finish(ctx, dep, "clone", deploys.StepFailed, "The repository was not found."); err != nil {
		t.Fatal(err)
	}
	steps, _ = s.List(ctx, dep)
	if c := steps[0]; c.State != deploys.StepFailed || c.RunAt != nil || c.FinishedAt == nil || c.Message != "The repository was not found." {
		t.Fatalf("a step that failed while waiting: %+v", c)
	}
	if b := steps[1]; b.State != deploys.StepSucceeded || !b.RunAt.Equal(ranAt) || b.FinishedAt == nil || b.FinishedAt.Before(*b.RunAt) {
		t.Fatalf("a finished step: %+v (it started running at %s)", b, ranAt)
	}

	// Steps of another deployment, and a step that does not exist.
	if other, _ := s.List(ctx, f.newDeployment(t)); len(other) != 0 {
		t.Fatalf("another deployment has steps %+v", other)
	}
	if err := s.Running(ctx, dep, "release"); err == nil {
		t.Fatal("a step that never began started running")
	}
}

func TestSteps_LogMaskedAndCappedHeadAndTail(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	s := deploys.NewSteps(f.pool, f.box)
	dep := f.newDeployment(t)
	key := "build:" + f.web.String()
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "NPM_TOKEN", "value": "npm_s3cret_t0ken", "secret": true})
	if err := s.Begin(ctx, dep, key); err != nil {
		t.Fatal(err)
	}

	// Secrets the service has are hidden before anything is kept.
	if err := s.Append(ctx, dep, key, []string{"#1 using npm_s3cret_t0ken to install", "#2 DONE"}); err != nil {
		t.Fatal(err)
	}
	log, err := s.Log(ctx, dep, key)
	if err != nil || log != "#1 using •••• to install\n#2 DONE\n" {
		t.Fatalf("log %q, %v", log, err)
	}

	// Past 1 MiB the log keeps its start and its end and says what it cut.
	line := strings.Repeat("x", 1000)
	for batch := range 30 {
		var lines []string
		for i := range 100 {
			lines = append(lines, fmt.Sprintf("line %05d %s", batch*100+i, line))
		}
		if err := s.Append(ctx, dep, key, lines); err != nil {
			t.Fatal(err)
		}
	}
	log, err = s.Log(ctx, dep, key)
	if err != nil {
		t.Fatal(err)
	}
	if len(log) > 1<<20+200 {
		t.Fatalf("the log is %d bytes, over 1 MiB", len(log))
	}
	if !strings.HasPrefix(log, "#1 using •••• to install\n#2 DONE\nline 00000 ") {
		t.Errorf("the log lost its start: %.80q", log)
	}
	if !strings.HasSuffix(log, "line 02999 "+line+"\n") {
		t.Errorf("the log lost its end: %q", log[len(log)-80:])
	}
	if !strings.Contains(log, "lines were cut here") {
		t.Error("the log does not say lines were cut")
	}
	for _, l := range strings.Split(strings.TrimSuffix(log, "\n"), "\n") {
		if strings.HasPrefix(l, "line ") && len(l) != len("line 00000 ")+1000 {
			t.Fatalf("a line was cut in two: %.60q (%d bytes)", l, len(l))
		}
	}

	// A step that does not exist takes no lines.
	if err := s.Append(ctx, dep, "release", []string{"x"}); err == nil {
		t.Fatal("lines were kept for a step that never began")
	}
}
