// Tests for the assistant's tools: they are the investigation queries the
// person asking may run, run as that person (a project they may not see is
// not found), their answers come back cleaned and marked untrusted, an
// error never echoes a secret, every call is logged as the assistant's, and
// a long answer is cut.
package assistant_test

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/investigate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const secretValue = "sk_live_SECRET_4417"

// fakeHelper answers log jobs with lines that hold the secret.
type fakeHelper struct{ lines []proto.LogLine }

func (f *fakeHelper) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	return proto.JobResult{ID: j.ID, OK: true, Logs: &proto.LogPage{Lines: f.lines}}, nil
}

type toolWorld struct {
	pool        *pgxpool.Pool
	box         *secrets.Box
	reg         *actions.Registry
	ws          uuid.UUID
	web, other  uuid.UUID // web in project A, other in project B
	dev, viewer actions.Actor
}

var toolOwner = actions.Actor{Kind: actions.ActorPerson, Label: "o@example.com", Role: tenancy.RoleOwner}

func newToolWorld(t *testing.T) *toolWorld {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	store := tenancy.NewStore(pool)
	ws, _ := store.CreateWorkspace(ctx, pool, "W")
	w := &toolWorld{pool: pool, box: box, reg: actions.NewRegistry(pool), ws: ws.ID}
	assistant.RegisterActions(w.reg, box)
	projects.RegisterActions(w.reg)
	services.RegisterActions(w.reg)
	variables.RegisterActions(w.reg, box)
	var lines []proto.LogLine
	for i := range 3 {
		lines = append(lines, proto.LogLine{At: time.Now().Add(-time.Duration(i) * time.Second), Stream: "stdout",
			Text: fmt.Sprintf("request %d with key %s", i, secretValue), Cursor: fmt.Sprintf("c%d", i)})
	}
	investigate.Register(w.reg, investigate.Deps{Pool: pool, Box: box, Jobs: &fakeHelper{lines: lines}, Now: time.Now})
	srv := uuid.Must(uuid.NewV7())
	_, _ = pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, srv, ws.ID)
	must := func(name string, in any) map[string]any {
		raw, _ := json.Marshal(in)
		out, err := w.reg.Execute(ctx, name, actions.Call{Actor: toolOwner, WorkspaceID: w.ws, Input: raw})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m, _ := out.(map[string]any)
		return m
	}
	mk := func(name string) (uuid.UUID, uuid.UUID, uuid.UUID) {
		p := must("project.create", map[string]any{"name": name})["id"].(uuid.UUID)
		e := must("environment.create", map[string]any{"projectId": p, "name": "production", "serverId": srv})["id"].(uuid.UUID)
		s := must("service.create", map[string]any{"environmentId": e, "name": strings.ToLower(name) + "-web", "image": "app"})["id"].(uuid.UUID)
		return p, e, s
	}
	projA, envA, web := mk("A")
	_, _, other := mk("B")
	w.web, w.other = web, other
	must("variable.set", map[string]any{"environmentId": envA, "serviceId": web, "name": "STRIPE_KEY", "value": secretValue, "secret": true})
	person := func(email string, role tenancy.Role) actions.Actor {
		u, _ := store.CreateUser(ctx, pool, email, "x", false)
		_ = store.AddMember(ctx, pool, ws.ID, u.ID, role)
		must("member.set_projects", map[string]any{"userId": u.ID, "projectIds": []uuid.UUID{projA}})
		return actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: email, Role: role}
	}
	w.dev = person("dev@example.com", tenancy.RoleDeveloper)
	w.viewer = person("viewer@example.com", tenancy.RoleViewer)
	return w
}

func (w *toolWorld) run(a actions.Actor, max int, tool string, in any) (assistant.ToolResult, assistant.Receipt) {
	raw, _ := json.Marshal(in)
	return assistant.RunTool(context.Background(), assistant.ToolDeps{Pool: w.pool, Registry: w.reg, MaxAnswer: max}, a, w.ws,
		assistant.ToolCall{ID: "call_1", Name: tool, Input: raw})
}

