// #1399: a copy of an environment never mounts a volume its source adopted
// (#227): on the same server it would write the source's own data.
package deploys_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func TestEnvironmentCopy_OwnVolumeNotTheAdoptedOne(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	h := newHelper()
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	anon := strings.Repeat("3f2a9c0d", 8) // Docker's 64 hex characters
	if _, err := f.pool.Exec(ctx, `update services set settings = settings
		|| jsonb_build_object('volumes', jsonb_build_array(jsonb_build_object('name', $2::text, 'path', '/data', 'image', true, 'adopted', true)))
		|| jsonb_build_object('imageFolders', jsonb_build_array(jsonb_build_object('path', '/data', 'keep', true, 'use', $2::text, 'was', $2::text)))
		where id = $1`, f.web, anon); err != nil {
		t.Fatal(err)
	}
	staging := f.staging(t)
	svcs, err := services.InEnvironment(ctx, f.pool, f.ws, staging)
	if err != nil || len(svcs) != 1 {
		t.Fatalf("copied services %+v (%v)", svcs, err)
	}
	cp := svcs[0]
	if len(cp.Settings.Volumes) != 1 {
		t.Fatalf("copy's volumes %+v", cp.Settings.Volumes)
	}
	v := cp.Settings.Volumes[0]
	if v.Adopted || deploys.PartVolume(staging, v) == anon {
		t.Fatalf("the copy mounts the source's adopted volume: %+v", v)
	}
	if fo := cp.Settings.ImageFolders[0]; fo.Use != "" || fo.Was != "" {
		t.Fatalf("the copy's image folder names the source's volume: %+v", fo)
	}
	if err := cp.Settings.Check(); err != nil {
		t.Fatalf("the copy's settings don't pass the deploy's check: %v", err)
	}
	// Deployed, the copy's desired state names its own volume, never the source's.
	if d := f.deploy(t, e, deploys.Request{ServiceID: &cp.ID, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy: %s %s", d.Status, d.Reason)
	}
	ds, ok := desiredHas(h.lastDesired(), cp.ID)
	if !ok {
		t.Fatal("the copy is not in the desired state")
	}
	for _, m := range ds.Volumes {
		if m.Volume == anon || m.Adopted {
			t.Fatalf("the copy's desired state mounts %+v", m)
		}
	}
	// The source keeps its adopted volume.
	src, err := services.Get(ctx, f.pool, dev, f.ws, f.web)
	if err != nil || !src.Settings.Volumes[0].Adopted || src.Settings.Volumes[0].Name != anon {
		t.Fatalf("source changed: %+v (%v)", src.Settings.Volumes, err)
	}
}
