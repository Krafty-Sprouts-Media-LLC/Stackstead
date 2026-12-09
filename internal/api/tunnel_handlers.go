// The database tunnel for `stackstead db connect`: a WebSocket from the
// person's computer to the control server, relayed over the server's helper
// connection to the database. Nothing opens on the server. Opening is an
// action (owners and admins, or developers where allowed) and is recorded in
// Activity with where it came from; closing records how long it was open.
package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

// errTooManyTunnels refuses a fifth tunnel for one person.
var errTooManyTunnels = &Error{Status: 409, Code: "too_many_tunnels", Message: "You already have 4 database tunnels open. Close one first."}

func (s *server) mountTunnels(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/databases/{id}/tunnel", s.requireAuth(s.requireWorkspace(s.openTunnel)))
	// Whether this person may open a tunnel now, and the tunnels open to the
	// database (#116). Both only read: no Activity, nothing opened.
	h("GET /api/v1/workspaces/{ws}/databases/{id}/tunnel-check", s.requireAuth(s.requireWorkspace(s.tunnelCheck)))
	h("GET /api/v1/workspaces/{ws}/databases/{id}/tunnels", s.requireAuth(s.requireWorkspace(s.openTunnels)))
}

// tunnelDatabase reads the database a tunnel read is about, as the person
// sees it: a project they can't see is not found.
func (s *server) tunnelDatabase(w http.ResponseWriter, r *http.Request) (services.Service, databases.Settings, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return services.Service{}, databases.Settings{}, false
	}
	svc, err := services.Get(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return svc, databases.Settings{}, false
	}
	d, err := databases.Of(svc)
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return svc, d, false
	}
	return svc, d, true
}

// tunnelCheck says whether the person may open a tunnel to the database
// now, by the rule tunnel.open applies, and how many they have open. It
// opens nothing and records nothing.
func (s *server) tunnelCheck(w http.ResponseWriter, r *http.Request) {
	_, d, ok := s.tunnelDatabase(w, r)
	if !ok {
		return
	}
	actor := actorFrom(r)
	open := s.Tunnels.Count(actor.UserID.String())
	// publicUrl is the address the CLI installs from and signs in to: the
	// install script downloads from it, so the dashboard shows the same one
	// even when reached by another host name (#1494 item 11).
	out := map[string]any{"allowed": true, "open": open, "max": fleet.TunnelsPerPerson, "publicUrl": s.publicURL()}
	switch {
	case actor.Kind != actions.ActorPerson || actor.UserID == uuid.Nil:
		out["allowed"], out["reason"] = false, "Only a person can open a tunnel, with their own token."
	case !databases.CanLookInside(actor.Role, d):
		out["allowed"], out["reason"] = false, databases.ErrTunnelForbidden.Error()
	case open >= fleet.TunnelsPerPerson:
		out["allowed"], out["reason"] = false, errTooManyTunnels.Message
	}
	writeJSON(w, 200, out)
}

// openTunnels lists the tunnels open to the database now: every one for
// owners and admins, a person's own for anyone else.
func (s *server) openTunnels(w http.ResponseWriter, r *http.Request) {
	svc, _, ok := s.tunnelDatabase(w, r)
	if !ok {
		return
	}
	actor := actorFrom(r)
	all := actor.Role.AtLeast(tenancy.RoleAdmin)
	list := []fleet.OpenTunnel{}
	for _, t := range s.Tunnels.OpenTo(svc.ID.String()) {
		if all || t.Owner == actor.UserID.String() && actor.UserID != uuid.Nil {
			list = append(list, t)
		}
	}
	writeJSON(w, 200, map[string]any{"tunnels": list, "all": all})
}

