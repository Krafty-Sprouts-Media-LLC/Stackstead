// A deploy of an app (#901): one deployment for each deploy group and one for
// each part on its own, started together under one batch and run one after
// another, so each part's result is its own and the Deployments tab can say
// when a deploy partly failed. A rollback of such a deploy brings back each
// of its deployments that went live, again as one batch.
package deploys

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// startInOrder runs a batch's deployments one after another: the next waits
// ("Worker waits for web") until the one before has ended, however it ended.
// A database an earlier one takes along is then up before a later part
// starts against it.
//
// The batch takes the run locks of every part it covers before its first
// deployment starts, and keeps them until its last one ends (#988). Without
// that, a push or registry deploy of Worker made while Web runs would find
// Worker free, run first, and then be overwritten by the batch's own Worker
// deployment, with nobody told. Now it waits for the whole batch and runs
// after it, so the newest image is what stays live.
func (e *Engine) startInOrder(ids []uuid.UUID) {
	go func() {
		bg := context.Background()
		var parts []uuid.UUID
		rows, err := e.d.Pool.Query(bg, `select service_ids from deployments where id = any($1)`, ids)
		if err == nil {
			for rows.Next() {
				var s []uuid.UUID
				if err = rows.Scan(&s); err != nil {
					break
				}
				parts = append(parts, s...)
			}
			rows.Close()
			if err == nil {
				err = rows.Err()
			}
		}
		if err != nil {
			// Each deployment then takes its own locks, as before: still never two at once on a part.
			e.d.Logf("app deploy %v: could not read its parts to hold them, so each part locks on its own: %v", ids, err)
			for _, id := range ids {
				e.run(id)
			}
			return
		}
		slices.SortFunc(parts, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		parts = slices.Compact(parts)
		// A move holds the whole app's deploy before any lock is taken (#546).
		_ = e.waitForMove(bg, parts, func(l moves.Lock) {
			e.d.Logf("app deploy %v: %s", ids, waitWords(l))
		})
		release, err := e.lock(bg, parts, func() {})
		if err != nil { // only when bg ends, which it doesn't; kept for safety
			for _, id := range ids {
				e.run(id)
			}
			return
		}
		defer release()
		// Only these runs, started here, use the batch's locks. A Try again of
		// one of them (Start) takes its own, so it waits for the batch; and a
		// deployment that already has a run going (that Try again) is skipped
		// here rather than run twice.
		for _, id := range ids {
			e.runHolding(id, true)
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
	return waitOrder(out, svcs)
}

// keysInWaitOrder orders a promote's units, each keyed by its deploy group or
// its own part, as waitOrder does (#881).
func keysInWaitOrder(keys []uuid.UUID, dests []services.Service) []uuid.UUID {
	units := make([]unit, len(keys))
	for i, k := range keys {
		k := k
		if slices.ContainsFunc(dests, func(s services.Service) bool { return s.GroupID != nil && *s.GroupID == k }) {
			units[i] = unit{group: &k}
		} else {
			units[i] = unit{service: &k}
		}
	}
	var out []uuid.UUID
	for _, u := range waitOrder(units, dests) {
		if u.group != nil {
			out = append(out, *u.group)
		} else {
			out = append(out, *u.service)
		}
	}
	return out
}

// waitOrder puts a unit after the units holding the parts its own parts
// wait to be healthy for (#881); otherwise, and in a loop, the order stays.
func waitOrder(units []unit, svcs []services.Service) []unit {
	of := func(s services.Service) int {
		for i, u := range units {
			if u.group != nil && s.GroupID != nil && *u.group == *s.GroupID || u.service != nil && *u.service == s.ID {
				return i
			}
		}
		return -1
	}
	byName := map[string]int{}
	for _, s := range svcs {
		byName[s.Name] = of(s)
	}
	after := make([]map[int]bool, len(units))
	for _, s := range svcs {
		i := of(s)
		for _, n := range s.Settings.WaitFor {
			if j, ok := byName[n]; ok && j >= 0 && j != i {
				if after[i] == nil {
					after[i] = map[int]bool{}
				}
				after[i][j] = true
			}
		}
	}
	var out []unit
	done := make([]bool, len(units))
	for len(out) < len(units) {
		next := -1
		for i := range units {
			if done[i] {
				continue
			}
			ready := true
			for j := range after[i] {
				ready = ready && done[j]
			}
			if ready {
				next = i
				break
			}
		}
		if next < 0 { // a loop: the rest keep their order
			for i := range units {
				if !done[i] {
					done[i] = true
					out = append(out, units[i])
				}
			}
			break
		}
		done[next] = true
		out = append(out, units[next])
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
			// Parts that wait for each other across its deployments: none
			// could start, so it is refused as a loop, not told to deploy
			// one of them first (#881 review).
			// Only the parts it deploys and what they wait for: a loop among
			// other parts is not this deploy's (Opus review).
			inEnv := map[string][]string{}
			for _, s := range all {
				inEnv[s.Name] = s.Settings.WaitFor
			}
			waits := map[string][]string{}
			var reach func(n string)
			reach = func(n string) {
				w, ok := inEnv[n]
				if _, seen := waits[n]; seen || !ok {
					return
				}
				waits[n] = w
				for _, m := range w {
					reach(m)
				}
			}
			for _, s := range parts {
				reach(s.Name)
			}
			if loop := WaitLoop(waits); len(loop) > 0 {
				return actions.Result{}, actions.Invalid("Its parts wait for each other to be healthy (" + strings.Join(loop, " waits for ") +
					"), so none of them could ever start. In one part's Settings, Checking that it works, take another off Start it after.")
			}
			// One call for the whole deploy: its parts are locked together,
			// in one sorted order, so two deploys sharing a part (a linked
			// database) cannot lock in opposite orders and deadlock (#977).
			batch := uuid.Must(uuid.NewV7())
			var reqs []Request
			for _, u := range unitsOf(parts) {
				reqs = append(reqs, Request{WorkspaceID: c.WorkspaceID, GroupID: u.group, ServiceID: u.service, Tag: in.Tag, Trigger: TriggerDashboard,
					IncludeStaged: true, Actor: c.Actor, batch: &batch})
			}
			ids, err := e.createAll(ctx, tx, reqs)
			if err != nil {
				return actions.Result{}, err
			}
			var names []string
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
			var reqs []Request
			var summaries []string
			for _, old := range olds {
				req, summary, err := e.rollbackRequest(ctx, tx, c, old, in.How)
				if err != nil {
					return actions.Result{}, err
				}
				req.batch = &batch
				reqs = append(reqs, req)
				summaries = append(summaries, summary)
			}
			// Locked and checked as one, like any deploy: a rollback while a
			// deploy of the same parts is under way is refused (#977).
			ids, err := e.createAll(ctx, tx, reqs)
			if err != nil {
				return actions.Result{}, err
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
			// after it no longer start. Runs are stopped only once this
			// is saved (#977): a cancel that fails to save stops nothing.
			reason := "Cancelled by " + c.Actor.Label + "."
			var cancelled []uuid.UUID
			var names []uuid.UUID
			for _, d := range list {
				switch d.Status {
				case StatusQueued:
					tag, err := tx.Exec(ctx, `update deployments set status = 'cancelled', reason = $2, finished_at = now() where id = $1 and status = 'queued'`, d.ID, reason)
					if err != nil {
						return actions.Result{}, err
					}
					if tag.RowsAffected() == 0 {
						continue
					}
				case StatusRunning, StatusWaiting:
					if rs := e.runOf(d.ID); rs == nil || rs.switched() {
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
				Activity: activityEntry("Cancelled the deploy of "+serviceNames(svcs), "deployment", cancelled[0]),
				AfterCommit: func() {
					// One that switched in the meantime goes on to the end:
					// a switch is never half undone.
					for _, id := range cancelled {
						e.stopRun(id, reason)
					}
				}}, nil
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
