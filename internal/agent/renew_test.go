package agent

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// testCA is a CA like the control server's, and a client certificate from it.
type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

func newTestCA(t *testing.T) testCA {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "ca"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	return testCA{cert: c, key: key}
}

func (ca testCA) issue(t *testing.T, pub *ecdsa.PublicKey, until time.Time) string {
	t.Helper()
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(time.Now().UnixNano()), Subject: pkix.Name{CommonName: "stackstead-helper:x"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: until, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}, KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, pub, ca.key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// stateWith is a state folder with ca's certificate and a joined pair that
// ends at until.
func stateWith(t *testing.T, ca testCA, until time.Time) string {
	t.Helper()
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, caFile), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.cert.Raw}), 0o644)
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalECPrivateKey(key)
	_ = os.WriteFile(filepath.Join(dir, keyFile), pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: der}), 0o600)
	_ = os.WriteFile(filepath.Join(dir, certFile), []byte(ca.issue(t, &key.PublicKey, until)), 0o644)
	return dir
}

func leafOf(t *testing.T, c tls.Certificate) *x509.Certificate {
	t.Helper()
	l, err := x509.ParseCertificate(c.Certificate[0])
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// #43: renewal is due within proto.RenewBefore of the end, not before.
func TestDueForRenewal(t *testing.T) {
	ca := newTestCA(t)
	now := time.Now()
	soon, _ := loadPair(stateWith(t, ca, now.Add(proto.RenewBefore-time.Hour)))
	later, _ := loadPair(stateWith(t, ca, now.Add(proto.RenewBefore+24*time.Hour)))
	if !dueForRenewal(soon, now) || dueForRenewal(later, now) {
		t.Fatalf("due: soon %v, later %v", dueForRenewal(soon, now), dueForRenewal(later, now))
	}
}

// #43: a renewed pair is saved whole and used from then on; the joined pair
// stays as it was.
func TestRenewalSavedAndPreferred(t *testing.T) {
	ca := newTestCA(t)
	dir := stateWith(t, ca, time.Now().Add(time.Hour))
	key, _, err := newRenewal()
	if err != nil {
		t.Fatal(err)
	}
	until := time.Now().Add(20 * time.Hour)
	if err := saveRenewal(dir, key, ca.issue(t, &key.PublicKey, until), time.Now()); err != nil {
		t.Fatal(err)
	}
	pair, err := loadPair(dir)
	if err != nil {
		t.Fatal(err)
	}
	if l := leafOf(t, pair); !l.NotAfter.Equal(until.Truncate(time.Second)) && l.NotAfter.Sub(until).Abs() > time.Second {
		t.Fatalf("the helper uses a certificate ending %s, want the renewed one (%s)", l.NotAfter, until)
	}
	// The joined pair is the renewed one too (#1067 review): a helper that
	// falls back to it is never refused.
	joined, err := tls.LoadX509KeyPair(filepath.Join(dir, certFile), filepath.Join(dir, keyFile))
	if err != nil {
		t.Fatalf("the joined pair was damaged: %v", err)
	}
	if !leafOf(t, joined).Equal(leafOf(t, pair)) {
		t.Fatal("the joined pair still holds the old certificate, which the control server refuses once the new one is used")
	}
	if _, err := clientTLS(dir, "control.example"); err != nil {
		t.Fatalf("the helper can no longer connect: %v", err)
	}
}

// #43: a certificate for another key, or from another CA, is never saved.
func TestRenewalRefusesAForeignCertificate(t *testing.T) {
	ca := newTestCA(t)
	dir := stateWith(t, ca, time.Now().Add(time.Hour))
	key, _, _ := newRenewal()
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err := saveRenewal(dir, key, ca.issue(t, &other.PublicKey, time.Now().Add(time.Hour)), time.Now()); err == nil {
		t.Fatal("a certificate for another key was saved")
	}
	if err := saveRenewal(dir, key, newTestCA(t).issue(t, &key.PublicKey, time.Now().Add(time.Hour)), time.Now()); err == nil {
		t.Fatal("a certificate from another CA was saved")
	}
	if _, err := os.Stat(filepath.Join(dir, pairFile)); !os.IsNotExist(err) {
		t.Fatal("a refused certificate left a file behind")
	}
}
