// Handlers for a service's web addresses: its temporary address and own
// domains, each with what DNS says and its HTTPS certificate's state.
package api

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

func (s *server) mountDomains(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/services/{id}/addresses", ws(s.serviceAddresses))
	h("POST /api/v1/workspaces/{ws}/services/{id}/domains", act("domain.add", 201, map[string]string{"id": "serviceId"}))
	h("DELETE /api/v1/workspaces/{ws}/domains/{id}", act("domain.remove", 200, map[string]string{"id": "id"}))
	h("PUT /api/v1/workspaces/{ws}/domains/{id}/upload-limit", act("domain.upload_limit", 200, map[string]string{"id": "id"})) // #726
}

func (s *server) serviceAddresses(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	var ip *string
	_ = s.Pool.QueryRow(ctx, `select sv.public_ip from environments e join servers sv on sv.id = e.server_id where e.id = $1`, x.EnvironmentID).Scan(&ip)
	var ours []net.IP
	if ip != nil {
		ours = []net.IP{net.ParseIP(*ip)}
	}
	items := []map[string]any{}
	if t, problem := domains.TemporaryWithNote(ctx, s.Pool, x); t != "" {
		note := "for testing"
		if problem != "" {
			note = problem // the app-domain record is not Stackstead's (#562)
		}
		items = append(items, map[string]any{"host": t, "kind": "temporary", "note": note})
	}
	own, err := domains.OfService(ctx, s.Pool, x.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for _, d := range own {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		dns := domains.Check(cctx, net.DefaultResolver, d.Host, ours)
		cancel()
		items = append(items, map[string]any{"id": d.ID, "host": d.Host, "kind": "own", "forceHttps": d.ForceHTTPS, "wwwRedirect": d.WWWRedirect,
			"basicAuthUser": d.BasicAuth, "pathPrefix": d.PathPrefix, "maxBodyBytes": d.MaxBodyBytes, "dns": dns, "cert": d.Cert})
	}
	writeJSON(w, 200, map[string]any{"addresses": items})
}
