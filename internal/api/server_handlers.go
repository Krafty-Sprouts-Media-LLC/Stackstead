// Handlers for servers: list with live status, one server, metric ranges, and
// the server actions (join code, rename, remove, terminals on or off).
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/room"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
)

func (s *server) mountServers(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/servers", ws(s.listServers))
	h("POST /api/v1/workspaces/{ws}/servers/join-codes", ws(func(w http.ResponseWriter, r *http.Request) {
		s.runAction(w, r, "server.join_code.create", 200)
	}))
	h("GET /api/v1/workspaces/{ws}/servers/{id}", ws(s.getServer))
	h("GET /api/v1/workspaces/{ws}/servers/{id}/metrics", ws(s.serverMetrics))
	h("PATCH /api/v1/workspaces/{ws}/servers/{id}", ws(s.renameServer))
	h("DELETE /api/v1/workspaces/{ws}/servers/{id}", ws(s.removeServer))
	h("PUT /api/v1/workspaces/{ws}/servers/{id}/build-limits", ws(s.setBuildLimits))
	h("DELETE /api/v1/workspaces/{ws}/servers/{id}/build-limits", ws(func(w http.ResponseWriter, r *http.Request) {
		s.execWithServer(w, r, "server.reset_build_limits", nil)
	}))
	// 202: the helper clears the cache after the builds running now finish,
	// and Activity says what that freed.
	h("DELETE /api/v1/workspaces/{ws}/servers/{id}/build-cache", ws(func(w http.ResponseWriter, r *http.Request) {
		s.execWithServerStatus(w, r, "server.clear_build_cache", nil, http.StatusAccepted)
	}))
	// Owners switch terminals on or off for a server; off closes every
	// terminal open on it (Phase 9).
	h("PUT /api/v1/workspaces/{ws}/servers/{id}/terminals", ws(s.setServerTerminals))
	h("PUT /api/v1/workspaces/{ws}/servers/{id}/control-apps", ws(s.setServerControlApps))
	// 202: the helper restarts the web proxy, and Activity says how it went.
	h("POST /api/v1/workspaces/{ws}/servers/{id}/proxy/restart", ws(func(w http.ResponseWriter, r *http.Request) {
		s.execWithServerStatus(w, r, "server.proxy.restart", nil, http.StatusAccepted)
	}))
}

func latestJSON(m proto.Metrics) map[string]any {
	// own is what Stackstead itself uses on the server (#781); null when its
	// helper is older than 1.7.0 and does not say.
	return map[string]any{"at": m.At, "cpuPct": m.CPUPct, "memUsedBytes": m.MemUsedBytes, "diskUsedBytes": m.DiskUsedBytes, "load1": m.Load1, "own": m.Own}
}

