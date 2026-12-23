// The icons chosen for apps and servers, and the workspace's logo (#2162).
package api

import (
	"net/http"
	"regexp"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/icons"
)

func (s *server) mountIcons(h func(string, http.HandlerFunc)) {
	ws := func(f http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(f)) }
	h("GET /api/v1/workspaces/{ws}/icons", ws(s.listIcons))
	h("GET /api/v1/workspaces/{ws}/icons/{image}", ws(s.iconImage))
	h("PUT /api/v1/workspaces/{ws}/icons", ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, "icon.set", 200, nil) }))
}

func (s *server) listIcons(w http.ResponseWriter, r *http.Request) {
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := icons.List(r.Context(), s.Pool, workspaceFrom(r), all, ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"icons": list})
}

var imageName = regexp.MustCompile(`^[0-9a-f]{64}$`)

// iconImage serves an uploaded image. Its name is its content's, so a browser
// may keep it; private, since only the workspace's people may see it.
func (s *server) iconImage(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("image")
	all, ids, err := s.visible(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if !imageName.MatchString(name) {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	b, ok, err := icons.Image(r.Context(), s.Pool, workspaceFrom(r), name, all, ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if !ok {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	_, _ = w.Write(b)
}
