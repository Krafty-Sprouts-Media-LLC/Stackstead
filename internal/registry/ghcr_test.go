// Tests for pulling private images from ghcr.io with the GitHub App's
// installation token (#1800): used only when no login is saved for ghcr.io,
// only for an owner the workspace has an installation for, as the username
// x-access-token; and a GitHub that cannot make a token leaves the pull
// anonymous rather than failing the deploy.
package registry_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
)

// fakeTokens is a token source that records who asked.
type fakeTokens struct {
	token string
	err   error
	asked []int64
	repos [][]string
}

func (f *fakeTokens) PullToken(_ context.Context, installationID int64, repos []string) (string, error) {
	f.asked = append(f.asked, installationID)
	f.repos = append(f.repos, repos)
	return f.token, f.err
}

func (f *fixture) installation(t *testing.T, id int64, login string, suspended, removed bool) {
	t.Helper()
	q := `insert into github_installations (id, workspace_id, installation_id, account_login, account_type, suspended_at, removed_at)
		values ($1, $2, $3, $4, 'Organization', case when $5 then now() end, case when $6 then now() end)`
	if _, err := f.pool.Exec(context.Background(), q, uuid.Must(uuid.NewV7()), f.ws, id, login, suspended, removed); err != nil {
		t.Fatal(err)
	}
}

// onGitHub makes the fixture's app build on GitHub from repo, through
// installation id: the only packages a pull token is made for.
func (f *fixture) onGitHub(t *testing.T, id int64, repo string) {
	t.Helper()
	src := fmt.Sprintf(`{"active":"registry","git":{"installationId":%d,"repoId":7,"fullName":%q}}`, id, repo)
	for _, q := range []string{`update projects set build_where = 'github'`, `update services set source = '` + src + `' where id = '` + f.web.String() + `'`} {
		if _, err := f.pool.Exec(context.Background(), q); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGHCRPullUsesTheInstallationToken(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.installation(t, 42, "Acme-Org", false, false)
	f.onGitHub(t, 42, "Acme-Org/booking")
	tok := &fakeTokens{token: "ghs_installationtoken"}
	logins := registry.Logins{Box: f.box, GitHub: tok}

	auth, err := logins.For(ctx, f.pool, f.ws, "ghcr.io/acme-org/booking-web:0123abc")
	if err != nil || auth == nil || auth.Server != "ghcr.io" || auth.Username != "x-access-token" || auth.Password != "ghs_installationtoken" {
		t.Fatalf("auth = %+v, %v", auth, err)
	}
	if len(tok.asked) != 1 || tok.asked[0] != 42 || len(tok.repos[0]) != 1 || tok.repos[0][0] != "Acme-Org/booking" {
		t.Fatalf("token asked for installations %v, repositories %v, want [42] and only the app's repository", tok.asked, tok.repos)
	}
	// Not for another owner's images, another registry, or an image without an owner.
	for _, image := range []string{"ghcr.io/other-org/app:v1", "nginx:1.27", "docker.io/acme-org/app:v1", "ghcr.io/solo:v1"} {
		if auth, err := logins.For(ctx, f.pool, f.ws, image); err != nil || auth != nil {
			t.Fatalf("%s got %+v, %v; want no login", image, auth, err)
		}
	}
}

func TestSavedGHCRLoginWinsOverTheInstallationToken(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.installation(t, 42, "acme-org", false, false)
	f.must(t, admin, "integration.registry.add", map[string]any{"server": "ghcr.io", "username": "deploy-bot", "token": "ghp_saved"})
	tok := &fakeTokens{token: "ghs_installationtoken"}
	auth, err := registry.Logins{Box: f.box, GitHub: tok}.For(ctx, f.pool, f.ws, "ghcr.io/acme-org/booking-web:v1")
	if err != nil || auth == nil || auth.Username != "deploy-bot" || auth.Password != "ghp_saved" {
		t.Fatalf("auth = %+v, %v; want the saved login", auth, err)
	}
	if len(tok.asked) != 0 {
		t.Fatalf("a GitHub token was made though a login is saved: %v", tok.asked)
	}
}

func TestGHCRPullWithoutAUsableInstallationIsAnonymous(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.installation(t, 1, "gone-org", false, true)
	f.installation(t, 2, "paused-org", true, false)
	f.installation(t, 3, "acme-org", false, false)
	f.onGitHub(t, 3, "acme-org/app")
	tok := &fakeTokens{token: "ghs_x"}
	logins := registry.Logins{Box: f.box, GitHub: tok}
	for _, image := range []string{"ghcr.io/gone-org/app:v1", "ghcr.io/paused-org/app:v1"} {
		if auth, err := logins.For(ctx, f.pool, f.ws, image); err != nil || auth != nil {
			t.Fatalf("%s got %+v, %v; want none", image, auth, err)
		}
	}
	// GitHub failing to make a token must not fail a deploy of a public image.
	failing := registry.Logins{Box: f.box, GitHub: &fakeTokens{err: errors.New("GitHub answered 503")}}
	if auth, err := failing.For(ctx, f.pool, f.ws, "ghcr.io/acme-org/app:v1"); err != nil || auth != nil {
		t.Fatalf("a failing token source gave %+v, %v; want an anonymous pull", auth, err)
	}
	// No GitHub at all: as before.
	if auth, err := (registry.Logins{Box: f.box}).For(ctx, f.pool, f.ws, "ghcr.io/acme-org/app:v1"); err != nil || auth != nil {
		t.Fatalf("no GitHub gave %+v, %v", auth, err)
	}
}

// Another workspace's installation is never used.
func TestGHCRPullNeverUsesAnotherWorkspacesInstallation(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	other, _ := f.pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'Other')`, uuid.Must(uuid.NewV7()))
	_ = other
	var ow uuid.UUID
	_ = f.pool.QueryRow(ctx, `select id from workspaces where name = 'Other'`).Scan(&ow)
	if _, err := f.pool.Exec(ctx, `insert into github_installations (id, workspace_id, installation_id, account_login, account_type) values ($1, $2, 77, 'acme-org', 'Organization')`, uuid.Must(uuid.NewV7()), ow); err != nil {
		t.Fatal(err)
	}
	tok := &fakeTokens{token: "ghs_x"}
	if auth, err := (registry.Logins{Box: f.box, GitHub: tok}).For(ctx, f.pool, f.ws, "ghcr.io/acme-org/app:v1"); err != nil || auth != nil || len(tok.asked) != 0 {
		t.Fatalf("used another workspace's installation: %+v, %v, %v", auth, err, tok.asked)
	}
}

// With no app that builds on GitHub from the installation, no token is made:
// there is nothing a pull token could be for.
func TestGHCRPullNeedsAnAppThatBuildsOnGitHub(t *testing.T) {
	f := setup(t)
	f.installation(t, 42, "acme-org", false, false)
	tok := &fakeTokens{token: "ghs_x"}
	if auth, err := (registry.Logins{Box: f.box, GitHub: tok}).For(context.Background(), f.pool, f.ws, "ghcr.io/acme-org/app:v1"); err != nil || auth != nil || len(tok.asked) != 0 {
		t.Fatalf("auth = %+v, %v, token asked %v; want an anonymous pull and no token", auth, err, tok.asked)
	}
}
