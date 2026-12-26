// Package tokens issues and checks API tokens. A personal token acts as the
// person who made it, with their current role, in one workspace (for the
// command-line tool and coding agents). A deploy token can only start deploys
// of one deploy group or service (for CI). A token is shown once; only its
// SHA-256 is kept.
package tokens

import (
	"context"
	"crypto/rand"
	"encoding/base32"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Scopes.
const (
	ScopePersonal = "personal"
	ScopeDeploy   = "deploy"
	// ScopeMCP is an MCP key (Phase 7): it reaches only /mcp, acts as its
	// person, narrowed to some projects and to logs or not.
	ScopeMCP = "mcp"
)

// ErrInvalid means the token is unknown, revoked or expired.
var ErrInvalid = errors.New("this API token is not valid: it may have been revoked or have expired")

// Token is a stored token (never its secret).
type Token struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID uuid.UUID  `json:"-"`
	UserID      uuid.UUID  `json:"userId"`
	Name        string     `json:"name"`
	Scope       string     `json:"scope"`
	TargetID    *uuid.UUID `json:"targetId"`
	ExpiresAt   *time.Time `json:"expiresAt"`
	LastUsedAt  *time.Time `json:"lastUsedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
	// An MCP key's narrowing.
	AllProjects bool        `json:"allProjects"`
	ProjectIDs  []uuid.UUID `json:"projectIds"`
	Logs        bool        `json:"logs"`
	// MayAsk lets its AI ask for changes, which a person approves (#2452);
	// without it the AI only looks.
	MayAsk bool `json:"mayAsk"`
	// SignIn is a connection made by signing in with the browser, not a key
	// someone pasted; Client is the AI client that made it.
	SignIn bool   `json:"signIn"`
	Client string `json:"client,omitempty"`
	// A deploy token's signed webhook (#111): whether it has a webhook
	// secret, and when it last came in a webhook address (?t=), the old
	// form, which rotating the token clears.
	HasWebhookSecret bool       `json:"hasWebhookSecret"`
	AddressUsedAt    *time.Time `json:"addressUsedAt"`
	// OwnerEmail is its owner's sign-in address, filled in by List only
	// (#115): the token list is the only place it shows.
	OwnerEmail string `json:"ownerEmail,omitempty"`
	// OfApp is the own token of a part that updates its app
	// (internal/selfupdate), which nobody made and no row keeps.
	OfApp bool `json:"-"`
}

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// New returns a fresh token for scope: ss_p_..., ss_d_... or ss_m_..., 32
// random bytes.
func New(scope string) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return "ss_" + scope[:1] + "_" + strings.ToLower(b32.EncodeToString(b))
}

// Looks reports whether s has the shape of a Stackstead token.
func Looks(s string) bool {
	return strings.HasPrefix(s, "ss_p_") || strings.HasPrefix(s, "ss_d_") || strings.HasPrefix(s, "ss_m_")
}

const cols = `id, workspace_id, user_id, name, scope, target_id, expires_at, last_used_at, created_at, all_projects, project_ids, logs,
	webhook_secret_sealed is not null, address_used_at, may_ask, refresh_hash is not null, client`

// fields are where cols go, in the same order.
func (t *Token) fields() []any {
	return []any{&t.ID, &t.WorkspaceID, &t.UserID, &t.Name, &t.Scope, &t.TargetID, &t.ExpiresAt, &t.LastUsedAt, &t.CreatedAt,
		&t.AllProjects, &t.ProjectIDs, &t.Logs, &t.HasWebhookSecret, &t.AddressUsedAt, &t.MayAsk, &t.SignIn, &t.Client}
}

func scan(r pgx.Row) (Token, error) {
	var t Token
	err := r.Scan(t.fields()...)
	if errors.Is(err, pgx.ErrNoRows) {
		return Token{}, ErrInvalid
	}
	return t, err
}

// Lookup checks a token and records when it was last used (at most once a
// minute).
func Lookup(ctx context.Context, q db.Querier, raw string) (Token, error) {
	if !Looks(raw) {
		return Token{}, ErrInvalid
	}
	t, err := scan(q.QueryRow(ctx, `select `+cols+` from api_tokens where hash = $1 and revoked_at is null and (expires_at is null or expires_at > now()) and (hash_expires_at is null or hash_expires_at > now())`,
		tenancy.HashToken(raw)))
	if err != nil {
		return Token{}, err
	}
	if !strings.HasPrefix(raw, "ss_"+t.Scope[:1]+"_") {
		return Token{}, ErrInvalid
	}
	_, _ = q.Exec(ctx, `update api_tokens set last_used_at = now() where id = $1 and (last_used_at is null or last_used_at < now() - interval '1 minute')`, t.ID)
	return t, nil
}

// Identify finds the token a raw value names even if it is revoked or has
// ended, for logging a refused call. It never lets anything through and
// does not mark the token used.
func Identify(ctx context.Context, q db.Querier, raw string) (Token, error) {
	if !Looks(raw) {
		return Token{}, ErrInvalid
	}
	t, err := scan(q.QueryRow(ctx, `select `+cols+` from api_tokens where hash = $1`, tenancy.HashToken(raw)))
	if err != nil {
		return Token{}, err
	}
	if !strings.HasPrefix(raw, "ss_"+t.Scope[:1]+"_") {
		return Token{}, ErrInvalid
	}
	return t, nil
}

// Get returns one token in a workspace.
func Get(ctx context.Context, q db.Querier, wsID, id uuid.UUID) (Token, error) {
	return scan(q.QueryRow(ctx, `select `+cols+` from api_tokens where workspace_id = $1 and id = $2 and revoked_at is null`, wsID, id))
}

// List returns a workspace's tokens that still work: everyone's for admins,
// otherwise only the person's own.
func List(ctx context.Context, q db.Querier, wsID, userID uuid.UUID, all bool) ([]Token, error) {
	rows, err := q.Query(ctx, `select `+cols+` from api_tokens where workspace_id = $1 and revoked_at is null and ($3 or user_id = $2)
		and (expires_at is null or expires_at > now()) order by created_at desc`, wsID, userID, all)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Token, error) { return scan(r) })
	if err != nil || len(list) == 0 {
		return list, err
	}
	// Each owner's address, so an admin's list says whose a token is (#115).
	owners := make([]uuid.UUID, 0, len(list))
	for _, t := range list {
		owners = append(owners, t.UserID)
	}
	rows, err = q.Query(ctx, `select id, email from users where id = any($1)`, owners)
	if err != nil {
		return nil, err
	}
	emails := map[uuid.UUID]string{}
	for rows.Next() {
		var id uuid.UUID
		var email string
		if err := rows.Scan(&id, &email); err != nil {
			rows.Close()
			return nil, err
		}
		emails[id] = email
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range list {
		list[i].OwnerEmail = emails[list[i].UserID]
	}
	return list, nil
}
