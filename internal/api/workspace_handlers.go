// Handlers and actions for workspaces and invites: instance admins create client
// workspaces; owners and admins invite people; anyone with a link can accept it.
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/mail"
	"strings"
	"unicode"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func roleLabel(r tenancy.Role) string {
	s := string(r)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func inviteURL(publicURL, token string) string {
	return strings.TrimRight(publicURL, "/") + "/invite/" + token
}

// inviteSender emails an invitation (notify.Deps.SendInvite); nil when the
// installation has no notify set up, and invitations are links only.
type inviteSender func(ctx context.Context, q db.Querier, ws uuid.UUID, in notify.Invite) (sent, own bool, err error)

// registerTenancyActions adds workspace.create and member.invite to reg.
//
// An invitation's email is sent after the invite is saved, outside its
// transaction, through pool: a failed or slow send never holds or undoes
// the invite, and its outcome is a second Activity record.
func registerTenancyActions(reg *actions.Registry, store *tenancy.Store, pool db.Querier, publicURL func() string, send inviteSender) {
	reg.Register(actions.Definition{
		Name: "workspace.create", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Name, OwnerEmail string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if strings.TrimSpace(in.Name) == "" {
				return actions.Result{}, invalid("Give the workspace a name, for example the client's business name.")
			}
			owner, ok := oneAddress(in.OwnerEmail)
			if !ok {
				return actions.Result{}, invalid("Enter the email address of the person who will own this workspace.")
			}
			in.OwnerEmail = owner
			ws, err := store.CreateWorkspace(ctx, tx, in.Name)
			if err != nil {
				return actions.Result{}, err
			}
			tok, err := store.CreateInvite(ctx, tx, ws.ID, in.OwnerEmail, tenancy.RoleOwner, c.Actor.UserID)
			if err != nil {
				return actions.Result{}, err
			}
			email := strings.TrimSpace(in.OwnerEmail)
			link := inviteURL(publicURL(), tok)
			out := map[string]any{"workspace": map[string]any{"id": ws.ID, "name": ws.Name}, "inviteUrl": link, "emailed": false}
			res := actions.Result{
				Output: out,
				Activity: activity.Entry{Summary: "Created workspace " + ws.Name + " and invited " + email + " as Owner",
					TargetKind: "workspace", TargetID: ws.ID.String()},
			}
			// Sent as the new workspace's invitation: it has no mail service
			// of its own yet, so the installation's sends it. Its outcome is
			// recorded beside "Created workspace", with no workspace.
			res.AfterCommit = mailInvite(ctx, store, pool, send, "workspace.create", c, ws.ID, out, tok,
				notify.Invite{To: email, Link: link, Inviter: c.Actor.Label, Workspace: ws.Name, Role: roleLabel(tenancy.RoleOwner)})
			return res, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "member.invite", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				Email string
				Role  tenancy.Role
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if !in.Role.Valid() {
				return actions.Result{}, invalid("Choose a role: Owner, Admin, Developer or Viewer.")
			}
			if in.Role == tenancy.RoleOwner && c.Actor.Role != tenancy.RoleOwner {
				return actions.Result{}, actions.ErrForbidden
			}
			addr, ok := oneAddress(in.Email)
			if !ok {
				return actions.Result{}, invalid("Enter one email address, such as sam@example.com.")
			}
			in.Email = addr
			// Invites only add people; they never change an existing member's role.
			if member, err := store.IsMemberEmail(ctx, tx, c.WorkspaceID, in.Email); err != nil {
				return actions.Result{}, err
			} else if member {
				return actions.Result{}, invalid(strings.TrimSpace(in.Email) + " is already in this workspace. Change their role in Settings, Members instead.")
			}
			tok, err := store.CreateInvite(ctx, tx, c.WorkspaceID, in.Email, in.Role, c.Actor.UserID)
			if err != nil {
				return actions.Result{}, err
			}
			email := strings.TrimSpace(in.Email)
			link := inviteURL(publicURL(), tok)
			out := map[string]any{"inviteUrl": link, "emailed": false}
			var wsName string
			if err := tx.QueryRow(ctx, `select name from workspaces where id = $1`, c.WorkspaceID).Scan(&wsName); err != nil {
				return actions.Result{}, err
			}
			res := actions.Result{
				Output:   out,
				Activity: activity.Entry{Summary: "Invited " + email + " as " + roleLabel(in.Role), TargetKind: "invite", TargetID: email},
			}
			res.AfterCommit = mailInvite(ctx, store, pool, send, "member.invite", c, c.WorkspaceID, out, tok,
				notify.Invite{To: email, Link: link, Inviter: c.Actor.Label, Workspace: wsName, Role: roleLabel(in.Role)})
			return res, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "invite.resend", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			// Sending again makes a new link, which is shown when the email
			// cannot be sent: an Owner's is only an owner's to make, as
			// inviting one is.
			role, err := store.InviteRole(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if role == tenancy.RoleOwner && c.Actor.Role != tenancy.RoleOwner {
				return actions.Result{}, actions.ErrForbidden
			}
			tok, email, role, err := store.RenewInvite(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			var wsName string
			if err := tx.QueryRow(ctx, `select name from workspaces where id = $1`, c.WorkspaceID).Scan(&wsName); err != nil {
				return actions.Result{}, err
			}
			link := inviteURL(publicURL(), tok)
			out := map[string]any{"inviteUrl": link, "emailed": false}
			res := actions.Result{
				Output:   out,
				Activity: activity.Entry{Summary: "Made a new invitation link for " + email + ". The earlier link no longer works.", TargetKind: "invite", TargetID: email},
			}
			res.AfterCommit = mailInvite(ctx, store, pool, send, "invite.resend", c, c.WorkspaceID, out, tok,
				notify.Invite{To: email, Link: link, Inviter: c.Actor.Label, Workspace: wsName, Role: roleLabel(role)})
			return res, nil
		},
	})
}

// mailInvite is what an action that made an invitation link does once the
// invite is saved, outside its transaction: a failed or slow send never
// undoes it. Sent, the link is taken out of the answer (#11): it went to the
// address. Sent by the installation's own mail it went to no one else, so
// the account made from it is that person's; a workspace's mail service is
// its admins' to choose and read, so its sending proves nothing.
// Not sent (no mail service, or the send failed), the link stays in the
// answer to pass on, with the reason. nil when there is nothing to send with.
// Execute returns out after this runs.
func mailInvite(ctx context.Context, store *tenancy.Store, pool db.Querier, send inviteSender, action string, c actions.Call, ws uuid.UUID, out map[string]any, token string, inv notify.Invite) func() {
	if send == nil || pool == nil {
		return nil
	}
	return func() {
		// Not cut short by the request (#1455 item 4): a client that goes
		// away mid-send must not leave an emailed invitation recorded as a
		// link passed on. The send has its own time limit.
		ctx := context.WithoutCancel(ctx)
		sent, own, err := send(ctx, pool, ws, inv)
		if sent && err == nil {
			// Without this record the invite would read as a link passed on,
			// so the link is then shown as well.
			if store.MarkInviteEmailed(ctx, pool, token, own) != nil {
				sent = false
				out["emailError"] = "The email was sent, but Stackstead could not record that, so the link is shown here too."
			}
		}
		var e activity.Entry
		switch {
		case err != nil:
			out["emailError"] = "Could not send the email: " + strings.TrimSuffix(err.Error(), ".") + ". Pass on the link."
			e = activity.Entry{Summary: "Could not email the invitation to " + inv.To + "; the link is to pass on"}
		case sent:
			out["emailed"] = true
			delete(out, "inviteUrl")
			e = activity.Entry{Summary: "Emailed the invitation to " + inv.To}
		default:
			return
		}
		// Beside the action's own record (#1455 item 5): workspace.create's
		// is the installation's, where the admin who made the workspace
		// reads it, not the new workspace's.
		e.TargetKind, e.TargetID = "invite", inv.To
		_ = activity.Insert(ctx, pool, actions.Followup(action, c, e))
	}
}

func (s *server) runAction(w http.ResponseWriter, r *http.Request, name string, status int) {
	var raw json.RawMessage
	if err := decode(r, &raw); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), name, callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, status, out)
}

