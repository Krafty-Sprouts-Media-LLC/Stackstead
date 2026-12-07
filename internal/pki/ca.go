// Package pki is the control server's private certificate authority. It issues
// each helper a client certificate at join and the helper port its server
// certificate, so helpers and the control server authenticate each other.
package pki

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	caKeyAAD     = "ca-key"
	helperPrefix = "helper:"
	caValidity   = 10 * 365 * 24 * time.Hour
	portValidity = 365 * 24 * time.Hour
)

// CA is the loaded certificate authority.
type CA struct {
	cert    *x509.Certificate
	certPEM []byte
	key     *ecdsa.PrivateKey
}

// LoadOrCreateCA loads the CA from the instance row, creating it on first start.
// The private key is stored sealed with the master key.
func LoadOrCreateCA(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box) (*CA, error) {
	var certPEM *string
	var sealed []byte
	if err := pool.QueryRow(ctx, `select ca_cert_pem, ca_key_sealed from instance where id = 1`).Scan(&certPEM, &sealed); err != nil {
		return nil, fmt.Errorf("read CA: %w", err)
	}
	if certPEM == nil {
		if err := create(ctx, pool, box); err != nil {
			return nil, err
		}
		return LoadOrCreateCA(ctx, pool, box)
	}
	keyDER, err := box.Open(sealed, caKeyAAD)
	if err != nil {
		return nil, fmt.Errorf("unseal CA key (was the master key replaced?): %w", err)
	}
	key, err := x509.ParseECPrivateKey(keyDER)
	if err != nil {
		return nil, err
	}
	b, _ := pem.Decode([]byte(*certPEM))
	if b == nil {
		return nil, errors.New("stored CA certificate is damaged")
	}
	cert, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return nil, err
	}
	return &CA{cert: cert, certPEM: []byte(*certPEM), key: key}, nil
}

// create makes a new CA. If another process created one first, the conditional
// update matches no row and the caller reloads theirs.
func create(ctx context.Context, pool *pgxpool.Pool, box *secrets.Box) error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber:          randomSerial(),
		Subject:               pkix.Name{CommonName: "Stackstead internal CA"},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.Add(caValidity),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	sealed, err := box.Seal(keyDER, caKeyAAD)
	if err != nil {
		return err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	_, err = pool.Exec(ctx, `update instance set ca_cert_pem = $1, ca_key_sealed = $2 where id = 1 and ca_cert_pem is null`, string(certPEM), sealed)
	return err
}

func randomSerial() *big.Int {
	n, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	return n
}

// CertPEM is the CA certificate, safe to publish (helpers download it at join).
func (c *CA) CertPEM() []byte { return c.certPEM }

// Fingerprint is the lowercase hex SHA-256 of the CA certificate; it goes in the
// join command so the helper can check it is talking to the right control server.
func (c *CA) Fingerprint() string {
	sum := sha256.Sum256(c.cert.Raw)
	return hex.EncodeToString(sum[:])
}

// SignHelperCSR issues a client certificate for a helper. Only the key from the
// request is used: names and other fields the helper asked for are ignored.
func (c *CA) SignHelperCSR(csrPEM []byte, serverID uuid.UUID, validFor time.Duration) ([]byte, string, error) {
	b, _ := pem.Decode(csrPEM)
	if b == nil || b.Type != "CERTIFICATE REQUEST" {
		return nil, "", errors.New("the helper sent an invalid certificate request")
	}
	req, err := x509.ParseCertificateRequest(b.Bytes)
	if err != nil {
		return nil, "", err
	}
	if err := req.CheckSignature(); err != nil {
		return nil, "", fmt.Errorf("certificate request signature: %w", err)
	}
	serial := randomSerial()
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: helperPrefix + serverID.String()},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(validFor),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, c.cert, req.PublicKey, c.key)
	if err != nil {
		return nil, "", err
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), serial.Text(16), nil
}

// ServerIDFromCert reads the server id from a helper certificate.
func ServerIDFromCert(cert *x509.Certificate) (uuid.UUID, error) {
	cn := cert.Subject.CommonName
	if !strings.HasPrefix(cn, helperPrefix) {
		return uuid.Nil, errors.New("not a helper certificate")
	}
	return uuid.Parse(strings.TrimPrefix(cn, helperPrefix))
}

