// Tests for the providers, against fake servers that replay a recorded
// stream: text and a tool call come through, thinking is kept to pass back,
// the cost is counted, and failures say so plainly. No real key is used.
package assistant_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
)

const anthropicStream = `event: message_start
data: {"type":"message_start","message":{"id":"msg_1","type":"message","role":"assistant","model":"claude-opus-5-5","content":[],"stop_reason":null,"usage":{"input_tokens":100,"output_tokens":1}}}

event: content_block_start
data: {"type":"content_block_start","index":0,"content_block":{"type":"thinking","thinking":"","signature":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":0,"delta":{"type":"signature_delta","signature":"sig-abc"}}

event: content_block_stop
data: {"type":"content_block_stop","index":0}

event: content_block_start
data: {"type":"content_block_start","index":1,"content_block":{"type":"text","text":""}}

event: content_block_delta
data: {"type":"content_block_delta","index":1,"delta":{"type":"text_delta","text":"Looking."}}

event: content_block_stop
data: {"type":"content_block_stop","index":1}

event: content_block_start
data: {"type":"content_block_start","index":2,"content_block":{"type":"tool_use","id":"toolu_1","name":"service_status","input":{}}}

event: content_block_delta
data: {"type":"content_block_delta","index":2,"delta":{"type":"input_json_delta","partial_json":"{\"service\":\"web\"}"}}

event: content_block_stop
data: {"type":"content_block_stop","index":2}

event: message_delta
data: {"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":50}}

event: message_stop
data: {"type":"message_stop"}

`

func fakeServer(t *testing.T, status int, body string, seen *map[string]any) string {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, seen)
			(*seen)["_beta"] = r.Header.Get("anthropic-beta")
		}
		if status != 200 {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `{"type":"error","error":{"type":"x","message":"nope"}}`)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

var tools = []assistant.ToolSpec{{Name: "service_status", Description: "How a service is now.", Schema: json.RawMessage(`{"type":"object","properties":{"service":{"type":"string"}}}`)}}

func turn(p assistant.Provider, model, effort string) (assistant.Message, assistant.Usage, []assistant.Event, error) {
	var evs []assistant.Event
	msg, u, err := p.Turn(context.Background(), assistant.TurnRequest{System: "You are Stackstead's assistant.", Model: model, Effort: effort, Tools: tools,
		Messages: []assistant.Message{{Role: "user", Text: "Why did web restart?"}}}, func(e assistant.Event) { evs = append(evs, e) })
	return msg, u, evs, err
}

func TestAnthropicStreamsTextAndToolCall(t *testing.T) {
	seen := map[string]any{}
	url := fakeServer(t, 200, anthropicStream, &seen)
	msg, u, evs, err := turn(assistant.NewAnthropic("test-key", url), "claude-opus-5-5", "low")
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) == 0 || evs[0].Text != "Looking." || msg.Text != "Looking." {
		t.Fatalf("text events = %+v, message %q", evs, msg.Text)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].Name != "service_status" || string(msg.ToolCalls[0].Input) != `{"service":"web"}` {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if msg.Provider != "anthropic" || !strings.Contains(string(msg.Raw), "sig-abc") || !strings.Contains(string(msg.Raw), "tool_use") {
		t.Fatalf("thinking not kept to pass back: %s", msg.Raw)
	}
	if u.InputTokens != 100 || u.OutputTokens != 50 || !u.CostKnown || u.CostMicros != 100*4+50*20 {
		t.Fatalf("usage = %+v", u)
	}
	if bb, _ := seen["thinking"].(map[string]any)["block_binding"].(map[string]any); bb["prefix_mismatch_behavior"] != "drop_block" ||
		!strings.Contains(seen["_beta"].(string), "thinking-binding-controls-2026-08-01") {
		t.Fatalf("a mismatched thinking block is not dropped: %v", seen)
	}
	if seen["thinking"].(map[string]any)["type"] != "adaptive" || seen["output_config"].(map[string]any)["effort"] != "low" ||
		seen["fallbacks"] != "default" || !strings.Contains(seen["_beta"].(string), "server-side-fallback-2026-07-01") {
		t.Fatalf("request = %v", seen)
	}
}

