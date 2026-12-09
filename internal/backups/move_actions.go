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
				// Name is the app's name typed: asked once A's quiet time
				// is disarmed ("End the quiet time on A").
				Name string `json:"name"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, state, err := d.lockMove(ctx, tx, c.WorkspaceID, in.MoveID)
			if err != nil {
				return actions.Result{}, err
			}
			env, app := m.env, m.app
			switch {
			case state == moves.StateChoose:
				// Nothing is waiting to be removed: the app runs on neither
				// server until an owner keeps the copy on the new one (#1467).
				return actions.Result{}, actions.Invalid(app + " may have writes on both " + m.fromName + " and " + m.toName +
					", so stopping the move does not apply. Keep the copy on " + m.toName + "; the copy on " + m.fromName + " is kept, not deleted.")
			case state == moves.StateSwitched || (state != moves.StateRunning && m.detail.SwitchedAt != nil):
				return actions.Result{}, actions.Invalid(app + " has moved to " + m.toName + "; its quiet time on " + m.fromName +
					" ends when " + m.fromName + " removes the old parts, and the move can no longer be put back.")
			case state != moves.StateRunning:
				return actions.Result{}, actions.Invalid("This move has already ended; stopping it puts nothing back.")
			case m.detail.Disarmed && !strings.EqualFold(strings.TrimSpace(in.Name), app):
				return actions.Result{}, actions.Invalid("Type " + app + " to end the quiet time on " + m.fromName + ". " + app +
					" becomes writable on " + m.fromName + " again and the move is put back: " + m.toName + " does not serve " + app +
					" yet, so nothing written on " + m.toName + " is lost, and the copy made there is not used.")
			}
			// Ended in this transaction, on the row it locked: a switch
			// that comes after finds it ended and never writes.
			why := "Stopped by " + c.Actor.Label + "."
			if m.detail.Disarmed {
				why = "The quiet time on " + m.fromName + " was ended by " + c.Actor.Label + "."
			}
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
	// Keep the copy on B: after A's quiet time ended past the switch, an
	// owner keeps the copy on the new server; A's copy is kept, not
	// deleted. Staying on A (Keep A) is not offered yet (#1470).
	reg.Register(actions.Definition{
		Name: "move.keep", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				MoveID uuid.UUID `json:"moveId"`
				// Server is the server whose copy is kept: the new one.
				Server uuid.UUID `json:"server"`
				Name   string    `json:"name"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, state, err := d.lockMove(ctx, tx, c.WorkspaceID, in.MoveID)
			if err != nil {
				return actions.Result{}, err
			}
			if state != moves.StateChoose {
				return actions.Result{}, actions.Invalid("This move is not waiting for a choice.")
			}
			if in.Server == m.from {
				// Refused before anything changes (#1433 review 3).
				return actions.Result{}, actions.Invalid(keepAWords(m))
			}
			if in.Server != m.to {
				return actions.Result{}, actions.Invalid("Keep the copy on " + m.toName + ".")
			}
			if !strings.EqualFold(strings.TrimSpace(in.Name), m.app) {
				return actions.Result{}, actions.Invalid("Type " + m.app + " to keep its copy on " + m.toName + ". Writes made on " + m.fromName + " since the switch will be missing from " + m.app + ".")
			}
			summary, err := d.keepCopy(ctx, tx, &m)
			if err != nil {
				return actions.Result{}, err
			}
			from, to, ws, env, id := m.from, m.to, m.ws, m.env, m.id
			return actions.Result{
				Output:   map[string]any{"kept": in.Server},
				Activity: activity.Entry{Summary: summary, TargetKind: "environment", TargetID: m.env.String()},
				AfterCommit: func() {
					d.goRestore(func(ctx context.Context) {
						for _, s := range []uuid.UUID{to, from} {
							if d.Push != nil {
								_ = d.Push(ctx, s)
							}
						}
						if d.SyncDNS != nil {
							d.SyncDNS(ctx)
						}
						if n, ok := d.Notify.(MoveNotifier); ok {
							n.MoveChosen(ctx, ws, env)
						}
						// A's quiet time ends now: its parts are gone for
						// good there. undoLeft asks until A says so.
						d.undoAgain(ctx, id)
					})
				},
			}, nil
		},
	})
}

// keepAWords says why the copy on the old server can't be kept.
func keepAWords(m move) string {
	return "Keep the copy on " + m.toName + ". " + m.fromName + "'s database was read-only during the move, so the copy on " + m.toName +
		" has its data; at most a cache's or a session store's last writes are not in it. Staying on " + m.fromName +
		" after an interrupted switch is not offered yet."
}
