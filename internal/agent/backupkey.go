// The helper's backup key pair: separate from its TLS key (a key that signs
// TLS should not also decrypt), made at join or, for helpers that joined
// before backups existed, at start. Each workspace's backup key is wrapped to
// its public half (internal/keywrap), so only this helper can open its copy.
package agent

import (
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
)

// backupKeyFile holds the private half, PKCS#8 in PEM, readable only by root.
const backupKeyFile = "backup.key"

// LoadOrCreateBackupKey returns the helper's backup key pair from dir, making
// and saving it the first time.
func LoadOrCreateBackupKey(dir string) (*ecdh.PrivateKey, error) {
	b, err := os.ReadFile(filepath.Join(dir, backupKeyFile))
	if err == nil {
		blk, _ := pem.Decode(b)
		if blk == nil {
			return nil, fmt.Errorf("%s is damaged", backupKeyFile)
		}
		k, err := x509.ParsePKCS8PrivateKey(blk.Bytes)
		if err != nil {
			return nil, fmt.Errorf("%s is damaged: %w", backupKeyFile, err)
		}
		// PKCS#8 reads an EC key back as ECDSA; it converts to ECDH.
		ec, ok := k.(*ecdsa.PrivateKey)
		if !ok || ec.Curve != elliptic.P256() {
			return nil, fmt.Errorf("%s does not hold a P-256 key", backupKeyFile)
		}
		return ec.ECDH()
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	priv, err := keywrap.NewPair()
	if err != nil {
		return nil, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		return nil, err
	}
	if err := writeFile(dir, backupKeyFile, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), 0o600); err != nil {
		return nil, err
	}
	return priv, nil
}
