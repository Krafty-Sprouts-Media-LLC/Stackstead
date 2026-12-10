// A database's update within its major version (#710;
// redesign/compare-db-minor-updates-v1.html): suggested on its part panel
// when the daily check (internal/dbupdates) found a newer one, never done by
// itself. The update is a deploy of the database part with its own tag
// pinned to the newer image's digest, and the live settings as they are:
// staged changes wait. A PostgreSQL database gets a snapshot first, and a
// MariaDB or MySQL one its normal backup, waited for (review of #1489). The old
// copy stops before the new one starts (one copy at a time), and if the new
// one does not start, the deploy fails and the server goes back to what it
// ran, the same image on the same data: a minor version reads the same
// files. How it ended is said in Activity.
package deploys

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// engineName is how an engine is named to people.
func engineName(engine string) string { return databases.EngineName(engine) }

// registerDBUpdateActions adds database.update and database.update.dismiss.
func (e *Engine) registerDBUpdateActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.update", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			d, err := databases.Of(s)
			if err != nil {
				return actions.Result{}, actions.Invalid(s.Name + " is not a database.")
			}
			if s.LiveSettings == nil || s.LiveImage == "" {
				return actions.Result{}, actions.Invalid(s.Name + " has not been deployed yet, so there is nothing to update.")
			}
			var running, newest, ref string
			err = tx.QueryRow(ctx, `select running, newest, newest_ref from database_versions where service_id = $1`, s.ID).Scan(&running, &newest, &ref)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && (newest == "" || ref == "" || running == "" || !databases.NewerVersion(newest, running)) {
				return actions.Result{}, actions.Invalid(s.Name + " already runs the newest " + engineName(d.Engine) + " " + d.Version + " Stackstead knows of.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			name := engineName(d.Engine)
			// What the deploy is, from and to (#1638): the dashboard reads it
			// as "Update Redis 8.12.1 → 8.12.2", then "Updated Redis to 8.12.2".
			label := "Update " + name + " " + running + " → " + newest
			if strings.TrimSpace(running) == "" {
				label = "Updated to " + name + " " + newest
			}
			live := ServiceSnapshot{Image: s.LiveImage, Tag: ref, Settings: *s.LiveSettings}
			dep, err := e.Create(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: &s.ID, Trigger: TriggerDashboard, Actor: c.Actor,
				rollback: map[uuid.UUID]ServiceSnapshot{s.ID: live}, snapshotSelf: d.Engine == databases.Postgres || databases.MySQLLike(d.Engine),
				label: label})
			if err != nil {
				return actions.Result{}, err
			}
			ws, actor := c.WorkspaceID, c.Actor
			return actions.Result{
				Output: map[string]any{"deploymentId": dep},
				Activity: activityEntry("Started updating "+s.Name+" from "+name+" "+running+" to "+newest+". It restarts once; its data stays as it is.",
					"service", s.ID),
				AfterCommit: func() {
					e.Start(dep)
					go e.sayUpdateEnded(ws, actor, s, name, running, newest, dep)
				},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.update.dismiss", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			var newest string
			if err := tx.QueryRow(ctx, `update database_versions set dismissed = newest where service_id = $1 returning newest`, s.ID).Scan(&newest); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return actions.Result{Output: map[string]any{"ok": true}}, nil
				}
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activityEntry("Not updating "+s.Name+" to "+newest+" for now. It is suggested again when a newer version is out.", "service", s.ID),
			}, nil
		},
	})
}

// sayUpdateEnded waits for the update's deploy and says in Activity how it
// ended: updated, or put back on the version it ran.
func (e *Engine) sayUpdateEnded(ws uuid.UUID, actor actions.Actor, s services.Service, name, from, to string, dep uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	d, err := e.Wait(ctx, dep)
	if err != nil {
		return
	}
	var summary string
	switch d.Status {
	case StatusSucceeded:
		summary = "Updated " + s.Name + " from " + name + " " + from + " to " + to + "."
	case StatusFailed:
		why := strings.TrimSuffix(strings.TrimSpace(d.Reason), ".")
		if why == "" {
			why = "it did not start"
		}
		summary = "Put back: " + to + " did not finish (" + why + "), so " + s.Name + " runs " + name + " " + from + " again on the same data. If anything is missing, restore the backup or snapshot taken before the update."
	default:
		summary = "Not updated: the update of " + s.Name + " to " + to + " was stopped before it changed anything."
	}
	_ = activity.Insert(context.Background(), e.d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: string(actor.Kind), ActorID: personBehind(actor),
		ActorLabel: actor.Label, Action: "database.update", TargetKind: "service", TargetID: s.ID.String(), Summary: summary})
}
