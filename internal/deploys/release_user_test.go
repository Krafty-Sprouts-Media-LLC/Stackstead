// Tests that a first deploy's release step, start and scheduled parts sign in
// to a new managed PostgreSQL as the app's own user, never the owner (#1825):
// the user is made once the new database is healthy, trusted for this deploy
// (no proof can pass before the first switch), and the address is read again
// after that. A make that fails keeps the old way: the owner's address and a
// warning, the deploy going on.
package deploys_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ownerUntilMade is an engine whose DATABASE_URL names the owner until the
// deploy's DBUsers hook has made the app's user and the plan reads with the
// deploy's trust in it, as databases.Automatic does (ownUser). makeErr is
// what the hook returns.
func ownerUntilMade(t *testing.T, f *fixture, makeErr error) (*deploys.Engine, *fakeHelper) {
	t.Helper()
	h := newHelper()
	var mu sync.Mutex
	var madeAt time.Time
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Automatic: func(ctx context.Context, _ db.Querier, _ services.Service) (map[string]variables.Automatic, error) {
			mu.Lock()
			defer mu.Unlock()
			user := "app"
			if since, ok := databases.TrustsMadeSince(ctx); ok && !madeAt.IsZero() && !madeAt.Before(since) {
				user = "shop_web"
			}
			return map[string]variables.Automatic{"DATABASE_URL": {Value: "postgresql://" + user + ":pw@web-db:5432/app", Secret: true}}, nil
		},
		DBUsers: func(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
			mu.Lock()
			defer mu.Unlock()
			if makeErr == nil {
				madeAt = time.Now()
			}
			return makeErr == nil, makeErr
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	return e, h
}

// urlsOf are the DATABASE_URL each job of kind carried for the part named
// name, in order.
func urlsOf(h *fakeHelper, kind proto.JobKind, name string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []string
	for _, j := range h.jobs {
		if j.Kind == kind && j.Service.Name == name {
			out = append(out, j.Service.Env["DATABASE_URL"])
		}
	}
	return out
}

const (
	ownURL   = "postgresql://shop_web:pw@web-db:5432/app"
	ownerURL = "postgresql://app:pw@web-db:5432/app"
)

// addCron adds a scheduled part, linked to the database, to the app's group.
func (f *fixture) addCron(t *testing.T, db, group uuid.UUID) {
	t.Helper()
	cron := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "cron", "image": "ghcr.io/org/web", "tag": "v1", "settings": map[string]any{"schedule": "0 * * * *"}})["id"].(uuid.UUID)
	if _, err := f.pool.Exec(context.Background(), `insert into database_links (database_id, service_id) values ($1, $2)`, db, cron); err != nil {
		t.Fatal(err)
	}
	f.must(t, dev, "service.set_group", map[string]any{"serviceId": cron, "groupId": group})
}

// desiredURL is the DATABASE_URL the last desired state holds for a part.
func desiredURL(h *fakeHelper, name string) string {
	for _, s := range h.lastDesired().Services {
		if s.Name == name {
			return s.Env["DATABASE_URL"]
		}
	}
	return "(not in the desired state)"
}

func TestDeploy_FirstDeployReleaseStepSignsInAsTheAppsOwnUser(t *testing.T) {
	f := setup(t)
	e, h := ownerUntilMade(t, f, nil)
	db := f.addLinkedDB(t, "web-db")
	g := f.group(t, []string{"php", "artisan", "teme:deploy"}, f.web)
	f.addCron(t, db, g)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("status = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if got := urlsOf(h, proto.JobRelease, "web"); !slices.Equal(got, []string{ownURL}) {
		t.Fatalf("the release step signed in with %v, want %s", got, ownURL)
	}
	if got := urlsOf(h, proto.JobStart, "web"); !slices.Equal(got, []string{ownURL}) {
		t.Fatalf("the app started with %v, want %s", got, ownURL)
	}
	if got := desiredURL(h, "cron"); got != ownURL {
		t.Fatalf("the scheduled part holds %s, want %s", got, ownURL)
	}
}

func TestDeploy_AUserThatCannotBeMadeKeepsTheOwnerAndWarns(t *testing.T) {
	f := setup(t)
	e, h := ownerUntilMade(t, f, errors.New("web-db is still starting up"))
	db := f.addLinkedDB(t, "web-db")
	g := f.group(t, []string{"php", "artisan", "teme:deploy"}, f.web)
	f.addCron(t, db, g)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("status = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	if got := urlsOf(h, proto.JobRelease, "web"); !slices.Equal(got, []string{ownerURL}) {
		t.Fatalf("the release step signed in with %v, want the owner's %s as before", got, ownerURL)
	}
	if !strings.Contains(d.Log, "own database user is not made yet") {
		t.Fatalf("no warning in the log: %q", d.Log)
	}
}
