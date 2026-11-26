// Turn on where a database's time goes (Phase 9 database tools, design 5.2):
// a PostgreSQL database made before pg_stat_statements was loaded by default
// gets it set to load and is deployed again at the same version and
// settings, which restarts it once, for a few seconds. Its data stays on its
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

// registerStatementsAction adds database.statements.on.
func (e *Engine) registerStatementsAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.statements.on", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := databases.EnableStatements(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			// The same version and settings as now, with the library loaded:
			// staged changes wait for the next deploy.
			id := s.ID
			dep, err := e.Create(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: &id, Tag: s.LiveTag, Trigger: TriggerDashboard, Actor: c.Actor,
				label: "Turned on where its time goes"})
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"deploymentId": dep},
				Activity: activityEntry("Turned on where "+s.Name+"'s time goes. It restarts once, for a few seconds; its data stays as it is, and its slowest statements show within the hour.",
					"service", s.ID),
				AfterCommit: func() { e.Start(dep) },
			}, nil
		},
	})
}
