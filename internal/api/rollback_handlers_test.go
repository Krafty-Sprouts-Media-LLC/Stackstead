// Tests for what a rollback and the deploy history say over HTTP: a
// rollback whose image is gone answers with the choices, and each history
// entry says where its image came from.
package api_test

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

func TestRollback_MissingImageAnswersWithChoices(t *testing.T) {
	rec := httptest.NewRecorder()
	api.WriteError(rec, &deploys.ImageMissingError{Service: "web", Commit: "aaaaaaa", Server: "main-01", Choices: []string{"copy", "rebuild"}, CopyFrom: []string{"edge-02"}}, nil)
	var out struct {
		Error struct {
			Code     string   `json:"code"`
			Message  string   `json:"message"`
			Choices  []string `json:"choices"`
			CopyFrom []string `json:"copyFrom"`
		} `json:"error"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if rec.Code != 409 || out.Error.Code != "image_missing" || out.Error.Message == "" || len(out.Error.Choices) != 2 || out.Error.CopyFrom[0] != "edge-02" {
		t.Fatalf("answer %d %s", rec.Code, rec.Body.String())
	}
}

func TestServiceDeployments_SaySourceCommitAndLabel(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, envID, svc, _ := e.project(t, owner, ws)
	dep := uuid.Must(uuid.NewV7())
	if _, err := e.deps.Pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, source, commit_sha, label)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'rollback', 'succeeded', 'git', $5, 'Rebuilt 1e77b03 (not the original image)')`,
		dep, ws, envID, svc, "1e77b03aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err != nil {
		t.Fatal(err)
	}
	code, out := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc+"/deployments", nil)
	list, _ := out["deployments"].([]any)
	if code != 200 || len(list) != 1 {
		t.Fatalf("history = %d %v", code, out)
	}
	if d := list[0].(map[string]any); d["source"] != "git" || d["commit"] != "1e77b03aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" || d["label"] != "Rebuilt 1e77b03 (not the original image)" {
		t.Fatalf("entry %v", d)
	}
	_, one := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/deployments/"+dep.String(), nil)
	if one["source"] != "git" || one["label"] == nil {
		t.Fatalf("deployment %v", one)
	}
	// What the pipeline screen's header says: the services, where it runs.
	names, _ := one["services"].([]any)
	if len(names) != 1 || names[0].(map[string]any)["name"] != "web" || one["environmentName"] != "production" || one["serverName"] != "main-01" {
		t.Fatalf("deployment header %v", one)
	}
	// #1794: the deploy it belongs to, as the app's list has it.
	en, _ := one["entry"].(map[string]any)
	if parts, _ := en["parts"].([]any); en["id"] != dep.String() || len(parts) != 1 {
		t.Fatalf("deployment's deploy %v", one["entry"])
	}
}

// The routes the dashboard uses for a service's source, an environment's
// branch and the repositories it can build from.
func TestSourceAPI_SourceBranchAndRepositories(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, envID, svc, _ := e.project(t, owner, ws)
	ctx := context.Background()
	if _, err := e.deps.Pool.Exec(ctx, `insert into github_installations (id, workspace_id, installation_id, account_login, account_type) values ($1, $2, 42, 'harbourpine', 'Organization')`, uuid.Must(uuid.NewV7()), ws); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(ctx, `insert into github_repositories (installation_id, repo_id, full_name, default_branch, private) values (42, 7, 'harbourpine/booking', 'main', true), (42, 8, 'harbourpine/old', 'main', false)`); err != nil {
		t.Fatal(err)
	}
	_, _ = e.deps.Pool.Exec(ctx, `update github_repositories set removed_at = now() where repo_id = 8`)
	base := "/api/v1/workspaces/" + ws

	code, out := e.do(owner, "GET", base+"/github/repositories", nil)
	repos, _ := out["repositories"].([]any)
	if code != 200 || len(repos) != 1 || repos[0].(map[string]any)["fullName"] != "harbourpine/booking" || repos[0].(map[string]any)["repoId"] != float64(7) {
		t.Fatalf("repositories = %d %v", code, out)
	}
	if code, out := e.do(owner, "PUT", base+"/services/"+svc+"/source", map[string]any{"registry": map[string]any{"image": "ghcr.io/org/web", "tag": "v3"}}); code != 200 {
		t.Fatalf("set source = %d %v", code, out)
	}
	code, got := e.do(owner, "GET", base+"/services/"+svc, nil)
	src, _ := got["source"].(map[string]any)
	if code != 200 || src["active"] != "registry" || got["sourceAccessLost"] != false {
		t.Fatalf("service = %d %v", code, got)
	}
	if code, out := e.do(owner, "PUT", base+"/services/"+svc+"/source/active", map[string]any{"to": "git"}); code != 422 {
		t.Fatalf("switching to Git with no repository = %d %v", code, out)
	}
	if code, out := e.do(owner, "PUT", base+"/environments/"+envID+"/branch", map[string]any{"branch": "release/2026"}); code != 200 || out["branch"] != "release/2026" {
		t.Fatalf("branch = %d %v", code, out)
	}
	_, list := e.do(owner, "GET", base+"/projects", nil)
	env := list["projects"].([]any)[0].(map[string]any)["environments"].([]any)[0].(map[string]any)
	if env["gitBranch"] != "release/2026" {
		t.Fatalf("environment %v", env)
	}
}

// Removing a GitHub account marks the services building from its
// repositories, as the dashboard says it does (#178).
func TestGitHub_UnlinkMarksItsServices(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	ctx := context.Background()
	inst := uuid.Must(uuid.NewV7())
	if _, err := e.deps.Pool.Exec(ctx, `insert into github_installations (id, workspace_id, installation_id, account_login, account_type) values ($1, $2, 42, 'harbourpine', 'Organization')`, inst, ws); err != nil {
		t.Fatal(err)
	}
	if _, err := e.deps.Pool.Exec(ctx, `update services set source = '{"active":"git","git":{"installationId":42,"repoId":7,"fullName":"harbourpine/booking"}}' where id = $1`, svc); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + ws
	if code, out := e.do(owner, "DELETE", base+"/github/installations/"+inst.String(), nil); code != 200 {
		t.Fatalf("unlink = %d %v", code, out)
	}
	if _, got := e.do(owner, "GET", base+"/services/"+svc, nil); got["sourceAccessLost"] != true {
		t.Fatalf("after unlinking, the service = %v", got)
	}
}
