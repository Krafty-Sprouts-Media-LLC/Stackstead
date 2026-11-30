// A helper renews its client certificate before it expires (#43). Issued for
// 90 days and never renewed, every helper would fail its handshake after
// that and its server would go offline for good. Within proto.RenewBefore of
// the expiry, a connected helper makes a new key, asks the control server
// to sign it, checks the certificate it gets back, and saves key and
// certificate together, whole or not at all. The next connection uses them.
package agent

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// pairFile holds a renewed key and certificate in one file, so the two are
// replaced together. It is preferred over keyFile and certFile, which the
// join wrote and which stay as they were.
const pairFile = "agent.pem"

// loadPair is the helper's client key and certificate: the renewed pair
// when there is one that loads, else the pair the join wrote.
func loadPair(dir string) (tls.Certificate, error) {
	if b, err := os.ReadFile(filepath.Join(dir, pairFile)); err == nil {
		if c, err := tls.X509KeyPair(b, b); err == nil {
			return c, nil
		}
	}
	return tls.LoadX509KeyPair(filepath.Join(dir, certFile), filepath.Join(dir, keyFile))
}

// dueForRenewal reports whether cert expires within proto.RenewBefore of now.
func dueForRenewal(cert tls.Certificate, now time.Time) bool {
	if len(cert.Certificate) == 0 {
		return false
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return false
	}
	return leaf.NotAfter.Sub(now) < proto.RenewBefore
}

// newRenewal is a new key and the request to sign it.
func newRenewal() (*ecdsa.PrivateKey, proto.Renew, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, proto.Renew{}, err
	}
	csrDER, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return nil, proto.Renew{}, err
	}
	return key, proto.Renew{CSRPEM: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: csrDER}))}, nil
}

// saveRenewal checks the certificate the control server sent, that it is for
// key, from the saved CA, for a client, and valid now, then saves both in
// pairFile in one step.
func saveRenewal(dir string, key *ecdsa.PrivateKey, certPEM string, now time.Time) error {
	block, _ := pem.Decode([]byte(certPEM))
	if block == nil || block.Type != "CERTIFICATE" {
		return errors.New("the renewed certificate could not be read")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return fmt.Errorf("the renewed certificate could not be read: %w", err)
	}
	pub, ok := leaf.PublicKey.(*ecdsa.PublicKey)
	if !ok || !pub.Equal(&key.PublicKey) {
		return errors.New("the renewed certificate is not for this helper's new key")
	}
	caPEM, err := os.ReadFile(filepath.Join(dir, caFile))
	if err != nil {
		return err
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		return errors.New("the saved control server certificate is damaged")
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, CurrentTime: now, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}}); err != nil {
		return fmt.Errorf("the renewed certificate is not from this control server: %w", err)
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	var b bytes.Buffer
	_ = pem.Encode(&b, block)
	_ = pem.Encode(&b, &pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if _, err := tls.X509KeyPair(b.Bytes(), b.Bytes()); err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := writeSynced(filepath.Join(dir, pairFile), b.Bytes(), 0o600); err != nil {
		return err
	}
	// The joined pair is replaced too, key first: once the helper connects
	// with the new certificate the old one is refused for good, so a helper
	// that falls back to these files (agent.pem damaged, an older helper
	// version brought back, an older backup of the folder) must find the new
	// pair there, not one the control server no longer accepts (#1067 review).
	// agent.pem, already whole, is what loads in between.
	if err := writeSynced(filepath.Join(dir, keyFile), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600); err != nil {
		return err
	}
	return writeSynced(filepath.Join(dir, certFile), pem.EncodeToMemory(block), 0o644)
}
