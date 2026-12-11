// The GitHub App's setup (design 5.1): the manifest Stackstead hands to
// GitHub, the single-use states that tie each setup step to the person who
// started it, the app's sealed keys, and installations linked to
// workspaces after GitHub confirms them.
package github

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// Permissions and Events are exactly what the app asks for (design 5.1).
// GitHub sends installation and installation_repositories to every app
// without asking, and refuses them in a manifest (#359); the webhook still
// handles them.
var (
	Permissions = map[string]string{"contents": "read", "metadata": "read", "statuses": "read", "checks": "write", "deployments": "write",
		"pull_requests": "write"} // previews (#1306): read pull requests, write their one comment
	Events = []string{"push", "check_suite", "check_run", "pull_request", "repository"} // repository: made public, renamed (#1610)

	// BuildPermissions are what Build on GitHub adds (#1800), asked for in a
	// new app's manifest but not required of an app that is taken over: an
	// instance that builds only on its servers needs none of them. contents
	// and workflows write add the workflow file in a branch, pull_requests
	// write opens the pull request, secrets write sets the repository's
	// deploy token, and packages read lets a pull of a private ghcr.io image
	// use the installation token. They override Permissions where both name
	// one (contents).
	BuildPermissions = map[string]string{"contents": "write", "packages": "read", "pull_requests": "write", "secrets": "write", "workflows": "write"}
)

// MissingForBuild says what an installation has not granted that Build on
// GitHub needs (#1800), as "contents: write, packages: read and ...", or "".
// A new permission added on the app's page is accepted on each installation.
func MissingForBuild(inst Installation) string {
	var lack []string
	for name, want := range BuildPermissions {
		have := inst.Permissions[name]
		if have == "" || (want == "write" && have != "write" && have != "admin") {
			lack = append(lack, name+": "+want)
		}
	}
	slices.Sort(lack)
	switch len(lack) {
	case 0:
		return ""
	case 1:
		return lack[0]
	}
	return strings.Join(lack[:len(lack)-1], ", ") + " and " + lack[len(lack)-1]
}

// BuildMissing asks GitHub what installation id still lacks for Build on
// GitHub (MissingForBuild).
func (a *App) BuildMissing(ctx context.Context, id int64) (string, error) {
	jwt, err := a.JWT()
	if err != nil {
		return "", err
	}
	inst, err := a.Client.Installation(ctx, jwt, id)
	if err != nil {
		return "", err
	}
	return MissingForBuild(inst), nil
}

// MissingForPreviews says what an installation has not granted that
// previews need (#1306), or "". GitHub never adds a permission to an app
// made before by itself: the owner adds it on the app's settings page and
// accepts it on each installation.
func MissingForPreviews(inst Installation) string {
	var lack []string
	if inst.Permissions["pull_requests"] != "write" {
		lack = append(lack, "pull_requests: write")
	}
	if !slices.Contains(inst.Events, "pull_request") {
		lack = append(lack, "the pull_request event")
	}
	return strings.Join(lack, " and ")
}

// PreviewsMissing asks GitHub what installation id still lacks for
// previews (MissingForPreviews).
func (a *App) PreviewsMissing(ctx context.Context, id int64) (string, error) {
	jwt, err := a.JWT()
	if err != nil {
		return "", err
	}
	inst, err := a.Client.Installation(ctx, jwt, id)
	if err != nil {
		return "", err
	}
	return MissingForPreviews(inst), nil
}

// Manifest is GitHub's app manifest (docs: "Registering a GitHub App from a manifest").
type Manifest struct {
	Name           string `json:"name"`
	URL            string `json:"url"`
	HookAttributes struct {
		URL    string `json:"url"`
		Active bool   `json:"active"`
	} `json:"hook_attributes"`
	RedirectURL string `json:"redirect_url"`
	// GitHub returns here after an install, with a code that stands for the
	// person (RequestOAuthOnInstall). There is no setup address: GitHub does
	// not use one when it asks for the person's authorisation.
	CallbackURLs          []string          `json:"callback_urls"`
	RequestOAuthOnInstall bool              `json:"request_oauth_on_install"`
	Public                bool              `json:"public"`
	DefaultPermissions    map[string]string `json:"default_permissions"`
	DefaultEvents         []string          `json:"default_events"`
}