func (s *server) listWorkspaces(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListWorkspaces(r.Context())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, x := range list {
		items = append(items, map[string]any{"id": x.ID, "name": x.Name, "owners": x.Owners, "servers": x.Servers})
	}
	writeJSON(w, 200, map[string]any{"workspaces": items})
}

func (s *server) createWorkspace(w http.ResponseWriter, r *http.Request) {
	s.runAction(w, r, "workspace.create", 200)
}

func (s *server) invite(w http.ResponseWriter, r *http.Request) {
	s.runAction(w, r, "member.invite", 200)
}

func (s *server) inviteInfo(w http.ResponseWriter, r *http.Request) {
	info, err := s.Store.InviteInfo(r.Context(), r.PathValue("token"))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"workspace": info.Workspace.Name, "role": info.Role, "email": info.Email, "hasAccount": info.HasAccount})
}

// acceptInvite joins the workspace. New people choose a password and are
// signed in; people who already have an account sign in normally afterwards.
// It writes the membership and its Activity record in one transaction.
func (s *server) acceptInvite(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Password string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	info, err := s.Store.InviteInfo(r.Context(), in.Token)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	hash := ""
	if !info.HasAccount || in.Password != "" {
		if err := auth.ValidatePassword(in.Password); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		if hash, err = auth.HashPassword(in.Password); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	}
	signedInAs := s.optionalUser(r)

	tx, err := s.Pool.Begin(r.Context())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()
	u, ws, created, err := s.Store.AcceptInvite(r.Context(), tx, in.Token, hash)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// An invite for an existing account may only be accepted by that person,
	// signed in. The decision uses what AcceptInvite found inside the
	// transaction, not the earlier InviteInfo, so a race cannot slip past it.
	if !created {
		switch {
		case signedInAs == nil:
			WriteError(w, &Error{Status: 401, Code: "unauthenticated",
				Message: "This invite is for " + u.Email + ". Sign in as that person, then open the link again."}, s.Logf)
			return
		case signedInAs.ID != u.ID:
			WriteError(w, &Error{Status: 403, Code: "forbidden",
				Message: "This invite is for " + u.Email + ", but you are signed in as " + signedInAs.Email + ". Sign out, then sign in as " + u.Email + "."}, s.Logf)
			return
		}
	}
	if err := activity.Insert(r.Context(), tx, activity.Entry{
		WorkspaceID: &ws.ID, ActorKind: string(actions.ActorPerson), ActorID: &u.ID, ActorLabel: u.Email,
		Action: "member.join", Summary: u.Email + " joined as " + roleLabel(info.Role), TargetKind: "member", TargetID: u.ID.String(),
	}); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if err := tx.Commit(r.Context()); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	signedIn := false
	if created {
		tok, err := s.Sessions.Create(r.Context(), u.ID, true)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		s.recordSignIn(r, u.ID, u.Email)
		s.setCookie(w, tok)
		signedIn = true
	}
	writeJSON(w, 200, map[string]any{"signedIn": signedIn, "workspace": map[string]any{"id": ws.ID, "name": ws.Name, "slug": ws.Slug}})
}

// callFor builds an action call for the request's actor (and workspace, if any).
func callFor(r *http.Request, raw json.RawMessage) actions.Call {
	call := actions.Call{Actor: actorFrom(r), Input: raw}
	if v := r.Context().Value(keyWorkspace); v != nil {
		call.WorkspaceID = workspaceFrom(r)
	}
	return call
}

// oneAddress reads exactly one bare email address (no list, no display
// name, nothing around it), as it is stored and sent.
func oneAddress(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if s == "" || len(s) > 254 || strings.ContainsAny(s, ",;<>\"()") || strings.IndexFunc(s, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return "", false
	}
	a, err := mail.ParseAddress(s)
	if err != nil || a.Name != "" || a.Address != s || strings.Count(s, "@") != 1 {
		return "", false
	}
	return s, true
}
