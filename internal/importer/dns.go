package importer

// DNS after a switch (design section 7, step 6): the owner points each
// domain at the new server. Stackstead shows the records, checks them, and
// changes only the Cloudflare records it made itself (the Cloudflare
// connector's rule: a record Stackstead did not make is never touched).

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
)

// Record is a DNS record a domain needs.
type Record struct {
	Host  string `json:"host"`
	Type  string `json:"type"` // A or AAAA
	Value string `json:"value"`
}

// RecordState is what a record looks like now.
type RecordState struct {
	Record
	Done bool     `json:"done"` // it points at the new server
	Seen []string `json:"seen"` // the addresses the name has now
}

// Records are the records the domains need to point at targetIP.
func Records(hosts []string, targetIP string) []Record {
	typ := "A"
	if strings.Contains(targetIP, ":") {
		typ = "AAAA"
	}
	out := make([]Record, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, Record{Host: h, Type: typ, Value: targetIP})
	}
	return out
}

// CheckRecords looks each record's name up.
func CheckRecords(ctx context.Context, r domains.Resolver, recs []Record) []RecordState {
	out := make([]RecordState, 0, len(recs))
	for _, rec := range recs {
		// Done only when every address the name gives is the new server's:
		// an AAAA left pointing at Dokploy sends IPv6 visitors there (#577).
		seen, _ := r.LookupHost(ctx, rec.Host)
		done := len(seen) > 0 && !slices.ContainsFunc(seen, func(a string) bool { return a != rec.Value })
		out = append(out, RecordState{Record: rec, Done: done, Seen: seen})
	}
	return out
}

// CloudflareEnsurer makes a record point somewhere (integrations.Cloudflare).
type CloudflareEnsurer interface {
	Ensure(ctx context.Context, z integrations.Zone, host, ip string, proxied bool) (string, error)
	UpdateOwn(ctx context.Context, z integrations.Zone, host, ip string) (string, error)
}

// EnsureRecords points the records Stackstead made in Cloudflare at the new
// server, and says for each the owner must change it themself.
func EnsureRecords(ctx context.Context, cf CloudflareEnsurer, z integrations.Zone, recs []Record) map[string]string {
	out := map[string]string{}
	for _, rec := range recs {
		// Only records Stackstead made are moved; it never adds one to the
		// owner's zone by itself (#577).
		res, err := cf.UpdateOwn(ctx, z, rec.Host, rec.Value)
		switch {
		case res == "none" && err == nil:
			out[rec.Host] = "No record of Stackstead's here: point it at the new server yourself."
		case errors.Is(err, integrations.ErrNotOurs):
			out[rec.Host] = "Stackstead did not make this record, so change it yourself in Cloudflare."
		case err != nil:
			out[rec.Host] = "Cloudflare did not take the change: " + err.Error()
		default:
			out[rec.Host] = res
		}
	}
	return out
}

// CheckDNS checks, once, the records of every switched service of every
// move that is not over: Cloudflare records Stackstead made are pointed at
// the new server, and what each name points at now is stored on the item.
func (r *Runner) CheckDNS(ctx context.Context, resolver domains.Resolver) {
	rows, err := r.Pool.Query(ctx, `select i.id, m.workspace_id, i.becomes, sv.public_ip from import_items i
		join import_moves m on m.id = i.move_id join services s on s.id = i.service_id
		join environments e on e.id = s.environment_id join servers sv on sv.id = e.server_id
		where i.state = 'switched' and m.state not in ('finished', 'cancelled') and sv.public_ip is not null
		and (i.dns is null or i.dns @> '[{"done": false}]')`)
	if err != nil {
		r.logf("import: dns: %v", err)
		return
	}
	type row struct {
		id, ws uuid.UUID
		b      Becomes
		ip     string
	}
	var todo []row
	for rows.Next() {
		var x row
		var raw []byte
		if rows.Scan(&x.id, &x.ws, &raw, &x.ip) == nil && json.Unmarshal(raw, &x.b) == nil && len(x.b.Domains) > 0 {
			todo = append(todo, x)
		}
	}
	rows.Close()
	for _, x := range todo {
		var hosts []string
		for _, d := range x.b.Domains {
			hosts = append(hosts, d.Host)
		}
		recs := Records(hosts, x.ip)
		for _, rec := range recs {
			if cf, zone, ok, err := integrations.CloudflareFor(ctx, r.Pool, r.Box, x.ws, rec.Host, ""); err == nil && ok {
				EnsureRecords(ctx, cf, zone, []Record{rec})
			}
		}
		raw, _ := json.Marshal(CheckRecords(ctx, resolver, recs))
		if _, err := r.Pool.Exec(ctx, `update import_items set dns = $2 where id = $1`, x.id, raw); err != nil {
			r.logf("import: dns: %v", err)
		}
	}
}

// WatchDNS runs CheckDNS every minute until ctx ends.
func (r *Runner) WatchDNS(ctx context.Context, resolver domains.Resolver) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		r.CheckDNS(ctx, resolver)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
