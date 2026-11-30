// Terminals on a server (Phase 9, task 6): owners switch terminals on or off
// for a server. Off closes the server's own terminal and every app's
// terminal on it, for everyone, owners too, and new ones are refused until
// an owner switches them on again (internal/terminals reads the switch).
package servers

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// registerTerminals adds server.terminals.set, owners only.
func registerTerminals(reg *actions.Registry, d ActionDeps) {
	reg.Register(actions.Definition{
		Name: "server.terminals.set", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServerID uuid.UUID
				On       *bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if in.On == nil {
				return actions.Result{}, actions.Invalid("Say whether terminals are on or off.")
			}
			s, err := lockIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			on := *in.On
			// A key or a person without an account row leaves who blank.
			var by *uuid.UUID
			if c.Actor.UserID != uuid.Nil {
				by = &c.Actor.UserID
			}
			if _, err := tx.Exec(ctx, `update servers set terminals_on = $3, terminals_changed_by = $4, terminals_changed_at = now()
				where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, on, by); err != nil {
				return actions.Result{}, err
			}
			summary := "Switched terminals on for " + s.Name + "."
			var after func()
			if !on {
				summary = "Switched terminals off for " + s.Name + ". Its terminal and every app's terminal on it closed."
				if d.OnTerminalsOff != nil {
					after = func() { d.OnTerminalsOff(s.ID) }
				}
			}
			return actions.Result{
				Output:      map[string]any{"terminalsOn": on},
				Activity:    activity.Entry{Summary: summary, TargetKind: "server", TargetID: s.ID.String()},
				AfterCommit: after,
			}, nil
		},
	})
}
