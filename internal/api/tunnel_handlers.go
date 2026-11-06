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
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
)

func (s *server) mountTunnels(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/workspaces/{ws}/databases/{id}/tunnel", s.requireAuth(s.requireWorkspace(s.openTunnel)))
}

func (s *server) openTunnel(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	actor, ws := actorFrom(r), workspaceFrom(r)
	owner := actor.UserID.String()
	if s.Tunnels.Count(owner) >= fleet.TunnelsPerPerson {
		WriteError(w, &Error{Status: 409, Code: "too_many_tunnels", Message: "You already have 4 database tunnels open. Close one first."}, s.Logf)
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
	if err != nil {
		WriteError(w, &Error{Status: 503, Code: "server_offline", Message: "The server running " + name + " is not connected. Check it in Servers, then try again."}, s.Logf)
		return
	}
	c, err := websocket.Accept(w, r, nil)
	if err != nil {
		stream.Close("the connection could not start")
		return
	}
	c.SetReadLimit(1 << 20)
	opened := time.Now()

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
