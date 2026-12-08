package tenancy

// Confirming an address with a code sent to it (#11): for an account made
// from an invitation link that was passed on by hand.

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// EmailCodeTTL is how long a confirmation code works; EmailCodeTries is how
// many wrong codes it survives.
const (
	EmailCodeTTL   = 15 * time.Minute
	EmailCodeTries = 5
)

// ErrEmailCodeInvalid is a code that is wrong, used up or expired.
var ErrEmailCodeInvalid = errors.New("that code is not right, or it has expired; ask for a new one")

// emailCodeHash is the code's stored form. Accepted, not hardened (#1455
// item 11): it is SHA-256 with the person's id, and a 6-digit code has a
// million values, so anyone who can read the database could reverse it. That
// reader can already read the person's session and the confirmed mark itself,
// and the code lives 15 minutes and is replaced by the next one. Only one row
// is kept per person (item 10): a new code replaces the old row, so expired
// rows do not pile up.
func emailCodeHash(user uuid.UUID, code string) []byte {
	return HashToken("email-code|" + user.String() + "|" + code)
}

// NewEmailCode makes the person a new six-digit code, replacing any earlier
// one, and returns it to be emailed. Only its hash is kept.
func (s *Store) NewEmailCode(ctx context.Context, q db.Querier, user uuid.UUID) (string, error) {
	n, err := rand.Int(rand.Reader, big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	code := fmt.Sprintf("%06d", n.Int64())
	// Each new code has its own tries, so the day's codes are capped here,
	// where a restart does not forget them (#1455 item 8).
	tag, err := s.q(q).Exec(ctx, `insert into email_confirmations (user_id, code_hash, expires_at) values ($1, $2, $3)
		on conflict (user_id) do update set code_hash = $2, attempts = 0, created_at = now(), expires_at = $3,
			sends = case when email_confirmations.sends_day = current_date then email_confirmations.sends + 1 else 1 end,
			sends_day = current_date
		where email_confirmations.sends_day <> current_date or email_confirmations.sends < $4`,
		user, emailCodeHash(user, code), time.Now().Add(EmailCodeTTL), EmailCodesPerDay)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrEmailCodesToday
	}
	return code, nil
}

// EmailCodesPerDay is how many confirmation codes a person may be sent in
// a day.
const EmailCodesPerDay = 10

// ErrEmailCodesToday is a person who was sent EmailCodesPerDay codes today.
var ErrEmailCodesToday = errors.New("enough codes were sent today; try again tomorrow, or use the newest code you were sent")

// UseEmailCode confirms the person's address when code is the one they were
// sent. A wrong code counts against it; after EmailCodeTries, or once it has
// expired, it is gone and ErrEmailCodeInvalid is all that is said. Run it in
// a transaction of its own: the count of a wrong try must be saved.
func (s *Store) UseEmailCode(ctx context.Context, q db.Querier, user uuid.UUID, code string) error {
	var hash []byte
	var attempts int
	err := s.q(q).QueryRow(ctx, `select code_hash, attempts from email_confirmations
		where user_id = $1 and expires_at > now() for update`, user).Scan(&hash, &attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrEmailCodeInvalid
	}
	if err != nil {
		return err
	}
	if attempts >= EmailCodeTries || subtle.ConstantTimeCompare(hash, emailCodeHash(user, code)) != 1 {
		if _, err := s.q(q).Exec(ctx, `update email_confirmations set attempts = attempts + 1 where user_id = $1`, user); err != nil {
			return err
		}
		return ErrEmailCodeInvalid
	}
	if _, err := s.q(q).Exec(ctx, `delete from email_confirmations where user_id = $1`, user); err != nil {
		return err
	}
	_, err = s.q(q).Exec(ctx, `update users set email_confirmed_at = coalesce(email_confirmed_at, now()) where id = $1`, user)
	return err
}
