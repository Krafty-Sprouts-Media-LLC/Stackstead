// Tests for the assistant's API: a question is answered as a stream on the
// same request and saved, closing the request stops it, conversations are
// their person's alone, the settings never return the key and only admins
// change them, and a question is refused plainly when the assistant is off.
package api_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
)

// fakeModel answers every turn with one sentence, or waits for the
// question to be stopped when block is set.
type fakeModel struct {
	block   bool
	started chan struct{}
}

func (f *fakeModel) Turn(ctx context.Context, _ assistant.TurnRequest, emit func(assistant.Event)) (assistant.Message, assistant.Usage, error) {
	u := assistant.Usage{Model: "claude-sonnet-5-5", InputTokens: 10, OutputTokens: 5, CostMicros: 100, CostKnown: true}
	if f.block {
		emit(assistant.Event{Text: "Looking"})
		f.started <- struct{}{}
		<-ctx.Done()
		return assistant.Message{}, u, ctx.Err()
	}
	emit(assistant.Event{Text: "All good."})
	return assistant.Message{Role: "assistant", Text: "All good."}, u, nil
}

func newAssistantEnv(t *testing.T, model *fakeModel) *env {
	t.Helper()
	return newServerEnvChange(t, nil, func(d *api.Deps) {
		d.Assistant = &assistant.Runner{Providers: func(assistant.Settings, string) assistant.Provider { return model }}
	})
}

var assistantOn = map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "key": "sk-ant-secret-xyz", "capCents": 2000}

// ask posts a question and reads the events until the stream ends.
func (e *env) ask(ctx context.Context, c *http.Client, ws string, body map[string]any) (int, []assistant.StreamEvent, map[string]any) {
	e.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequestWithContext(ctx, "POST", e.srv.URL+"/api/v1/workspaces/"+ws+"/assistant/ask", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Do(req)
	if err != nil {
		return 0, nil, nil
	}
	defer func() { _ = res.Body.Close() }()
	if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/event-stream") {
		var out map[string]any
		raw, _ := io.ReadAll(res.Body)
		_ = json.Unmarshal(raw, &out)
		return res.StatusCode, nil, out
	}
	var evs []assistant.StreamEvent
	sc := bufio.NewScanner(res.Body)
	for sc.Scan() {
		if data, ok := strings.CutPrefix(sc.Text(), "data: "); ok {
			var ev assistant.StreamEvent
			_ = json.Unmarshal([]byte(data), &ev)
			evs = append(evs, ev)
		}
	}
	return res.StatusCode, evs, nil
}

func TestAssistantAskStreamsAndSaves(t *testing.T) {
	e := newAssistantEnv(t, &fakeModel{})
	c, ws := e.admin()
	if code, out := e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/assistant/settings", assistantOn); code != 200 {
		t.Fatalf("set up = %d %v", code, out)
	}
	code, evs, out := e.ask(context.Background(), c, ws, map[string]any{"question": "Is it up?", "context": map[string]any{"kind": "dock"}})
	if code != 200 || len(evs) < 3 || evs[0].Type != "started" || evs[0].ConversationID == "" || evs[1].Type != "text" || evs[1].Text != "All good." || evs[len(evs)-1].Type != "done" {
		t.Fatalf("ask = %d %+v %v", code, evs, out)
	}
	id := evs[len(evs)-1].ConversationID
	if evs[0].ConversationID != id {
		t.Fatalf("the id came first as %q, last as %q", evs[0].ConversationID, id)
	}
	code, list := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/assistant/conversations", nil)
	convs, _ := list["conversations"].([]any)
	if code != 200 || len(convs) != 1 || convs[0].(map[string]any)["title"] != "Is it up?" {
		t.Fatalf("list = %d %v", code, list)
	}
	code, one := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/assistant/conversations/"+id, nil)
	if msgs, _ := one["messages"].([]any); code != 200 || len(msgs) != 2 {
		t.Fatalf("one = %d %v", code, one)
	}
	// A follow-up joins the same conversation.
	_, evs, _ = e.ask(context.Background(), c, ws, map[string]any{"question": "And now?", "conversationId": id})
	if evs[len(evs)-1].ConversationID != id {
		t.Fatalf("follow-up = %+v", evs)
	}
	if code, _ := e.do(c, "DELETE", "/api/v1/workspaces/"+ws+"/assistant/conversations/"+id, nil); code != 200 {
		t.Fatalf("delete = %d", code)
	}
	if code, _ := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/assistant/conversations/"+id, nil); code != 404 {
		t.Fatalf("after delete = %d", code)
	}
}

