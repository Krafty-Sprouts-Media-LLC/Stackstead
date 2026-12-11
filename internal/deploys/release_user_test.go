// Tests that a first deploy's release step and start sign in to a new
// managed PostgreSQL as the app's own user, never the owner (#1825): the
// users are made once the new database is healthy, and the address the
// release step is given is read again after that; a user that is not ready
// stops the deploy rather than handing out the owner.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ownerUntilMade is an engine whose DATABASE_URL names the owner until the
// deploy's DBUsers hook has made the app's user, as databases.Automatic does
// until a user is made and proved.
func ownerUntilMade(t *testing.T, f *fixture, makeErr error) (*deploys.Engine, *fakeHelper) {
	t.Helper()
	h := newHelper()
	made := false
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Automatic: func(context.Context, db.Querier, services.Service) (map[string]variables.Automatic, error) {
			user := "app"
			if made {
				user = "shop_web"
			}
			return map[string]variables.Automatic{"DATABASE_URL": {Value: "postgresql://" + user + ":pw@web-db:5432/app", Secret: true}}, nil
		},
		DBUsers: func(context.Context, uuid.UUID, uuid.UUID) error {
			if makeErr == nil {
				made = true
			}
			return makeErr
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	return e, h
}

// urlsOf are the DATABASE_URL each job of kind carried for the app (web), in
// order; the database's own jobs are not the app's.
func urlsOf(h *fakeHelper, kind proto.JobKind) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, j := range h.jobs {
		if j.Kind == kind && j.Service.Name == "web" {
			out = append(out, j.Service.Env["DATABASE_URL"])
		}
	}
	return out
}

func TestDeploy_FirstDeployReleaseStepSignsInAsTheAppsOwnUser(t *testing.T) {
	f := setup(t)
	e, h := ownerUntilMade(t, f, nil)
	f.addLinkedDB(t, "web-db")
	f.group(t, []string{"php", "artisan", "teme:deploy"}, f.web)
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("status = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	want := "postgresql://shop_web:pw@web-db:5432/app"
	if got := urlsOf(h, proto.JobRelease); !slices.Equal(got, []string{want}) {
		t.Fatalf("the release step signed in with %v, want %s", got, want)
	}
	if got := urlsOf(h, proto.JobStart); !slices.Contains(got, want) || slices.Contains(got, "postgresql://app:pw@web-db:5432/app") {
		t.Fatalf("the app started with %v, want %s", got, want)
	}
}

func TestDeploy_UserNotReadyStopsTheDeployBeforeTheReleaseStep(t *testing.T) {
	f := setup(t)
	e, h := ownerUntilMade(t, f, &databases.NotReadyError{Words: "web-db is still starting up, so web's own user is not ready."})
	f.addLinkedDB(t, "web-db")
	f.group(t, []string{"php", "artisan", "teme:deploy"}, f.web)
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || !strings.Contains(d.Reason, "still starting up") {
		t.Fatalf("deploy = %s %q", d.Status, d.Reason)
	}
	if got := startedNames(h, proto.JobRelease); len(got) != 0 {
		t.Fatalf("the release step ran with the owner: %v", urlsOf(h, proto.JobRelease))
	}
	if got := startedNames(h, proto.JobStop); !slices.Contains(got, "web-db") {
		t.Fatalf("stopped %v, want the new web-db stopped", got)
	}
}
