package alerts

// The cause of a site failing, slow or down, and of a server that stopped
// reporting (design 2026-11-20-alert-cause, 7.3).

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// SiteCause is why a service's site has errors, is slow, or is down
// (address is the checked address, for Site down).
func (r *Rules) SiteCause(ctx context.Context, ws, svc, server uuid.UUID, kind string, began time.Time, address string) *Cause {
	q := r.pool()
	if server == uuid.Nil {
		_ = q.QueryRow(ctx, `select e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server)
	}
	// 1. Its server stopped reporting.
	if c := r.serverCauseFirst(ctx, ws, server); c != nil {
		return c
	}
	// 1b. Visitors cannot reach its server, or every site on it failed at
	// once (#298): the server's alert speaks for it.
	if c := r.serverOutage(ctx, ws, server); c != nil {
		return c
	}
	// 2. The service itself is not running.
	var name string
	_ = q.QueryRow(ctx, `select name from services where id = $1`, svc).Scan(&name)
	for _, k := range []string{KindCrashing, KindStopped} {
		if id, ok := OpenID(ctx, q, &ws, k, svc); ok {
			text := name + " is not running: its copies keep crashing."
			if k == KindStopped {
				text = name + " is not running: it has no running copy."
			}
			return &Cause{Strength: Known, Text: text, Short: name + " is not running", CausedBy: &id,
				Todo: "Open " + name + "'s alert.", Action: &CauseAction{Label: "Open " + name + "'s alert", Link: alertLink(ws, id)}}
		}
	}
	// 3. Its certificate has expired.
	if kind == KindSiteDown && address != "" {
		var notAfter time.Time
		host := address
		if i := strings.IndexAny(host, "/:"); i >= 0 {
			host = host[:i]
		}
		if err := q.QueryRow(ctx, `select not_after from certificates where workspace_id = $1 and $2 = any(hosts) and not_after is not null
			order by not_after desc limit 1`, ws, host).Scan(&notAfter); err == nil && notAfter.Before(began) {
			return &Cause{Strength: Known, Text: "The HTTPS certificate for " + host + " expired on " + notAfter.UTC().Format("2 Jan 15:04 UTC") + ".",
				Short: "its certificate expired", Todo: "Open its domains to renew the certificate.",
				Action: &CauseAction{Label: "Open its domains", Link: servicePage(ctx, r.pool(), ws, svc, "domains")}}
		}
	}
	// 4. A database it uses is down.
	if dbName, id, ok := r.databaseDown(ctx, ws, svc); ok {
		return &Cause{Strength: Likely, Text: "Its database, " + dbName + ", is down.", Short: "its database is down",
			Todo: "Open " + dbName + "'s alert: this service cannot work while it is down.", CausedBy: &id,
			Action: &CauseAction{Label: "Open " + dbName + "'s alert", Link: alertLink(ws, id)}}
	}
	// 5. Slow and at its memory limit through the window.
	if kind == KindSlow {
		var share float64
		var n int
		limit := copyLimit(ctx, q, svc)
		_ = q.QueryRow(ctx, `select coalesce(min(mem_bytes::float8 / mem_limit_bytes), 0), count(*)
			from container_samples where service_id = $1 and mem_limit_bytes > 0 and at >= $2`, svc, began).Scan(&share, &n)
		if limit > 0 && n > 0 && share >= 0.95 {
			return &Cause{Strength: Likely, Short: "memory at its limit", Todo: "Give it more memory in its settings.",
				Text:   fmt.Sprintf("It is at its limits: memory at %.0f%% of its %s limit.", share*100, sizeWords(limit)),
				Action: &CauseAction{Label: "Change its memory", Link: servicePage(ctx, r.pool(), ws, svc, "resources")}}
		}
	}
	// 6. A recent change.
	if c, _ := RecentChange(ctx, q, ws, svc, began); c != nil {
		return changeCause(c, began)
	}
	// 7 and 8. No clear cause: what was seen.
	var facts []Fact
	var errorLines int
	_ = q.QueryRow(ctx, `select coalesce(sum(errors), 0) from log_counts where service_id = $1 and minute >= $2`,
		svc, began.Truncate(time.Minute)).Scan(&errorLines)
	if errorLines > 0 {
		at := began
		facts = append(facts, Fact{At: &at, Text: fmt.Sprintf("Its logs have %d error lines since it began", errorLines)})
	}
	if cs, _ := changes(ctx, q, ws, svc, began.Add(-time.Hour), began, 1); len(cs) == 0 {
		facts = append(facts, Fact{Text: "Nothing changed in the hour before: no deploy, setting or variable"})
	}
	return &Cause{Strength: NoClear, Text: "Nothing Stackstead checks explains it.", Short: "no clear cause", Facts: facts,
		Action: &CauseAction{Label: "See its logs from then", Link: logsAt(ctx, r.pool(), ws, svc, began)}}
}

// serverOutage is the open Unreachable or Sites down alert of the server,
// as the known cause of a site's own alert, which then waits under it.
func (r *Rules) serverOutage(ctx context.Context, ws, server uuid.UUID) *Cause {
	if server == uuid.Nil {
		return nil
	}
	var name string
	_ = r.pool().QueryRow(ctx, `select name from servers where id = $1`, server).Scan(&name)
	for _, k := range []string{KindUnreachable, KindSitesDown} {
		id, ok := OpenID(ctx, r.pool(), &ws, k, server)
		if !ok {
			continue
		}
		text, short := "Visitors cannot reach its server, "+name+", on ports 80 and 443.", name+" is unreachable"
		if k == KindSitesDown {
			text, short = "Every site on its server, "+name+", stopped answering at once.", "every site on "+name+" is down"
		}
		return &Cause{Strength: Known, Text: text, Short: short, CausedBy: &id,
			Todo: "Open " + name + "'s alert.", Action: &CauseAction{Label: "Open " + name + "'s alert", Link: alertLink(ws, id)}}
	}
	return nil
}

// ServerCause is why a server stopped reporting: a helper update just
// before, or nothing Stackstead can see.
func (r *Rules) ServerCause(ctx context.Context, ws, server uuid.UUID, began time.Time) *Cause {
	var at time.Time
	var summary string
	err := r.pool().QueryRow(ctx, `select at, summary from activity where workspace_id = $1 and action = 'helper.update'
		and target_kind = 'server' and target_id = $2::uuid::text and at > $3 and at <= $4 order by at desc limit 1`,
		ws, server, began.Add(-10*time.Minute), began).Scan(&at, &summary)
	if err == nil {
		return &Cause{Strength: Likely, Short: "its helper was just updated",
			Text:  "Began " + minutesWords(began.Sub(at)) + " after its helper was updated.",
			Facts: []Fact{{At: &at, Text: summary}},
			Todo:  "Check that its helper runs: systemctl status stackstead-agent, and journalctl -u stackstead-agent -n 50."}
	}
	return &Cause{Strength: NoClear, Short: "no clear cause",
		Text: "Stackstead cannot see inside it; its provider's console shows whether it is running."}
}

// downWith names the services on a server that have open alerts: "shop-web
// is down with it." or "a, b and 2 more are down with it."
func (r *Rules) downWith(ctx context.Context, server uuid.UUID) string {
	rows, err := r.pool().Query(ctx, `select distinct s.name from alerts a
		join services s on a.subject_id = s.id or a.subject_id in (select id from uptime_checks where service_id = s.id)
		join environments e on e.id = s.environment_id
		where e.server_id = $1 and a.state = 'open' and a.kind = any($2) order by s.name`, server, []string{KindStopped, KindCrashing, KindSiteDown, KindErrors})
	if err != nil {
		return ""
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var n string
		if rows.Scan(&n) == nil {
			names = append(names, n)
		}
	}
	switch {
	case len(names) == 0:
		return ""
	case len(names) == 1:
		return " " + names[0] + " is down with it."
	case len(names) <= 3:
		return " " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + " are down with it."
	}
	return fmt.Sprintf(" %s, %s and %d more are down with it.", names[0], names[1], len(names)-2)
}
