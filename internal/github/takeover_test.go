package github_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// signedByKey reports whether r carries a JWT signed with the app's key.
func (f *fakeGitHub) signedByKey(r *http.Request) bool {
	parts := strings.Split(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "), ".")
	if len(parts) != 3 {
		return false
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		return false
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	return rsa.VerifyPKCS1v15(&f.key.PublicKey, crypto.SHA256, sum[:], sig) == nil
}

func pemOf(k *rsa.PrivateKey) string {
	return string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)}))
}

type takeRig struct {
	gh   *fakeGitHub
	pool *pgxpool.Pool
	box  *secrets.Box
	reg  *actions.Registry
}

func newTakeRig(t *testing.T) *takeRig {
	t.Helper()
	r := &takeRig{gh: newFakeGitHub(t, ""), pool: dbtest.New(t), box: newBox(t)}
	r.reg = actions.NewRegistry(r.pool)
	c := &github.Client{API: r.gh.srv.URL, Web: r.gh.srv.URL, HTTP: r.gh.srv.Client()}
	github.RegisterActions(r.reg, r.box, github.Options{Client: c, PublicURL: func() string { return "https://new.example" }})
	return r
}

func (r *takeRig) take(in map[string]any) error {
	raw, _ := json.Marshal(in)
	_, err := r.reg.Execute(actions.WithReauth(context.Background()), "github.take_over",
		actions.Call{Actor: actions.Actor{Kind: actions.ActorPerson, Label: "k", InstanceAdmin: true}, Input: raw})
	return err
}

func (r *takeRig) good() map[string]any {
	return map[string]any{"appId": 9001, "clientId": "Iv1.abc", "privateKey": pemOf(r.gh.key), "clientSecret": "client-secret-value"}
}

// Every wrong thing is refused in plain words, and nothing reaches GitHub.
func TestTakeOverRefuses(t *testing.T) {
	r := newTakeRig(t)
	other, _ := rsa.GenerateKey(rand.Reader, 2048)
	with := func(k string, v any) map[string]any { in := r.good(); in[k] = v; return in }
	cases := []struct {
		name  string
		in    map[string]any
		setup func()
		want  string
	}{
		{"not a key", with("privateKey", "hello"), nil, "could not be read"},
		{"another app's key", with("privateKey", pemOf(other)), nil, "GitHub refused that key"},
		{"another app's ID", with("appId", 9002), nil, "belongs to the app stackstead-panel"},
		{"a wrong client secret", with("clientSecret", "nope"), nil, "not this app's"},
		{"no checks write", r.good(), func() {
			r.gh.appPerms = map[string]string{"contents": "read", "metadata": "read", "statuses": "read", "checks": "read"}
		}, "checks: write"},
		{"no push event", r.good(), func() { r.gh.appPerms = nil; r.gh.appEvents = []string{"check_suite"} }, "the push event"},
	}
	for _, tc := range cases {
		if tc.setup != nil {
			tc.setup()
		}
		err := r.take(tc.in)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: %v, want %q", tc.name, err, tc.want)
		}
	}
	if len(r.gh.hookPatch) != 0 {
		t.Fatalf("a refused take-over changed GitHub: %v", r.gh.hookPatch)
	}
	r.gh.appEvents = nil
	if err := r.take(r.good()); err != nil {
		t.Fatal(err)
	}
	if err := r.take(r.good()); err == nil || !strings.Contains(err.Error(), "already has a GitHub App") {
		t.Fatalf("a second app = %v", err)
	}
}

