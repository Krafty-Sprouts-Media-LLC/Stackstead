// Tests for what goes back to GitHub (design 5.4): a check per service on
// the deployed commit, and a deployment per environment with the live
// address. GitHub being unreachable never stops a deploy.
package github_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

const deployedSHA = "4f2a9c1e8b7d6a5f4e3d2c1b0a9f8e7d6c5b4a39"

type sentToGitHub struct {
	Method, Path, Auth string
	Body               map[string]any
}

// reportEnv is a GitHub that records what the reporter sends.
type reportEnv struct {
	t    *testing.T
	mu   sync.Mutex
	sent []sentToGitHub
	down bool
	logs []string
	rep  *github.Reporter
}

type fixedTokens struct{ err error }

func (f fixedTokens) Token(context.Context, int64) (string, error) { return "ghs_install", f.err }

func newReportEnv(t *testing.T) *reportEnv {
	t.Helper()
	e := &reportEnv{t: t}
	next := int64(500)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		e.mu.Lock()
		defer e.mu.Unlock()
		if e.down {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		s := sentToGitHub{Method: r.Method, Path: r.URL.Path, Auth: r.Header.Get("Authorization")}
		_ = json.NewDecoder(r.Body).Decode(&s.Body)
		e.sent = append(e.sent, s)
		next++
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{"id": next})
	}))
	t.Cleanup(srv.Close)
	e.rep = &github.Reporter{
		Client: &github.Client{API: srv.URL, Web: srv.URL, HTTP: srv.Client()},
		Tokens: fixedTokens{},
		Logf:   func(f string, a ...any) { e.logs = append(e.logs, fmt.Sprintf(f, a...)) },
	}
	return e
}

func (e *reportEnv) check(id int64) github.ServiceCheck {
	return github.ServiceCheck{InstallationID: 42, Repo: "harbourpine/booking", SHA: deployedSHA, Service: "booking-api",
		DetailsURL: "https://panel.example.com/w/harbourpine/deployments/d1", ID: id}
}

func output(s sentToGitHub) (title, summary string) {
	o, _ := s.Body["output"].(map[string]any)
	title, _ = o["title"].(string)
	summary, _ = o["summary"].(string)
	return
}

func TestReport_CheckRunOnTheDeployedCommitNotTheBranch(t *testing.T) {
	ctx := context.Background()
	e := newReportEnv(t)
	id := e.rep.Start(ctx, e.check(0))
	if id <= 0 || len(e.sent) != 1 {
		t.Fatalf("Start gave %d after %d requests", id, len(e.sent))
	}
	s := e.sent[0]
	if s.Method != "POST" || s.Path != "/repos/harbourpine/booking/check-runs" || s.Auth != "token ghs_install" {
		t.Fatalf("Start sent %s %s as %q", s.Method, s.Path, s.Auth)
	}
	if s.Body["name"] != "Stackstead: booking-api" || s.Body["head_sha"] != deployedSHA || s.Body["status"] != "queued" ||
		s.Body["details_url"] != "https://panel.example.com/w/harbourpine/deployments/d1" {
		t.Fatalf("Start sent %v", s.Body)
	}

	e.rep.Step(ctx, e.check(id), "Building the image")
	if len(e.sent) != 2 {
		t.Fatalf("Step made %d requests, want 1", len(e.sent)-1)
	}
	s = e.sent[1]
	title, _ := output(s)
	if s.Method != "PATCH" || s.Path != fmt.Sprintf("/repos/harbourpine/booking/check-runs/%d", id) || s.Body["status"] != "in_progress" || title != "Building the image" {
		t.Fatalf("Step sent %s %s %v", s.Method, s.Path, s.Body)
	}
	if _, has := s.Body["head_sha"]; has {
		t.Fatal("a step moved the check to another commit")
	}

	// A branch name, a short sha or nothing is never reported: the check
	// would land on whatever the branch points at by then.
	for _, ref := range []string{"main", "refs/heads/main", "4f2a9c1", "", "HEAD"} {
		c := e.check(0)
		c.SHA = ref
		if got := e.rep.Start(ctx, c); got != 0 {
			t.Fatalf("Start on %q gave check %d", ref, got)
		}
		if got := e.rep.Finish(ctx, c, true, "Live"); got != 0 {
			t.Fatalf("Finish on %q gave check %d", ref, got)
		}
		e.rep.Deployed(ctx, 42, "harbourpine/booking", ref, "production", "https://booking.example.com")
	}
	if len(e.sent) != 2 {
		t.Fatalf("something that is not a full commit id was reported: %v", e.sent[2:])
	}
}

