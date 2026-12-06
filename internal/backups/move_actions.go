package backups

// The move's own actions (#546). Stop: an owner ends a move that has not
// switched, at any step, and it is put back as a failure is: A's quiet
// time, if it began, is undone and B's copies go. It is the way out of a
// move that waits or seems stuck.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/movecheck"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func registerMoveActions(reg *actions.Registry, d *Deps) {
	// Move: an owner moves an environment to another server. The check
	// runs again first, as the confirm showed it; the move starts only
	// when it refuses nothing, with the storage it gave (#1416).
	reg.Register(actions.Definition{
		Name: "move.start", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID `json:"environmentId"`
				To            uuid.UUID `json:"to"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if in.To == uuid.Nil {
				return actions.Result{}, actions.Invalid("Choose the server to move to.")
			}
			if d.CheckMove == nil {
				return actions.Result{}, errors.New("moves are not set up on this control server")
			}
			rep, err := d.CheckMove(ctx, c.WorkspaceID, in.EnvironmentID, in.To)
			if errors.Is(err, movecheck.ErrNotFound) {
				return actions.Result{}, ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			if len(rep.Refusals) > 0 {
				return actions.Result{}, actions.Invalid(strings.Join(rep.Refusals, " "))
			}
			var by *uuid.UUID
			if c.Actor.UserID != uuid.Nil {
				u := c.Actor.UserID
				by = &u
			}
			id, err := d.startMove(ctx, tx, MoveInput{WorkspaceID: c.WorkspaceID, EnvID: in.EnvironmentID, To: in.To,
				StorageID: rep.Storage, By: by, Quiet: time.Duration(rep.Quiet) * time.Second})
			if err != nil {
				return actions.Result{}, err
			}
			var app string
			_ = tx.QueryRow(ctx, `select p.name from environments e join projects p on p.id = e.project_id where e.id = $1`, in.EnvironmentID).Scan(&app)
			return actions.Result{
				Output:      map[string]any{"id": id},
				Activity:    activity.Entry{Summary: "Started moving " + app + " to " + rep.ToName, TargetKind: "environment", TargetID: in.EnvironmentID.String()},
				AfterCommit: func() { d.goRestore(func(ctx context.Context) { d.runMove(ctx, id) }) },
			}, nil
		},
	})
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
			// Ended in this transaction, on the row it locked: a switch
			// that comes after finds it ended and never writes.
			why := "Stopped by " + c.Actor.Label + "."
			id := in.MoveID
			if _, err := endMove(ctx, tx, id, why, d.now()); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:      map[string]any{"stopping": true},
				Activity:    activity.Entry{Summary: "Stopped moving " + app, TargetKind: "environment", TargetID: env.String()},
				AfterCommit: func() { d.goRestore(func(ctx context.Context) { d.putBack(ctx, id, why) }) },
			}, nil
		},
	})
}