func TestAnthropicCostFromPriceTable(t *testing.T) {
	url := fakeServer(t, 200, strings.ReplaceAll(anthropicStream, "claude-opus-5-5", "claude-future-9"), nil)
	_, u, _, err := turn(assistant.NewAnthropic("test-key", url), "claude-future-9", "low")
	if err != nil {
		t.Fatal(err)
	}
	if u.CostKnown || u.CostMicros != 0 {
		t.Fatalf("an unknown model's cost = %+v", u)
	}
}

// fallbackStream is a call that Anthropic's fallback answered: the model is
// claude-opus-5 (not in the price table), and usage.iterations lists the
// declined attempt (billed) and the one that answered.
func fallbackStream(model string) string {
	s := strings.ReplaceAll(anthropicStream, "claude-opus-5-5", model)
	return strings.Replace(s, `"usage":{"output_tokens":50}}`, `"usage":{"output_tokens":50,"iterations":[`+
		`{"type":"message","model":"claude-opus-5-5","input_tokens":100,"output_tokens":10},`+
		`{"type":"fallback_message","model":"`+model+`","input_tokens":100,"output_tokens":50}]}}`, 1)
}

func TestAnthropicFallbackCountsEveryAttempt(t *testing.T) {
	url := fakeServer(t, 200, fallbackStream("claude-opus-5"), nil)
	_, u, _, err := turn(assistant.NewAnthropic("test-key", url), "claude-opus-5-5", "low")
	if err != nil {
		t.Fatal(err)
	}
	// Both attempts at the requested model's price: (100+100)*4 + (10+50)*20.
	if !u.CostKnown || u.CostMicros != 200*4+60*20 || u.InputTokens != 200 || u.OutputTokens != 60 || u.Model != "claude-opus-5" {
		t.Fatalf("usage = %+v", u)
	}
}

func TestAnthropicDatedModelIdPriced(t *testing.T) {
	url := fakeServer(t, 200, strings.ReplaceAll(anthropicStream, "claude-opus-5-5", "claude-opus-5-5-20261101"), nil)
	_, u, _, err := turn(assistant.NewAnthropic("test-key", url), "claude-opus-5-5", "low")
	if err != nil || !u.CostKnown || u.CostMicros != 100*4+50*20 {
		t.Fatalf("usage = %+v (%v)", u, err)
	}
}

func TestAnthropicHaikuAsksNoFallback(t *testing.T) {
	seen := map[string]any{}
	url := fakeServer(t, 200, strings.ReplaceAll(anthropicStream, "claude-opus-5-5", "claude-haiku-5-5"), &seen)
	if _, _, _, err := turn(assistant.NewAnthropic("test-key", url), "claude-haiku-5-5", "low"); err != nil {
		t.Fatal(err)
	}
	if _, has := seen["fallbacks"]; has || strings.Contains(seen["_beta"].(string), "server-side-fallback") {
		t.Fatalf("haiku has no fallback: %v", seen)
	}
}

const openRouterStream = `data: {"id":"g1","object":"chat.completion.chunk","created":1,"model":"anthropic/claude-opus-5.5","choices":[{"index":0,"delta":{"role":"assistant","content":"Looking."}}]}

data: {"id":"g1","object":"chat.completion.chunk","created":1,"model":"anthropic/claude-opus-5.5","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"id":"call_1","type":"function","function":{"name":"service_status","arguments":""}}]}}]}

data: {"id":"g1","object":"chat.completion.chunk","created":1,"model":"anthropic/claude-opus-5.5","choices":[{"index":0,"delta":{"tool_calls":[{"index":0,"function":{"arguments":"{\"service\":\"web\"}"}}]},"finish_reason":"tool_calls"}]}

data: {"id":"g1","object":"chat.completion.chunk","created":1,"model":"anthropic/claude-opus-5.5","choices":[],"usage":{"prompt_tokens":100,"completion_tokens":20,"total_tokens":120,"cost":0.0012}}

data: [DONE]

`