// serverJSON is a server as the API shows it; ctx is the request's, so a
// lookup ends when the request does (#1173).
func (s *server) serverJSON(ctx context.Context, x servers.Server, latest *proto.Metrics) map[string]any {
	now := s.Now()
	out := map[string]any{
		"id": x.ID, "name": x.Name, "hostname": x.Hostname, "os": x.OS, "osVersion": x.OSVersion, "arch": x.Arch,
		"agentVersion": x.AgentVersion, "dockerVersion": x.DockerVersion, "caddyVersion": x.CaddyVersion, "cpuCount": x.CPUCount, "memTotalBytes": x.MemTotalBytes, "diskTotalBytes": x.DiskTotalBytes,
		"lastSeenAt": x.LastSeenAt, "createdAt": x.CreatedAt,
		"status": fleet.StatusOf(x, now), "statusSentence": fleet.StatusSentence(x, now), "latest": nil,
	}
	// A server not reporting because the helper port turned its helper
	// away says so (#1138).
	if s.HelperRefused != nil && fleet.StatusOf(x, now) != fleet.StatusOnline {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		if ref := s.HelperRefused(ctx, x.ID); ref != nil {
			out["statusSentence"] = fleet.StatusSentenceWith(x, now, ref)
		}
		cancel()
	}
	if latest != nil {
		out["latest"] = latestJSON(*latest)
	}
	if x.SecurityUpdates != nil {
		out["securityUpdates"] = x.SecurityUpdates
	}
	if x.Firewall != nil {
		out["firewall"] = x.Firewall
	}
	if x.Reach != nil {
		out["reach"] = x.Reach
	}
	if s.HelperLink != nil {
		if l := s.HelperLink(x.ID); l != nil {
			out["helperLink"] = l
		}
	}
	// The address its helper connects from, which is the server's public one.
	if x.PublicIP != nil {
		out["ip"] = *x.PublicIP
	}
	if s.HelperMoveDamaged != nil {
		if why := s.HelperMoveDamaged(x.ID); why != "" {
			out["moveDamaged"] = why
		}
	}
	if s.HelperAnswersIn != nil {
		if d, ok := s.HelperAnswersIn(x.ID); ok {
			out["answersInMs"] = d.Milliseconds()
		}
	}
	out["terminalsOn"] = x.TerminalsOn
	// The control server's own machine takes apps only on an instance
	// admin's word (#1448).
	// The stored flag too, so the line stays while its helper is away (#1462
	// item 1): the live answer is unknown then.
	if x.ControlMachine || s.ControlMachineServer != nil && s.ControlMachineServer(x.ID) {
		out["controlMachine"] = true
		out["controlApps"] = x.ControlApps
	}
	if x.TerminalsChangedAt != nil {
		out["terminalsChangedAt"] = x.TerminalsChangedAt
		out["terminalsChangedBy"] = x.TerminalsChangedBy
	}
	if x.DockerVersion != "" {
		out["dockerCurrent"] = servers.DockerCurrent
		out["dockerBehind"] = servers.DockerBehind(x.DockerVersion)
		out["dockerUpgrade"] = servers.DockerUpgrade
	}
	return out
}

func (s *server) listServers(w http.ResponseWriter, r *http.Request) {
	list, err := s.Servers.List(r.Context(), workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	ids := make([]uuid.UUID, len(list))
	for i, x := range list {
		ids[i] = x.ID
	}
	latest, err := metrics.Latest(r.Context(), s.Pool, ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	rooms, err := s.roomOn(r.Context(), workspaceFrom(r), ids)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	items := make([]map[string]any, 0, len(list))
	for _, x := range list {
		var l *proto.Metrics
		if m, ok := latest[x.ID]; ok {
			l = &m
		}
		item := s.serverJSON(r.Context(), x, l)
		item["usedBytes"], item["roomBytes"] = rooms[x.ID].UsedBytes, rooms[x.ID].RoomBytes
		items = append(items, item)
	}
	writeJSON(w, 200, map[string]any{"servers": items})
}

// roomOn is each of the workspace's servers ids' memory as Stackstead counts
// it (#2050): the most it really used this week, and its room for new apps.
func (s *server) roomOn(ctx context.Context, ws uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]room.Server, error) {
	rows, err := s.Pool.Query(ctx, `select v.id, coalesce(v.mem_total_bytes, 0), `+room.Used("v.id")+` from servers v where v.workspace_id = $1 and v.id = any($2)`, ws, ids)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]room.Server{}
	for rows.Next() {
		var id uuid.UUID
		var total, used int64
		if err := rows.Scan(&id, &total, &used); err != nil {
			rows.Close()
			return nil, err
		}
		out[id] = room.New(total, used)
	}
	return out, rows.Err()
}

// pathServer loads the {id} server inside the request's workspace.
func (s *server) pathServer(w http.ResponseWriter, r *http.Request) (servers.Server, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return servers.Server{}, false
	}
	x, err := s.Servers.Get(r.Context(), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return servers.Server{}, false
	}
	return x, true
}

func (s *server) getServer(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathServer(w, r)
	if !ok {
		return
	}
	latest, err := metrics.Latest(r.Context(), s.Pool, []uuid.UUID{x.ID})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	var l *proto.Metrics
	if m, ok := latest[x.ID]; ok {
		l = &m
	}
	rooms, err := s.roomOn(r.Context(), workspaceFrom(r), []uuid.UUID{x.ID})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := s.serverJSON(r.Context(), x, l)
	out["builds"] = buildsJSON(x)
	out["usedBytes"], out["roomBytes"] = rooms[x.ID].UsedBytes, rooms[x.ID].RoomBytes
	writeJSON(w, 200, out)
}

