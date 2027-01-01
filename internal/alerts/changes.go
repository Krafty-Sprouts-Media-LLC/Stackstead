package alerts

// What changed before a problem (design 2026-11-20-alert-cause, 7.6): the
// newest change that reached a running service. Deploys are read from the
// deployments themselves (every way a deploy starts: the dashboard, GitHub,
// CI, the registry, a rollback, a restore), so each names its commit or tag.
// Variables, settings and source are staged: they reach the service only
// through the deploy that applies them, so they count as that deploy, never
// on their own. The few changes that are live when made (domains, a
// database's upgrade or restore) are read from Activity.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// RecentWindow is how long before a problem a change counts as its likely cause.
const RecentWindow = 30 * time.Minute

// liveActions are the Activity actions that change a running service
// without a deploy.
var liveActions = []string{"domain.add", "domain.remove", "database.upgrade", "database.restore_snapshot"}

// Change is one change recorded against a service.
type Change struct {
	At     time.Time
	Who    string
	What   string // "Deployed …" or Activity's summary: names, never a value
	Action string // deploy.start, deploy.rollback, or the Activity action
	Link   string // where to see it in the dashboard
}

// Sentence says the change as a cause's evidence: "Began 4 minutes after
// Adaeze: Deployed shop-web".
func (c Change) Sentence(began time.Time) string {
	return "Began " + minutesWords(began.Sub(c.At)) + " after " + c.Who + ": " + c.What
}

// minutesWords is a short wait as people say it: "less than a minute",
// "1 minute", "4 minutes".
func minutesWords(d time.Duration) string {
	switch m := int(d.Round(time.Minute) / time.Minute); {
	case m == 1:
		return "1 minute"
	case m > 1:
		return fmt.Sprintf("%d minutes", m)
	}
	return "less than a minute"
}

// deployWho names who started a deploy that names no person.
var deployWho = map[string]string{"git": "GitHub", "ci": "CI", "registry": "a new image", "restore": "a restore", "promote": "a promotion"}

// deployWhat says what a deploy did: its commit, or its tag.
func deployWhat(trigger, tag, sha, msg string) string {
	switch {
	case trigger == "rollback" && tag != "":
		return "Rolled back to " + tag
	case trigger == "rollback":
		return "Rolled back"
	case trigger == "restore":
		return "Restored from a backup"
	case msg != "" && sha != "":
		return fmt.Sprintf("Deployed %q (%s)", msg, sha[:min(7, len(sha))])
	case msg != "":
		return fmt.Sprintf("Deployed %q", msg)
	case tag != "":
		return "Deployed " + tag
	}
	return "Deployed"
}

// changes reads the changes to a service between from and to, newest first:
// its succeeded deploys, by when they went live, and its live changes.
func changes(ctx context.Context, q db.Querier, ws, svc uuid.UUID, from, to time.Time, limit int) ([]Change, error) {
	rows, err := q.Query(ctx, `select at, who, trigger, tag, sha, msg, action, kind, target from (
			select d.finished_at as at, d.started_by as who, d.trigger, d.tag, coalesce(d.commit_sha, '') as sha, d.commit_message as msg,
				'' as action, 'deployment' as kind, d.id::text as target
			from deployments d where d.workspace_id = $1 and d.status = 'succeeded' and d.finished_at > $3 and d.finished_at <= $4
				and (d.service_id = $2 or $2 = any(d.service_ids))
			union all
			select a.at, a.actor_label, '', '', '', a.summary, a.action, a.target_kind, coalesce(a.target_id, '') from activity a
			where a.workspace_id = $1 and a.at > $3 and a.at <= $4 and a.action = any($5) and (
				(a.target_kind = 'service' and a.target_id = $2::uuid::text)
				or (a.target_kind = 'domain' and (a.detail->>'serviceId' = $2::uuid::text -- one removed since is in no table (#2282)
					or a.target_id in (select id::text from domains where service_id = $2))))
		) c order by at desc limit $6`, ws, svc, from, to, liveActions, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Change
	// The page a change links to is looked up after the rows are read and
	// closed: asking the pool for a second connection while this one is held
	// open can wait for ever when several callers do it at once (every
	// connection held by a caller waiting for another, #1352).
	var pageOf []string // "" none, else the tab of the service page
	for rows.Next() {
		var c Change
		var trigger, tag, sha, msg, kind, target string
		if err := rows.Scan(&c.At, &c.Who, &trigger, &tag, &sha, &msg, &c.Action, &kind, &target); err != nil {
			return nil, err
		}
		switch kind {
		case "deployment":
			c.What, c.Action = deployWhat(trigger, tag, sha, msg), "deploy.start"
			if trigger == "rollback" {
				c.Action = "deploy.rollback"
			}
			if c.Who == "" {
				c.Who = deployWho[trigger]
			}
			if c.Who == "" {
				c.Who = "a deploy"
			}
			c.Link = "/w/" + ws.String() + "/deployments/" + target
		case "domain":
			c.What = msg
			pageOf = append(pageOf, "domains")
		default:
			c.What = msg
			pageOf = append(pageOf, "")
		}
		if kind == "deployment" {
			pageOf = append(pageOf, "-")
		}
		out = append(out, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	for i, tab := range pageOf {
		if tab != "-" {
			out[i].Link = servicePage(ctx, q, ws, svc, tab)
		}
	}
	return out, nil
}

// RecentChange is the newest change in the 30 minutes before a problem
// began, or nil.
func RecentChange(ctx context.Context, q db.Querier, ws, svc uuid.UUID, began time.Time) (*Change, error) {
	cs, err := changes(ctx, q, ws, svc, began.Add(-RecentWindow), began, 1)
	if err != nil || len(cs) == 0 {
		if errors.Is(err, pgx.ErrNoRows) {
			err = nil
		}
		return nil, err
	}
	return &cs[0], nil
}

// ChangedWithin reports whether anything changed in the window before began.
func ChangedWithin(ctx context.Context, q db.Querier, ws, svc uuid.UUID, began time.Time, window time.Duration) (bool, error) {
	cs, err := changes(ctx, q, ws, svc, began.Add(-window), began, 1)
	return len(cs) > 0, err
}
