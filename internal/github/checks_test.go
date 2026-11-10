// Tests for waiting on a commit's own checks before a deploy goes live
// (design 8, step 4): check runs and commit statuses both count, our own
// check does not, no checks goes on after a grace period, a failed check
// stops the deploy, and neither a long wait nor a newer push hangs it.
package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

type obj = map[string]any

// jumpClock is a clock where waiting takes no time: After moves the clock
// forward and fires at once.
type jumpClock struct {
	mu    sync.Mutex
	start time.Time
	now   time.Time
}

func newJumpClock() *jumpClock {
	t := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	return &jumpClock{start: t, now: t}
}

func (c *jumpClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *jumpClock) After(d time.Duration) <-chan time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
	ch := make(chan time.Time, 1)
	ch <- c.now
	return ch
}

func (c *jumpClock) elapsed() time.Duration { return c.Now().Sub(c.start) }

// stoppedClock never moves and never fires: only a wake ends a wait.
type stoppedClock struct{ at time.Time }

func (c stoppedClock) Now() time.Time                       { return c.at }
func (c stoppedClock) After(time.Duration) <-chan time.Time { return nil }

// commitState is what GitHub says about the commit at one moment.
type commitState struct {
	Runs     []obj
	Statuses []obj
	Suites   []obj
	Code     int // not 0: GitHub answers this instead
}

// checksEnv is a GitHub whose answers change with the clock.
type checksEnv struct {
	t      *testing.T
	clock  *jumpClock
	mu     sync.Mutex
	at     func(elapsed time.Duration) commitState
	reads  int // of the check runs' first page
	auth   map[string]bool
	client *github.Client
	seen   []github.Checks
}