// A good take-over sets a fresh secret and this address on GitHub, saves
// the app sealed, and says so without a secret in Activity.
func TestTakeOverSavesSealedAndPatches(t *testing.T) {
	r := newTakeRig(t)
	if err := r.take(r.good()); err != nil {
		t.Fatal(err)
	}
	if len(r.gh.hookPatch) != 1 {
		t.Fatalf("patches = %v", r.gh.hookPatch)
	}
	p := r.gh.hookPatch[0]
	secret, _ := p["secret"].(string)
	if p["url"] != "https://new.example/hooks/github" || p["content_type"] != "json" || len(secret) != 64 {
		t.Fatalf("patch = %v", p)
	}
	ctx := context.Background()
	app, err := github.LoadApp(ctx, r.pool, r.box, &github.Client{API: r.gh.srv.URL, HTTP: r.gh.srv.Client()})
	if err != nil || app.WebhookSecret() != secret || app.Slug != "stackstead-panel" || app.OwnerLogin != "harbourpine" {
		t.Fatalf("saved = %+v, %v", app, err)
	}
	var raw []byte
	var taken bool
	_ = r.pool.QueryRow(ctx, `select private_key || webhook_secret || client_secret, taken_over_at is not null from github_apps`).Scan(&raw, &taken)
	if bytes.Contains(raw, []byte("PRIVATE KEY")) || bytes.Contains(raw, []byte(secret)) || bytes.Contains(raw, []byte("client-secret-value")) || !taken {
		t.Fatalf("stored unsealed, or not marked taken over (%v)", taken)
	}
	var said string
	_ = r.pool.QueryRow(ctx, `select summary || detail::text from activity where action = 'github.take_over'`).Scan(&said)
	if !strings.Contains(said, "Took over the GitHub app stackstead-panel (owner harbourpine)") || strings.Contains(said, secret) || strings.Contains(said, "client-secret-value") {
		t.Fatalf("activity = %q", said)
	}
}

// GitHub took the new secret but the save failed: the person is told, and
// trying again works with another new secret.
func TestTakeOverSaveFailsThenRetries(t *testing.T) {
	r := newTakeRig(t)
	ctx := context.Background()
	// The first save fails; a sequence is not rolled back with it.
	if _, err := r.pool.Exec(ctx, `create sequence fail_once;
		create function fail_once() returns trigger language plpgsql as $$
		begin if nextval('fail_once') = 1 then raise exception 'disk full'; end if; return new; end $$;
		create trigger fail_once before insert on github_apps for each row execute function fail_once();`); err != nil {
		t.Fatal(err)
	}
	if err := r.take(r.good()); err == nil || err.Error() != github.SaveFailedWords {
		t.Fatalf("first = %v", err)
	}
	if err := r.take(r.good()); err != nil {
		t.Fatalf("again = %v", err)
	}
	if len(r.gh.hookPatch) != 2 || r.gh.hookPatch[0]["secret"] == r.gh.hookPatch[1]["secret"] {
		t.Fatalf("patches = %v", r.gh.hookPatch)
	}
	app, err := github.LoadApp(ctx, r.pool, r.box, &github.Client{API: r.gh.srv.URL, HTTP: r.gh.srv.Client()})
	if err != nil || app.WebhookSecret() != r.gh.hookPatch[1]["secret"] {
		t.Fatalf("saved secret is not GitHub's: %v", err)
	}
}

func (r *takeRig) workspace(t *testing.T, name string) uuid.UUID {
	t.Helper()
	ws, err := tenancy.NewStore(r.pool).CreateWorkspace(context.Background(), r.pool, name)
	if err != nil {
		t.Fatal(err)
	}
	return ws.ID
}

func (r *takeRig) link(ws uuid.UUID, role tenancy.Role, id int64) error {
	raw, _ := json.Marshal(map[string]any{"installationId": id})
	_, err := r.reg.Execute(context.Background(), "github.link_taken_over",
		actions.Call{Actor: actions.Actor{Kind: actions.ActorPerson, Label: "k", Role: role, InstanceAdmin: true}, WorkspaceID: ws, Input: raw})
	return err
}

