// Helper updates: how the rollout of a new helper version is going, and
// pausing or resuming it. Instance admins only.
package api

import "net/http"

func (s *server) mountHelperUpdates(h func(string, http.HandlerFunc)) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(fn)) }
	h("GET /api/v1/admin/helper-updates", admin(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 200, s.HelperUpdates.Status())
	}))
	h("POST /api/v1/admin/helper-updates/pause", admin(func(w http.ResponseWriter, r *http.Request) {
		s.execInput(w, r, "fleet.update.pause", map[string]any{})
	}))
	h("POST /api/v1/admin/helper-updates/resume", admin(func(w http.ResponseWriter, r *http.Request) {
		s.execInput(w, r, "fleet.update.resume", map[string]any{})
	}))
}
