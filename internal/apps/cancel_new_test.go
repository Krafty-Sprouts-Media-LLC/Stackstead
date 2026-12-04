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

func (w *cworld) cancelNew(project, user uuid.UUID, role tenancy.Role) (map[string]any, error) {
	raw, _ := json.Marshal(map[string]any{"projectId": project})
	out, err := w.reg.Execute(context.Background(), "app.cancel_new", actions.Call{
		Actor:       actions.Actor{Kind: actions.ActorPerson, Label: "Kingsley", Role: role, UserID: user},
		WorkspaceID: w.ws, Input: raw})
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

// dep is a deployment of the app, and the steps of it that ran.
type dep struct {
	status string
	ran    []string
}

func TestCancelNewApp(t *testing.T) {
	for _, c := range []struct {
		name    string
		deps    []dep
		age     string // how long ago it was made
		later   bool   // a part was added since
		other   bool   // another admin asks
		removed bool
	}{
		{name: "nothing ran", removed: true},
		{name: "cancelled while it built", deps: []dep{{"cancelled", []string{"build:app", "checks", "pull"}}}, removed: true},
		{name: "failed, then cancelled", deps: []dep{{"failed", nil}, {"cancelled", nil}}, removed: true},
		{name: "a part started", deps: []dep{{"cancelled", []string{"build:app", "start:app"}}}},
		{name: "a database started", deps: []dep{{"failed", []string{"start:" + uuid.NewString()}}}},
		{name: "the release step ran", deps: []dep{{"cancelled", []string{"release"}}}},
		{name: "a part deployed", deps: []dep{{"succeeded", nil}}},
		{name: "one still running", deps: []dep{{"running", nil}}},
		{name: "one still queued", deps: []dep{{"queued", nil}}},
		{name: "one waiting for a choice", deps: []dep{{"waiting", nil}}},
		{name: "made long ago", age: "2 hours"},
		{name: "a part added since", later: true},
		{name: "another admin", other: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newCWorld(t, reader("happy"))
			ctx := context.Background()
			out, err := w.create(happyInput(w))
			if err != nil {
				t.Fatal(err)
			}
			project, _ := uuid.Parse(fmt.Sprint(out["projectId"]))
			var user uuid.UUID
			if err := w.pool.QueryRow(ctx, `select actor_id from activity where action = 'app.create'`).Scan(&user); err != nil {
				t.Fatal(err)
			}
			var env, svc uuid.UUID
			if err := w.pool.QueryRow(ctx, `select environment_id, id from services limit 1`).Scan(&env, &svc); err != nil {
				t.Fatal(err)
			}
			for _, d := range c.deps {
				id := uuid.New()
				if _, err := w.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status)
					values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', $5)`, id, w.ws, env, svc, d.status); err != nil {
					t.Fatal(err)
				}
				for _, k := range d.ran {
					if _, err := w.pool.Exec(ctx, `insert into deployment_steps (deployment_id, key, state, run_at) values ($1, $2, 'cancelled', now())`, id, k); err != nil {
						t.Fatal(err)
					}
				}
			}
			if c.age != "" {
				if _, err := w.pool.Exec(ctx, `update activity set at = now() - $1::interval`, c.age); err != nil {
					t.Fatal(err)
				}
			}
			if c.later {
				if _, err := w.pool.Exec(ctx, `update services set created_at = now() + interval '1 minute' where id = $1`, svc); err != nil {
					t.Fatal(err)
				}
			}
			if c.other {
				user = uuid.New()
			}
			got, err := w.cancelNew(project, user, tenancy.RoleAdmin)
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
	if _, err := w.cancelNew(project, uuid.New(), tenancy.RoleDeveloper); err == nil {
		t.Fatal("a developer removed an app")
	}
}
