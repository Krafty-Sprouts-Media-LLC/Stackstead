// Cancelling the first deploy on Add an app (#1005, owner 2026-12-04): an app
// that never ran and holds no data is taken back, so the drawing's "Stopped.
// Nothing was created." is true; one that did run stays as it is.
package apps

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// newAppWindow is how long after it was made an app can still be taken back
// this way: Add an app's own first deploy, never an app in use.
const newAppWindow = "1 hour"

func registerCancelNew(reg *actions.Registry) {
	reg.Register(actions.Definition{
		// Whoever may add an app may take back the one that never ran.
		Name: "app.cancel_new", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ProjectID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			// Its environments are locked, so no deploy of it starts until
			// this is decided (a deployment holds a key share on its
			// environment).
			if _, err := tx.Exec(ctx, `select id from environments where workspace_id = $1 and project_id = $2 for update`, c.WorkspaceID, p.ID); err != nil {
				return actions.Result{}, err
			}
			ran, err := cannotTakeBack(ctx, tx, c.WorkspaceID, p.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if ran {
				// A part deployed (a database holds data from its first
				// start) or one is still on its way: it stays.
				return actions.Result{Output: map[string]any{"removed": false}}, nil
			}
			res, err := projects.Delete(ctx, tx, reg, c, p, true, true)
			if err != nil {
				return actions.Result{}, err
			}
			res.Output = map[string]any{"removed": true}
			res.Activity.Summary = "Cancelled adding " + p.Name + ": nothing of it had run, so nothing was kept"
			return res, nil
		},
	})
}

// cannotTakeBack says an app has run, may still, or is not new: one of its
// parts deployed, a deploy of it has not ended, or it was made long ago.
func cannotTakeBack(ctx context.Context, tx pgx.Tx, ws, project uuid.UUID) (bool, error) {
	var ran bool
	err := tx.QueryRow(ctx, `select exists (select 1 from projects where id = $2 and created_at < now() - $3::interval)
		or exists (select 1 from deployments d join environments e on e.id = d.environment_id
			where d.workspace_id = $1 and e.project_id = $2 and d.status in ('succeeded', 'queued', 'running'))`,
		ws, project, newAppWindow).Scan(&ran)
	return ran, err
}
