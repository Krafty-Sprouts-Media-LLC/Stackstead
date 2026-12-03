// Tests for the forms a secret takes in a log (#1259): text as it is, a raw
// key also in hex and as the lines of its PEM, and a PEM text's own lines.
package secrets

import (
	"encoding/base64"
	"encoding/hex"
	"slices"
	"strings"
	"testing"
)

func TestForms(t *testing.T) {
	if got := Forms([]byte("r2-secret")); !slices.Equal(got, []string{"r2-secret"}) {
		t.Fatalf("text = %q", got)
	}
	key := make([]byte, 121)
	for i := range key {
		key[i] = byte(i * 7)
	}
	got := Forms(key)
	line := base64.StdEncoding.EncodeToString(key)[:64]
	if !slices.Contains(got, hex.EncodeToString(key)) || !slices.Contains(got, line) {
		t.Fatalf("a raw key's forms = %q, want its hex and its PEM lines", got)
	}
	body := strings.Repeat("A", 64)
	pemText := "-----BEGIN " + "RSA PRIVATE KEY-----\n" + body + "\n" + strings.Repeat("B", 64) + "\nCCCC\n-----END RSA PRIVATE KEY-----\n"
	if got := Forms([]byte(pemText)); !slices.Contains(got, body) || !slices.Contains(got, pemText) || slices.Contains(got, "CCCC") {
		t.Fatalf("a PEM's forms = %q, want it whole and its long lines", got)
	}
}