func newChecksEnv(t *testing.T, at func(time.Duration) commitState) *checksEnv {
	t.Helper()
	e := &checksEnv{t: t, clock: newJumpClock(), at: at, auth: map[string]bool{}}
	base := "/repos/harbourpine/booking/commits/" + deployedSHA
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		e.auth[r.Header.Get("Authorization")] = true
		s := e.at(e.clock.elapsed())
		if s.Code != 0 {
			w.WriteHeader(s.Code)
			_, _ = w.Write([]byte(`{"message":"no"}`))
			return
		}
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		if page < 1 {
			page = 1
		}
		cut := func(all []obj) []obj {
			from, to := (page-1)*100, page*100
			if from > len(all) {
				from = len(all)
			}
			if to > len(all) {
				to = len(all)
			}
			return all[from:to]
		}
		switch r.URL.Path {
		case base + "/check-runs":
			if page == 1 {
				e.reads++
			}
			_ = json.NewEncoder(w).Encode(obj{"total_count": len(s.Runs), "check_runs": cut(s.Runs)})
		case base + "/status":
			_ = json.NewEncoder(w).Encode(obj{"state": "pending", "total_count": len(s.Statuses), "statuses": cut(s.Statuses)})
		case base + "/check-suites":
			_ = json.NewEncoder(w).Encode(obj{"total_count": len(s.Suites), "check_suites": cut(s.Suites)})
		default:
			t.Errorf("an unexpected read: %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(srv.Close)
	e.client = &github.Client{API: srv.URL, Web: srv.URL, HTTP: srv.Client()}
	return e
}

func (e *checksEnv) opts() github.WaitOptions {
	return github.WaitOptions{Grace: 30 * time.Second, Max: 30 * time.Minute, Poll: 15 * time.Second,
		Ignore: "stackstead-harbourpine", Clock: e.clock,
		Progress: func(c github.Checks) { e.seen = append(e.seen, c) }}
}

func (e *checksEnv) wait(o github.WaitOptions) (github.Checks, error) {
	e.t.Helper()
	return github.WaitChecks(context.Background(), e.client, fixedTokens{}, 42, "harbourpine/booking", deployedSHA, o)
}

func run(name, status, conclusion string) obj {
	return obj{"id": 1, "name": name, "status": status, "conclusion": conclusion,
		"html_url": "https://github.com/harbourpine/booking/runs/" + name, "app": obj{"slug": "github-actions"},
		"started_at": "2026-11-09T12:00:00Z", "completed_at": "2026-11-09T12:01:10Z"}
}

func status(context, state string) obj {
	return obj{"context": context, "state": state, "target_url": "https://ci.example.com/" + context}
}

func item(c github.Checks, name string) github.Check {
	for _, i := range c.Items {
		if i.Name == name {
			return i
		}
	}
	return github.Check{}
}

func TestChecks_ActionsCheckRunsAndOldStatusesBothCount(t *testing.T) {
	// The Actions job finishes after a minute; the older tool's status is
	// still pending until a minute and a half.
	e := newChecksEnv(t, func(d time.Duration) commitState {
		s := commitState{Runs: []obj{run("test", "in_progress", "")}, Statuses: []obj{status("ci/build", "pending")}}
		if d >= 60*time.Second {
			s.Runs = []obj{run("test", "completed", "success")}
		}
		if d >= 90*time.Second {
			s.Statuses = []obj{status("ci/build", "success")}
		}
		return s
	})
	got, err := e.wait(e.opts())
	if err != nil || got.State != "passed" {
		t.Fatalf("the wait ended %q, %v", got.State, err)
	}
	if e.clock.elapsed() != 90*time.Second {
		t.Fatalf("went on after %s, want 1m30s: the status was still pending before that", e.clock.elapsed())
	}
	if c := item(got, "test"); c.Source != "check" || c.State != "passed" || c.URL != "https://github.com/harbourpine/booking/runs/test" || c.Took != 70*time.Second {
		t.Fatalf("the check run came back as %+v", c)
	}
	if c := item(got, "ci/build"); c.Source != "status" || c.State != "passed" || c.URL != "https://ci.example.com/ci/build" {
		t.Fatalf("the status came back as %+v", c)
	}
	if len(got.Items) != 2 {
		t.Fatalf("items: %+v", got.Items)
	}
	if len(e.seen) == 0 || e.seen[0].State != "pending" || item(e.seen[0], "test").State != "pending" {
		t.Fatalf("the first progress was %+v", e.seen)
	}
	if len(e.auth) != 1 || !e.auth["token ghs_install"] {
		t.Fatalf("GitHub was read as %v", e.auth)
	}
}

func TestChecks_AWorkflowBetweenJobsIsNotPassedYet(t *testing.T) {
	// "build" has passed and "e2e", which needs it, has no check run yet.
	// The workflow's suite is still running, so the commit has not passed.
	e := newChecksEnv(t, func(d time.Duration) commitState {
		s := commitState{Runs: []obj{run("build", "completed", "success")},
			Suites: []obj{{"id": 7, "status": "in_progress", "latest_check_runs_count": 1, "app": obj{"slug": "github-actions"}}}}
		if d >= 2*time.Minute {
			s.Runs = append(s.Runs, run("e2e", "completed", "failure"))
			s.Suites[0]["status"], s.Suites[0]["conclusion"] = "completed", "failure"
		}
		return s
	})
	got, err := e.wait(e.opts())
	if err != nil || got.State != "failed" || item(got, "e2e").State != "failed" {
		t.Fatalf("the wait ended %q, %v with %+v: a job that had not started yet was missed", got.State, err, got.Items)
	}
}

func TestChecks_IgnoresOurOwnCheck(t *testing.T) {
	ours := obj{"id": 9, "name": "Stackstead: booking-api", "status": "in_progress", "conclusion": "",
		"html_url": "https://github.com/harbourpine/booking/runs/9", "app": obj{"slug": "stackstead-harbourpine"}}
	ourSuite := obj{"id": 3, "status": "in_progress", "latest_check_runs_count": 1, "app": obj{"slug": "stackstead-harbourpine"}}

	// Only our own check: that is a repository with no checks.
	e := newChecksEnv(t, func(time.Duration) commitState { return commitState{Runs: []obj{ours}, Suites: []obj{ourSuite}} })
	got, err := e.wait(e.opts())
	if err != nil || got.State != "none" || len(got.Items) != 0 {
		t.Fatalf("our own check counted: %q, %v, %+v", got.State, err, got.Items)
	}

	// Ours failed on an earlier deploy of this commit; theirs passed.
	failed := obj{"id": 9, "name": "Stackstead: booking-api", "status": "completed", "conclusion": "failure", "app": obj{"slug": "stackstead-harbourpine"}}
	e = newChecksEnv(t, func(time.Duration) commitState {
		return commitState{Runs: []obj{failed, run("test", "completed", "success")}, Suites: []obj{ourSuite}}
	})
	got, err = e.wait(e.opts())
	if err != nil || got.State != "passed" || len(got.Items) != 1 || got.Items[0].Name != "test" {
		t.Fatalf("with our own failed check beside a passing one: %q, %v, %+v", got.State, err, got.Items)
	}
}

func TestChecks_NoChecksPassesAfterGrace(t *testing.T) {
	// An app that is installed but never reports leaves an empty suite
	// queued for ever. That is still a repository with no checks.
	idle := obj{"id": 4, "status": "queued", "latest_check_runs_count": 0, "app": obj{"slug": "some-bot"}}
	e := newChecksEnv(t, func(time.Duration) commitState { return commitState{Suites: []obj{idle}} })
	got, err := e.wait(e.opts())
	if err != nil || got.State != "none" || len(got.Items) != 0 {
		t.Fatalf("no checks ended %q, %v", got.State, err)
	}
	if e.clock.elapsed() != 30*time.Second {
		t.Fatalf("went on after %s, want the 30s grace", e.clock.elapsed())
	}

	// The build took a minute, so the grace is already over.
	e = newChecksEnv(t, func(time.Duration) commitState { return commitState{} })
	o := e.opts()
	o.Since = e.clock.Now().Add(-time.Minute)
	if got, err := e.wait(o); err != nil || got.State != "none" || e.clock.elapsed() != 0 {
		t.Fatalf("after a long build: %q, %v, waited %s more", got.State, err, e.clock.elapsed())
	}

	// A check that passed in the first seconds does not end the grace:
	// slower tools have not reported yet.
	e = newChecksEnv(t, func(d time.Duration) commitState {
		s := commitState{Runs: []obj{run("lint", "completed", "success")}}
		if d >= 20*time.Second {
			s.Statuses = []obj{status("ci/slow", "failure")}
		}
		return s
	})
	if got, err := e.wait(e.opts()); err != nil || got.State != "failed" {
		t.Fatalf("a quick pass ended the grace early: %q, %v", got.State, err)
	}
}

func TestChecks_FailedNamesAndLinksTheCheck(t *testing.T) {
	e := newChecksEnv(t, func(time.Duration) commitState {
		return commitState{Runs: []obj{run("lint", "completed", "success"), run("test", "completed", "failure"), run("e2e", "in_progress", "")}}
	})
	got, err := e.wait(e.opts())
	if err != nil || got.State != "failed" {
		t.Fatalf("a failed check ended %q, %v", got.State, err)
	}
	if e.clock.elapsed() != 0 {
		t.Fatalf("waited %s for the rest after one had already failed", e.clock.elapsed())
	}
	if c := item(got, "test"); c.State != "failed" || c.URL != "https://github.com/harbourpine/booking/runs/test" {
		t.Fatalf("the failed check came back as %+v", c)
	}
	if f := got.Failed(); len(f) != 1 || f[0].Name != "test" {
		t.Fatalf("Failed() = %+v", f)
	}

	// What each of GitHub's words means for going live.
	for word, want := range map[string]string{
		"success": "passed", "neutral": "passed", "skipped": "passed",
		"failure": "failed", "cancelled": "failed", "timed_out": "failed", "action_required": "failed", "stale": "failed", "something_new": "failed",
	} {
		e := newChecksEnv(t, func(time.Duration) commitState { return commitState{Runs: []obj{run("test", "completed", word)}} })
		o := e.opts()
		o.Since = e.clock.Now().Add(-time.Hour)
		if got, err := e.wait(o); err != nil || got.State != want {
			t.Fatalf("a check that ended %q gave %q, %v, want %q", word, got.State, err, want)
		}
	}
	for word, want := range map[string]string{"success": "passed", "failure": "failed", "error": "failed"} {
		e := newChecksEnv(t, func(time.Duration) commitState { return commitState{Statuses: []obj{status("ci/build", word)}} })
		o := e.opts()
		o.Since = e.clock.Now().Add(-time.Hour)
		if got, err := e.wait(o); err != nil || got.State != want || item(got, "ci/build").URL != "https://ci.example.com/ci/build" {
			t.Fatalf("a status of %q gave %q, %v, want %q", word, got.State, err, want)
		}
	}
}

func TestChecks_ReadsPastTheFirstHundred(t *testing.T) {
	// A big matrix: the one job that failed is the 150th.
	var runs []obj
	for i := 1; i <= 150; i++ {
		runs = append(runs, run(fmt.Sprintf("job-%03d", i), "completed", "success"))
	}
	runs[149] = run("job-150", "completed", "failure")
	e := newChecksEnv(t, func(time.Duration) commitState { return commitState{Runs: runs} })
	got, err := e.wait(e.opts())
	if err != nil || got.State != "failed" || len(got.Items) != 150 || item(got, "job-150").State != "failed" {
		t.Fatalf("150 checks ended %q, %v with %d items", got.State, err, len(got.Items))
	}
}

func TestChecks_TimesOutAfter30Minutes(t *testing.T) {
	e := newChecksEnv(t, func(time.Duration) commitState { return commitState{Runs: []obj{run("test", "in_progress", "")}} })
	got, err := e.wait(e.opts())
	if !errors.Is(err, github.ErrChecksTimedOut) {
		t.Fatalf("a check that never ends gave %q, %v", got.State, err)
	}
	if e.clock.elapsed() != 30*time.Minute {
		t.Fatalf("gave up after %s, want 30m", e.clock.elapsed())
	}
	if c := item(got, "test"); c.State != "pending" {
		t.Fatalf("the timeout does not say what was still running: %+v", got.Items)
	}
	// Every 15 seconds, not a busy loop.
	if e.reads < 115 || e.reads > 125 {
		t.Fatalf("GitHub was read %d times in 30 minutes, want about 120", e.reads)
	}
}

func TestChecks_NewerPushDropsTheWait(t *testing.T) {
	e := newChecksEnv(t, func(time.Duration) commitState { return commitState{Runs: []obj{run("test", "in_progress", "")}} })
	o := e.opts()
	o.Superseded = func() bool { return e.clock.elapsed() >= 45*time.Second }
	got, err := e.wait(o)
	if !errors.Is(err, github.ErrSuperseded) {
		t.Fatalf("a newer push gave %q, %v", got.State, err)
	}
	if e.clock.elapsed() != 45*time.Second {
		t.Fatalf("the wait was dropped after %s, want 45s", e.clock.elapsed())
	}
}

func TestChecks_AWebhookWakesTheWaitEarly(t *testing.T) {
	var mu sync.Mutex
	done := false
	e := newChecksEnv(t, func(time.Duration) commitState {
		mu.Lock()
		defer mu.Unlock()
		if done {
			return commitState{Runs: []obj{run("test", "completed", "success")}}
		}
		return commitState{Runs: []obj{run("test", "in_progress", "")}}
	})
	wake := make(chan struct{}, 1)
	first := make(chan struct{}, 1)
	o := e.opts()
	now := time.Date(2026, 11, 9, 12, 0, 0, 0, time.UTC)
	o.Clock, o.Since, o.Wake = stoppedClock{at: now}, now.Add(-time.Hour), wake
	o.Progress = func(github.Checks) {
		select {
		case first <- struct{}{}:
		default:
		}
	}
	type result struct {
		c   github.Checks
		err error
	}
	out := make(chan result, 1)
	go func() {
		c, err := e.wait(o)
		out <- result{c, err}
	}()
	select {
	case <-first: // it has read once and is waiting on a clock that never fires
	case <-time.After(10 * time.Second):
		t.Fatal("the wait never read GitHub")
	}
	mu.Lock()
	done = true
	mu.Unlock()
	wake <- struct{}{}
	select {
	case r := <-out:
		if r.err != nil || r.c.State != "passed" {
			t.Fatalf("after the wake: %q, %v", r.c.State, r.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the wake did not make it read again")
	}
}

func TestChecks_AGitHubHiccupIsRetried(t *testing.T) {
	e := newChecksEnv(t, func(d time.Duration) commitState {
		if d < 30*time.Second {
			return commitState{Code: http.StatusBadGateway}
		}
		return commitState{Runs: []obj{run("test", "completed", "success")}}
	})
	if got, err := e.wait(e.opts()); err != nil || got.State != "passed" {
		t.Fatalf("after GitHub came back: %q, %v", got.State, err)
	}

	// GitHub down for the whole wait is a timeout that says why, never a pass.
	e = newChecksEnv(t, func(time.Duration) commitState { return commitState{Code: http.StatusBadGateway} })
	got, err := e.wait(e.opts())
	if !errors.Is(err, github.ErrChecksTimedOut) || !strings.Contains(err.Error(), "502") || got.State == "passed" || got.State == "none" {
		t.Fatalf("with GitHub down throughout: %q, %v", got.State, err)
	}
}

func TestChecks_AccessRemovedEndsTheWait(t *testing.T) {
	// The repository was taken out of the installation mid-deploy.
	e := newChecksEnv(t, func(time.Duration) commitState { return commitState{Code: http.StatusNotFound} })
	got, err := e.wait(e.opts())
	if !errors.Is(err, github.ErrAccessRemoved) || e.clock.elapsed() != 0 {
		t.Fatalf("with access removed: %q, %v after %s", got.State, err, e.clock.elapsed())
	}
	// The app was uninstalled: there is no token to read with.
	e = newChecksEnv(t, func(time.Duration) commitState { return commitState{} })
	_, err = github.WaitChecks(context.Background(), e.client, fixedTokens{err: &github.Error{Status: 404, Message: "Not Found"}}, 42, "harbourpine/booking", deployedSHA, e.opts())
	if !errors.Is(err, github.ErrAccessRemoved) {
		t.Fatalf("with the app uninstalled: %v", err)
	}
	// The same, as Access says it: its token is refused with ErrAccessRemoved.
	_, err = github.WaitChecks(context.Background(), e.client, fixedTokens{err: fmt.Errorf("%w: GitHub said 404", github.ErrAccessRemoved)}, 42, "harbourpine/booking", deployedSHA, e.opts())
	if !errors.Is(err, github.ErrAccessRemoved) || e.clock.elapsed() != 0 {
		t.Fatalf("with Access refusing a token: %v after %s", err, e.clock.elapsed())
	}
	// A branch is never waited on: its checks are another commit's by then.
	if _, err := github.WaitChecks(context.Background(), e.client, fixedTokens{}, 42, "harbourpine/booking", "main", e.opts()); err == nil {
		t.Fatal("waited on a branch name")
	}
}
