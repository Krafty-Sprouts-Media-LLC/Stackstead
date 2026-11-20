package assistant

// The provider interface: one streamed model turn, given the system prompt,
// the conversation and the tools. Anthropic and OpenRouter (any
// OpenAI-compatible endpoint) implement it; nothing else in the assistant
// knows which one it talks to.

import (
	"context"
	"encoding/json"
	"errors"
)

// Message is one entry of a conversation as the providers see it.
type Message struct {
	Role        string       `json:"role"` // user or assistant
	Text        string       `json:"text,omitempty"`
	ToolCalls   []ToolCall   `json:"toolCalls,omitempty"`
	ToolResults []ToolResult `json:"toolResults,omitempty"`
	// Raw is an assistant message in the provider's own shape (thinking
	// blocks included), passed back unchanged on the next turn.
	Raw json.RawMessage `json:"raw,omitempty"`
	// Provider names whose shape Raw is in; Raw is only replayed to it.
	Provider string `json:"provider,omitempty"`
	// Context is what the page was about when the person asked (a user
	// message only), written by Stackstead; it goes before the question.
	Context string `json:"context,omitempty"`
	// Stopped and Error say how a stored answer ended, for the dock.
	Stopped bool   `json:"stopped,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ToolSpec is a tool offered to the model.
type ToolSpec struct {
	Name, Description string
	Schema            json.RawMessage // JSON Schema of the input
}

// ToolCall is the model asking for a tool.
type ToolCall struct {
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// ToolResult is a tool's answer, sent back to the model.
type ToolResult struct {
	CallID  string `json:"callId"`
	Content string `json:"content"`
	IsError bool   `json:"isError,omitempty"`
	// Receipt is what the person was shown about the call; providers do
	// not send it. Old results are trimmed to it (TrimHistory).
	Receipt *Receipt `json:"receipt,omitempty"`
}

// Event is part of a turn as it streams: text the model is writing.
type Event struct {
	Text string
}

// Usage is what a turn cost. CostKnown is false when the model's price is
// not known; CostMicros then holds only what is known (nothing).
type Usage struct {
	Model                     string
	InputTokens, OutputTokens int
	CostMicros                int64 // millionths of a US dollar
	CostKnown                 bool
}

// TurnRequest is one model turn.
type TurnRequest struct {
	System   string
	Messages []Message
	Tools    []ToolSpec
	Model    string
	Effort   string // low or high
}

// Provider streams one model turn: text deltas go to emit as they come; the
// finished assistant message and the turn's usage come back. On an error
// after the model ran, Usage still holds what was spent.
type Provider interface {
	Turn(ctx context.Context, req TurnRequest, emit func(Event)) (Message, Usage, error)
}

// sentence is an error that is a whole sentence for the screen.
type sentence string

func (s sentence) Error() string { return string(s) }

// Provider failures, each said plainly.
var (
	ErrBadKey      error = sentence("The AI provider refused the key. An admin can paste a new one in Settings, AI assistant.")
	ErrRateLimited error = sentence("The AI provider is busy or the key has reached its rate limit. Try again in a moment.")
	ErrRefused     error = sentence("The model declined to answer this.")
	ErrUnreachable error = sentence("Could not reach the AI provider. Nothing was charged for this question. Try again in a moment.")
)

// providerError maps an HTTP status from a provider to a plain error.
func providerError(status int, err error) error {
	switch status {
	case 401, 403:
		return ErrBadKey
	case 429:
		return ErrRateLimited
	case 0:
		return ErrUnreachable
	}
	return errors.Join(sentence("The AI provider answered with an error."), err)
}

// schemaParts reads a JSON Schema's properties and required list.
func schemaParts(schema json.RawMessage) (map[string]any, []string) {
	var s struct {
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	_ = json.Unmarshal(schema, &s)
	if s.Properties == nil {
		s.Properties = map[string]any{}
	}
	return s.Properties, s.Required
}

// NewProvider is the provider a workspace's settings name, with its key.
func NewProvider(s Settings, key string) Provider {
	if s.Provider == OpenRouter {
		return NewOpenRouter(key, "")
	}
	return NewAnthropic(key, "")
}

// userText is a question with what the page was about before it.
func userText(m Message) string {
	if m.Context == "" {
		return m.Text
	}
	return m.Context + "\n\n" + m.Text
}
