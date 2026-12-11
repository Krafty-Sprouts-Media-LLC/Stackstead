// Token actions: create (shown once), revoke and rotate.
package tokens

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// MaxDays is the longest a token can be made to last; 0 means no expiry.
const MaxDays = 3650

// targetName checks a deploy token's target (a deploy group, a service or an
// app the person may see) and names it. An app (#1800) is every part built
// on GitHub, deployed with one call.
func targetName(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (string, error) {
	if g, err := services.GetGroup(ctx, tx, c.Actor, c.WorkspaceID, id); err == nil {
		return "deploy group " + g.Name, nil
	}
	if s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, id); err == nil {
		return s.Name, nil
	}
	p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, id)
	if err != nil {
		return "", projects.ErrNotFound
	}
	return "app " + p.Name, nil
}

// mine loads a token the caller may change: their own, or any for admins.
func mine(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (Token, error) {
	t, err := Get(ctx, tx, c.WorkspaceID, id)
	if err != nil {
		return Token{}, projects.ErrNotFound
	}
	if t.UserID != c.Actor.UserID && !c.Actor.Role.AtLeast(tenancy.RoleAdmin) {
		return Token{}, projects.ErrNotFound
	}
	return t, nil
}

// RegisterActions adds the token actions to reg.
func RegisterActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "token.create", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				Name          string
				Scope         string
				TargetID      *uuid.UUID
				ExpiresInDays int
				// An MCP key's narrowing.
				AllProjects bool
				ProjectIDs  []uuid.UUID
				Logs        bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			name := strings.TrimSpace(in.Name)
			if name == "" || len(name) > 60 {
				return actions.Result{}, actions.Invalid("Name the token after where it is used, for example laptop or github-actions.")
			}
			if c.Actor.UserID == uuid.Nil {
				return actions.Result{}, actions.Invalid("Tokens belong to a person. Sign in to create one.")
			}
			about := "personal token"
			switch in.Scope {
			case ScopePersonal:
				if in.TargetID != nil {
					return actions.Result{}, actions.Invalid("A personal token acts as you everywhere; only deploy tokens have a target.")
				}
			case ScopeDeploy:
				if !c.Actor.Role.AtLeast(tenancy.RoleDeveloper) {
					return actions.Result{}, actions.ErrForbidden
				}
				if in.TargetID == nil {
					return actions.Result{}, actions.Invalid("Choose the app, deploy group or service this token may deploy.")
				}
				n, err := targetName(ctx, tx, c, *in.TargetID)
				if err != nil {
					return actions.Result{}, err
				}
				about = "deploy token for " + n
			case ScopeMCP:
				on := false
				if err := tx.QueryRow(ctx, `select mcp_enabled from workspaces where id = $1`, c.WorkspaceID).Scan(&on); err != nil {
					return actions.Result{}, err
				}
				if !on {
					return actions.Result{}, actions.Invalid("MCP is off here; ask an owner.")
				}
				if in.TargetID != nil {
					return actions.Result{}, actions.Invalid("An MCP key acts as you; it has projects, not a target.")
				}
				if !in.AllProjects && len(in.ProjectIDs) == 0 {
					return actions.Result{}, actions.Invalid("Choose the projects this key may see, or all of yours.")
				}
				for _, p := range in.ProjectIDs {
					if err := projects.Can(ctx, tx, c.Actor, c.WorkspaceID, p); err != nil {
						return actions.Result{}, err
					}
				}
				if in.ExpiresInDays != 0 && in.ExpiresInDays != 30 && in.ExpiresInDays != 90 && in.ExpiresInDays != 365 {
					return actions.Result{}, actions.Invalid("An MCP key lasts 30 days, 90 days, a year, or until revoked.")
				}
				about = "MCP key"
			default:
				return actions.Result{}, actions.Invalid("A token is personal, deploy or MCP.")
			}
			if in.Scope != ScopeMCP {
				in.AllProjects, in.ProjectIDs, in.Logs = false, nil, false
			}
			if in.ExpiresInDays < 0 || in.ExpiresInDays > MaxDays {
				return actions.Result{}, actions.Invalid("A token can last at most 10 years, or never expire (0).")
			}
			var expires *time.Time
			if in.ExpiresInDays > 0 {
				e := time.Now().Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour)
				expires = &e
			}
			raw := New(in.Scope)
			id := uuid.Must(uuid.NewV7())
			if in.AllProjects {
				in.ProjectIDs = nil
			}
			if _, err := tx.Exec(ctx, `insert into api_tokens (id, workspace_id, user_id, name, hash, scope, target_id, expires_at, all_projects, project_ids, logs)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
				id, c.WorkspaceID, c.Actor.UserID, name, tenancy.HashToken(raw), in.Scope, in.TargetID, expires, in.AllProjects, in.ProjectIDs, in.Logs); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"id": id, "name": name, "scope": in.Scope, "token": raw, "expiresAt": expires},
				Activity: activity.Entry{Summary: "Created " + about + " " + name, TargetKind: "token", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "token.revoke", Risk: actions.RiskLow, MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			t, err := mine(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update api_tokens set revoked_at = now() where workspace_id = $1 and id = $2`, c.WorkspaceID, t.ID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Revoked API token " + t.Name + ". Anything using it stops working now.", TargetKind: "token", TargetID: t.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "token.rotate", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleViewer,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			t, err := mine(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			// Rotating hands out the new secret, so only the token's owner may
			// (an admin may revoke it instead) (#88).
			if t.UserID != c.Actor.UserID {
				return actions.Result{}, projects.ErrNotFound
			}
			raw := New(t.Scope)
			if _, err := tx.Exec(ctx, `update api_tokens set hash = $3, last_used_at = null, address_used_at = null where workspace_id = $1 and id = $2`, c.WorkspaceID, t.ID, tenancy.HashToken(raw)); err != nil {
				return actions.Result{}, err
			}
			// The value that was in a webhook address is dead now, so the
			// token no longer says it is used there (#111).
			return actions.Result{Output: map[string]any{"id": t.ID, "token": raw},
				Activity: activity.Entry{Summary: "Rotated API token " + t.Name + ". The old one stopped working.", TargetKind: "token", TargetID: t.ID.String()}}, nil
		},
	})
}

// IssueDeploy makes a deploy token for target (an app, deploy group or
// service the caller has already checked) that never expires, and returns
// its id and its secret, which is shown to no one but whoever stores it
// (#1800: Build on GitHub puts it into the repository's secrets). It runs in
// the caller's transaction, so a step after it that fails takes it back.
func IssueDeploy(ctx context.Context, tx pgx.Tx, ws, user uuid.UUID, name string, target uuid.UUID) (id uuid.UUID, secret string, err error) {
	secret, id = New(ScopeDeploy), uuid.Must(uuid.NewV7())
	_, err = tx.Exec(ctx, `insert into api_tokens (id, workspace_id, user_id, name, hash, scope, target_id)
		values ($1, $2, $3, $4, $5, $6, $7)`, id, ws, user, name, tenancy.HashToken(secret), ScopeDeploy, target)
	return id, secret, err
}

// Revoke ends a token now, the way token.revoke does. A token that is
// already gone is not an error.
func Revoke(ctx context.Context, tx pgx.Tx, ws, id uuid.UUID) error {
	_, err := tx.Exec(ctx, `update api_tokens set revoked_at = now() where workspace_id = $1 and id = $2 and revoked_at is null`, ws, id)
	return err
}
