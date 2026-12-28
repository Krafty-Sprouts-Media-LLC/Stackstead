// Handler for a workspace's Activity log.
package api

import (
	"net/http"
	"strconv"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

func (s *server) listActivity(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	// A member who sees only some apps reads only theirs (private security item, 2.0.5).
	all, ids, err := projects.Visible(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	rows, err := activity.List(r.Context(), s.Pool, workspaceFrom(r), activity.Filter{ActorKind: q.Get("actor"), Before: before, Limit: limit, Limited: !all, Projects: ids})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	things, err := activity.Things(r.Context(), s.Pool, workspaceFrom(r), rows)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	apps, err := activity.Apps(r.Context(), s.Pool, workspaceFrom(r), rows)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(rows))
	for _, x := range rows {
		item := map[string]any{
			"thing": things[x.ID],
			"id":    x.ID, "at": x.At, "actorKind": x.ActorKind, "actorLabel": x.ActorLabel, "action": x.Action,
			"targetKind": x.TargetKind, "targetId": x.TargetID, "summary": x.Summary, "tag": x.Tag, "detail": x.Detail,
		}
		if a, ok := apps[x.ID]; ok {
			item["app"] = a
		}
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
