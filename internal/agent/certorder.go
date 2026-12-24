package agent

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/mholt/acmez/v3/acme"
)

// Let's Encrypt can issue a certificate and answer "Certificate not found" to
// the proxy asking for it a moment later. The proxy asks once, throws the
// certificate away and in the end gives up on the host for good (#2224). The
// helper then orders one itself, as the proxy's own account, for which the
// host is already approved, keeps asking until it is handed over, and saves
// it where the proxy looks for it.

// certOrder is one such order. The zero durations are the defaults.
type certOrder struct {
	storage   certmagic.Storage // the proxy's
	directory string            // the issuer's address
	every     time.Duration     // between asks for the issued certificate
	limit     time.Duration     // how long to go on asking
	http      *http.Client
}

const letsEncryptDirectory = "https://acme-v02.api.letsencrypt.org/directory"

// errNotApproved is a host the proxy's account may not have a certificate for
// without another check, which only the proxy can answer.
var errNotApproved = errors.New("Let's Encrypt wants to check the domain again") //nolint:staticcheck // a name

// issuerKey is the name the proxy keeps an issuer's files under.
func issuerKey(directory string) string {
	return (&certmagic.ACMEIssuer{CA: directory}).IssuerKey()
}

// account is the proxy's own account with the issuer, from its files.
func (o certOrder) account(ctx context.Context) (acme.Account, error) {
	folders, err := o.storage.List(ctx, path.Join("acme", certmagic.StorageKeys.Safe(issuerKey(o.directory)), "users"), false)
	if err != nil {
		return acme.Account{}, fmt.Errorf("could not read the proxy's account: %w", err)
	}
	for _, f := range folders {
		files, err := o.storage.List(ctx, f, false)
		if err != nil {
			continue
		}
		var a acme.Account
		for _, file := range files {
			b, err := o.storage.Load(ctx, file)
			if err != nil {
				continue
			}
			switch path.Ext(file) {
			case ".json":
				_ = json.Unmarshal(b, &a)
			case ".key":
				a.PrivateKey, _ = certmagic.PEMDecodePrivateKey(b)
			}
		}
		if a.Location != "" && a.PrivateKey != nil {
			return a, nil
		}
	}
	return acme.Account{}, errors.New("the proxy has no account with Let's Encrypt yet")
}

// get orders host's certificate and saves it for the proxy. One that is
// there already is left as it is.
func (o certOrder) get(ctx context.Context, host string) error {
	key := issuerKey(o.directory)
	lock := "issue_cert_" + host // the proxy's own lock for this host
	if err := o.storage.Lock(ctx, lock); err != nil {
		return err
	}
	defer func() { _ = o.storage.Unlock(context.WithoutCancel(ctx), lock) }()
	if o.storage.Exists(ctx, certmagic.StorageKeys.SiteCert(key, host)) {
		return nil
	}
	acct, err := o.account(ctx)
	if err != nil {
		return err
	}
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	keyPEM, err := certmagic.PEMEncodePrivateKey(priv)
	if err != nil {
		return err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: []string{host}}, priv)
	if err != nil {
		return err
	}
	c := &acme.Client{Directory: o.directory, HTTPClient: o.http, UserAgent: "Stackstead"}
	order, err := c.NewOrder(ctx, acct, acme.Order{Identifiers: []acme.Identifier{{Type: "dns", Value: host}}})
	if err != nil {
		return err
	}
	if order.Status != acme.StatusReady {
		return errNotApproved
	}
	if order, err = c.FinalizeOrder(ctx, acct, order, csr); err != nil {
		return err
	}
	chain, err := o.download(ctx, c, acct, order.Certificate)
	if err != nil {
		return err
	}
	data, err := json.Marshal(chain)
	if err != nil {
		return err
	}
	meta, err := json.MarshalIndent(certmagic.CertificateResource{SANs: []string{host}, IssuerData: data}, "", "\t")
	if err != nil {
		return err
	}
	for _, f := range []struct {
		key string
		b   []byte
	}{
		{certmagic.StorageKeys.SitePrivateKey(key, host), keyPEM},
		{certmagic.StorageKeys.SiteCert(key, host), chain.ChainPEM},
		{certmagic.StorageKeys.SiteMeta(key, host), meta},
	} {
		if err := o.storage.Store(context.WithoutCancel(ctx), f.key, f.b); err != nil {
			return fmt.Errorf("could not save it: %w", err)
		}
	}
	return nil
}