// buildsJSON is a server's build limits beside the defaults for its size.
// The cache in use and the builds running now are reported by the server's
// helper.
func buildsJSON(x servers.Server) map[string]any {
	return map[string]any{
		"limits":         servers.EffectiveBuildLimits(x),
		"defaults":       servers.DefaultBuildLimits(x.CPUCount, x.MemTotalBytes, x.DiskTotalBytes),
		"cacheUsedBytes": x.BuildCacheBytes,
		"running":        []any{},
		// off: builds are turned off here; suggestOff: it is small enough that they should be (#780).
		"off":        servers.BuildsOff(x),
		"suggestOff": servers.SuggestBuildsOff(x),
	}
}

// metricKeys names each kept series of a machine in the charts' answer.
var metricKeys = map[string]string{"cpu": "cpuPct", "mem": "memUsedBytes", "disk": "diskUsedBytes", "load1": "load1", "net_rx": "netRxBps", "net_tx": "netTxBps"}

func (s *server) serverMetrics(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathServer(w, r)
	if !ok {
		return
	}
	rng, err := metrics.ParseRange(r.URL.Query().Get("range"))
	if err != nil {
		WriteError(w, invalid("Choose a time range: 1h, 6h, 24h, 7d or 30d."), s.Logf)
		return
	}
	c, err := metrics.Points(r.Context(), s.Pool, metrics.KindServer, x.ID.String(), metrics.Names[metrics.KindServer], rng, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := map[string]any{
		"range": rng.Name, "stepSeconds": int(rng.Step.Seconds()), "times": c.Times,
		"memTotalBytes": x.MemTotalBytes, "diskTotalBytes": x.DiskTotalBytes,
	}
	peak := map[string]any{}
	for name, key := range metricKeys {
		out[key] = c.Avg[name]
		peak[key] = c.Peak[name]
	}
	out["peak"] = peak
	// When the disk will be full at its pace over the last 7 days; null when
	// it is not filling.
	out["fullInDays"] = nil
	if days, growing, err := alerts.DiskFullIn(r.Context(), s.Pool, x.ID, s.Now()); err == nil && growing {
		out["fullInDays"] = days
	}
	writeJSON(w, 200, out)
}

// execWithServer runs a server action whose input carries the {id} from the path.
func (s *server) execWithServer(w http.ResponseWriter, r *http.Request, name string, extra map[string]any) {
	s.execWithServerStatus(w, r, name, extra, http.StatusOK)
}

// execWithServerStatus is execWithServer answering with status on success.
func (s *server) execWithServerStatus(w http.ResponseWriter, r *http.Request, name string, extra map[string]any, status int) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	in := map[string]any{"serverId": id}
	for k, v := range extra {
		in[k] = v
	}
	raw, _ := json.Marshal(in)
	out, err := s.Actions.Execute(r.Context(), name, callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, status, out)
}

func (s *server) renameServer(w http.ResponseWriter, r *http.Request) {
	var body struct{ Name string }
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.execWithServer(w, r, "server.rename", map[string]any{"name": body.Name})
}

// setBuildLimits changes the build limits given in the body and leaves the
// others as they are.
func (s *server) setBuildLimits(w http.ResponseWriter, r *http.Request) {
	var body map[string]any
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	in := map[string]any{}
	for _, k := range []string{"cpu", "memoryBytes", "slots", "cacheBytes", "off"} {
		if v, ok := body[k]; ok && v != nil {
			in[k] = v
		}
	}
	s.execWithServer(w, r, "server.set_build_limits", in)
}

// setServerTerminals switches terminals on or off: {"on": false}.
func (s *server) setServerTerminals(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On *bool `json:"on"`
	}
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	in := map[string]any{}
	if body.On != nil {
		in["on"] = *body.On
	}
	s.execWithServer(w, r, "server.terminals.set", in)
}

func (s *server) setServerControlApps(w http.ResponseWriter, r *http.Request) {
	var body struct {
		On *bool `json:"on"`
	}
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	in := map[string]any{}
	if body.On != nil {
		in["on"] = *body.On
	}
	s.execWithServer(w, r, "server.control_apps.set", in)
}

func (s *server) removeServer(w http.ResponseWriter, r *http.Request) {
	s.execWithServer(w, r, "server.remove", nil)
}
