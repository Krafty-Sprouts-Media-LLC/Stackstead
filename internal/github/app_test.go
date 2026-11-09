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
	want := map[string]string{"contents": "read", "metadata": "read", "statuses": "read", "checks": "write", "deployments": "write"}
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
	if !slices.Equal(events, []string{"check_run", "check_suite", "installation", "installation_repositories", "push"}) {
		t.Fatalf("events = %v", events)
	}
	if m.Public || m.RedirectURL != "https://panel.example.com/api/v1/github/manifest" ||
		m.SetupURL != "https://panel.example.com/api/v1/github/installed" || m.HookAttributes.URL != "https://panel.example.com/hooks/github" {
		t.Fatalf("manifest = %+v", m)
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
}

func newFakeGitHub(t *testing.T, prefix string) *fakeGitHub {
	t.Helper()
	key, _ := rsa.GenerateKey(rand.Reader, 2048)
	f := &fakeGitHub{key: key, expiresIn: time.Hour, known: map[int64]bool{42: true}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+prefix+"/app-manifests/{code}/conversions", func(w http.ResponseWriter, r *http.Request) {
		pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 9001, "slug": "stackstead-panel", "client_id": "Iv1.abc", "client_secret": "client-secret-value",
			"webhook_secret": "webhook-secret-value", "pem": string(pemKey), "owner": map[string]any{"login": "harbourpine"}, "html_url": "https://github.com/apps/stackstead-panel"})
	})
	mux.HandleFunc("GET "+prefix+"/app/installations/{id}", func(w http.ResponseWriter, r *http.Request) {
		f.paths = append(f.paths, r.URL.Path)
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			w.WriteHeader(401)
			return
		}
		id := r.PathValue("id")
		if id != "42" {
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"id": 42, "account": map[string]any{"login": "harbourpine", "type": "Organization"}})
	})
	mux.HandleFunc("POST "+prefix+"/app/installations/{id}/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		n := f.tokens.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"token": "ghs_token" + string(rune('0'+n)), "expires_at": time.Now().Add(f.expiresIn).UTC().Format(time.RFC3339)})
	})
	mux.HandleFunc("GET "+prefix+"/installation/repositories", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"total_count": 1, "repositories": []any{map[string]any{"id": 7, "full_name": "harbourpine/booking", "default_branch": "main", "private": true}}})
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
	c := &github.Client{API: gh.srv.URL, HTTP: gh.srv.Client()}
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
	c := &github.Client{API: gh.srv.URL, HTTP: gh.srv.Client()}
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

func TestToken_CachedUntilAMinuteBeforeExpiry(t *testing.T) {
	ctx := context.Background()
	gh := newFakeGitHub(t, "")
	app := loadApp(t, gh, "https://github.com")
	now := time.Now()
	app.Now = func() time.Time { return now }
	t1, err := app.Token(ctx, 42)
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(58 * time.Minute)
	if t2, _ := app.Token(ctx, 42); t2 != t1 || gh.tokens.Load() != 1 {
		t.Fatalf("58 min later: a new token was made (%d calls)", gh.tokens.Load())
	}
	now = now.Add(90 * time.Second) // 59.5 min: within a minute of expiry
	if t3, _ := app.Token(ctx, 42); t3 == t1 || gh.tokens.Load() != 2 {
		t.Fatalf("near expiry: token reused (%d calls)", gh.tokens.Load())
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