func TestReport_FailureCarriesReasonAndLink(t *testing.T) {
	ctx := context.Background()
	e := newReportEnv(t)
	e.rep.Finish(ctx, e.check(77), false, "The build failed at step 4 of the Dockerfile: npm ci exited with 1.")
	if len(e.sent) != 1 {
		t.Fatalf("Finish made %d requests, want 1", len(e.sent))
	}
	s := e.sent[0]
	title, summary := output(s)
	if s.Method != "PATCH" || s.Path != "/repos/harbourpine/booking/check-runs/77" || s.Body["status"] != "completed" || s.Body["conclusion"] != "failure" {
		t.Fatalf("a failure sent %s %s %v", s.Method, s.Path, s.Body)
	}
	if !strings.Contains(summary, "npm ci exited with 1") || !strings.Contains(summary, "https://panel.example.com/w/harbourpine/deployments/d1") ||
		s.Body["details_url"] != "https://panel.example.com/w/harbourpine/deployments/d1" || title == "" {
		t.Fatalf("a failure said %q / %q with %v", title, summary, s.Body["details_url"])
	}

	e.rep.Finish(ctx, e.check(78), true, "Live at https://booking.example.com")
	s = e.sent[1]
	if _, summary := output(s); s.Body["conclusion"] != "success" || !strings.Contains(summary, "https://booking.example.com") {
		t.Fatalf("a success sent %v", s.Body)
	}

	// A reason longer than GitHub takes is cut, not refused.
	e.rep.Finish(ctx, e.check(79), false, strings.Repeat("x", 80_000))
	if _, summary := output(e.sent[2]); len(summary) > 65_535 || !strings.Contains(summary, "deployments/d1") {
		t.Fatalf("a long reason was sent as %d characters", len(summary))
	}
}

func TestReport_DeploymentWithLiveURLAndOlderInactive(t *testing.T) {
	ctx := context.Background()
	e := newReportEnv(t)
	e.rep.Deployed(ctx, 42, "harbourpine/booking", deployedSHA, "production", "https://booking.example.com")
	if len(e.sent) != 2 {
		t.Fatalf("Deployed made %d requests, want 2", len(e.sent))
	}
	d, st := e.sent[0], e.sent[1]
	if d.Method != "POST" || d.Path != "/repos/harbourpine/booking/deployments" || d.Body["ref"] != deployedSHA || d.Body["environment"] != "stackstead/production" ||
		d.Body["transient_environment"] != false || d.Body["auto_merge"] != false {
		t.Fatalf("the deployment was sent as %s %s %v", d.Method, d.Path, d.Body)
	}
	// An empty list, not null: GitHub would otherwise wait on every check
	// again, and the pipeline has already waited.
	if rc, ok := d.Body["required_contexts"].([]any); !ok || len(rc) != 0 {
		t.Fatalf("required_contexts = %#v, want an empty list", d.Body["required_contexts"])
	}
	if st.Method != "POST" || st.Path != "/repos/harbourpine/booking/deployments/501/statuses" || st.Body["state"] != "success" ||
		st.Body["environment_url"] != "https://booking.example.com" || st.Body["auto_inactive"] != true {
		t.Fatalf("the status was sent as %s %s %v", st.Method, st.Path, st.Body)
	}

	// No live address (a worker): the deployment is still recorded.
	e.rep.Deployed(ctx, 42, "harbourpine/booking", deployedSHA, "staging", "")
	if len(e.sent) != 4 {
		t.Fatalf("a deployment with no address made %d requests, want 2", len(e.sent)-2)
	}
	if st := e.sent[3]; st.Body["state"] != "success" || st.Body["environment_url"] != nil {
		t.Fatalf("a deployment with no address sent %v", st.Body)
	}
}