func toolNames(specs []assistant.ToolSpec) []string {
	var out []string
	for _, s := range specs {
		out = append(out, s.Name)
	}
	return out
}

func TestViewerGetsNoLogTools(t *testing.T) {
	w := newToolWorld(t)
	v := toolNames(assistant.ToolsFor(w.reg, w.viewer, false))
	if slices.Contains(v, "search_logs") || !slices.Contains(v, "list_services") {
		t.Fatalf("a viewer is offered %v", v)
	}
	d := assistant.ToolsFor(w.reg, w.dev, true)
	if slices.Contains(v, "request_changes") || !slices.Contains(toolNames(d), "request_changes") {
		t.Fatal("only one who may ask is offered request_changes")
	}
	if !slices.Contains(toolNames(d), "search_logs") {
		t.Fatalf("a developer is offered %v", toolNames(d))
	}
	for _, s := range d {
		if !json.Valid(s.Schema) || s.Description == "" {
			t.Fatalf("tool %s has schema %s", s.Name, s.Schema)
		}
	}
}

func TestToolRunsAsThePerson(t *testing.T) {
	w := newToolWorld(t)
	res, rc := w.run(w.dev, 0, "service_status", map[string]any{"service": w.other.String()})
	if !res.IsError || res.Content != "Not found among what this person may see." || rc.Result != "refused" {
		t.Fatalf("project B's service as a person limited to A = %+v %+v", res, rc)
	}
	res, rc = w.run(w.dev, 0, "service_status", map[string]any{"service": w.web.String()})
	if res.IsError || res.CallID != "call_1" || rc.Result != "answered" || rc.Tool != "service_status" || rc.TargetKind != "service" {
		t.Fatalf("own service = %+v %+v", res, rc)
	}
}

func TestToolResultIsCleanedAndUntrusted(t *testing.T) {
	w := newToolWorld(t)
	res, _ := w.run(w.dev, 0, "search_logs", map[string]any{"service": w.web.String(), "text": "request"})
	if res.IsError || strings.Contains(res.Content, secretValue) || !strings.Contains(res.Content, "[hidden]") || !strings.Contains(res.Content, "untrusted_text") {
		t.Fatalf("log answer = %.400s", res.Content)
	}
}

func TestToolErrorTextHasNoSecret(t *testing.T) {
	w := newToolWorld(t)
	for _, c := range []struct {
		tool string
		in   any
	}{
		{"service_status", map[string]any{"service": secretValue}},
		{"no_such_tool_" + secretValue, map[string]any{}},
		{"search_logs", map[string]any{"service": w.web.String(), "from": secretValue}},
	} {
		res, rc := w.run(w.dev, 0, c.tool, c.in)
		if !res.IsError || strings.Contains(res.Content, secretValue) || strings.Contains(rc.Reason, secretValue) {
			t.Fatalf("%s: %+v %+v", c.tool, res, rc)
		}
	}
}

func TestToolCallLoggedAsAssistant(t *testing.T) {
	w := newToolWorld(t)
	w.run(w.dev, 0, "list_services", map[string]any{})
	var source, client, result string
	var token *uuid.UUID
	var user uuid.UUID
	err := w.pool.QueryRow(context.Background(), `select source, client, result, token_id, user_id from mcp_calls where tool = 'list_services'`).
		Scan(&source, &client, &result, &token, &user)
	if err != nil || source != "assistant" || client != "Stackstead assistant" || result != "answered" || token != nil || user != w.dev.UserID {
		t.Fatalf("logged %q %q %q %v %v (%v)", source, client, result, token, user, err)
	}
}

func TestAnswerCutAt20KB(t *testing.T) {
	w := newToolWorld(t)
	res, _ := w.run(w.dev, 40, "list_services", map[string]any{})
	if res.IsError || len(res.Content) > 200 || !strings.Contains(res.Content, "(cut") {
		t.Fatalf("answer = %q", res.Content)
	}
	if assistant.DefaultMaxAnswer != 20<<10 {
		t.Fatalf("default cap = %d", assistant.DefaultMaxAnswer)
	}
}
