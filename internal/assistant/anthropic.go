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
		case m.Role == "assistant" && len(m.Raw) > 0:
			var mp anthropic.BetaMessageParam
			if err := json.Unmarshal(m.Raw, &mp); err != nil {
				return Message{}, Usage{}, err
			}
			msgs = append(msgs, mp)
		case m.Role == "assistant":
			// A stored answer that was stopped or cut: its text only.
			if m.Text != "" {
				msgs = append(msgs, anthropic.BetaMessageParam{OfAssistant: &anthropic.BetaAssistantMessageParam{Content: []anthropic.BetaContentBlockParamUnion{anthropic.NewBetaTextBlock(m.Text)}}})
			}
		case len(m.ToolResults) > 0:
			blocks := make([]anthropic.BetaContentBlockParamUnion, 0, len(m.ToolResults))
			for _, r := range m.ToolResults {
				blocks = append(blocks, anthropic.NewBetaToolResultBlock(r.CallID, r.Content, r.IsError))
			}
			msgs = append(msgs, anthropic.NewBetaUserMessage(blocks...))
		default:
			msgs = append(msgs, anthropic.NewBetaUserMessage(anthropic.NewBetaTextBlock(m.Text)))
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
		Model:        anthropic.Model(req.Model),
		MaxTokens:    16000,
		System:       []anthropic.BetaTextBlockParam{{Text: req.System}},
		Messages:     msgs,
		Tools:        tools,
		Thinking:     anthropic.BetaThinkingConfigParamUnion{OfAdaptive: &anthropic.BetaThinkingConfigAdaptiveParam{}},
		OutputConfig: anthropic.BetaOutputConfigParam{Effort: effort},
		Fallbacks:    anthropic.BetaFallbacksParamOfDefault(),
		Betas:        []anthropic.AnthropicBeta{anthropic.AnthropicBetaServerSideFallback2026_07_01},
	}
	stream := p.client.Beta.Messages.NewStreaming(ctx, params)
	var acc anthropic.BetaMessage
	for stream.Next() {
		ev := stream.Current()
		if err := acc.Accumulate(ev); err != nil {
			return Message{}, Usage{}, err
		}
		if d, ok := ev.AsAny().(anthropic.BetaRawContentBlockDeltaEvent); ok {
			if t, ok := d.Delta.AsAny().(anthropic.BetaTextDelta); ok && t.Text != "" {
				emit(Event{Text: t.Text})
			}
		}
	}
	model := string(acc.Model)
	if model == "" {
		model = req.Model
	}
	u := Usage{Model: model, InputTokens: int(acc.Usage.InputTokens), OutputTokens: int(acc.Usage.OutputTokens)}
	u.CostMicros, u.CostKnown = anthropicCost(model, u.InputTokens, u.OutputTokens)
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
	out := Message{Role: "assistant"}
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
