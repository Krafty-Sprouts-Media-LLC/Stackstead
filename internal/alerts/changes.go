package alerts

// What changed before a problem (design 2026-11-20-alert-cause, 7.6): the
// newest change recorded against a service in Activity, read the way the
// investigation tool recent_changes reads it. Only changes count: what a
// person, a token, GitHub or Stackstead's own deploys did to the service.
// The alert engine's notes, check-ins, scheduled runs, backups and reveals
// are not changes.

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

// changeActions are the Activity actions that change what a service runs.
var changeActions = []string{
	"deploy.start", "deploy.rollback", "deploy.promote", "deploy.retry",
	"variable.set", "variable.delete",
	"service.update_settings", "service.set_source", "service.switch_source", "service.set_required_vars",
	"domain.add", "domain.remove",
	"database.upgrade", "database.restore_snapshot", "database.link",
	"environment.set_branch", "compose.reimport",
}

// Change is one change recorded against a service.
type Change struct {
	At     time.Time
	Who    string
	What   string // Activity's summary: names, never a value
	Action string
	Link   string // where to see it in the dashboard
}

// Sentence says the change as a cause's evidence: "Began 4 minutes after
// Adaeze: Deployed shop-web".
func (c Change) Sentence(began time.Time) string {
	m := int(began.Sub(c.At).Round(time.Minute) / time.Minute)
	when := "less than a minute"
	switch {
	case m == 1:
		when = "1 minute"
	case m > 1:
		when = fmt.Sprintf("%d minutes", m)
	}
	return "Began " + when + " after " + c.Who + ": " + c.What
}

// changes reads the changes to a service between from and to, newest first.
func changes(ctx context.Context, q db.Querier, ws, svc uuid.UUID, from, to time.Time, limit int) ([]Change, error) {
	rows, err := q.Query(ctx, `select a.at, a.actor_label, a.summary, a.action, a.target_kind, coalesce(a.target_id, '') from activity a
		where a.workspace_id = $1 and a.at > $3 and a.at <= $4 and a.action = any($5) and (
			(a.target_kind = 'service' and a.target_id = $2::uuid::text)
			or (a.target_kind = 'deployment' and a.target_id in (select id::text from deployments where $2::uuid = any(service_ids) or service_id = $2::uuid))
			or (a.target_kind = 'variable' and a.target_id in (select v.id::text from variables v join services s on s.environment_id = v.environment_id
				where s.id = $2 and (v.service_id = $2 or v.service_id is null)))
			or (a.target_kind = 'domain' and a.target_id in (select id::text from domains where service_id = $2))
			or (a.target_kind = 'environment' and a.target_id = (select environment_id::text from services where id = $2)))
		order by a.at desc limit $6`, ws, svc, from, to, changeActions, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Change
	for rows.Next() {
		var c Change
		var kind, target string
		if err := rows.Scan(&c.At, &c.Who, &c.What, &c.Action, &kind, &target); err != nil {
			return nil, err
		}
		switch kind {
		case "deployment":
			c.Link = "/w/" + ws.String() + "/deployments/" + target
		case "variable":
			c.Link = servicePage(ws, svc, "variables")
		case "domain":
			c.Link = servicePage(ws, svc, "domains")
		default:
			c.Link = servicePage(ws, svc, "")
		}
		out = append(out, c)
	}
	return out, rows.Err()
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
