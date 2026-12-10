package alerts

// Out-of-memory kills (#306, design 0016), from what each server's helper
// placed (oom_kills): a part that lost processes to the out-of-memory
// killer, and a server that ran out of memory as a whole. A copy that died
// of memory is still told by Crashing; while Crashing is open for a part,
// its kills are not told again.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Kinds of out-of-memory alert.
const (
	// KindOOMKill is a part that lost processes to the out-of-memory killer.
	KindOOMKill = "oom-kill"
	// KindServerOOM is a server that ran out of memory as a whole.
	KindServerOOM = "server-oom"
)

// Points of both rules.
const (
	oomWindow = 5 * time.Minute  // a kill in this window fires
	oomQuiet  = 30 * time.Minute // none in this long clears
)

// oomKillRule is the part's alert. A kill counts from when it happened or,
// for a sample held while the control server was away, when it arrived. It
// waits while the part deploys (the
// caller does not call it then) and while its Crashing alert is open.
func (r *Rules) oomKillRule(ctx context.Context, s watched, now time.Time) error {
	var atCap, wide int64
	var last, first *time.Time
	since := r.since(ctx, s.id, now, oomWindow)
	if err := r.pool().QueryRow(ctx, `select coalesce(sum(kills) filter (where at_limit and greatest(at, received_at) > $2), 0),
			coalesce(sum(kills) filter (where not at_limit and greatest(at, received_at) > $2), 0), max(greatest(at, received_at)),
			min(at) filter (where greatest(at, received_at) > $2 and received_at > at + interval '1 minute')
		from oom_kills where service_id = $1 and greatest(at, received_at) > $3 and greatest(at, received_at) <= $4`,
		s.id, since, now.Add(-oomQuiet), now).Scan(&atCap, &wide, &last, &first); err != nil {
		return err
	}
	if last == nil {
		return r.E.Clear(ctx, &s.ws, KindOOMKill, s.id)
	}
	// A deploy that succeeded, whose new copies started after the last
	// kill, replaced the copies that lost processes, with the memory now set
	// (raised, say): what the alert said no longer holds, so it clears; a
	// kill after it opens it again (#1705). A kill while the build or pull
	// ran is the old copies'; one after its start step began may be the new
	// copy's, under the new limit, so it keeps the alert.
	var deployed *time.Time
	if err := r.pool().QueryRow(ctx, `select max(coalesce(
			(select st.started_at from deployment_steps st where st.deployment_id = d.id and st.key = 'start'), d.finished_at))
		from deployments d
		where d.workspace_id = $3 and (d.service_id = $1 or $1 = any(d.service_ids)) and d.status = 'succeeded'
			and d.finished_at is not null and d.finished_at <= $2`, s.id, now, s.ws).Scan(&deployed); err != nil {
		return err
	}
	if deployed != nil && deployed.After(*last) {
		return r.E.Clear(ctx, &s.ws, KindOOMKill, s.id)
	}
	// A copy that died of memory is Crashing's to tell, as it always was:
	// its kill is not told again here. For a sample held while the control
	// server was away, deaths are looked for back to its first kill, less a
	// minute, so its deaths come with its kills; otherwise only in the window.
	from := since
	if first != nil && first.Add(-time.Minute).Before(from) {
		from = first.Add(-time.Minute)
	}
	var died int64
	if err := r.pool().QueryRow(ctx, `select count(*) from service_deaths where service_id = $1 and oom_killed and at > $2 and at <= $3`,
		s.id, from, now).Scan(&died); err != nil {
		return err
	}
	if atCap+wide <= died {
		return nil // none in the last 5 minutes but copies that died: it stays as it is
	}
	if _, crashing := OpenID(ctx, r.pool(), &s.ws, KindCrashing, s.id); crashing {
		return nil // Crashing already says it
	}
	limit := copyLimit(ctx, r.pool(), s.id)
	var what, matters string
	switch {
	case atCap > 0:
		capWords := "its memory limit"
		if limit > 0 {
			capWords = "its " + sizeWords(limit) + " memory limit"
		}
		what = fmt.Sprintf("%s hit %s and lost %s to the out-of-memory killer in 5 minutes.", s.name, capWords, processes(atCap))
		if wide > 0 {
			what += fmt.Sprintf(" It lost %s more when %s ran out of memory.", processes(wide), r.serverName(ctx, s.server))
		}
		matters = "Each killed process drops what it was doing, such as a request in progress, and the part keeps running short of memory."
	case limit > 0:
		what = fmt.Sprintf("%s lost %s when %s ran out of memory, before reaching its %s limit.", s.name, processes(wide), r.serverName(ctx, s.server), sizeWords(limit))
		matters = "Each killed process drops what it was doing, such as a request in progress. The whole server is short of memory."
	default:
		what = fmt.Sprintf("%s lost %s when %s ran out of memory. It has no memory limit.", s.name, processes(wide), r.serverName(ctx, s.server))
		matters = "Each killed process drops what it was doing, such as a request in progress. Without a limit, it can take memory the other apps need."
	}
	detail := ""
	if names := r.oomNames(ctx, `service_id = $1`, s.id, now); names != "" {
		detail = "Processes killed: " + names + "."
	}
	return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindOOMKill, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Action,
		Title:   "Out of memory: " + s.name,
		What:    what,
		Matters: matters,
		Todo:    "Open its memory limit: give it more, or find what grows in its logs.",
		Detail:  detail,
		Link:    servicePage(ctx, r.pool(), s.ws, s.id, "resources"),
	})
}

