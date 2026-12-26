package tokens

// Signing in an AI client with the browser (#334), after OAuth 2.1 as the
// Model Context Protocol asks for it: the client registers itself as a
// public client, sends the person to Stackstead, where they choose what it
// may see and do, and gets a code it changes for an access token of an hour
// and a refresh token. PKCE with S256 is required, codes work once and for
// five minutes, and a redirect goes only to an address the client registered.

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// How long each lasts.
const (
	CodeFor    = 5 * time.Minute
	AccessFor  = time.Hour
	SignInFor  = 90 * 24 * time.Hour // since it was last used
	refreshGap = time.Minute         // the refresh token before still works
	// unusedFor is how long a client that registered but never signed in is kept.
	unusedFor = 24 * time.Hour
)

// GrantError is a refusal in OAuth's own words, for the client.
type GrantError struct{ Code, Description string }

func (e *GrantError) Error() string { return e.Code + ": " + e.Description }

var errGrant = &GrantError{"invalid_grant", "The code or refresh token is not valid, was used, or has ended. Sign in again."}

// SignInClient is an AI client that registered itself.
type SignInClient struct {
	ID           uuid.UUID
	Name         string
	RedirectURIs []string
}

// goodRedirect says whether a client may be sent back to raw: an https
// address, an address on its own computer, or an app's own scheme.
func goodRedirect(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Fragment != "" || u.User != nil || len(raw) > 500 {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return u.Host != ""
	case "http":
		return loopback(u)
	case "javascript", "data", "file", "vbscript", "blob", "about", "ftp", "ws", "wss", "mailto", "view-source":
		return false
	}
	return true // cursor://, vscode:// and the like open the app itself
}

func loopback(u *url.URL) bool {
	h := u.Hostname()
	ip := net.ParseIP(h)
	return h == "localhost" || (ip != nil && ip.IsLoopback())
}

// sameRedirect compares a redirect asked for with a registered one: exactly,
// but for the port of an address on the client's own computer (RFC 8252).
func sameRedirect(registered, asked string) bool {
	if registered == asked {
		return true
	}
	a, errA := url.Parse(registered)
	b, errB := url.Parse(asked)
	if errA != nil || errB != nil || a.Scheme != "http" || b.Scheme != "http" || !loopback(a) || !loopback(b) {
		return false
	}
	return a.Hostname() == b.Hostname() && a.Path == b.Path && a.RawQuery == b.RawQuery && b.Fragment == "" && b.User == nil
}

// RegisterClient keeps a client that registered itself.
func RegisterClient(ctx context.Context, q db.Querier, name string, redirects []string) (SignInClient, error) {
	name = strings.Join(strings.Fields(strings.Map(func(r rune) rune {
		if r < ' ' || r == utf8.RuneError {
			return ' '
		}
		return r
	}, name)), " ")
	if r := []rune(name); len(r) > 60 {
		name = string(r[:60])
	}
	if name == "" {
		name = "An AI client"
	}
	if len(redirects) == 0 || len(redirects) > 10 || slices.ContainsFunc(redirects, func(s string) bool { return !goodRedirect(s) }) {
		return SignInClient{}, &GrantError{"invalid_redirect_uri", "Give 1 to 10 redirect addresses: https, localhost, or your app's own scheme."}
	}
	c := SignInClient{ID: uuid.New(), Name: name, RedirectURIs: redirects}
	// Those that never signed in go after a day.
	_, _ = q.Exec(ctx, `delete from oauth_clients where used_at is null and created_at < $1`, time.Now().Add(-unusedFor))
	_, err := q.Exec(ctx, `insert into oauth_clients (id, name, redirect_uris) values ($1, $2, $3)`, c.ID, c.Name, c.RedirectURIs)
	return c, err
}

