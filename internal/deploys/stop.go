// Stop and Start of an app's parts (#2192): environment.stop and
// environment.start for every part of an app's copy, service.stop and
// service.start for one. A stopped part is Paused, in its settings and in
// what runs, as a database's own Stop does (#1034): its server removes its
// containers and keeps its volumes, its addresses answer that it is not
// running, no alert says it is down, and no push, registry check, schedule
// or restart of the server starts it. Start runs what ran before; changes
// waiting for a deploy still wait.
package deploys

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// leaveStoppedOut takes the app's stopped parts out of a group, app or
// staged deploy, which goes on with the rest. A deploy of nothing else is
// refused. A stopped database is not taken out: what uses it needs it, so
// the deploy is refused by name (create).
func leaveStoppedOut(ctx context.Context, q db.Querier, svcs []services.Service) ([]services.Service, error) {
	out := make([]services.Service, 0, len(svcs))
	var first *services.Service
	for _, s := range svcs {
		if s.Kind != services.KindDatabase && Stopped(s) {
			if first == nil {
				first = &s
			}
			continue
		}
		out = append(out, s)
	}
	if len(out) == 0 && first != nil {
		return nil, stoppedWords(ctx, q, *first)
	}
	return out, nil
}

// registerStopActions adds environment.stop, environment.start, service.stop
// and service.start.
func (e *Engine) registerStopActions(reg *actions.Registry) {
	all := func(ctx context.Context, tx pgx.Tx, c actions.Call) (restartTarget, []services.Service, error) {
		var in struct{ EnvironmentID uuid.UUID }
		if err := c.Decode(&in); err != nil {
			return restartTarget{}, nil, err
		}
		t, err := loadTarget(ctx, tx, c, in.EnvironmentID)
		if err != nil {
			return t, nil, err
		}
		parts, err := services.InEnvironment(ctx, tx, c.WorkspaceID, t.env.ID)
		return t, parts, err
	}
	one := func(ctx context.Context, tx pgx.Tx, c actions.Call) (restartTarget, []services.Service, error) {
		var in struct{ ServiceID uuid.UUID }
		if err := c.Decode(&in); err != nil {
			return restartTarget{}, nil, err
		}
		s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
		if err != nil {
			return restartTarget{}, nil, err
		}
		t, err := loadTarget(ctx, tx, c, s.EnvironmentID)
		return t, []services.Service{s}, err
	}
	for _, x := range []struct {
		scope string
		load  func(context.Context, pgx.Tx, actions.Call) (restartTarget, []services.Service, error)
	}{{"environment", all}, {"service", one}} {
		subject := func(t restartTarget, parts []services.Service) (name, kind string, id uuid.UUID) {
			if x.scope == "service" {
				return parts[0].Name, "service", parts[0].ID
			}
			return t.app.Name + " (" + t.env.Name + ")", "environment", t.env.ID
		}
		reg.Register(actions.Definition{
			Name: x.scope + ".stop", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				t, parts, err := x.load(ctx, tx, c)
				if err != nil {
					return actions.Result{}, err
				}
				name, kind, id := subject(t, parts)
				// Parts Stackstead itself holds stay as they are.
				going := slices.DeleteFunc(slices.Clone(parts), func(s services.Service) bool {
					return s.Settings.Paused || s.LiveSettings != nil && s.LiveSettings.Paused
				})
				switch {
				case len(going) == 0:
					return actions.Result{}, actions.Invalid(name + " is stopped already.")
				case !slices.ContainsFunc(going, func(s services.Service) bool { return s.LiveSettings != nil }):
					return actions.Result{}, actions.Invalid(name + " has not started yet, so there is nothing to stop.")
				}
				ids := make([]uuid.UUID, len(going))
				for i, s := range going {
					ids[i] = s.ID
					if err := busy(ctx, tx, c.WorkspaceID, s); err != nil {
						return actions.Result{}, err
					}
				}
				if err := moves.Refuse(ctx, tx, "Stop and Start wait until the move ends.", ids...); err != nil {
					return actions.Result{}, err
				}
				if _, err := tx.Exec(ctx, `update services set settings = (settings - 'held') || '{"paused": true}',
					live_settings = case when live_settings is null then null else (live_settings - 'held') || '{"paused": true}' end
					where workspace_id = $1 and id = any($2)`, c.WorkspaceID, ids); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{
					Output: map[string]any{"ok": true, "parts": namesOf(going)},
					Activity: activityEntry("Stopped "+name+": "+partNames(going)+". Its data, settings, addresses and backups are kept; nothing starts it until someone chooses Start.",
						kind, id),
					AfterCommit: e.pushAfter(t.env.ServerID),
				}, nil
			},
		})
		reg.Register(actions.Definition{
			Name: x.scope + ".start", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				t, parts, err := x.load(ctx, tx, c)
				if err != nil {
					return actions.Result{}, err
				}
				name, kind, id := subject(t, parts)
				back := slices.DeleteFunc(slices.Clone(parts), func(s services.Service) bool { return !s.Settings.Paused || s.Settings.Held })
				if len(back) == 0 {
					return actions.Result{}, actions.Invalid(name + " is not stopped.")
				}
				ids := make([]uuid.UUID, len(back))
				for i, s := range back {
					ids[i] = s.ID
				}
				if err := moves.Refuse(ctx, tx, "Stop and Start wait until the move ends.", ids...); err != nil {
					return actions.Result{}, err
				}
				// A database's memory and CPU changed while it was stopped apply
				// now, as its own Start applies them: what runs is made anew.
				if _, err := tx.Exec(ctx, `update services set settings = settings - 'paused', resumed_at = now(),
					running_spec = case when kind = 'database' and live_settings is not null
						and (settings -> 'memoryBytes' is distinct from live_settings -> 'memoryBytes' or settings -> 'cpu' is distinct from live_settings -> 'cpu')
						then null else running_spec end,
					live_settings = case when live_settings is null then null
						when kind = 'database' then (live_settings - 'paused') || jsonb_strip_nulls(jsonb_build_object('memoryBytes', settings -> 'memoryBytes', 'cpu', settings -> 'cpu'))
						else live_settings - 'paused' end
					where workspace_id = $1 and id = any($2)`, c.WorkspaceID, ids); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{
					Output:      map[string]any{"ok": true, "parts": namesOf(back)},
					Activity:    activityEntry("Started "+name+" again: "+partNames(back)+", as it ran before.", kind, id),
					AfterCommit: e.pushAfter(t.env.ServerID),
				}, nil
			},
		})
	}
}

func namesOf(parts []services.Service) []string {
	n := make([]string, len(parts))
	for i, s := range parts {
		n[i] = s.Name
	}
	return n
}
