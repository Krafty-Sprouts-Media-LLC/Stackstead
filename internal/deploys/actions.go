// Deploy actions. This file: discarding staged changes. The deploy, rollback
// and promote actions are registered with the engine.
package deploys

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// RegisterActions adds staged.discard to reg.
func RegisterActions(reg *actions.Registry, box *secrets.Box) {
	reg.Register(actions.Definition{
		Name: "environment.copy", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				FromEnvironmentID uuid.UUID
				Name              string
				ServerID          uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			from, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.FromEnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			out, err := copyEnvironment(ctx, tx, box, c, from, in.Name, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			return out, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "staged.discard", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				IDs           []string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			before, err := Pending(ctx, tx, box, c.WorkspaceID, env.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := Discard(ctx, tx, c.WorkspaceID, env.ID, in.IDs); err != nil {
				return actions.Result{}, err
			}
			after, err := Pending(ctx, tx, box, c.WorkspaceID, env.ID)
			if err != nil {
				return actions.Result{}, err
			}
			n := len(before) - len(after)
			return actions.Result{
				Output:   map[string]any{"discarded": n, "pending": len(after)},
				Activity: activity.Entry{Summary: fmt.Sprintf("Discarded %d staged change(s) in %s", n, env.Name), TargetKind: "environment", TargetID: env.ID.String()},
			}, nil
		},
	})
}
