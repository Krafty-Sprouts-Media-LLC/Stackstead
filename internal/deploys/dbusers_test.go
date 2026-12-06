// Tests that a deploy makes an app's own MariaDB or MySQL users before the
// app runs (#96): the step runs once per app, never for a database part,
// before the release step and the app's start; a user that had to take
// another name than the app's address holds stops the deploy with its
// words; any other failure is left to the minute's loop.
package deploys_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestDeployMakesTheAppsMySQLUsersFirst(t *testing.T) {
	for _, c := range []struct {
		name    string
		err     error
		release []string
		fails   bool
	}{
		{name: "made, before the release step", release: []string{"migrate"}},
		{name: "made, before the start"},
		{name: "renamed: deploy again", err: &databases.NamedAgainError{Words: "shopdb already had a user named web. Deploy again so the app's address names it."}, fails: true},
		{name: "the database is not running: left to the loop", err: errors.New("the database is not running")},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t)
			h := newHelper()
			var mu sync.Mutex
			var calls []uuid.UUID
			var jobsBefore []string
			e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
				DBUsers: func(_ context.Context, ws, app uuid.UUID) error {
					mu.Lock()
					defer mu.Unlock()
					if ws != f.ws {
						t.Errorf("workspace %s", ws)
					}
					calls = append(calls, app)
					h.mu.Lock()
					jobsBefore = append([]string(nil), h.steps...)
					h.mu.Unlock()
					return c.err
				}})
			if err != nil {
				t.Fatal(err)
			}
			h.eng = e
			e.RegisterActions(f.reg)
			g := f.group(t, c.release, f.web)
			d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
			if len(calls) != 1 || calls[0] != f.web {
				t.Fatalf("users made for %v, want once for the app", calls)
			}
			for _, s := range jobsBefore {
				if s == string(proto.JobStart) || s == string(proto.JobRelease) {
					t.Fatalf("the users were made after %s: %v", s, jobsBefore)
				}
			}
			switch {
			case c.fails && (d.Status != deploys.StatusFailed || !strings.Contains(d.Reason, "Deploy again")):
				t.Fatalf("deploy = %s %q", d.Status, d.Reason)
			case c.fails && strings.Contains(strings.Join(h.steps, " "), string(proto.JobStart)):
				t.Fatalf("the app started under an address that names no user: %v", h.steps)
			case !c.fails && d.Status != deploys.StatusSucceeded:
				t.Fatalf("deploy = %s %q", d.Status, d.Reason)
			}
		})
	}
}
