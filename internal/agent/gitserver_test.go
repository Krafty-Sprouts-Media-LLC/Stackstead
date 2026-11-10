// A Git server for tests: real repositories served over smart HTTP by git
// http-backend, answering only clients that send the token the way GitHub
// takes an installation token (basic auth as x-access-token).
package agent_test

import (
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type gitServer struct {
	URL     string   // the repository's address
	Commits []string // in order, oldest first

	mu       sync.Mutex
	requests []string // each request's address, with its query
	authed   []bool   // whether each carried the right token
}

// newGitServer makes a repository with one commit per map of files (each
// commit writes its files over the last one's) and serves it.
func newGitServer(t *testing.T, token string, commits ...map[string]string) *gitServer {
	t.Helper()
	gitBin, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	work := filepath.Join(root, "work")
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(gitBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_NOSYSTEM=1")
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	git(work, "init", "-q", "-b", "main")
	git(work, "config", "core.autocrlf", "false")
	s := &gitServer{}
	for i, files := range commits {
		for name, content := range files {
			p := filepath.Join(work, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		git(work, "add", "-A")
		git(work, "commit", "-q", "-m", "commit "+string(rune('1'+i)))
		s.Commits = append(s.Commits, git(work, "rev-parse", "HEAD"))
	}
	git(root, "clone", "-q", "--bare", work, "repo.git")
	bare := filepath.Join(root, "repo.git")
	// GitHub lets a client fetch any commit it can reach by its hash.
	git(bare, "config", "uploadpack.allowAnySHA1InWant", "true")
	git(bare, "config", "http.receivepack", "false")

	backend := &cgi.Handler{
		Path: gitBin, Args: []string{"http-backend"}, Dir: root,
		Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "GIT_CONFIG_NOSYSTEM=1"},
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		good := ok && user == "x-access-token" && pass == token
		s.mu.Lock()
		s.requests = append(s.requests, r.URL.String())
		s.authed = append(s.authed, good)
		s.mu.Unlock()
		if !good {
			w.Header().Set("WWW-Authenticate", `Basic realm="GitHub"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		backend.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	s.URL = srv.URL + "/repo.git"
	return s
}

// seen returns the addresses requested so far, and whether each carried the
// right token.
func (s *gitServer) seen() ([]string, []bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.requests...), append([]bool(nil), s.authed...)
}
