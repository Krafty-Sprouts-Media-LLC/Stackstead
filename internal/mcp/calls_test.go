// Tests for the MCP call log: a call is recorded before it runs, with no
// arguments beyond its target and range, and finished with its result.
package mcp_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestRecordKeepsNoArguments(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	svc := uuid.New()
	from, to := time.Now().Add(-time.Hour), time.Now()
	id, err := mcp.Record(ctx, pool, mcp.Entry{WorkspaceID: ws.ID, Client: "claude-code", Tool: "search_logs", TargetKind: "service", TargetID: &svc, From: &from, To: &to})
	if err != nil {
		t.Fatal(err)
	}
	if err := mcp.Finish(ctx, pool, id, mcp.Refused, "this key cannot read logs", 12*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	var cols []string
	rows, _ := pool.Query(ctx, `select column_name from information_schema.columns where table_name = 'mcp_calls'`)
	for rows.Next() {
		var c string
		_ = rows.Scan(&c)
		cols = append(cols, c)
	}
	rows.Close()
	for _, c := range cols {
		if c == "arguments" || c == "input" || c == "answer" || c == "output" || c == "text" {
			t.Fatalf("the call log keeps %s", c)
		}
	}
	var result, reason string
	_ = pool.QueryRow(ctx, `select result, reason from mcp_calls where id = $1`, id).Scan(&result, &reason)
	if result != "refused" || reason != "this key cannot read logs" {
		t.Fatalf("finished = %s %s", result, reason)
	}
}

// Calls are marked with where they came from; MCP unless the server says
// otherwise (Phase 7 assistant, task 2).
func TestCallLogSourceDefaultsToMCP(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	a, err := mcp.Record(ctx, pool, mcp.Entry{WorkspaceID: ws.ID, Tool: "list_services"})
	if err != nil {
		t.Fatal(err)
	}
	b, err := mcp.Record(ctx, pool, mcp.Entry{WorkspaceID: ws.ID, Tool: "list_services", Source: "assistant"})
	if err != nil {
		t.Fatal(err)
	}
	var sa, sb string
	_ = pool.QueryRow(ctx, `select source from mcp_calls where id = $1`, a).Scan(&sa)
	_ = pool.QueryRow(ctx, `select source from mcp_calls where id = $1`, b).Scan(&sb)
	if sa != "mcp" || sb != "assistant" {
		t.Fatalf("sources = %q, %q", sa, sb)
	}
}
