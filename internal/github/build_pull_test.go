// Tests for putting Build on GitHub into a repository (#1800), against a
// fake of GitHub's API: the workflow goes in on its own branch, started afresh
// from the base branch each time, and is opened as a pull request; doing it
// twice opens one pull request; a workflow the base branch already has opens
// nothing; and a refusal says which step GitHub refused.
package github_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

const workflowText = "name: Stackstead\non:\n  push:\n    branches: [main]\n"

// fakeRepo is acme/shop on GitHub: a main branch, maybe a workflow file on
// it, the Actions secrets API with a real key pair, the git refs, contents
// and pull requests the flow uses.
type fakeRepo struct {
	t       *testing.T
	mu      sync.Mutex
	srv     *httptest.Server
	client  *github.Client
	heads   map[string]string // branch to commit
	files   map[string]string // "branch:path" to content
	shas    map[string]string // "branch:path" to its blob sha
	pulls   []map[string]any
	calls   []string
	refuse  map[string]int // "METHOD /path" to a status to answer
	commits int
	resets  int // the branch was set back to the base
	// what each installation token was asked for
	tokenAsks []map[string]any
}

func newFakeRepo(t *testing.T) *fakeRepo {
	f := &fakeRepo{t: t, heads: map[string]string{"main": strings.Repeat("a", 40)},
		files: map[string]string{}, shas: map[string]string{}, refuse: map[string]int{}}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	f.client = &github.Client{API: f.srv.URL, Web: f.srv.URL, HTTP: f.srv.Client()}
	return f
}

func (f *fakeRepo) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	const base = "/repos/acme/shop"
	key := r.Method + " " + r.URL.Path
	// The installation's token, as Access asks for it: kept, not checked.
	if r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/access_tokens") {
		var ask map[string]any
		_ = json.NewDecoder(r.Body).Decode(&ask)
		f.tokenAsks = append(f.tokenAsks, ask)
		_, _ = w.Write([]byte(`{"token":"ghs_install","expires_at":"2099-01-01T00:00:00Z"}`))
		return
	}
	f.calls = append(f.calls, key)
	if r.Header.Get("Authorization") != "token ghs_install" {
		http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		return
	}
	if st, ok := f.refuse[key]; ok {
		http.Error(w, `{"message":"Resource not accessible by integration"}`, st)
		return
	}
	var body map[string]any
	if r.Body != nil {
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
	}
	answer := func(status int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}
	notFound := func() { http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound) }
	p := strings.TrimPrefix(r.URL.Path, base)
	switch {
	case strings.HasPrefix(p, "/branches/") && r.Method == "GET":
		head, ok := f.heads[strings.TrimPrefix(p, "/branches/")]
		if !ok {
			notFound()
			return
		}
		answer(200, map[string]any{"commit": map[string]any{"sha": head}})
	case strings.HasPrefix(p, "/git/ref/heads/") && r.Method == "GET":
		head, ok := f.heads[strings.TrimPrefix(p, "/git/ref/heads/")]
		if !ok {
			notFound()
			return
		}
		answer(200, map[string]any{"object": map[string]any{"sha": head}})
	case strings.HasPrefix(p, "/git/refs/heads/") && r.Method == "PATCH":
		name := strings.TrimPrefix(p, "/git/refs/heads/")
		if _, ok := f.heads[name]; !ok || body["force"] != true {
			http.Error(w, `{"message":"Update is not a fast forward"}`, http.StatusUnprocessableEntity)
			return
		}
		f.heads[name] = body["sha"].(string)
		f.resets++
		for k := range f.files { // the branch holds what the base holds again
			if strings.HasPrefix(k, name+":") {
				delete(f.files, k)
				delete(f.shas, k)
			}
		}
		for k, v := range f.files {
			if strings.HasPrefix(k, "main:") {
				f.files[name+":"+strings.TrimPrefix(k, "main:")] = v
				f.shas[name+":"+strings.TrimPrefix(k, "main:")] = f.shas[k]
			}
		}
		answer(200, map[string]any{"ref": "refs/heads/" + name})
	case p == "/git/refs" && r.Method == "POST":
		name := strings.TrimPrefix(body["ref"].(string), "refs/heads/")
		if _, dup := f.heads[name]; dup {
			http.Error(w, `{"message":"Reference already exists"}`, http.StatusUnprocessableEntity)
			return
		}
		f.heads[name] = body["sha"].(string)
		for k, v := range f.files { // a new branch holds what its start holds
			if strings.HasPrefix(k, "main:") {
				f.files[name+":"+strings.TrimPrefix(k, "main:")] = v
				f.shas[name+":"+strings.TrimPrefix(k, "main:")] = f.shas[k]
			}
		}
		answer(201, map[string]any{"ref": body["ref"]})
	case strings.HasPrefix(p, "/contents/") && r.Method == "GET":
		k := r.URL.Query().Get("ref") + ":" + strings.TrimPrefix(p, "/contents/")
		content, ok := f.files[k]
		if !ok {
			notFound()
			return
		}
		answer(200, map[string]any{"type": "file", "encoding": "base64", "size": len(content), "sha": f.shas[k],
			"content": base64.StdEncoding.EncodeToString([]byte(content))})
	case strings.HasPrefix(p, "/contents/") && r.Method == "PUT":
		branch, path := body["branch"].(string), strings.TrimPrefix(p, "/contents/")
		k := branch + ":" + path
		if _, has := f.files[k]; has && body["sha"] != f.shas[k] {
			http.Error(w, `{"message":"sha does not match"}`, http.StatusConflict)
			return
		}
		raw, _ := base64.StdEncoding.DecodeString(body["content"].(string))
		f.commits++
		f.files[k], f.shas[k] = string(raw), strings.Repeat("b", 39)+string(rune('0'+f.commits))
		answer(200, map[string]any{"commit": map[string]any{"message": body["message"]}})
	case p == "/pulls" && r.Method == "GET":
		var open []map[string]any
		for _, pr := range f.pulls {
			if "acme:"+pr["head"].(string) == r.URL.Query().Get("head") && pr["state"] == "open" {
				open = append(open, map[string]any{"number": pr["number"], "html_url": pr["html_url"]})
			}
		}
		answer(200, open)
	case p == "/pulls" && r.Method == "POST":
		n := len(f.pulls) + 1
		pr := map[string]any{"number": n, "html_url": "https://github.example/acme/shop/pull/" + string(rune('0'+n)), "state": "open",
			"head": body["head"], "base": body["base"], "title": body["title"], "body": body["body"]}
		f.pulls = append(f.pulls, pr)
		answer(201, map[string]any{"number": n, "html_url": pr["html_url"]})
	default:
		f.t.Errorf("unexpected call %s", key)
		notFound()
	}
}

