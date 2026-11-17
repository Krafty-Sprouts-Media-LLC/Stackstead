// Notification channels (Phase 4): a workspace's email and Telegram
// channels, and the installation's own for the platform's backup. Changes go
// through actions (internal/notify); a channel's secret is never returned.
package api

import (
	"net/http"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) mountNotify(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	inst := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(fn)) }
	instAct := func(name string, path map[string]string) http.HandlerFunc {
		return inst(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, 200, path) })
	}
	id := map[string]string{"id": "id"}
	h("GET /api/v1/workspaces/{ws}/notifications/channels", ws(s.listChannels(false)))
	h("POST /api/v1/workspaces/{ws}/notifications/channels", act("notify.channel.save", 200, nil))
	h("PUT /api/v1/workspaces/{ws}/notifications/channels/{id}", act("notify.channel.save", 200, id))
	h("POST /api/v1/workspaces/{ws}/notifications/channels/{id}/test", act("notify.channel.test", 200, id))
	h("DELETE /api/v1/workspaces/{ws}/notifications/channels/{id}", act("notify.channel.delete", 200, id))
	h("GET /api/v1/instance/notifications/channels", inst(s.listChannels(true)))
	h("POST /api/v1/instance/notifications/channels", instAct("notify.instance.channel.save", nil))
	h("PUT /api/v1/instance/notifications/channels/{id}", instAct("notify.instance.channel.save", id))
	h("POST /api/v1/instance/notifications/channels/{id}/test", instAct("notify.instance.channel.test", id))
	h("DELETE /api/v1/instance/notifications/channels/{id}", instAct("notify.instance.channel.delete", id))
}

func (s *server) listChannels(instance bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var ws *uuid.UUID
		if !instance {
			// Who gets the messages is for admins, like the Settings section.
			if !actorFrom(r).Role.AtLeast(tenancy.RoleAdmin) {
				WriteError(w, errForbidden, s.Logf)
				return
			}
			id := workspaceFrom(r)
			ws = &id
		}
		list, err := notify.Channels(r.Context(), s.Pool, ws)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		if list == nil {
			list = []notify.Channel{}
		}
		writeJSON(w, 200, map[string]any{"channels": list})
	}
}
