// Tests for build jobs on the helper: cloning one commit with a token that
// never lands anywhere it could leak, and a build that takes a slot, streams
// its output while it runs, returns the image's ID and leaves nothing behind.
package agent_test

import (
	"context"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const testToken = "ghs_Q2xvbmVUb2tlbjEyMzQ1Njc4OTA"

// leaks says where text gives away the token or the repository's address.
func leaks(text, repoURL string) string {
	u, _ := url.Parse(repoURL)
	for _, s := range []string{testToken, repoURL, u.Host, strings.TrimSuffix(u.Path, ".git")} {
		if strings.Contains(text, s) {
			return s
		}
	}
	return ""
}

// noLeaksUnder fails if any file under dir mentions the token or the address.
func noLeaksUnder(t *testing.T, dir, repoURL string) {
	t.Helper()
	_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, _ := os.ReadFile(p)
		if s := leaks(string(b), repoURL); s != "" {
			t.Errorf("%s holds %q", p, s)
		}
		return nil
	})
}

func TestClone_TokenNeverInURLOrConfigOrLogs(t *testing.T) {
	srv := newGitServer(t, testToken,
		map[string]string{"Dockerfile": "FROM busybox:1.37\n", "api/version.txt": "one"},
		map[string]string{"api/version.txt": "two"})
	ctx := context.Background()
	parent := t.TempDir()
	dst := filepath.Join(parent, "src")
	var lines []string
	log := func(l string) { lines = append(lines, l) }

	// The older commit, not the branch's tip.
	job := proto.BuildJob{RepoURL: srv.URL, Commit: srv.Commits[0], Token: testToken}
	if err := agent.Clone(ctx, dst, job, log); err != nil {
		t.Fatalf("clone: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(dst, "api", "version.txt")); err != nil || string(b) != "one" {
		t.Fatalf("api/version.txt = %q, %v; want the first commit's", b, err)
	}
	// The build context has no Git data, and nothing Git kept is left.
	if entries, _ := os.ReadDir(parent); len(entries) != 1 {
		t.Errorf("left beside the checkout: %v", entries)
	}
	if _, err := os.Stat(filepath.Join(dst, ".git")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf(".git in the checkout: %v", err)
	}
	noLeaksUnder(t, parent, srv.URL)
	if len(lines) == 0 {
		t.Error("the clone wrote nothing to the build's log")
	}
	for _, l := range lines {
		if s := leaks(l, srv.URL); s != "" {
			t.Errorf("log line %q holds %q", l, s)
		}
	}
	// The token went in a header on every request, never in an address.
	reqs, authed := srv.seen()
	if len(reqs) == 0 {
		t.Fatal("no request reached the server")
	}
	for i, r := range reqs {
		if strings.Contains(r, testToken) || !authed[i] {
			t.Errorf("request %s: token in the address or missing from the header", r)
		}
	}

	// A token the server refuses, and a commit it does not have: plain
	// errors that give away neither the token nor the address.
	for name, j := range map[string]proto.BuildJob{
		"refused token":  {RepoURL: srv.URL, Commit: srv.Commits[0], Token: testToken + "x"},
		"missing commit": {RepoURL: srv.URL, Commit: strings.Repeat("ab", 20), Token: testToken},
	} {
		err := agent.Clone(ctx, filepath.Join(t.TempDir(), "src"), j, func(string) {})
		if err == nil {
			t.Fatalf("%s: the clone worked", name)
		}
		if s := leaks(err.Error(), srv.URL); s != "" || strings.Contains(err.Error(), j.Token) {
			t.Errorf("%s: error %q gives away %q", name, err, s)
		}
		if !strings.HasPrefix(err.Error(), "The ") && !strings.HasPrefix(err.Error(), "Could not ") {
			t.Errorf("%s: error %q is not a sentence", name, err)
		}
	}
}

// buildSetup is a helper whose builder runs Solve instead of BuildKit.
func buildSetup(t *testing.T) (*agent.Reconciler, *agent.Builder, *fakeBuilderDocker, string) {
	t.Helper()
	b, d, _ := newBuilder(ownersLimits)
	work := t.TempDir()
	b.WorkDir = work
	r := newReconciler(t, d.fakeDocker, t.TempDir())
	r.Builder = b
	return r, b, d, work
}

// logSink collects what a job sends while it runs.
type logSink struct {
	mu   sync.Mutex
	logs []proto.JobLog
}

func (s *logSink) send(l proto.JobLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = append(s.logs, l)
	return nil
}

func (s *logSink) all() []proto.JobLog {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]proto.JobLog(nil), s.logs...)
}

