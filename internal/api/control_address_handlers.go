// The control server's own address: instance admins see it and switch the
// dashboard from its IP-based address to their own domain.
package api

import "net/http"

func (s *server) mountControl(h func(string, http.HandlerFunc)) {
	h("GET /api/v1/admin/control", s.requireSession(false, s.requireInstanceAdmin(s.getControl)))
	h("POST /api/v1/admin/control/address", s.requireSession(false, s.requireInstanceAdmin(s.setControlAddress)))
}

func (s *server) getControl(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{
		"primary":   s.Control.Primary(),
		"hosts":     s.Control.Hosts(),
		"publicUrl": s.Control.PublicURL(),
		"tls":       s.TLSMode,
		// Where helpers connect (issue 882): it follows the dashboard's address,
		// and the older ones keep working for helpers that saved them.
		"helperUrl":       s.Control.HelperURL(),
		"helperOlderUrls": s.Control.HelperOlderURLs(),
	})
}

func (s *server) setControlAddress(w http.ResponseWriter, r *http.Request) {
	s.runAction(w, r, "control.set_address", 200)
}
