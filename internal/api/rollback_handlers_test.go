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
}
