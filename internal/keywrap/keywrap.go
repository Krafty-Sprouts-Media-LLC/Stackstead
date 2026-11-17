// Package keywrap encrypts a small secret (the workspace's backup key) to a
// P-256 public key, so only the holder of the matching private key can open
// it: each helper, or a browser showing the recovery key. The control server
// stores and relays wrapped copies and can't open them.
//
// The format is fixed, and web/src/lib/keywrap.ts opens it with WebCrypto:
//
//	ephemeral public key (65 bytes, uncompressed) || nonce (12) || AES-256-GCM ciphertext
//
// The AES key is HKDF-SHA256 over the ECDH shared secret, with an empty salt
// and the info "stackstead backup key v1"; the recipient's 65-byte public key
// is the additional data, so a wrap made for one key can't pass for another's.
package keywrap

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"errors"
)

const (
	info     = "stackstead backup key v1"
	pubLen   = 65
	nonceLen = 12
	overhead = 16
)

// ErrWrapped means a wrapped key could not be opened: it was changed, cut
// short, or wrapped for another key.
var ErrWrapped = errors.New("keywrap: the wrapped key is damaged or was made for another key")

// NewPair makes a P-256 key pair.
func NewPair() (*ecdh.PrivateKey, error) {
	return ecdh.P256().GenerateKey(rand.Reader)
}

// ParsePublic reads a 65-byte uncompressed P-256 public key.
func ParsePublic(raw []byte) (*ecdh.PublicKey, error) {
	return ecdh.P256().NewPublicKey(raw)
}

func aead(shared, to []byte) (cipher.AEAD, error) {
	key, err := hkdf.Key(sha256.New, shared, nil, info, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Wrap encrypts secret to the public key to.
func Wrap(to *ecdh.PublicKey, secret []byte) ([]byte, error) {
	eph, err := NewPair()
	if err != nil {
		return nil, err
	}
	shared, err := eph.ECDH(to)
	if err != nil {
		return nil, err
	}
	g, err := aead(shared, to.Bytes())
	if err != nil {
		return nil, err
	}
	out := make([]byte, 0, pubLen+nonceLen+len(secret)+overhead)
	out = append(out, eph.PublicKey().Bytes()...)
	nonce := make([]byte, nonceLen)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	out = append(out, nonce...)
	return g.Seal(out, nonce, secret, to.Bytes()), nil
}

// Unwrap opens a wrapped secret with the recipient's private key.
func Unwrap(priv *ecdh.PrivateKey, wrapped []byte) ([]byte, error) {
	if len(wrapped) < pubLen+nonceLen+overhead {
		return nil, ErrWrapped
	}
	eph, err := ParsePublic(wrapped[:pubLen])
	if err != nil {
		return nil, ErrWrapped
	}
	shared, err := priv.ECDH(eph)
	if err != nil {
		return nil, ErrWrapped
	}
	to := priv.PublicKey().Bytes()
	g, err := aead(shared, to)
	if err != nil {
		return nil, err
	}
	nonce := wrapped[pubLen : pubLen+nonceLen]
	out, err := g.Open(nil, nonce, wrapped[pubLen+nonceLen:], to)
	if err != nil {
		return nil, ErrWrapped
	}
	return out, nil
}
