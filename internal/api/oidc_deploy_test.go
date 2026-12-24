// Tests for the deploy call a Build on GitHub workflow makes (#1800): it signs
// in with GitHub's token for its run, which Stackstead checks itself against a
// fake of GitHub's keys. Only the app's own workflow, on the branch the app
// deploys from, for a push of the commit it names, deploys.
package api_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const oidcIssuer = "https://token.actions.githubusercontent.com"

// workflowDigest is what the run's build of each part reports.
var workflowDigest = "sha256:" + strings.Repeat("a", 64)

// runSigner makes the tokens GitHub would give a run, signed by a key a fake
// key set publishes.
type runSigner struct {
	key  *rsa.PrivateKey
	srv  *httptest.Server
	kids map[string]bool
}

func newRunSigner(t *testing.T) *runSigner {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	s := &runSigner{key: k, kids: map[string]bool{"k1": true}}
	s.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var keys []map[string]string
		for kid := range s.kids {
			keys = append(keys, map[string]string{
				"kty": "RSA", "alg": "RS256", "use": "sig", "kid": kid,
				"n": base64.RawURLEncoding.EncodeToString(k.N.Bytes()),
				"e": base64.RawURLEncoding.EncodeToString(big.NewInt(int64(k.E)).Bytes()),
			})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	t.Cleanup(s.srv.Close)
	return s
}

func (s *runSigner) oidc() *github.OIDC {
	return &github.OIDC{Issuer: oidcIssuer, JWKSURL: s.srv.URL, HTTP: s.srv.Client()}
}

// token is a good token for the fixture's app, changed by mod.
func (s *runSigner) token(t *testing.T, mod func(map[string]any)) string {
	t.Helper()
	now := time.Now()
	c := map[string]any{
		"iss": oidcIssuer, "aud": "https://control.example.com", "sub": "repo:Acme/booking:ref:refs/heads/main",
		"repository": "Acme/booking", "repository_id": "4242", "ref": "refs/heads/main", "ref_type": "branch",
		"event_name": "push", "sha": sha,
		"job_workflow_ref": "Acme/booking/.github/workflows/stackstead-booking.yml@refs/heads/main",
		"iat":              now.Unix(), "nbf": now.Unix(), "exp": now.Add(5 * time.Minute).Unix(),
	}
	if mod != nil {
		mod(c)
	}
	head, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": "k1"})
	body, _ := json.Marshal(c)
	signing := base64.RawURLEncoding.EncodeToString(head) + "." + base64.RawURLEncoding.EncodeToString(body)
	sum := sha256.Sum256([]byte(signing))
	sig, err := rsa.SignPKCS1v15(rand.Reader, s.key, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return signing + "." + base64.RawURLEncoding.EncodeToString(sig)
}

// newOIDCEnv is newBuildEnv whose GitHub sign-in keys are the signer's.
func newOIDCEnv(t *testing.T, gh *fakeBranchGitHub, change func(*api.Deps)) (*env, *runSigner) {
	t.Helper()
	signer := newRunSigner(t)
	return newBuildEnv(t, gh, func(d *api.Deps) {
		d.OIDC = signer.oidc()
		if change != nil {
			change(d)
		}
	}), signer
}

// workflowBody is the call the workflow makes: every built part's digest.
func workflowBody(tag string) string {
	b, _ := json.Marshal(map[string]any{"tag": tag, "run": runLink, "digests": map[string]string{"web": workflowDigest, "worker": workflowDigest}})
	return string(b)
}

// githubApp is an app built on GitHub whose repository id is known.
func (e *env) githubApp(t *testing.T) buildApp {
	t.Helper()
	a := e.buildApp(t)
	if code, out := e.do(a.owner, "PUT", a.base+"/projects/"+a.project+"/build-where", map[string]any{"where": "github"}); code != 200 {
		t.Fatalf("switch = %d %v", code, out)
	}
	if _, err := e.deps.Pool.Exec(t.Context(), `update projects set build_repo_id = 4242 where id = $1`, a.project); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestWorkflowDeploysTheAppWithItsOwnSignIn(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	a := e.githubApp(t)
	code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha))
	ids, _ := out["deploymentIds"].([]any)
	// The app's never-deployed ready-made part (cache) is deployed first
	// (#1841), and the answer is a built part's deployment, not its.
	if code != 200 || out["status"] != "succeeded" || len(ids) != 3 {
		t.Fatalf("deploy = %d %v", code, out)
	}
	var answerBuilt string
	if err := e.deps.Pool.QueryRow(t.Context(), `select built_on from deployments where id = $1`, out["deploymentId"]).Scan(&answerBuilt); err != nil || answerBuilt != "github" {
		t.Fatalf("the answer %v is built on %q, %v", out["deploymentId"], answerBuilt, err)
	}
	// Each part runs its image at the commit, pinned by the digest the run built.
	if image, tag := a.live(t, e, a.web); image != "ghcr.io/acme/booking/web" || tag != sha+"@"+workflowDigest {
		t.Fatalf("web runs %s:%s", image, tag)
	}
	var n int
	if err := e.deps.Pool.QueryRow(t.Context(), `select count(*) from deployments where built_on = 'github' and ci_run = $1 and trigger = 'ci'`, runLink).Scan(&n); err != nil || n != 2 {
		t.Fatalf("deployments built on GitHub with the run = %d, %v", n, err)
	}
}

// #1843: an app that deploys on tags takes a run of a tag that matches, and no
// other run started by a push.
func TestWorkflowDeploysATaggedVersion(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	a := e.githubApp(t)
	run := func(ref, kind string) string {
		return signer.token(t, func(c map[string]any) {
			c["ref"], c["ref_type"] = ref, kind
			c["job_workflow_ref"] = "Acme/booking/.github/workflows/stackstead-booking.yml@" + ref
		})
	}
	if code, _ := e.ci(t, run("refs/tags/v1.4.0", "tag"), "/api/v1/deploy", workflowBody(sha)); code != 403 {
		t.Fatalf("a tag deployed an app that deploys on pushes: %d", code)
	}
	if _, err := e.deps.Pool.Exec(t.Context(), `update environments set deploy_tags = 'v*' where project_id = $1`, a.project); err != nil {
		t.Fatal(err)
	}
	if code, out := e.ci(t, run("refs/heads/main", "branch"), "/api/v1/deploy", workflowBody(sha)); code != 403 || !strings.Contains(errMessage(out), "Set Build on GitHub up again") {
		t.Fatalf("a push = %d %v", code, out)
	}
	if code, out := e.ci(t, run("refs/tags/nightly", "tag"), "/api/v1/deploy", workflowBody(sha)); code != 403 {
		t.Fatalf("a tag that does not match = %d %v", code, out)
	}
	if code, out := e.ci(t, run("refs/tags/v1.4.0", "tag"), "/api/v1/deploy", workflowBody(sha)); code != 200 || out["status"] != "succeeded" {
		t.Fatalf("the tag = %d %v", code, out)
	}
}

// #2185: the workflow keeps the name it was set up with, so renaming the app
// does not stop its deploys.
func TestWorkflowDeploysAnAppRenamedSince(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	a := e.githubApp(t)
	code, out := e.do(a.owner, "PATCH", a.base+"/projects/"+a.project, map[string]any{"name": "Harbour Tables"})
	if code != 200 || out["slug"] != "harbour-tables" {
		t.Fatalf("rename = %d %v, want its new short name", code, out)
	}
	if code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha)); code != 200 || out["status"] != "succeeded" {
		t.Fatalf("deploy after a rename = %d %v", code, out)
	}
	if image, _ := a.live(t, e, a.web); image != "ghcr.io/acme/booking/web" {
		t.Fatalf("web runs %s", image)
	}
}

