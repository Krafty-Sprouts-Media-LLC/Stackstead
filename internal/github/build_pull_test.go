// Tests for putting Build on GitHub into a repository (#1800), against a
// fake of GitHub's API: the repository's secret is sealed with its public
// key (libsodium's sealed box) and nothing else holds the token; the
// workflow goes in on its own branch and is opened as a pull request; doing
// it twice changes nothing twice; a workflow the branch already has opens
// nothing; and a refusal says which step GitHub refused.
package github_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"golang.org/x/crypto/nacl/box"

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
	pub     *[32]byte
	priv    *[32]byte
	secrets map[string]string // name to the value the key opened
	heads   map[string]string // branch to commit
	files   map[string]string // "branch:path" to content
	shas    map[string]string // "branch:path" to its blob sha
	pulls   []map[string]any
	calls   []string
	refuse  map[string]int // "METHOD /path" to a status to answer
	commits int
	// what each installation token was asked for
	tokenAsks []map[string]any
}

func newFakeRepo(t *testing.T) *fakeRepo {
	pub, priv, _ := box.GenerateKey(rand.Reader)
	f := &fakeRepo{t: t, pub: pub, priv: priv, secrets: map[string]string{}, heads: map[string]string{"main": strings.Repeat("a", 40)},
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
	case p == "/actions/secrets/public-key" && r.Method == "GET":
		answer(200, map[string]any{"key_id": "k1", "key": base64.StdEncoding.EncodeToString(f.pub[:])})
	case strings.HasPrefix(p, "/actions/secrets/") && r.Method == "PUT":
		sealed, err := base64.StdEncoding.DecodeString(body["encrypted_value"].(string))
		if err != nil || body["key_id"] != "k1" {
			f.t.Errorf("secret body = %v (%v)", body, err)
		}
		opened, ok := box.OpenAnonymous(nil, sealed, f.pub, f.priv)
		if !ok {
			f.t.Errorf("the secret was not sealed with the repository's key")
		}
		f.secrets[strings.TrimPrefix(p, "/actions/secrets/")] = string(opened)
		w.WriteHeader(http.StatusCreated)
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

func pull(secret string) github.WorkflowPull {
	return github.WorkflowPull{Base: "main", Head: "stackstead/build-on-github-shop", Path: ".github/workflows/stackstead.yml", Content: workflowText,
		SecretName: "STACKSTEAD_TOKEN", Secret: secret, Title: "Build on GitHub", Body: "Stackstead builds this app on GitHub."}
}

func TestPublishWorkflow_SecretBranchFileAndPullRequest(t *testing.T) {
	f := newFakeRepo(t)
	got, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull("ss_d_thetoken"))
	if err != nil {
		t.Fatal(err)
	}
	// The repository's secret is the token, opened with the repository's own key.
	if f.secrets["STACKSTEAD_TOKEN"] != "ss_d_thetoken" {
		t.Fatalf("secrets = %v", f.secrets)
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
	// The token went only to the secret: not into the pull request or any commit.
	for _, pr := range f.pulls {
		if b, _ := json.Marshal(pr); strings.Contains(string(b), "ss_d_thetoken") {
			t.Fatalf("the token is in the pull request: %s", b)
		}
	}
	for k, v := range f.files {
		if strings.Contains(v, "ss_d_thetoken") {
			t.Fatalf("the token is in %s", k)
		}
	}
}

func TestPublishWorkflow_TwiceChangesNothingTwice(t *testing.T) {
	f := newFakeRepo(t)
	first, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull("ss_d_one"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull("ss_d_two"))
	if err != nil {
		t.Fatal(err)
	}
	if second.Number != first.Number || second.URL != first.URL || len(f.pulls) != 1 || f.commits != 1 {
		t.Fatalf("second = %+v, pulls %d, commits %d: want the same pull request, no second commit", second, len(f.pulls), f.commits)
	}
	// The secret is the new token, so the one just made is the one that works.
	if f.secrets["STACKSTEAD_TOKEN"] != "ss_d_two" {
		t.Fatalf("secret = %q", f.secrets["STACKSTEAD_TOKEN"])
	}
	// A changed workflow is a new commit on the same branch and the same pull request.
	changed := pull("ss_d_three")
	changed.Content = workflowText + "# changed\n"
	third, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", changed)
	if err != nil || third.Number != first.Number || f.commits != 2 || len(f.pulls) != 1 {
		t.Fatalf("third = %+v %v, commits %d, pulls %d", third, err, f.commits, len(f.pulls))
	}
	if f.files["stackstead/build-on-github-shop:.github/workflows/stackstead.yml"] != changed.Content {
		t.Fatal("the branch does not hold the changed workflow")
	}
}

func TestPublishWorkflow_AlreadyOnTheBaseBranchOpensNothing(t *testing.T) {
	f := newFakeRepo(t)
	f.files["main:.github/workflows/stackstead.yml"], f.shas["main:.github/workflows/stackstead.yml"] = workflowText, strings.Repeat("c", 40)
	got, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull("ss_d_tok"))
	if err != nil || !got.Unchanged || got.URL != "" || len(f.pulls) != 0 || f.did("POST /repos/acme/shop/git/refs") != 0 {
		t.Fatalf("got %+v, %v; pulls %d", got, err, len(f.pulls))
	}
	if f.secrets["STACKSTEAD_TOKEN"] != "ss_d_tok" {
		t.Fatal("the secret was not set: the workflow on main needs it")
	}
}

func TestPublishWorkflow_SaysWhichStepGitHubRefused(t *testing.T) {
	for step, c := range map[string]struct {
		call string
		want string
	}{
		"secret":   {"PUT /repos/acme/shop/actions/secrets/STACKSTEAD_TOKEN", "secret"},
		"branch":   {"POST /repos/acme/shop/git/refs", "branch"},
		"file":     {"PUT /repos/acme/shop/contents/.github/workflows/stackstead.yml", "workflow"},
		"the pull": {"POST /repos/acme/shop/pulls", "pull request"},
	} {
		t.Run(step, func(t *testing.T) {
			f := newFakeRepo(t)
			f.refuse[c.call] = http.StatusForbidden
			_, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", pull("ss_d_secret"))
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "403") {
				t.Fatalf("err = %v, want it to name the %s and GitHub's 403", err, c.want)
			}
			if strings.Contains(err.Error(), "ss_d_secret") {
				t.Fatal("the token is in the error")
			}
			if !github.Refused(err) {
				t.Fatalf("a 403 is not recognised as GitHub refusing the app: %v", err)
			}
		})
	}
}

