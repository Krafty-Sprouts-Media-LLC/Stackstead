// Production is a stored fact, not a name (#1306 design, R1): every app has
// one copy marked production, set on its first copy; only an owner moves it;
// the screens and every rule read the mark.
package api_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestProduction_IsAStoredMarkOnlyAnOwnerMoves(t *testing.T) {
	e := newAlertEnv(t) // with notifications, where an app's production is chosen
	owner, ws := e.admin()
	pid, env, _, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	var srv string
	_ = e.deps.Pool.QueryRow(context.Background(), `select server_id::text from environments where id = $1`, env).Scan(&srv)
	code, staging := e.do(owner, "POST", base+"/projects/"+pid+"/environments", map[string]any{"name": "staging", "serverId": srv})
	if code != 200 && code != 201 {
		t.Fatalf("second copy = %d %v", code, staging)
	}
	prod := func() map[string]bool {
		t.Helper()
		_, list := e.do(owner, "GET", base+"/projects", nil)
		var envs []any
		for _, x := range list["projects"].([]any) {
			if x.(map[string]any)["id"] == pid {
				envs, _ = x.(map[string]any)["environments"].([]any)
			}
		}
		out := map[string]bool{}
		for _, x := range envs {
			m := x.(map[string]any)
			v, ok := m["production"].(bool)
			if !ok {
				t.Fatalf("environment without a production field: %v", m)
			}
			out[m["name"].(string)] = v
		}
		return out
	}
	if got := prod(); !got["production"] || got["staging"] {
		t.Fatalf("the first copy is production: %v", got)
	}

	// Only an owner moves it: an admin and a developer are refused.
	for _, role := range []string{"admin", "developer"} {
		c, _ := e.join(owner, ws, role+"@example.com", role)
		if code, out := e.do(c, "PUT", base+"/projects/"+pid+"/notifications", map[string]any{"productionEnvId": staging["id"]}); code != 422 || !strings.Contains(errMessage(out), "Only an owner") {
			t.Fatalf("%s moving production = %d %v, want 422 only an owner", role, code, out)
		}
	}
	if got := prod(); !got["production"] {
		t.Fatalf("production moved after refusals: %v", got)
	}
	// An owner moves it with Move production (#1351): the list of what moves
	// first, then the move carrying the list's hash.
	if code, out := e.do(owner, "PUT", base+"/projects/"+pid+"/notifications", map[string]any{"productionEnvId": staging["id"]}); code != 422 ||
		!strings.Contains(errMessage(out), "Move production") {
		t.Fatalf("owner moving production without the list = %d %v, want 422", code, out)
	}
	sid, _ := staging["id"].(string)
	adm, _ := e.join(owner, ws, "admin2@example.com", "admin")
	if code, _ := e.do(adm, "GET", base+"/projects/"+pid+"/production-move?to="+sid, nil); code != 403 {
		t.Fatalf("an admin reading the move list = %d, want 403", code)
	}
	code, plan := e.do(owner, "GET", base+"/projects/"+pid+"/production-move?to="+sid, nil)
	if code != 200 || plan["hash"] == "" || plan["to"].(map[string]any)["name"] != "staging" {
		t.Fatalf("move list = %d %v", code, plan)
	}
	if code, out := e.do(owner, "POST", base+"/projects/"+pid+"/production-move", map[string]any{"environmentId": sid, "hash": "stale"}); code != 422 ||
		!strings.Contains(errMessage(out), "What would move has changed") {
		t.Fatalf("move with a stale hash = %d %v", code, out)
	}
	if code, out := e.do(owner, "POST", base+"/projects/"+pid+"/production-move", map[string]any{"environmentId": sid, "hash": plan["hash"]}); code != 200 {
		t.Fatalf("owner moving production = %d %v", code, out)
	}
	// Now the copy named "production" is not production; the name means nothing.
	if got := prod(); got["production"] || !got["staging"] {
		t.Fatalf("after the owner moved it: %v", got)
	}
	if !strings.Contains(e.raw(owner, base+"/activity"), "production") {
		t.Fatal("moving production is not in Activity")
	}
}

// A copy made by any path is production when it is the app's first.
func TestProduction_FirstCopyMarkedWhateverItsName(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	pid, env, _, _ := e.project(t, owner, ws)
	ctx := context.Background()
	var marked uuid.UUID
	if err := e.deps.Pool.QueryRow(ctx, `select production_env_id from projects where id = $1`, pid).Scan(&marked); err != nil || marked.String() != env {
		t.Fatalf("production_env_id = %v %v, want %s", marked, err, env)
	}
	// A new app whose first copy is named otherwise, written straight in.
	other := uuid.New()
	if _, err := e.deps.Pool.Exec(ctx, `insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, other, ws); err != nil {
		t.Fatal(err)
	}
	first := uuid.New()
	if _, err := e.deps.Pool.Exec(ctx, `insert into environments (id, workspace_id, project_id, name, server_id)
		select $1, workspace_id, $2, 'live', server_id from environments where id = $3`, first, other, env); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(ctx, `insert into environments (id, workspace_id, project_id, name, server_id)
		select gen_random_uuid(), workspace_id, $1, 'production', server_id from environments where id = $2`, other, env); err != nil {
		t.Fatal(err)
	}
	if err := e.deps.Pool.QueryRow(ctx, `select production_env_id from projects where id = $1`, other).Scan(&marked); err != nil || marked != first {
		t.Fatalf("production of a new app = %v %v, want its first copy %s", marked, err, first)
	}
}

// No rule decides production by a copy's name. The only name left is the
// default name of an app's first copy; addresses follow the mark too (#1351).
func TestProduction_NoRuleReadsTheName(t *testing.T) {
	allowed := map[string]string{
		"internal/apps/create.go":  "the first copy's default name",
		"internal/devseed/seed.go": "sample data",
	}
	byName := regexp.MustCompile(`(?i)(name\)?\s*(=|<>|!=)\s*'production')|((==|!=)\s*"production")|(=\s*"production"\s*$)`)
	// The dashboard too (review of step 1).
	webByName := regexp.MustCompile(`((===|!==|==|!=|\?\?)\s*'production')|('production'\s*(===|!==|==|!=))`)
	root := filepath.Join("..", "..")
	var found []string
	for _, dir := range []string{"internal", "cmd", "web/src"} {
		_ = filepath.WalkDir(filepath.Join(root, dir), func(p string, d os.DirEntry, err error) error {
			web := strings.HasSuffix(p, ".ts") || strings.HasSuffix(p, ".tsx")
			if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") && !web || strings.HasSuffix(p, "_test.go") ||
				strings.Contains(p, ".test.") || strings.Contains(p, "node_modules") {
				return nil
			}
			pattern := byName
			if web {
				pattern = webByName
			}
			rel, _ := filepath.Rel(root, p)
			if _, ok := allowed[filepath.ToSlash(rel)]; ok {
				return nil
			}
			b, _ := os.ReadFile(p)
			for i, line := range strings.Split(string(b), "\n") {
				if pattern.MatchString(line) {
					found = append(found, filepath.ToSlash(rel)+":"+itoa(i+1)+": "+strings.TrimSpace(line))
				}
			}
			return nil
		})
	}
	if len(found) > 0 {
		t.Fatalf("production decided by name:\n%s", strings.Join(found, "\n"))
	}
}

func itoa(n int) string {
	s := ""
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	return s
}
