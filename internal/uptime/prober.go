package uptime

// The prober: each check is a GET of its address and path with a 10-second
// limit, redirects not followed. Up is any answer below 500 that holds the
// expected word, when one is set. Nothing is checked for a workspace while
// the alerts gate is shut: from a control server that is cut off, every site
// would look down.

import (
	"cmp"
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
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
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
	// Proxied says an IP is Cloudflare's proxy; nil asks its published ranges.
	Proxied func(net.IP) bool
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
	todo    string // what to do about err, when the answer itself says it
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

// resumeGrace is how long a part started again has before its site is checked.
const resumeGrace = 3 * time.Minute

// stopped ends what was open about the sites of parts someone stopped
// (#2192): a site switched off on purpose is not down.
func (p *Prober) stopped(ctx context.Context, now time.Time) error {
	rows, err := p.Pool.Query(ctx, `select c.id, c.workspace_id from uptime_checks c join services s on s.id = c.service_id
		where coalesce((s.live_settings ->> 'paused')::boolean, false)`)
	if err != nil {
		return err
	}
	type ref struct{ ID, WS uuid.UUID }
	off, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ref])
	if err != nil {
		return err
	}
	var errs []error
	for _, c := range off {
		p.mu.Lock()
		delete(p.fails, c.ID)
		delete(p.upAt, c.ID)
		delete(p.next, c.ID)
		p.mu.Unlock()
		_, err := p.Pool.Exec(ctx, `update uptime_incidents set ended_at = $2 where check_id = $1 and ended_at is null`, c.ID, now)
		errs = append(errs, err, p.Alerts.Clear(ctx, &c.WS, alerts.KindSiteDown, c.ID))
	}
	return errors.Join(errs...)
}

// Tick checks every check that is due, at most MaxChecks, 20 at a time.
func (p *Prober) Tick(ctx context.Context) error {
	now := p.now()
	p.overCap(ctx)
	if err := p.stopped(ctx, now); err != nil {
		return err
	}
	// Not one of a part someone stopped, nor of one started again a moment
	// ago, which is still on its way up (#2192).
	rows, err := p.Pool.Query(ctx, `select c.id, c.workspace_id, c.service_id, c.address, c.path, c.word from uptime_checks c
		join services s on s.id = c.service_id
		where not coalesce((s.live_settings ->> 'paused')::boolean, false) and coalesce(s.resumed_at, '-infinity') <= $2
		order by c.created_at limit $1`, MaxChecks, now.Add(-resumeGrace))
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
		if err := p.serverBack(ctx, c); err != nil {
			return err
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
		// Check the server's other addresses at the next tick, before this
		// recheck, so a whole server going down is seen as one (#298).
		p.nudgeServer(ctx, c, now)
		return nil
	}
	p.setNext(c.id, now.Add(CheckEvery))
	if _, err := p.Pool.Exec(ctx, `insert into uptime_incidents (id, check_id, started_at, cause)
		select $1, $2, $3, $4 where not exists (select 1 from uptime_incidents where check_id = $2 and ended_at is null)`,
		uuid.Must(uuid.NewV7()), c.id, now.Add(-RecheckAfter), r.err); err != nil {
		return err
	}
	// Every address on its server failing at once is one alert about the
	// server (#298), and this site's own waits under it.
	cause, wait := p.serverDown(ctx, c, now, r.err)
	if wait && n == 2 {
		// Another address on its server has not been checked since this one
		// began failing: wait one recheck for it before deciding.
		p.setNext(c.id, now.Add(RecheckAfter))
		return nil
	}
	if cause == nil {
		cause = p.cause(ctx, c, alerts.Began(ctx, p.Pool, &c.ws, alerts.KindSiteDown, c.id, RecheckAfter, now.Add(-RecheckAfter)))
	}
	return p.Alerts.Raise(ctx, alerts.Alert{WorkspaceID: &c.ws, Kind: alerts.KindSiteDown, SubjectKind: "check", SubjectID: c.id, Name: c.address,
		Severity: alerts.Outage,
		Title:    "Site down: " + c.address,
		What:     c.address + " did not answer properly twice in a row: " + r.err,
		Matters:  "Visitors cannot use it.",
		Todo:     cmp.Or(r.todo, "Open the check to see since when, then the app's logs."),
		Link:     "/w/" + c.ws.String() + "/addresses?open=" + c.id.String(),
		Cause:    cause,
	})
}

