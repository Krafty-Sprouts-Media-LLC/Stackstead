package agent

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/mholt/acmez/v3/acme"
)

// fakeCA is an issuer that hands a certificate over only after late asks.
type fakeCA struct {
	*httptest.Server
	late, orders, asks atomic.Int32
	status             string // of a new order
	chain              []byte
}

func newFakeCA(t *testing.T) *fakeCA {
	t.Helper()
	ca := &fakeCA{status: acme.StatusReady}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	root := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Fake CA"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(100 * 24 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
	mux := http.NewServeMux()
	say := func(w http.ResponseWriter, code int, v any) {
		w.Header().Set("Replay-Nonce", rand.Text())
		w.Header().Set("Content-Type", "application/json")
		if code >= 400 {
			w.Header().Set("Content-Type", "application/problem+json")
		}
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	order := func(status string) map[string]any {
		return map[string]any{"status": status, "identifiers": []any{map[string]string{"type": "dns", "value": "shop.example.com"}},
			"authorizations": []string{}, "finalize": ca.URL + "/finalize", "certificate": ca.URL + "/cert"}
	}
	mux.HandleFunc("/directory", func(w http.ResponseWriter, _ *http.Request) {
		say(w, 200, map[string]string{"newNonce": ca.URL + "/nonce", "newOrder": ca.URL + "/order", "newAccount": ca.URL + "/account"})
	})
	mux.HandleFunc("/nonce", func(w http.ResponseWriter, _ *http.Request) { say(w, 200, nil) })
	mux.HandleFunc("/order", func(w http.ResponseWriter, _ *http.Request) {
		ca.orders.Add(1)
		w.Header().Set("Location", ca.URL+"/order/1")
		say(w, 201, order(ca.status))
	})
	mux.HandleFunc("/finalize", func(w http.ResponseWriter, r *http.Request) {
		var jws struct{ Payload string }
		var in struct{ CSR string }
		_ = json.NewDecoder(r.Body).Decode(&jws)
		b, _ := base64.RawURLEncoding.DecodeString(jws.Payload)
		_ = json.Unmarshal(b, &in)
		der, _ := base64.RawURLEncoding.DecodeString(in.CSR)
		csr, err := x509.ParseCertificateRequest(der)
		if err != nil {
			t.Errorf("csr: %v", err)
			return
		}
		leaf := &x509.Certificate{SerialNumber: big.NewInt(2), DNSNames: csr.DNSNames, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(90 * 24 * time.Hour),
			KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
		c, err := x509.CreateCertificate(rand.Reader, leaf, root, csr.PublicKey, key)
		if err != nil {
			t.Errorf("sign: %v", err)
			return
		}
		ca.chain = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c})
		say(w, 200, order(acme.StatusValid))
	})
	mux.HandleFunc("/cert", func(w http.ResponseWriter, _ *http.Request) {
		if ca.asks.Add(1) <= ca.late.Load() {
			say(w, 404, map[string]any{"type": "urn:ietf:params:acme:error:malformed", "detail": "Certificate not found", "status": 404})
			return
		}
		w.Header().Set("Replay-Nonce", rand.Text())
		w.Header().Set("Content-Type", "application/pem-certificate-chain")
		_, _ = w.Write(ca.chain)
	})
	ca.Server = httptest.NewServer(mux)
	t.Cleanup(ca.Close)
	return ca
}

// proxyFiles is the proxy's storage with its account in it.
func proxyFiles(t *testing.T, dir string, ca *fakeCA) certOrder {
	t.Helper()
	st := &certmagic.FileStorage{Path: dir}
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	k, _ := certmagic.PEMEncodePrivateKey(key)
	at := path.Join("acme", certmagic.StorageKeys.Safe(issuerKey(ca.URL+"/directory")), "users", "default")
	_ = st.Store(context.Background(), at+"/default.json", []byte(`{"status":"valid","location":"`+ca.URL+`/acct/1"}`))
	_ = st.Store(context.Background(), at+"/default.key", k)
	return certOrder{storage: st, directory: ca.URL + "/directory", every: 10 * time.Millisecond, limit: 2 * time.Second}
}

