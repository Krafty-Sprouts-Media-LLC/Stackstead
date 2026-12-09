// Apps on the control server's own machine (#1448): a deploy there builds
// and runs code beside the control server and everything it keeps, so it is
// refused (internal/deploys) until an instance admin allows it for that
// server. A workspace's owner cannot: the machine is the installation's.
package servers

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// registerControlApps adds server.control_apps.set, instance admins only.
func registerControlApps(reg *actions.Registry) {
	reg.Register(actions.Definition{
		// Developer and up in the workspace: the instance admin check below is
		// what decides, so an instance admin who is a Developer here is not
		// refused (#1462 item 2); one who is only a viewer still is.
		Name: "server.control_apps.set", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			if !c.Actor.InstanceAdmin {
				return actions.Result{}, actions.ErrForbidden
			}
			var in struct {
				ServerID uuid.UUID
				On       *bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if in.On == nil {
				return actions.Result{}, actions.Invalid("Say whether apps are allowed on this server.")
			}
			s, err := lockIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			var by *uuid.UUID
			if c.Actor.UserID != uuid.Nil {
				by = &c.Actor.UserID
			}
			if _, err := tx.Exec(ctx, `update servers set control_apps = $3, control_apps_changed_by = $4, control_apps_changed_at = now()
				where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, *in.On, by); err != nil {
				return actions.Result{}, err
			}
			summary := "Allowed apps on " + s.Name + ", the control server's own machine."
			if !*in.On {
				summary = "Stopped new deploys to " + s.Name + ", the control server's own machine. Apps already there keep running."
			}
			return actions.Result{
				Output:   map[string]any{"controlApps": *in.On},
				Activity: activity.Entry{Summary: summary, TargetKind: "server", TargetID: s.ID.String()},
			}, nil
		},
	})
}