// A run started by hand from GitHub's Actions tab (workflow_dispatch, #1907)
// is the same run as a push: it is on the branch, at the branch's head.
func TestWorkflowDeploysARunStartedByHand(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	e.githubApp(t)
	code, out := e.ci(t, signer.token(t, func(c map[string]any) { c["event_name"] = "workflow_dispatch" }), "/api/v1/deploy", workflowBody(sha))
	if code != 200 || out["status"] != "succeeded" {
		t.Fatalf("deploy of a run started by hand = %d %v", code, out)
	}
	// Run from another branch, it is refused all the same.
	code, out = e.ci(t, signer.token(t, func(c map[string]any) {
		c["event_name"] = "workflow_dispatch"
		c["ref"] = "refs/heads/feature"
	}), "/api/v1/deploy", workflowBody(sha))
	if code != 403 || !strings.Contains(errMessage(out), "branch main") {
		t.Fatalf("a run started by hand on another branch = %d %v", code, out)
	}
}

func TestWorkflowDeployRefusesWhatIsNotTheAppsOwnRun(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	a := e.githubApp(t)
	other := strings.Repeat("9", 40)
	for name, c := range map[string]struct {
		mod  func(map[string]any)
		code int
		want string
	}{
		"another audience": {func(c map[string]any) { c["aud"] = "https://elsewhere.example.com" }, 401, "audience"},
		"another issuer":   {func(c map[string]any) { c["iss"] = "https://evil.example.com" }, 401, ""},
		"expired":          {func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() }, 401, ""},
		"another repository": {func(c map[string]any) {
			c["repository"] = "Acme/other"
			c["repository_id"] = "1"
			c["job_workflow_ref"] = "Acme/other/.github/workflows/stackstead-booking.yml@refs/heads/main"
		}, 403, "Set Build on GitHub up"},
		"another branch": {func(c map[string]any) { c["ref"] = "refs/heads/feature" }, 403, "branch main"},
		"a tag":          {func(c map[string]any) { c["ref"] = "refs/tags/v1"; c["ref_type"] = "tag" }, 403, "branch main"},
		"not a push":     {func(c map[string]any) { c["event_name"] = "pull_request" }, 403, "push"},
		"another commit": {func(c map[string]any) { c["sha"] = other }, 403, "other than the one"},
		"another workflow": {func(c map[string]any) {
			c["job_workflow_ref"] = "Acme/booking/.github/workflows/ci.yml@refs/heads/main"
		}, 403, "not one of Stackstead's"},
		"the workflow of another branch": {func(c map[string]any) {
			c["job_workflow_ref"] = "Acme/booking/.github/workflows/stackstead-booking.yml@refs/heads/feature"
		}, 403, "branch main"},
	} {
		code, out := e.ci(t, signer.token(t, c.mod), "/api/v1/deploy", workflowBody(sha))
		if code != c.code || !strings.Contains(errMessage(out), c.want) {
			t.Errorf("%s: %d %v, want %d with %q", name, code, out, c.code, c.want)
		}
	}
	// A token signed by another key is not GitHub's.
	forged := newRunSigner(t)
	if code, out := e.ci(t, forged.token(t, nil), "/api/v1/deploy", workflowBody(sha)); code != 401 {
		t.Errorf("forged token = %d %v", code, out)
	}
	var n int
	if err := e.deps.Pool.QueryRow(t.Context(), `select count(*) from deployments`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d deployments were made by refused calls, %v", n, err)
	}
	_ = a
}

