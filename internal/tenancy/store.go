// Store: database access for people, workspaces, memberships and invites.
package tenancy

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// InviteTTL is how long an invite link stays valid.
const InviteTTL = 7 * 24 * time.Hour

// Store reads and writes tenancy data. Methods that take a db.Querier can run
// inside an action's transaction; passing nil uses the store's pool.
type Store struct {
	pool *pgxpool.Pool
}

// NewStore returns a Store backed by pool.
func NewStore(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

func (s *Store) q(q db.Querier) db.Querier {
	if q == nil {
		return s.pool
	}
	return q
}

// HashToken returns the SHA-256 of a secret token; only hashes are stored.
func HashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// NewToken returns 32 random bytes, base64url-encoded.
func NewToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func isUniqueViolation(err error) bool {
	var pg *pgconn.PgError
	return errors.As(err, &pg) && pg.Code == "23505"
}

// CreateUser adds a person. Emails are unique regardless of letter case.
func (s *Store) CreateUser(ctx context.Context, q db.Querier, email, passwordHash string, instanceAdmin bool) (User, error) {
	u := User{ID: uuid.Must(uuid.NewV7()), Email: strings.TrimSpace(email), InstanceAdmin: instanceAdmin}
	_, err := s.q(q).Exec(ctx,
		`insert into users (id, email, password_hash, is_instance_admin) values ($1, $2, $3, $4)`,
		u.ID, u.Email, passwordHash, instanceAdmin)
	if isUniqueViolation(err) {
		return User{}, ErrEmailTaken
	}
	if err != nil {
		return User{}, fmt.Errorf("create user: %w", err)
	}
	return u, nil
}

// UserByEmail finds a person by email (any letter case) and returns their password hash.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, string, error) {
	var u User
	var hash string
	err := s.pool.QueryRow(ctx,
		`select id, email, totp_enabled, is_instance_admin, password_hash from users where lower(email) = lower($1)`,
		strings.TrimSpace(email)).Scan(&u.ID, &u.Email, &u.TOTPEnabled, &u.InstanceAdmin, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrNotFound
	}
	return u, hash, err
}

// UserByID finds a person by id.
func (s *Store) UserByID(ctx context.Context, id uuid.UUID) (User, error) {
	var u User
	err := s.pool.QueryRow(ctx,
		`select id, email, totp_enabled, is_instance_admin from users where id = $1`, id).
		Scan(&u.ID, &u.Email, &u.TOTPEnabled, &u.InstanceAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	return u, err
}

// CreateWorkspace adds an empty workspace.
func (s *Store) CreateWorkspace(ctx context.Context, q db.Querier, name string) (Workspace, error) {
	w := Workspace{ID: uuid.Must(uuid.NewV7()), Name: strings.TrimSpace(name)}
	if _, err := s.q(q).Exec(ctx, `insert into workspaces (id, name) values ($1, $2)`, w.ID, w.Name); err != nil {
		return Workspace{}, fmt.Errorf("create workspace: %w", err)
	}
	return w, nil
}

// AddMember gives a person a role in a workspace, replacing any existing role.
func (s *Store) AddMember(ctx context.Context, q db.Querier, wsID, userID uuid.UUID, role Role) error {
	if !role.Valid() {
		return fmt.Errorf("unknown role %q", role)
	}
	_, err := s.q(q).Exec(ctx,
		`insert into memberships (workspace_id, user_id, role) values ($1, $2, $3)
		 on conflict (workspace_id, user_id) do update set role = excluded.role`,
		wsID, userID, string(role))
	return err
}

// Memberships lists the workspaces a person belongs to, by workspace name.
func (s *Store) Memberships(ctx context.Context, userID uuid.UUID) ([]Membership, error) {
	rows, err := s.pool.Query(ctx,
		`select w.id, w.name, w.slug, m.role from memberships m join workspaces w on w.id = m.workspace_id
		 where m.user_id = $1 order by w.name`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Membership, error) {
		var m Membership
		var role string
		err := r.Scan(&m.Workspace.ID, &m.Workspace.Name, &m.Workspace.Slug, &role)
		m.Role = Role(role)
		return m, err
	})
}

// Membership returns a person's role in one workspace, or ErrNotMember.
func (s *Store) Membership(ctx context.Context, wsID, userID uuid.UUID) (Membership, error) {
	var m Membership
	var role string
	err := s.pool.QueryRow(ctx,
		`select w.id, w.name, w.slug, m.role from memberships m join workspaces w on w.id = m.workspace_id
		 where m.workspace_id = $1 and m.user_id = $2`, wsID, userID).Scan(&m.Workspace.ID, &m.Workspace.Name, &m.Workspace.Slug, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return Membership{}, ErrNotMember
	}
	m.Role = Role(role)
	return m, err
}

