// Tests that a deploy makes an app's own MariaDB or MySQL users before the
// app runs (#96): the step runs once per app, never for a database part,
// before the release step and the app's start; a user that had to take
// another name than the app's address holds stops the deploy with its
// words; any other failure is left to the minute's loop.
package deploys_test

import (
	"context"
	"errors"
	"slices"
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
				DBUsers: func(_ context.Context, ws, app uuid.UUID, deploying []uuid.UUID) (bool, error) {
					mu.Lock()
					defer mu.Unlock()
					if ws != f.ws {
						t.Errorf("workspace %s", ws)
					}
					calls = append(calls, app)
					h.mu.Lock()
					jobsBefore = append([]string(nil), h.steps...)
					h.mu.Unlock()
					return false, c.err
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

// #1463 item 5: on a server whose helper cannot do a MariaDB or MySQL part's
// jobs, a deploy of an app linked to one stops at its checks, saying to
// update the helper; nothing reaches the server. A helper that can, or one
// not connected (its deploy waits for it as any other), is not stopped.
func TestDeployRefusedOnAHelperWithoutMySQL(t *testing.T) {
	for _, c := range []struct {
		name       string
		known, can bool
		refused    bool
	}{
		{name: "an old helper", known: true, refused: true},
		{name: "a helper that can", known: true, can: true},
		{name: "no helper connected", known: false},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			shopdb := uuid.Must(uuid.NewV7())
			if _, err := f.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings)
				values ($1, $2, $3, 'database', 'shopdb', 'mariadb', '12.3', '{"database":{"engine":"mariadb","version":"12.3"}}')`, shopdb, f.ws, f.env); err != nil {
				t.Fatal(err)
			}
			if _, err := f.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, shopdb, f.web); err != nil {
				t.Fatal(err)
			}
			h := newHelper()
			e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
				Checks: []deploys.Check{deploys.MySQLHelperCheck(func(uuid.UUID) (bool, bool) { return c.known, c.can })}})
			if err != nil {
				t.Fatal(err)
			}
			h.eng = e
			e.RegisterActions(f.reg)
			problems, err := e.Check(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &f.web, IncludeStaged: true})
			if err != nil {
				t.Fatal(err)
			}
			var said string
			for _, p := range problems {
				said += p.What + " " + p.Matters + " " + p.ToDo + " | "
			}
			if got := strings.Contains(said, "too old to run shopdb"); got != c.refused {
				t.Fatalf("problems: %s", said)
			}
			if c.refused && (!strings.Contains(said, "Update this server's helper") || !strings.Contains(said, "web would not sign in")) {
				t.Fatalf("the words: %s", said)
			}
		})
	}
}

// The hook is told which services the deploy takes live, so a paused database
// it starts again is not left out of making the app's user (#1872).
func TestDeployTellsTheUsersHookWhatItDeploys(t *testing.T) {
	f := setup(t)
	h := newHelper()
	var got []uuid.UUID
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		DBUsers: func(_ context.Context, _, _ uuid.UUID, deploying []uuid.UUID) (bool, error) {
			got = deploying
			return false, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	db := f.addLinkedDB(t, "web-db")
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("status = %s", d.Status)
	}
	if !slices.Contains(got, f.web) || !slices.Contains(got, db) {
		t.Fatalf("the hook was told %v, want the app %s and its database %s", got, f.web, db)
	}
}