func TestBuild_ReturnsDigestAndStreamsLines(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{
		"api/Dockerfile": "FROM busybox:1.37\nRUN --mount=type=secret,id=NPM_TOKEN true\n",
		"api/main.txt":   "v1",
	})
	r, b, d, work := buildSetup(t)
	var got agent.ImageBuild
	b.Solve = func(ctx context.Context, req agent.ImageBuild, line func(string)) error {
		got = req
		if c, err := os.ReadFile(filepath.Join(req.Dir, "api", "main.txt")); err != nil || string(c) != "v1" {
			t.Errorf("the checkout has api/main.txt = %q, %v", c, err)
		}
		line("#1 [internal] load build definition from Dockerfile")
		time.Sleep(700 * time.Millisecond) // past one flush
		line("#5 [2/2] RUN echo npm-s3cret-value")
		line("#6 exporting to image")
		d.addImage(req.Tag, "sha256:feed")
		return nil
	}
	sink := &logSink{}
	job := proto.Job{ID: "j1", Kind: proto.JobBuild, Timeout: time.Minute, Build: &proto.BuildJob{
		RepoURL: srv.URL, Commit: srv.Commits[0], Token: testToken,
		Dockerfile: "api/Dockerfile", Context: "api", Tag: "stackstead/0190aaaa:0190bbbb-abc1234-d0190cccc",
		Args: map[string]string{"NODE_ENV": "production"}, Secrets: map[string]string{"NPM_TOKEN": "npm-s3cret-value"},
		StepKey: "build:svc1",
	}}

	res := r.RunJobWith(context.Background(), job, sink.send)
	if !res.OK || res.Digest != "sha256:feed" {
		t.Fatalf("result %+v, want OK with the image's ID", res)
	}
	if got.Dockerfile != "api/Dockerfile" || got.Context != "api" || got.Tag != job.Build.Tag ||
		got.Args["NODE_ENV"] != "production" || got.Secrets["NPM_TOKEN"] != "npm-s3cret-value" {
		t.Errorf("BuildKit was asked for %+v", got)
	}

	logs := sink.all()
	if len(logs) < 3 || !logs[0].Started || len(logs[0].Lines) != 0 {
		t.Fatalf("logs %+v, want a start first and lines in at least two batches", logs)
	}
	var lines []string
	for _, l := range logs {
		if l.JobID != "j1" || l.StepKey != "build:svc1" || l.At.IsZero() {
			t.Errorf("log %+v is not labelled with its job and step", l)
		}
		lines = append(lines, l.Lines...)
	}
	text := strings.Join(lines, "\n")
	for _, want := range []string{"#1 [internal] load build definition from Dockerfile", "#6 exporting to image"} {
		if !strings.Contains(text, want) {
			t.Errorf("the log misses %q:\n%s", want, text)
		}
	}
	// A secret the build printed is hidden before it leaves the server; the
	// token and the address never show.
	if strings.Contains(text, "npm-s3cret-value") || !strings.Contains(text, "#5 [2/2] RUN echo ") {
		t.Errorf("the secret is not hidden:\n%s", text)
	}
	if s := leaks(text, srv.URL); s != "" {
		t.Errorf("the log gives away %q", s)
	}
	if entries, _ := os.ReadDir(work); len(entries) != 0 {
		t.Errorf("the checkout was left behind: %v", entries)
	}
}

// A build folder or Dockerfile outside the checkout is refused, whether by
// its path or through a link in the repository: a build must not read the
// server's own files.
func TestBuild_RefusesPathsOutsideTheCheckout(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, b, _, work := buildSetup(t)
	b.Solve = func(context.Context, agent.ImageBuild, func(string)) error {
		t.Error("BuildKit was asked to build")
		return nil
	}
	for _, c := range []struct{ dockerfile, context string }{
		{"Dockerfile", "../.."},
		{"../../etc/passwd", "."},
		{"Dockerfile", "/etc"},
	} {
		job := proto.Job{ID: "j", Kind: proto.JobBuild, Timeout: time.Minute, Build: &proto.BuildJob{
			RepoURL: srv.URL, Commit: srv.Commits[0], Token: testToken, Dockerfile: c.dockerfile, Context: c.context, Tag: "stackstead/a:b", StepKey: "build:s",
		}}
		res := r.RunJobWith(context.Background(), job, (&logSink{}).send)
		if res.OK || !strings.Contains(res.Message, "inside the repository") {
			t.Errorf("Dockerfile %q in %q: %+v", c.dockerfile, c.context, res)
		}
	}
	if entries, _ := os.ReadDir(work); len(entries) != 0 {
		t.Errorf("checkouts were left behind: %v", entries)
	}
}

