package domains

// The DNS records Stackstead makes in connected Cloudflare zones, kept in
// dns_records (migration 00072): what happened to each, so an app-domain
// address that is not Stackstead's is not shown (#562), and so a record
// left behind is removed while it is still Stackstead's and still points at
// the IP it set (#559).

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
)

// Record kinds.
const (
	recordApp    = "app"
	recordDomain = "domain"
)

// noteRecord keeps what making host's record did. A record that is not
// Stackstead's, or that Cloudflare refused, keeps the IP an earlier record
// of Stackstead's had (and any address a move was under way to), so that
// one can still be removed. A record that is Stackstead's ends any move.
// One Stackstead made that the owner has since pointed elsewhere is said
// once in Activity as well (#1245): the dashboard shows the detail on its
// address. One failed call is not shown until a second in a row fails
// (#1249).
func noteRecord(ctx context.Context, q db.Querier, ws uuid.UUID, kind, host, ip string, err error) {
	// What it was before, to say a change once rather than on every run,
	// and whether this workspace ever made it (#1452 item 2).
	var was, wasDetail string
	var failures int
	var made bool
	_ = q.QueryRow(ctx, `select state, detail, failures, made from dns_records where host = $1 and workspace_id = $2 and kind = $3`, host, ws, kind).Scan(&was, &wasDetail, &failures, &made)
	state, detail := "ours", ""
	var left *integrations.NotOursError
	changed := errors.As(err, &left) && left.Changed
	switch {
	case changed && made:
		state, detail = "not-ours", "You changed the DNS record for "+host+" at Cloudflare, so Stackstead left it alone: it still points at "+left.Content+", not "+ip+"."
	case changed:
		// Stackstead's mark, but not made here: another workspace in the
		// same zone, or an earlier install, made it. Not the owner's doing.
		state, detail = "not-ours", "The DNS record for "+host+" at Cloudflare was made by Stackstead, but not by this workspace (another workspace or an earlier install may use it), so it was left alone: it points at "+left.Content+", not "+ip+". If it is yours, point it at "+ip+" at Cloudflare."
	case errors.Is(err, integrations.ErrNotOurs):
		state, detail = "not-ours", host+" already has a DNS record Stackstead did not make, so it was left alone."
	case err != nil:
		state, detail = "failed", "Cloudflare refused the DNS record for "+host+": "+err.Error()
	}
	if state != "ours" {
		ip = ""
	}
	if state == "failed" && was == "removed" {
		return // the owner removed it: a failed call changes nothing (#1249)
	}
	if state == "failed" && was == "ours" && failures == 0 {
		// One failed call is tried again on the next run before the
		// address shows it (#1249): Cloudflare has passing errors. Nothing
		// else changes, so a move cut short is still tracked.
		_, _ = q.Exec(ctx, `update dns_records set failures = failures + 1, updated_at = now() where host = $1 and workspace_id = $2 and kind = $3`, host, ws, kind)
		return
	}
	// made: Stackstead has seen its record in Cloudflare (#1249).
	_, _ = q.Exec(ctx, `insert into dns_records (host, workspace_id, kind, ip, state, detail, made) values ($1, $2, $3, $4, $5, $6, $5 = 'ours')
		on conflict (workspace_id, host) do update set kind = $3,
			ip = case when $5 = 'ours' then $4 else dns_records.ip end,
			moving_ips = case when $5 = 'ours' then '{}' else dns_records.moving_ips end,
			made = dns_records.made or $5 = 'ours',
			failures = case when $5 = 'failed' then dns_records.failures + 1 else 0 end,
			state = $5, detail = $6, updated_at = now()`,
		host, ws, kind, ip, state, detail)
	if changed && (was != state || wasDetail != detail) {
		e := activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "dns.record_left", Summary: detail}
		if kind == recordDomain {
			var id uuid.UUID
			if q.QueryRow(ctx, `select id from domains where host = $1 and workspace_id = $2`, host, ws).Scan(&id) == nil {
				e.TargetKind, e.TargetID = "domain", id.String()
			}
		}
		_ = activity.Insert(ctx, q, e)
	}
}

// removedWords is what an address says of its record the owner removed at
// Cloudflare (#1249, the owner's words).
const removedWords = "You removed this record at Cloudflare, so Stackstead stopped managing it."

