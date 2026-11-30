// #734: a database's moving tag is pinned to the image it points at when it
// is deployed, so a later deploy, a heal or a new server keeps that image.
package deploys_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestDatabaseImagePinnedAtDeploy(t *testing.T) {
	f := setup(t)
	h := newHelper()
	asked := map[string]int{}
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Digest: func(_ context.Context, _ uuid.UUID, image string) (string, error) {
			asked[image]++
			return "sha256:aa", nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	ctx := context.Background()
	db := oldDatabase(t, f, "vec", "postgres")
	if _, err := f.pool.Exec(ctx, `update services set image = 'pgvector/pgvector', tag = 'pg18', live_image = 'pgvector/pgvector', live_tag = 'pg18' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	admin := dev
	admin.Role = tenancy.RoleAdmin
	out, err := f.call(admin, "database.statements.on", map[string]any{"databaseId": db})
	if err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %+v %v", d, err)
	}
	if des := h.lastDesired(); len(des.Services) != 1 || des.Services[0].Image != "pgvector/pgvector:pg18@sha256:aa" {
		t.Fatalf("desired = %+v", des.Services)
	}
	s, _ := services.Get(ctx, f.pool, admin, f.ws, db)
	if s.LiveTag != "pg18@sha256:aa" || s.Tag != "pg18@sha256:aa" {
		t.Fatalf("tags = %q live %q", s.Tag, s.LiveTag)
	}
	if asked["pgvector/pgvector:pg18"] == 0 {
		t.Fatalf("the registry was not asked: %v", asked)
	}
}

// #1102: a dashboard deploy (everything staged goes) of a database pins its
// tag too, so no "8@sha256:… → 8" change is left waiting afterwards, and
// a part already left in that state keeps its pinned image at the next
// deploy instead of following the moving tag again.
func TestDatabasePinKeptByDashboardDeploy(t *testing.T) {
	f := setup(t)
	h := newHelper()
	digest := "sha256:aa"
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Digest: func(context.Context, uuid.UUID, string) (string, error) { return digest, nil }})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	ctx := context.Background()
	db := oldDatabase(t, f, "redis", "redis")
	if _, err := f.pool.Exec(ctx, `update services set image = 'redis', tag = '8', live_image = 'redis', live_tag = '8' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	deploy := func() {
		t.Helper()
		out, err := f.call(dev, "deploy.start", map[string]any{"serviceId": db})
		if err != nil {
			t.Fatal(err)
		}
		wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID)); err != nil || d.Status != deploys.StatusSucceeded {
			t.Fatalf("deploy = %+v %v", d, err)
		}
	}
	waiting := func() []deploys.StagedChange {
		t.Helper()
		p, err := deploys.Pending(ctx, f.pool, f.box, f.ws, f.env)
		if err != nil {
			t.Fatal(err)
		}
		var out []deploys.StagedChange
		for _, c := range p {
			if c.ServiceID != nil && *c.ServiceID == db {
				out = append(out, c)
			}
		}
		return out
	}

	deploy()
	s, _ := services.Get(ctx, f.pool, dev, f.ws, db)
	if s.LiveTag != "8@sha256:aa" || s.Tag != "8@sha256:aa" {
		t.Fatalf("after a dashboard deploy, tags = %q live %q", s.Tag, s.LiveTag)
	}
	if w := waiting(); len(w) != 0 {
		t.Fatalf("changes waiting nobody made: %+v", w)
	}

	// A part left by an older version with its next tag unpinned.
	if _, err := f.pool.Exec(ctx, `update services set tag = '8' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	if w := waiting(); len(w) != 0 {
		t.Fatalf("an unpinned next tag shows as a change: %+v", w)
	}
	digest = "sha256:bb" // the moving tag has moved on since
	deploy()
	if des := h.lastDesired(); len(des.Services) != 1 || des.Services[0].Image != "redis:8@sha256:aa" {
		t.Fatalf("the deploy followed the moving tag: %+v", des.Services)
	}
	s, _ = services.Get(ctx, f.pool, dev, f.ws, db)
	if s.LiveTag != "8@sha256:aa" || s.Tag != "8@sha256:aa" {
		t.Fatalf("after the second deploy, tags = %q live %q", s.Tag, s.LiveTag)
	}
}