func TestWorkflowDeployNeedsEveryDigestAndTheBranchHead(t *testing.T) {
	gh := &fakeBranchGitHub{}
	e, signer := newOIDCEnv(t, gh, nil)
	e.githubApp(t)
	tok := signer.token(t, nil)
	if code, out := e.ci(t, tok, "/api/v1/deploy", `{"tag":"`+sha+`","digests":{"web":"`+workflowDigest+`"}}`); code != 422 || !strings.Contains(errMessage(out), "worker") {
		t.Fatalf("a call without the worker's digest = %d %v", code, out)
	}
	gh.compare = func(string) (string, bool) { return "diverged", true }
	if code, out := e.ci(t, tok, "/api/v1/deploy", workflowBody(sha)); code != 422 || !strings.Contains(errMessage(out), "not on the branch main") {
		t.Fatalf("a commit off the branch = %d %v", code, out)
	}
}

// An app switched to GitHub but not set up has no repository id, so a token
// whose repository name matches is still refused.
func TestWorkflowDeployNeedsSetUpFromTheDashboard(t *testing.T) {
	e, signer := newOIDCEnv(t, nil, nil)
	a := e.buildApp(t)
	e.do(a.owner, "PUT", a.base+"/projects/"+a.project+"/build-where", map[string]any{"where": "github"})
	code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha))
	if code != 403 || !strings.Contains(errMessage(out), "Set Build on GitHub up from the dashboard first") {
		t.Fatalf("deploy of an app not set up = %d %v", code, out)
	}
	// Set up, but the installation has been removed from GitHub: refused too.
	if _, err := e.deps.Pool.Exec(t.Context(), `update projects set build_repo_id = 4242 where id = $1`, a.project); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(t.Context(), `update github_installations set removed_at = now()`); err != nil {
		t.Fatal(err)
	}
	if code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha)); code != 403 {
		t.Fatalf("deploy through a removed installation = %d %v", code, out)
	}
}

// #1847: when the wait runs out while the app's database still starts, the
// answer's deploymentId and url name the same deployment, a built part's.
func TestWorkflowDeployAnswersWithOneDeploymentWhenTheWaitRunsOut(t *testing.T) {
	old := api.CIWait
	api.CIWait = 700 * time.Millisecond
	t.Cleanup(func() { api.CIWait = old })
	signer := newRunSigner(t)
	healthy := &healthyServer{stall: func(j proto.Job) bool { return j.Kind == proto.JobStart && j.Service.Name == "cache" }}
	e := newServerEnvEngine(t, healthy, func(d *api.Deps) { d.OIDC = signer.oidc() }, (&fakeBranchGitHub{}).engine(t))
	e.githubApp(t)
	code, out := e.ci(t, signer.token(t, nil), "/api/v1/deploy", workflowBody(sha))
	id, _ := out["deploymentId"].(string)
	url, _ := out["url"].(string)
	ids, _ := out["deploymentIds"].([]any)
	if code != 202 || out["status"] != "running" || len(ids) != 3 {
		t.Fatalf("deploy = %d %v, want 202 still running with three deployments", code, out)
	}
	if id == "" || !strings.HasSuffix(url, "/"+id) {
		t.Fatalf("deploymentId %q and url %q name different deployments", id, url)
	}
	var built string
	if err := e.deps.Pool.QueryRow(t.Context(), `select coalesce(built_on, '') from deployments where id = $1`, id).Scan(&built); err != nil || built != "github" {
		t.Fatalf("the answer is built on %q, %v, want a built part's deployment", built, err)
	}
}
