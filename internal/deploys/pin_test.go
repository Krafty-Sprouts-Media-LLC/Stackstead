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
