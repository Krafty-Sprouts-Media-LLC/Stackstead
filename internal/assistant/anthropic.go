package assistant

// Anthropic (Claude), with the official Go SDK: streamed turns with adaptive
// thinking (its blocks passed back unchanged), effort per question, tools
// with eager input streaming, and Anthropic's server-side fallback when the
// model declines.

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

type anthropicProvider struct{ client anthropic.Client }

// NewAnthropic is the Anthropic provider; baseURL is for tests ("" in use).
func NewAnthropic(key, baseURL string) Provider {
	opts := []option.RequestOption{option.WithAPIKey(key), option.WithMaxRetries(1)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	return &anthropicProvider{client: anthropic.NewClient(opts...)}
}

func (p *anthropicProvider) Turn(ctx context.Context, req TurnRequest, emit func(Event)) (Message, Usage, error) {
	msgs := make([]anthropic.BetaMessageParam, 0, len(req.Messages))
	for _, m := range req.Messages {
		switch {
		case m.Role == "assistant" && len(m.Raw) > 0 && m.Provider == Anthropic:
			var mp anthropic.BetaMessageParam
			if err := json.Unmarshal(m.Raw, &mp); err != nil {
				return Message{}, Usage{}, err
			}
			msgs = append(msgs, mp)
		case m.Role == "assistant":
			// Without its own shape (trimmed, stopped, or from the other
			// provider): its text and tool calls, without the thinking.
			var blocks []anthropic.BetaContentBlockParamUnion
			if m.Text != "" {
				blocks = append(blocks, anthropic.NewBetaTextBlock(m.Text))
			}
			for _, c := range m.ToolCalls {
				var in any = map[string]any{}
				_ = json.Unmarshal(c.Input, &in)
				blocks = append(blocks, anthropic.NewBetaToolUseBlock(c.ID, in, c.Name))
			}
			if len(blocks) > 0 {
				msgs = append(msgs, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: blocks}})
			}
		case len(m.ToolResults) > 0:
			blocks := make([]anthropic.BetaContentBlockParamUnion, 0, len(m.ToolResults)+1)
			for _, r := range m.ToolResults {
				blocks = append(blocks, anthropic.NewBetaToolResultBlock(r.CallID, r.Content, r.IsError))
			}
			if m.Text != "" {
				blocks = append(blocks, anthropic.NewBetaTextBlock(m.Text))
			}
			msgs = append(msgs, anthropic.NewBetaUserMessage(blocks...))
		default:
			msgs = append(msgs, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(userText(m))))
		}
	}
	tools := make([]anthropic.BetaToolUnionParam, 0, len(req.Tools))
	for _, t := range req.Tools {
		props, required := schemaParts(t.Schema)
		tools = append(tools, anthropic.BetaToolUnionParam{OfTool: &anthropic.BetaToolParam{
			Name: t.Name, Description: anthropic.String(t.Description),
			InputSchema:         anthropic.BetaToolInputSchemaParam{Properties: props, Required: required},
			EagerInputStreaming: anthropic.Bool(true),
		}})
	}
	effort := anthropic.BetaOutputConfigEffortLow
	if req.Effort == "high" {
		effort = anthropic.BetaOutputConfigEffortHigh
	}
	params := anthropic.BetaMessageNewParams{
		Model:     anthropic.Model(req.Model),
		MaxTokens: 16000,
		System:    []anthropic.BetaTextBlockParam{{Text: req.System}},
		Messages:  msgs,
		Tools:     tools,
		// A replayed thinking block whose conversation changed is dropped,
		// not refused: a safety net, as the runner never edits a history
		// it replays thinking in.
		Thinking: anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{
			BlockBinding: anthropic.BetaThinkingBlockBindingParam{PrefixMismatchBehavior: anthropic.BetaThinkingPrefixMismatchBehaviorDropBlock},
		}},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: effort},
		Betas:        []anthropic.AnthropicBeta{anthropic.AnthropicBetaThinkingBindingControls2026_08_01},
	}
	// Haiku 5.5 has no fallback, so none is asked for.
	if !strings.HasPrefix(req.Model, "claude-haiku") {
		params.Fallbacks = anthropic.BetaFallbacksParamOfDefault()
		params.Betas = append(params.Betas, anthropic.AnthropicBetaServerSideFallback2026_07_01)
	}
	stream := p.client.Beta.Messages.NewStreaming(ctx, params)
	var acc anthropic.BetaMessage
	var streamed int // characters of text streamed so far
	for stream.Next() {
		ev := stream.Current()
		if err := acc.Accumulate(ev); err != nil {
			return Message{}, Usage{}, err
		}
		if d, ok := ev.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
			if t, ok := d.Delta.AsAny().(anthropic.BetaTextDelta); ok && t.Text != "" {
				streamed += len(t.Text)
				emit(Event{Text: t.Text})
			}
		}
	}
	model := string(acc.Model)
	if model == "" {
		model = req.Model
	}
	u := anthropicUsage(&acc, model, req.Model)
	if streamed/4 > u.OutputTokens && stream.Err() != nil {
		// A stopped answer keeps the output count of message_start; the
		// text that came is a floor on what was generated.
		u.OutputTokens = streamed / 4
		u.CostMicros, u.CostKnown = anthropicCost(model, req.Model, u.InputTokens, u.OutputTokens)
	}
	if err := stream.Err(); err != nil {
		var apierr *anthropic.Error
		if errors.As(err, &apierr) {
			return Message{}, u, providerError(apierr.StatusCode, err)
		}
		if ctx.Err() != nil {
			return Message{}, u, ctx.Err()
		}
		return Message{}, u, ErrUnreachable
	}
	if acc.StopReason == anthropic.BetaStopReasonRefusal {
		return Message{}, u, ErrRefused
	}
	out := Message{Role: "assistant", Provider: Anthropic}
	var text strings.Builder
	for _, b := range acc.Content {
		switch v := b.AsAny().(type) {
		case anthropic.BetaTextBlock:
			text.WriteString(v.Text)
		case anthropic.BetaToolUseBlock:
			in, err := json.Marshal(v.Input)
			if err != nil {
				return Message{}, u, err
			}
			out.ToolCalls = append(out.ToolCalls, ToolCall{ID: v.ID, Name: v.Name, Input: in})
		}
	}
	out.Text = text.String()
	raw, err := json.Marshal(acc.ToParam())
	if err != nil {
		return Message{}, u, err
	}
	out.Raw = raw
	return out, u, nil
}

// anthropicUsage adds up every attempt of a call. With a fallback, the
// response's model is the one that answered and its top-level usage covers
// only that attempt; usage.iterations lists all of them, and a declined
// attempt is billed too.
func anthropicUsage(acc *anthropic.BetaMessage, model, requested string) Usage {
	u := Usage{Model: model}
	u.CostKnown = true
	add := func(m string, in, out int64) {
		if m == "" {
			m = model
		}
		u.InputTokens += int(in)
		u.OutputTokens += int(out)
		c, ok := anthropicCost(m, requested, int(in), int(out))
		u.CostMicros += c
		u.CostKnown = u.CostKnown && ok
	}
	counted := false
	for _, it := range acc.Usage.Iterations {
		switch it.Type {
		case "message", "fallback_message":
			add(string(it.Model), it.InputTokens, it.OutputTokens)
			counted = true
		}
	}
	if !counted {
		u.CostKnown = true
		add(model, acc.Usage.InputTokens, acc.Usage.OutputTokens)
	}
	return u
}