// sitesDownRecent is how new the last result of every other address on the
// server must be to count it as failing with this one: two rounds of checks.
const sitesDownRecent = 2*CheckEvery + RecheckAfter

// sitesDownStarted is how recently each address's current failure must have
// begun (its first failed result since it last answered) to count as
// stopping "at once" with the others: a site dead for days and a blip on
// another are two problems, not a server down (#1365 review). A gap in
// checking (the control server cut off or stopped) does not age a failure.
// It applies only to opening the server's alert: once open, it is raised
// again while every site still fails, so it is repeated like any alert.
const sitesDownStarted = 15 * time.Minute

// serverDown raises, or keeps, the "all sites on a server stopped
// answering" alert when every address checked on c's server failed at its
// last check (at least two addresses), and returns the cause that holds c's
// own alert under it; nil when the server's other sites answer. wait is true
// when another address on the server, counted as answering, has not been
// checked since c began failing, so its answer is not known yet. Nothing is
// raised while the server's Not reporting or Unreachable alert is open: that
// one already speaks for its sites (SiteCause holds them under it).
func (p *Prober) serverDown(ctx context.Context, c check, now time.Time, why string) (cause *alerts.Cause, wait bool) {
	var server uuid.UUID
	var name string
	var total, failing, unknown int
	var covered bool
	err := p.Pool.QueryRow(ctx, `select e.server_id, v.name, count(*),
			count(*) filter (where r.up = false and r.at > $3 and (so.id is not null or not exists (select 1 from uptime_results x
				where x.check_id = k.id and x.up = false and x.at > coalesce(u.at, '-infinity') and x.at <= $7))),
			count(*) filter (where k.id <> $5 and (r.at is null or r.at < $4) and coalesce(r.up, true)),
			exists (select 1 from alerts a where a.state = 'open' and a.subject_id = e.server_id and a.kind = any($6))
		from uptime_checks k join services s on s.id = k.service_id
		join environments e on e.id = s.environment_id join servers v on v.id = e.server_id
		left join lateral (select up, at from uptime_results where check_id = k.id and up is not null order by at desc limit 1) r on true
		left join lateral (select at from uptime_results where check_id = k.id and up order by at desc limit 1) u on true
		left join lateral (select id from alerts where state = 'open' and kind = $8 and subject_id = e.server_id and workspace_id = $2 limit 1) so on true
		where e.server_id = (select e2.server_id from services s2 join environments e2 on e2.id = s2.environment_id where s2.id = $1)
		  and k.workspace_id = $2
		group by e.server_id, v.name`, c.svc, c.ws, now.Add(-sitesDownRecent), now.Add(-RecheckAfter), c.id,
		[]string{alerts.KindServerSilent, alerts.KindUnreachable}, now.Add(-sitesDownStarted), alerts.KindSitesDown).Scan(&server, &name, &total, &failing, &unknown, &covered)
	if err != nil || total < 2 || covered {
		return nil, false
	}
	if failing < total {
		return nil, unknown > 0 && failing+unknown == total
	}
	page := "/w/" + c.ws.String() + "/servers/" + server.String()
	if err := p.Alerts.Raise(ctx, alerts.Alert{WorkspaceID: &c.ws, Kind: alerts.KindSitesDown, SubjectKind: "server", SubjectID: server, Name: name,
		Severity: alerts.Outage,
		Title:    fmt.Sprintf("All %d sites on %s stopped answering", total, name),
		What: fmt.Sprintf("Every address Stackstead checks on %s (%d) failed at once. The last one: %s. Each site's own alert waits under this one.",
			name, total, why),
		Matters: "Visitors cannot use any app on " + name + ".",
		Todo: "Open " + name + "'s page. If it still reports, its web proxy or its network is the likely cause; if it stopped reporting, check it in your provider's console. " +
			"Uptime checks run from the control server, so they see an outage only when the control server runs on another machine.",
		Link: page,
	}); err != nil {
		return nil, false
	}
	id, ok := alerts.OpenID(ctx, p.Pool, &c.ws, alerts.KindSitesDown, server)
	if !ok {
		return nil, false
	}
	return &alerts.Cause{Strength: alerts.Known, Short: "every site on " + name + " is down",
		Text:     "Every address on its server, " + name + ", stopped answering at once.",
		Todo:     "Open " + name + "'s alert.",
		Action:   &alerts.CauseAction{Label: "Open " + name + "'s alert", Link: "/w/" + c.ws.String() + "/alerts?alert=" + id.String()},
		CausedBy: &id}, false
}

