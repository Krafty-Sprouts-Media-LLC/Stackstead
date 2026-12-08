// Workspace members: list, change roles, remove, leave, and manage pending
// invites. Rules: only an owner may grant or take away the owner role or
// remove an owner, and a workspace always keeps at least one owner.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/sftpaccess"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (s *server) mountMembers(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/members", ws(s.listMembers))
	h("PATCH /api/v1/workspaces/{ws}/members/{userId}", ws(s.setMemberRole))
	h("DELETE /api/v1/workspaces/{ws}/members/{userId}", ws(s.removeMember))
	h("POST /api/v1/workspaces/{ws}/leave", ws(s.leaveWorkspace))
	h("GET /api/v1/workspaces/{ws}/invites", ws(s.listInvites))
	h("DELETE /api/v1/workspaces/{ws}/invites/{id}", ws(s.revokeInvite))
	h("POST /api/v1/workspaces/{ws}/invites/{id}/resend", ws(s.resendInvite))
}

// requireRole answers 403 unless the signed-in member has at least min.
func requireRole(r *http.Request, min tenancy.Role) error {
	if !actorFrom(r).Role.AtLeast(min) {
		return actions.ErrForbidden
	}
	return nil
}

func timeOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return *t
}

func (s *server) listMembers(w http.ResponseWriter, r *http.Request) {
	if err := requireRole(r, tenancy.RoleAdmin); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := s.Store.ListMembers(r.Context(), workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, m := range list {
		items = append(items, map[string]any{
			"userId": m.UserID, "email": m.Email, "role": m.Role, "totpEnabled": m.TOTPEnabled,
			"lastLoginAt": timeOrNil(m.LastLoginAt), "joinedAt": m.JoinedAt, "emailConfirmed": m.EmailConfirmed,
		})
	}
	writeJSON(w, 200, map[string]any{"members": items})
}

func (s *server) listInvites(w http.ResponseWriter, r *http.Request) {
	if err := requireRole(r, tenancy.RoleAdmin); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := s.Store.ListPendingInvites(r.Context(), workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, p := range list {
		items = append(items, map[string]any{
			"id": p.ID, "email": p.Email, "role": p.Role, "invitedBy": p.InvitedBy, "createdAt": p.CreatedAt, "expiresAt": p.ExpiresAt,
			"emailedAt": timeOrNil(p.EmailedAt),
		})
	}
	writeJSON(w, 200, map[string]any{"invites": items})
}

// execInput runs an action with input built from the path (and body, if given).
func (s *server) execInput(w http.ResponseWriter, r *http.Request, name string, in map[string]any) {
	raw, _ := json.Marshal(in)
	out, err := s.Actions.Execute(r.Context(), name, callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, out)
}

func (s *server) setMemberRole(w http.ResponseWriter, r *http.Request) {
	var body struct{ Role string }
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.execInput(w, r, "member.set_role", map[string]any{"userId": r.PathValue("userId"), "role": body.Role})
}

func (s *server) removeMember(w http.ResponseWriter, r *http.Request) {
	s.execInput(w, r, "member.remove", map[string]any{"userId": r.PathValue("userId")})
}

func (s *server) leaveWorkspace(w http.ResponseWriter, r *http.Request) {
	s.execInput(w, r, "member.leave", map[string]any{})
}

func (s *server) revokeInvite(w http.ResponseWriter, r *http.Request) {
	s.execInput(w, r, "invite.revoke", map[string]any{"id": r.PathValue("id")})
}

func (s *server) resendInvite(w http.ResponseWriter, r *http.Request) {
	s.execInput(w, r, "invite.resend", map[string]any{"id": r.PathValue("id")})
}

// parseUser reads a user id from action input; a bad id is "not found".
func parseUser(c actions.Call) (uuid.UUID, error) {
	var in struct{ UserID string }
	if err := c.Decode(&in); err != nil {
		return uuid.Nil, err
	}
	id, err := uuid.Parse(in.UserID)
	if err != nil {
		return uuid.Nil, tenancy.ErrNotMember
	}
	return id, nil
}

// checkOwnerChange enforces: only owners touch the owner role, and the last owner stays.
func checkOwnerChange(owners []uuid.UUID, actor actions.Actor, target uuid.UUID, from, to tenancy.Role, leaving bool) error {
	if (from == tenancy.RoleOwner || to == tenancy.RoleOwner) && actor.Role != tenancy.RoleOwner {
		return actions.ErrForbidden
	}
	if from == tenancy.RoleOwner && (leaving || to != tenancy.RoleOwner) && len(owners) <= 1 {
		return tenancy.ErrLastOwner
	}
	return nil
}

// endSFTP ends the SFTP accesses a person turned on in a workspace (#1493) and
// gives what to run once the change commits: their servers told again.
func endSFTP(ctx context.Context, tx pgx.Tx, c actions.Call, user uuid.UUID, push func(context.Context, uuid.UUID)) (after func(), said string, err error) {
	var by *uuid.UUID
	if c.Actor.Kind == actions.ActorPerson && c.Actor.UserID != uuid.Nil {
		id := c.Actor.UserID
		by = &id
	}
	servers, ended, err := sftpaccess.EndByUser(ctx, tx, c.WorkspaceID, user, by, time.Now())
	if err != nil {
		return nil, "", err
	}
	switch ended {
	case 0:
	case 1:
		said = ". The SFTP access they turned on ended"
	default:
		said = fmt.Sprintf(". The %d SFTP accesses they turned on ended", ended)
	}
	if len(servers) == 0 || push == nil {
		return nil, said, nil
	}
	return func() {
		for _, s := range servers {
			push(context.WithoutCancel(ctx), s)
		}
	}, said, nil
}

func registerMemberActions(reg *actions.Registry, store *tenancy.Store, push func(context.Context, uuid.UUID)) {
	reg.Register(actions.Definition{
		Name: "member.set_role", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			id, err := parseUser(c)
			if err != nil {
				return actions.Result{}, err
			}
			var in struct{ Role tenancy.Role }
			_ = c.Decode(&in)
			if !in.Role.Valid() {
				return actions.Result{}, invalid("Choose a role: Owner, Admin, Developer or Viewer.")
			}
			// Lock the owners before the target, always in this order, so two
			// changes at once queue instead of deadlocking or both passing.
			owners, err := store.LockOwners(ctx, tx, c.WorkspaceID)
			if err != nil {
				return actions.Result{}, err
			}
			from, email, err := store.MemberRole(ctx, tx, c.WorkspaceID, id)
			if err != nil {
				return actions.Result{}, err
			}
			if err := checkOwnerChange(owners, c.Actor, id, from, in.Role, false); err != nil {
				return actions.Result{}, err
			}
			if from == in.Role {
				return actions.Result{}, invalid(email + " is already " + roleLabel(in.Role) + ".")
			}
			if err := store.SetRole(ctx, tx, c.WorkspaceID, id, in.Role); err != nil {
				return actions.Result{}, err
			}
			// No longer an admin: the SFTP they turned on ends (#1493).
			var after func()
			var said string
			if !in.Role.AtLeast(tenancy.RoleAdmin) {
				if after, said, err = endSFTP(ctx, tx, c, id, push); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{
				Output: map[string]any{"ok": true},
				Activity: activity.Entry{
					Summary:    "Changed " + email + " from " + roleLabel(from) + " to " + roleLabel(in.Role) + said,
					TargetKind: "member", TargetID: email,
				},
				AfterCommit: after,
			}, nil
		},
	})

	remove := func(leaving bool) func(context.Context, pgx.Tx, actions.Call) (actions.Result, error) {
		return func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			id := c.Actor.UserID
			if !leaving {
				var err error
				if id, err = parseUser(c); err != nil {
					return actions.Result{}, err
				}
			}
			owners, err := store.LockOwners(ctx, tx, c.WorkspaceID)
			if err != nil {
				return actions.Result{}, err
			}
			role, email, err := store.MemberRole(ctx, tx, c.WorkspaceID, id)
			if err != nil {
				return actions.Result{}, err
			}
			actor := c.Actor
			if leaving {
				actor.Role = tenancy.RoleOwner // leaving yourself needs no permission; only the last-owner rule applies
			}
			if err := checkOwnerChange(owners, actor, id, role, "", true); err != nil {
				return actions.Result{}, err
			}
			if err := store.RemoveMember(ctx, tx, c.WorkspaceID, id); err != nil {
				return actions.Result{}, err
			}
			after, said, err := endSFTP(ctx, tx, c, id, push)
			if err != nil {
				return actions.Result{}, err
			}
			summary := "Removed " + email + " from the workspace"
			if leaving || id == c.Actor.UserID {
				summary = email + " left the workspace"
			}
			return actions.Result{
				Output:      map[string]any{"ok": true},
				Activity:    activity.Entry{Summary: summary + said, TargetKind: "member", TargetID: email},
				AfterCommit: after,
			}, nil
		}
	}
	reg.Register(actions.Definition{Name: "member.remove", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin, Run: remove(false)})
	reg.Register(actions.Definition{Name: "member.leave", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleViewer, Run: remove(true)})

	reg.Register(actions.Definition{
		Name: "invite.revoke", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			email, err := store.RevokeInvite(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Revoked the invite for " + email + ". The link no longer works.", TargetKind: "invite", TargetID: email},
			}, nil
		},
	})
}
