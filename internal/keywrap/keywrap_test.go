// Tests for wrapping a key to a P-256 public key: it opens with the right
// private key only, refuses changed bytes, and matches a fixed vector the
// browser's WebCrypto code also opens (web/src/lib/keywrap.test.ts).
package keywrap_test

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"encoding/json"
	"flag"
	"os"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
)

// webVector is the browser test's copy of the vector.
const webVector = "../../web/src/lib/testdata/keywrap-vector.json"

var update = flag.Bool("update", false, "write testdata/vector.json")

func TestWrapUnwrap(t *testing.T) {
	priv, err := keywrap.NewPair()
	if err != nil {
		t.Fatal(err)
	}
	secret := bytes.Repeat([]byte{7}, 32)
	w, err := keywrap.Wrap(priv.PublicKey(), secret)
	if err != nil {
		t.Fatal(err)
	}
	if len(w) != 65+12+32+16 {
		t.Fatalf("wrapped length = %d, want %d", len(w), 65+12+32+16)
	}
	got, err := keywrap.Unwrap(priv, w)
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("unwrap = %x, %v", got, err)
	}
}

func TestUnwrapWrongKeyFails(t *testing.T) {
	a, _ := keywrap.NewPair()
	b, _ := keywrap.NewPair()
	w, _ := keywrap.Wrap(a.PublicKey(), []byte("secret-secret-secret-secret-1234"))
	if _, err := keywrap.Unwrap(b, w); err == nil {
		t.Fatal("unwrapped with the wrong key")
	}
}

func TestUnwrapTamperedFails(t *testing.T) {
	a, _ := keywrap.NewPair()
	w, _ := keywrap.Wrap(a.PublicKey(), []byte("secret-secret-secret-secret-1234"))
	for _, i := range []int{0, 70, len(w) - 1} {
		c := bytes.Clone(w)
		c[i] ^= 1
		if _, err := keywrap.Unwrap(a, c); err == nil {
			t.Fatalf("unwrapped with byte %d changed", i)
		}
	}
	if _, err := keywrap.Unwrap(a, w[:40]); err == nil {
		t.Fatal("unwrapped a short input")
	}
}

func TestParsePublic(t *testing.T) {
	a, _ := keywrap.NewPair()
	p, err := keywrap.ParsePublic(a.PublicKey().Bytes())
	if err != nil || !p.Equal(a.PublicKey()) {
		t.Fatalf("parse = %v", err)
	}
	if _, err := keywrap.ParsePublic([]byte("short")); err == nil {
		t.Fatal("parsed a bad key")
	}
}

// vector is shared with the browser test: a private key as JWK, a wrapped
// secret and the secret, base64url without padding.
type vector struct {
	JWK     map[string]string `json:"jwk"`
	Public  string            `json:"public"`
	Wrapped string            `json:"wrapped"`
	Secret  string            `json:"secret"`
}

func TestKnownVector(t *testing.T) {
	b64 := base64.RawURLEncoding
	if *update {
		priv, _ := keywrap.NewPair()
		pub := priv.PublicKey().Bytes()
		secret := bytes.Repeat([]byte{0x5a}, 32)
		w, _ := keywrap.Wrap(priv.PublicKey(), secret)
		v := vector{
			JWK:     map[string]string{"kty": "EC", "crv": "P-256", "x": b64.EncodeToString(pub[1:33]), "y": b64.EncodeToString(pub[33:]), "d": b64.EncodeToString(priv.Bytes())},
			Public:  b64.EncodeToString(pub),
			Wrapped: b64.EncodeToString(w),
			Secret:  b64.EncodeToString(secret),
		}
		out, _ := json.MarshalIndent(v, "", "\t")
		for _, path := range []string{"testdata/vector.json", webVector} {
			if err := os.WriteFile(path, append(out, '\n'), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	raw, err := os.ReadFile("testdata/vector.json")
	if err != nil {
		t.Fatal(err)
	}
	if web, err := os.ReadFile(webVector); err != nil || !bytes.Equal(web, raw) {
		t.Fatalf("%s must equal testdata/vector.json (run with -update): %v", webVector, err)
	}
	var v vector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	d, _ := b64.DecodeString(v.JWK["d"])
	priv, err := ecdh.P256().NewPrivateKey(d)
	if err != nil {
		t.Fatal(err)
	}
	w, _ := b64.DecodeString(v.Wrapped)
	want, _ := b64.DecodeString(v.Secret)
	got, err := keywrap.Unwrap(priv, w)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("vector: %x, %v", got, err)
	}
}