// ClientFor finds the client that asks to sign in, if redirect is its own.
func ClientFor(ctx context.Context, q db.Querier, id, redirect string) (SignInClient, error) {
	var c SignInClient
	uid, err := uuid.Parse(id)
	if err != nil {
		return c, projects.ErrNotFound
	}
	err = q.QueryRow(ctx, `select id, name, redirect_uris from oauth_clients where id = $1`, uid).Scan(&c.ID, &c.Name, &c.RedirectURIs)
	if errors.Is(err, pgx.ErrNoRows) {
		return c, projects.ErrNotFound
	}
	if err != nil {
		return c, err
	}
	if !slices.ContainsFunc(c.RedirectURIs, func(r string) bool { return sameRedirect(r, redirect) }) {
		return SignInClient{}, projects.ErrNotFound
	}
	return c, nil
}

// GoodChallenge says whether s is a PKCE S256 challenge.
func GoodChallenge(s string) bool {
	b, err := base64.RawURLEncoding.DecodeString(s)
	return err == nil && len(b) == sha256.Size
}

// registerSignIn adds token.sign_in: a person lets a client in.
func registerSignIn(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "token.sign_in", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ClientID    string
				RedirectURI string
				Challenge   string
				AllProjects bool
				ProjectIDs  []uuid.UUID
				Logs        bool
				MayAsk      bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if c.Actor.Kind != actions.ActorPerson || c.Actor.UserID == uuid.Nil || c.Actor.TokenID != uuid.Nil {
				return actions.Result{}, actions.ErrForbidden
			}
			cl, err := ClientFor(ctx, tx, in.ClientID, in.RedirectURI)
			if err != nil {
				return actions.Result{}, err
			}
			if !GoodChallenge(in.Challenge) {
				return actions.Result{}, actions.Invalid("The client did not ask in a way Stackstead accepts. Start again from the client.")
			}
			var on bool
			if err := tx.QueryRow(ctx, `select w.mcp_enabled and i.mcp_enabled from workspaces w, instance i where w.id = $1 and i.id = 1`, c.WorkspaceID).Scan(&on); err != nil {
				return actions.Result{}, err
			}
			if !on {
				return actions.Result{}, actions.Invalid("AI clients are off in this workspace. An owner or admin turns them on under AI, Connect.")
			}
			if !in.AllProjects && len(in.ProjectIDs) == 0 {
				return actions.Result{}, actions.Invalid("Choose the apps it may see, or all of yours.")
			}
			if in.AllProjects {
				in.ProjectIDs = nil
			}
			for _, p := range in.ProjectIDs {
				if err := projects.Can(ctx, tx, c.Actor, c.WorkspaceID, p); err != nil {
					return actions.Result{}, err
				}
			}
			code := New(ScopeMCP)
			if _, err := tx.Exec(ctx, `delete from oauth_codes where expires_at < now()`); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `insert into oauth_codes (hash, client_id, redirect_uri, challenge, workspace_id, user_id, all_projects, project_ids, logs, may_ask, expires_at)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`, tenancy.HashToken(code), cl.ID, in.RedirectURI, in.Challenge, c.WorkspaceID, c.Actor.UserID,
				in.AllProjects, in.ProjectIDs, in.Logs, in.MayAsk, time.Now().Add(CodeFor)); err != nil {
				return actions.Result{}, err
			}
			can := "It only looks."
			if in.MayAsk {
				can = "It looks, and asks before every change."
			}
			return actions.Result{Output: map[string]any{"code": code},
				Activity: activity.Entry{Summary: "Connected the AI client " + cl.Name + ". " + can, TargetKind: "token", TargetID: cl.ID.String()}}, nil
		},
	})
}

// Granted is what a client gets for a code or a refresh token.
type Granted struct{ Access, Refresh string }

// refreshToken is a fresh refresh token: it never passes as an access token.
func refreshToken() string { return "ss_r_" + New(ScopeMCP)[len("ss_m_"):] }

