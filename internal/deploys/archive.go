// Turn on going back to any second (Phase 9 point-in-time, design 5.1): a
// PostgreSQL database made before it was on by default is set to send each
// change off the server with WAL-G and deployed again at the same version
// and settings, which restarts it once, for a few seconds. Where its time
// goes comes on in the same start when it is off too. Its data stays on its
// volume. Admins and owners, recorded in Activity.
package deploys

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// registerArchiveAction adds database.pitr.on.
func (e *Engine) registerArchiveAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.pitr.on", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, withStatements, err := databases.EnableArchive(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			id := s.ID
			dep, err := e.Create(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: &id, Tag: s.LiveTag, Trigger: TriggerDashboard, Actor: c.Actor,
				label: "Turned on going back to any second"})
			if err != nil {
				return actions.Result{}, err
			}
			what := "Turned on going back to any second for " + s.Name + "."
			if withStatements {
				what = "Turned on going back to any second, and where its time goes, for " + s.Name + "."
			}
			return actions.Result{
				Output: map[string]any{"deploymentId": dep},
				Activity: activityEntry(what+" It restarts once, for a few seconds; its data stays as it is. Going back starts after tonight's base backup.",
					"service", s.ID),
				AfterCommit: func() { e.Start(dep) },
			}, nil
		},
	})
}
