package domains_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

// #106: certificates and keys are kept per workspace. A certificate one
// workspace obtained for a name is never handed to another workspace that
// asks for the same name.
func TestACMEStorageIsPerWorkspace(t *testing.T) {
	dir := t.TempDir()
	a, b := uuid.New(), uuid.New()
	const name = "shop.example.com"

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(80 * 24 * time.Hour)}
	der, _ := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	kd, _ := x509.MarshalECPrivateKey(key)
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kd})

	// Workspace a obtained a certificate for name before.
	cfg := certmagic.NewDefault()
	issuerKey := certmagic.NewACMEIssuer(cfg, certmagic.ACMEIssuer{CA: certmagic.LetsEncryptStagingCA}).IssuerKey()
	st := &certmagic.FileStorage{Path: dir + "/dns01/" + a.String()}
	ctx := context.Background()
	if err := st.Store(ctx, certmagic.StorageKeys.SiteCert(issuerKey, name), certPEM); err != nil {
		t.Fatal(err)
	}
	if err := st.Store(ctx, certmagic.StorageKeys.SitePrivateKey(issuerKey, name), keyPEM); err != nil {
		t.Fatal(err)
	}

	acme := domains.ACME{DataDir: dir, Email: "ops@example.com", Staging: true}
	got, _, _, err := acme.Obtain(ctx, a, "token", []string{name})
	if err != nil || string(got) != string(certPEM) {
		t.Fatalf("workspace a does not get its own stored certificate back: %v", err)
	}
	// Workspace b asks for the same name: it must not get a's certificate.
	// With no real token it cannot obtain one, so it fails; it never reuses.
	bctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if got, k, _, err := acme.Obtain(bctx, b, "token", []string{name}); err == nil || string(got) == string(certPEM) || string(k) == string(keyPEM) {
		t.Fatalf("workspace b was handed workspace a's certificate (err %v)", err)
	}
}
