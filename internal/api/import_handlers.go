// The importer: moving a project from Dokploy (Phase 6). Owners only. A
// move's page shows its Dokploy servers with the SSH lines, its items with
// their grades, notes, state, counts, copy time, logs and DNS records. What
// an item becomes is never shown whole: it carries passwords and variable
// values. The report downloads as plain text with no secret.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) mountImports(h func(string, http.HandlerFunc)) {
	owner := func(fn http.HandlerFunc) http.HandlerFunc {
		return s.requireAuth(s.requireWorkspace(func(w http.ResponseWriter, r *http.Request) {
			if !actorFrom(r).Role.AtLeast(tenancy.RoleOwner) {
				WriteError(w, actions.ErrForbidden, s.Logf)
				return
			}
			fn(w, r)
		}))
	}
	act := func(name string) http.HandlerFunc {
		return owner(func(w http.ResponseWriter, r *http.Request) {
			s.runWithPath(w, r, name, 200, map[string]string{"id": "id"})
		})
	}
	base := "/api/v1/workspaces/{ws}/imports"
	h("GET "+base, owner(s.listImports))
	h("POST "+base, owner(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, "import.connect", 200, nil) }))
	h("GET "+base+"/{id}", owner(s.getImport))
	h("GET "+base+"/{id}/report", owner(s.importReport))
	for _, step := range []string{"choose", "plan", "build", "attach", "copy", "switch", "finish", "cancel"} {
		h("POST "+base+"/{id}/"+step, act("import."+step))
	}
	h("POST "+base+"/{id}/hosts/{serverId}/read", owner(s.readHostKey))
	h("POST "+base+"/{id}/hosts/{serverId}/confirm", owner(s.confirmHost))
	h("POST "+base+"/{id}/items/{itemId}/start-on-dokploy", owner(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "import.start_on_dokploy", 200, map[string]string{"id": "id", "itemId": "itemId"})
	}))
}

// dokployServer is a host's Dokploy server id from the path: "main" is
// Dokploy's main server.
func dokployServer(r *http.Request) string {
	if id := r.PathValue("serverId"); id != "main" {
		return id
	}
	return ""
}

func (s *server) moveOf(w http.ResponseWriter, r *http.Request) (importer.Move, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return importer.Move{}, false
	}
	m, err := importer.GetMove(r.Context(), s.Pool, workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return m, false
	}
	return m, true
}

func (s *server) listImports(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Pool.Query(r.Context(), `select id, dokploy_url, dokploy_version, coalesce(project_name, ''), state, created_at, finished_at
		from import_moves where workspace_id = $1 order by created_at desc`, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (map[string]any, error) {
		var id uuid.UUID
		var url, version, project, state string
		var at time.Time
		var done *time.Time
		err := row.Scan(&id, &url, &version, &project, &state, &at, &done)
		return map[string]any{"id": id, "dokployUrl": url, "version": version, "projectName": project, "state": state, "createdAt": at, "finishedAt": done}, err
	})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"moves": list})
}

// importItem is an item as its page shows it: never its passwords or
// variable values.
type importItem struct {
	ID        uuid.UUID       `json:"id"`
	Key       string          `json:"key"`
	Kind      string          `json:"kind"`
	Name      string          `json:"name"`
	Grade     string          `json:"grade"`
	Note      string          `json:"note"`
	State     string          `json:"state"`
	Becomes   string          `json:"becomes"` // app, database, compose, scheduled, volume
	Domains   []string        `json:"domains"`
	ServiceID *uuid.UUID      `json:"serviceId"`
	SizeBytes int64           `json:"sizeBytes"`
	Seconds   float64         `json:"copySeconds"`
	CopiedAt  *time.Time      `json:"copiedAt"`
	Detail    string          `json:"detail"`
	Counts    json.RawMessage `json:"counts"`
	CheckedAt *time.Time      `json:"checkedAt"`
	DNS       json.RawMessage `json:"dns"`
	Logs      []string        `json:"logs"`
}

