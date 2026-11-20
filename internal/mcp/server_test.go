// Tests for the MCP endpoint, with the official SDK's client in this
// process: a key lists only the tools it may use, a call is answered and
// logged, a revoked key or MCP turned off is refused at the very next call
// of a session already open, a person's lost access is seen at the next
// call, the rate limit and the answer cap hold, a call whose log cannot be
// written does not run, and a personal token cannot reach /mcp.
package mcp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/investigate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

type world struct {
	pool         *pgxpool.Pool
	reg          *actions.Registry
	ws           uuid.UUID
	projA, projB uuid.UUID
	dev, viewer  actions.Actor
	url          string
	deps         *mcp.Deps
}

var owner = actions.Actor{Kind: actions.ActorPerson, Label: "o@example.com", Role: tenancy.RoleOwner}

func (w *world) exec(t *testing.T, a actions.Actor, name string, in any) map[string]any {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	m, _ := out.(map[string]any)
	return m
}

func newWorld(t *testing.T, change func(*mcp.Deps)) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	store := tenancy.NewStore(pool)
	ws, _ := store.CreateWorkspace(ctx, pool, "W")
	w := &world{pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID}
	projects.RegisterActions(w.reg)
	services.RegisterActions(w.reg)
	variables.RegisterActions(w.reg, box)
	tokens.RegisterActions(w.reg)
	mcp.RegisterActions(w.reg)
	investigate.Register(w.reg, investigate.Deps{Pool: pool, Box: box})
	srv := uuid.Must(uuid.NewV7())
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, srv, ws.ID)
	mk := func(name string) uuid.UUID {
		p := w.exec(t, owner, "project.create", map[string]any{"name": name})["id"].(uuid.UUID)
		e := w.exec(t, owner, "environment.create", map[string]any{"projectId": p, "name": "production", "serverId": srv})["id"].(uuid.UUID)
		w.exec(t, owner, "service.create", map[string]any{"environmentId": e, "name": strings.ToLower(name) + "-web", "image": "app"})
		return p
	}
	w.projA, w.projB = mk("A"), mk("B")
	person := func(email string, role tenancy.Role) actions.Actor {
		u, _ := store.CreateUser(ctx, pool, email, "x", false)
		_ = store.AddMember(ctx, pool, ws.ID, u.ID, role)
		return actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: email, Role: role}
	}
	w.dev = person("dev@example.com", tenancy.RoleDeveloper)
	w.viewer = person("viewer@example.com", tenancy.RoleViewer)
	w.exec(t, owner, "workspace.set_mcp", map[string]any{"enabled": true})
	w.deps = &mcp.Deps{Pool: pool, Registry: w.reg, Store: store, Now: time.Now}
	if change != nil {
		change(w.deps)
	}
	hs := httptest.NewServer(mcp.Handler(w.deps))
	t.Cleanup(hs.Close)
	w.url = hs.URL + "/mcp"
	return w
}