// Without build limits from the control server, a build is refused at once
// with the reason, instead of waiting for a slot that never comes.
func TestBuild_NotSetUpYet(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, b, _, _ := buildSetup(t)
	b.Set(nil, "edge-01")
	job := proto.Job{ID: "j", Kind: proto.JobBuild, Timeout: time.Minute, Build: &proto.BuildJob{
		RepoURL: srv.URL, Commit: srv.Commits[0], Dockerfile: "Dockerfile", Context: ".", Tag: "stackstead/a:b", StepKey: "build:s",
	}}
	res := r.RunJobWith(context.Background(), job, (&logSink{}).send)
	if res.OK || !strings.Contains(res.Message, "not set up for builds") {
		t.Fatalf("result %+v", res)
	}
}

// An image built here is cleaned up like any other once no deploy keeps
// it: one built for a deploy that never went live is not kept for ever (#176).
func TestBuild_ImageIsCleanedUpWhenNotKept(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, b, d, _ := buildSetup(t)
	b.Solve = func(_ context.Context, req agent.ImageBuild, _ func(string)) error {
		d.addImage(req.Tag, "sha256:feed")
		return nil
	}
	tag := "stackstead/0190aaaa:0190bbbb-abc1234-d0190cccc"
	job := proto.Job{ID: "j1", Kind: proto.JobBuild, Timeout: time.Minute, Build: &proto.BuildJob{
		RepoURL: srv.URL, Commit: srv.Commits[0], Token: testToken, Dockerfile: "Dockerfile", Context: ".", Tag: tag, StepKey: "build:s",
	}}
	if res := r.RunJobWith(context.Background(), job, (&logSink{}).send); !res.OK {
		t.Fatalf("build: %+v", res)
	}
	removed := func() []string {
		if err := r.CollectImages(context.Background()); err != nil {
			t.Fatal(err)
		}
		d.mu.Lock()
		defer d.mu.Unlock()
		return slices.Clone(d.removed)
	}
	// Its deploy may still be waiting for checks: kept for a day after it was made.
	if got := removed(); slices.Contains(got, tag) {
		t.Fatalf("removed %v right after building it", got)
	}
	later := time.Now().Add(25 * time.Hour)
	r.Now = func() time.Time { return later }
	if got := removed(); !slices.Contains(got, tag) {
		t.Fatalf("removed %v; the built image no deploy keeps is still there a day later", got)
	}
}

// A cancel for a build stops it on the server: the build slot is free
// again at once, not when the build would have finished (#175).
func TestBuild_CancelStopsTheBuild(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, b, _, _ := buildSetup(t)
	started := make(chan struct{})
	b.Solve = func(ctx context.Context, _ agent.ImageBuild, _ func(string)) error {
		close(started)
		<-ctx.Done() // a long build
		return ctx.Err()
	}
	job := proto.Job{ID: "j1", Kind: proto.JobBuild, Timeout: time.Hour, Build: &proto.BuildJob{
		RepoURL: srv.URL, Commit: srv.Commits[0], Token: testToken, Dockerfile: "Dockerfile", Context: ".", Tag: "stackstead/a:b", StepKey: "build:s",
	}}
	done := make(chan proto.JobResult, 1)
	go func() { done <- r.RunJobWith(context.Background(), job, (&logSink{}).send) }()
	<-started
	if res := r.RunJob(context.Background(), proto.Job{ID: "c1", Kind: proto.JobCancel, Target: "j1", Timeout: time.Minute}); !res.OK {
		t.Fatalf("cancel: %+v", res)
	}
	select {
	case res := <-done:
		if res.OK || !strings.Contains(res.Message, "cancelled") {
			t.Fatalf("the build after a cancel: %+v", res)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the build went on after it was cancelled")
	}
}