// noteRemoved stops managing host's record, which Stackstead made and the
// owner has since deleted at Cloudflare (#1249, the owner's decision): it is
// not made again, and moves leave the name alone. Its last address is kept:
// should the record still be there after all (a wrong empty answer), the
// sweep still removes it once nothing uses the name, as only a record of
// Stackstead's still at that address is ever removed (#559). It is said once
// in Activity, and on the address, which offers to add it back
// (dns.add_back). The caller holds the sync lock.
func noteRemoved(ctx context.Context, q db.Querier, ws uuid.UUID, kind, host string) {
	detail := removedWords
	if kind == recordApp {
		// Said on the address the app answers at instead, so it names its own.
		detail = "You removed the DNS record for " + host + " at Cloudflare, so Stackstead stopped managing it."
	}
	tag, err := q.Exec(ctx, `update dns_records set state = 'removed', detail = $4, updated_at = now()
		where host = $1 and kind = $2 and workspace_id = $3 and state <> 'removed'`, host, kind, ws, detail)
	if err != nil || tag.RowsAffected() == 0 {
		return
	}
	e := activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "dns.record_removed",
		Summary: "You removed the DNS record for " + host + " at Cloudflare, so Stackstead stopped managing it. Add it back from the address if you want Stackstead to keep it."}
	if kind == recordDomain {
		var id uuid.UUID
		if q.QueryRow(ctx, `select id from domains where host = $1 and workspace_id = $2`, host, ws).Scan(&id) == nil {
			e.TargetKind, e.TargetID = "domain", id.String()
		}
	}
	_ = activity.Insert(ctx, q, e)
}

// recordProblem is why host's record of kind, in workspace ws, is not
// Stackstead's, or "" when it is or when Stackstead never tried to make it
// (the owner's own DNS). Another workspace's row for the same name is never
// read (#1245 review: its text carries that workspace's addresses).
func recordProblem(ctx context.Context, q db.Querier, ws uuid.UUID, kind, host string) string {
	var state, detail string
	if err := q.QueryRow(ctx, `select state, detail from dns_records where host = $1 and workspace_id = $2 and kind = $3`, host, ws, kind).Scan(&state, &detail); err != nil || state == "ours" {
		return ""
	}
	return detail
}

// markMoving adds the address host's record is about to be moved to, before
// Cloudflare is asked, so a move cut short leaves no record of Stackstead's
// that nothing tracks (#1140 review). Earlier unfinished moves stay listed.
// The caller holds the sync lock.
func markMoving(ctx context.Context, q db.Querier, ws uuid.UUID, kind, host, to string) {
	_, _ = q.Exec(ctx, `update dns_records set moving_ips = array_append(moving_ips, $3)
		where host = $1 and kind = $2 and workspace_id = $4 and ip <> $3 and not $3 = any(moving_ips)`, host, kind, to, ws)
}

// trackBefore keeps host's record tracked at ip before domain.add asks
// Cloudflare for it (#1204), outside the add's transaction: should the add
// not commit, the record it made is still tracked, and the next sweep
// removes it, as no domain wants it. An earlier record of Stackstead's
// already tracked stays tracked too. The caller holds the sync lock until the add's
// transaction ends, so no sweep reads this row before its domain commits.
func trackBefore(ctx context.Context, q db.Querier, ws uuid.UUID, kind, host, ip string, proxied bool) error {
	tag, err := q.Exec(ctx, `insert into dns_records (host, workspace_id, kind, ip, state, detail, proxied) values ($1, $2, $3, $4, 'ours', '', $5)
		on conflict (workspace_id, host) do update set proxied = $5, updated_at = now(),
			moving_ips = case when dns_records.ip <> $4 and not $4 = any(dns_records.moving_ips)
				then array_append(dns_records.moving_ips, $4) else dns_records.moving_ips end
		where dns_records.kind = $3`, host, ws, kind, ip, proxied)
	if err == nil && tag.RowsAffected() == 0 {
		// This workspace keeps the name's record for an address of the other
		// kind: it is not touched (#1245 review). Another workspace's row of
		// the same name is its own, and is never met here (#104).
		return errTrackedElsewhere
	}
	return err
}

