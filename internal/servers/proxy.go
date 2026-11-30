// Restart it: the button on a server whose web proxy does not answer
// visitors (issue 455). The action answers at once; the helper restarts the
// proxy (stackstead-proxy) in the background and a second Activity record
// says how that went.
package servers

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// restartProxyWait is how long the control server waits for a helper to
// restart its web proxy (stopping it, starting it, loading every route).
const restartProxyWait = 3 * time.Minute

// registerRestartProxy adds server.proxy.restart.
func registerRestartProxy(reg *actions.Registry, d ActionDeps) {
	const name = "server.proxy.restart"
	reg.Register(actions.Definition{
		Name: name, Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ServerID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := getIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if d.RestartProxy == nil || d.Connected == nil || !d.Connected(s.ID) {
				return actions.Result{}, actions.Invalid(s.Name + " is not connected, so its web proxy cannot be restarted now. Try again once its helper is back.")
			}
			return actions.Result{
				Output: map[string]any{"restarting": true},
				Activity: activity.Entry{
					Summary:    "Restarting the web proxy on " + s.Name + ". Its apps keep running; visitors may wait a few seconds.",
					TargetKind: "server", TargetID: s.ID.String(),
				},
				AfterCommit: func() { go d.restartProxy(name, c, s) },
			}, nil
		},
	})
}

// restartProxy has s's helper restart its proxy and records how it went.
func (d ActionDeps) restartProxy(name string, c actions.Call, s Server) {
	ctx, cancel := context.WithTimeout(context.Background(), restartProxyWait)
	defer cancel()
	err := d.RestartProxy(ctx, s.ID)
	summary := "Restarted the web proxy on " + s.Name + "."
	if err != nil {
		summary = "Could not restart the web proxy on " + s.Name + ": " + strings.TrimSuffix(err.Error(), ".") + "."
	} else if d.OnProxyRestarted != nil {
		d.OnProxyRestarted(s.ID)
	}
	e := actions.Followup(name, c, activity.Entry{Summary: summary, TargetKind: "server", TargetID: s.ID.String()})
	_ = activity.Insert(context.WithoutCancel(ctx), d.Store.pool, e)
}