func TestSealSecret_OnlyTheRepositoryCanOpenIt(t *testing.T) {
	pub, priv, _ := box.GenerateKey(rand.Reader)
	a, err := github.SealSecret(base64.StdEncoding.EncodeToString(pub[:]), "ss_d_value")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := github.SealSecret(base64.StdEncoding.EncodeToString(pub[:]), "ss_d_value")
	if a == b {
		t.Fatal("two seals of the same value are the same: no fresh key each time")
	}
	raw, _ := base64.StdEncoding.DecodeString(a)
	if opened, ok := box.OpenAnonymous(nil, raw, pub, priv); !ok || string(opened) != "ss_d_value" {
		t.Fatalf("opened = %q, %v", opened, ok)
	}
	if strings.Contains(a, "ss_d_value") || strings.Contains(string(raw), "ss_d_value") {
		t.Fatal("the value is in the sealed text")
	}
	if _, err := github.SealSecret("not base64!", "x"); err == nil {
		t.Fatal("a bad key was accepted")
	}
	if _, err := github.SealSecret(base64.StdEncoding.EncodeToString([]byte("short")), "x"); err == nil {
		t.Fatal("a key of the wrong length was accepted")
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
	in := pull("ss_d_tok")
	in.Head = "stackstead/build-on-github-shop"
	if _, err := acc.PublishWorkflow(ctx, 42, "acme/shop", in); err != nil {
		t.Fatal(err)
	}
	want := []map[string]any{{"permissions": map[string]any{"contents": "write", "workflows": "write", "pull_requests": "write", "secrets": "write"}, "repositories": []any{"shop"}}}
	if !reflect.DeepEqual(f.tokenAsks, want) {
		t.Fatalf("the token was asked for %v, want %v", f.tokenAsks, want)
	}
	// The ordinary reads ask for their own, narrower tokens.
	if _, err := acc.PullToken(ctx, 42); err != nil {
		t.Fatal(err)
	}
	if _, err := acc.ReadToken(ctx, 42, "acme/shop"); err != nil {
		t.Fatal(err)
	}
	if len(f.tokenAsks) != 3 || !reflect.DeepEqual(f.tokenAsks[1], map[string]any{"permissions": map[string]any{"packages": "read"}}) ||
		!reflect.DeepEqual(f.tokenAsks[2], map[string]any{"permissions": map[string]any{"contents": "read"}, "repositories": []any{"shop"}}) {
		t.Fatalf("token asks = %v", f.tokenAsks)
	}
}

// A step after the secret fails: the result still says the secret was
// changed, and one before it says it was not.
func TestPublishWorkflow_SaysWhetherTheSecretWasChangedWhenAStepFails(t *testing.T) {
	f := newFakeRepo(t)
	f.refuse["POST /repos/acme/shop/pulls"] = http.StatusForbidden
	in := pull("ss_d_tok")
	in.Head = "stackstead/build-on-github-shop"
	got, err := f.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", in)
	if err == nil || !got.SecretSet || got.URL != "" {
		t.Fatalf("got %+v, %v: want an error with SecretSet", got, err)
	}
	g := newFakeRepo(t)
	g.refuse["PUT /repos/acme/shop/actions/secrets/STACKSTEAD_TOKEN"] = http.StatusForbidden
	got, err = g.client.PublishWorkflow(t.Context(), "ghs_install", "acme/shop", in)
	if err == nil || got.SecretSet {
		t.Fatalf("got %+v, %v: want an error and the secret untouched", got, err)
	}
}