// processes is "1 process" or "23 processes".
func processes(n int64) string {
	if n == 1 {
		return "1 process"
	}
	return fmt.Sprintf("%d processes", n)
}

// oomNames lists the named processes killed in the last 5 minutes where
// cond holds ($1 is its subject): "php-fpm ×23, php ×1".
func (r *Rules) oomNames(ctx context.Context, cond string, subject uuid.UUID, now time.Time) string {
	rows, err := r.pool().Query(ctx, `select process, sum(kills) from oom_kills where `+cond+` and process <> '' and greatest(at, received_at) > $2 and greatest(at, received_at) <= $3
		group by process order by sum(kills) desc, process limit 5`, subject, now.Add(-oomWindow), now)
	if err != nil {
		return ""
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		var n int64
		if rows.Scan(&p, &n) == nil {
			out = append(out, fmt.Sprintf("%s ×%d", p, n))
		}
	}
	return strings.Join(out, ", ")
}

func (r *Rules) serverName(ctx context.Context, id uuid.UUID) string {
	var name string
	if r.pool().QueryRow(ctx, `select name from servers where id = $1`, id).Scan(&name) != nil || name == "" {
		return "its server"
	}
	return name
}

// oomJobWords is how a server alert names Stackstead's own pieces.
var oomJobWords = map[string]string{
	"backup":      "Stackstead's backup job",
	"base-backup": "Stackstead's database archive job",
	"restore":     "Stackstead's restore job",
	"files":       "Stackstead's file job",
	"builder":     "Stackstead's builder",
	"proxy":       "Stackstead's web proxy",
}

// serverOOMRule is the server's alert: it fires on kills the whole server
// running out caused, never on kills at a cap. It stays quiet when every
// such kill is in parts whose Crashing alert is open.
func (r *Rules) serverOOMRule(ctx context.Context, ws, server uuid.UUID, name string, now time.Time) error {
	type entry struct {
		svc     *uuid.UUID
		part    string
		noLimit bool
		job     string
		process string
		kills   int64
	}
	var any30 bool
	if err := r.pool().QueryRow(ctx, `select exists (select 1 from oom_kills where server_id = $1 and not at_limit and greatest(at, received_at) > $2 and greatest(at, received_at) <= $3)`,
		server, now.Add(-oomQuiet), now).Scan(&any30); err != nil {
		return err
	}
	if !any30 {
		return r.E.Clear(ctx, &ws, KindServerOOM, server)
	}
	var list []entry
	rows, err := r.pool().Query(ctx, `select k.service_id, coalesce(s.name, ''), coalesce((s.live_settings ->> 'memoryBytes')::bigint, 0) = 0,
			coalesce(k.job, ''), k.process, sum(k.kills)
		from oom_kills k left join services s on s.id = k.service_id
		where k.server_id = $1 and not k.at_limit and greatest(k.at, k.received_at) > $2 and greatest(k.at, k.received_at) <= $3
		group by 1, 2, 3, 4, 5 order by sum(k.kills) desc, 2, 4, 5`, server, now.Add(-oomWindow), now)
	if err != nil {
		return err
	}
	for rows.Next() {
		var e entry
		if err := rows.Scan(&e.svc, &e.part, &e.noLimit, &e.job, &e.process, &e.kills); err != nil {
			rows.Close()
			return err
		}
		list = append(list, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(list) == 0 {
		return nil // kills in the last 30 minutes, none in the last 5: it stays as it is
	}
	var total int64
	explained := true
	named := false
	var parts []string
	for _, e := range list {
		total += e.kills
		named = named || e.process != ""
		if e.svc == nil {
			explained = false
		} else if _, crashing := OpenID(ctx, r.pool(), &ws, KindCrashing, *e.svc); !crashing {
			explained = false
		}
		var who string
		switch {
		case e.job != "":
			who = oomJobWords[e.job]
			if e.process != "" {
				who += " (" + e.process + ")"
			}
			who += fmt.Sprintf(" ×%d", e.kills)
		case e.svc != nil:
			part := e.part
			if part == "" {
				part = "a removed part"
			}
			if e.process != "" {
				who = fmt.Sprintf("%s's %s ×%d", part, e.process, e.kills)
			} else {
				who = fmt.Sprintf("%s ×%d", part, e.kills)
			}
			if e.noLimit && e.part != "" {
				who += " (no memory limit)"
			}
		case e.process != "":
			who = fmt.Sprintf("%s ×%d outside Stackstead's apps", e.process, e.kills)
		default:
			who = fmt.Sprintf("%s outside Stackstead's apps, not named", processes(e.kills))
		}
		parts = append(parts, who)
	}
	if explained {
		return nil // every kill is in parts whose Crashing alert says it
	}
	what := fmt.Sprintf("%s ran out of memory: the kernel killed %s in 5 minutes", name, processes(total))
	if named {
		what += ": " + strings.Join(parts, ", ")
	}
	what += "."
	return r.E.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindServerOOM, SubjectKind: "server", SubjectID: server, Name: name, Severity: Outage,
		Title:   "Server out of memory: " + name,
		What:    what,
		Matters: "When the whole server runs out of memory, every app on it slows down or stops.",
		Todo:    "Open the server's memory to see each app's limit and what is set aside: give the apps with no limit one, or give the server more memory.",
		Link:    "/w/" + ws.String() + "/servers/" + server.String(),
	})
}
