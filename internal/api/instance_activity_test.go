// The installation's own Activity (#1331): instance admins read the entries
// that belong to no workspace, by kind; nobody else does.
package api_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
)

func TestInstanceActivity_OnlyInstanceAdminsReadItByKind(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	ctx := context.Background()
	for _, x := range []activity.Entry{
		{ActorKind: "system", ActorLabel: "Stackstead", Action: "platform.update.result", Summary: "Stackstead updated itself to 1.10.0"},
		{ActorKind: "person", ActorLabel: "admin", Action: "control.set_address", Summary: "Changed the control server's address"},
		{ActorKind: "person", ActorLabel: "admin", Action: "log.control.read", Summary: "Read the control server's log"},
		{ActorKind: "person", ActorLabel: "admin", Action: "platform.set_mcp", Summary: "Turned MCP on"},
	} {
		if err := activity.Insert(ctx, e.deps.Pool, x); err != nil {
			t.Fatal(err)
		}
	}
	wsID := uuid.MustParse(ws)
	if err := activity.Insert(ctx, e.deps.Pool, activity.Entry{WorkspaceID: &wsID, ActorKind: "person", ActorLabel: "admin",
		Action: "platform.update.result", Summary: "a workspace entry"}); err != nil {
		t.Fatal(err)
	}

	summaries := func(kind string) []string {
		t.Helper()
		path := "/api/v1/admin/activity"
		if kind != "" {
			path += "?kind=" + kind
		}
		code, out := e.do(c, "GET", path, nil)
		if code != 200 {
			t.Fatalf("%s = %d %v", path, code, out)
		}
		var got []string
		for _, it := range out["items"].([]any) {
			got = append(got, it.(map[string]any)["summary"].(string))
		}
		return got
	}
	if got := summaries(""); len(got) < 4 || got[0] != "Turned MCP on" {
		t.Fatalf("everything = %q, want the four installation entries, newest first", got)
	}
	for _, s := range summaries("") {
		if s == "a workspace entry" {
			t.Fatal("a workspace's entry shows in the installation's Activity")
		}
	}
	for kind, want := range map[string]string{
		"updates":  "Stackstead updated itself to 1.10.0",
		"address":  "Changed the control server's address",
		"logs":     "Read the control server's log",
		"settings": "Turned MCP on",
	} {
		// Setting up the installation is a settings entry of its own.
		if got := summaries(kind); len(got) == 0 || got[0] != want || (kind != "settings" && len(got) != 1) {
			t.Fatalf("%s = %q, want %q", kind, got, want)
		}
	}
	if code, _ := e.do(c, "GET", "/api/v1/admin/activity?kind=other", nil); code != 422 {
		t.Fatalf("an unknown kind = %d, want 422", code)
	}

	// A workspace owner who is not an instance admin may not read it.
	owner, _ := e.join(c, ws, "owner2@example.com", "owner")
	if code, _ := e.do(owner, "GET", "/api/v1/admin/activity", nil); code != 403 {
		t.Fatalf("workspace owner = %d, want 403", code)
	}
}
