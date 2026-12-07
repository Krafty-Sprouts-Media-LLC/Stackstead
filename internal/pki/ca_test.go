// Tests for the internal CA, helper certificates and helper-port TLS.
package pki_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newCA(t *testing.T) (*pki.CA, *pgxpool.Pool, *secrets.Box) {
	t.Helper()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	ca, err := pki.LoadOrCreateCA(context.Background(), pool, box)
	if err != nil {
		t.Fatal(err)
	}
	return ca, pool, box
}

func csr(t *testing.T, dnsNames ...string) ([]byte, *ecdsa.PrivateKey) {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: "evil-admin"}, DNSNames: dnsNames,
	}, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}), key
}

func parse(t *testing.T, certPEM []byte) *x509.Certificate {
	t.Helper()
	b, _ := pem.Decode(certPEM)
	c, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCA_PersistsAcrossLoads(t *testing.T) {
	ca, pool, box := newCA(t)
	again, err := pki.LoadOrCreateCA(context.Background(), pool, box)
	if err != nil || again.Fingerprint() != ca.Fingerprint() {
		t.Fatalf("second load fingerprint %s vs %s, %v", again.Fingerprint(), ca.Fingerprint(), err)
	}
	if len(ca.Fingerprint()) != 64 || strings.ToLower(ca.Fingerprint()) != ca.Fingerprint() {
		t.Fatalf("fingerprint %q is not lowercase hex sha256", ca.Fingerprint())
	}
	if c := parse(t, ca.CertPEM()); !c.IsCA || c.Subject.CommonName != "Stackstead internal CA" {
		t.Fatalf("CA cert = %+v", c.Subject)
	}
}

func TestCA_KeySealed(t *testing.T) {
	_, pool, _ := newCA(t)
	var sealed []byte
	if err := pool.QueryRow(context.Background(), "select ca_key_sealed from instance where id = 1").Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	if len(sealed) == 0 || strings.Contains(string(sealed), "PRIVATE KEY") {
		t.Fatal("CA key is not sealed at rest")
	}
}

func TestSignHelperCSR_CNAndClientAuth(t *testing.T) {
	ca, _, _ := newCA(t)
	id := uuid.New()
	req, _ := csr(t)
	certPEM, serial, err := ca.SignHelperCSR(req, id, 90*24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	c := parse(t, certPEM)
	if c.Subject.CommonName != "helper:"+id.String() || serial == "" || c.SerialNumber.Text(16) != serial {
		t.Fatalf("cert CN=%q serial=%q/%s", c.Subject.CommonName, serial, c.SerialNumber.Text(16))
	}
	if len(c.ExtKeyUsage) != 1 || c.ExtKeyUsage[0] != x509.ExtKeyUsageClientAuth || c.IsCA {
		t.Fatalf("usage = %v isCA=%v", c.ExtKeyUsage, c.IsCA)
	}
	if d := time.Until(c.NotAfter); d < 89*24*time.Hour || d > 91*24*time.Hour {
		t.Fatalf("valid for %v", d)
	}
	got, err := pki.ServerIDFromCert(c)
	if err != nil || got != id {
		t.Fatalf("ServerIDFromCert = %v, %v", got, err)
	}
}

func TestSignHelperCSR_IgnoresRequestedSANs(t *testing.T) {
	ca, _, _ := newCA(t)
	req, _ := csr(t, "control.example.com", "bank.example")
	certPEM, _, err := ca.SignHelperCSR(req, uuid.New(), time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if c := parse(t, certPEM); len(c.DNSNames) != 0 || len(c.IPAddresses) != 0 {
		t.Fatalf("requested names copied into cert: %v %v", c.DNSNames, c.IPAddresses)
	}
}

func TestSignHelperCSR_RejectsGarbage(t *testing.T) {
	ca, _, _ := newCA(t)
	if _, _, err := ca.SignHelperCSR([]byte("not a csr"), uuid.New(), time.Hour); err == nil {
		t.Fatal("want error for garbage CSR")
	}
}

func TestServerIDFromCert_RejectsOtherCN(t *testing.T) {
	if _, err := pki.ServerIDFromCert(&x509.Certificate{Subject: pkix.Name{CommonName: "evil-admin"}}); err == nil {
		t.Fatal("want error for a non-helper certificate")
	}
}

// verifiedChains starts a helper-port TLS server and reports how many verified
// client chains the server saw for the given client certificate.
func verifiedChains(t *testing.T, ca *pki.CA, client tls.Certificate) int {
	t.Helper()
	cfg, err := ca.HelperPortTLS([]string{"127.0.0.1", "control.test"})
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, map[bool]string{true: "verified", false: "unverified"}[len(r.TLS.VerifiedChains) > 0])
	}))
	srv.TLS = cfg
	srv.StartTLS()
	defer srv.Close()

	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca.CertPEM())
	c := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs: roots, Certificates: []tls.Certificate{client}, MinVersion: tls.VersionTLS13,
	}}}
	res, err := c.Get(srv.URL)
	if err != nil {
		// The handshake itself was refused (Go rejects a presented client
		// certificate it cannot verify, even with VerifyClientCertIfGiven).
		return -1
	}
	defer func() { _ = res.Body.Close() }()
	body, _ := io.ReadAll(res.Body)
	if string(body) == "verified" {
		return 1
	}
	return 0
}