func (s *server) openTunnel(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	actor, ws := actorFrom(r), workspaceFrom(r)
	owner := actor.UserID.String()
	// Checked here so a refused tunnel records no Activity; Open checks
	// again while taking the place, which is what holds the limit (#102).
	if s.Tunnels.Count(owner) >= fleet.TunnelsPerPerson {
		WriteError(w, errTooManyTunnels, s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), "tunnel.open", callFor(r, mustJSON(map[string]any{"databaseId": id, "from": clientIP(r)})))
	if errors.Is(err, databases.ErrTunnelForbidden) {
		WriteError(w, &Error{Status: 403, Code: "forbidden", Message: err.Error()}, s.Logf)
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	o := out.(map[string]any)
	server, svc, port, name := o["serverId"].(uuid.UUID), o["serviceId"].(uuid.UUID), o["port"].(int), o["name"].(string)

	ctx := context.WithoutCancel(r.Context())
	stream, err := s.Tunnels.Open(ctx, server, svc.String(), port, owner)
	if errors.Is(err, fleet.ErrTooManyTunnels) {
		WriteError(w, errTooManyTunnels, s.Logf)
		return
	}
	if err != nil {
		WriteError(w, &Error{Status: 503, Code: "server_offline", Message: "The server running " + name + " is not connected. Check it in Servers, then try again."}, s.Logf)
		return
	}
	stream.Describe(actor.Label, clientIP(r))
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		stream.Close("the connection could not start")
		return
	}
	c.SetReadLimit(1 << 20)
	opened := time.Now()

	// Access is checked again while the tunnel is open: a revoked token, a
	// signed-out session, a person removed or lowered in role, a project no
	// longer theirs, or developers' access turned off closes it (#101).
	go func() {
		tick := time.NewTicker(TunnelRecheckEvery)
		defer tick.Stop()
		for {
			select {
			case <-stream.Done():
				return
			case <-tick.C:
				if why := s.tunnelAccessEnded(ctx, r, ws, actor.UserID, id); why != "" {
					stream.Close(why)
					return
				}
			}
		}
	}()

	// Database -> computer.
	go func() {
		for {
			p, err := stream.Recv(ctx)
			if err != nil {
				_ = c.Close(websocket.StatusNormalClosure, stream.Reason())
				return
			}
			wctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			err = c.Write(wctx, websocket.MessageBinary, p)
			cancel()
			if err != nil {
				stream.Close("the computer disconnected")
				return
			}
		}
	}()
	// Computer -> database, until either side ends.
	for {
		_, p, err := c.Read(ctx)
		if err != nil {
			stream.Close("the computer closed the tunnel")
			break
		}
		if err := stream.Send(ctx, p); err != nil {
			break
		}
	}
	<-stream.Done()
	mins := int(time.Since(opened).Round(time.Minute) / time.Minute)
	e := activity.Entry{WorkspaceID: &ws, ActorKind: string(actor.Kind), ActorLabel: actor.Label, Action: "tunnel.close", TargetKind: "service", TargetID: svc.String(),
		Summary: "Closed the database tunnel to " + name + " after " + plural(mins, "minute") + " (" + stream.Reason() + ")"}
	if actor.UserID != uuid.Nil {
		uid := actor.UserID
		e.ActorID = &uid
	}
	if err := activity.Insert(ctx, s.Pool, e); err != nil {
		s.Logf("tunnel: could not record its end: %v", err)
	}
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return strconv.Itoa(n) + " " + word + "s"
}

// TunnelRecheckEvery is how often an open tunnel checks that the person may
// still have it (#101).
var TunnelRecheckEvery = time.Minute

// tunnelAccessEnded says why the person who opened a tunnel to database id may
// no longer have it, or "" while they may. A check that cannot be made right
// now (the database restarting) is not a reason: the next one decides.
func (s *server) tunnelAccessEnded(ctx context.Context, r *http.Request, ws, user, id uuid.UUID) string {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if _, viaToken := r.Context().Value(keyAPIToken).(tokens.Token); viaToken {
		raw, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if _, err := tokens.Lookup(cctx, s.Pool, strings.TrimSpace(raw)); err != nil {
			if errors.Is(err, tokens.ErrInvalid) {
				return "the API token it was opened with was revoked or expired"
			}
			return ""
		}
	} else if _, err := s.Sessions.Lookup(cctx, tokenFrom(r)); errors.Is(err, auth.ErrNoSession) {
		return "you were signed out"
	}
	m, err := s.Store.Membership(cctx, ws, user)
	if errors.Is(err, tenancy.ErrNotMember) || errors.Is(err, tenancy.ErrNotFound) {
		return "you are no longer a member of this workspace"
	}
	if err != nil {
		return ""
	}
	a := actions.Actor{Kind: actions.ActorPerson, UserID: user, Role: m.Role}
	svc, err := services.Get(cctx, s.Pool, a, ws, id)
	if errors.Is(err, projects.ErrNotFound) {
		return "you no longer have access to this database"
	}
	if err != nil {
		return ""
	}
	d, err := databases.Of(svc)
	if err != nil {
		return "this is no longer a database"
	}
	if !databases.CanLookInside(m.Role, d) {
		return "you no longer have access to this database's tunnel"
	}
	return ""
}
