package assistant_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
)

func activityCount(t *testing.T, w *toolWorld) int {
	t.Helper()
	var n int
	if err := w.pool.QueryRow(context.Background(), `select count(*) from activity`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// A proposal writes nothing; it is only handed to the dashboard.
func TestProposeChangeWritesNothing(t *testing.T) {
	w := newToolWorld(t)
	before := activityCount(t, w)
	res, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "memory", "serviceId": w.web, "memoryMb": 1024, "why": "It ran out of memory."})
	if res.IsError || rc.Result != "proposed" || rc.Proposal == nil {
		t.Fatalf("proposal = %+v %+v", res, rc)
	}
	if p := rc.Proposal; p.Kind != "memory" || p.MemoryMB != 1024 || p.ServiceID != w.web || p.Service != "a-web" {
		t.Fatalf("proposal %+v", p)
	}
	if _, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "restart", "serviceId": w.web, "why": "x"}); rc.Proposal == nil {
		t.Fatalf("restart not proposed: %+v", rc)
	}
	if after := activityCount(t, w); after != before {
		t.Fatalf("Activity went from %d to %d: a proposal changed something", before, after)
	}
}

func TestProposeChangeRefusals(t *testing.T) {
	w := newToolWorld(t)
	cases := map[string]struct {
		run func() assistant.Receipt
	}{
		"a part in another app": {func() assistant.Receipt {
			_, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "restart", "serviceId": w.other, "why": "x"})
			return rc
		}},
		"a viewer": {func() assistant.Receipt {
			_, rc := w.run(w.viewer, 0, assistant.ProposeTool, map[string]any{"kind": "restart", "serviceId": w.web, "why": "x"})
			return rc
		}},
		"a size not offered": {func() assistant.Receipt {
			_, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "memory", "serviceId": w.web, "memoryMb": 5000, "why": "x"})
			return rc
		}},
		"another kind of change": {func() assistant.Receipt {
			_, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "delete", "serviceId": w.web, "why": "x"})
			return rc
		}},
		"an unknown field": {func() assistant.Receipt {
			_, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "restart", "serviceId": w.web, "why": "x", "action": "service.delete"})
			return rc
		}},
	}
	for name, c := range cases {
		if rc := c.run(); rc.Proposal != nil || rc.Result != "refused" {
			t.Errorf("%s: %+v", name, rc)
		}
	}
}

func TestOnlyChangersAreOfferedProposals(t *testing.T) {
	w := newToolWorld(t)
	if slices.Contains(toolNames(assistant.ToolsFor(w.reg, w.viewer)), assistant.ProposeTool) {
		t.Fatal("a viewer is offered propose_change")
	}
	if !slices.Contains(toolNames(assistant.ToolsFor(w.reg, w.dev)), assistant.ProposeTool) {
		t.Fatal("a developer is not offered propose_change")
	}
}

func (w *toolWorld) projectOf(t *testing.T, svc uuid.UUID) uuid.UUID {
	t.Helper()
	var p uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select e.project_id from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func (w *toolWorld) runOn(page assistant.PageContext, a actions.Actor, in any) (assistant.ToolResult, assistant.Receipt) {
	raw, _ := json.Marshal(in)
	return assistant.RunTool(context.Background(), assistant.ToolDeps{Pool: w.pool, Registry: w.reg, Page: page}, a, w.ws,
		assistant.ToolCall{ID: "call_9", Name: assistant.ProposeTool, Input: raw})
}

// The card is told by Stackstead which app, environment and memory it is about.
func TestProposalNamesAppEnvironmentAndCurrentMemory(t *testing.T) {
	w := newToolWorld(t)
	if _, err := w.pool.Exec(context.Background(), `update services set live_settings = '{"memoryBytes":536870912}' where id = $1`, w.web); err != nil {
		t.Fatal(err)
	}
	_, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "memory", "serviceId": w.web, "memoryMb": 1024, "why": "x"})
	p := rc.Proposal
	if p == nil || p.Project != "A" || p.Environment != "production" || p.CurrentMB != 512 || p.MemoryMB != 1024 || p.CallID != "call_1" || p.Outside {
		t.Fatalf("proposal %+v", p)
	}
}

func TestProposalOutsideThePagesApp(t *testing.T) {
	w := newToolWorld(t)
	a, b := w.projectOf(t, w.web), w.projectOf(t, w.other)
	in := map[string]any{"kind": "restart", "serviceId": w.web, "why": "x"}
	for name, c := range map[string]struct {
		page assistant.PageContext
		want bool
	}{
		"the page's own app":    {assistant.PageContext{Kind: "dock", ProjectID: &a}, false},
		"another app":           {assistant.PageContext{Kind: "dock", ProjectID: &b}, true},
		"a part of another app": {assistant.PageContext{Kind: "dock", ServiceID: &w.other}, true},
		"no page about any app": {assistant.PageContext{Kind: "dock"}, false},
	} {
		_, rc := w.runOn(c.page, w.dev, in)
		if rc.Proposal == nil || rc.Proposal.Outside != c.want {
			t.Errorf("%s: %+v", name, rc.Proposal)
		}
	}
}

