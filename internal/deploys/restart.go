// Restarting parts (v6 part panel and app header, gap audit items 18 and 21):
// service.restart restarts one part, environment.restart every part of an
// app's environment. Nothing about a part changes: same version, same
// settings, same container and files. The action answers at once; the
// helper restarts the copies one at a time in the background, and a second
// Activity record says how it went.
//
// Failure leaves the app as it was: parts restart one after another
// (databases first, so the apps come back to a ready database), and the
// first part that does not come back ends the run. The parts after it are
// never touched and keep running; the one that failed keeps its version and
// the server keeps healing it, as for any copy that stops.
package deploys

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// restartPartWait is how long one part may take to restart: every copy's
// stop, start and health check, one copy at a time.
const restartPartWait = 10 * time.Minute

// restartable reports whether a part has something running to restart: it
// was deployed, is not paused, and is not a scheduled job.
func restartable(s services.Service) bool {
	return s.Status == "running" && s.LiveSettings != nil && !s.LiveSettings.Paused && s.LiveSettings.Schedule == ""
}

// deployUnderWay reports whether a deploy of any of ids is queued or running.
func deployUnderWay(ctx context.Context, q db.Querier, wsID uuid.UUID, ids []uuid.UUID) (bool, error) {
	var busy bool
	err := q.QueryRow(ctx, `select exists (select 1 from deployments where workspace_id = $1 and service_ids && $2
		and status in ('queued', 'running', 'waiting'))`, wsID, ids).Scan(&busy)
	return busy, err
}

// tryLock takes a service's deploy lock without waiting; ok is false while a
// deploy (or another restart) has it.
func (e *Engine) tryLock(id uuid.UUID) (release func(), ok bool) {
	e.mu.Lock()
	ch := e.locks[id]
	if ch == nil {
		ch = make(chan struct{}, 1)
		e.locks[id] = ch
	}
	e.mu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, true
	default:
		return nil, false
	}
}

// restartTarget is what a restart action checked: the parts, in order, on
// the environment's server.
type restartTarget struct {
	env   projects.Environment
	app   projects.Project
	parts []services.Service
}

// checkRestart refuses a restart that cannot start now, before anything is
// recorded: nothing to restart, a deploy under way, or the server offline.
func (e *Engine) checkRestart(ctx context.Context, tx pgx.Tx, c actions.Call, t restartTarget) error {
	if len(t.parts) == 0 {
		return actions.Invalid("Nothing in " + t.app.Name + " (" + t.env.Name + ") is running yet, so there is nothing to restart. Deploy it first.")
	}
	ids := make([]uuid.UUID, len(t.parts))
	for i, s := range t.parts {
		ids[i] = s.ID
	}
	busy, err := deployUnderWay(ctx, tx, c.WorkspaceID, ids)
	if err != nil {
		return err
	}
	if busy {
		return actions.Invalid("A deploy of " + t.app.Name + " (" + t.env.Name + ") is under way, so nothing was restarted. Try again once it ends; a deploy starts fresh copies anyway.")
	}
	// A restart during a move would start parts the quiet time stopped, or
	// restart the copies on the server being left (#1388 item 1).
	if err := moves.Refuse(ctx, tx, "Restarts wait until the move ends.", ids...); err != nil {
		return err
	}
	if e.d.Connected != nil && !e.d.Connected(t.env.ServerID) {
		return actions.Invalid("The server " + t.app.Name + " runs on is not connected, so nothing was restarted. Everything keeps running as it was; try again once its helper is back.")
	}
	return nil
}

// partNames lists parts by name: "web", "web and worker", "db, web and worker".
func partNames(parts []services.Service) string {
	n := make([]string, len(parts))
	for i, s := range parts {
		n[i] = s.Name
	}
	if len(n) <= 1 {
		return strings.Join(n, "")
	}
	return strings.Join(n[:len(n)-1], ", ") + " and " + n[len(n)-1]
}

// RestartPart has a part's helper restart its running copies, holding the
// part's deploy lock so no deploy starts meanwhile. It returns the helper's
// own sentence when the part did not come back.
func (e *Engine) RestartPart(ctx context.Context, serverID, serviceID uuid.UUID) error {
	release, ok := e.tryLock(serviceID)
	if !ok {
		return errors.New("a deploy or another restart of it is under way")
	}
	defer release()
	res, err := e.job(ctx, serverID, proto.Job{ID: uuid.NewString(), Kind: proto.JobRestart,
		Service: proto.DesiredService{ID: serviceID.String()}, Timeout: restartPartWait})
	if err != nil {
		return err
	}
	if !res.OK {
		return errors.New(strings.TrimSuffix(res.Message, ".")) // the helper's own sentence
	}
	return nil
}