// key makes an MCP key as a person.
func (w *world) key(t *testing.T, a actions.Actor, in map[string]any) (string, uuid.UUID) {
	t.Helper()
	in["scope"], in["name"] = "mcp", "test"
	if _, ok := in["projectIds"]; !ok {
		in["allProjects"] = true
	}
	out := w.exec(t, a, "token.create", in)
	return out["token"].(string), out["id"].(uuid.UUID)
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

func (w *world) connect(t *testing.T, token string) (*sdk.ClientSession, error) {
	t.Helper()
	c := sdk.NewClient(&sdk.Implementation{Name: "test-client", Version: "1"}, nil)
	cs, err := c.Connect(context.Background(), &sdk.StreamableClientTransport{Endpoint: w.url, HTTPClient: &http.Client{Transport: bearer{token}}, MaxRetries: -1}, nil)
	if err == nil {
		t.Cleanup(func() { _ = cs.Close() })
	}
	return cs, err
}

func call(cs *sdk.ClientSession, tool string, args map[string]any) (string, bool, error) {
	res, err := cs.CallTool(context.Background(), &sdk.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		return "", false, err
	}
	var text string
	for _, c := range res.Content {
		if t, ok := c.(*sdk.TextContent); ok {
			text += t.Text
		}
	}
	return text, res.IsError, nil
}

func toolNames(t *testing.T, cs *sdk.ClientSession) []string {
	t.Helper()
	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, x := range res.Tools {
		out = append(out, x.Name)
	}
	return out
}

func TestToolsListedForKey(t *testing.T) {
	w := newWorld(t, nil)
	vk, _ := w.key(t, w.viewer, map[string]any{"logs": true})
	cs, err := w.connect(t, vk)
	if err != nil {
		t.Fatal(err)
	}
	if got := toolNames(t, cs); slices.Contains(got, "search_logs") || !slices.Contains(got, "list_services") {
		t.Fatalf("a viewer's key lists %v", got)
	}
	dk, _ := w.key(t, w.dev, map[string]any{"logs": true})
	cs2, _ := w.connect(t, dk)
	if got := toolNames(t, cs2); !slices.Contains(got, "search_logs") {
		t.Fatalf("a developer's key with logs lists %v", got)
	}
}

func TestCallAnsweredAndLogged(t *testing.T) {
	w := newWorld(t, nil)
	k, id := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	text, isErr, err := call(cs, "list_services", nil)
	if err != nil || isErr || !strings.Contains(text, "a-web") {
		t.Fatalf("answer = %q %v %v", text, isErr, err)
	}
	var result, client string
	_ = w.pool.QueryRow(context.Background(), `select result, client from mcp_calls where token_id = $1 and tool = 'list_services'`, id).Scan(&result, &client)
	if result != mcp.Answered || client != "test-client" {
		t.Fatalf("logged %q from %q", result, client)
	}
}

func TestRevokedKeyRefusedNextCall(t *testing.T) {
	w := newWorld(t, nil)
	k, id := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, w.dev, "token.revoke", map[string]any{"id": id})
	if text, isErr, err := call(cs, "list_services", nil); err == nil && !isErr {
		t.Fatalf("a revoked key was answered: %q", text)
	}
}

func TestWorkspaceOffRefusedNextCall(t *testing.T) {
	w := newWorld(t, nil)
	k, _ := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	w.exec(t, owner, "workspace.set_mcp", map[string]any{"enabled": false})
	if text, isErr, err := call(cs, "list_services", nil); err == nil && !isErr {
		t.Fatalf("answered with MCP off: %q", text)
	}
}

func TestInstallationOffRefused(t *testing.T) {
	w := newWorld(t, nil)
	k, _ := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(context.Background(), `update instance set mcp_enabled = false`); err != nil {
		t.Fatal(err)
	}
	if text, isErr, err := call(cs, "list_services", nil); err == nil && !isErr {
		t.Fatalf("answered with the installation off: %q", text)
	}
}

func TestDemotedPersonSeesLessNextCall(t *testing.T) {
	w := newWorld(t, nil)
	k, _ := w.key(t, w.dev, map[string]any{"logs": true})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	admin := owner
	admin.Role = tenancy.RoleAdmin
	w.exec(t, admin, "member.set_projects", map[string]any{"userId": w.dev.UserID, "projectIds": []uuid.UUID{w.projB}})
	text, _, err := call(cs, "list_services", nil)
	if err != nil || strings.Contains(text, "a-web") || !strings.Contains(text, "b-web") {
		t.Fatalf("after losing A: %q %v", text, err)
	}
	if err := w.deps.Store.SetRole(context.Background(), w.pool, w.ws, w.dev.UserID, tenancy.RoleViewer); err != nil {
		t.Fatal(err)
	}
	if text, isErr, err := call(cs, "search_logs", map[string]any{"service": "b-web"}); err == nil && !isErr {
		t.Fatalf("a person now a viewer read logs: %q", text)
	}
}

func TestRateLimit(t *testing.T) {
	w := newWorld(t, func(d *mcp.Deps) { d.PerMinute = 3 })
	k, _ := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	refused := false
	for range 6 {
		if _, isErr, err := call(cs, "list_services", nil); err != nil || isErr {
			refused = true
		}
	}
	if !refused {
		t.Fatal("six calls in a minute were all answered with a limit of three")
	}
}

func TestAnswerCutAt20KB(t *testing.T) {
	w := newWorld(t, func(d *mcp.Deps) { d.MaxAnswer = 40 })
	k, _ := w.key(t, w.dev, map[string]any{})
	cs, _ := w.connect(t, k)
	text, _, err := call(cs, "list_services", nil)
	if err != nil || len(text) > 200 || !strings.Contains(text, "(cut") {
		t.Fatalf("answer = %q %v", text, err)
	}
}