func TestDatabaseMemoryIsNotProposed(t *testing.T) {
	w := newToolWorld(t)
	if _, err := w.pool.Exec(context.Background(), `update services set kind = 'database' where id = $1`, w.web); err != nil {
		t.Fatal(err)
	}
	_, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "memory", "serviceId": w.web, "memoryMb": 1024, "why": "x"})
	if rc.Proposal != nil || rc.Result != "refused" {
		t.Fatalf("a database memory proposal = %+v", rc)
	}
}

func TestRefusedProposalsAreLogged(t *testing.T) {
	w := newToolWorld(t)
	w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "delete", "serviceId": w.web, "why": "x"})
	w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "restart", "serviceId": w.web, "why": "x"})
	var refused, answered int
	if err := w.pool.QueryRow(context.Background(), `select count(*) filter (where result = 'refused'), count(*) filter (where result = 'answered')
		from mcp_calls where tool = $1 and source = 'assistant'`, assistant.ProposeTool).Scan(&refused, &answered); err != nil {
		t.Fatal(err)
	}
	if refused != 1 || answered != 1 {
		t.Fatalf("logged refused %d answered %d", refused, answered)
	}
}

func TestProposalStateIsKeptOnce(t *testing.T) {
	w := newToolWorld(t)
	ctx := context.Background()
	_, rc := w.run(w.dev, 0, assistant.ProposeTool, map[string]any{"kind": "restart", "serviceId": w.web, "why": "x"})
	conv := uuid.Must(uuid.NewV7())
	user := w.dev.UserID
	if _, err := w.pool.Exec(ctx, `insert into assistant_conversations (id, workspace_id, user_id, title) values ($1, $2, $3, 't')`, conv, w.ws, user); err != nil {
		t.Fatal(err)
	}
	m := assistant.Message{Role: "user", ToolResults: []assistant.ToolResult{{CallID: "call_1", Content: "x", Receipt: &rc}}}
	raw, _ := json.Marshal(m)
	if _, err := w.pool.Exec(ctx, `insert into assistant_messages (id, conversation_id, role, content) values ($1, $2, 'tool', $3)`, uuid.Must(uuid.NewV7()), conv, raw); err != nil {
		t.Fatal(err)
	}
	set := func(from, to string) error { return assistant.SetProposalState(ctx, w.pool, conv, "call_1", from, to) }
	if err := set("", assistant.ProposalApplied); err != nil {
		t.Fatal(err)
	}
	if err := set("", assistant.ProposalApplied); !errors.Is(err, assistant.ErrProposalChanged) {
		t.Fatalf("a second apply = %v", err)
	}
	if err := set("", assistant.ProposalDeclined); !errors.Is(err, assistant.ErrProposalChanged) {
		t.Fatalf("declining an applied card = %v", err)
	}
	msgs, err := assistant.LoadMessages(ctx, w.pool, conv)
	if err != nil || msgs[0].ToolResults[0].Receipt.Proposal.State != assistant.ProposalApplied {
		t.Fatalf("stored %v %+v", err, msgs)
	}
	// An applied card is never opened again.
	if err := set(assistant.ProposalApplied, ""); !errors.Is(err, assistant.ErrBadContext) {
		t.Fatalf("reopening an applied card = %v", err)
	}
	if err := set("", assistant.ProposalDeclined); !errors.Is(err, assistant.ErrProposalChanged) {
		t.Fatalf("declining after applying = %v", err)
	}
	if err := set("", "shout"); !errors.Is(err, assistant.ErrBadContext) {
		t.Fatalf("an unknown state = %v", err)
	}
	if err := assistant.SetProposalState(ctx, w.pool, conv, "nope", "", assistant.ProposalApplied); !errors.Is(err, assistant.ErrNoConversation) {
		t.Fatalf("an unknown proposal = %v", err)
	}
}

func TestOnlyChangersAreToldAboutProposals(t *testing.T) {
	w := newToolWorld(t)
	if strings.Contains(assistant.SystemFor(w.viewer), "propose_change") {
		t.Fatal("a viewer's prompt names propose_change")
	}
	if !strings.Contains(assistant.SystemFor(w.dev), "propose_change") {
		t.Fatal("a developer's prompt does not name propose_change")
	}
}