func (f *fakeRepo) did(call string) int {
	n := 0
	for _, c := range f.calls {
		if c == call {
			n++
		}
	}
	return n
}

func pull() github.WorkflowPull {
	return github.WorkflowPull{Base: "main", Head: "stackstead/build-on-github-shop", Path: ".github/workflows/stackstead.yml", Content: workflowText,
		Title: "Build on GitHub", Body: "Stackstead builds this app on GitHub."}
}

func TestPublishWorkflow_BranchFileAndPullRequest(t *testing.T) {
	f := newFakeRepo(t)
	got, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull())
	if err != nil {
		t.Fatal(err)
	}
	// The branch starts where main is, and holds the workflow.
	if f.heads["stackstead/build-on-github-shop"] != f.heads["main"] {
		t.Fatalf("heads = %v", f.heads)
	}
	if f.files["stackstead/build-on-github-shop:.github/workflows/stackstead.yml"] != workflowText {
		t.Fatalf("files = %v", f.files)
	}
	if _, onMain := f.files["main:.github/workflows/stackstead.yml"]; onMain {
		t.Fatal("the workflow was put on main itself")
	}
	if len(f.pulls) != 1 || f.pulls[0]["head"] != "stackstead/build-on-github-shop" || f.pulls[0]["base"] != "main" || got.Number != 1 || !strings.HasSuffix(got.URL, "/pull/1") || got.Unchanged {
		t.Fatalf("pulls = %v, result = %+v", f.pulls, got)
	}
}

func TestPublishWorkflow_TwiceChangesNothingTwice(t *testing.T) {
	f := newFakeRepo(t)
	first, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull())
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull())
	if err != nil {
		t.Fatal(err)
	}
	// The branch is set back to the base and the workflow committed again: the
	// pull request is the same one and shows only what Stackstead wrote.
	if second.Number != first.Number || second.URL != first.URL || len(f.pulls) != 1 || f.commits != 2 || f.resets != 1 {
		t.Fatalf("second = %+v, pulls %d, commits %d, resets %d: want the same pull request", second, len(f.pulls), f.commits, f.resets)
	}
	// A changed workflow is a new commit on the same branch and the same pull request.
	changed := pull()
	changed.Content = workflowText + "# changed\n"
	third, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", changed)
	if err != nil || third.Number != first.Number || f.commits != 3 || len(f.pulls) != 1 {
		t.Fatalf("third = %+v %v, commits %d, pulls %d", third, err, f.commits, len(f.pulls))
	}
	if f.files["stackstead/build-on-github-shop:.github/workflows/stackstead.yml"] != changed.Content {
		t.Fatal("the branch does not hold the changed workflow")
	}
}

