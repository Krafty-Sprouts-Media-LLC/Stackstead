package agent

import (
	"context"
	"encoding/json"
	"regexp"
	"strings"
	"time"
)

// certWait is how long a host may be without a certificate, and the proxy
// without a reason, before that is said as a fault and not as waiting.
const certWait = 30 * time.Minute

// certLookBack is how much of the proxy's output is read for reasons when the
// helper starts: the proxy waits up to 6 hours between tries.
const certLookBack = 24 * time.Hour

// certWhy is what is known of a host with no certificate.
type certWhy struct {
	since  time.Time // first seen without one
	reason string    // why the last try failed, in words
	issuer string    // who refused it
	lost   bool      // issued, and never handed to the proxy (certorder.go)
	gaveUp bool      // the proxy will not ask again by itself
	trying bool      // the helper is getting it now
	tried  time.Time // when it last did
	tries  int
	asked  bool // that try only had the proxy ask again
}

// lostWords is a certificate issued and not handed over.
const lostWords = "Let's Encrypt issued it, but did not hand it over. Stackstead is getting it again"

// CertLine is what one line of the proxy's output says of a certificate: the
// host, who was asked, and why it was not given ("" when it was). ok is false
// for every other line (#2224).
func CertLine(text string) (host, issuer, why string, ok bool) {
	if !strings.Contains(text, `"tls.`) {
		return "", "", "", false // most lines: not worth reading in full
	}
	var l struct {
		Logger     string `json:"logger"`
		Msg        string `json:"msg"`
		Error      string `json:"error"`
		Identifier string `json:"identifier"`
		Issuer     string `json:"issuer"`
	}
	if json.Unmarshal([]byte(text), &l) != nil {
		return "", "", "", false
	}
	// Issued and not saved (a full disk): only this line says it, with the
	// host inside its words.
	if l.Msg == "will retry" || strings.HasPrefix(l.Msg, "final attempt") {
		if m := notSaved.FindStringSubmatch(l.Error); m != nil {
			return strings.ToLower(m[1]), "", "It was issued, but the server could not save it: " + clipRunes(m[2]), true
		}
	}
	if l.Identifier == "" || l.Logger != "tls.obtain" && l.Logger != "tls.renew" {
		return "", "", "", false
	}
	switch l.Msg {
	case "could not get certificate from issuer":
		return strings.ToLower(l.Identifier), l.Issuer, certReason(l.Issuer, l.Error), true
	case "certificate obtained successfully", "certificate renewed successfully":
		return strings.ToLower(l.Identifier), l.Issuer, "", true
	}
	return "", "", "", false
}

// acmeProblem is an issuer's refusal as the proxy writes it:
// "HTTP 429 urn:ietf:params:acme:error:rateLimited - too many ...".
var acmeProblem = regexp.MustCompile(`HTTP \d+ urn:ietf:params:acme:error:\w+ - (.+)$`)

// notSaved is a certificate that was issued and could not be kept.
var notSaved = regexp.MustCompile(`^\[([^\]]+)\] (?:Obtain|Renew): saving assets: (.+)$`)

// clipRunes keeps a reason short enough to show.
func clipRunes(s string) string {
	if r := []rune(s); len(r) > 300 {
		return string(r[:300]) + "…"
	}
	return s
}

func letsEncrypt(issuer string) bool { return strings.Contains(issuer, "letsencrypt.org") }

// certReason is the reason in words: who refused, and what they said.
func certReason(issuer, said string) string {
	who := "The certificate issuer"
	switch {
	case letsEncrypt(issuer):
		who = "Let's Encrypt"
	case strings.Contains(issuer, "zerossl"):
		who = "ZeroSSL"
	}
	if letsEncrypt(issuer) && strings.HasSuffix(said, "error:malformed - Certificate not found") {
		return lostWords
	}
	verb := " could not be asked: "
	if m := acmeProblem.FindStringSubmatch(said); m != nil {
		said, verb = m[1], " refused it: "
	}
	return who + verb + clipRunes(said)
}

// CertSaid keeps what the proxy said of a host's certificate. Let's Encrypt is
// asked first and its reason is kept over the one of an issuer asked after it.
func (p *Proxy) CertSaid(host, issuer, why string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if why == "" {
		delete(p.noCert, host)
		return
	}
	w := p.noCert[host]
	if w.reason != "" && letsEncrypt(w.issuer) && issuer != "" && !letsEncrypt(issuer) {
		return
	}
	if why == lostWords && w.asked {
		w.tries, w.asked = 0, false // the proxy lost it again: the helper has not ordered one yet
	}
	w.reason, w.issuer, w.lost = why, issuer, why == lostWords
	if p.noCert == nil {
		p.noCert = map[string]certWhy{}
	}
	p.noCert[host] = w
}

// whyNoCert is what to say of a host the proxy served no certificate for,
// given the error of asking: the proxy's reason, "" while it is being issued,
// or that neither came.
func (p *Proxy) whyNoCert(host string, err error, now time.Time) string {
	// The proxy answers a host it has no certificate for with this alert.
	if !strings.Contains(err.Error(), "remote error: tls: internal error") {
		return err.Error()
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	w := p.noCert[host]
	if w.since.IsZero() {
		w.since = now
		if p.noCert == nil {
			p.noCert = map[string]certWhy{}
		}
		p.noCert[host] = w
	}
	switch {
	case w.reason != "":
		return w.reason
	case now.Sub(w.since) < certWait:
		return ""
	}
	w.gaveUp = true // no line for so long: it does not ask
	p.noCert[host] = w
	return "The proxy has had no certificate for it for over 30 minutes and gives no reason. Its log on the server may say more"
}

// CertGaveUp keeps that the proxy will not ask for host's certificate again.
func (p *Proxy) CertGaveUp(host string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.noCert == nil {
		p.noCert = map[string]certWhy{}
	}
	w := p.noCert[host]
	w.gaveUp = true
	p.noCert[host] = w
}

// certListener is a proxy that is told what its output says of certificates.
type certListener interface {
	CertSaid(host, issuer, why string)
	CertGaveUp(host string)
}

// hearCert tells p what one line of the proxy's output says of a certificate.
// line is what to log of it, "" for nothing; about is false for other lines.
func hearCert(p certListener, text string) (line string, about bool) {
	if host, issuer, why, ok := CertLine(text); ok {
		if p != nil {
			p.CertSaid(host, issuer, why)
		}
		if why == "" {
			return "", true
		}
		return "Proxy: no certificate for " + host + ". " + why, true
	}
	if !strings.Contains(text, `"job failed"`) {
		return "", false
	}
	var l struct {
		Logger string `json:"logger"`
		Error  string `json:"error"`
	}
	if json.Unmarshal([]byte(text), &l) != nil || l.Logger != "tls" {
		return "", false
	}
	if host, ok := failedJob(l.Error); ok && p != nil {
		p.CertGaveUp(host)
	}
	return "", true
}

// readCertLines reads what the proxy copy name wrote before now, for reasons
// given before the helper started.
func (r *Reconciler) readCertLines(ctx context.Context, name string) {
	p, ok := r.Proxy.(certListener)
	if !ok {
		return
	}
	ch, err := r.Driver.Logs(ctx, name, time.Now().Add(-certLookBack), false)
	if err != nil {
		return
	}
	for l := range ch {
		_, _ = hearCert(p, l.Text)
	}
}
