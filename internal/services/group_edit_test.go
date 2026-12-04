package services_test

// #947: a deploy group's name and image repository are edited in place,
// its release step's part is chosen, and a part that switches to an image
// gives an empty group its repository.

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func groupOf(t *testing.T, f *fixture, id any) services.Group {
	t.Helper()
	g, err := services.GetGroup(context.Background(), f.pool, as(tenancy.RoleDeveloper), f.ws, id.(uuid.UUID))
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestGroups_EditNameAndImageRepository(t *testing.T) {
	f := setup(t)
	dev := as(tenancy.RoleDeveloper)
	g, err := f.exec(dev, "group.create", map[string]any{"environmentId": f.env, "name": "booking", "imageRepo": ""})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "group.create", map[string]any{"environmentId": f.env, "name": "payroll"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "group.update", map[string]any{"groupId": g["id"], "name": "Booking-app", "imageRepo": " ghcr.io/org/booking "}); err != nil {
		t.Fatal(err)
	}
	if x := groupOf(t, f, g["id"]); x.Name != "booking-app" || x.ImageRepo != "ghcr.io/org/booking" {
		t.Fatalf("group = %+v", x)
	}
	// A name another group has is refused; a tag in the repository too.
	if _, err := f.exec(dev, "group.update", map[string]any{"groupId": g["id"], "name": "Payroll"}); err == nil || !strings.Contains(err.Error(), "already has a deploy group called payroll") {
		t.Fatalf("err = %v", err)
	}
	if _, err := f.exec(dev, "group.update", map[string]any{"groupId": g["id"], "imageRepo": "ghcr.io/org/booking:v2"}); err == nil || !strings.Contains(err.Error(), "without a tag") {
		t.Fatalf("err = %v", err)
	}
	// Only what is given changes; a new repository starts watching afresh.
	if _, err := f.exec(dev, "group.set_watch", map[string]any{"groupId": g["id"], "pattern": "latest"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(context.Background(), `update deploy_groups set watch_last = 'sha256:old', watch_checked_at = now() where id = $1`, g["id"]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "group.update", map[string]any{"groupId": g["id"], "imageRepo": "ghcr.io/org/booking-v2"}); err != nil {
		t.Fatal(err)
	}
	if x := groupOf(t, f, g["id"]); x.Name != "booking-app" || x.ImageRepo != "ghcr.io/org/booking-v2" || x.WatchLast != "" || x.WatchChecked != nil {
		t.Fatalf("group = %+v", x)
	}
	// Opus review: a repository saved before the check (with a tag) keeps
	// the group renameable when the panel sends it back unchanged.
	if _, err := f.pool.Exec(context.Background(), `update deploy_groups set image_repo = 'ghcr.io/org/app:latest' where id = $1`, g["id"]); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "group.update", map[string]any{"groupId": g["id"], "name": "booking", "imageRepo": "ghcr.io/org/app:latest"}); err != nil {
		t.Fatalf("rename with the saved repository: %v", err)
	}
	if _, err := f.exec(as(tenancy.RoleViewer), "group.update", map[string]any{"groupId": g["id"], "name": "x"}); err == nil {
		t.Fatal("a viewer edited the group")
	}
}

func TestGroups_ReleaseStepPartIsChosen(t *testing.T) {
	f := setup(t)
	dev := as(tenancy.RoleDeveloper)
	web, _ := f.create(dev, "web", nil)
	worker, _ := f.create(dev, "worker", nil)
	other, _ := f.create(dev, "other", nil)
	g, _ := f.exec(dev, "group.create", map[string]any{"environmentId": f.env, "name": "booking"})
	for _, s := range []map[string]any{web, worker} {
		if _, err := f.exec(dev, "service.set_group", map[string]any{"serviceId": s["id"], "groupId": g["id"]}); err != nil {
			t.Fatal(err)
		}
	}
	_ = other
	if _, err := f.exec(dev, "group.set_release", map[string]any{"groupId": g["id"], "command": []string{"npm", "run", "migrate"}, "part": "worker"}); err != nil {
		t.Fatal(err)
	}
	if x := groupOf(t, f, g["id"]); x.ReleasePart != "worker" {
		t.Fatalf("release part = %q", x.ReleasePart)
	}
	// Saving the step alone keeps the part.
	if _, err := f.exec(dev, "group.set_release", map[string]any{"groupId": g["id"], "command": []string{"npm", "run", "migrate:latest"}}); err != nil {
		t.Fatal(err)
	}
	if x := groupOf(t, f, g["id"]); x.ReleasePart != "worker" {
		t.Fatalf("release part = %q", x.ReleasePart)
	}
	if _, err := f.exec(dev, "group.set_release", map[string]any{"groupId": g["id"], "command": []string{"npm", "run", "migrate"}, "part": "other"}); err == nil || !strings.Contains(err.Error(), "other is not in the deploy group booking") {
		t.Fatalf("err = %v", err)
	}
	if _, err := f.exec(dev, "group.set_release", map[string]any{"groupId": g["id"], "command": []string{"npm", "run", "migrate"}, "part": ""}); err != nil {
		t.Fatal(err)
	}
	if x := groupOf(t, f, g["id"]); x.ReleasePart != "" {
		t.Fatalf("release part = %q", x.ReleasePart)
	}
}
