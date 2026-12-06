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
			ran, err := cannotTakeBack(ctx, tx, c, p.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if ran {
				return actions.Result{Output: map[string]any{"removed": false}}, nil
			}
			res, err := projects.Delete(ctx, tx, reg, c, p, true, false)
			if err != nil {
				return actions.Result{}, err
			}
			res.Output = map[string]any{"removed": true}
			res.Activity.Summary = "Cancelled adding " + p.Name + ": nothing of it had run, so nothing was kept"
			return res, nil
		},
	})
}

// cannotTakeBack says an app is not one to take back: it was not made by
// this person through Add an app within the hour, a part was added to it
// since, a deploy of it succeeded or has not ended, or a step other than a
// build, a pull or the wait for GitHub's checks ran (a database started
// holds data, a release step may have written to one). Its backups, if
// any, are kept as project.delete keeps them.
func cannotTakeBack(ctx context.Context, tx pgx.Tx, c actions.Call, project uuid.UUID) (bool, error) {
	var ran bool
	err := tx.QueryRow(ctx, `select not exists (select 1 from activity a where a.workspace_id = $1 and a.action = 'app.create'
			and a.target_kind = 'project' and a.target_id = $5 and a.actor_id = $3 and a.at > now() - $4::interval)
		or exists (select 1 from projects p join environments e on e.project_id = p.id join services s on s.environment_id = e.id
			where p.workspace_id = $1 and p.id = $2 and s.created_at <> p.created_at)
		or exists (select 1 from deployments d join environments e on e.id = d.environment_id
			where d.workspace_id = $1 and e.project_id = $2 and d.status in ('succeeded', 'queued', 'running', 'waiting'))
		or exists (select 1 from deployment_steps st join deployments d on d.id = st.deployment_id join environments e on e.id = d.environment_id
			where d.workspace_id = $1 and e.project_id = $2 and st.run_at is not null
			and st.key <> 'build' and st.key not like 'build:%' and st.key <> 'pull' and st.key not like 'pull:%' and st.key <> 'checks')`,
		c.WorkspaceID, project, c.Actor.UserID, newAppWindow, project.String()).Scan(&ran)
	return ran, err
}