// restartAll restarts t's parts in order and records how it went.
func (e *Engine) restartAll(name string, c actions.Call, t restartTarget, kind string, target uuid.UUID) {
	restart := e.d.RestartPart
	if restart == nil {
		restart = e.RestartPart
	}
	var done []services.Service
	var failed string
	var left []services.Service
	for i, s := range t.parts {
		// The action's check ran before its commit; a move that began
		// since stops what is left (#1531), between parts: a part whose
		// restart was already sent still finishes.
		if l, err := moves.OfServices(context.Background(), e.d.Pool, s.ID); err != nil || l != nil {
			if l != nil {
				failed = l.Say("Restarts wait until the move ends.")
			} else {
				failed = "Stackstead could not check for a move, so nothing more was restarted: " + err.Error() + "."
			}
			left = t.parts[i:]
			break
		}
		ctx, cancel := context.WithTimeout(context.Background(), restartPartWait+time.Minute)
		err := restart(ctx, t.env.ServerID, s.ID)
		cancel()
		if err != nil {
			failed = s.Name + " did not come back: " + strings.TrimSuffix(err.Error(), ".") + "."
			left = t.parts[i+1:]
			break
		}
		done = append(done, s)
	}
	where := t.app.Name + " (" + t.env.Name + ")"
	var summary string
	switch {
	case failed == "" && len(t.parts) == 1:
		summary = "Restarted " + t.parts[0].Name + " of " + where + "."
	case failed == "":
		summary = "Restarted every part of " + where + ": " + partNames(done) + "."
	default:
		summary = "Could not restart " + where + ". " + failed
		if len(done) > 0 {
			summary += " Already restarted: " + partNames(done) + "."
		}
		if len(left) > 0 {
			summary += " Not touched and still running as before: " + partNames(left) + "."
		}
	}
	entry := actions.Followup(name, c, activity.Entry{Summary: summary, TargetKind: kind, TargetID: target.String()})
	if err := activity.Insert(context.Background(), e.d.Pool, entry); err != nil {
		e.logf("restart: could not record how it went: %v", err)
	}
}

func (e *Engine) logf(format string, args ...any) {
	if e.d.Logf != nil {
		e.d.Logf(format, args...)
	}
}

// registerRestartActions adds service.restart and environment.restart. Both
// need a developer, like deploying: a restart changes no setting but makes
// the app briefly unavailable when it has one copy.
func (e *Engine) registerRestartActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "service.restart", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ServiceID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			t, err := loadTarget(ctx, tx, c, s.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			if !restartable(s) {
				return actions.Result{}, actions.Invalid(s.Name + " has nothing running to restart: it was not deployed yet, is paused, or is a scheduled job that runs on its schedule.")
			}
			t.parts = []services.Service{s}
			if err := e.checkRestart(ctx, tx, c, t); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"restarting": true, "parts": []string{s.Name}},
				Activity: activity.Entry{
					Summary:    "Restarting " + s.Name + " of " + t.app.Name + " (" + t.env.Name + "), one copy at a time. Its version, settings and data stay as they are.",
					TargetKind: "service", TargetID: s.ID.String(),
				},
				AfterCommit: func() { go e.restartAll("service.restart", c, t, "service", s.ID) },
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "environment.restart", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ EnvironmentID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			t, err := loadTarget(ctx, tx, c, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			all, err := services.InEnvironment(ctx, tx, c.WorkspaceID, t.env.ID)
			if err != nil {
				return actions.Result{}, err
			}
			for _, s := range all {
				if restartable(s) {
					t.parts = append(t.parts, s)
				}
			}
			// Databases first: the apps then come back to a ready database.
			slices.SortStableFunc(t.parts, func(a, b services.Service) int {
				return boolOrder(a.Kind != services.KindDatabase, b.Kind != services.KindDatabase)
			})
			if err := e.checkRestart(ctx, tx, c, t); err != nil {
				return actions.Result{}, err
			}
			names := make([]string, len(t.parts))
			for i, s := range t.parts {
				names[i] = s.Name
			}
			return actions.Result{
				Output: map[string]any{"restarting": true, "parts": names},
				Activity: activity.Entry{
					Summary: "Restarting every part of " + t.app.Name + " (" + t.env.Name + "), one at a time: " + partNames(t.parts) +
						". Versions, settings and data stay as they are; a part that does not come back stops the rest.",
					TargetKind: "environment", TargetID: t.env.ID.String(),
				},
				AfterCommit: func() { go e.restartAll("environment.restart", c, t, "environment", t.env.ID) },
			}, nil
		},
	})
}

// loadTarget reads an environment the person may see, and its app.
func loadTarget(ctx context.Context, tx pgx.Tx, c actions.Call, envID uuid.UUID) (restartTarget, error) {
	env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, envID)
	if err != nil {
		return restartTarget{}, err
	}
	app, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, env.ProjectID)
	if err != nil {
		return restartTarget{}, err
	}
	return restartTarget{env: env, app: app}, nil
}

// boolOrder sorts false before true.
func boolOrder(a, b bool) int {
	switch {
	case a == b:
		return 0
	case !a:
		return -1
	}
	return 1
}