func TestCallNotRunWhenLogFails(t *testing.T) {
	w := newWorld(t, nil)
	k, _ := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(context.Background(), `alter table mcp_calls rename to mcp_calls_gone`); err != nil {
		t.Fatal(err)
	}
	text, isErr, err := call(cs, "list_services", nil)
	if err == nil && (!isErr || strings.Contains(text, "a-web")) {
		t.Fatalf("a call ran though its log could not be written: %q", text)
	}
}

func TestPersonalTokenRefusedOnMCP(t *testing.T) {
	w := newWorld(t, nil)
	out := w.exec(t, w.dev, "token.create", map[string]any{"name": "cli", "scope": "personal"})
	if _, err := w.connect(t, out["token"].(string)); err == nil {
		t.Fatal("a personal token connected to /mcp")
	}
}

func (w *world) refusedRows(t *testing.T, tool string) int {
	t.Helper()
	var n int
	if err := w.pool.QueryRow(context.Background(), `select count(*) from mcp_calls where result = 'refused' and tool = $1 and token_id is not null`, tool).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A refused call is in the call log too: a revoked key, MCP switched off,
// or the rate limit (mid-review I7).
func TestRefusalsLogged(t *testing.T) {
	w := newWorld(t, func(d *mcp.Deps) { d.PerMinute = 2 }) // initialize and list_services
	k, id := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	_, _, _ = call(cs, "list_services", nil)
	_, _, _ = call(cs, "service_status", map[string]any{"service": "a-web"}) // over the limit
	if n := w.refusedRows(t, "service_status"); n != 1 {
		t.Fatalf("rate-limited calls logged = %d, want 1", n)
	}
	w.exec(t, w.dev, "token.revoke", map[string]any{"id": id})
	_, _, _ = call(cs, "uptime", nil)
	if n := w.refusedRows(t, "uptime"); n != 1 {
		t.Fatalf("calls with a revoked key logged = %d, want 1", n)
	}
}

// A session nobody uses is closed (final review Important 2).
func TestIdleSessionClosed(t *testing.T) {
	w := newWorld(t, func(d *mcp.Deps) { d.SessionIdle = 300 * time.Millisecond })
	k, _ := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1500 * time.Millisecond)
	if _, _, err := call(cs, "list_services", nil); err == nil {
		t.Fatal("an idle session still answered")
	}
}

// Starting a session counts against the key's calls a minute, so a loop of
// initialize cannot fill the control server with sessions (Important 2).
func TestInitializeCounted(t *testing.T) {
	w := newWorld(t, func(d *mcp.Deps) { d.PerMinute = 2 })
	k, _ := w.key(t, w.dev, map[string]any{})
	for i := range 2 {
		if _, err := w.connect(t, k); err != nil {
			t.Fatalf("session %d: %v", i+1, err)
		}
	}
	if _, err := w.connect(t, k); err == nil {
		t.Fatal("a third session in a minute was started with a limit of two")
	}
}

// A client looping past the limit writes one refused row a minute, not one
// per call: the limit protects the database too (final review 7).
func TestRateLimitLoggedOncePerMinute(t *testing.T) {
	w := newWorld(t, func(d *mcp.Deps) { d.PerMinute = 2 })
	k, _ := w.key(t, w.dev, map[string]any{})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	for range 6 {
		_, _, _ = call(cs, "list_services", nil)
	}
	if n := w.refusedRows(t, "list_services"); n != 1 {
		t.Fatalf("refused rows for five calls over the limit = %d, want 1", n)
	}
}

// A refused call does not keep the id of what it asked about, so the call
// log cannot name a service the person may not see (final review 6).
func TestRefusedCallKeepsNoTarget(t *testing.T) {
	w := newWorld(t, nil)
	k, _ := w.key(t, w.dev, map[string]any{"allProjects": false, "projectIds": []uuid.UUID{w.projA}})
	cs, err := w.connect(t, k)
	if err != nil {
		t.Fatal(err)
	}
	var bWeb uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select s.id from services s join environments e on e.id = s.environment_id where e.project_id = $1`, w.projB).Scan(&bWeb); err != nil {
		t.Fatal(err)
	}
	if _, isErr, _ := call(cs, "service_status", map[string]any{"service": bWeb.String()}); !isErr {
		t.Fatal("a service in another project was answered")
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from mcp_calls where target_id = $1`, bWeb).Scan(&n)
	if n != 0 {
		t.Fatalf("the refused call kept the other project's service id (%d rows)", n)
	}
}
