// Password hashing with argon2id, stored in the standard PHC string format.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// argon2id parameters: 64 MiB memory, 3 passes, 2 lanes, 32-byte key, 16-byte salt.
const (
	argonMemory  = 64 * 1024
	argonTime    = 3
	argonThreads = 2
	argonKeyLen  = 32
	saltLen      = 16
	minPassword  = 12
)

// ErrPasswordTooShort is shown to people as-is.
var ErrPasswordTooShort = errors.New("Use at least 12 characters. A short sentence works well.") //nolint:staticcheck // user-facing sentence

// ValidatePassword checks the password rules: at least 12 characters.
func ValidatePassword(pw string) error {
	if utf8.RuneCountInString(pw) < minPassword {
		return ErrPasswordTooShort
	}
	return nil
}

// ErrBusy is returned when every password-hashing slot stayed taken for
// hashWait: the request is answered "busy, try again" instead of starting one
// more 64 MiB hash (#45).
var ErrBusy = errors.New("Signing in is busy right now. Try again in a few seconds.") //nolint:staticcheck // user-facing sentence

// hashSlots bounds the password hashes run at once: each takes 64 MiB, so a
// flood of sign-ins, resets or made-up emails before anyone is signed in
// could otherwise exhaust the control server's memory (#45). Four is 256 MiB
// at most, and still several sign-ins a second.
var hashSlots = make(chan struct{}, 4)

// hashWait is how long a hash waits for a slot before ErrBusy.
var hashWait = 10 * time.Second

// knownSlot is one more slot, only for a sign-in from an address its account
// signed in from before: a flood of strangers filling hashSlots cannot keep
// the owner out of their own dashboard (#1073 review).
var knownSlot = make(chan struct{}, 1)

// takeHashSlot waits up to hashWait for a slot, and returns its release.
func takeHashSlot() (func(), error) { return takeSlot(false) }

// takeSlot is takeHashSlot; known may also take knownSlot.
func takeSlot(known bool) (func(), error) {
	t := time.NewTimer(hashWait)
	defer t.Stop()
	var reserved chan struct{}
	if known {
		reserved = knownSlot
	}
	select {
	case hashSlots <- struct{}{}:
		return func() { <-hashSlots }, nil
	case reserved <- struct{}{}: // a nil channel is never ready
		return func() { <-reserved }, nil
	case <-t.C:
		return nil, ErrBusy
	}
}

// HashPassword returns an argon2id hash like $argon2id$v=19$m=65536,t=3,p=2$salt$key.
func HashPassword(pw string) (string, error) {
	release, err := takeHashSlot()
	if err != nil {
		return "", err
	}
	defer release()
	salt := make([]byte, saltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	enc := base64.RawStdEncoding
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, argonMemory, argonTime, argonThreads, enc.EncodeToString(salt), enc.EncodeToString(key)), nil
}

// VerifyPassword reports whether pw matches hash, comparing in constant time.
func VerifyPassword(hash, pw string) (bool, error) { return VerifyPasswordFrom(hash, pw, false) }

// VerifyPasswordFrom is VerifyPassword for a sign-in; known says the
// address is one the account signed in from before, which may use the
// reserved slot when every other is taken (#1073 review).
func VerifyPasswordFrom(hash, pw string, known bool) (bool, error) {
	parts := strings.Split(hash, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("password hash is not argon2id")
	}
	var version int
	var m uint32
	var t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
		return false, errors.New("unsupported argon2 version")
	}
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false, errors.New("password hash parameters are damaged")
	}
	enc := base64.RawStdEncoding
	salt, err := enc.DecodeString(parts[4])
	if err != nil {
		return false, errors.New("password hash salt is damaged")
	}
	want, err := enc.DecodeString(parts[5])
	if err != nil {
		return false, errors.New("password hash key is damaged")
	}
	release, err := takeSlot(known)
	if err != nil {
		return false, err
	}
	defer release()
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	return subtle.ConstantTimeCompare(got, want) == 1, nil
}
