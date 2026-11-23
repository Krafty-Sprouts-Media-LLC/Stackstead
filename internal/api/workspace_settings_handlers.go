// A workspace's own settings (v6 Settings, General): its name and the
// address new apps get, read in one call, and renaming it.
package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// maxWorkspaceName is the longest workspace name accepted.
const maxWorkspaceName = 80

func (s *server) mountWorkspaceSettings(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/settings", ws(s.workspaceSettings))
	h("PUT /api/v1/workspaces/{ws}/name", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "workspace.rename", 200, nil)
	}))
}

// workspaceSettings answers {name, appDomain}; appDomain is "" when apps get
// temporary addresses.
func (s *server) workspaceSettings(w http.ResponseWriter, r *http.Request) {
	var name, domain string
	err := s.Pool.QueryRow(r.Context(),
		`select name, coalesce(app_domain, '') from workspaces where id = $1`, r.PathValue("ws")).Scan(&name, &domain)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"name": name, "appDomain": domain})
}

// registerWorkspaceSettingsActions adds workspace.rename to reg.
func registerWorkspaceSettingsActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "workspace.rename", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Name string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name := strings.Join(strings.Fields(in.Name), " ")
			if name == "" {
				return actions.Result{}, actions.Invalid("Give the workspace a name, for example your business's name.")
			}
			if len([]rune(name)) > maxWorkspaceName {
				return actions.Result{}, actions.Invalid("A workspace name is at most 80 characters.")
			}
			var old string
			if err := tx.QueryRow(ctx, `update workspaces w set name = $2 from workspaces o
				where w.id = $1 and o.id = w.id returning o.name`, c.WorkspaceID, name).Scan(&old); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"name": name},
				Activity: activity.Entry{Summary: "Renamed the workspace " + old + " to " + name,
					TargetKind: "workspace", TargetID: c.WorkspaceID.String()},
			}, nil
		},
	})
}
