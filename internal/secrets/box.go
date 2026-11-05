// Package secrets seals small secrets (TOTP seeds, the CA private key) with the
// control server's master key, using AES-256-GCM.
package secrets

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// ErrTampered means sealed data could not be opened: it was changed, cut short,
// or sealed for a different purpose (associated data).
var ErrTampered = errors.New("secrets: sealed data is damaged or was sealed for another purpose")

const keySize = 32

// Box seals and opens data with one master key.
type Box struct {
	aead cipher.AEAD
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
	return &Box{aead: aead}, nil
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
