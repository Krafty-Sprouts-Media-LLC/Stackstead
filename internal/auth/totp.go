// Optional two-step sign-in with authenticator-app codes (TOTP). The secret is
// sealed with the master key before it is stored.
package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// Issuer is the name authenticator apps show.
const Issuer = "Stackstead"

// ErrBadCode means the 6-digit code did not match.
var ErrBadCode = errors.New("That code didn't match. Check the time on your phone and try the newest code.") //nolint:staticcheck // user-facing sentence

// ErrTOTPOn means two-step sign-in is already on, so a new enrolment would
// replace a working authenticator. Turning it off needs the password and a
// current code (POST /me/2fa/disable, #36), or an instance admin's reset.
var ErrTOTPOn = errors.New("Two-step sign-in is already on.") //nolint:staticcheck // user-facing sentence

// TOTP enrols and checks authenticator-app codes.
type TOTP struct {
	box  *secrets.Box
	pool *pgxpool.Pool
}

// NewTOTP returns a TOTP helper.
func NewTOTP(box *secrets.Box, pool *pgxpool.Pool) *TOTP { return &TOTP{box: box, pool: pool} }

func aad(userID uuid.UUID) string { return "totp:" + userID.String() }

// Begin creates a new secret for the person (not active until Confirm) and
// returns the otpauth:// URL for the QR code. It refuses with ErrTOTPOn while
// two-step sign-in is on, checked in the same statement that stores the
// secret, so no caller can switch a working authenticator off (issue 46).
func (t *TOTP) Begin(ctx context.Context, userID uuid.UUID, email string) (string, error) {
	key, err := totp.Generate(totp.GenerateOpts{Issuer: Issuer, AccountName: email})
	if err != nil {
		return "", err
	}
	sealed, err := t.box.Seal([]byte(key.Secret()), aad(userID))
	if err != nil {
		return "", err
	}
	tag, err := t.pool.Exec(ctx,
		`update users set totp_secret_sealed = $2, totp_enabled = false, totp_last_step = null where id = $1 and not totp_enabled`, userID, sealed)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "", ErrTOTPOn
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

var codeOpts = totp.ValidateOpts{Period: 30, Digits: otp.DigitsSix, Algorithm: otp.AlgorithmSHA1}

// check accepts a code from the current 30-second step or one step either
// side, and only if that step is later than the last one this person used, so
// a code can never be used twice. The step is recorded with a conditional
// update, which also makes two simultaneous uses of one code fail.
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
	now := time.Now()
	current := now.Unix() / 30
	for _, step := range []int64{current - 1, current, current + 1} {
		want, err := totp.GenerateCodeCustom(string(secret), time.Unix(step*30, 0), codeOpts)
		if err != nil {
			return false, err
		}
		if subtle.ConstantTimeCompare([]byte(want), []byte(code)) != 1 {
			continue
		}
		tag, err := t.pool.Exec(ctx,
			`update users set totp_last_step = $2 where id = $1 and (totp_last_step is null or totp_last_step < $2)`,
			userID, step)
		if err != nil {
			return false, err
		}
		return tag.RowsAffected() == 1, nil
	}
	return false, nil
}