// ManifestFor is the manifest for the control server at publicURL. GitHub
// app names are unique, so the name carries the server's host.
func ManifestFor(publicURL, ownerLogin string) Manifest {
	base := strings.TrimRight(publicURL, "/")
	host := strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
	m := Manifest{
		Name: "Stackstead " + host, URL: base,
		RedirectURL: base + "/api/v1/github/manifest", CallbackURLs: []string{base + "/api/v1/github/installed"}, RequestOAuthOnInstall: true,
		DefaultPermissions: map[string]string{}, DefaultEvents: append([]string(nil), Events...),
	}
	if len(m.Name) > 34 { // GitHub's limit on app names
		m.Name = m.Name[:34]
	}
	m.HookAttributes.URL, m.HookAttributes.Active = base+"/hooks/github", true
	for k, v := range Permissions {
		m.DefaultPermissions[k] = v
	}
	for k, v := range BuildPermissions {
		m.DefaultPermissions[k] = v
	}
	_ = ownerLogin // the owner is chosen by where the manifest is posted (NewAppURL)
	return m
}

// NewAppURL is where the manifest form is posted: the person's own account,
// or an organisation's settings when org is set.
func NewAppURL(base, org, state string) string {
	b := strings.TrimRight(strings.TrimSpace(base), "/")
	if b == "" {
		b = "https://github.com"
	}
	if org != "" {
		return b + "/organizations/" + org + "/settings/apps/new?state=" + state
	}
	return b + "/settings/apps/new?state=" + state
}

// PurposeManifest is the purpose of creating the app. (Installing it for a
// workspace is PurposeInstall.)
const PurposeManifest = "manifest"

// PurposeInstall is the purpose of installing the app for workspace ws.
func PurposeInstall(ws uuid.UUID) string { return "install:" + ws.String() }

// StateLifetime is how long a setup state works.
const StateLifetime = 10 * time.Minute

// ErrBadState means a setup link was used by someone else, twice, or too late.
var ErrBadState = actions.Invalid("This GitHub link has expired or was already used. Start again from Settings.")

func hashState(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

// StartSetup makes a single-use state for one person and one purpose.
func StartSetup(ctx context.Context, q db.Querier, userID uuid.UUID, purpose string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	s := base64.RawURLEncoding.EncodeToString(b)
	_, err := q.Exec(ctx, `insert into github_setup_states (hash, user_id, purpose) values ($1, $2, $3)`, hashState(s), userID, purpose)
	if err != nil {
		return "", err
	}
	_, _ = q.Exec(ctx, `delete from github_setup_states where created_at < now() - interval '1 day'`)
	return s, nil
}

// ConsumeState uses a state once and returns its purpose. It fails for
// another person, a second use, or a state older than StateLifetime.
func ConsumeState(ctx context.Context, q db.Querier, state string, userID uuid.UUID) (string, error) {
	var purpose string
	var at time.Time
	// Only the person who started the setup uses the state up; anyone else
	// fails without spoiling it.
	err := q.QueryRow(ctx, `delete from github_setup_states where hash = $1 and user_id = $2 returning purpose, created_at`, hashState(state), userID).Scan(&purpose, &at)
	if err != nil || time.Since(at) > StateLifetime {
		return "", ErrBadState
	}
	return purpose, nil
}

func aad(id uuid.UUID) string { return "github_apps:" + id.String() }

// SaveApp stores the app GitHub created, its keys sealed. A second app is refused.
func SaveApp(ctx context.Context, tx pgx.Tx, box *secrets.Box, c Conversion, base string) (uuid.UUID, error) {
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from github_apps`).Scan(&n); err != nil {
		return uuid.Nil, err
	}
	if n > 0 {
		return uuid.Nil, actions.Invalid("This installation already has a GitHub App. Replace it from Settings if you need a new one.")
	}
	if _, err := parseKey(c.PEM); err != nil {
		return uuid.Nil, errors.New("GitHub returned a private key Stackstead cannot read")
	}
	id := uuid.Must(uuid.NewV7())
	seal := func(s string) ([]byte, error) { return box.Seal([]byte(s), aad(id)) }
	key, err := seal(c.PEM)
	if err != nil {
		return uuid.Nil, err
	}
	hook, err := seal(c.WebhookSecret)
	if err != nil {
		return uuid.Nil, err
	}
	client, err := seal(c.ClientSecret)
	if err != nil {
		return uuid.Nil, err
	}
	_, err = tx.Exec(ctx, `insert into github_apps (id, app_id, slug, client_id, owner_login, base_url, private_key, webhook_secret, client_secret)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, id, c.ID, c.Slug, c.ClientID, c.Owner.Login, strings.TrimRight(base, "/"), key, hook, client)
	return id, err
}

