// Handlers for a service's web addresses: its temporary address and own
// domains, each with what DNS says and its HTTPS certificate's state.
package api

import (
	"context"
	"net"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) mountDomains(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, status int, path map[string]string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, status, path) })
	}
	h("GET /api/v1/workspaces/{ws}/services/{id}/addresses", ws(s.serviceAddresses))
	// Moving production moves addresses (#1351): the list of what moves, with
	// its hash, then the move, which carries the hash back (owner only).
	h("GET /api/v1/workspaces/{ws}/projects/{id}/production-move", ws(s.productionMovePlan))
	h("POST /api/v1/workspaces/{ws}/projects/{id}/production-move", act("project.production.move", 200, map[string]string{"id": "projectId"}))
	// A kept address (#1351), removed by the owner, body {"host": name}.
	h("POST /api/v1/workspaces/{ws}/services/{id}/kept-addresses/remove", act("address.kept.remove", 200, map[string]string{"id": "serviceId"}))
	h("POST /api/v1/workspaces/{ws}/services/{id}/domains", act("domain.add", 201, map[string]string{"id": "serviceId"}))
	h("DELETE /api/v1/workspaces/{ws}/domains/{id}", act("domain.remove", 200, map[string]string{"id": "id"}))
	h("PUT /api/v1/workspaces/{ws}/domains/{id}/upload-limit", act("domain.upload_limit", 200, map[string]string{"id": "id"})) // #726
	// The main address (#1089, #1161): an own domain's role, or the
	// Stackstead address's, which has no id and is never removed.
	h("PUT /api/v1/workspaces/{ws}/domains/{id}/role", act("domain.set_role", 200, map[string]string{"id": "id"}))
	h("PUT /api/v1/workspaces/{ws}/services/{id}/stackstead-address/role", act("domain.set_role", 200, map[string]string{"id": "serviceId"}))
	// The switch "No password on this address" (#1181), body {"on": bool}.
	h("PUT /api/v1/workspaces/{ws}/domains/{id}/no-password", act("domain.no_password", 200, map[string]string{"id": "id"}))
	// Its other www name sends visitors here too (#2267), body {"on": bool}.
	h("PUT /api/v1/workspaces/{ws}/domains/{id}/www", act("domain.www", 200, map[string]string{"id": "id"}))
	// A DNS record the owner removed at Cloudflare, managed and made again
	// (#1249), body {"host": name}.
	h("POST /api/v1/workspaces/{ws}/dns-records/add-back", act("dns.add_back", 200, nil))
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
	own, err := domains.OfService(ctx, s.Pool, x.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	t, problem, addBack := domains.TemporaryRecord(ctx, s.Pool, x)
	// Where the other addresses send visitors now: the main address once it
	// works over HTTPS; until then they serve the app.
	target := domains.Target(t, own)
	main := ""
	for _, d := range own {
		if d.Role == domains.RoleMain {
			main = d.Host
		}
	}
	if t != "" {
		note := "for testing"
		if problem != "" {
			note = problem // the app-domain record is not Stackstead's (#562)
		}
		role := domains.RoleMain
		if main != "" {
			role = domains.TemporaryRole(ctx, s.Pool, x.ID)
		}
		item := map[string]any{"host": t, "kind": "temporary", "note": note, "role": role, "removable": false}
		if addBack != "" {
			// The owner removed its app-domain record at Cloudflare (#1249).
			item["addBack"] = addBack
		}
		if role == domains.RoleRedirect {
			addRedirect(item, target, main)
		}
		items = append(items, item)
	}
	// Kept addresses (#1351): the part's old address before the bare one
	// followed the production mark, answering as the Stackstead address does.
	for _, k := range domains.KeptHosts(ctx, s.Pool, x) {
		items = append(items, map[string]any{"host": k, "kind": "kept", "role": domains.RoleServes, "removable": true})
	}
	// Which password each address asks for, from the same source as its
	// route, a restore copy's included (#1185).
	kinds, appHas, err := domains.Passwords(ctx, s.Pool, x.ID, own)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// Whether Stackstead makes each domain's record, read once (#858).
	managed, err := domains.ManagedHosts(ctx, s.Pool, x.WorkspaceID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	for _, d := range own {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		dns := domains.Check(cctx, net.DefaultResolver, d.Host, ours)
		cancel()
		item := map[string]any{"id": d.ID, "host": d.Host, "kind": "own", "forceHttps": d.ForceHTTPS || kinds[d.ID] != domains.PasswordNone, "wwwRedirect": d.WWWRedirect,
			"basicAuthUser": d.BasicAuth, "pathPrefix": d.PathPrefix, "maxBodyBytes": d.MaxBodyBytes, "dns": dns, "cert": d.Cert,
			"role": d.Role, "removable": true,
			// Which password it asks for (own, app or none) and the switch
			// that makes it public on purpose (#1181).
			// An address that asks for a password is always HTTPS (#1185),
			// so forceHttps above says what it does, not only what was chosen.
			"password": kinds[d.ID], "noPassword": d.NoPassword}
		if d.Role == domains.RoleRedirect && d.Host != target {
			addRedirect(item, target, main)
		}
		// The record it needs, for the dashboard to show after Add, and
		// whether Stackstead makes it in Cloudflare instead (#858).
		var at net.IP
		if len(ours) > 0 {
			at = ours[0]
		}
		if typ, value, wait := domains.RecordToAdd(d.Host, t, at); wait == "" {
			item["record"] = map[string]string{"type": typ, "value": value}
		} else {
			item["recordWait"] = wait
		}
		item["managed"] = managed(d.Host)
		tctx, tcancel := context.WithTimeout(ctx, 3*time.Second)
		if tw := domains.TwinOf(tctx, s.Pool, net.DefaultResolver, x.WorkspaceID, d, ours); tw != nil {
			item["twin"] = tw
		}
		tcancel()
		// Why its record in Cloudflare is not Stackstead's, such as one the
		// owner changed there (#1245).
		if note := domains.RecordNote(ctx, s.Pool, x.WorkspaceID, d.Host); note != "" {
			item["note"] = note
			// One the owner removed there can be added back (#1249).
			if domains.RecordRemoved(ctx, s.Pool, x.WorkspaceID, d.Host) {
				item["addBack"] = d.Host
			}
		}
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"addresses": items, "appHasPassword": appHas})
}

// addRedirect says where an address with the redirect role sends visitors:
// redirectsTo when it does now, or waitingFor the main address while that
// does not work over HTTPS yet, when it serves the app instead.
func addRedirect(item map[string]any, target, main string) {
	if target != "" {
		item["redirectsTo"] = target
		return
	}
	item["waitingFor"] = main
}

// productionMovePlan is what moving an app's production mark to the copy
// ?to= would change (#1351): addresses, DNS records, certificates and own
// domains, with the hash the move must carry back. Owners only, as the move.
func (s *server) productionMovePlan(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleOwner) {
		WriteError(w, actions.ErrForbidden, s.Logf)
		return
	}
	project, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, projects.ErrNotFound, s.Logf)
		return
	}
	to, err := uuid.Parse(r.URL.Query().Get("to"))
	if err != nil {
		WriteError(w, actions.Invalid("Choose the copy to make production."), s.Logf)
		return
	}
	plan, err := domains.PlanProductionMove(r.Context(), s.Pool, net.DefaultResolver, workspaceFrom(r), project, to)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, plan)
}