// The workspace's owner links an installation on the app owner's account;
// an admin can't.
func TestLinkTakenOverByWorkspaceOwner(t *testing.T) {
	r := newTakeRig(t)
	if err := r.take(r.good()); err != nil {
		t.Fatal(err)
	}
	ws := r.workspace(t, "Harbourpine")
	if err := r.link(ws, tenancy.RoleAdmin, 42); err == nil {
		t.Fatal("a workspace admin linked it")
	}
	// B1: a workspace owner who is not an instance admin can't: the key
	// proved the instance admin controls the installations, not them.
	raw, _ := json.Marshal(map[string]any{"installationId": 42})
	if _, err := r.reg.Execute(context.Background(), "github.link_taken_over", actions.Call{Actor: actions.Actor{Kind: actions.ActorPerson, Label: "c", Role: tenancy.RoleOwner}, WorkspaceID: ws, Input: raw}); err == nil {
		t.Fatal("a client workspace's owner linked the business's installation")
	}
	if err := r.link(ws, tenancy.RoleOwner, 42); err != nil {
		t.Fatal(err)
	}
	list, err := github.TakenOverInstallations(context.Background(), r.pool, r.box, &github.Client{API: r.gh.srv.URL, HTTP: r.gh.srv.Client()}, ws)
	if err != nil || len(list) != 2 || !list[0].OnOwner || !list[0].LinkedHere || list[1].OnOwner {
		t.Fatalf("list = %+v, %v", list, err)
	}
}

// An installation on another account is listed but never linked.
func TestLinkTakenOverRefusesOtherAccount(t *testing.T) {
	r := newTakeRig(t)
	if err := r.take(r.good()); err != nil {
		t.Fatal(err)
	}
	if err := r.link(r.workspace(t, "Harbourpine"), tenancy.RoleOwner, 44); err == nil || !strings.Contains(err.Error(), "not on the app's owner harbourpine") {
		t.Fatalf("another account = %v", err)
	}
}

// An installation another workspace has stays there.
func TestLinkTakenOverRefusesLinkedElsewhere(t *testing.T) {
	r := newTakeRig(t)
	if err := r.take(r.good()); err != nil {
		t.Fatal(err)
	}
	if err := r.link(r.workspace(t, "One"), tenancy.RoleOwner, 42); err != nil {
		t.Fatal(err)
	}
	if err := r.link(r.workspace(t, "Two"), tenancy.RoleOwner, 42); err == nil || !strings.Contains(err.Error(), "another workspace") {
		t.Fatalf("linked elsewhere = %v", err)
	}
}

// An app this control server made links only through GitHub's install
// flow, with its per-person check.
func TestLinkTakenOverOnlyForTakenOverApps(t *testing.T) {
	r := newTakeRig(t)
	ctx := context.Background()
	c := &github.Client{API: r.gh.srv.URL, Web: r.gh.srv.URL, HTTP: r.gh.srv.Client()}
	conv, _ := c.ConvertManifest(ctx, "code")
	tx, _ := r.pool.Begin(ctx)
	if _, err := github.SaveApp(ctx, tx, r.box, conv, "https://github.com"); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	if err := r.link(r.workspace(t, "Harbourpine"), tenancy.RoleOwner, 42); err == nil || !strings.Contains(err.Error(), "made by this control server") {
		t.Fatalf("made here = %v", err)
	}
}

// N2: two take-overs at once: one wins, the other is refused before it
// changes GitHub, so GitHub and Stackstead hold the same secret.
func TestTakeOverTwiceAtOnce(t *testing.T) {
	r := newTakeRig(t)
	errs := make(chan error, 2)
	for range 2 {
		go func() { errs <- r.take(r.good()) }()
	}
	ok := 0
	for range 2 {
		if <-errs == nil {
			ok++
		}
	}
	if ok != 1 || len(r.gh.hookPatch) != 1 {
		t.Fatalf("succeeded %d, patches %d", ok, len(r.gh.hookPatch))
	}
	app, err := github.LoadApp(context.Background(), r.pool, r.box, &github.Client{API: r.gh.srv.URL, HTTP: r.gh.srv.Client()})
	if err != nil || app.WebhookSecret() != r.gh.hookPatch[0]["secret"] {
		t.Fatalf("GitHub's secret is not the saved one: %v", err)
	}
}
