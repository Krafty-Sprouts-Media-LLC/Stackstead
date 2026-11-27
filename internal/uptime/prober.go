package uptime

// The prober: each check is a GET of its address and path with a 10-second
// limit, redirects not followed. Up is any answer below 500 that holds the
// expected word, when one is set. Nothing is checked for a workspace while
// the alerts gate is shut: from a control server that is cut off, every site
// would look down.

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

// Prober limits and timings.
const (
	CheckEvery   = time.Minute
	RecheckAfter = 30 * time.Second
	// StableFor is how long a site must stay up before its Site down alert
	// ends. A site that keeps going down and up keeps one open alert, and
	// wakes nobody again (#565); each short outage is still recorded.
	StableFor      = 5 * time.Minute
	DefaultTimeout = 10 * time.Second
	MaxChecks      = 500
	concurrency    = 20
	certWarn       = 14 * 24 * time.Hour
	maxBody        = 1 << 20
)

// Prober checks addresses and raises and clears Site down.
type Prober struct {
	Pool    *pgxpool.Pool
	Alerts  *alerts.Engine
	Gate    *alerts.Gate
	Client  *http.Client // nil: one that does not follow redirects
	Now     func() time.Time
	Scheme  string        // "https" when empty
	Timeout time.Duration // DefaultTimeout when zero
	// Cause, when set, says why a check's site is down (alerts.Rules.SiteCause).
	Cause func(ctx context.Context, ws, svc, server uuid.UUID, kind string, began time.Time, address string) *alerts.Cause
	// RootCAs are the roots certificates are checked against (nil: the system's).
	RootCAs *x509.CertPool
	// AllowPrivate lets checks reach private and local addresses (tests).
	// Otherwise a domain pointing at the control server's own network is
	// not visited: workspace admins choose domains, and a check must not
	// become a way to probe inside.
	AllowPrivate bool

	mu    sync.Mutex
	next  map[uuid.UUID]time.Time // when each check is due
	fails map[uuid.UUID]int       // failures in a row
	upAt  map[uuid.UUID]time.Time // since when each check has answered, in a row
}

// check is one row of uptime_checks.
type check struct {
	id, ws, svc   uuid.UUID
	address, path string
	word          string
}

// result is one probe's outcome.
type result struct {
	up      bool
	private bool // the address is on a private network and was not visited
	status  int
	ms      int
	err     string
}

func (p *Prober) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

// errPrivate is an address on a private or local network.
var errPrivate = errors.New("private address")

// dialer connects only to public addresses, checked on the address actually
// dialled (after the name is resolved), unless AllowPrivate.
func (p *Prober) dialer() *net.Dialer {
	d := &net.Dialer{Timeout: DefaultTimeout}
	if !p.AllowPrivate {
		d.Control = func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || !notify.PublicIP(ip) {
				return errPrivate
			}
			return nil
		}
	}
	return d
}