func parseKey(p string) (*rsa.PrivateKey, error) {
	b, _ := pem.Decode([]byte(p))
	if b == nil {
		return nil, errors.New("no PEM block")
	}
	if k, err := x509.ParsePKCS1PrivateKey(b.Bytes); err == nil {
		return k, nil
	}
	k, err := x509.ParsePKCS8PrivateKey(b.Bytes)
	if err != nil {
		return nil, err
	}
	rk, ok := k.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an RSA key")
	}
	return rk, nil
}

// ErrNoApp means GitHub has not been connected yet.
var ErrNoApp = actions.Invalid("GitHub is not connected yet. An instance admin connects it in Settings, GitHub.")

// App is the connected GitHub App, ready to make tokens.
type App struct {
	ID         uuid.UUID
	AppID      int64
	Slug       string
	ClientID   string
	OwnerLogin string
	BaseURL    string
	Client     *Client
	Now        func() time.Time

	key          *rsa.PrivateKey
	webhook      string
	clientSecret string
	mu           sync.Mutex
	tokens       map[tokenKey]cachedToken
}

type cachedToken struct {
	token   string
	expires time.Time
}

// WebhookSecret is the secret GitHub signs deliveries with.
func (a *App) WebhookSecret() string { return a.webhook }

// LoadApp reads the connected app; c talks to its GitHub (nil: from its base address).
func LoadApp(ctx context.Context, q db.Querier, box *secrets.Box, c *Client) (*App, error) {
	a := &App{Now: time.Now, tokens: map[tokenKey]cachedToken{}}
	var key, hook, secret []byte
	err := q.QueryRow(ctx, `select id, app_id, slug, client_id, owner_login, base_url, private_key, webhook_secret, client_secret from github_apps`).
		Scan(&a.ID, &a.AppID, &a.Slug, &a.ClientID, &a.OwnerLogin, &a.BaseURL, &key, &hook, &secret)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoApp
	}
	if err != nil {
		return nil, err
	}
	pemKey, err := box.Open(key, aad(a.ID))
	if err != nil {
		return nil, err
	}
	if a.key, err = parseKey(string(pemKey)); err != nil {
		return nil, err
	}
	h, err := box.Open(hook, aad(a.ID))
	if err != nil {
		return nil, err
	}
	a.webhook = string(h)
	cs, err := box.Open(secret, aad(a.ID))
	if err != nil {
		return nil, err
	}
	a.clientSecret = string(cs)
	if c == nil {
		c = NewClient(a.BaseURL)
	}
	a.Client = c
	return a, nil
}