// nudgeServer makes the other addresses on c's server due at the next tick.
func (p *Prober) nudgeServer(ctx context.Context, c check, now time.Time) {
	rows, err := p.Pool.Query(ctx, `select k.id from uptime_checks k join services s on s.id = k.service_id
		join environments e on e.id = s.environment_id
		where k.workspace_id = $2 and k.id <> $3 and e.server_id = (select e2.server_id from services s2
			join environments e2 on e2.id = s2.environment_id where s2.id = $1)`, c.svc, c.ws, c.id)
	if err != nil {
		return
	}
	defer rows.Close()
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, id := range ids {
		// Ones already failing keep their 30-second recheck.
		if p.fails[id] == 0 && p.next[id].After(now) {
			p.next[id] = now
		}
	}
}

// serverBack ends the server's "all sites stopped answering" alert once one
// of its addresses has answered for StableFor: the sites still down are
// then sent on their own.
func (p *Prober) serverBack(ctx context.Context, c check) error {
	var server uuid.UUID
	if err := p.Pool.QueryRow(ctx, `select e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1`,
		c.svc).Scan(&server); err != nil {
		return nil //nolint:nilerr // a check with no server has no server alert
	}
	return p.Alerts.Clear(ctx, &c.ws, alerts.KindSitesDown, server)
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
	case res.StatusCode == 525 || res.StatusCode == 526:
		// Cloudflare's own answers, when the domain goes through its proxy (#2023).
		r.err = fmt.Sprintf("it answered %d: Cloudflare could not make a secure connection to the server, which has no valid certificate for this domain", res.StatusCode)
		r.todo = "Connect this domain's Cloudflare zone in Settings, General, so Stackstead gets the certificate through DNS, which works behind Cloudflare's proxy. Or set the domain's record in Cloudflare to DNS only until the certificate is made."
	case res.StatusCode >= 500:
		r.err = fmt.Sprintf("it answered %d", res.StatusCode)
	case res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone:
		// A page that's gone is down for its visitors, as after a deploy
		// that lost its routes (#569). 401 and 403 stay up: a protected page.
		r.err = fmt.Sprintf("it answered %d: the page is not there", res.StatusCode)
		if c.path == "/" {
			r.err += ". If this is an API with no page at /, set the path it asks for, such as /health"
		}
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
// Behind Cloudflare's proxy the one a visitor sees is Cloudflare's own, so the
// server's is read as its web proxy reported it (#2023).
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
		proxied := p.proxied(conn.RemoteAddr())
		_ = conn.Close()
		if len(certs) == 0 {
			continue
		}
		ends := certs[0].NotAfter
		if proxied {
			own, err := domains.ServerCert(ctx, p.Pool, c.ws, name)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if own == nil {
				_, err := p.Pool.Exec(ctx, `update uptime_checks set cert_expires_at = null where id = $1`, c.id)
				errs = append(errs, err, p.Alerts.Clear(ctx, &c.ws, alerts.KindCertExpiring, c.id))
				continue
			}
			ends, issuer = own.NotAfter, own.Issuer
		}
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

// proxied says whether an address answered from Cloudflare's proxy.
func (p *Prober) proxied(a net.Addr) bool {
	t, ok := a.(*net.TCPAddr)
	if !ok {
		return false
	}
	if p.Proxied != nil {
		return p.Proxied(t.IP)
	}
	return domains.IsCloudflare(t.IP)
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
