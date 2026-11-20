// Package mcp is Stackstead's MCP server for investigating (Phase 7, first
// cut): AI clients sign in with an MCP key and run read-only queries. This
// file is the call log and the on/off switches; server.go serves the
// endpoint.
package mcp

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Results of a call.
const (
	Answered = "answered"
	Refused  = "refused"
	Failed   = "failed"
)

// KeepCalls is how long the call log is kept.
const KeepCalls = 90 * 24 * time.Hour

// Entry is one call as logged: who, which tool and what it looked at, never
// its other arguments or what came back.
type Entry struct {
	WorkspaceID uuid.UUID
	TokenID     *uuid.UUID
	UserID      *uuid.UUID
	Client      string
	Tool        string
	TargetKind  string // service, server, deployment, address, or ""
	TargetID    *uuid.UUID
	From, To    *time.Time
	// Source is where the call came from: "mcp" (when empty) or "assistant",
	// set by the server, never by a client.
	Source string
}

// Record logs a call before it runs. If this fails the call must not run.
func Record(ctx context.Context, q db.Querier, e Entry) (uuid.UUID, error) {
	id := uuid.Must(uuid.NewV7())
	src := e.Source
	if src == "" {
		src = "mcp"
	}
	_, err := q.Exec(ctx, `insert into mcp_calls (id, workspace_id, token_id, user_id, client, tool, target_kind, target_id, range_from, range_to, source)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`, id, e.WorkspaceID, e.TokenID, e.UserID, e.Client, e.Tool, e.TargetKind, e.TargetID, e.From, e.To, src)
	return id, err
}

// Finish records how a call ended. A call that was not answered drops the
// id of what it asked about: it may name something the caller may not see,
// and the call log would show its name.
func Finish(ctx context.Context, q db.Querier, id uuid.UUID, result, reason string, d time.Duration) error {
	_, err := q.Exec(ctx, `update mcp_calls set result = $2, reason = $3, duration_ms = $4,
		target_id = case when $2 = 'answered' then target_id end where id = $1`, id, result, reason, d.Milliseconds())
	return err
}

// Prune deletes calls older than KeepCalls.
func Prune(ctx context.Context, q db.Querier, now time.Time) error {
	_, err := q.Exec(ctx, `delete from mcp_calls where at < $1`, now.Add(-KeepCalls))
	return err
}

// WorkspaceOn reports whether MCP is on in a workspace.
func WorkspaceOn(ctx context.Context, q db.Querier, wsID uuid.UUID) (bool, error) {
	var on bool
	err := q.QueryRow(ctx, `select mcp_enabled from workspaces where id = $1`, wsID).Scan(&on)
	return on, err
}

// InstallationOn reports whether MCP is on for the installation.
func InstallationOn(ctx context.Context, q db.Querier) (bool, error) {
	var on bool
	err := q.QueryRow(ctx, `select mcp_enabled from instance where id = 1`).Scan(&on)
	return on, err
}

func onWord(on bool) string {
	if on {
		return "on"
	}
	return "off"
}

// RegisterActions adds the switches: an owner or admin turns MCP on or off
// for the workspace; an instance admin for the installation.
func RegisterActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "workspace.set_mcp", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Enabled bool }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update workspaces set mcp_enabled = $2 where id = $1`, c.WorkspaceID, in.Enabled); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"enabled": in.Enabled},
				Activity: activity.Entry{Summary: "Turned MCP " + onWord(in.Enabled) + " for the workspace", TargetKind: "workspace", TargetID: c.WorkspaceID.String()}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "platform.set_mcp", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Enabled bool }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update instance set mcp_enabled = $1 where id = 1`, in.Enabled); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"enabled": in.Enabled},
				Activity: activity.Entry{Summary: "Turned MCP " + onWord(in.Enabled) + " for the installation", TargetKind: "installation"}}, nil
		},
	})
}
