// A deploy of an app (#901): one deployment for each deploy group and one for
// each part on its own, started together under one batch and run one after
// another, so each part's result is its own and the Deployments tab can say
// when a deploy partly failed. A rollback of such a deploy brings back each
// of its deployments that went live, again as one batch.
package deploys

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// startInOrder runs a batch's deployments one after another: the next waits
// ("Worker waits for web") until the one before has ended, however it ended.
// A database an earlier one takes along is then up before a later part
// starts against it.
func (e *Engine) startInOrder(ids []uuid.UUID) {
	go func() {
		for _, id := range ids {
			e.run(id)
		}
	}()
}

// unit is one deployment of an app's deploy: a deploy group, or a part on its own.
type unit struct {
	group   *uuid.UUID
	service *uuid.UUID
}

// unitsOf turns parts into deployments: a part in a deploy group deploys with
// its group (its release step runs once), any other on its own, in the order
// the parts are given.
func unitsOf(svcs []services.Service) []unit {
	var out []unit
	seen := map[uuid.UUID]bool{}
	for _, s := range svcs {
		if s.GroupID != nil {
			if !seen[*s.GroupID] {
				seen[*s.GroupID] = true
				out = append(out, unit{group: s.GroupID})
			}
			continue
		}
		out = append(out, unit{service: &s.ID})
	}
	return out
}

func (e *Engine) registerBatchActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "deploy.start_app", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				ServiceIDs    []uuid.UUID // the parts to deploy; empty: every part that is not a database
				Tag           string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if _, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID); err != nil {
				return actions.Result{}, err
			}
			all, err := services.InEnvironment(ctx, tx, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			var parts []services.Service
			if len(in.ServiceIDs) == 0 {
				for _, s := range all {
					if s.Kind != services.KindDatabase {
						parts = append(parts, s)
					}
				}
			} else {
				for _, id := range in.ServiceIDs {
					i := slices.IndexFunc(all, func(s services.Service) bool { return s.ID == id })
					if i < 0 {
						return actions.Result{}, projects.ErrNotFound
					}
					if !slices.ContainsFunc(parts, func(s services.Service) bool { return s.ID == id }) {
						parts = append(parts, all[i])
					}
				}
			}
			if len(parts) == 0 {
				return actions.Result{}, actions.Invalid("This environment has no parts to deploy yet. Add one first.")
			}
			batch := uuid.Must(uuid.NewV7())
			taken := map[uuid.UUID]bool{}
			var ids []uuid.UUID
			var names []string
			for _, u := range unitsOf(parts) {
				req := Request{WorkspaceID: c.WorkspaceID, GroupID: u.group, ServiceID: u.service, Tag: in.Tag, Trigger: TriggerDashboard,
					IncludeStaged: true, Actor: c.Actor, batch: &batch, takenAlong: maps.Clone(taken)}
				if err := refuseOverlap(ctx, tx, req); err != nil {
					return actions.Result{}, err
				}
				id, err := e.Create(ctx, tx, req)
				if err != nil {
					return actions.Result{}, err
				}
				d, err := Get(ctx, tx, c.WorkspaceID, id)
				if err != nil {
					return actions.Result{}, err
				}
				// A new database this one takes along is not taken again by
				// the next: it is up by the time the next one runs.
				for _, sid := range d.ServiceIDs {
					taken[sid] = true
				}
				ids = append(ids, id)
			}
			for _, s := range parts {
				names = append(names, s.Name)
			}
			return actions.Result{
				Output:      map[string]any{"deployId": batch, "deploymentIds": ids},
				Activity:    activityEntry("Started a deploy of "+strings.Join(names, ", "), "deployment", ids[0]),
				AfterCommit: func() { e.startInOrder(ids) },
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "deploy.rollback_app", Risk: actions.RiskHigh, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DeployID uuid.UUID // a deploy as the app's list gives it
				How      string    // copy or rebuild, when an image is no longer on the server
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			olds, err := InDeploy(ctx, tx, c.WorkspaceID, in.DeployID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, olds[0].EnvironmentID); err != nil {
				return actions.Result{}, err
			}
			// Only what went live is brought back: a part that failed in that
			// deploy kept the version before it, and is left as it is now.
			olds = slices.DeleteFunc(olds, func(d Deployment) bool { return d.Status != StatusSucceeded || d.Snapshot == nil })
			if len(olds) == 0 {
				return actions.Result{}, actions.Invalid("Nothing went live in that deploy, so there is nothing to roll back to.")
			}
			batch := uuid.Must(uuid.NewV7())
			var ids []uuid.UUID
			var summaries []string
			for _, old := range olds {
				req, summary, err := e.rollbackRequest(ctx, tx, c, old, in.How)
				if err != nil {
					return actions.Result{}, err
				}
				req.batch = &batch
				id, err := e.Create(ctx, tx, req)
				if err != nil {
					return actions.Result{}, err
				}
				ids = append(ids, id)
				summaries = append(summaries, summary)
			}
			return actions.Result{
				Output:      map[string]any{"deployId": batch, "deploymentIds": ids},
				Activity:    activityEntry(strings.Join(summaries, " "), "deployment", ids[0]),
				AfterCommit: func() { e.startInOrder(ids) },
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "deploy.cancel_app", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DeployID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			list, err := InDeploy(ctx, tx, c.WorkspaceID, in.DeployID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, list[0].EnvironmentID); err != nil {
				return actions.Result{}, err
			}
			// Each deployment not yet ended is cancelled; one that has
			// already switched to its new version stays, and the ones
			// after it no longer start.
			reason := "Cancelled by " + c.Actor.Label + "."
			var cancelled []uuid.UUID
			var names []uuid.UUID
			for _, d := range list {
				switch d.Status {
				case StatusQueued:
					if _, err := tx.Exec(ctx, `update deployments set status = 'cancelled', reason = $2, finished_at = now() where id = $1 and status = 'queued'`, d.ID, reason); err != nil {
						return actions.Result{}, err
					}
					e.stopRun(d.ID, reason)
				case StatusRunning, StatusWaiting:
					if !e.stopRun(d.ID, reason) {
						continue
					}
				default:
					continue
				}
				cancelled = append(cancelled, d.ID)
				names = append(names, d.ServiceIDs...)
			}
			if len(cancelled) == 0 {
				return actions.Result{}, actions.Invalid("This deploy has already finished or switched to the new version, so it can no longer be cancelled. Roll back to the deploy before instead.")
			}
			svcs, _ := servicesByID(ctx, tx, c.WorkspaceID, names)
			return actions.Result{Output: map[string]any{"deployId": in.DeployID, "deploymentIds": cancelled},
				Activity: activityEntry("Cancelled the deploy of "+serviceNames(svcs), "deployment", cancelled[0])}, nil
		},
	})
}

// InDeploy lists the deployments of one deploy of an app, oldest first: those
// of its batch, or the one deployment of that id made on its own. Callers
// check project access through its environment.
func InDeploy(ctx context.Context, q db.Querier, wsID, id uuid.UUID) ([]Deployment, error) {
	rows, err := q.Query(ctx, `select `+depCols+` from deployments where workspace_id = $1
		and (batch_id = $2 or (id = $2 and batch_id is null)) order by created_at, id`, wsID, id)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Deployment, error) { return scanDep(r) })
	if err == nil && len(list) == 0 {
		err = projects.ErrNotFound
	}
	return list, err
}
