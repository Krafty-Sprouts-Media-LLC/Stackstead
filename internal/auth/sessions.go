// Browser sessions: random tokens in a cookie, stored only as SHA-256 hashes.
package auth

import (
	"context"
	"errors"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// CookieName is the session cookie's name.
const CookieName = "stackstead_session"

// SessionTTL is how long a session lasts.
const SessionTTL = 14 * 24 * time.Hour

// ErrNoSession means the token is unknown or expired.
var ErrNoSession = errors.New("not signed in")

// Session is a signed-in browser.
type Session struct {
	UserID    uuid.UUID
	MFAPassed bool
	ExpiresAt time.Time
}

// Sessions stores sessions.
type Sessions struct {
	pool *pgxpool.Pool
}

// NewSessions returns a Sessions store.
func NewSessions(pool *pgxpool.Pool) *Sessions { return &Sessions{pool: pool} }

// Create starts a session and returns its secret token.
func (s *Sessions) Create(ctx context.Context, userID uuid.UUID, mfaPassed bool) (string, error) {
	tok := tenancy.NewToken()
	_, err := s.pool.Exec(ctx,
		`insert into sessions (token_hash, user_id, mfa_passed, expires_at) values ($1, $2, $3, $4)`,
		tenancy.HashToken(tok), userID, mfaPassed, time.Now().Add(SessionTTL))
	return tok, err
}

// Lookup returns the live session for token, or ErrNoSession.
func (s *Sessions) Lookup(ctx context.Context, token string) (Session, error) {
	var x Session
	err := s.pool.QueryRow(ctx,
		`select user_id, mfa_passed, expires_at from sessions where token_hash = $1 and expires_at > now()`,
		tenancy.HashToken(token)).Scan(&x.UserID, &x.MFAPassed, &x.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrNoSession
	}
	return x, err
}

// MarkMFA records that the second sign-in step passed.
func (s *Sessions) MarkMFA(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `update sessions set mfa_passed = true where token_hash = $1`, tenancy.HashToken(token))
	return err
}

// Delete signs one session out.
func (s *Sessions) Delete(ctx context.Context, token string) error {
	_, err := s.pool.Exec(ctx, `delete from sessions where token_hash = $1`, tenancy.HashToken(token))
	return err
}

// DeleteAllForUser signs a person out everywhere.
func (s *Sessions) DeleteAllForUser(ctx context.Context, userID uuid.UUID) error {
	_, err := s.pool.Exec(ctx, `delete from sessions where user_id = $1`, userID)
	return err
}

// DeleteAllForUserIn signs a person out everywhere inside a transaction (q),
// so it commits or rolls back together with the change that requires it.
func DeleteAllForUserIn(ctx context.Context, q db.Querier, userID uuid.UUID) error {
	_, err := q.Exec(ctx, `delete from sessions where user_id = $1`, userID)
	return err
}
