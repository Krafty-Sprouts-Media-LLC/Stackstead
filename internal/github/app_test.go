// Tests for the GitHub App setup: the manifest asks for exactly what the
// design allows, setup states are single use, short-lived and bound to one
// person, the app's keys are sealed and a second app is refused, an
// installation is checked with GitHub before it is saved, installation
// tokens are reused until a minute before they expire, and GitHub Enterprise
// addresses work.
package github_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestManifest_PermissionsAndEventsExactly(t *testing.T) {
	m := github.ManifestFor("https://panel.example.com/", "harbourpine")
	// pull_requests write and the pull_request event: previews (#1306).
	// Build on GitHub (#1800) adds packages read (pull the images its
	// workflow pushes), contents write and workflows write (add the workflow
	// as a pull request) and secrets write (the repository's deploy token).
	want := map[string]string{"contents": "write", "metadata": "read", "statuses": "read", "checks": "write", "deployments": "write", "pull_requests": "write",
		"packages": "read", "workflows": "write", "secrets": "write"}
	if len(m.DefaultPermissions) != len(want) {
		t.Fatalf("permissions = %v, want exactly %v", m.DefaultPermissions, want)
	}
	for k, v := range want {
		if m.DefaultPermissions[k] != v {
			t.Fatalf("permission %s = %q, want %q", k, m.DefaultPermissions[k], v)
		}
	}
	events := slices.Clone(m.DefaultEvents)
	slices.Sort(events)
	// GitHub sends installation and installation_repositories to every app
	// and refuses them in a manifest's default events (#359).
	if !slices.Equal(events, []string{"check_run", "check_suite", "pull_request", "push", "repository"}) {
		t.Fatalf("events = %v", events)
	}
	if m.Public || m.RedirectURL != "https://panel.example.com/api/v1/github/manifest" || m.HookAttributes.URL != "https://panel.example.com/hooks/github" {
		t.Fatalf("manifest = %+v", m)
	}
}

// The install return must carry a code that stands for the person, so the
// manifest asks for their authorisation during install; GitHub then returns
// to the callback address, and no setup address is given.
func TestManifest_AsksForThePersonsAuthorisationOnInstall(t *testing.T) {
	m := github.ManifestFor("https://panel.example.com/", "")
	if !m.RequestOAuthOnInstall || !slices.Equal(m.CallbackURLs, []string{"https://panel.example.com/api/v1/github/installed"}) {
		t.Fatalf("manifest = %+v", m)
	}
	raw, _ := json.Marshal(m)
	if strings.Contains(string(raw), "setup_url") || strings.Contains(string(raw), "setup_on_update") {
		t.Fatalf("manifest still names a setup address: %s", raw)
	}
}

func TestSetupState_SingleUseExpiresAndBoundToPerson(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	a, _ := store.CreateUser(ctx, pool, "a@example.com", "x", true)
	b, _ := store.CreateUser(ctx, pool, "b@example.com", "x", true)

	st, err := github.StartSetup(ctx, pool, a.ID, github.PurposeManifest)
	if err != nil || len(st) < 40 {
		t.Fatalf("state = %q, %v", st, err)
	}
	var stored []byte
	_ = pool.QueryRow(ctx, `select hash from github_setup_states`).Scan(&stored)
	if bytes.Contains(stored, []byte(st)) {
		t.Fatal("the state is stored as it is, not as a hash")
	}
	if _, err := github.ConsumeState(ctx, pool, st, b.ID); err == nil {
		t.Fatal("another person used the state")
	}
	// ...and their attempt did not spoil it for its owner.
	purpose, err := github.ConsumeState(ctx, pool, st, a.ID)
	if err != nil || purpose != github.PurposeManifest {
		t.Fatalf("consume = %q, %v", purpose, err)
	}
	if _, err := github.ConsumeState(ctx, pool, st, a.ID); err == nil {
		t.Fatal("the state worked twice")
	}
	old, _ := github.StartSetup(ctx, pool, a.ID, github.PurposeManifest)
	_, _ = pool.Exec(ctx, `update github_setup_states set created_at = now() - interval '11 minutes'`)
	if _, err := github.ConsumeState(ctx, pool, old, a.ID); err == nil {
		t.Fatal("an 11-minute-old state worked")
	}
}