func TestReport_GitHubDownNeverFailsTheDeploy(t *testing.T) {
	ctx := context.Background()
	e := newReportEnv(t)
	e.down = true
	id := e.rep.Start(ctx, e.check(0))
	if id != 0 {
		t.Fatalf("Start gave check %d while GitHub was down", id)
	}
	e.rep.Step(ctx, e.check(id), "Building the image") // nothing to change yet
	e.rep.Deployed(ctx, 42, "harbourpine/booking", deployedSHA, "production", "https://booking.example.com")
	if len(e.logs) != 2 {
		t.Fatalf("logged %d lines, want one for the check and one for the deployment: %v", len(e.logs), e.logs)
	}
	for _, l := range e.logs {
		if strings.Contains(l, "ghs_install") {
			t.Fatalf("a token reached the log: %s", l)
		}
	}

	// GitHub is back before the deploy ends: the commit still gets its
	// result, as a finished check.
	e.down = false
	got := e.rep.Finish(ctx, e.check(0), true, "Live at https://booking.example.com")
	if got <= 0 || len(e.sent) != 1 {
		t.Fatalf("Finish gave %d after %d requests", got, len(e.sent))
	}
	s := e.sent[0]
	if s.Method != "POST" || s.Path != "/repos/harbourpine/booking/check-runs" || s.Body["head_sha"] != deployedSHA ||
		s.Body["name"] != "Stackstead: booking-api" || s.Body["status"] != "completed" || s.Body["conclusion"] != "success" {
		t.Fatalf("the late result was sent as %s %s %v", s.Method, s.Path, s.Body)
	}

	// No token (the app was removed mid-deploy) is logged the same way.
	e.rep.Tokens = fixedTokens{err: errors.New("the app is gone")}
	before := len(e.sent)
	if id := e.rep.Start(ctx, e.check(0)); id != 0 || len(e.sent) != before {
		t.Fatalf("Start without a token gave %d and sent %d requests", id, len(e.sent)-before)
	}
	// And a reporter nobody set up does nothing at all.
	var none *github.Reporter
	none.Step(ctx, e.check(5), "Building")
	none.Deployed(ctx, 42, "harbourpine/booking", deployedSHA, "production", "")
	if none.Start(ctx, e.check(0)) != 0 || none.Finish(ctx, e.check(0), true, "") != 0 {
		t.Fatal("a missing reporter reported something")
	}
}

func TestReport_CancelledWhenReplacedOrStopped(t *testing.T) {
	e := newReportEnv(t)
	e.rep.Cancel(context.Background(), e.check(77), "A newer push (4f1c2a9) replaced this deploy.")
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.sent) != 1 || e.sent[0].Method != http.MethodPatch || e.sent[0].Path != "/repos/harbourpine/booking/check-runs/77" {
		t.Fatalf("sent %+v", e.sent)
	}
	b := e.sent[0].Body
	if title, summary := output(e.sent[0]); b["status"] != "completed" || b["conclusion"] != "cancelled" || title != "Not deployed" || !strings.Contains(summary, "replaced this deploy") {
		t.Fatalf("cancel sent %v", b)
	}
}

func TestClient_BranchHeadIsTheCommitTheBranchPointsAt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/harbourpine/booking/branches/feature/sms" {
			http.Error(w, `{"message":"Branch not found"}`, http.StatusNotFound)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"name": "feature/sms", "commit": map[string]any{"sha": deployedSHA}})
	}))
	defer srv.Close()
	c := &github.Client{API: srv.URL, Web: srv.URL, HTTP: srv.Client()}
	if sha, err := c.BranchHead(context.Background(), "ghs_install", "harbourpine/booking", "feature/sms"); err != nil || sha != deployedSHA {
		t.Fatalf("head = %q, %v", sha, err)
	}
	if _, err := c.BranchHead(context.Background(), "ghs_install", "harbourpine/booking", "gone"); !github.IsNotFound(err) {
		t.Fatalf("a missing branch: %v", err)
	}
}