func TestHelperPortTLS_AcceptsSignedClientRejectsForeign(t *testing.T) {
	ca, _, _ := newCA(t)
	req, key := csr(t)
	certPEM, _, _ := ca.SignHelperCSR(req, uuid.New(), time.Hour)
	good := tls.Certificate{Certificate: [][]byte{parse(t, certPEM).Raw}, PrivateKey: key}
	if n := verifiedChains(t, ca, good); n != 1 {
		t.Fatal("certificate signed by our CA was not verified")
	}

	other, _, _ := newCA(t) // a different installation's CA
	req2, key2 := csr(t)
	foreignPEM, _, _ := other.SignHelperCSR(req2, uuid.New(), time.Hour)
	foreign := tls.Certificate{Certificate: [][]byte{parse(t, foreignPEM).Raw}, PrivateKey: key2}
	if n := verifiedChains(t, ca, foreign); n != -1 {
		t.Fatalf("certificate from a foreign CA: result %d, want the handshake refused (-1)", n)
	}
}

func TestHelperPortTLS_ServerCertCoversHosts(t *testing.T) {
	ca, _, _ := newCA(t)
	cfg, err := ca.HelperPortTLS([]string{"control.test", "49.12.188.31"})
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(cfg.Certificates[0].Certificate[0])
	if err := leaf.VerifyHostname("control.test"); err != nil {
		t.Fatal(err)
	}
	if !leaf.IPAddresses[0].Equal(net.ParseIP("49.12.188.31")) {
		t.Fatalf("IPs = %v", leaf.IPAddresses)
	}
	if cfg.MinVersion != tls.VersionTLS13 || cfg.ClientAuth != tls.VerifyClientCertIfGiven {
		t.Fatalf("tls config min=%x clientAuth=%v", cfg.MinVersion, cfg.ClientAuth)
	}
}

// When the control server moves to its own domain, the helper port's
// certificate is issued again for the new host while the old one stays valid,
// with no restart (issue 882). Moving back works the same way.
func TestHelperPortTLSFor_ReissuesWhenTheHostsChange(t *testing.T) {
	ca, _, _ := newCA(t)
	hosts := []string{"old.example.net"}
	cfg, err := ca.HelperPortTLSFor(func() []string { return hosts })
	if err != nil {
		t.Fatal(err)
	}
	leaf := func(host string) *x509.Certificate {
		cc, err := cfg.GetConfigForClient(&tls.ClientHelloInfo{ServerName: host})
		if err != nil {
			t.Fatal(err)
		}
		l, _ := x509.ParseCertificate(cc.Certificates[0].Certificate[0])
		return l
	}
	serves := func(host string) bool {
		return leaf(host).VerifyHostname(host) == nil
	}
	if !serves("old.example.net") || serves("panel.example.com") {
		t.Fatal("before the move the certificate must cover the old host only")
	}
	hosts = []string{"panel.example.com", "old.example.net"}
	if !serves("panel.example.com") || !serves("old.example.net") {
		t.Fatal("after the move the certificate must cover the new host and keep the old one")
	}
	// Still signed by our CA, so a pinned helper accepts it.
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca.CertPEM())
	if _, err := leaf("").Verify(x509.VerifyOptions{Roots: roots, DNSName: "panel.example.com"}); err != nil {
		t.Fatalf("new certificate does not verify against the CA: %v", err)
	}
	hosts = []string{"old.example.net", "panel.example.com"}
	if !serves("old.example.net") || !serves("panel.example.com") {
		t.Fatal("after moving back the certificate must still cover both")
	}
}

func TestHelperPortTLSFor_KeepsTheCertificateWhileHostsStay(t *testing.T) {
	ca, _, _ := newCA(t)
	cfg, _ := ca.HelperPortTLSFor(func() []string { return []string{"a.example.net"} })
	a, _ := cfg.GetConfigForClient(&tls.ClientHelloInfo{})
	b, _ := cfg.GetConfigForClient(&tls.ClientHelloInfo{})
	if string(a.Certificates[0].Certificate[0]) != string(b.Certificates[0].Certificate[0]) {
		t.Fatal("the certificate was issued again though nothing changed")
	}
}

// #546: the forwarded leg's certificate is checked against the CA alone,
// for the server's own name, and the cache gives the same one again.
func TestServerCertPEM_VerifiesAgainstTheCA(t *testing.T) {
	ca, _, _ := newCA(t)
	c := &pki.PEMCache{CA: ca}
	certPEM, keyPEM, err := c.Get("move-abc.stackstead.internal")
	if err != nil {
		t.Fatal(err)
	}
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		t.Fatal(err)
	}
	leaf, _ := x509.ParseCertificate(pair.Certificate[0])
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(ca.CertPEM())
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "move-abc.stackstead.internal"}); err != nil {
		t.Fatal(err)
	}
	if _, err := leaf.Verify(x509.VerifyOptions{Roots: roots, DNSName: "shop.example.com"}); err == nil {
		t.Fatal("it verifies for a visitor's host")
	}
	again, _, _ := c.Get("move-abc.stackstead.internal")
	if string(again) != string(certPEM) {
		t.Fatal("the cache made a new certificate")
	}
}
