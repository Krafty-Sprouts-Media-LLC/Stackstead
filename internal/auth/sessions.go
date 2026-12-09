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

// PassMFA records that the second sign-in step passed and returns the
// session's new token: the token seen before the code (in the browser, on a
// shared machine) stops working, and the session's lifetime starts again
// (issue 46). ErrNoSession if the session ended meanwhile.
func (s *Sessions) PassMFA(ctx context.Context, token string) (string, error) {
	tok := tenancy.NewToken()
	tag, err := s.pool.Exec(ctx,
		`update sessions set token_hash = $2, mfa_passed = true, expires_at = $3 where token_hash = $1 and expires_at > now()`,
		tenancy.HashToken(token), tenancy.HashToken(tok), time.Now().Add(SessionTTL))
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrNoSession
	}
	return tok, nil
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

// EndAccessForUserIn is what a password or two-step reset ends, inside its
// transaction: every session, and every token that acts as the person with
// their full reach (personal and AI-client keys), because a reset usually
// means the account may be known to someone else (#89). Deploy tokens stay:
// each can only start deploys of one app, and ending them on a forgotten
// password would stop every app's deploys from CI. It returns how many
// tokens it ended.
func EndAccessForUserIn(ctx context.Context, q db.Querier, userID uuid.UUID) (int64, error) {
	if err := DeleteAllForUserIn(ctx, q, userID); err != nil {
		return 0, err
	}
	return endKeysIn(ctx, q, userID)
}

// EndAccessForUserExceptIn is EndAccessForUserIn but keeps one session, the
// one whose token is keepToken: the person turning off their own two-step
// sign-in stays signed in where they did it, and everything else that may
// be signed in as them ends (#36).
func EndAccessForUserExceptIn(ctx context.Context, q db.Querier, userID uuid.UUID, keepToken string) (int64, error) {
	if _, err := q.Exec(ctx, `delete from sessions where user_id = $1 and token_hash <> $2`, userID, tenancy.HashToken(keepToken)); err != nil {
		return 0, err
	}
	return endKeysIn(ctx, q, userID)
}

// endKeysIn is the second half of ending someone's access: unused password
// links, and personal and AI-client keys. It returns how many keys ended.
func endKeysIn(ctx context.Context, q db.Querier, userID uuid.UUID) (int64, error) {
	// Other password links not yet used go too: one made before the reset
	// must not set a password after it (#1072 review).
	if _, err := q.Exec(ctx, `delete from password_resets where user_id = $1 and used_at is null`, userID); err != nil {
		return 0, err
	}
	tag, err := q.Exec(ctx, `update api_tokens set revoked_at = now()
		where user_id = $1 and revoked_at is null and scope in ('personal', 'mcp')`, userID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

// SweepExpired deletes what can no longer be used: expired sessions, invites
// never accepted that have expired, and password links past their expiry
// (used or not), and email confirmation codes that expired on an earlier day
// (#1455 item 10; a code of today keeps its row, which counts the day's
// sends). Accepted invites stay, since they say who joined. It returns
// how many rows went (issue 46).
func SweepExpired(ctx context.Context, q db.Querier) (int64, error) {
	var n int64
	for _, stmt := range []string{
		`delete from sessions where expires_at <= now()`,
		`delete from invites where accepted_at is null and expires_at <= now()`,
		`delete from password_resets where expires_at <= now()`,
		`delete from email_confirmations where expires_at <= now() and sends_day < current_date`,
	} {
		tag, err := q.Exec(ctx, stmt)
		if err != nil {
			return n, err
		}
		n += tag.RowsAffected()
	}
	return n, nil
}

// SweepEvery is how often RunSweeper clears expired sign-in records.
const SweepEvery = time.Hour

// RunSweeper calls SweepExpired at start and then every SweepEvery until ctx
// ends. A failure is logged and tried again next time.
func RunSweeper(ctx context.Context, q db.Querier, logf func(string, ...any)) {
	t := time.NewTicker(SweepEvery)
	defer t.Stop()
	for {
		if _, err := SweepExpired(ctx, q); err != nil && ctx.Err() == nil {
			logf("could not clear expired sessions, invites and password links: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