// fakeGitHub answers the few calls the setup makes.
type fakeGitHub struct {
	srv       *httptest.Server
	key       *rsa.PrivateKey
	tokens    atomic.Int32
	expiresIn time.Duration
	known     map[int64]bool
	paths     []string
	// what each installation token was asked for (a nil entry: no body)
	tokenAsks []map[string]any
	// what the code exchange and the person's installation list received
	exchange map[string]string
	userAuth string
	userURL  string
	// what the person can do with the installation's repositories
	personAdmin bool // the person administers repository 7
	secondRepo  bool // the installation also covers repository 8, which the person cannot see
	noRepos     bool // the installation covers nothing yet
	reposAuth   string
	// the app's webhook (#1657): where it goes, what GET answers, and every PATCH
	hookURL    string
	hookStatus int
	hookReads  atomic.Int32
	hookPatch  []map[string]any
	// the app as GET /app describes it (nil: everything Stackstead needs)
	appPerms  map[string]string
	appEvents []string
}

func newFakeGitHub(t *testing.T, prefix string) *fakeGitHub {
	t.Helper()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	f := &fakeGitHub{key: key, expiresIn: time.Hour, known: map[int64]bool{42: true}, personAdmin: true}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+prefix+"/app", func(w http.ResponseWriter, r *http.Request) {
		if !f.signedByKey(r) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		perms, events := f.appPerms, f.appEvents
		if perms == nil {
			perms = github.Permissions
		}
		if events == nil {
			events = github.Events
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 9001, "slug": "stackstead-panel", "client_id": "Iv1.abc", "owner": map[string]any{"login": "harbourpine"}, "permissions": perms, "events": events})
	})
	mux.HandleFunc("POST "+prefix+"/applications/{cid}/token", func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "Iv1.abc" && p == "client-secret-value" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(http.StatusUnauthorized)
	})
	mux.HandleFunc("GET "+prefix+"/app/hook/config", func(w http.ResponseWriter, _ *http.Request) {
		f.hookReads.Add(1)
		if f.hookStatus != 0 {
			w.WriteHeader(f.hookStatus)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"url": f.hookURL, "content_type": "json", "secret": "********"})
	})
	mux.HandleFunc("PATCH "+prefix+"/app/hook/config", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.hookPatch = append(f.hookPatch, body)
		if u, ok := body["url"].(string); ok {
			f.hookURL = u
		}
		_ = json.NewEncoder(w).Encode(body)
	})
	mux.HandleFunc("POST "+prefix+"/app-manifests/{code}/conversions", func(w http.ResponseWriter, r *http.Request) {
		pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 9001, "slug": "stackstead-panel", "client_id": "Iv1.abc", "client_secret": "client-secret-value",
			"webhook_secret": "webhook-secret-value", "pem": string(pemKey), "owner": map[string]any{"login": "harbourpine"}, "html_url": "https://github.com/apps/stackstead-panel"})
	})
	mux.HandleFunc("GET "+prefix+"/app/installations", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`[{"id":42,"account":{"login":"harbourpine","type":"Organization"}},{"id":44,"account":{"login":"someone-else","type":"Organization"}}]`))
	})
	mux.HandleFunc("GET "+prefix+"/app/installations/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.paths = append(f.paths, r.URL.Path)
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(401)
			return
		}
		id := r.PathValue("id")
		if id == "44" {
			_ = json.NewEncoder(w).Encode(map[string]any{"id": 44, "account": map[string]any{"login": "someone-else", "type": "Organization"}})
			return
		}
		if id != "42" {
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 42, "account": map[string]any{"login": "harbourpine", "type": "Organization"}})
	})
	mux.HandleFunc("POST "+prefix+"/app/installations/{id}/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		n := f.tokens.Add(1)
		var ask map[string]any
		_ = json.NewDecoder(r.Body).Decode(&ask)
		f.tokenAsks = append(f.tokenAsks, ask)
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "ghs_token" + string(rune('0'+n)), "expires_at": time.Now().Add(f.expiresIn).UTC().Format(time.RFC3339)})
	})
	mux.HandleFunc("GET "+prefix+"/installation/repositories", func(w http.ResponseWriter, r *http.Request) {
		repos := []any{map[string]any{"id": 7, "full_name": "harbourpine/booking", "default_branch": "main", "private": true}}
		if f.secondRepo {
			repos = append(repos, map[string]any{"id": 8, "full_name": "harbourpine/payroll", "default_branch": "main", "private": true})
		}
		if f.noRepos {
			repos = []any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total_count": len(repos), "repositories": repos})
	})
	// What the person can do with each repository of the installation.
	mux.HandleFunc("GET "+prefix+"/user/installations/{id}/repositories", func(w http.ResponseWriter, r *http.Request) {
		f.reposAuth = r.Header.Get("Authorization")
		if f.reposAuth != "Bearer ghu_person" || r.PathValue("id") != "42" {
			w.WriteHeader(404)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "repositories": []any{map[string]any{"id": 7, "full_name": "harbourpine/booking",
			"permissions": map[string]any{"admin": f.personAdmin, "push": true, "pull": true}}}})
	})
	// The code exchange lives on GitHub's web address, not under the API.
	mux.HandleFunc("POST /login/oauth/access_token", func(w http.ResponseWriter, r *http.Request) {
		f.exchange = map[string]string{}
		_ = json.NewDecoder(r.Body).Decode(&f.exchange)
		// As GitHub: JSON only when asked for it, form-encoded otherwise (#178).
		if r.Header.Get("Accept") != "application/json" {
			w.Header().Set("Content-Type", "application/x-www-form-urlencoded")
			_, _ = w.Write([]byte("access_token=ghu_person&scope=&token_type=bearer"))
			return
		}
		if f.exchange["code"] != "good-code" { // GitHub answers 200 with an error inside
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "bad_verification_code", "error_description": "The code passed is incorrect or expired."})
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "ghu_person", "token_type": "bearer"})
	})
	mux.HandleFunc("GET "+prefix+"/user/installations", func(w http.ResponseWriter, r *http.Request) {
		f.userAuth, f.userURL = r.Header.Get("Authorization"), r.URL.String()
		if f.userAuth != "Bearer ghu_person" {
			w.WriteHeader(401)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "installations": []any{map[string]any{"id": 42}}})
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func newBox(t *testing.T) *secrets.Box {
	t.Helper()
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	return box
}

func TestConvert_StoresKeysSealedAndRefusesSecondApp(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	box := newBox(t)
	gh := newFakeGitHub(t, "")
	c := &github.Client{API: gh.srv.URL, Web: gh.srv.URL, HTTP: gh.srv.Client()}
	conv, err := c.ConvertManifest(ctx, "code123")
	if err != nil {
		t.Fatal(err)
	}
	tx, _ := pool.Begin(ctx)
	if _, err := github.SaveApp(ctx, tx, box, conv, "https://github.com"); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	var raw []byte
	_ = pool.QueryRow(ctx, `select private_key || webhook_secret || client_secret from github_apps`).Scan(&raw)
	if bytes.Contains(raw, []byte("PRIVATE KEY")) || bytes.Contains(raw, []byte("webhook-secret-value")) || bytes.Contains(raw, []byte("client-secret-value")) {
		t.Fatal("the app's keys are stored unsealed")
	}
	app, err := github.LoadApp(ctx, pool, box, c)
	if err != nil || app.AppID != 9001 || app.Slug != "stackstead-panel" || app.WebhookSecret() != "webhook-secret-value" {
		t.Fatalf("load = %+v, %v", app, err)
	}
	tx, _ = pool.Begin(ctx)
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := github.SaveApp(ctx, tx, box, conv, "https://github.com"); err == nil || !strings.Contains(err.Error(), "already has a GitHub App") {
		t.Fatalf("second app = %v", err)
	}
}

func loadApp(t *testing.T, gh *fakeGitHub, base string) *github.App {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box := newBox(t)
	c := &github.Client{API: gh.srv.URL, Web: gh.srv.URL, HTTP: gh.srv.Client()}
	conv, _ := c.ConvertManifest(ctx, "code")
	tx, _ := pool.Begin(ctx)
	if _, err := github.SaveApp(ctx, tx, box, conv, base); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	app, err := github.LoadApp(ctx, pool, box, c)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestInstalled_ChecksInstallationWithGitHubBeforeSaving(t *testing.T) {
	ctx := context.Background()
	gh := newFakeGitHub(t, "")
	app := loadApp(t, gh, "https://github.com")
	if _, _, err := app.Installed(ctx, 99); err == nil || !strings.Contains(err.Error(), "GitHub does not know") {
		t.Fatalf("unknown installation = %v", err)
	}
	inst, repos, err := app.Installed(ctx, 42)
	if err != nil || inst.Account.Login != "harbourpine" || len(repos) != 1 || repos[0].FullName != "harbourpine/booking" {
		t.Fatalf("installed = %+v %+v %v", inst, repos, err)
	}
}

// The installation number on GitHub's return address can be made up, so it
// is linked only when GitHub says the person can reach it (#157).
func TestVerifyInstaller_OnlyInstallationsThePersonCanReach(t *testing.T) {
	ctx := context.Background()
	gh := newFakeGitHub(t, "")
	app := loadApp(t, gh, "https://github.com")
	inst, repos, err := app.VerifyInstaller(ctx, "good-code", 42)
	if err != nil || inst.Account.Login != "harbourpine" || len(repos) != 1 || repos[0].ID != 7 {
		t.Fatalf("the person's own installation = %+v %+v %v", inst, repos, err)
	}
	if gh.exchange["client_id"] != "Iv1.abc" || gh.exchange["client_secret"] != "client-secret-value" {
		t.Fatalf("the code exchange carried %v", gh.exchange)
	}
	if gh.userAuth != "Bearer ghu_person" || strings.Contains(gh.userURL, "ghu_person") {
		t.Fatalf("the person's token travelled as %q on %q, want only in the header", gh.userAuth, gh.userURL)
	}
	if _, _, err := app.VerifyInstaller(ctx, "good-code", 43); err == nil || !strings.Contains(err.Error(), "cannot reach") {
		t.Fatalf("someone else's installation = %v", err)
	}
	if _, _, err := app.VerifyInstaller(ctx, "stale-code", 42); err == nil || !strings.Contains(err.Error(), "did not confirm") {
		t.Fatalf("a bad code = %v", err)
	}
	if _, _, err := app.VerifyInstaller(ctx, "", 42); err == nil {
		t.Fatal("no code at all was accepted")
	}
}

// Reaching an installation through one repository is not enough (#160): the
// installation's token reads every repository it covers, so it is linked
// only by someone who manages all of them, as the person who installed it does.
func TestVerifyInstaller_OnlySomeoneWhoManagesEveryRepository(t *testing.T) {
	ctx := context.Background()
	gh := newFakeGitHub(t, "")
	app := loadApp(t, gh, "https://github.com")

	// Someone who can only read or push to the repository.
	gh.personAdmin = false
	if _, _, err := app.VerifyInstaller(ctx, "good-code", 42); err == nil || !strings.Contains(err.Error(), "does not manage every repository") {
		t.Fatalf("a collaborator who does not manage the repository = %v", err)
	}
	if gh.reposAuth != "Bearer ghu_person" {
		t.Fatalf("the person's repositories were asked for as %q", gh.reposAuth)
	}
	// Someone who manages one repository while the installation covers another they cannot see.
	gh.personAdmin, gh.secondRepo = true, true
	if _, _, err := app.VerifyInstaller(ctx, "good-code", 42); err == nil || !strings.Contains(err.Error(), "does not manage every repository") {
		t.Fatalf("an installation that covers a repository the person cannot see = %v", err)
	}
	// Nothing to compare: refused rather than assumed.
	gh.secondRepo, gh.noRepos = false, true
	if _, _, err := app.VerifyInstaller(ctx, "good-code", 42); err == nil || !strings.Contains(err.Error(), "no repositories") {
		t.Fatalf("an installation with no repositories = %v", err)
	}
	gh.noRepos = false
	if _, _, err := app.VerifyInstaller(ctx, "good-code", 42); err != nil {
		t.Fatalf("the person who manages everything it covers = %v", err)
	}
}

// #591: a token is reused only while it has 50 minutes left, so a build
// that waits its turn still clones with a good one.
func TestToken_ReusedWhileItHas50MinutesLeft(t *testing.T) {
	ctx := context.Background()
	gh := newFakeGitHub(t, "")
	app := loadApp(t, gh, "https://github.com")
	now := time.Now()
	app.Now = func() time.Time { return now }
	t1, err := app.Token(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(9 * time.Minute)
	if t2, _ := app.Token(ctx, 42); t2 != t1 || gh.tokens.Load() != 1 {
		t.Fatalf("9 min later: a new token was made (%d calls)", gh.tokens.Load())
	}
	now = now.Add(2 * time.Minute) // 11 min: under 50 left
	if t3, _ := app.Token(ctx, 42); t3 == t1 || gh.tokens.Load() != 2 {
		t.Fatalf("with under 50 minutes left: token reused (%d calls)", gh.tokens.Load())
	}
}

func TestClient_EnterpriseBaseURL(t *testing.T) {
	if got := github.APIBase(""); got != "https://api.github.com" {
		t.Fatalf("default = %q", got)
	}
	if got := github.APIBase("https://github.com/"); got != "https://api.github.com" {
		t.Fatalf("github.com = %q", got)
	}
	if got := github.APIBase("https://ghe.example.com/"); got != "https://ghe.example.com/api/v3" {
		t.Fatalf("enterprise = %q", got)
	}
	gh := newFakeGitHub(t, "/api/v3")
	c := &github.Client{API: gh.srv.URL + "/api/v3", HTTP: gh.srv.Client()}
	if _, err := c.ConvertManifest(context.Background(), "code"); err != nil {
		t.Fatalf("enterprise conversion = %v", err)
	}
}

// Apps made before previews have neither: GitHub never adds a permission by
// itself, so previews say what the installation still lacks (#1306).
func TestMissingForPreviews(t *testing.T) {
	var inst github.Installation
	if got := github.MissingForPreviews(inst); got != "pull_requests: write and the pull_request event" {
		t.Fatalf("an old installation lacks %q", got)
	}
	inst.Permissions = map[string]string{"pull_requests": "read"}
	inst.Events = []string{"push", "pull_request"}
	if got := github.MissingForPreviews(inst); got != "pull_requests: write" {
		t.Fatalf("read only lacks %q", got)
	}
	inst.Permissions["pull_requests"] = "write"
	if got := github.MissingForPreviews(inst); got != "" {
		t.Fatalf("a full installation lacks %q", got)
	}
}

// Build on GitHub needs more than an app made before it has: GitHub never
// adds a permission by itself, so setting it up says what the installation
// must accept (#1800). The required set for taking over an app is not wider.
func TestMissingForBuild(t *testing.T) {
	var inst github.Installation
	if got := github.MissingForBuild(inst); got != "contents: write, packages: read, pull_requests: write, secrets: write and workflows: write" {
		t.Fatalf("an old installation lacks %q", got)
	}
	inst.Permissions = map[string]string{"contents": "read", "packages": "write", "pull_requests": "write", "secrets": "read", "workflows": "write"}
	if got := github.MissingForBuild(inst); got != "contents: write and secrets: write" {
		t.Fatalf("a partial installation lacks %q", got)
	}
	inst.Permissions["contents"], inst.Permissions["secrets"] = "write", "write"
	if got := github.MissingForBuild(inst); got != "" {
		t.Fatalf("a full installation lacks %q (packages write covers read)", got)
	}
	for name := range github.Permissions {
		if name == "packages" || name == "workflows" || name == "secrets" {
			t.Fatalf("%s is required to take over an app, which would refuse every app made before Build on GitHub", name)
		}
	}
}
