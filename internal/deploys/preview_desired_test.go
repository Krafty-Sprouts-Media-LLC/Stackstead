// #1306 step 4b: a preview is sent only to a helper that walls it off, and
// always as a preview (caps, no port, its network marked).
package deploys_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestDesired_PreviewOnlyBehindWalls(t *testing.T) {
	f := setup(t)
	h := newHelper()
	var walls atomic.Bool
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		PreviewWalls: func(uuid.UUID) bool { return walls.Load() }})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	ctx := context.Background()
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy: %s %s", d.Status, d.Reason)
	}
	if _, ok := desiredHas(h.lastDesired(), f.web); !ok {
		t.Fatal("the app is not sent before it is a preview")
	}
	// Its environment becomes a pull request's copy, as 4a makes it.
	if _, err := f.pool.Exec(ctx, `update projects set production_env_id = null where production_env_id = $1`, f.env); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update environments set pull_request = 7 where id = $1`, f.env); err != nil {
		t.Fatal(err)
	}
	server := f.serverID(t)

	// A helper without walls: nothing of the preview.
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	d := h.lastDesired()
	if _, ok := desiredHas(d, f.web); ok || d.Previews {
		t.Fatal("a preview was sent to a helper without walls, or it is told to clear previews")
	}
	for _, n := range d.Networks {
		if n.Name == deploys.NetworkName(f.env) {
			t.Fatal("a preview's network was sent to a helper without walls")
		}
	}

	walls.Store(true)
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	d = h.lastDesired()
	s, ok := desiredHas(d, f.web)
	if !ok {
		t.Fatal("the preview was not sent to a helper with walls")
	}
	if !s.Preview || s.Replicas != 1 || len(s.Ports) != 0 || s.Labels[proto.LabelPreview] != "true" ||
		s.MemoryBytes <= 0 || s.MemoryBytes > proto.PreviewMemoryBytes || s.CPU <= 0 || s.CPU > proto.PreviewCPU {
		t.Fatalf("sent as %+v", s)
	}
	if !d.Previews || !slices.Contains(d.PreviewEnvironments, f.env.String()) {
		t.Fatalf("the state to a walled helper does not list every preview (%v)", d.PreviewEnvironments)
	}
	marked := false
	for _, n := range d.Networks {
		if n.Name == deploys.NetworkName(f.env) {
			marked = n.Labels[proto.LabelPreview] == "true"
		}
	}
	if !marked {
		t.Fatalf("the preview's network is not marked: %+v", d.Networks)
	}
}

func TestAsPreview_CapsWhatAnAdminChanged(t *testing.T) {
	in := proto.DesiredService{Replicas: 3, MemoryBytes: 4 << 30, CPU: 2,
		Ports:  []proto.PublishedPort{{Container: 80, Host: 8080}},
		Labels: map[string]string{"a": "b"}}
	out := deploys.AsPreview(in)
	if !out.Preview || out.Replicas != 1 || out.Ports != nil || out.MemoryBytes != proto.PreviewMemoryBytes || out.CPU != proto.PreviewCPU || out.Labels[proto.LabelPreview] != "true" || out.Labels["a"] != "b" {
		t.Fatalf("AsPreview = %+v", out)
	}
	if _, ok := in.Labels[proto.LabelPreview]; ok {
		t.Fatal("AsPreview changed its input's labels")
	}
	low := deploys.AsPreview(proto.DesiredService{MemoryBytes: 256 << 20, CPU: 0.25})
	if low.MemoryBytes != 256<<20 || low.CPU != 0.25 {
		t.Fatalf("lower limits raised: %+v", low)
	}
}

// Review of #1393: a preview's build never goes to the workspace's
// registry, where the app's own images are.
func TestBuildPush_NeverFromAPreview(t *testing.T) {
	f := setup(t)
	h := newHelper()
	pushed := 0
	capable, old := uuid.New(), uuid.New()
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		PreviewBuilder: func(s uuid.UUID) bool { return s == capable },
		BuildPush: func(context.Context, db.Querier, uuid.UUID, string) (*proto.RegistryPush, error) {
			pushed++
			return &proto.RegistryPush{Image: "registry.example/app:web-v1"}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if p, err := deploys.BuildPushFor(ctx, e, f.ws, f.env, "stackstead/web:v1"); err != nil || p == nil {
		t.Fatalf("an ordinary copy's build: %v %v", p, err)
	}
	if pv, nc, err := deploys.PreviewBuildOf(ctx, e, f.env, capable); err != nil || pv || nc {
		t.Fatalf("an ordinary copy builds as a preview: %v %v %v", pv, nc, err)
	}
	if _, err := f.pool.Exec(ctx, `update projects set production_env_id = null where production_env_id = $1`, f.env); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update environments set pull_request = 7 where id = $1`, f.env); err != nil {
		t.Fatal(err)
	}
	if p, err := deploys.BuildPushFor(ctx, e, f.ws, f.env, "stackstead/web:v2"); err != nil || p != nil || pushed != 1 {
		t.Fatalf("a preview's build is pushed to %v (%v), asked %d times", p, err, pushed)
	}
	// It builds in the preview builder, without the cache when no preview
	// row says it is an inside pull request's.
	if pv, nc, err := deploys.PreviewBuildOf(ctx, e, f.env, capable); err != nil || !pv || !nc {
		t.Fatalf("preview %v, no cache %v, %v", pv, nc, err)
	}
	// Owner's review of #1403, 1: never on a helper without the preview
	// builder, which would build it in the app builder.
	if _, _, err := deploys.PreviewBuildOf(ctx, e, f.env, old); !errors.Is(err, deploys.ErrNoPreviewBuilder) {
		t.Fatalf("a preview built on a helper without the preview builder: %v", err)
	}
	// An ordinary copy builds there as before (checked above on capable).
	var project uuid.UUID
	_ = f.pool.QueryRow(ctx, `select project_id from environments where id = $1`, f.env).Scan(&project)
	if _, err := f.pool.Exec(ctx, `insert into previews (id, workspace_id, project_id, installation_id, repo_id, repo, number, head_sha, state, environment_id, copy_outside)
		values ($1, $2, $3, 1, 1, 'o/r', 7, 'aaaaaaa1', 'making', $4, false)`, uuid.Must(uuid.NewV7()), f.ws, project, f.env); err != nil {
		t.Fatal(err)
	}
	if pv, nc, err := deploys.PreviewBuildOf(ctx, e, f.env, capable); err != nil || !pv || nc {
		t.Fatalf("inside: preview %v, no cache %v, %v", pv, nc, err)
	}
}

