package backups

// The move's own actions (#546). Stop: an owner ends a move that has not
// switched, at any step, and it is put back as a failure is: A's quiet
// time, if it began, is undone and B's copies go. It is the way out of a
// move that waits or seems stuck.

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func registerMoveActions(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "move.stop", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				MoveID uuid.UUID `json:"moveId"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var env uuid.UUID
			var state, app string
			err := tx.QueryRow(ctx, `select mv.environment_id, mv.state, p.name from moves mv join environments e on e.id = mv.environment_id
				join projects p on p.id = e.project_id where mv.workspace_id = $1 and mv.id = $2 for update of mv`, c.WorkspaceID, in.MoveID).
				Scan(&env, &state, &app)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			if state != moves.StateRunning {
				return actions.Result{}, actions.Invalid("This move has already ended, or switched; stopping it puts nothing back.")
			}
			why := "Stopped by " + c.Actor.Label + "."
			id := in.MoveID
			return actions.Result{
				Output:      map[string]any{"stopping": true},
				Activity:    activity.Entry{Summary: "Stopped moving " + app, TargetKind: "environment", TargetID: env.String()},
				AfterCommit: func() { d.goRestore(func(ctx context.Context) { d.PutBackMove(ctx, id, why) }) },
			}, nil
		},
	})
}
