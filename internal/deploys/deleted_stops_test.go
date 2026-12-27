// #2504: a deleted app, or a deleted part, stops on its server with the
// delete, also when the server could not be told at that moment.
package deploys_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestDeleted_StopsOnItsServer(t *testing.T) {
	for _, c := range []struct {
		name, action string
		away         bool
		in           func(f *fixture, project uuid.UUID) map[string]any
	}{
		{"an app", "project.delete", false, func(f *fixture, p uuid.UUID) map[string]any {
			return map[string]any{"projectId": p, "withParts": true}
		}},
		{"an app, its server away", "project.delete", true, func(f *fixture, p uuid.UUID) map[string]any {
			return map[string]any{"projectId": p, "withParts": true}
		}},
		{"a part", "service.delete", false, func(f *fixture, _ uuid.UUID) map[string]any {
			return map[string]any{"serviceId": f.web}
		}},
		{"a part, its server away", "service.delete", true, func(f *fixture, _ uuid.UUID) map[string]any {
			return map[string]any{"serviceId": f.web}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			h := newHelper()
			e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h})
			if err != nil {
				t.Fatal(err)
			}
			h.eng = e
			e.RegisterActions(f.reg)
			projects.OnServersChanged(f.reg, func(ctx context.Context, server uuid.UUID) { _ = e.PushDesired(ctx, server, nil) })
			if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
				t.Fatalf("deploy: %s %s", d.Status, d.Reason)
			}
			running := h.lastDesired()
			if _, ok := desiredHas(running, f.web); !ok {
				t.Fatal("the part is not sent before it is deleted")
			}
			server := f.serverID(t)
			var project uuid.UUID
			if err := f.pool.QueryRow(ctx, `select project_id from environments where id = $1`, f.env).Scan(&project); err != nil {
				t.Fatal(err)
			}
			if _, err := f.pool.Exec(ctx, `update services set protected = false`); err != nil {
				t.Fatal(err)
			}

			if c.away {
				h.mu.Lock()
				h.desiredErr = errors.New("not connected")
				h.mu.Unlock()
			}
			f.must(t, owner, c.action, c.in(f, project))
			if c.away {
				if got := h.lastDesired(); got.Revision != running.Revision {
					t.Fatalf("sent revision %d to a server that is away", got.Revision)
				}
				// It is back, and says what it still runs.
				h.mu.Lock()
				h.desiredErr = nil
				h.mu.Unlock()
				raw, _ := json.Marshal(proto.Actual{Revision: running.Revision})
				e.HandleMessage(ctx, server, proto.Envelope{V: proto.Version, Type: proto.TypeActual, Body: raw})
				for end := time.Now().Add(5 * time.Second); h.lastDesired().Revision == running.Revision && time.Now().Before(end); {
					time.Sleep(20 * time.Millisecond)
				}
			}
			got := h.lastDesired()
			if got.Revision <= running.Revision {
				t.Fatalf("the server was sent nothing newer than revision %d: it keeps running what was deleted", running.Revision)
			}
			if _, ok := desiredHas(got, f.web); ok {
				t.Error("the deleted part is still sent")
			}
		})
	}
}