// download asks for an issued certificate until it is handed over: "not
// found" only means not there yet.
func (o certOrder) download(ctx context.Context, c *acme.Client, acct acme.Account, url string) (acme.Certificate, error) {
	every, limit := o.every, o.limit
	if every == 0 {
		every, limit = 3*time.Second, 4*time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	for {
		chains, err := c.GetCertificateChain(ctx, acct, url)
		if err == nil && len(chains) > 0 {
			return chains[0], nil
		}
		var p acme.Problem
		if err != nil && (!errors.As(err, &p) || p.Status != http.StatusNotFound && p.Status < 500) {
			return acme.Certificate{}, err
		}
		select {
		case <-ctx.Done():
			return acme.Certificate{}, errors.New("Let's Encrypt issued it and never handed it over") //nolint:staticcheck // a name
		case <-time.After(every):
		}
	}
}

// certRetry is when a host the proxy lost a certificate for, or gave up on,
// is tried again: at once, then with growing waits, since Let's Encrypt
// gives one name at most five certificates a week.
var certRetry = []time.Duration{0, time.Hour, 6 * time.Hour, 24 * time.Hour}

// rescue gets host's certificate for the proxy when the proxy no longer
// will, if it is due. It works in the background.
func (p *Proxy) rescue(ctx context.Context, host string, now time.Time) {
	p.mu.Lock()
	w := p.noCert[host]
	// Not before this helper has loaded the routes: it could not have the
	// proxy look again.
	due := p.lastJSON != nil && (w.lost || w.gaveUp) && !w.trying && !now.Before(w.tried.Add(certRetry[min(w.tries, len(certRetry)-1)]))
	if due {
		w.trying, w.tried, w.tries, w.asked = true, now, w.tries+1, !w.lost
		p.noCert[host] = w
	}
	p.mu.Unlock()
	if !due {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 6*time.Minute)
		defer cancel()
		err := p.orderCert(ctx, host, w.lost)
		p.mu.Lock()
		if w, ok := p.noCert[host]; ok {
			w.trying = false
			if err == nil { // the proxy asks again, and says so if it fails again
				w.lost, w.gaveUp = false, false
			}
			p.noCert[host] = w
		}
		p.mu.Unlock()
		switch {
		case p.Logf == nil:
		case err != nil:
			p.Logf("Proxy: could not get the certificate for %s: %v. It is tried again later.", host, err)
		default:
			p.Logf("Proxy: asked again for the certificate for %s.", host)
		}
	}()
}

// orderCert orders host's certificate when the proxy lost the one issued,
// and has the proxy load it or, when it had only given up, ask again.
func (p *Proxy) orderCert(ctx context.Context, host string, lost bool) error {
	if lost {
		vd, ok := p.Driver.(volumeDisker)
		if !ok {
			return errors.New("the proxy's files cannot be read here")
		}
		dir, err := vd.VolumeDir(ctx, p.volume()+"-data")
		if err != nil || dir == "" {
			return errors.New("the proxy's files were not found")
		}
		o := certOrder{storage: &certmagic.FileStorage{Path: path.Join(dir, "caddy")}, directory: letsEncryptDirectory}
		if err := o.get(ctx, host); err != nil && !errors.Is(err, errNotApproved) {
			return err
		}
	}
	return p.reload(ctx)
}

// reload has the proxy load the routes it has again, which makes it look for
// every certificate it lacks. No connection is closed but long-lived ones.
func (p *Proxy) reload(ctx context.Context) error {
	p.loading.Lock()
	defer p.loading.Unlock()
	p.mu.Lock()
	b := p.lastJSON
	p.mu.Unlock()
	if b == nil {
		return errors.New("the proxy has no routes from this helper yet")
	}
	return p.load(ctx, b, true)
}

// failedJob is the host of a "job failed" line: the proxy will not ask for
// its certificate again until its routes are loaded again.
func failedJob(said string) (string, bool) {
	host, rest, ok := strings.Cut(said, ": obtaining certificate: ")
	if !ok || strings.HasSuffix(rest, "context canceled") {
		return "", false
	}
	return strings.ToLower(host), true
}
