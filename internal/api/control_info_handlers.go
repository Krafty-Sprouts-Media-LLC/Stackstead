// What any signed-in member may read about the control server (ruling
// 2026-11-26): its name and running version, whether a newer version is
// ready, and whether an update is under way (#1778). Update details (the offer, progress, checks) stay with instance
// admins in the updates API.
package api

import (
	"net/http"
)

func (s *server) mountControlInfo(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/control", s.requireSession(false, s.getControlInfo))
	// Its name is an instance admin's to change (#2515).
	h("PATCH /api/v1/control", s.requireSession(false, s.requireInstanceAdmin(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "control.rename", 200, nil)
	})))
}

func (s *server) getControlInfo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var name string
	if err := s.Pool.QueryRow(ctx, `select control_name from instance where id = 1`).Scan(&name); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := map[string]any{"name": name, "running": "", "newerReady": false, "updating": false}
	if s.Updater != nil {
		out["updating"] = s.Updater.Updating()
	}
	if s.Updates != nil {
		st, err := s.Updates.State(ctx)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		out["running"] = st.Running
		out["newerReady"] = st.Offer != nil
	}
	writeJSON(w, 200, out)
}
