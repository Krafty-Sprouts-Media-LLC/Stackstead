// What an app hears: whether it matters less, which of its copies is
// production and which others are as loud, and who else is told about it
// (spec section 9). Set by owners, admins and developers who can see it.
package notify

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// appInput changes what an app hears; a field left out stays as it is.
type appInput struct {
	ProjectID       uuid.UUID    `json:"projectId"`
	MattersLess     *bool        `json:"mattersLess"`
	People          *[]uuid.UUID `json:"people"`
	ProductionEnvID *uuid.UUID   `json:"productionEnvId"`
	LoudEnvIDs      *[]uuid.UUID `json:"loudEnvIds"`
}

// registerApp adds project.notify.set.
func registerApp(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "project.notify.set", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in appInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			var said []string
			if in.MattersLess != nil {
				if _, err := tx.Exec(ctx, `update projects set matters_less = $2 where id = $1`, p.ID, *in.MattersLess); err != nil {
					return actions.Result{}, err
				}
				if *in.MattersLess {
					said = append(said, "it matters less: its outages wait for the morning, data at risk still wakes")
				} else {
					said = append(said, "its outages wake people again")
				}
			}
			var current *uuid.UUID
			if err := tx.QueryRow(ctx, `select production_env_id from projects where id = $1`, p.ID).Scan(&current); err != nil {
				return actions.Result{}, err
			}
			if in.ProductionEnvID != nil && (current == nil || *current != *in.ProductionEnvID) {
				// Which copy is production decides which secrets previews may
				// get and which copies are quiet (#1306, R1): owners only. Sending
				// the copy that is already production changes nothing.
				if !c.Actor.Role.AtLeast(tenancy.RoleOwner) {
					return actions.Result{}, actions.Invalid("Only an owner can change which copy is production.")
				}
				tag, err := tx.Exec(ctx, `update projects set production_env_id = $2 where id = $1
					and exists (select 1 from environments where id = $2 and project_id = $1)`, p.ID, *in.ProductionEnvID)
				if err != nil {
					return actions.Result{}, err
				}
				if tag.RowsAffected() == 0 {
					return actions.Result{}, actions.Invalid("Production must be one of this app's environments.")
				}
				said = append(said, "production is now another copy")
			}
			if in.LoudEnvIDs != nil {
				if _, err := tx.Exec(ctx, `update environments set loud = (id = any($2)) where project_id = $1`, p.ID, *in.LoudEnvIDs); err != nil {
					return actions.Result{}, err
				}
				said = append(said, "which copies are as loud as production changed")
			}
			if in.People != nil {
				var members int
				if err := tx.QueryRow(ctx, `select count(*) from memberships where workspace_id = $1 and user_id = any($2)`,
					c.WorkspaceID, *in.People).Scan(&members); err != nil {
					return actions.Result{}, err
				}
				if members != len(uniq(*in.People)) {
					return actions.Result{}, actions.Invalid("Only people in this workspace can be told about its apps.")
				}
				if _, err := tx.Exec(ctx, `delete from project_people where project_id = $1 and not (user_id = any($2))`, p.ID, *in.People); err != nil {
					return actions.Result{}, err
				}
				if _, err := tx.Exec(ctx, `insert into project_people (project_id, user_id) select $1, unnest($2::uuid[]) on conflict do nothing`,
					p.ID, *in.People); err != nil {
					return actions.Result{}, err
				}
				said = append(said, "who else is told changed")
			}
			if len(said) == 0 {
				return actions.Result{}, actions.Invalid("Nothing to change.")
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Changed what " + p.Name + " hears: " + strings.Join(said, "; ") + ".", TargetKind: "project", TargetID: p.ID.String()}}, nil
		},
	})
}

// uniq is ids without repeats.
func uniq(ids []uuid.UUID) []uuid.UUID {
	seen := map[uuid.UUID]bool{}
	var out []uuid.UUID
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