func TestOpenRouterStreamsTextAndToolCall(t *testing.T) {
	seen := map[string]any{}
	url := fakeServer(t, 200, openRouterStream, &seen)
	msg, u, evs, err := turn(assistant.NewOpenRouter("test-key", url), "anthropic/claude-opus-5.5", "high")
	if err != nil {
		t.Fatal(err)
	}
	if len(evs) == 0 || evs[0].Text != "Looking." {
		t.Fatalf("events = %+v", evs)
	}
	if msg.Provider != "openrouter" {
		t.Fatalf("provider = %q", msg.Provider)
	}
	if len(msg.ToolCalls) != 1 || msg.ToolCalls[0].ID != "call_1" || string(msg.ToolCalls[0].Input) != `{"service":"web"}` {
		t.Fatalf("tool calls = %+v", msg.ToolCalls)
	}
	if !u.CostKnown || u.CostMicros != 1200 || u.InputTokens != 100 || u.OutputTokens != 20 {
		t.Fatalf("usage = %+v", u)
	}
	if usage, _ := seen["usage"].(map[string]any); usage["include"] != true {
		t.Fatalf("OpenRouter was not asked for the cost: %v", seen)
	}
}

func TestUnreachableDoesNotPromiseNoCharge(t *testing.T) {
	if strings.Contains(assistant.ErrUnreachable.Error(), "charged") {
		t.Fatalf("an earlier call of the question may have been billed: %q", assistant.ErrUnreachable)
	}
}