// VerifyInstaller proves that the person GitHub sent back may link
// installationID, and returns the installation as GitHub describes it. The
// installation number on GitHub's return address is only part of the
// address and can be made up, so the one-time code beside it is traded for
// a token that stands for the person, and GitHub is asked which
// installations of the app that person can reach. Reaching one is not
// enough: GitHub lists it for anyone who can read a single repository it
// covers, while its token reads all of them. So the person must manage
// every repository it covers, as whoever installed it does (#160). The
// person's token is used for these questions and never stored.
func (a *App) VerifyInstaller(ctx context.Context, code string, installationID int64) (Installation, []Repo, error) {
	none := func(err error) (Installation, []Repo, error) { return Installation{}, nil, err }
	unconfirmed := actions.Invalid("GitHub did not confirm who installed the app. Add the GitHub account again from Settings, GitHub.")
	if strings.TrimSpace(code) == "" {
		return none(unconfirmed)
	}
	tok, err := a.Client.ExchangeCode(ctx, a.ClientID, a.clientSecret, code)
	var refused *Error
	if errors.As(err, &refused) {
		return none(unconfirmed)
	}
	if err != nil {
		return none(err)
	}
	ids, err := a.Client.UserInstallations(ctx, tok)
	if err != nil {
		return none(err)
	}
	if !slices.Contains(ids, installationID) {
		return none(actions.Invalid("Your GitHub account cannot reach that installation of the app. Add the GitHub account again from Settings, GitHub, signed in to GitHub as someone who can."))
	}
	inst, repos, err := a.Installed(ctx, installationID)
	if err != nil {
		return none(err)
	}
	// GitHub lists an installation for anyone who can read one repository
	// it covers, while the installation's token reads all of them.
	if len(repos) == 0 {
		return none(actions.Invalid("The app has no repositories on " + inst.Account.Login + " yet. Give it at least one repository on GitHub, then add the GitHub account again."))
	}
	manages, err := a.Client.UserAdminRepos(ctx, tok, installationID)
	if err != nil {
		return none(err)
	}
	for _, r := range repos {
		if !manages[r.ID] {
			return none(actions.Invalid("Your GitHub account does not manage every repository the app can read on " + inst.Account.Login + ", so it cannot be connected here. Ask an owner of " + inst.Account.Login + " to add it."))
		}
	}
	return inst, repos, nil
}

// Installed checks an installation with GitHub before anything is saved,
// and lists the repositories it can read.
func (a *App) Installed(ctx context.Context, installationID int64) (Installation, []Repo, error) {
	jwt, err := a.JWT()
	if err != nil {
		return Installation{}, nil, err
	}
	inst, err := a.Client.Installation(ctx, jwt, installationID)
	if IsNotFound(err) {
		return Installation{}, nil, actions.Invalid("GitHub does not know this installation of the app. Install it again from Settings, GitHub.")
	}
	if err != nil {
		return Installation{}, nil, err
	}
	tok, err := a.Token(ctx, installationID)
	if err != nil {
		return Installation{}, nil, err
	}
	repos, err := a.Client.InstallationRepos(ctx, tok)
	return inst, repos, err
}

// LinkInstallation saves an installation GitHub confirmed, for workspace ws,
// with its repositories. Linking it again refreshes the repositories.
func LinkInstallation(ctx context.Context, tx pgx.Tx, ws uuid.UUID, inst Installation, repos []Repo) error {
	var owner uuid.UUID
	err := tx.QueryRow(ctx, `select workspace_id from github_installations where installation_id = $1`, inst.ID).Scan(&owner)
	if err == nil && owner != ws {
		return actions.Invalid("This GitHub account is already connected to another workspace.")
	}
	if _, err := tx.Exec(ctx, `insert into github_installations (id, workspace_id, installation_id, account_login, account_type, suspended_at)
		values ($1, $2, $3, $4, $5, $6)
		on conflict (installation_id) do update set account_login = excluded.account_login, account_type = excluded.account_type,
			suspended_at = excluded.suspended_at, removed_at = null`,
		uuid.Must(uuid.NewV7()), ws, inst.ID, inst.Account.Login, inst.Account.Type, inst.SuspendedAt); err != nil {
		return err
	}
	return SetRepos(ctx, tx, inst.ID, repos)
}

// SetRepos replaces an installation's repositories: new ones are added, gone ones marked removed.
func SetRepos(ctx context.Context, q db.Querier, installationID int64, repos []Repo) error {
	ids := make([]int64, 0, len(repos))
	for _, r := range repos {
		ids = append(ids, r.ID)
		if _, err := q.Exec(ctx, `insert into github_repositories (installation_id, repo_id, full_name, default_branch, private)
			values ($1, $2, $3, $4, $5)
			on conflict (installation_id, repo_id) do update set full_name = excluded.full_name, default_branch = excluded.default_branch,
				private = excluded.private, removed_at = null`, installationID, r.ID, r.FullName, r.DefaultBranch, r.Private); err != nil {
			return err
		}
	}
	_, err := q.Exec(ctx, `update github_repositories set removed_at = now() where installation_id = $1 and removed_at is null and not (repo_id = any($2))`, installationID, ids)
	return err
}
