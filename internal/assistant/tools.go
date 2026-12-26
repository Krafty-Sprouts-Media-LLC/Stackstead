package assistant

// The assistant's tools (design section 5): the same read-only investigation
// queries the MCP server offers, limited to what the person asking may run,
// run as that person (no key scope: a person sees exactly what they see in
// the dashboard), logged in the MCP call log with source "assistant", and
// cut like MCP answers. Queries clean secrets and mark untrusted text
// themselves, so what reaches the model is what an MCP client would get.

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/airequests"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

// DefaultMaxAnswer is the longest tool answer in bytes, as for MCP.
const DefaultMaxAnswer = mcp.DefaultMaxAnswer

// Client is the name the assistant's calls carry in the call log.
const Client = "Stackstead assistant"

// ToolDeps is what running a tool needs.
type ToolDeps struct {
	Pool      db.Querier
	Registry  *actions.Registry
	MaxAnswer int              // DefaultMaxAnswer when 0
	Now       func() time.Time // time.Now when nil
	Logf      func(string, ...any)
	// Requests lets the assistant ask for changes (#2452); nil: it only looks.
	Requests *airequests.Deps
}

// Receipt is what the person is shown about one tool call: which tool, what
// it looked at, and how it ended.
type Receipt struct {
	Tool       string `json:"tool"`
	TargetKind string `json:"targetKind,omitempty"`
	Target     string `json:"target,omitempty"`
	Result     string `json:"result"`
	Reason     string `json:"reason,omitempty"`
	// RequestID is the request for a change this call made, for the person to
	// approve or decline.
	RequestID *uuid.UUID `json:"requestId,omitempty"`
}

// ToolsFor is the queries actor may run, as tools for the model.
func ToolsFor(reg *actions.Registry, actor actions.Actor, asks bool) []ToolSpec {
	var out []ToolSpec
	for _, q := range reg.Queries() {
		if actions.CanAsk(q, actions.Call{Actor: actor}) != nil {
			continue
		}
		schema, err := jsonschema.ForType(reflect.TypeOf(q.Input), nil)
		if err != nil {
			continue
		}
		raw, err := json.Marshal(schema)
		if err != nil {
			continue
		}
		out = append(out, ToolSpec{Name: q.Name, Description: q.Description, Schema: raw})
	}
	if asks {
		for _, t := range airequests.Tools() {
			out = append(out, ToolSpec{Name: t.Name, Description: t.Description, Schema: t.Schema})
		}
	}
	return out
}

// toolRefusal turns a query's error into what the model is told. No text
// from the error itself is passed on: a decoding error quotes the input.
func toolRefusal(err error) (result, why string) {
	var inv *actions.InvalidError
	switch {
	case errors.Is(err, projects.ErrNotFound):
		return mcp.Refused, "Not found among what this person may see."
	case errors.Is(err, actions.ErrForbidden):
		return mcp.Refused, "This person may not use this tool."
	case errors.Is(err, actions.ErrUnknownAction):
		return mcp.Refused, "There is no tool by that name."
	case errors.Is(err, actions.ErrInvalidInput):
		return mcp.Refused, "The tool's input was not valid. Check the names, and give times as RFC 3339."
	case errors.As(err, &inv):
		return mcp.Refused, inv.Message
	}
	return mcp.Failed, "The tool could not answer this time."
}

// RunTool runs one tool call as actor in workspace ws: logged first (a call
// that cannot be logged does not run), answered or refused, and cut.
func RunTool(ctx context.Context, d ToolDeps, actor actions.Actor, ws uuid.UUID, call ToolCall) (ToolResult, Receipt) {
	now := d.Now
	if now == nil {
		now = time.Now
	}
	raw := call.Input
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	kind, id, from, to := mcp.Target(raw)
	rc := Receipt{Tool: call.Name, TargetKind: kind}
	if id != nil {
		rc.Target = id.String()
	}
	fail := func(result, why string) (ToolResult, Receipt) {
		rc.Result, rc.Reason = result, why
		return ToolResult{CallID: call.ID, Content: why, IsError: true}, rc
	}
	var user *uuid.UUID
	if actor.UserID != uuid.Nil {
		u := actor.UserID
		user = &u
	}
	start := now()
	logID, err := mcp.Record(ctx, d.Pool, mcp.Entry{WorkspaceID: ws, UserID: user, Client: Client, Tool: call.Name,
		TargetKind: kind, TargetID: id, From: from, To: to, Source: "assistant"})
	if err != nil {
		if d.Logf != nil {
			d.Logf("assistant: could not log a tool call, so it did not run: %v", err)
		}
		return fail(mcp.Failed, "The call could not be logged, so it did not run.")
	}
	finish := func(result, why string) {
		_ = mcp.Finish(context.WithoutCancel(ctx), d.Pool, logID, result, why, now().Sub(start))
	}
	c := actions.Call{Actor: actor, WorkspaceID: ws, Input: raw, Client: Client}
	var out any
	if airequests.IsTool(call.Name) {
		// Logged like any call, refused ones too: a refused request may be a sign of injection.
		if d.Requests == nil {
			err = actions.ErrUnknownAction
		} else {
			out, err = d.Requests.RunTool(ctx, airequests.Caller{Call: c, Source: "assistant"}, call.Name, raw)
		}
		if st, ok := out.(airequests.Status); ok && call.Name == airequests.ToolAsk && err == nil {
			rc.RequestID = &st.ID
		}
	} else {
		out, err = d.Registry.Ask(ctx, call.Name, c)
	}
	if err != nil {
		result, why := toolRefusal(err)
		if result == mcp.Failed && d.Logf != nil {
			d.Logf("assistant: tool %s failed: %v", call.Name, err)
		}
		finish(result, why)
		rc.Target = "" // it may name something the person may not see
		return fail(result, why)
	}
	b, err := json.Marshal(out)
	if err != nil {
		finish(mcp.Failed, "the answer could not be written")
		return fail(mcp.Failed, "The answer could not be written.")
	}
	max := d.MaxAnswer
	if max <= 0 {
		max = DefaultMaxAnswer
	}
	finish(mcp.Answered, "")
	rc.Result = mcp.Answered
	return ToolResult{CallID: call.ID, Content: mcp.Cut(string(b), max)}, rc
}