// #2224: issued, and "Certificate not found" for a while: asked for until it
// comes, on one order, and kept where the proxy looks.
func TestCertOrderWaitsForTheIssuedCertificate(t *testing.T) {
	ca := newFakeCA(t)
	ca.late.Store(3)
	o := proxyFiles(t, t.TempDir(), ca)
	ctx := context.Background()
	if err := o.get(ctx, "shop.example.com"); err != nil {
		t.Fatal(err)
	}
	if ca.orders.Load() != 1 || ca.asks.Load() != 4 {
		t.Errorf("%d orders, asked %d times; want 1 and 4", ca.orders.Load(), ca.asks.Load())
	}
	k := issuerKey(o.directory)
	crt, _ := o.storage.Load(ctx, certmagic.StorageKeys.SiteCert(k, "shop.example.com"))
	key, _ := o.storage.Load(ctx, certmagic.StorageKeys.SitePrivateKey(k, "shop.example.com"))
	if _, err := tls.X509KeyPair(crt, key); err != nil {
		t.Errorf("the certificate and key kept do not match: %v", err)
	}
	if !o.storage.Exists(ctx, certmagic.StorageKeys.SiteMeta(k, "shop.example.com")) {
		t.Error("the proxy's own note of it is missing: it would not load it")
	}
	// One that is there is not ordered again.
	if err := o.get(ctx, "shop.example.com"); err != nil || ca.orders.Load() != 1 {
		t.Errorf("a second time: %v, %d orders", err, ca.orders.Load())
	}
}

func TestCertOrderSaysWhatStopsIt(t *testing.T) {
	ca := newFakeCA(t)
	o := proxyFiles(t, t.TempDir(), ca)
	ca.late.Store(1000)
	o.limit = 60 * time.Millisecond
	if err := o.get(context.Background(), "shop.example.com"); err == nil || !strings.Contains(err.Error(), "never handed it over") {
		t.Errorf("never handed over: %v", err)
	}
	ca.status = acme.StatusPending
	if err := o.get(context.Background(), "shop.example.com"); !errors.Is(err, errNotApproved) {
		t.Errorf("not approved: %v", err)
	}
}

// The proxy's real lines of 2026-12-24: lost, then given up on.
func TestLostCertificateIsDueAtOnceThenSpaced(t *testing.T) {
	p := &Proxy{}
	const host = "shop.example.com"
	_, _ = hearCert(p, `{"level":"error","ts":1,"logger":"tls.obtain","msg":"could not get certificate from issuer","identifier":"shop.example.com","issuer":"acme-v02.api.letsencrypt.org-directory","error":"HTTP 404 urn:ietf:params:acme:error:malformed - Certificate not found"}`)
	if w := p.noCert[host]; !w.lost || w.gaveUp || w.reason != lostWords {
		t.Fatalf("after the refusal: %+v", w)
	}
	_, _ = hearCert(p, `{"level":"error","ts":1,"logger":"tls","msg":"job failed","error":"other.example.com: obtaining certificate: context canceled"}`)
	if w := p.noCert["other.example.com"]; w.gaveUp {
		t.Error("a load of new routes is not giving up")
	}
	_, _ = hearCert(p, `{"level":"error","ts":1,"logger":"tls","msg":"job failed","error":"shop.example.com: obtaining certificate: [shop.example.com] Obtain: downloading certificate chain from https://x: HTTP 404"}`)
	if w := p.noCert[host]; !w.lost || !w.gaveUp {
		t.Fatalf("after giving up: %+v", w)
	}
	tries := func() int { p.mu.Lock(); defer p.mu.Unlock(); return p.noCert[host].tries }
	idle := func() {
		for i := 0; i < 200; i++ {
			p.mu.Lock()
			busy := p.noCert[host].trying
			p.mu.Unlock()
			if !busy {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatal("still trying")
	}
	now := time.Now()
	p.rescue(context.Background(), host, now)
	if tries() != 0 {
		t.Fatal("tried before the helper loaded any routes")
	}
	p.lastJSON = []byte("{}")
	for _, c := range []struct {
		after time.Duration
		want  int
	}{{0, 1}, {59 * time.Minute, 1}, {time.Hour, 2}, {6 * time.Hour, 2}, {7 * time.Hour, 3}, {30 * time.Hour, 3}, {31 * time.Hour, 4}} {
		p.rescue(context.Background(), host, now.Add(c.after))
		idle()
		if tries() != c.want {
			t.Fatalf("%s later: %d tries, want %d", c.after, tries(), c.want)
		}
	}
}
