package airequests

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
)

// The tools an AI asks with: the same for the assistant and an MCP client.
const (
	ToolList     = "list_changes"
	ToolAsk      = "request_changes"
	ToolGet      = "get_request"
	ToolWithdraw = "withdraw_request"
)

// Tool is one of them, as a model sees it.
type Tool struct {
	Name, Description string
	Schema            json.RawMessage
	Reads             bool // it changes nothing, not even a request
}

// Tools are the four.
func Tools() []Tool {
	return []Tool{
		{Name: ToolList, Reads: true,
			Description: "The changes you may ask a person for. With no names: every one, in a line. With names: what each needs, as a JSON schema. Read the schema of a change before you ask for it.",
			Schema:      json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"names":{"type":"array","items":{"type":"string"},"description":"changes to give the schema of"}}}`)},
		{Name: ToolAsk,
			Description: "Ask a person for one change, or for a plan of several that belong together (at most 20). They see what each changes, from what to what, and approve or decline the whole request. Nothing changes before that. " +
				"Look first, and ask only for what you found is needed.",
			Schema: json.RawMessage(`{"type":"object","additionalProperties":false,"required":["why","changes"],"properties":{` +
				`"why":{"type":"string","description":"one to three plain sentences for the person who decides: what you found, and why this cures it"},` +
				`"changes":{"type":"array","minItems":1,"maxItems":20,"items":{"type":"object","additionalProperties":false,"required":["change","input"],"properties":{` +
				`"change":{"type":"string","description":"a name from list_changes"},"input":{"type":"object","description":"what that change needs, by its schema"}}}}}}`)},
		{Name: ToolGet, Reads: true,
			Description: "What became of a request: waiting, running, done, failed, declined, withdrawn or expired, with the person's reason, and the answer when it asked for one.",
			Schema:      json.RawMessage(`{"type":"object","additionalProperties":false,"required":["id"],"properties":{"id":{"type":"string","format":"uuid"}}}`)},
		{Name: ToolWithdraw,
			Description: "Take back a request of yours that still waits, when it is no longer needed.",
			Schema:      json.RawMessage(`{"type":"object","additionalProperties":false,"required":["id"],"properties":{"id":{"type":"string","format":"uuid"}}}`)},
	}
}

// IsTool says whether name is one of them.
func IsTool(name string) bool {
	return slices.Contains([]string{ToolList, ToolAsk, ToolGet, ToolWithdraw}, name)
}

type changeLine struct {
	Name   string          `json:"name"`
	About  string          `json:"about"`
	Schema json.RawMessage `json:"schema,omitempty"`
}

// RunTool runs one of the tools for c.
func (d *Deps) RunTool(ctx context.Context, c Caller, name string, raw json.RawMessage) (any, error) {
	type byID struct {
		ID uuid.UUID `json:"id"`
	}
	switch name {
	case ToolList:
		in, err := decode[struct {
			Names []string `json:"names"`
		}](raw)
		if err != nil {
			return nil, err
		}
		on, err := Allowed(ctx, d.Pool, c.WorkspaceID)
		if err != nil {
			return nil, err
		}
		out := []changeLine{}
		for _, ch := range Changes() {
			if !on[ch.Name] || (len(in.Names) > 0 && !slices.Contains(in.Names, ch.Name)) {
				continue
			}
			x := changeLine{Name: ch.Name, About: ch.About}
			if len(in.Names) > 0 {
				x.Schema = ch.Schema()
			}
			out = append(out, x)
		}
		if len(in.Names) > 0 && len(out) == 0 {
			return nil, actions.Invalid("There is no change called " + strings.Join(in.Names, " or ") + " you may ask for.")
		}
		return map[string]any{"changes": out}, nil
	case ToolAsk:
		in, err := decode[struct {
			Why     string   `json:"why"`
			Changes []Wanted `json:"changes"`
		}](raw)
		if err != nil {
			return nil, err
		}
		r, err := d.Ask(ctx, c, in.Why, in.Changes)
		if err != nil {
			return nil, err
		}
		return r.status(), nil
	case ToolGet:
		in, err := decode[byID](raw)
		if err != nil {
			return nil, err
		}
		return d.Status(ctx, c, in.ID)
	case ToolWithdraw:
		in, err := decode[byID](raw)
		if err != nil {
			return nil, err
		}
		if err := d.Withdraw(ctx, c, in.ID); err != nil {
			return nil, err
		}
		return map[string]any{"withdrawn": true}, nil
	}
	return nil, actions.ErrUnknownAction
}