// forgetRemoved makes a row left from an earlier address of host, which the
// owner had removed at Cloudflare, a record Stackstead is still to make
// (#1249 review of #1258): a domain added again is a new address, not the one
// whose record the owner removed. Its last address stays, so a record still
// there is found. Only this workspace's row of this kind is changed.
func forgetRemoved(ctx context.Context, q db.Querier, ws uuid.UUID, kind, host string, proxied bool) error {
	_, err := q.Exec(ctx, `update dns_records set state = 'ours', detail = '', made = false, failures = 0, proxied = $4, updated_at = now()
		where host = $1 and workspace_id = $2 and kind = $3 and state = 'removed'`, host, ws, kind, proxied)
	return err
}

// errTrackedElsewhere: trackBefore found the name's record kept for another
// address.
var errTrackedElsewhere = errors.New("the DNS record of this name is kept for another address")

// olds are the addresses a record of Stackstead's may still be at: the one
// it set and those moves cut short were going to, never to itself.
func olds(to string, addrs ...string) []string {
	var out []string
	for _, a := range addrs {
		if a != "" && a != to {
			out = append(out, a)
		}
	}
	return out
}

// recordKey names one workspace's record of host in a wanted list: two
// workspaces may each keep a record of the same name (#104).
func recordKey(ws uuid.UUID, host string) string { return ws.String() + " " + host }

// sweepRecords removes the records of one kind that are no longer wanted.
// It must be given the complete wanted list, keyed by recordKey: a
// workspace's host missing from it loses its record. A record is removed
// only while it is Stackstead's and points
// at the IP Stackstead set; a host whose zone is no longer connected is
// forgotten.
func (c *Certs) sweepRecords(ctx context.Context, kind string, wanted func(context.Context) (map[string]bool, bool)) {
	// The rows first, then what is wanted: a row and its domain commit
	// together, so any row read here has its domain in the list read after
	// it (#1140 review: a domain just added lost its record otherwise).
	rows, err := c.Pool.Query(ctx, `select host, workspace_id, ip, moving_ips, updated_at from dns_records where kind = $1`, kind)
	if err != nil {
		return
	}
	type rec struct {
		host, ip string
		moving   []string
		at       time.Time
		ws       uuid.UUID
	}
	var all []rec
	for rows.Next() {
		var r rec
		if rows.Scan(&r.host, &r.ws, &r.ip, &r.moving, &r.at) == nil {
			if r.moving == nil {
				r.moving = []string{} // compared below: never NULL
			}
			all = append(all, r)
		}
	}
	rows.Close()
	if rows.Err() != nil {
		return
	}
	keep, ok := wanted(ctx)
	if !ok {
		return
	}
	var gone []rec
	for _, r := range all {
		if !keep[recordKey(r.ws, r.host)] {
			gone = append(gone, r)
		}
	}
	for _, r := range gone {
		addrs := olds("", append([]string{r.ip}, r.moving...)...)
		if len(addrs) > 0 {
			cf, zone, ok, err := integrations.CloudflareFor(ctx, c.Pool, c.Box, r.ws, r.host, c.CloudflareURL)
			if err != nil {
				continue
			}
			if ok {
				failed := false
				for _, ip := range addrs {
					if _, err := cf.RemoveOwn(ctx, zone, r.host, ip); err != nil {
						if c.Logf != nil {
							c.Logf("removing the DNS record for %s: %v", r.host, err)
						}
						failed = true
					}
				}
				if failed {
					continue // tried again next time
				}
				if c.Logf != nil {
					c.Logf("removed the DNS record for %s: nothing uses it now", r.host)
				}
			}
		}
		// One statement, for the row as this sweep read it: a row rewritten
		// meanwhile (the host added again, its record moved) is kept.
		_, _ = c.Pool.Exec(ctx, `delete from dns_records where host = $1 and kind = $2 and updated_at = $3 and ip = $4 and moving_ips = $5 and workspace_id = $6`,
			r.host, kind, r.at, r.ip, r.moving, r.ws)
	}
}

