// MCP for the dashboard (Phase 7): whether MCP is on in the workspace and
// for the installation, the address clients connect to, the switches, and
// the call log (everyone sees their own calls; owners and admins see the
// workspace's). MCP keys are made and revoked through the token routes; a
// new key comes with the line that adds it to Claude Code.
package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

func (s *server) mountMCP(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	base := "/api/v1/workspaces/{ws}/mcp"
	h("GET "+base, ws(s.mcpState))
	h("PUT "+base, ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, "workspace.set_mcp", 200, nil) }))
	h("GET "+base+"/calls", ws(s.mcpCalls))
	h("PUT /api/v1/platform/mcp", s.requireSession(false, s.requireInstanceAdmin(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "platform.set_mcp", 200, nil)
	})))
}

// mcpAddress is where MCP clients connect.
func (s *server) mcpAddress() string { return strings.TrimRight(s.publicURL(), "/") + "/mcp" }

// claudeCodeLine is the command that adds a key to Claude Code.
func (s *server) claudeCodeLine(key string) string {
	return `claude mcp add --transport http stackstead ` + s.mcpAddress() + ` --header "Authorization: Bearer ` + key + `"`
}

func (s *server) mcpState(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	on, err := mcp.WorkspaceOn(ctx, s.Pool, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	inst, err := mcp.InstallationOn(ctx, s.Pool)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"enabled": on, "installationEnabled": inst, "address": s.mcpAddress(),
		"canSwitch": actorFrom(r).Role.AtLeast(tenancy.RoleAdmin)})
}

// mcpCall is one logged call as the screen shows it.
type mcpCall struct {
	ID         uuid.UUID `json:"id"`
	At         time.Time `json:"at"`
	Person     string    `json:"person"`
	Key        string    `json:"key"`
	Client     string    `json:"client"`
	Tool       string    `json:"tool"`
	TargetKind string    `json:"targetKind"`
	Target     string    `json:"target"`
	Result     string    `json:"result"`
	Reason     string    `json:"reason"`
	DurationMs int       `json:"durationMs"`
}

func (s *server) mcpCalls(w http.ResponseWriter, r *http.Request) {
	a := actorFrom(r)
	q := r.URL.Query()
	mine := q.Get("mine") == "1" || !a.Role.AtLeast(tenancy.RoleAdmin)
	var key *uuid.UUID
	if k, err := uuid.Parse(q.Get("key")); err == nil {
		key = &k
	}
	rows, err := s.Pool.Query(r.Context(), `select c.id, c.at, coalesce(u.email, ''), coalesce(t.name, ''), c.client, c.tool, c.target_kind,
			coalesce(sv.name, c.target_id::text, ''), c.result, c.reason, c.duration_ms
		from mcp_calls c left join users u on u.id = c.user_id left join api_tokens t on t.id = c.token_id
		left join services sv on sv.id = c.target_id
		where c.workspace_id = $1 and (not $2 or c.user_id = $3) and ($4::uuid is null or c.token_id = $4) and ($5 = '' or c.result = $5)
		order by c.at desc limit 200`, workspaceFrom(r), mine, a.UserID, key, q.Get("result"))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mcpCall, error) {
		var c mcpCall
		err := row.Scan(&c.ID, &c.At, &c.Person, &c.Key, &c.Client, &c.Tool, &c.TargetKind, &c.Target, &c.Result, &c.Reason, &c.DurationMs)
		return c, err
	})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"calls": list})
}

// createToken runs token.create and, for an MCP key, adds the line that
// adds it to Claude Code.
func (s *server) createToken(w http.ResponseWriter, r *http.Request) {
	var in map[string]any
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	raw, _ := json.Marshal(in)
	out, err := s.Actions.Execute(r.Context(), "token.create", callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if m, ok := out.(map[string]any); ok && m["scope"] == tokens.ScopeMCP {
		if key, ok := m["token"].(string); ok {
			m["claudeCode"] = s.claudeCodeLine(key)
			m["address"] = s.mcpAddress()
		}
	}
	writeJSON(w, 200, out)
}
