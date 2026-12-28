package api

// The installation's own Activity (#1331): what happened to Stackstead itself
// rather than to a workspace (its updates, the control server's address, who
// read its log, its own settings). Those entries have no workspace, so the
// workspace Activity never shows them. Instance admins only.

import (
	"net/http"
	"strconv"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
)

// instanceActivityKinds are the drawing's filters (the v7 drawing views/ctlact7.js),
// each as the actions it keeps.
var instanceActivityKinds = map[string][]string{
	"updates":  {"platform.update%", "platform.set_updates", "platform.set_release_source", "platform.dismiss_update_result"},
	"address":  {"control.set_address"},
	"logs":     {"log.control.%"},
	"settings": {"platform.set_assistant", "platform.set_mcp", "platform.backup.%", "instance.setup", "control.rename"},
}

func (s *server) listInstanceActivity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	f := activity.Filter{Before: before, Limit: limit}
	if kind := q.Get("kind"); kind != "" {
		acts, ok := instanceActivityKinds[kind]
		if !ok {
			WriteError(w, invalid("Unknown kind: use updates, address, logs or settings."), s.Logf)
			return
		}
		f.Actions = acts
	}
	rows, err := activity.ListInstance(r.Context(), s.Pool, f)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, x := range rows {
		items = append(items, map[string]any{
			"id": x.ID, "at": x.At, "actorKind": x.ActorKind, "actorLabel": x.ActorLabel, "action": x.Action,
			"targetKind": x.TargetKind, "targetId": x.TargetID, "summary": x.Summary, "tag": x.Tag, "detail": x.Detail,
		})
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