// moveDomainRecords keeps the custom-domain records Stackstead made pointed
// at their server's current address (#1082): a server whose public address
// changed, or a domain whose record was moved elsewhere (the importer's
// switch), no longer leaves its record pointing at an address that may be
// someone else's now. Only a record that is Stackstead's and still at an
// address it set moves (#1140), keeping its proxy setting across an IPv4 and
// IPv6 change (#1245); one the owner changed is left and said (#1245). One
// the owner deleted is not made again: Stackstead stops managing it and says
// so (#1249). A record Cloudflare refused when it was added is made, proxied
// as it was asked for. A Cloudflare error is tried again on the next run.
// The caller holds the sync lock.
func (c *Certs) moveDomainRecords(ctx context.Context) {
	// A host on two parts of one app (#2062) is one record: met once.
	rows, err := c.Pool.Query(ctx, `select distinct on (r.workspace_id, r.host) r.host, r.workspace_id, r.ip, r.moving_ips, r.proxied, r.made, r.state, sv.public_ip from dns_records r
		join domains d on d.host = r.host and d.workspace_id = r.workspace_id
		join services s on s.id = d.service_id join environments e on e.id = s.environment_id
		join servers sv on sv.id = e.server_id
		where r.kind = $1 and r.state in ('ours', 'failed') and sv.removed_at is null and sv.public_ip is not null`, recordDomain)
	if err != nil {
		if c.Logf != nil {
			c.Logf("moving domain DNS records: %v", err)
		}
		return
	}
	type rec struct {
		host, from, ip string
		moving         []string
		proxied        *bool // nil: not known yet
		made           bool  // seen in Cloudflare (#1249)
		state          string
		ws             uuid.UUID
	}
	var list []rec
	for rows.Next() {
		var r rec
		if rows.Scan(&r.host, &r.ws, &r.from, &r.moving, &r.proxied, &r.made, &r.state, &r.ip) == nil {
			list = append(list, r)
		}
	}
	rows.Close()
	for _, r := range list {
		cf, zone, ok, err := integrations.CloudflareFor(ctx, c.Pool, c.Box, r.ws, r.host, c.CloudflareURL)
		if err != nil || !ok {
			continue
		}
		if r.from != r.ip {
			markMoving(ctx, c.Pool, r.ws, recordDomain, r.host, r.ip)
		}
		// A record Stackstead has made is never made again: gone, the owner
		// removed it (#1249). One never made (Cloudflare refused it) is.
		want := r.proxied
		if r.made {
			want = nil
		}
		what, proxied, err := cf.EnsureFrom(ctx, zone, r.host, olds(r.ip, append([]string{r.from}, r.moving...)...), r.ip, want)
		if what == "missing" && err == nil && r.made {
			noteRemoved(ctx, c.Pool, r.ws, recordDomain, r.host)
			if c.Logf != nil {
				c.Logf("the DNS record for %s was removed at Cloudflare: Stackstead stopped managing it", r.host)
			}
			continue
		}
		if what == "missing" && err == nil {
			// Gone, and how it was proxied is not known (a row from before
			// that was kept): not made again, which could expose the
			// server's address, but said. Not a failed call, so shown at
			// once (#1249 item 3 counts only failed calls).
			_, _ = c.Pool.Exec(ctx, `update dns_records set state = 'failed', detail = $2, updated_at = now() where host = $1 and kind = $3 and workspace_id = $4`,
				r.host, "The DNS record for "+r.host+" is missing in Cloudflare, and Stackstead does not know whether it was proxied, so it did not make it again. Make it in Cloudflare, or remove the domain and add it again.",
				recordDomain, r.ws)
			continue
		}
		if err == nil {
			// As Cloudflare has it now, for the next time it must be made.
			_, _ = c.Pool.Exec(ctx, `update dns_records set proxied = $2 where host = $1 and kind = $3 and workspace_id = $4`, r.host, proxied, recordDomain, r.ws)
		}
		// Said when Cloudflare had refused it; one added back was said by
		// dns.add_back.
		if what == "created" && err == nil && r.state == "failed" {
			ws := r.ws
			e := activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "dns.record_made",
				Summary: "Made the DNS record for " + r.host + " in Cloudflare: Cloudflare had refused it before."}
			var id uuid.UUID
			if c.Pool.QueryRow(ctx, `select id from domains where host = $1 and workspace_id = $2`, r.host, r.ws).Scan(&id) == nil {
				e.TargetKind, e.TargetID = "domain", id.String()
			}
			_ = activity.Insert(ctx, c.Pool, e)
		}
		switch {
		case errors.Is(err, integrations.ErrNotOurs):
			if c.Logf != nil {
				c.Logf("left the DNS record for %s alone: it is not Stackstead's", r.host)
			}
		case err != nil:
			if c.Logf != nil {
				c.Logf("the DNS record for %s: %v", r.host, err)
			}
		case what == "created" && c.Logf != nil:
			c.Logf("made the DNS record for %s", r.host)
		case what == "updated" && c.Logf != nil:
			c.Logf("pointed the DNS record for %s at %s, its server's address now", r.host, r.ip)
		}
		noteRecord(ctx, c.Pool, r.ws, recordDomain, r.host, r.ip, err)
	}
}

