// People: members and their roles, pending invites, the instance-wide list of
// accounts, two-step and password resets, and the instance admin flag.
// The "at least one owner / instance admin" checks lock the rows they count,
// so two people changing roles at the same moment cannot both pass the check.
package tenancy

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// PasswordLinkTTL is how long a password link works.
const PasswordLinkTTL = time.Hour

// SelfLinkTTL is how long a password link a person asked for by email
// ("Forgot your password?") works.
const SelfLinkTTL = 30 * time.Minute

// Errors for people management.
var (
	ErrLastOwner         = errors.New("A workspace needs at least one owner. Make someone else owner first.")                     //nolint:staticcheck // user-facing sentence
	ErrLastInstanceAdmin = errors.New("This installation needs at least one instance admin.")                                     //nolint:staticcheck // user-facing sentence
	ErrResetLinkInvalid  = errors.New("This password link was already used or has expired. Ask an instance admin for a new one.") //nolint:staticcheck // user-facing sentence
)

// Member is a person in a workspace.
type Member struct {
	UserID      uuid.UUID
	Email       string
	Role        Role
	TOTPEnabled bool
	// EmailConfirmed: the person proved the address is theirs (#11).
	EmailConfirmed bool
	LastLoginAt    *time.Time
	JoinedAt       time.Time
}

// ListMembers returns a workspace's members, owners first, then by email.
func (s *Store) ListMembers(ctx context.Context, wsID uuid.UUID) ([]Member, error) {
	rows, err := s.pool.Query(ctx,
		`select u.id, u.email, m.role, u.totp_enabled, u.last_login_at, m.created_at, u.email_confirmed_at is not null
		 from memberships m join users u on u.id = m.user_id
		 where m.workspace_id = $1
		 order by case m.role when 'owner' then 0 when 'admin' then 1 when 'developer' then 2 else 3 end, lower(u.email)`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Member, error) {
		var m Member
		var role string
		err := r.Scan(&m.UserID, &m.Email, &role, &m.TOTPEnabled, &m.LastLoginAt, &m.JoinedAt, &m.EmailConfirmed)
		m.Role = Role(role)
		return m, err
	})
}