func (p *Prober) client() *http.Client {
	if p.Client != nil {
		return p.Client
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	tr := &http.Transport{DialContext: p.dialer().DialContext, TLSHandshakeTimeout: timeout, DisableKeepAlives: true,
		TLSClientConfig: &tls.Config{RootCAs: p.RootCAs}}
	return &http.Client{Timeout: timeout, Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// overCap says, with an alert, when there are more checks than are run
// (MaxChecks): the newest would otherwise never run, silently (#570).
func (p *Prober) overCap(ctx context.Context) {
	if p.Alerts == nil {
		return
	}
	var n int
	if err := p.Pool.QueryRow(ctx, `select count(*) from uptime_checks`).Scan(&n); err != nil {
		return
	}
	if n <= MaxChecks {
		_ = p.Alerts.Clear(ctx, nil, alerts.KindChecksOverCap, uuid.Nil)
		return
	}
	_ = p.Alerts.Raise(ctx, alerts.Alert{Kind: alerts.KindChecksOverCap, SubjectKind: "installation", SubjectID: uuid.Nil,
		Name: "Uptime checks", Severity: alerts.Advisory,
		Title:   "Some uptime checks are not run",
		What:    fmt.Sprintf("This installation has %d uptime checks; only the oldest %d are run.", n, MaxChecks),
		Matters: "The newest checks never run, so their sites going down raises nothing.",
		Todo:    "Remove checks you no longer need.",
		Link:    "/"})
}

// Tick checks every check that is due, at most MaxChecks, 20 at a time.
func (p *Prober) Tick(ctx context.Context) error {
	now := p.now()
	p.overCap(ctx)
	rows, err := p.Pool.Query(ctx, `select id, workspace_id, service_id, address, path, word from uptime_checks order by created_at limit $1`, MaxChecks)
	if err != nil {
		return err
	}
	var due []check
	p.mu.Lock()
	if p.next == nil {
		p.next, p.fails, p.upAt = map[uuid.UUID]time.Time{}, map[uuid.UUID]int{}, map[uuid.UUID]time.Time{}
	}
	for rows.Next() {
		var c check
		if err := rows.Scan(&c.id, &c.ws, &c.svc, &c.address, &c.path, &c.word); err != nil {
			rows.Close()
			p.mu.Unlock()
			return err
		}
		if !now.Before(p.next[c.id]) {
			due = append(due, c)
		}
	}
	p.mu.Unlock()
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	sem := make(chan struct{}, concurrency)
	var wg sync.WaitGroup
	var errMu sync.Mutex
	var errs []error
	for _, c := range due {
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-sem }()
			if err := p.one(ctx, c, now); err != nil {
				errMu.Lock()
				errs = append(errs, err)
				errMu.Unlock()
			}
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

// one checks c and records what it found.
func (p *Prober) one(ctx context.Context, c check, now time.Time) error {
	if !p.Gate.Open(c.ws) {
		p.setNext(c.id, now.Add(CheckEvery))
		_, err := p.Pool.Exec(ctx, `insert into uptime_results (check_id, at, up, error) values ($1, $2, null, 'could not check')
			on conflict do nothing`, c.id, now)
		return err
	}
	r := p.probe(ctx, c)
	if !r.up && !r.private && !p.Gate.Recheck(ctx) {
		// The control server lost the internet since the gate last looked:
		// this failure says nothing about the site.
		p.setNext(c.id, now.Add(CheckEvery))
		_, err := p.Pool.Exec(ctx, `insert into uptime_results (check_id, at, up, error) values ($1, $2, null, 'could not check')
			on conflict do nothing`, c.id, now)
		return err
	}
	if r.private {
		// Not visited: not a failure of the site, so no alert either.
		p.setNext(c.id, now.Add(CheckEvery))
		_, err := p.Pool.Exec(ctx, `insert into uptime_results (check_id, at, up, error) values ($1, $2, null, $3)
			on conflict do nothing`, c.id, now, r.err)
		return err
	}
	if _, err := p.Pool.Exec(ctx, `insert into uptime_results (check_id, at, up, status, ms, error) values ($1, $2, $3, nullif($4, 0), $5, $6)
		on conflict do nothing`, c.id, now, r.up, r.status, r.ms, r.err); err != nil {
		return err
	}
	if r.up {
		p.mu.Lock()
		p.fails[c.id] = 0
		since, ok := p.upAt[c.id]
		if !ok {
			since = now
			p.upAt[c.id] = now
		}
		p.mu.Unlock()
		p.setNext(c.id, now.Add(CheckEvery))
		if _, err := p.Pool.Exec(ctx, `update uptime_incidents set ended_at = $2 where check_id = $1 and ended_at is null`, c.id, now); err != nil {
			return err
		}
		if now.Sub(since) < StableFor {
			return nil // back, but not for long enough to call it over
		}
		return p.Alerts.Clear(ctx, &c.ws, alerts.KindSiteDown, c.id)
	}
	p.mu.Lock()
	delete(p.upAt, c.id)
	p.fails[c.id]++
	n := p.fails[c.id]
	p.mu.Unlock()
	if n < 2 {
		p.setNext(c.id, now.Add(RecheckAfter))
		return nil
	}
	p.setNext(c.id, now.Add(CheckEvery))
	if _, err := p.Pool.Exec(ctx, `insert into uptime_incidents (id, check_id, started_at, cause)
		select $1, $2, $3, $4 where not exists (select 1 from uptime_incidents where check_id = $2 and ended_at is null)`,
		uuid.Must(uuid.NewV7()), c.id, now.Add(-RecheckAfter), r.err); err != nil {
		return err
	}
	return p.Alerts.Raise(ctx, alerts.Alert{WorkspaceID: &c.ws, Kind: alerts.KindSiteDown, SubjectKind: "check", SubjectID: c.id, Name: c.address,
		Severity: alerts.Outage,
		Title:    "Site down: " + c.address,
		What:     c.address + " did not answer properly twice in a row: " + r.err,
		Matters:  "Visitors cannot use it.",
		Todo:     "Open the check to see since when, then the app's logs.",
		Link:     "/w/" + c.ws.String() + "/addresses?open=" + c.id.String(),
		Cause:    p.cause(ctx, c, alerts.Began(ctx, p.Pool, &c.ws, alerts.KindSiteDown, c.id, RecheckAfter, now.Add(-RecheckAfter))),
	})
}

func (p *Prober) setNext(id uuid.UUID, at time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.next[id] = at
}

// probe sends one GET and judges the answer.
func (p *Prober) probe(ctx context.Context, c check) result {
	scheme := p.Scheme
	if scheme == "" {
		scheme = "https"
	}
	path := c.path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, scheme+"://"+c.address+path, nil)
	if err != nil {
		return result{err: "the address is not valid"}
	}
	req.Header.Set("User-Agent", "Stackstead uptime check")
	res, err := p.client().Do(req)
	ms := int(time.Since(start) / time.Millisecond)
	if errors.Is(err, errPrivate) {
		return result{private: true, err: "its address is on a private or local network, which checks do not visit"}
	}
	if err != nil {
		return result{ms: ms, err: plainError(err)}
	}
	defer func() { _ = res.Body.Close() }()
	r := result{status: res.StatusCode, ms: ms}
	switch {
	case res.StatusCode >= 500:
		r.err = fmt.Sprintf("it answered %d", res.StatusCode)
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		// A page that's gone is down for its visitors, as after a deploy
		// that lost its routes (#569). 401 and 403 stay up: a protected page.
		r.err = fmt.Sprintf("it answered %d: the page is not there", res.StatusCode)
	case c.word != "" && res.StatusCode >= 300 && res.StatusCode < 400:
		r.err = fmt.Sprintf("it redirected to %s; the word is looked for on the page itself, so point the check there", res.Header.Get("Location"))
	case c.word != "":
		body, _ := io.ReadAll(io.LimitReader(res.Body, maxBody))
		if !strings.Contains(string(body), c.word) {
			r.err = fmt.Sprintf("the page did not hold %q", c.word)
			break
		}
		r.up = true
	default:
		r.up = true
	}
	return r
}

// plainError says why a request failed, in plain words.
func plainError(err error) string {
	var ne net.Error
	var dns *net.DNSError
	switch {
	case errors.As(err, &ne) && ne.Timeout():
		return "it did not answer within 10 seconds"
	case errors.As(err, &dns):
		return "its name does not resolve"
	case strings.Contains(err.Error(), "connection refused"):
		return "the connection was refused"
	case strings.Contains(err.Error(), "certificate"):
		return "its certificate is not valid"
	}
	return "it could not be reached"
}

// CertCheck reads every checked address's certificate and raises an
// advisory alert when it ends in under 14 days, clearing it once renewed.
// A certificate that is not valid at all fails the check itself (Site down).
func (p *Prober) CertCheck(ctx context.Context) error {
	rows, err := p.Pool.Query(ctx, `select id, workspace_id, address from uptime_checks`)
	if err != nil {
		return err
	}
	var list []check
	for rows.Next() {
		var c check
		if err := rows.Scan(&c.id, &c.ws, &c.address); err != nil {
			rows.Close()
			return err
		}
		list = append(list, c)
	}
	rows.Close()
	now := p.now()
	var errs []error
	for _, c := range list {
		addr, name := c.address, c.address
		if h, _, err := net.SplitHostPort(c.address); err == nil {
			name = h
		} else {
			addr = net.JoinHostPort(c.address, "443")
		}
		d := &tls.Dialer{NetDialer: p.dialer(), Config: &tls.Config{ServerName: name, RootCAs: p.RootCAs}}
		conn, err := d.DialContext(ctx, "tcp", addr)
		if err != nil {
			continue
		}
		certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
		issuer := ""
		if len(certs) > 0 {
			issuer = certs[0].Issuer.CommonName
			if len(certs[0].Issuer.Organization) > 0 {
				issuer = certs[0].Issuer.Organization[0]
			}
		}
		_ = conn.Close()
		if len(certs) == 0 {
			continue
		}
		ends := certs[0].NotAfter
		if _, err := p.Pool.Exec(ctx, `update uptime_checks set cert_expires_at = $2 where id = $1`, c.id, ends); err != nil {
			errs = append(errs, err)
			continue
		}
		if ends.Sub(now) >= certWarn {
			errs = append(errs, p.Alerts.Clear(ctx, &c.ws, alerts.KindCertExpiring, c.id))
			continue
		}
		days := int(ends.Sub(now).Hours() / 24)
		errs = append(errs, p.Alerts.Raise(ctx, alerts.Alert{WorkspaceID: &c.ws, Kind: alerts.KindCertExpiring, SubjectKind: "check", SubjectID: c.id,
			Name: c.address, Severity: alerts.Advisory,
			Title:   "Certificate ending: " + c.address,
			What:    fmt.Sprintf("The certificate of %s ends in %d days, on %s.", c.address, days, ends.UTC().Format("2 Jan 2006")),
			Matters: "When it ends, browsers warn visitors away.",
			Todo:    certTodo(issuer),
			Link:    "/w/" + c.ws.String() + "/addresses?open=" + c.id.String(),
		}))
	}
	return errors.Join(errs...)
}

// certTodo says who renews a certificate: Stackstead renews the Let's
// Encrypt ones it issues; one from elsewhere (a CDN, another host) is
// renewed there (#572).
func certTodo(issuer string) string {
	if strings.Contains(issuer, "Let's Encrypt") || strings.Contains(issuer, "ISRG") {
		return "Issued by Let's Encrypt. If Stackstead serves this address it renews it by itself; if this stays, open the domain's settings to see why renewing fails. If another host or a CDN serves it, renew it there."
	}
	if issuer == "" {
		issuer = "another issuer"
	}
	return "Issued by " + issuer + ", not by Stackstead: renew it where it comes from (a CDN, another host)."
}

// cause is why a check's site is down, when the brain gave a way to find it.
func (p *Prober) cause(ctx context.Context, c check, began time.Time) *alerts.Cause {
	if p.Cause == nil || c.svc == uuid.Nil {
		return nil
	}
	return p.Cause(ctx, c.ws, c.svc, uuid.Nil, alerts.KindSiteDown, began, c.address)
}