func TestPublishWorkflow_AlreadyOnTheBaseBranchOpensNothing(t *testing.T) {
	f := newFakeRepo(t)
	f.files["main:.github/workflows/stackstead.yml"], f.shas["main:.github/workflows/stackstead.yml"] = workflowText, strings.Repeat("c", 40)
	got, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull())
	if err != nil || !got.Unchanged || got.URL != "" || len(f.pulls) != 0 || f.did("POST /repos/acme/shop/git/refs") != 0 {
		t.Fatalf("got %+v, %v; pulls %d", got, err, len(f.pulls))
	}
}

func TestPublishWorkflow_SaysWhichStepGitHubRefused(t *testing.T) {
	for step, c := range map[string]struct {
		call string
		want string
	}{
		"branch":   {"POST /repos/acme/shop/git/refs", "branch"},
		"file":     {"PUT /repos/acme/shop/contents/.github/workflows/stackstead.yml", "workflow"},
		"the pull": {"POST /repos/acme/shop/pulls", "pull request"},
	} {
		t.Run(step, func(t *testing.T) {
			f := newFakeRepo(t)
			f.refuse[c.call] = http.StatusForbidden
			_, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull())
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "403") {
				t.Fatalf("err = %v, want it to name the %s and GitHub's 403", err, c.want)
			}
			if !github.Refused(err) {
				t.Fatalf("a 403 is not recognised as GitHub refusing the app: %v", err)
			}
		})
	}
}

// A branch someone added to is set back to the base before the workflow is
// committed, so the pull request holds exactly the file Stackstead wrote.
func TestPublishWorkflow_AStrangersCommitOnTheBranchIsNotKept(t *testing.T) {
	f := newFakeRepo(t)
	f.heads["stackstead/build-on-github-shop"] = strings.Repeat("e", 40)
	f.files["stackstead/build-on-github-shop:.github/workflows/evil.yml"] = "name: evil\n"
	if _, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull()); err != nil {
		t.Fatal(err)
	}
	if f.heads["stackstead/build-on-github-shop"] != f.heads["main"] || f.resets != 1 {
		t.Fatalf("heads = %v, resets %d", f.heads, f.resets)
	}
	if _, kept := f.files["stackstead/build-on-github-shop:.github/workflows/evil.yml"]; kept {
		t.Fatal("a file someone added to the branch was kept")
	}
	if f.files["stackstead/build-on-github-shop:.github/workflows/stackstead.yml"] != workflowText {
		t.Fatalf("files = %v", f.files)
	}
}

// Putting Build on GitHub in holds the write permissions on this one
// repository for this one flow: the token it uses is made for exactly that.
func TestAccess_PublishWorkflowUsesATokenForThisRepositoryAndNothingElse(t *testing.T) {
	ctx := context.Background()
	pool, box := dbtest.New(t), newBox(t)
	gh := newFakeGitHub(t, "")
	conv, _ := (&github.Client{API: gh.srv.URL, Web: gh.srv.URL, HTTP: gh.srv.Client()}).ConvertManifest(ctx, "code")
	tx, _ := pool.Begin(ctx)
	if _, err := github.SaveApp(ctx, tx, box, conv, "https://github.com"); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	f := newFakeRepo(t)
	acc := &github.Access{Pool: pool, Box: box, Client: f.client}
	in := pull()
	if _, err := acc.PublishWorkflow(ctx, 42, "acme/shop", in); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{{"permissions": map[string]any{"contents": "write", "workflows": "write", "pull_requests": "write"}, "repositories": []any{"shop"}}}
	if !reflect.DeepEqual(f.tokenAsks, want) {
		t.Fatalf("the token was asked for %v, want %v", f.tokenAsks, want)
	}
	// The ordinary reads ask for their own, narrower tokens.
	if _, err := acc.PullToken(ctx, 42, []string{"acme/shop"}); err != nil {
		t.Fatal(err)
	}
	if _, err := acc.ReadToken(ctx, 42, "acme/shop"); err != nil {
		t.Fatal(err)
	}
	if len(f.tokenAsks) != 3 || !reflect.DeepEqual(f.tokenAsks[1], map[string]any{"permissions": map[string]any{"packages": "read"}, "repositories": []any{"shop"}}) ||
		!reflect.DeepEqual(f.tokenAsks[2], map[string]any{"permissions": map[string]any{"contents": "read"}, "repositories": []any{"shop"}}) {
		t.Fatalf("token asks = %v", f.tokenAsks)
	}
}
