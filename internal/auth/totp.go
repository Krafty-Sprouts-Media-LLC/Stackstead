// Optional two-step sign-in with authenticator-app codes (TOTP). The secret is
// sealed with the master key before it is stored.
package auth

import (
	"context"
	"errors"
	"time"

	"biokpo/internal/secrets"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// Issuer is the name authenticator apps show.
const Issuer = "Biokpo"

// ErrBadCode means the 6-digit code did not match.
var ErrBadCode = errors.New("That code didn't match. Check the time on your phone and try the newest code.") //nolint:staticcheck // user-facing sentence

// TOTP enrols and checks authenticator-app codes.
type TOTP struct {
	box  *secrets.Box
	pool *pgxpool.Pool
}

// NewTOTP returns a TOTP helper.
func NewTOTP(box *secrets.Box, pool *pgxpool.Pool) *TOTP { return &TOTP{box: box, pool: pool} }

func aad(userID uuid.UUID) string { return "totp:" + userID.String() }

// Begin creates a new secret for the person (not active until Confirm) and
// returns the otpauth:// URL for the QR code.
func (t *TOTP) Begin(ctx context.Context, userID uuid.UUID, email string) (string, error) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: Issuer, AccountName: email})
	if err != nil {
		return "", err
	}
	sealed, err := t.box.Seal([]byte(key.Secret()), aad(userID))
	if err != nil {
		return "", err
	}
	if _, err := t.pool.Exec(ctx,
		`update users set totp_secret_sealed = $2, totp_enabled = false where id = $1`, userID, sealed); err != nil {
		return "", err
	}
	return key.URL(), nil
}

// Confirm turns two-step sign-in on once the person proves their app works.
func (t *TOTP) Confirm(ctx context.Context, userID uuid.UUID, code string) error {
	ok, err := t.check(ctx, userID, code)
	if err != nil {
		return err
	}
	if !ok {
		return ErrBadCode
	}
	_, err = t.pool.Exec(ctx, `update users set totp_enabled = true where id = $1`, userID)
	return err
}

// Verify checks a code at sign-in, allowing one 30-second step of clock drift.
func (t *TOTP) Verify(ctx context.Context, userID uuid.UUID, code string) (bool, error) {
	return t.check(ctx, userID, code)
}

func (t *TOTP) check(ctx context.Context, userID uuid.UUID, code string) (bool, error) {
	var sealed []byte
	if err := t.pool.QueryRow(ctx, `select totp_secret_sealed from users where id = $1`, userID).Scan(&sealed); err != nil {
		return false, err
	}
	if len(sealed) == 0 {
		return false, ErrBadCode
	}
	secret, err := t.box.Open(sealed, aad(userID))
	if err != nil {
		return false, err
	}
	return totp.ValidateCustom(code, string(secret), time.Now(), totp.ValidateOpts{
		Period: 30, Skew: 1, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1,
	})
}