func (s *server) importItems(r *http.Request, moveID uuid.UUID) ([]importItem, error) {
	rows, err := s.Pool.Query(r.Context(), `select id, key, kind, name, grade, note, state, coalesce(becomes->>'Kind', ''),
		coalesce((select json_agg(d->>'Host') from jsonb_array_elements(case when jsonb_typeof(becomes->'Domains') = 'array' then becomes->'Domains' else '[]' end) d), '[]'),
		service_id, size_bytes, copy_seconds, copied_at, detail, counts, checked_at, dns,
		coalesce((select json_agg(line order by at) from (select line, at from import_logs where item_id = i.id order by at desc limit 50) l), '[]')
		from import_items i where move_id = $1 order by key`, moveID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (importItem, error) {
		var it importItem
		var domains, logs []byte
		err := row.Scan(&it.ID, &it.Key, &it.Kind, &it.Name, &it.Grade, &it.Note, &it.State, &it.Becomes, &domains, &it.ServiceID,
			&it.SizeBytes, &it.Seconds, &it.CopiedAt, &it.Detail, &it.Counts, &it.CheckedAt, &it.DNS, &logs)
		_ = json.Unmarshal(domains, &it.Domains)
		_ = json.Unmarshal(logs, &it.Logs)
		return it, err
	})
}

func (s *server) getImport(w http.ResponseWriter, r *http.Request) {
	m, ok := s.moveOf(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	hosts, err := importer.Hosts(ctx, s.Pool, m.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var target string
	if m.TargetServerID != nil {
		_ = s.Pool.QueryRow(ctx, `select coalesce(public_ip, '') from servers where id = $1`, *m.TargetServerID).Scan(&target)
	}
	hs := make([]map[string]any, 0, len(hosts))
	for _, h := range hosts {
		id := h.DokployServerID
		if id == "" {
			id = "main"
		}
		x := map[string]any{"serverId": id, "name": h.Name, "address": h.Address, "port": h.Port, "fingerprint": h.Fingerprint,
			"confirmedAt": h.ConfirmedAt, "removeLine": importer.RemoveLine(m.ID)}
		if target != "" && m.State != importer.StateFinished && m.State != importer.StateCancelled {
			x["addLine"] = importer.AddLine(m.ID, target, m.SSHPublic)
		}
		hs = append(hs, x)
	}
	items, err := s.importItems(r, m.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"id": m.ID, "dokployUrl": m.DokployURL, "version": m.DokployVersion, "state": m.State,
		"projectName": m.ProjectName, "projectId": m.ProjectID, "intoProjectId": m.IntoProjectID, "targetServerId": m.TargetServerID, "targetAddress": target,
		"createdAt": m.CreatedAt, "hosts": hs, "items": items, "error": m.Error})
}

var gradeWords = map[string]string{"comes": "Comes over", "note": "With a note", "step": "Data needs a step", "stays": "Stays behind"}

func (s *server) importReport(w http.ResponseWriter, r *http.Request) {
	m, ok := s.moveOf(w, r)
	if !ok {
		return
	}
	items, err := s.importItems(r, m.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Move from Dokploy %s at %s\nStarted %s. State: %s.\n\n", m.DokployVersion, m.DokployURL, m.CreatedAt.UTC().Format("2006-01-02 15:04 UTC"), m.State)
	for _, it := range items {
		fmt.Fprintf(&b, "%s: %s (%s)\n  %s. %s\n", gradeWords[it.Grade], it.Name, it.Kind, it.State, it.Note)
		if it.Detail != "" {
			fmt.Fprintf(&b, "  %s\n", it.Detail)
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="dokploy-move-`+m.ID.String()[:8]+`.txt"`)
	_, _ = w.Write([]byte(b.String()))
}

func (s *server) readHostKey(w http.ResponseWriter, r *http.Request) {
	m, ok := s.moveOf(w, r)
	if !ok {
		return
	}
	if s.Imports == nil || s.Imports.Jobs == nil {
		WriteError(w, actions.Invalid("This control server cannot reach servers' helpers."), s.Logf)
		return
	}
	fp, err := s.Imports.ReadHostKey(r.Context(), workspaceFrom(r), m.ID, dokployServer(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"fingerprint": fp})
}

func (s *server) confirmHost(w http.ResponseWriter, r *http.Request) {
	var in struct{ Fingerprint string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	raw, _ := json.Marshal(map[string]any{"id": id, "dokployServerId": dokployServer(r), "fingerprint": in.Fingerprint})
	out, err := s.Actions.Execute(r.Context(), "import.confirm_host", callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, out)
}
