// Tests for cancelling an app's first deploy on Add an app (#1005): an app
// that never ran and holds no data goes with it; one that did stays.
package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (w *cworld) cancelNew(project uuid.UUID, role tenancy.Role) (map[string]any, error) {
	raw, _ := json.Marshal(map[string]any{"projectId": project})
	out, err := w.reg.Execute(context.Background(), "app.cancel_new", actions.Call{
		Actor:       actions.Actor{Kind: actions.ActorPerson, Label: "Kingsley", Role: role, UserID: uuid.New()},
		WorkspaceID: w.ws, Input: raw})
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func TestCancelNewApp(t *testing.T) {
	for _, c := range []struct {
		name     string
		statuses []string // the deployments its parts have had
		age      string
		removed  bool
	}{
		{"nothing ran", nil, "", true},
		{"its first deploy cancelled", []string{"cancelled"}, "", true},
		{"failed then cancelled", []string{"failed", "cancelled"}, "", true},
		{"a part deployed", []string{"succeeded", "cancelled"}, "", false},
		{"one still running", []string{"running"}, "", false},
		{"one still queued", []string{"cancelled", "queued"}, "", false},
		{"made long ago", nil, "2 hours", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newCWorld(t, reader("happy"))
			ctx := context.Background()
			out, err := w.create(happyInput(w))
			if err != nil {
				t.Fatal(err)
			}
			project, _ := uuid.Parse(fmt.Sprint(out["projectId"]))
			var env, svc uuid.UUID
			if err := w.pool.QueryRow(ctx, `select environment_id, id from services limit 1`).Scan(&env, &svc); err != nil {
				t.Fatal(err)
			}
			for _, s := range c.statuses {
				if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status)
					values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', $5)`, uuid.New(), w.ws, env, svc, s); err != nil {
					t.Fatal(err)
				}
			}
			if c.age != "" {
				if _, err := w.pool.Exec(ctx, `update projects set created_at = now() - $2::interval where id = $1`, project, c.age); err != nil {
					t.Fatal(err)
				}
			}
			got, err := w.cancelNew(project, tenancy.RoleAdmin)
			if err != nil {
				t.Fatal(err)
			}
			if got["removed"] != c.removed {
				t.Fatalf("removed = %v, want %v", got["removed"], c.removed)
			}
			var n int
			_ = w.pool.QueryRow(ctx, `select count(*) from projects where id = $1`, project).Scan(&n)
			if (n == 0) != c.removed {
				t.Fatalf("projects left %d", n)
			}
			_ = w.pool.QueryRow(ctx, `select count(*) from services`).Scan(&n)
			if (n == 0) != c.removed {
				t.Fatalf("parts left %d", n)
			}
		})
	}
}

// Only those who may add an app may take back the one they just added.
func TestCancelNewAppIsForAdmins(t *testing.T) {
	w := newCWorld(t, reader("happy"))
	out, err := w.create(happyInput(w))
	if err != nil {
		t.Fatal(err)
	}
	project, _ := uuid.Parse(fmt.Sprint(out["projectId"]))
	if _, err := w.cancelNew(project, tenancy.RoleDeveloper); err == nil {
		t.Fatal("a developer removed an app")
	}
}
