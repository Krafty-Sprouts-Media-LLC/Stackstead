package assistant

// OpenRouter (any OpenAI-compatible endpoint), with the official openai-go
// SDK: streamed chat completions with tool calls; OpenRouter is asked to
// report each call's cost (usage accounting) and the reasoning effort.

import (
	"context"
	"encoding/json"
	"errors"
	"math"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

// OpenRouterURL is OpenRouter's OpenAI-compatible API.
const OpenRouterURL = "https://openrouter.ai/api/v1"

type openAIProvider struct{ client openai.Client }

// NewOpenRouter is the OpenRouter provider; baseURL is for tests ("" in use).
func NewOpenRouter(key, baseURL string) Provider {
	if baseURL == "" {
		baseURL = OpenRouterURL
	}
	return &openAIProvider{client: openai.NewClient(option.WithAPIKey(key), option.WithBaseURL(baseURL), option.WithMaxRetries(1))}
}

func (p *openAIProvider) Turn(ctx context.Context, req TurnRequest, emit func(Event)) (Message, Usage, error) {
	msgs := []openai.ChatCompletionMessageParamUnion{openai.SystemMessage(req.System)}
	for _, m := range req.Messages {
		switch {
		case m.Role == "assistant" && len(m.Raw) > 0 && m.Provider == OpenRouter:
			var a openai.ChatCompletionAssistantMessageParam
			if err := json.Unmarshal(m.Raw, &a); err != nil {
				return Message{}, Usage{}, err
			}
			msgs = append(msgs, openai.ChatCompletionMessageParamUnion{OfAssistant: &a})
		case m.Role == "assistant":
			// Without its own shape (trimmed, stopped, or from the other
			// provider): its text and tool calls.
			if m.Text == "" && len(m.ToolCalls) == 0 {
				continue
			}
			var a openai.ChatCompletionAssistantMessageParam
			if m.Text != "" {
				a.Content.OfString = openai.String(m.Text)
			}
			for _, c := range m.ToolCalls {
				a.ToolCalls = append(a.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
					ID: c.ID, Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: c.Name, Arguments: string(c.Input)},
				}})
			}
			msgs = append(msgs, openai.ChatCompletionMessageParamUnion{OfAssistant: &a})
		case len(m.ToolResults) > 0:
			for _, r := range m.ToolResults {
				msgs = append(msgs, openai.ToolMessage(r.Content, r.CallID))
			}
			if m.Text != "" {
				msgs = append(msgs, openai.UserMessage(m.Text))
			}
		default:
			msgs = append(msgs, openai.UserMessage(userText(m)))
		}
	}
	tools := make([]openai.ChatCompletionToolUnionParam, 0, len(req.Tools))
	for _, t := range req.Tools {
		var params shared.FunctionParameters
		_ = json.Unmarshal(t.Schema, &params)
		tools = append(tools, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name: t.Name, Description: openai.String(t.Description), Parameters: params,
		}))
	}
	effort := "low"
	if req.Effort == "high" {
		effort = "high"
	}
	stream := p.client.Chat.Completions.NewStreaming(ctx, openai.ChatCompletionNewParams{
		Model: req.Model, Messages: msgs, Tools: tools,
		StreamOptions: openai.ChatCompletionStreamOptionsParam{IncludeUsage: openai.Bool(true)},
	}, option.WithJSONSet("usage", map[string]any{"include": true}), option.WithJSONSet("reasoning", map[string]any{"effort": effort}))
	var acc openai.ChatCompletionAccumulator
	var usageRaw string
	for stream.Next() {
		ch := stream.Current()
		acc.AddChunk(ch)
		if len(ch.Choices) > 0 && ch.Choices[0].Delta.Content != "" {
			emit(Event{Text: ch.Choices[0].Delta.Content})
		}
		if ch.Usage.TotalTokens > 0 {
			usageRaw = ch.RawJSON()
		}
	}
	u := Usage{Model: req.Model}
	if usageRaw != "" {
		var r struct {
			Usage struct {
				PromptTokens     int      `json:"prompt_tokens"`
				CompletionTokens int      `json:"completion_tokens"`
				Cost             *float64 `json:"cost"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(usageRaw), &r) == nil {
			u.InputTokens, u.OutputTokens = r.Usage.PromptTokens, r.Usage.CompletionTokens
			if r.Usage.Cost != nil {
				u.CostMicros, u.CostKnown = int64(math.Round(*r.Usage.Cost*1e6)), true
			}
		}
	}
	if err := stream.Err(); err != nil {
		var apierr *openai.Error
		if errors.As(err, &apierr) {
			return Message{}, u, providerError(apierr.StatusCode, err)
		}
		if ctx.Err() != nil {
			return Message{}, u, ctx.Err()
		}
		return Message{}, u, ErrUnreachable
	}
	if len(acc.Choices) == 0 {
		return Message{}, u, sentence("The AI provider sent an empty answer.")
	}
	m := acc.Choices[0].Message
	out := Message{Role: "assistant", Text: m.Content, Provider: OpenRouter}
	for _, tc := range m.ToolCalls {
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: tc.ID, Name: tc.Function.Name, Input: json.RawMessage(tc.Function.Arguments)})
	}
	raw, err := json.Marshal(m.ToParam().OfAssistant)
	if err != nil {
		return Message{}, u, err
	}
	out.Raw = raw
	return out, u, nil
}