// LockOwners locks the workspace's owner rows and returns their user ids.
// Call it inside the transaction that changes roles.
func (s *Store) LockOwners(ctx context.Context, q db.Querier, wsID uuid.UUID) ([]uuid.UUID, error) {
	rows, err := s.q(q).Query(ctx, `select user_id from memberships where workspace_id = $1 and role = 'owner' for update`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// MemberRole returns a member's role, locking the row; ErrNotMember if absent.
func (s *Store) MemberRole(ctx context.Context, q db.Querier, wsID, userID uuid.UUID) (Role, string, error) {
	var role, email string
	err := s.q(q).QueryRow(ctx,
		`select m.role, u.email from memberships m join users u on u.id = m.user_id
		 where m.workspace_id = $1 and m.user_id = $2 for update of m`, wsID, userID).Scan(&role, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", ErrNotMember
	}
	return Role(role), email, err
}

// SetRole changes a member's role.
func (s *Store) SetRole(ctx context.Context, q db.Querier, wsID, userID uuid.UUID, role Role) error {
	if !role.Valid() {
		return fmt.Errorf("unknown role %q", role)
	}
	tag, err := s.q(q).Exec(ctx, `update memberships set role = $3 where workspace_id = $1 and user_id = $2`, wsID, userID, string(role))
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotMember
	}
	return err
}

// RemoveMember takes a person out of a workspace.
func (s *Store) RemoveMember(ctx context.Context, q db.Querier, wsID, userID uuid.UUID) error {
	tag, err := s.q(q).Exec(ctx, `delete from memberships where workspace_id = $1 and user_id = $2`, wsID, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotMember
	}
	return err
}

// PendingInvite is an invite not yet accepted and not expired. ID is the hex
// of the token's hash: safe to show, useless as a link.
type PendingInvite struct {
	ID        string
	Email     string
	Role      Role
	InvitedBy string
	CreatedAt time.Time
	ExpiresAt time.Time
	// EmailedAt: when its link was sent to the address; nil when the link was
	// shown to pass on (#11).
	EmailedAt *time.Time
}

// ListPendingInvites returns a workspace's open invites, newest first.
func (s *Store) ListPendingInvites(ctx context.Context, wsID uuid.UUID) ([]PendingInvite, error) {
	rows, err := s.pool.Query(ctx,
		`select i.token_hash, i.email, i.role, coalesce(u.email, ''), i.created_at, i.expires_at, i.emailed_at
		 from invites i left join users u on u.id = i.created_by
		 where i.workspace_id = $1 and i.accepted_at is null and i.expires_at > now()
		 order by i.created_at desc`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (PendingInvite, error) {
		var p PendingInvite
		var hash []byte
		var role string
		err := r.Scan(&hash, &p.Email, &role, &p.InvitedBy, &p.CreatedAt, &p.ExpiresAt, &p.EmailedAt)
		p.ID, p.Role = hex.EncodeToString(hash), Role(role)
		return p, err
	})
}

// RevokeInvite deletes an open invite; it returns the invited email.
func (s *Store) RevokeInvite(ctx context.Context, q db.Querier, wsID uuid.UUID, id string) (string, error) {
	hash, err := hex.DecodeString(id)
	if err != nil {
		return "", ErrNotFound
	}
	var email string
	err = s.q(q).QueryRow(ctx,
		`delete from invites where workspace_id = $1 and token_hash = $2 and accepted_at is null returning email`, wsID, hash).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return email, err
}

// UserSummary is one account in the instance-wide people list. It carries a
// count of workspaces, never their names: instance admins do not see inside
// workspaces they are not in.
type UserSummary struct {
	User
	Workspaces  int
	LastLoginAt *time.Time
	CreatedAt   time.Time
}

// ListUsers returns every account, by email.
func (s *Store) ListUsers(ctx context.Context) ([]UserSummary, error) {
	rows, err := s.pool.Query(ctx,
		`select u.id, u.email, u.totp_enabled, u.is_instance_admin, u.last_login_at, u.created_at,
		        (select count(*) from memberships m where m.user_id = u.id)
		 from users u order by lower(u.email)`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (UserSummary, error) {
		var x UserSummary
		err := r.Scan(&x.ID, &x.Email, &x.TOTPEnabled, &x.InstanceAdmin, &x.LastLoginAt, &x.CreatedAt, &x.Workspaces)
		return x, err
	})
}

// TouchLogin records a completed sign-in.
func (s *Store) TouchLogin(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `update users set last_login_at = now() where id = $1`, userID)
	return err
}

// ResetTOTP switches two-step sign-in off for a person and forgets the secret.
func (s *Store) ResetTOTP(ctx context.Context, q db.Querier, userID uuid.UUID) (string, error) {
	var email string
	err := s.q(q).QueryRow(ctx,
		`update users set totp_secret_sealed = null, totp_enabled = false, totp_last_step = null
		 where id = $1 returning email`, userID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return email, err
}

// DisableTOTP turns off the person's own two-step sign-in: the secret is
// forgotten. It changes nothing and returns ErrTOTPOff when it was already
// off, so two presses at once change it once (#36).
func (s *Store) DisableTOTP(ctx context.Context, q db.Querier, userID uuid.UUID) (string, error) {
	var email string
	err := s.q(q).QueryRow(ctx,
		`update users set totp_secret_sealed = null, totp_enabled = false, totp_last_step = null
		 where id = $1 and totp_enabled returning email`, userID).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrTOTPOff
	}
	return email, err
}

// ErrTOTPOff means two-step sign-in is already off.
var ErrTOTPOff = errors.New("Two-step sign-in is already off.") //nolint:staticcheck // user-facing sentence