// ServerCert issues a server certificate from this CA for hosts (names or IPs),
// chained to the CA so clients that trust the CA can verify it.
func (c *CA) ServerCert(commonName string, hosts []string) (tls.Certificate, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: randomSerial(),
		Subject:      pkix.Name{CommonName: commonName},
		NotBefore:    now.Add(-5 * time.Minute),
		NotAfter:     now.Add(portValidity),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	for _, h := range hosts {
		if ip := net.ParseIP(h); ip != nil {
			tmpl.IPAddresses = append(tmpl.IPAddresses, ip)
		} else if h != "" {
			tmpl.DNSNames = append(tmpl.DNSNames, h)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, c.cert, &key.PublicKey, c.key)
	if err != nil {
		return tls.Certificate{}, err
	}
	return tls.Certificate{Certificate: [][]byte{der, c.cert.Raw}, PrivateKey: key}, nil
}

// HelperPortTLS returns the TLS config for the helper port: a server
// certificate for hosts (names or IPs) issued by this CA, TLS 1.3 only, and
// client certificates verified against this CA when presented. /join is
// reached without a client certificate; /connect requires one.
func (c *CA) HelperPortTLS(hosts []string) (*tls.Config, error) {
	return c.HelperPortTLSFor(func() []string { return hosts })
}

// HelperPortTLSFor is HelperPortTLS for hosts that can change while the
// control server runs (issue 882): when the dashboard moves to its own
// domain, the helper port's certificate is issued again, from this CA, for
// the new list of hosts, with no restart. It is issued at the first
// handshake after the list changes, and again a month before it expires.
func (c *CA) HelperPortTLSFor(hosts func() []string) (*tls.Config, error) {
	cache := &hostCerts{ca: c, hosts: hosts}
	first, err := cache.get()
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	pool.AddCert(c.cert)
	cfg := &tls.Config{
		Certificates: []tls.Certificate{*first},
		ClientAuth:   tls.VerifyClientCertIfGiven,
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS13,
	}
	// Each connection is served with the certificate for the hosts as they
	// are now. Helpers speak HTTP/1.1 (WebSocket), so the per-connection
	// config offers no other protocol.
	cfg.GetConfigForClient = func(*tls.ClientHelloInfo) (*tls.Config, error) {
		cert, err := cache.get()
		if err != nil {
			return nil, err
		}
		cc := cfg.Clone()
		cc.GetConfigForClient = nil
		cc.Certificates = []tls.Certificate{*cert}
		return cc, nil
	}
	return cfg, nil
}

// hostCerts keeps the helper port's certificate for the current hosts.
type hostCerts struct {
	ca    *CA
	hosts func() []string
	mu    sync.Mutex
	key   string
	cert  *tls.Certificate
	until time.Time
}

func (h *hostCerts) get() (*tls.Certificate, error) {
	hosts := h.hosts()
	key := strings.Join(hosts, "\n")
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cert != nil && h.key == key && time.Until(h.until) > 30*24*time.Hour {
		return h.cert, nil
	}
	cert, err := h.ca.ServerCert("Stackstead helper port", hosts)
	if err != nil {
		if h.cert != nil {
			return h.cert, nil // better the last certificate than no handshake at all
		}
		return nil, err
	}
	h.cert, h.key, h.until = &cert, key, time.Now().Add(portValidity)
	return h.cert, nil
}

// ServerCertPEM is ServerCert for one name as PEM: the certificate with
// the CA's after it, and its key. A proxy loads it as it is (#546: a moved
// app's new server answers the forwarded leg with it).
func (c *CA) ServerCertPEM(name string) (certPEM, keyPEM []byte, notAfter time.Time, err error) {
	cert, err := c.ServerCert(name, []string{name})
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	for _, der := range cert.Certificate {
		certPEM = append(certPEM, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})...)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	leaf, err := x509.ParseCertificate(cert.Certificate[0])
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	return certPEM, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), leaf.NotAfter, nil
}

// PEMCache keeps one ServerCertPEM per name, made again when less than 30
// days are left, so the desired state it goes in does not change at each
// push. Its zero value needs CA set.
type PEMCache struct {
	CA *CA
	mu sync.Mutex
	m  map[string]pemCert
}

type pemCert struct {
	cert, key []byte
	notAfter  time.Time
}

// Get is name's certificate and key.
func (p *PEMCache) Get(name string) (certPEM, keyPEM []byte, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.m[name]; ok && time.Until(c.notAfter) > 30*24*time.Hour {
		return c.cert, c.key, nil
	}
	cert, key, notAfter, err := p.CA.ServerCertPEM(name)
	if err != nil {
		return nil, nil, err
	}
	if p.m == nil {
		p.m = map[string]pemCert{}
	}
	p.m[name] = pemCert{cert, key, notAfter}
	return cert, key, nil
}