// ListWorkspaces lists every workspace with its owners' emails and server count.
// It is for instance admins and never returns what is inside a workspace.
func (s *Store) ListWorkspaces(ctx context.Context) ([]WorkspaceSummary, error) {
	rows, err := s.pool.Query(ctx, `
		select w.id, w.name,
		       coalesce(array(select u.email from memberships m join users u on u.id = m.user_id
		                      where m.workspace_id = w.id and m.role = 'owner' order by u.email), '{}'),
		       (select count(*) from servers s where s.workspace_id = w.id and s.removed_at is null)
		from workspaces w order by w.name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (WorkspaceSummary, error) {
		var w WorkspaceSummary
		err := r.Scan(&w.ID, &w.Name, &w.Owners, &w.Servers)
		return w, err
	})
}

// CreateInvite records an invite and returns its secret token (stored only as a hash).
func (s *Store) CreateInvite(ctx context.Context, q db.Querier, wsID uuid.UUID, email string, role Role, by uuid.UUID) (string, error) {
	if !role.Valid() {
		return "", fmt.Errorf("unknown role %q", role)
	}
	token := NewToken()
	var createdBy any
	if by != uuid.Nil {
		createdBy = by
	}
	_, err := s.q(q).Exec(ctx,
		`insert into invites (token_hash, workspace_id, email, role, created_by, expires_at)
		 values ($1, $2, $3, $4, $5, $6)`,
		HashToken(token), wsID, strings.TrimSpace(email), string(role), createdBy, time.Now().Add(InviteTTL))
	if err != nil {
		return "", fmt.Errorf("create invite: %w", err)
	}
	return token, nil
}

// InviteInfo describes a still-valid invite, for the "you've been invited" page.
type InviteInfo struct {
	Email      string
	Role       Role
	Workspace  Workspace
	HasAccount bool
}

// InviteInfo returns details of an unused, unexpired invite, or ErrInviteInvalid.
func (s *Store) InviteInfo(ctx context.Context, token string) (InviteInfo, error) {
	var x InviteInfo
	var role string
	err := s.pool.QueryRow(ctx,
		`select i.email, i.role, w.id, w.name, exists (select 1 from users u where lower(u.email) = lower(i.email))
		 from invites i join workspaces w on w.id = i.workspace_id
		 where i.token_hash = $1 and i.accepted_at is null and i.expires_at > now()`,
		HashToken(token)).Scan(&x.Email, &role, &x.Workspace.ID, &x.Workspace.Name, &x.HasAccount)
	if errors.Is(err, pgx.ErrNoRows) {
		return InviteInfo{}, ErrInviteInvalid
	}
	x.Role = Role(role)
	return x, err
}

// IsMemberEmail reports whether the person with this email (any letter case)
// already belongs to the workspace.
func (s *Store) IsMemberEmail(ctx context.Context, q db.Querier, wsID uuid.UUID, email string) (bool, error) {
	var ok bool
	err := s.q(q).QueryRow(ctx,
		`select exists (select 1 from memberships m join users u on u.id = m.user_id
		 where m.workspace_id = $1 and lower(u.email) = lower($2))`, wsID, strings.TrimSpace(email)).Scan(&ok)
	return ok, err
}

// AcceptInvite uses an invite once and reports whether it created a new account.
//
// Safety rules: an invite never changes an existing membership (that is
// ErrAlreadyMember, and the invite stays unused); a new account is only created
// with a password hash (ErrPasswordRequired otherwise). Callers must check that
// an existing account is the one accepting (the API requires a matching session
// when created is false). Run it inside a transaction so the checks and the
// membership commit together.
func (s *Store) AcceptInvite(ctx context.Context, q db.Querier, token, passwordHash string) (User, Workspace, bool, error) {
	qq := s.q(q)
	var wsID uuid.UUID
	var email, role string
	err := qq.QueryRow(ctx,
		`select workspace_id, email, role from invites
		 where token_hash = $1 and accepted_at is null and expires_at > now()
		 for update`, HashToken(token)).Scan(&wsID, &email, &role)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, Workspace{}, false, ErrInviteInvalid
	}
	if err != nil {
		return User{}, Workspace{}, false, err
	}

	var u User
	created := false
	err = qq.QueryRow(ctx,
		`select id, email, totp_enabled, is_instance_admin from users where lower(email) = lower($1)`, email).
		Scan(&u.ID, &u.Email, &u.TOTPEnabled, &u.InstanceAdmin)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		if passwordHash == "" {
			return User{}, Workspace{}, false, ErrPasswordRequired
		}
		if u, err = s.CreateUser(ctx, qq, email, passwordHash, false); err != nil {
			return User{}, Workspace{}, false, err
		}
		created = true
	case err != nil:
		return User{}, Workspace{}, false, err
	default:
		if member, err := s.IsMemberEmail(ctx, qq, wsID, email); err != nil {
			return User{}, Workspace{}, false, err
		} else if member {
			return User{}, Workspace{}, false, ErrAlreadyMember
		}
	}

	tag, err := qq.Exec(ctx,
		`insert into memberships (workspace_id, user_id, role) values ($1, $2, $3) on conflict do nothing`,
		wsID, u.ID, role)
	if err != nil {
		return User{}, Workspace{}, false, err
	}
	if tag.RowsAffected() != 1 {
		return User{}, Workspace{}, false, ErrAlreadyMember
	}
	if _, err := qq.Exec(ctx, `update invites set accepted_at = now() where token_hash = $1`, HashToken(token)); err != nil {
		return User{}, Workspace{}, false, err
	}
	var w Workspace
	if err := qq.QueryRow(ctx, `select id, name from workspaces where id = $1`, wsID).Scan(&w.ID, &w.Name); err != nil {
		return User{}, Workspace{}, false, err
	}
	return u, w, created, nil
}