// CreatePasswordLink stores a single-use password token for a person and
// returns the token (kept only as a hash) and the person's email. The
// person's other open links, from an admin or from "Forgot your password?",
// are cancelled, so only the newest one handed out works (issue 46).
func (s *Store) CreatePasswordLink(ctx context.Context, q db.Querier, userID, by uuid.UUID) (token, email string, err error) {
	if err := s.q(q).QueryRow(ctx, `select email from users where id = $1`, userID).Scan(&email); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return "", "", ErrNotFound
		}
		return "", "", err
	}
	if _, err := s.q(q).Exec(ctx, `delete from password_resets where user_id = $1 and used_at is null`, userID); err != nil {
		return "", "", err
	}
	token = NewToken()
	var createdBy any
	if by != uuid.Nil {
		createdBy = by
	}
	_, err = s.q(q).Exec(ctx,
		`insert into password_resets (token_hash, user_id, created_by, expires_at) values ($1, $2, $3, $4)`,
		HashToken(token), userID, createdBy, time.Now().Add(PasswordLinkTTL))
	return token, email, err
}

// NewSelfLink makes a password link for the person with this email, for
// "Forgot your password?". ok is false (and nothing is stored) when no
// account has that email. Earlier unused links this person asked for are
// cancelled; a link an instance admin handed out is left alone.
func (s *Store) NewSelfLink(ctx context.Context, q db.Querier, email string) (token string, u User, ok bool, err error) {
	err = s.q(q).QueryRow(ctx, `select id, email, totp_enabled, is_instance_admin from users where lower(email) = lower($1)`,
		strings.TrimSpace(email)).Scan(&u.ID, &u.Email, &u.TOTPEnabled, &u.InstanceAdmin)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", User{}, false, nil
	}
	if err != nil {
		return "", User{}, false, err
	}
	if _, err := s.q(q).Exec(ctx, `delete from password_resets where user_id = $1 and kind = 'self' and used_at is null`, u.ID); err != nil {
		return "", User{}, false, err
	}
	token = NewToken()
	if _, err := s.q(q).Exec(ctx,
		`insert into password_resets (token_hash, user_id, expires_at, kind) values ($1, $2, $3, 'self')`,
		HashToken(token), u.ID, time.Now().Add(SelfLinkTTL)); err != nil {
		return "", User{}, false, err
	}
	return token, u, true, nil
}

// UsePasswordLink spends a password token and sets the new password hash.
// A link the person asked for arrived by email, so using it proves the
// address is theirs (#11); one an instance admin handed over does not.
// It returns the person; ErrResetLinkInvalid if the token was used or expired.
func (s *Store) UsePasswordLink(ctx context.Context, q db.Querier, token, passwordHash string) (User, error) {
	var userID uuid.UUID
	var kind string
	err := s.q(q).QueryRow(ctx,
		`update password_resets set used_at = now()
		 where token_hash = $1 and used_at is null and expires_at > now() returning user_id, kind`, HashToken(token)).Scan(&userID, &kind)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrResetLinkInvalid
	}
	if err != nil {
		return User{}, err
	}
	var u User
	err = s.q(q).QueryRow(ctx,
		`update users set password_hash = $2,
			email_confirmed_at = case when $3 then coalesce(email_confirmed_at, now()) else email_confirmed_at end
		 where id = $1 returning id, email, totp_enabled, is_instance_admin`,
		userID, passwordHash, kind == "self").Scan(&u.ID, &u.Email, &u.TOTPEnabled, &u.InstanceAdmin)
	return u, err
}

// SetInstanceAdmin turns the instance admin flag on or off. Turning the last
// one off fails with ErrLastInstanceAdmin.
func (s *Store) SetInstanceAdmin(ctx context.Context, q db.Querier, userID uuid.UUID, on bool) (string, error) {
	rows, err := s.q(q).Query(ctx, `select id from users where is_instance_admin for update`)
	if err != nil {
		return "", err
	}
	admins, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return "", err
	}
	if !on && len(admins) == 1 && admins[0] == userID {
		return "", ErrLastInstanceAdmin
	}
	var email string
	err = s.q(q).QueryRow(ctx, `update users set is_instance_admin = $2 where id = $1 returning email`, userID, on).Scan(&email)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return email, err
}
