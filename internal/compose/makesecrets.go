// Secrets an import makes for the file (#746): a required secret the file
// asks for, such as ${APP_KEY} or ${DB_PASSWORD} with no default, is made at
// random in the format the app reads, so the person does not have to make
// it on their own computer and paste it in.
package compose

import (
	"crypto/rand"
	"encoding/base64"
	"math/big"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// Kinds of secret an import can make.
const (
	// KindAppKey is Laravel's APP_KEY: "base64:" and 32 random bytes.
	KindAppKey = "app-key"
	// KindPassword is 48 random letters and digits, as Add an app makes them.
	KindPassword = "password"
)

// madePasswordLen is how long a made password is.
const madePasswordLen = 48

// letters are the characters a made password uses. Letters and digits only:
// many apps put a password into a URL or a connection string.
const letters = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// PlannedSecret is a secret the import makes. Its value is never in a plan.
type PlannedSecret struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// secretKind says how a required variable's secret is made, or "" when the
// variable is not a secret (it is then left for the person to set).
func secretKind(name string) string {
	if !variables.LooksSecret(name) {
		return ""
	}
	if name == "APP_KEY" {
		return KindAppKey
	}
	return KindPassword
}

// MakeSecret returns a new random secret of the given kind.
func MakeSecret(kind string) (string, error) {
	switch kind {
	case KindAppKey:
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		return "base64:" + base64.StdEncoding.EncodeToString(b), nil
	case KindPassword:
		var sb strings.Builder
		max := big.NewInt(int64(len(letters)))
		for range madePasswordLen {
			// Uniform choice: a plain modulo would favour the first characters.
			i, err := rand.Int(rand.Reader, max)
			if err != nil {
				return "", err
			}
			sb.WriteByte(letters[i.Int64()])
		}
		return sb.String(), nil
	}
	return "", nil
}