// moveRecord moves one tracked record of kind from the address Stackstead
// set (from, or moving, where moves cut short were going) to ip, and keeps dns_records in line with what happened: moved
// (tracked at ip), not Stackstead's any more (not-ours, never moved), or
// gone from Cloudflare (forgotten). A Cloudflare error changes nothing here,
// so the next run tries again. The caller holds the sync lock. A zone no longer
// connected says "none" and keeps the row.
func (c *Certs) moveRecord(ctx context.Context, ws uuid.UUID, kind, host, from string, moving []string, ip string) (string, error) {
	cf, zone, ok, err := integrations.CloudflareFor(ctx, c.Pool, c.Box, ws, host, c.CloudflareURL)
	if err != nil {
		return "", err
	}
	if !ok {
		return "none", nil
	}
	// Only a record still at an address Stackstead set moves (#1140).
	markMoving(ctx, c.Pool, ws, kind, host, ip)
	what, err := cf.MoveOwn(ctx, zone, host, olds(ip, append([]string{from}, moving...)...), ip)
	switch {
	case errors.Is(err, integrations.ErrNotOurs):
		noteRecord(ctx, c.Pool, ws, kind, host, ip, err)
		return "", err
	case err != nil:
		return "", err
	case what == "none":
		// The record is gone from Cloudflare. One Stackstead made was
		// removed by the owner, and that is said (#1249); one never made
		// leaves nothing to move, or to remove later.
		var made bool
		_ = c.Pool.QueryRow(ctx, `select made from dns_records where host = $1 and kind = $2 and workspace_id = $3`, host, kind, ws).Scan(&made)
		if made {
			noteRemoved(ctx, c.Pool, ws, kind, host)
			return what, nil
		}
		_, _ = c.Pool.Exec(ctx, `delete from dns_records where host = $1 and kind = $2 and ip = $3 and workspace_id = $4`, host, kind, from, ws)
	default:
		noteRecord(ctx, c.Pool, ws, kind, host, ip, nil)
		if c.Logf != nil && what != "unchanged" {
			c.Logf("pointed the DNS record for %s at %s, its server's address now", host, ip)
		}
	}
	return what, nil
}

// MoveRecord points host's record at ip for the importer's switch (#577),
// under the same lock as every other DNS record change, so a removal and a
// move never both act on it (#1140). Only a record Stackstead made and still
// tracks moves, and only from an address Stackstead set: "none" when it
// tracks no such record (the owner points the name themself), and
// integrations.ErrNotOurs when the owner changed it or took it over. The
// moved record stays tracked, so removing its domain later removes it.
func (c *Certs) MoveRecord(ctx context.Context, ws uuid.UUID, host, ip string) (string, error) {
	c.lockSync()
	defer c.unlockSync()
	var kind, from, state string
	var moving []string
	err := c.Pool.QueryRow(ctx, `select kind, ip, moving_ips, state from dns_records where host = $1 and workspace_id = $2`,
		host, ws).Scan(&kind, &from, &moving, &state)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return "none", nil
	case err != nil:
		return "", err
	case state == "not-ours":
		return "", integrations.ErrNotOurs
	case state == "removed":
		return "none", nil // the owner removed it: not Stackstead's to move (#1249)
	case from == "":
		return "none", nil
	}
	return c.moveRecord(ctx, ws, kind, host, from, moving, ip)
}

// SyncRecords brings every DNS record Stackstead made up to date now: app
// addresses and custom domains follow their servers' addresses. The hub runs
// it when a server's address changes; the loop runs it every few minutes.
func (c *Certs) SyncRecords(ctx context.Context) { c.syncAppRecords(ctx) }