// ForCode changes a code for the connection's first tokens. A code works once.
func ForCode(ctx context.Context, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}, clientID, redirect, code, verifier string) (Granted, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Granted{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var client, ws, user uuid.UUID
	var to, challenge, name string
	var all, logs, ask bool
	var ids []uuid.UUID
	var ends time.Time
	err = tx.QueryRow(ctx, `delete from oauth_codes c using oauth_clients cl where c.hash = $1 and cl.id = c.client_id
		returning c.client_id, cl.name, c.redirect_uri, c.challenge, c.workspace_id, c.user_id, c.all_projects, c.project_ids, c.logs, c.may_ask, c.expires_at`,
		tenancy.HashToken(code)).Scan(&client, &name, &to, &challenge, &ws, &user, &all, &ids, &logs, &ask, &ends)
	if errors.Is(err, pgx.ErrNoRows) {
		return Granted{}, errGrant
	}
	if err != nil {
		return Granted{}, err
	}
	sum := sha256.Sum256([]byte(verifier))
	right := subtle.ConstantTimeCompare([]byte(base64.RawURLEncoding.EncodeToString(sum[:])), []byte(challenge)) == 1
	if client.String() != clientID || to != redirect || !right || time.Now().After(ends) {
		// The code is gone all the same: one try.
		if err := tx.Commit(ctx); err != nil {
			return Granted{}, err
		}
		return Granted{}, errGrant
	}
	g := Granted{Access: New(ScopeMCP), Refresh: refreshToken()}
	now := time.Now()
	if _, err := tx.Exec(ctx, `insert into api_tokens (id, workspace_id, user_id, name, hash, scope, expires_at, all_projects, project_ids, logs, may_ask, client, hash_expires_at, refresh_hash, refreshed_at)
		values ($1, $2, $3, $4, $5, 'mcp', $6, $7, $8, $9, $10, $11, $12, $13, $14)`, uuid.Must(uuid.NewV7()), ws, user, name, tenancy.HashToken(g.Access),
		now.Add(SignInFor), all, ids, logs, ask, client.String(), now.Add(AccessFor), tenancy.HashToken(g.Refresh), now); err != nil {
		return Granted{}, err
	}
	if _, err := tx.Exec(ctx, `update oauth_clients set used_at = now() where id = $1`, client); err != nil {
		return Granted{}, err
	}
	return g, tx.Commit(ctx)
}

// ForRefresh changes a refresh token for the next pair. An older one than
// the last means it was copied: the connection ends.
func ForRefresh(ctx context.Context, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}, clientID, refresh string) (Granted, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return Granted{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	h := tenancy.HashToken(refresh)
	var id uuid.UUID
	var client string
	var last bool
	var at time.Time
	err = tx.QueryRow(ctx, `select id, client, refresh_hash = $1, refreshed_at from api_tokens where (refresh_hash = $1 or refresh_was = $1) and revoked_at is null
		and (expires_at is null or expires_at > now()) for update`, h).Scan(&id, &client, &last, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return Granted{}, errGrant
	}
	if err != nil {
		return Granted{}, err
	}
	if client != clientID {
		return Granted{}, errGrant
	}
	now := time.Now()
	if !last && now.Sub(at) > refreshGap {
		if _, err := tx.Exec(ctx, `update api_tokens set revoked_at = now() where id = $1`, id); err != nil {
			return Granted{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return Granted{}, err
		}
		return Granted{}, errGrant
	}
	g := Granted{Access: New(ScopeMCP), Refresh: refreshToken()}
	if _, err := tx.Exec(ctx, `update api_tokens set hash = $2, hash_expires_at = $3, refresh_was = $4, refresh_hash = $5, refreshed_at = $6, expires_at = $7 where id = $1`,
		id, tenancy.HashToken(g.Access), now.Add(AccessFor), h, tenancy.HashToken(g.Refresh), now, now.Add(SignInFor)); err != nil {
		return Granted{}, err
	}
	return g, tx.Commit(ctx)
}
