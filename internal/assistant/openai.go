package assistant

// OpenRouter (any OpenAI-compatible endpoint), with the official openai-go
// SDK: streamed chat completions with tool calls; OpenRouter is asked to
// report each call's cost (usage accounting) and the reasoning effort.

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/url"
	"time"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

// OpenRouterURL is OpenRouter's OpenAI-compatible API.
const OpenRouterURL = "https://openrouter.ai/api/v1"

type openAIProvider struct {
	client  openai.Client
	key     string
	baseURL string
}

// NewOpenRouter is the OpenRouter provider; baseURL is for tests ("" in use).
func NewOpenRouter(key, baseURL string) Provider {
	if baseURL == "" {
		baseURL = OpenRouterURL
	}
	return &openAIProvider{key: key, baseURL: baseURL,
		client: openai.NewClient(option.WithAPIKey(key), option.WithBaseURL(baseURL), option.WithMaxRetries(1))}
}

// generationRetryDelay is the wait between looks for a stopped call's cost:
// OpenRouter takes a moment to have it. A variable for tests.
var generationRetryDelay = time.Second

// generationCost asks OpenRouter what a call that was cut off cost, by its
// generation id. OpenRouter bills what was generated even when the stream
// is stopped, but reports the cost only in the last chunk, which never came.
func (p *openAIProvider) generationCost(id string) (in, out int, micros int64, ok bool) {
	if id == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			time.Sleep(generationRetryDelay)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.baseURL+"/generation?id="+url.QueryEscape(id), nil)
		if err != nil {
			return
		}
		req.Header.Set("Authorization", "Bearer "+p.key)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			continue
		}
		var r struct {
			Data struct {
				TotalCost    *float64 `json:"total_cost"`
				TokensPrompt int      `json:"tokens_prompt"`
				TokensCompl  int      `json:"tokens_completion"`
			} `json:"data"`
		}
		err = json.NewDecoder(resp.Body).Decode(&r)
		_ = resp.Body.Close()
		if resp.StatusCode == http.StatusOK && err == nil && r.Data.TotalCost != nil {
			return r.Data.TokensPrompt, r.Data.TokensCompl, int64(math.Round(*r.Data.TotalCost * 1e6)), true
		}
	}
	return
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
	var usageRaw, genID string
	var streamed int // characters of text streamed so far
	for stream.Next() {
		ch := stream.Current()
		acc.AddChunk(ch)
		if genID == "" {
			genID = ch.ID
		}
		if len(ch.Choices) > 0 && ch.Choices[0].Delta.Content != "" {
			streamed += len(ch.Choices[0].Delta.Content)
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
		if !u.CostKnown && streamed > 0 {
			// Cut off after text came: it was billed. Ask for the cost; if it
			// is not there yet, count the text as tokens (cost unknown).
			if in, out, micros, ok := p.generationCost(genID); ok {
				u.InputTokens, u.OutputTokens, u.CostMicros, u.CostKnown = in, out, micros, true
			} else if u.OutputTokens == 0 {
				u.OutputTokens = streamed / 4
			}
		}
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