// A preview never gets the source's adopted volume (#227): a new one of
// its own when copied, and none if an admin adopts one later.
func TestPreview_NoAdoptedVolume(t *testing.T) {
	anon := strings.Repeat("3f2a9c0d", 8) // Docker's 64 hex characters
	src := services.Defaults()
	src.Volumes = []services.Volume{{Name: anon, Path: "/data", Image: true, Adopted: true}}
	src.ImageFolders = []services.ImageFolder{{Path: "/data", Keep: true, Use: anon, Was: anon, Ask: []services.AskVolume{{}}}}
	st := deploys.PreviewSettings(src)
	if v := st.Volumes[0]; v.Adopted || v.Name != "data-3f2a9c0d3f2a" {
		t.Fatalf("a preview copy's volume: %+v", v)
	}
	if f := st.ImageFolders[0]; f.Use != "" || f.Was != "" || len(f.Ask) != 0 {
		t.Fatalf("image folder still names the source's volumes: %+v", f)
	}
	if err := st.Check(); err != nil {
		t.Fatalf("a preview copy's settings don't pass the deploy's check: %v", err)
	}
	if !src.Volumes[0].Adopted || src.ImageFolders[0].Use != anon {
		t.Fatal("PreviewSettings changed the source's settings")
	}
	ds := deploys.AsPreview(proto.DesiredService{Volumes: []proto.Mount{{Volume: "3f2a9c", Path: "/data", Adopted: true}, {Volume: "ss-vol-x-data", Path: "/x"}}})
	if len(ds.Volumes) != 1 || ds.Volumes[0].Volume != "ss-vol-x-data" {
		t.Fatalf("mounts %+v", ds.Volumes)
	}
}