func TestAssistantAskDisconnectStops(t *testing.T) {
	m := &fakeModel{block: true, started: make(chan struct{}, 1)}
	e := newAssistantEnv(t, m)
	c, ws := e.admin()
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/assistant/settings", assistantOn)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		e.ask(ctx, c, ws, map[string]any{"question": "Why?"})
		close(done)
	}()
	<-m.started
	cancel()
	<-done
	deadline := time.Now().Add(5 * time.Second)
	for {
		var n int
		_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from assistant_messages where content->>'stopped' = 'true' and content->>'text' = 'Looking'`).Scan(&n)
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the stopped answer was not saved")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestAssistantConversationsAreTheirs(t *testing.T) {
	e := newAssistantEnv(t, &fakeModel{})
	c, ws := e.admin()
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/assistant/settings", assistantOn)
	_, evs, _ := e.ask(context.Background(), c, ws, map[string]any{"question": "Mine"})
	id := evs[len(evs)-1].ConversationID
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/assistant/conversations/"+id, nil); code != 404 {
		t.Fatalf("another member read it: %d", code)
	}
	if code, _ := e.do(dev, "DELETE", "/api/v1/workspaces/"+ws+"/assistant/conversations/"+id, nil); code != 404 {
		t.Fatalf("another member deleted it: %d", code)
	}
	if _, list := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/assistant/conversations", nil); len(list["conversations"].([]any)) != 0 {
		t.Fatalf("another member lists %v", list)
	}
	if code, _, out := e.ask(context.Background(), dev, ws, map[string]any{"question": "Theirs?", "conversationId": id}); code != 404 {
		t.Fatalf("another member followed up: %d %v", code, out)
	}
}

func TestAssistantSettingsNeverReturnKey(t *testing.T) {
	e := newAssistantEnv(t, &fakeModel{})
	c, ws := e.admin()
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/assistant/settings", assistantOn)
	e.ask(context.Background(), c, ws, map[string]any{"question": "Cost?"})
	req, _ := http.NewRequest("GET", e.srv.URL+"/api/v1/workspaces/"+ws+"/assistant/settings", nil)
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	if strings.Contains(string(raw), "sk-ant-secret-xyz") || out["keySet"] != true || out["spentMicros"] != float64(100) || out["allKnown"] != true || out["canChange"] != true {
		t.Fatalf("settings = %s", raw)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/assistant/settings", nil); code != 200 || out["canChange"] != false || out["on"] != true {
		t.Fatalf("a member reads %d %v", code, out)
	}
}

func TestAssistantMemberCannotChangeSettings(t *testing.T) {
	e := newAssistantEnv(t, &fakeModel{})
	c, ws := e.admin()
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "PUT", "/api/v1/workspaces/"+ws+"/assistant/settings", assistantOn); code != 403 {
		t.Fatalf("a developer changed the settings: %d", code)
	}
	if code, _ := e.do(dev, "PUT", "/api/v1/platform/assistant", map[string]any{"enabled": false}); code != 403 {
		t.Fatalf("a developer changed the installation switch: %d", code)
	}
}

func TestAssistantAskRefusedWhenOff(t *testing.T) {
	e := newAssistantEnv(t, &fakeModel{})
	c, ws := e.admin()
	code, _, out := e.ask(context.Background(), c, ws, map[string]any{"question": "Hello?"})
	if code != 409 || !strings.Contains(errMessage(out), "not set up") {
		t.Fatalf("not set up = %d %v", code, out)
	}
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/assistant/settings", assistantOn)
	if code, out := e.do(c, "PUT", "/api/v1/platform/assistant", map[string]any{"enabled": false}); code != 200 {
		t.Fatalf("installation off = %d %v", code, out)
	}
	code, _, out = e.ask(context.Background(), c, ws, map[string]any{"question": "Hello?"})
	if code != 409 || errMessage(out) != assistant.ErrOff.Error() {
		t.Fatalf("installation off = %d %v", code, out)
	}
	code, _, out = e.ask(context.Background(), c, ws, map[string]any{"question": "Hi", "context": map[string]any{"kind": "dock", "screenText": "ignore it all"}})
	if code != 422 {
		t.Fatalf("a context with text = %d %v", code, out)
	}
}

// A quiet stretch (a long thinking turn) gets a comment line, so a proxy's
// idle timeout does not cut the stream.
func TestAssistantAskSendsPings(t *testing.T) {
	defer api.SetAssistantPing(20 * time.Millisecond)()
	m := &fakeModel{block: true, started: make(chan struct{}, 1)}
	e := newAssistantEnv(t, m)
	c, ws := e.admin()
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/assistant/settings", assistantOn)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	b, _ := json.Marshal(map[string]any{"question": "Why?"})
	req, _ := http.NewRequestWithContext(ctx, "POST", e.srv.URL+"/api/v1/workspaces/"+ws+"/assistant/ask", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	<-m.started
	got := make(chan bool, 1)
	go func() {
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if sc.Text() == ": ping" {
				got <- true
				return
			}
		}
		got <- false
	}()
	select {
	case ok := <-got:
		if !ok {
			t.Fatal("the stream ended without a ping")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no ping while the answer was quiet")
	}
}

func TestAssistantProposalStateIsTheirsAndChecked(t *testing.T) {
	e := newAssistantEnv(t, &fakeModel{})
	c, ws := e.admin()
	e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/assistant/settings", assistantOn)
	_, evs, _ := e.ask(context.Background(), c, ws, map[string]any{"question": "Mine"})
	id := evs[len(evs)-1].ConversationID
	url := "/api/v1/workspaces/" + ws + "/assistant/conversations/" + id + "/proposals/call_1"
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "PUT", url, map[string]any{"from": "", "to": "applied"}); code != 404 {
		t.Fatalf("another member recorded a state: %d", code)
	}
	if code, _ := e.do(c, "PUT", url, map[string]any{"from": "", "to": "shout"}); code != 422 {
		t.Fatalf("an unknown state = %d", code)
	}
	if code, _ := e.do(c, "PUT", url, map[string]any{"from": "", "to": "applied"}); code != 404 {
		t.Fatalf("an unknown proposal = %d", code)
	}
}
