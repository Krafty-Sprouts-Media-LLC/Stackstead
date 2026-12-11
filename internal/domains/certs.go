// Certificates the control server obtains through DNS (DNS-01) with the
// Cloudflare connector: for own domains in a connected zone, and the
// wildcard of the workspace's app domain. They are stored sealed, pushed to
// the servers that serve those names, and renewed 30 days before expiry.
package domains

import (
	"context"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/caddyserver/certmagic"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/libdns/cloudflare"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// RenewBefore is how long before expiry a certificate is renewed.
const RenewBefore = 30 * 24 * time.Hour

// Issuer obtains a certificate for hosts, proving them through Cloudflare
// DNS with token.
type Issuer interface {
	// Obtain gets a certificate for hosts, for workspace ws: what one workspace
	// obtained is never handed to another (#106).
	Obtain(ctx context.Context, ws uuid.UUID, token string, hosts []string) (certPEM, keyPEM []byte, notAfter time.Time, err error)
}

// Certs keeps DNS-01 certificates.
type Certs struct {
	Pool          *pgxpool.Pool
	Box           *secrets.Box
	Issuer        Issuer
	CloudflareURL string
	Push          func(ctx context.Context, serverID uuid.UUID)
	Logf          func(string, ...any)

	// One DNS record change at a time: the sync, its sweeps, a move and
	// domain.add's Cloudflare step (#1140, #1204). A channel, so a wait for
	// it can end with its context.
	syncOnce sync.Once
	syncSem  chan struct{}
	// bg counts the DNS work actions start once they commit (tests wait
	// for it).
	bg sync.WaitGroup
	// syncQueued: a sync asked for by an action has not started yet, so
	// another ask joins it rather than queuing a second.
	syncQueued atomic.Bool
}

// syncSoon runs SyncRecords in the background once, however many actions
// ask for it before it starts.
func (c *Certs) syncSoon() {
	if !c.syncQueued.CompareAndSwap(false, true) {
		return
	}
	c.background(func(ctx context.Context) {
		c.lockSync()
		c.syncQueued.Store(false) // asks from now on need another run
		c.unlockSync()
		c.SyncRecords(ctx)
	})
}

// SyncSoon is syncSoon for others: a moved app's DNS records follow its
// environment to the new server (#546).
func (c *Certs) SyncSoon() { c.syncSoon() }

// background runs fn after an action has committed, without holding up
// its answer.
func (c *Certs) background(fn func(context.Context)) {
	c.bg.Go(func() { fn(context.Background()) })
}

func (c *Certs) sem() chan struct{} {
	c.syncOnce.Do(func() { c.syncSem = make(chan struct{}, 1) })
	return c.syncSem
}

func (c *Certs) lockSync()   { c.sem() <- struct{}{} }
func (c *Certs) unlockSync() { <-c.sem() }

// lockSyncCtx is lockSync, given up when ctx ends.
func (c *Certs) lockSyncCtx(ctx context.Context) error {
	select {
	case c.sem() <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func certAAD(id uuid.UUID, part string) string { return "certificates:" + id.String() + ":" + part }

// Obtain gets (or renews) the certificate for hosts in a workspace, then
// sends it to the workspace's servers. A failure is kept, to be shown.
func (c *Certs) Obtain(ctx context.Context, wsID uuid.UUID, hosts []string) error {
	cf, _, ok, err := integrations.CloudflareFor(ctx, c.Pool, c.Box, wsID, strings.TrimPrefix(hosts[0], "*."), c.CloudflareURL)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("no Cloudflare connection covers " + hosts[0])
	}
	var id uuid.UUID
	err = c.Pool.QueryRow(ctx, `insert into certificates (id, workspace_id, hosts) values ($1, $2, $3)
		on conflict (workspace_id, hosts) do update set updated_at = now() returning id`, uuid.Must(uuid.NewV7()), wsID, hosts).Scan(&id)
	if err != nil {
		return err
	}
	certPEM, keyPEM, notAfter, err := c.Issuer.Obtain(ctx, wsID, cf.Token, hosts)
	if err == nil && time.Until(notAfter) < RenewBefore {
		// The issuer handed back a certificate that is still near expiry: it
		// was not renewed. Say so rather than keep it as if it were (#556).
		err = fmt.Errorf("the certificate was not renewed: it still expires on %s", notAfter.UTC().Format("2 January 2006"))
	}
	if err != nil {
		_, _ = c.Pool.Exec(ctx, `update certificates set last_error = $2, updated_at = now() where id = $1`, id, err.Error())
		return err
	}
	cs, err := c.Box.Seal(certPEM, certAAD(id, "cert"))
	if err != nil {
		return err
	}
	ks, err := c.Box.Seal(keyPEM, certAAD(id, "key"))
	if err != nil {
		return err
	}
	if _, err := c.Pool.Exec(ctx, `update certificates set cert_sealed = $2, key_sealed = $3, not_after = $4, last_error = null, updated_at = now() where id = $1`,
		id, cs, ks, notAfter); err != nil {
		return err
	}
	c.pushWorkspace(ctx, wsID)
	return nil
}

func (c *Certs) pushWorkspace(ctx context.Context, wsID uuid.UUID) {
	if c.Push == nil {
		return
	}
	rows, err := c.Pool.Query(ctx, `select distinct server_id from environments where workspace_id = $1`, wsID)
	if err != nil {
		return
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if rows.Scan(&id) == nil {
			ids = append(ids, id)
		}
	}
	rows.Close()
	for _, id := range ids {
		c.Push(ctx, id)
	}
}

// Bundles are the certificates a server's proxy loads: those of its workspace.
func (c *Certs) Bundles(ctx context.Context, q db.Querier, serverID uuid.UUID) ([]proto.CertBundle, error) {
	rows, err := q.Query(ctx, `select c.id, c.hosts, c.cert_sealed, c.key_sealed from certificates c join servers s on s.workspace_id = c.workspace_id
		where s.id = $1 and c.cert_sealed is not null order by c.id`, serverID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []proto.CertBundle
	for rows.Next() {
		var id uuid.UUID
		var hosts []string
		var cs, ks []byte
		if err := rows.Scan(&id, &hosts, &cs, &ks); err != nil {
			return nil, err
		}
		cert, err := c.Box.Open(cs, certAAD(id, "cert"))
		if err != nil {
			return nil, err
		}
		key, err := c.Box.Open(ks, certAAD(id, "key"))
		if err != nil {
			return nil, err
		}
		out = append(out, proto.CertBundle{Hosts: hosts, CertPEM: cert, KeyPEM: key})
	}
	return out, rows.Err()
}

// RetryAfterFailure is how long a certificate whose last try failed waits
// before the next one, so a lasting failure (a CAA record, a revoked token,
// a zone moved away) never runs into Let's Encrypt's rate limits (#561).
const RetryAfterFailure = 6 * time.Hour

// Due is a certificate the loop should obtain or renew now.
type Due struct {
	Workspace uuid.UUID
	Hosts     []string
}

// Due lists the certificates to obtain or renew now: never obtained (an
// hour after the last try), or expiring within RenewBefore; one that failed
// last time waits RetryAfterFailure.
func (c *Certs) Due(ctx context.Context) ([]Due, error) {
	rows, err := c.Pool.Query(ctx, `select workspace_id, hosts from certificates
		where ((not_after is null and updated_at < now() - interval '1 hour') or not_after < now() + $1::interval)
		  and (last_error is null or updated_at < now() - $2::interval)`,
		fmt.Sprintf("%d seconds", int(RenewBefore.Seconds())), fmt.Sprintf("%d seconds", int(RetryAfterFailure.Seconds())))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []Due
	for rows.Next() {
		var d Due
		if err := rows.Scan(&d.Workspace, &d.Hosts); err != nil {
			return nil, err
		}
		list = append(list, d)
	}
	return list, rows.Err()
}

// Loop renews certificates near expiry and keeps app-domain records right,
// until ctx ends.
func (c *Certs) Loop(ctx context.Context) {
	t := time.NewTicker(5 * time.Minute)
	defer t.Stop()
	for {
		if list, err := c.Due(ctx); err == nil {
			for _, d := range list {
				if err := c.Obtain(ctx, d.Workspace, d.Hosts); err != nil && c.Logf != nil {
					c.Logf("certificate for %s: %v", strings.Join(d.Hosts, ", "), err)
				}
			}
		}
		c.syncAppRecords(ctx)
		c.sweepCertificates(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// syncAppRecords points each app's address under its workspace's app domain
// at its server (a wildcard record cannot, with servers in several places).
func (c *Certs) syncAppRecords(ctx context.Context) {
	// One run at a time: the loop and an address change may both ask.
	c.lockSync()
	defer c.unlockSync()
	rows, err := c.Pool.Query(ctx, `select w.id, w.app_domain, s.id, s.name, e.project_id, s.created_at, `+copyKey+`, sv.public_ip, sv.id from workspaces w
		join environments e on e.workspace_id = w.id join projects p on p.id = e.project_id join servers sv on sv.id = e.server_id
		join services s on s.environment_id = e.id
		where w.app_domain is not null and s.kind = 'app' and sv.public_ip is not null and sv.removed_at is null and (s.settings->>'port')::int > 0
		  and coalesce(s.settings->>'schedule', '') = ''
		order by p.created_at, p.id, s.created_at, s.id`)
	if err != nil {
		if c.Logf != nil {
			c.Logf("app-domain DNS records: %v", err)
		}
		return
	}
	type rec struct {
		svc             services.Service
		domain, env, ip string
		kept            string // a kept address's label (#1351)
		server          uuid.UUID
	}
	var list []rec
	complete := true
	for rows.Next() {
		var r rec
		if err := rows.Scan(&r.svc.WorkspaceID, &r.domain, &r.svc.ID, &r.svc.Name, &r.svc.ProjectID, &r.svc.CreatedAt, &r.env, &r.ip, &r.server); err != nil {
			complete = false
			continue
		}
		list = append(list, r)
	}
	rows.Close()
	if rows.Err() != nil {
		complete = false
	}
	// Kept addresses (#1351) get their records too: each is its label
	// under the app domain, at the part's server.
	if krows, err := c.Pool.Query(ctx, `select service_id, label from address_labels where kept`); err != nil {
		complete = false
	} else {
		kept := map[uuid.UUID][]string{}
		for krows.Next() {
			var id uuid.UUID
			var label string
			if krows.Scan(&id, &label) == nil {
				kept[id] = append(kept[id], label)
			}
		}
		krows.Close()
		if krows.Err() != nil {
			complete = false
		}
		for _, r := range list {
			for _, label := range kept[r.svc.ID] {
				k := r
				k.kept = label
				list = append(list, k)
			}
		}
	}
	wanted := map[string]bool{}
	held := map[uuid.UUID]bool{}
	// A server is sent its routes before a record is pointed at it, so a
	// name that moved there (the mark moving when the marked copy is
	// deleted, owner's review of #1370) answers when visitors arrive.
	pushed := map[uuid.UUID]bool{}
	pushFirst := func(r rec) {
		if pushed[r.server] || c.Push == nil {
			return
		}
		pushed[r.server] = true
		c.Push(ctx, r.server)
	}
	for _, r := range list {
		// The same name the dashboard shows (temporaryLabel), so the record
		// made is the address shown.
		var host string
		if r.kept != "" {
			host = r.kept + "." + r.domain
		} else if label, ok := temporaryLabel(ctx, c.Pool, r.svc, r.env); ok {
			host = appHost(label, r.env, r.domain)
		} else {
			// No name it may answer at (every form held): no record. Only
			// while it still has a label stored, whose record may be its
			// own, is its workspace's sweep held (#1376); never another's.
			if ownLabel(ctx, c.Pool, r.svc) != "" {
				held[r.svc.WorkspaceID] = true
			}
			continue
		}
		wanted[recordKey(r.svc.WorkspaceID, host)] = true
		cf, zone, ok, err := integrations.CloudflareFor(ctx, c.Pool, c.Box, r.svc.WorkspaceID, host, c.CloudflareURL)
		if err != nil || !ok {
			continue
		}
		// A record Stackstead tracks moves only from the address it set
		// (#1140): one the owner pointed elsewhere by hand stays theirs.
		var from, state string
		var moving []string
		var made bool
		switch qerr := c.Pool.QueryRow(ctx, `select ip, moving_ips, state, made from dns_records where host = $1 and kind = $2 and workspace_id = $3`,
			host, recordApp, r.svc.WorkspaceID).Scan(&from, &moving, &state, &made); {
		case qerr == nil && state == "removed":
			continue // the owner removed it: not managed until added back (#1249)
		case errors.Is(qerr, pgx.ErrNoRows) || qerr == nil && from == "" && len(moving) == 0:
			// Nothing tracked: a record of Stackstead's is made or fixed.
			// (One left as not Stackstead's, or failed, is tried again
			// without sending the server anything.)
			if errors.Is(qerr, pgx.ErrNoRows) {
				pushFirst(r)
			}
			// Only a record already at this address is taken as its own: one
			// of Stackstead's at another address may be another workspace's in
			// the same zone, as domain.add rules (#104, #1452 item 1). Taken,
			// the later workspace's sweep would delete it.
			off := false
			_, _, err = cf.EnsureFrom(ctx, zone, host, []string{}, r.ip, &off)
		case qerr != nil:
			continue // without what it tracks, nothing is moved; tried again next run
		default:
			if from != r.ip {
				pushFirst(r)
			}
			markMoving(ctx, c.Pool, r.svc.WorkspaceID, recordApp, host, r.ip)
			// An app record is made without the proxy, and only while
			// Stackstead has never made it: gone after that, the owner
			// removed it (#1249).
			off := false
			want := &off
			if made {
				want = nil
			}
			var what string
			what, _, err = cf.EnsureFrom(ctx, zone, host, olds(r.ip, append([]string{from}, moving...)...), r.ip, want)
			if what == "missing" && err == nil {
				noteRemoved(ctx, c.Pool, r.svc.WorkspaceID, recordApp, host)
				if c.Logf != nil {
					c.Logf("the DNS record for %s was removed at Cloudflare: Stackstead stopped managing it", host)
				}
				continue
			}
		}
		if err != nil && c.Logf != nil {
			c.Logf("DNS record for %s: %v", host, err)
		}
		noteRecord(ctx, c.Pool, r.svc.WorkspaceID, recordApp, host, r.ip, err)
	}
	// Only a complete list may remove anything (#559).
	if complete {
		// The app rows are written only here, under the sync lock, so the list
		// made above is complete for every row the sweep reads.
		c.sweepRecords(ctx, recordApp, func(ctx context.Context) (map[string]bool, bool) {
			// A held workspace keeps every record it has.
			for ws := range held {
				rows, err := c.Pool.Query(ctx, `select host from dns_records where kind = $1 and workspace_id = $2`, recordApp, ws)
				if err != nil {
					return nil, false
				}
				hosts, err := pgx.CollectRows(rows, pgx.RowTo[string])
				if err != nil {
					return nil, false
				}
				for _, h := range hosts {
					wanted[recordKey(ws, h)] = true
				}
			}
			return wanted, true
		})
	}
	c.moveDomainRecords(ctx)
	c.sweepDomainRecords(ctx)
}

// RenewDue reports whether a stored PEM certificate expires within
// RenewBefore of now. One that can't be read is due.
func RenewDue(certPEM []byte, now time.Time) bool {
	b, _ := pem.Decode(certPEM)
	if b == nil {
		return true
	}
	leaf, err := x509.ParseCertificate(b.Bytes)
	if err != nil {
		return true
	}
	return leaf.NotAfter.Sub(now) < RenewBefore
}

// ACME obtains real certificates from Let's Encrypt with certmagic, proving
// names through Cloudflare DNS.
type ACME struct {
	DataDir string
	Email   string
	Staging bool
}

// Obtain implements Issuer.
func (a ACME) Obtain(ctx context.Context, ws uuid.UUID, token string, hosts []string) ([]byte, []byte, time.Time, error) {
	// Each workspace keeps its own certificates and keys: in one shared
	// folder, keyed by name only, a certificate and private key one
	// workspace obtained could be handed to another (#106).
	storage := &certmagic.FileStorage{Path: a.DataDir + "/dns01/" + ws.String()}
	cfg := certmagic.NewDefault()
	cfg.Storage = storage
	ca := certmagic.LetsEncryptProductionCA
	if a.Staging {
		ca = certmagic.LetsEncryptStagingCA
	}
	issuer := certmagic.NewACMEIssuer(cfg, certmagic.ACMEIssuer{
		CA: ca, Email: a.Email, Agreed: true, DisableHTTPChallenge: true, DisableTLSALPNChallenge: true,
		DNS01Solver: &certmagic.DNS01Solver{DNSManager: certmagic.DNSManager{DNSProvider: &cloudflare.Provider{APIToken: token}}},
	})
	cfg.Issuers = []certmagic.Issuer{issuer}
	name := hosts[0]
	// ObtainCertSync does nothing when a certificate is already stored, so a
	// stored one near expiry is renewed, forced: certmagic's own window may
	// be later than RenewBefore (#556).
	stored, err := storage.Load(ctx, certmagic.StorageKeys.SiteCert(issuer.IssuerKey(), name))
	switch {
	case err == nil && RenewDue(stored, time.Now()):
		err = cfg.RenewCertSync(ctx, name, true)
	case err == nil:
		// Stored and not near expiry: hand it back as it is.
	default:
		err = cfg.ObtainCertSync(ctx, name)
	}
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	cert, err := storage.Load(ctx, certmagic.StorageKeys.SiteCert(issuer.IssuerKey(), name))
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	key, err := storage.Load(ctx, certmagic.StorageKeys.SitePrivateKey(issuer.IssuerKey(), name))
	if err != nil {
		return nil, nil, time.Time{}, err
	}
	notAfter := time.Now().Add(60 * 24 * time.Hour)
	if b, _ := pem.Decode(cert); b != nil {
		if leaf, err := x509.ParseCertificate(b.Bytes); err == nil {
			notAfter = leaf.NotAfter
		}
	}
	return cert, key, notAfter, nil
}