// A stream cut after text came is billed by OpenRouter; its cost is fetched
// by generation id because the final usage chunk never arrived.
func TestOpenRouterStoppedStreamFetchesCostByGeneration(t *testing.T) {
	defer assistant.SetGenerationRetryDelay(time.Millisecond)()
	tries := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/chat/completions", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = io.WriteString(w, `data: {"id":"gen-77","object":"chat.completion.chunk","created":1,"model":"m","choices":[{"index":0,"delta":{"role":"assistant","content":"Looking."}}]}

`)
		w.(http.Flusher).Flush()
		// The connection drops here, before the usage chunk.
		if hj, ok := w.(http.Hijacker); ok {
			c, _, _ := hj.Hijack()
			_ = c.Close()
		}
	})
	mux.HandleFunc("/generation", func(w http.ResponseWriter, r *http.Request) {
		tries++
		if r.URL.Query().Get("id") != "gen-77" || r.Header.Get("Authorization") != "Bearer test-key" {
			http.Error(w, "bad", 400)
			return
		}
		if tries < 2 { // the cost is not there at once
			http.Error(w, "not yet", 404)
			return
		}
		_, _ = io.WriteString(w, `{"data":{"total_cost":0.0025,"tokens_prompt":90,"tokens_completion":7}}`)
	})
	s := httptest.NewServer(mux)
	defer s.Close()
	_, u, _, _ := turn(assistant.NewOpenRouter("test-key", s.URL), "m", "low")
	if !u.CostKnown || u.CostMicros != 2500 || u.InputTokens != 90 || u.OutputTokens != 7 {
		t.Fatalf("usage of a stopped call = %+v", u)
	}
}

func TestProviderErrorsArePlain(t *testing.T) {
	for _, c := range []struct {
		status int
		want   error
	}{{401, assistant.ErrBadKey}, {429, assistant.ErrRateLimited}} {
		url := fakeServer(t, c.status, "", nil)
		for name, p := range map[string]assistant.Provider{"anthropic": assistant.NewAnthropic("k", url), "openrouter": assistant.NewOpenRouter("k", url)} {
			if _, _, _, err := turn(p, "claude-opus-5-5", "low"); !errors.Is(err, c.want) {
				t.Errorf("%s %d = %v, want %v", name, c.status, err, c.want)
			}
		}
	}
	refused := strings.Replace(anthropicStream, `"stop_reason":"tool_use"`, `"stop_reason":"refusal"`, 1)
	if _, _, _, err := turn(assistant.NewAnthropic("k", fakeServer(t, 200, refused, nil)), "claude-opus-5-5", "low"); !errors.Is(err, assistant.ErrRefused) {
		t.Errorf("refusal = %v", err)
	}
	if _, _, _, err := turn(assistant.NewAnthropic("k", "http://127.0.0.1:1"), "claude-opus-5-5", "low"); !errors.Is(err, assistant.ErrUnreachable) {
		t.Errorf("unreachable = %v", err)
	}
}

// Haiku's price has cents in it; the cost still comes out exact.
func TestHaikuCostWithCents(t *testing.T) {
	url := fakeServer(t, 200, strings.ReplaceAll(anthropicStream, "claude-opus-5-5", "claude-haiku-5-5"), nil)
	_, u, _, err := turn(assistant.NewAnthropic("test-key", url), "claude-haiku-5-5", "low")
	if err != nil {
		t.Fatal(err)
	}
	if !u.CostKnown || u.CostMicros != 35 { // 100 x 0.10 + 50 x 0.50
		t.Fatalf("usage = %+v", u)
	}
}

// A stored answer without the provider's own shape (one that was stopped)
// goes back as the assistant's words, not the person's.
func TestAssistantTextWithoutRawStaysAssistant(t *testing.T) {
	msgs := []assistant.Message{{Role: "user", Text: "q1"}, {Role: "assistant", Text: "partial"}, {Role: "assistant"}, {Role: "user", Text: "q2"}}
	for name, c := range map[string]struct {
		make  func(string) assistant.Provider
		body  string
		first int // index of the first conversation message (OpenAI sends the system message first)
	}{"anthropic": {func(u string) assistant.Provider { return assistant.NewAnthropic("k", u) }, anthropicStream, 0},
		"openrouter": {func(u string) assistant.Provider { return assistant.NewOpenRouter("k", u) }, openRouterStream, 1}} {
		seen := map[string]any{}
		p := c.make(fakeServer(t, 200, c.body, &seen))
		if _, _, err := p.Turn(context.Background(), assistant.TurnRequest{System: "s", Model: "claude-opus-5-5", Messages: msgs}, func(assistant.Event) {}); err != nil {
			t.Fatal(err)
		}
		sent := seen["messages"].([]any)
		if len(sent) != c.first+3 || sent[c.first+1].(map[string]any)["role"] != "assistant" {
			t.Errorf("%s sent %v", name, sent)
		}
	}
}

// A stored history goes back whole without the provider's own shape: after
// a trim, or from the other provider. The page context rides with its
// question, and a note after tool results goes with them.
func TestStoredHistoryRebuiltWithoutRaw(t *testing.T) {
	msgs := []assistant.Message{
		{Role: "user", Text: "q1", Context: "The person is looking at a-web."},
		{Role: "assistant", Text: "Looking.", Provider: "other", Raw: json.RawMessage(`{"role":"assistant","content":"x"}`),
			ToolCalls: []assistant.ToolCall{{ID: "toolu_9", Name: "service_status", Input: json.RawMessage(`{"service":"web"}`)}}},
		{Role: "user", ToolResults: []assistant.ToolResult{{CallID: "toolu_9", Content: "it runs"}}, Text: "Answer now."},
	}
	for name, c := range map[string]struct {
		make  func(string) assistant.Provider
		body  string
		check func(sent []any) bool
	}{
		"anthropic": {func(u string) assistant.Provider { return assistant.NewAnthropic("k", u) }, anthropicStream, func(sent []any) bool {
			b, _ := json.Marshal(sent)
			s := string(b)
			return len(sent) == 3 && sent[1].(map[string]any)["role"] == "assistant" &&
				strings.Contains(s, `"tool_use"`) && strings.Contains(s, "toolu_9") && strings.Contains(s, "a-web") &&
				strings.Contains(s, `"tool_result"`) && strings.Contains(s, "Answer now.") && !strings.Contains(s, `"content":"x"`)
		}},
		"openrouter": {func(u string) assistant.Provider { return assistant.NewOpenRouter("k", u) }, openRouterStream, func(sent []any) bool {
			b, _ := json.Marshal(sent)
			s := string(b)
			return len(sent) == 5 && sent[2].(map[string]any)["role"] == "assistant" && strings.Contains(s, "toolu_9") &&
				sent[3].(map[string]any)["role"] == "tool" && sent[4].(map[string]any)["role"] == "user" &&
				strings.Contains(s, "a-web") && strings.Contains(s, "Answer now.")
		}},
	} {
		seen := map[string]any{}
		p := c.make(fakeServer(t, 200, c.body, &seen))
		if _, _, err := p.Turn(context.Background(), assistant.TurnRequest{System: "s", Model: "claude-opus-5-5", Messages: msgs, Tools: tools}, func(assistant.Event) {}); err != nil {
			t.Fatal(err)
		}
		if sent, _ := seen["messages"].([]any); !c.check(sent) {
			b, _ := json.Marshal(sent)
			t.Errorf("%s sent %s", name, b)
		}
	}
}