// sweepDomainRecords removes records of domains no longer on any service,
// or on a service whose server was removed (#105).
func (c *Certs) sweepDomainRecords(ctx context.Context) {
	c.sweepRecords(ctx, recordDomain, func(ctx context.Context) (map[string]bool, bool) {
		rows, err := c.Pool.Query(ctx, `select d.workspace_id, d.host from domains d join services s on s.id = d.service_id
			join environments e on e.id = s.environment_id join servers sv on sv.id = e.server_id
			where sv.removed_at is null`)
		if err != nil {
			return nil, false
		}
		wanted := map[string]bool{}
		for rows.Next() {
			var ws uuid.UUID
			var h string
			if rows.Scan(&ws, &h) == nil {
				wanted[recordKey(ws, h)] = true
			}
		}
		rows.Close()
		return wanted, rows.Err() == nil
	})
}

// sweepCertificates deletes the certificates nothing uses any more (#105): a
// custom domain's once the domain is removed (its service deleted, too), an
// app domain's wildcard once the workspace uses another app domain or none.
// A deleted one is no longer renewed, and the workspace's servers get the
// smaller set. A domain or app domain is saved before its certificate is
// asked for, so one being added is never swept.
func (c *Certs) sweepCertificates(ctx context.Context) {
	rows, err := c.Pool.Query(ctx, `delete from certificates c
		where not exists (select 1 from domains d where d.workspace_id = c.workspace_id and c.hosts = array[d.host])
		  and not exists (select 1 from workspaces w where w.id = c.workspace_id and w.app_domain is not null
		                  and c.hosts = array['*.' || w.app_domain])
		returning workspace_id, hosts`)
	if err != nil {
		if c.Logf != nil {
			c.Logf("removing unused certificates: %v", err)
		}
		return
	}
	touched := map[uuid.UUID]bool{}
	for rows.Next() {
		var ws uuid.UUID
		var hosts []string
		if rows.Scan(&ws, &hosts) == nil {
			touched[ws] = true
			if c.Logf != nil {
				c.Logf("removed the certificate for %v: nothing uses it now", hosts)
			}
		}
	}
	rows.Close()
	for ws := range touched {
		c.pushWorkspace(ctx, ws)
	}
}

// sweepAfterRemove is sweepDomainRecords for a domain just removed, taking
// the record sync's lock: a move running at that moment could otherwise
// point the record at a new address the sweep no longer recognises, leaving
// it untracked (#1140).
func (c *Certs) sweepAfterRemove(ctx context.Context) {
	c.lockSync()
	defer c.unlockSync()
	c.sweepDomainRecords(ctx)
}

// RecordNote is why the DNS record of workspace ws's own domain host is not
// Stackstead's, for its address, or "" when it is.
func RecordNote(ctx context.Context, q db.Querier, ws uuid.UUID, host string) string {
	return recordProblem(ctx, q, ws, recordDomain, host)
}

// RecordRemoved reports whether the owner removed own domain host's record
// at Cloudflare, so Stackstead stopped managing it (#1249).
func RecordRemoved(ctx context.Context, q db.Querier, ws uuid.UUID, host string) bool {
	return recordRemoved(ctx, q, ws, recordDomain, host)
}

func recordRemoved(ctx context.Context, q db.Querier, ws uuid.UUID, kind, host string) bool {
	var removed bool
	_ = q.QueryRow(ctx, `select state = 'removed' from dns_records where host = $1 and workspace_id = $2 and kind = $3`, host, ws, kind).Scan(&removed)
	return removed
}

// ManagedHosts says, for the own domains of workspace ws, whether
// Stackstead makes a domain's record in Cloudflare (#858): it keeps that
// record, or the domain is in a connected zone and no record of it is kept
// yet (made once the server connects). A record the owner changed or
// removed there is not. It reads the records and the saved zones once, for
// every domain of a request, and opens no token and calls no one.
func ManagedHosts(ctx context.Context, q db.Querier, ws uuid.UUID) (func(host string) bool, error) {
	states := map[string]string{}
	rows, err := q.Query(ctx, `select host, state from dns_records where workspace_id = $1 and kind = $2`, ws, recordDomain)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var h, st string
		if rows.Scan(&h, &st) == nil {
			states[h] = st
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	zones, err := integrations.SavedZones(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	return func(host string) bool {
		if st, ok := states[host]; ok {
			return st == "ours"
		}
		_, ok := integrations.ZoneFor(zones, host)
		return ok
	}, nil
}
