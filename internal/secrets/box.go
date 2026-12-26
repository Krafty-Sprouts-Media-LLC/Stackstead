// Package secrets seals small secrets (TOTP seeds, the CA private key) with the
// control server's master key, using AES-256-GCM.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"
)

// ErrTampered means sealed data could not be opened: it was changed, cut short,
// or sealed for a different purpose (associated data).
var ErrTampered = errors.New("secrets: sealed data is damaged or was sealed for another purpose")

const keySize = 32

// Box seals and opens data with one master key.
type Box struct {
	aead   cipher.AEAD
	derive []byte
}

// Derive is 32 bytes only this master key gives for label, the same each
// time: for a secret that is worked out when needed rather than kept. label
// starts with what it is for, so two uses never share one.
func (b *Box) Derive(label string) []byte {
	m := hmac.New(sha256.New, b.derive)
	m.Write([]byte(label))
	return m.Sum(nil)
}

// LoadOrCreateKey reads the 32-byte master key at path, creating it (mode 0600,
// parent directory 0700) if it does not exist yet.
func LoadOrCreateKey(path string) (*Box, error) {
	key, err := os.ReadFile(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		key = make([]byte, keySize)
		if _, err := rand.Read(key); err != nil {
			return nil, fmt.Errorf("generate master key: %w", err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return nil, fmt.Errorf("create master key directory: %w", err)
		}
		if err := os.WriteFile(path, key, 0o600); err != nil {
			return nil, fmt.Errorf("write master key: %w", err)
		}
	case err != nil:
		return nil, fmt.Errorf("read master key: %w", err)
	}
	if len(key) != keySize {
		return nil, fmt.Errorf("master key at %s is %d bytes, want %d: it may be damaged; restore it from the control server backup", path, len(key), keySize)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	// A key of its own for Derive, so the sealing key is used for sealing only.
	sub := hmac.New(sha256.New, key)
	sub.Write([]byte("stackstead: derived secrets"))
	return &Box{aead: aead, derive: sub.Sum(nil)}, nil
}

// Seal encrypts plaintext. aad names what the data is for (for example "totp:<user id>"),
// so sealed data cannot be swapped between purposes. The random nonce is prepended.
func (b *Box) Seal(plaintext []byte, aad string) ([]byte, error) {
	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	return b.aead.Seal(nonce, nonce, plaintext, []byte(aad)), nil
}

// Open decrypts data produced by Seal with the same aad. It returns ErrTampered
// if the data was changed or the aad differs.
func (b *Box) Open(sealed []byte, aad string) ([]byte, error) {
	n := b.aead.NonceSize()
	if len(sealed) < n+b.aead.Overhead() {
		return nil, ErrTampered
	}
	out, err := b.aead.Open(nil, sealed[:n], sealed[n:], []byte(aad))
	if err != nil {
		return nil, ErrTampered
	}
	return out, nil
}

// Forms is how an opened secret may show in a log: itself; a raw key also in
// hex and as the lines of its PEM; a PEM text also line by line, as a log
// that prints it breaks it. Logs mask every form (#1259).
func Forms(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	text := string(b)
	if utf8.Valid(b) && !slices.ContainsFunc([]rune(text), func(r rune) bool { return r < ' ' && r != '\n' && r != '\t' && r != '\r' }) {
		out := []string{text}
		if strings.Contains(text, "-----BEGIN ") {
			for line := range strings.SplitSeq(text, "\n") {
				if line = strings.TrimSpace(line); len(line) >= pemLineMasked && !strings.HasPrefix(line, "-----") {
					out = append(out, line)
				}
			}
		}
		return out
	}
	out := []string{text, hex.EncodeToString(b)}
	enc := base64.StdEncoding.EncodeToString(b)
	for len(enc) > 0 {
		n := min(64, len(enc))
		if n >= pemLineMasked {
			out = append(out, enc[:n])
		}
		enc = enc[n:]
	}
	return out
}

// pemLineMasked is the shortest line of a key's PEM masked on its own: a
// shorter last line is too common a string to hide.
const pemLineMasked = 40
