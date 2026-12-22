// Tests for the images a deploy keeps and rolls back to: each service's
// live image and, built from Git, the one before (#2056), a rollback that runs the recorded
// image whichever source the service uses now, and a missing image that
// offers a copy or a rebuild, never a silent one.
package deploys_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// wentLive records a deployment of web that went live ago, running image
// (built from Git when digest is set).
func (g *gitFixture) wentLive(t *testing.T, env uuid.UUID, image, digest string, ago time.Duration) {
	t.Helper()
	repo, tag, _ := strings.Cut(image, ":")
	snap, _ := json.Marshal(map[string]any{g.web.String(): map[string]any{"image": repo, "tag": tag, "settings": map[string]any{"port": 3000}}})
	var digests []byte
	source := services.SourceRegistry
	if digest != "" {
		source = services.SourceGit
		digests, _ = json.Marshal(map[string]any{g.web.String(): map[string]any{"image": image, "digest": digest, "commit": commit('e'), "repo": "harbourpine/booking", "installationId": 42}})
	}
	if _, err := g.pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, source, snapshot, image_digests, created_at, finished_at)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'succeeded', $5, $6, $7, now() - $8::interval, now() - $8::interval)`,
		uuid.Must(uuid.NewV7()), g.ws, env, g.web, source, snap, digests, fmt.Sprintf("%d seconds", int(ago.Seconds()))); err != nil {
		t.Fatal(err)
	}
}

func (g *gitFixture) activity(t *testing.T) []string {
	t.Helper()
	rows, err := g.pool.Query(context.Background(), `select summary from activity order by at desc`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

// #2056: a server keeps, of each service, the image that went live last and,
// built from Git, the one before; an older registry image is downloaded
// again by a rollback, not kept.
func TestKeep_LiveAndOneBeforeFromGit(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	server := g.serverID(t)
	// Seven images built from Git went live, the first ten days ago; the
	// newest went live twice (a redeploy of the same image).
	for i := range 7 {
		g.wentLive(t, g.env, fmt.Sprintf("stackstead/web:production-b%d", i), fmt.Sprintf("sha256:%d", i), time.Duration(240-i)*time.Hour)
	}
	g.wentLive(t, g.env, "stackstead/web:production-b6", "sha256:6", 200*time.Hour)
	if err := g.e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	keep := g.h.lastDesired().KeepImages
	for _, img := range []string{"stackstead/web:production-b6", "stackstead/web:production-b5"} {
		if !slices.Contains(keep, img) {
			t.Fatalf("%s is not kept: %v", img, keep)
		}
	}
	for i := range 5 {
		if img := fmt.Sprintf("stackstead/web:production-b%d", i); slices.Contains(keep, img) {
			t.Fatalf("%s is kept: %v", img, keep)
		}
	}
	// Then from a registry: only the live one stays; the Git image before it
	// is kept for a rollback that needs no rebuild.
	g.wentLive(t, g.env, "ghcr.io/org/web:v0", "", 2*time.Hour)
	g.wentLive(t, g.env, "ghcr.io/org/web:v1", "", time.Hour)
	if err := g.e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	keep = g.h.lastDesired().KeepImages
	if !slices.Contains(keep, "ghcr.io/org/web:v1") || slices.Contains(keep, "ghcr.io/org/web:v0") {
		t.Fatalf("registry images kept: %v; want only the live v1", keep)
	}
	if !slices.Contains(keep, "stackstead/web:production-b6") || slices.Contains(keep, "stackstead/web:production-b5") {
		t.Fatalf("Git images kept: %v; want only b6, the one before the live one", keep)
	}
}

func TestRollback_AcrossSourcesUsesDigest(t *testing.T) {
	g := setupGit(t)
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	built := g.wait(t, ids[0])
	if built.Status != deploys.StatusSucceeded {
		t.Fatalf("the build deploy = %s: %s", built.Status, built.Reason)
	}
	image := built.Images[g.web].Image

	// web goes back to its registry image.
	if _, err := g.pool.Exec(context.Background(), `update services set source = jsonb_set(source, '{active}', '"registry"') where id = $1`, g.web); err != nil {
		t.Fatal(err)
	}
	out := g.must(t, dev, "deploy.start", map[string]any{"serviceId": g.web, "tag": "v2"})
	if d := g.wait(t, out["deploymentId"].(uuid.UUID)); d.Status != deploys.StatusSucceeded || g.svc(t).LiveImage != "ghcr.io/org/web" {
		t.Fatalf("the registry deploy = %s: %s", d.Status, d.Reason)
	}
	pulls, builds := g.h.count(proto.JobPull), g.h.count(proto.JobBuild)

	out = g.must(t, dev, "deploy.rollback", map[string]any{"deploymentId": ids[0]})
	d := g.wait(t, out["deploymentId"].(uuid.UUID))
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("rollback = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	if g.h.count(proto.JobPull) != pulls || g.h.count(proto.JobBuild) != builds {
		t.Fatal("the rollback downloaded or built an image; the one built before is on the server")
	}
	s := g.svc(t)
	if s.LiveImage+":"+s.LiveTag != image || s.Tag != "v2" || s.Source.Active != services.SourceRegistry {
		t.Fatalf("after the rollback web runs %s:%s (tag %s, source %s), want %s with its registry tag and source left as they are", s.LiveImage, s.LiveTag, s.Tag, s.Source.Active, image)
	}
	if got := g.h.lastDesired().Services[0].Image; got != image {
		t.Fatalf("the server runs %s, want %s", got, image)
	}
	if d.Source != services.SourceGit || d.CommitSHA != commit('a') || d.Images[g.web].Digest != "sha256:b1d" {
		t.Fatalf("rollback record: source %s, commit %s, images %+v", d.Source, d.CommitSHA, d.Images)
	}
	if !strings.Contains(d.Log, "web deploys from its registry now; this rollback runs the image built from GitHub at aaaaaaa") {
		t.Fatalf("the log does not say the rollback crosses sources:\n%s", d.Log)
	}
	if a := g.activity(t); !strings.Contains(a[0], "web deploys from its registry now; this runs the image built from GitHub at aaaaaaa") {
		t.Fatalf("Activity: %q", a[0])
	}
}

func TestRollback_MissingImageOffersCopyOrRebuild(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	first, _ := g.onPush(t, "d-1", push(commit('a')))
	g.wait(t, first[0])
	second, _ := g.onPush(t, "d-2", push(commit('b')))
	g.wait(t, second[0])

	g.h.setFail(proto.JobImage, "The image is no longer on this server.")
	err := g.try(dev, "deploy.rollback", map[string]any{"deploymentId": first[0]})
	var missing *deploys.ImageMissingError
	if !errors.As(err, &missing) || !slices.Equal(missing.Choices, []string{"copy", "rebuild"}) || missing.CopyFrom == nil || len(missing.CopyFrom) != 0 {
		t.Fatalf("rollback to a missing image: %v (%+v)", err, missing)
	}
	if !strings.Contains(missing.Error(), "aaaaaaa") || !strings.Contains(missing.Error(), "main-01") {
		t.Fatalf("message %q", missing.Error())
	}
	var n int
	_ = g.pool.QueryRow(ctx, `select count(*) from deployments`).Scan(&n)
	if n != 2 {
		t.Fatalf("%d deployments, want 2: nothing is queued until a choice is made", n)
	}

	// Another server has it (it ran in staging there): it can be copied from there.
	other := uuid.Must(uuid.NewV7())
	if _, err := g.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, other, g.ws); err != nil {
		t.Fatal(err)
	}
	cur, _ := projects.GetEnvironment(ctx, g.pool, owner, g.ws, g.env)
	staging := g.must(t, owner, "environment.create", map[string]any{"projectId": cur.ProjectID, "name": "staging", "serverId": other})["id"].(uuid.UUID)
	d1, _ := deploys.Get(ctx, g.pool, g.ws, first[0])
	g.wentLive(t, staging, d1.Images[g.web].Image, d1.Images[g.web].Digest, time.Hour)
	err = g.try(dev, "deploy.rollback", map[string]any{"deploymentId": first[0]})
	if !errors.As(err, &missing) || !slices.Equal(missing.CopyFrom, []string{"edge-02"}) {
		t.Fatalf("with edge-02 holding it: %v (%+v)", err, missing)
	}
	if err := g.try(dev, "deploy.rollback", map[string]any{"deploymentId": first[0], "how": "melt"}); err == nil {
		t.Fatal("an unknown choice was taken")
	}
}

func TestRollback_RebuildIsLabelled(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	first, _ := g.onPush(t, "d-1", push(commit('a')))
	g.wait(t, first[0])
	second, _ := g.onPush(t, "d-2", push(commit('b')))
	g.wait(t, second[0])
	builds := g.h.count(proto.JobBuild)

	g.h.setFail(proto.JobImage, "The image is no longer on this server.")
	out := g.must(t, dev, "deploy.rollback", map[string]any{"deploymentId": first[0], "how": "rebuild"})
	d := g.wait(t, out["deploymentId"].(uuid.UUID))
	if d.Status != deploys.StatusSucceeded || d.Label != "Rebuilt aaaaaaa (not the original image)" {
		t.Fatalf("rebuild = %s, label %q: %s", d.Status, d.Label, d.Reason)
	}
	jobs := g.h.jobsOf(proto.JobBuild)
	if len(jobs) != builds+1 || jobs[len(jobs)-1].Build.Commit != commit('a') {
		t.Fatalf("builds %d, want %d with the last at aaaaaaa", len(jobs), builds+1)
	}
	orig, _ := deploys.Get(ctx, g.pool, g.ws, first[0])
	if b := d.Images[g.web]; b.Image == "" || b.Image == orig.Images[g.web].Image || b.Commit != commit('a') {
		t.Fatalf("rebuilt image %+v, original %+v", b, orig.Images[g.web])
	}
	hist, err := deploys.ForService(ctx, g.pool, g.ws, g.web, 1)
	if err != nil || hist[0].ID != d.ID || hist[0].Label != d.Label {
		t.Fatalf("history %+v, %v", hist, err)
	}
	if a := g.activity(t); !strings.Contains(a[0], "rebuilt from aaaaaaa, not the original image") {
		t.Fatalf("Activity: %q", a[0])
	}
}

func TestPromote_OtherServerCopiesExactDigest(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	main := g.serverID(t)
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	b := g.wait(t, ids[0]).Images[g.web]

	// Staging runs on another server, which has never had the image.
	edge := uuid.Must(uuid.NewV7())
	if _, err := g.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, edge, g.ws); err != nil {
		t.Fatal(err)
	}
	cur, _ := projects.GetEnvironment(ctx, g.pool, owner, g.ws, g.env)
	staging := g.must(t, owner, "environment.create", map[string]any{"projectId": cur.ProjectID, "name": "staging", "serverId": edge})["id"].(uuid.UUID)
	stagingWeb := g.service(t, staging, "web")
	g.h.mu.Lock()
	g.h.lacking[edge] = true
	g.h.window = proto.InWindow // both helpers keep to one (#1110)
	g.h.mu.Unlock()
	builds := g.h.count(proto.JobBuild)

	out := g.must(t, dev, "deploy.promote", map[string]any{"fromServiceId": g.web, "toEnvironmentId": staging})
	d := g.wait(t, out["deploymentIds"].([]uuid.UUID)[0])
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("promote = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	exports, imports := g.h.jobsTo(main, proto.JobImageExport), g.h.jobsTo(edge, proto.JobImageImport)
	if len(exports) != 1 || exports[0].Copy.Digest != b.Digest || !slices.Equal(exports[0].Copy.Have, []string{"sha256:base"}) {
		t.Fatalf("exports from main-01: %+v", exports)
	}
	if len(imports) != 1 || imports[0].Copy.Digest != b.Digest || imports[0].Copy.Tag != b.Image || imports[0].Stream < proto.CopyStreamBase {
		t.Fatalf("imports to edge-02: %+v", imports)
	}
	if exports[0].Copy.Window != proto.InWindow || imports[0].Copy.Window != proto.InWindow {
		t.Fatalf("copy windows: export %d, import %d; want the relay's %d on both", exports[0].Copy.Window, imports[0].Copy.Window, proto.InWindow)
	}
	if len(g.h.relays) != 1 || g.h.relays[0] != [2]uuid.UUID{main, edge} {
		t.Fatalf("relays %v", g.h.relays)
	}
	if g.h.count(proto.JobBuild) != builds || len(g.h.jobsTo(edge, proto.JobPull)) != 0 {
		t.Fatal("the promote built or downloaded the image instead of copying it")
	}
	if got := d.Images[stagingWeb]; got.Digest != b.Digest || got.Image != b.Image || got.Commit != commit('a') {
		t.Fatalf("promoted image %+v, want %+v", got, b)
	}
	s, _ := services.Get(ctx, g.pool, dev, g.ws, stagingWeb)
	if s.LiveImage+":"+s.LiveTag != b.Image {
		t.Fatalf("staging web runs %s:%s", s.LiveImage, s.LiveTag)
	}

	// main-01 cleaned the image up; a rollback there copies it back from edge-02.
	if _, err := g.onPush(t, "d-2", push(commit('b'))); err != "" && !strings.HasPrefix(err, "queued") {
		t.Fatalf("second push: %s", err)
	}
	var second uuid.UUID
	eventually(t, "the second deploy", func() bool {
		return g.pool.QueryRow(ctx, `select id from deployments where commit_sha = $1 and status = 'succeeded'`, commit('b')).Scan(&second) == nil
	})
	g.h.mu.Lock()
	g.h.lacking[main] = true
	g.h.mu.Unlock()
	var missing *deploys.ImageMissingError
	if err := g.try(dev, "deploy.rollback", map[string]any{"deploymentId": ids[0]}); !errors.As(err, &missing) || !slices.Equal(missing.CopyFrom, []string{"edge-02"}) {
		t.Fatalf("rollback with the image only on edge-02: %v", err)
	}
	out = g.must(t, dev, "deploy.rollback", map[string]any{"deploymentId": ids[0], "how": "copy"})
	if d := g.wait(t, out["deploymentId"].(uuid.UUID)); d.Status != deploys.StatusSucceeded || d.Label != "" {
		t.Fatalf("rollback by copy = %s (label %q): %s", d.Status, d.Label, d.Reason)
	}
	if len(g.h.jobsTo(edge, proto.JobImageExport)) != 1 || len(g.h.jobsTo(main, proto.JobImageImport)) != 1 {
		t.Fatal("the rollback did not copy the image from edge-02 to main-01")
	}
	if g.h.count(proto.JobBuild) != builds+1 {
		t.Fatalf("%d builds; only the second push builds", g.h.count(proto.JobBuild))
	}
}

// #1110: when the receiving server fails a copy (its disk, its Docker), the
// sender is stopped and fails too; the reason given is the receiver's.
func TestPromote_ACopyTheReceiverFailedSaysWhy(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	g.wait(t, ids[0])
	edge := uuid.Must(uuid.NewV7())
	if _, err := g.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, edge, g.ws); err != nil {
		t.Fatal(err)
	}
	cur, _ := projects.GetEnvironment(ctx, g.pool, owner, g.ws, g.env)
	staging := g.must(t, owner, "environment.create", map[string]any{"projectId": cur.ProjectID, "name": "staging", "serverId": edge})["id"].(uuid.UUID)
	g.service(t, staging, "web")
	g.h.mu.Lock()
	g.h.lacking[edge] = true
	g.h.window = proto.InWindow
	g.h.fail[proto.JobImageExport] = "The image could not be read on this server: context canceled"
	g.h.fail[proto.JobImageImport] = "The copied image could not be loaded: no space left on device"
	g.h.mu.Unlock()

	out := g.must(t, dev, "deploy.promote", map[string]any{"fromServiceId": g.web, "toEnvironmentId": staging})
	d := g.wait(t, out["deploymentIds"].([]uuid.UUID)[0])
	if d.Status == deploys.StatusSucceeded {
		t.Fatal("a copy both servers failed succeeded")
	}
	if !strings.Contains(d.Reason, "no space left on device") || strings.Contains(d.Reason, "could not be read") {
		t.Fatalf("reason = %q, want the receiving server's", d.Reason)
	}
}

// A move's step 2 (#546): the image a server runs is copied, by the digest
// that server names, to the server the app moves to.
func TestCopyRunning_CopiesTheDigestTheServerRuns(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	main := g.serverID(t)
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	b := g.wait(t, ids[0]).Images[g.web]
	edge := uuid.Must(uuid.NewV7())
	if _, err := g.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, edge, g.ws); err != nil {
		t.Fatal(err)
	}
	g.h.mu.Lock()
	g.h.lacking[edge] = true
	g.h.mu.Unlock()
	if err := g.e.CopyRunning(ctx, b.Image, main, edge); err != nil {
		t.Fatal(err)
	}
	imports := g.h.jobsTo(edge, proto.JobImageImport)
	if len(imports) != 1 || imports[0].Copy.Digest != b.Digest || imports[0].Copy.Tag != b.Image {
		t.Fatalf("imports to edge-02: %+v", imports)
	}
	// A server that no longer has the image says so.
	g.h.mu.Lock()
	g.h.lacking[main] = true
	g.h.mu.Unlock()
	if err := g.e.CopyRunning(ctx, b.Image, main, edge); err == nil || !strings.Contains(err.Error(), "no longer has") {
		t.Fatalf("copy of an image the server lacks: %v", err)
	}
}

// #2056: a deploy that did not go live keeps its image for a retry, until a
// later deploy of the service goes live.
func TestKeep_AFailedDeploysImageGoesOnceALaterOneIsLive(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	server := g.serverID(t)
	failed := func(image string, ago time.Duration) {
		t.Helper()
		repo, tag, _ := strings.Cut(image, ":")
		snap, _ := json.Marshal(map[string]any{g.web.String(): map[string]any{"image": repo, "tag": tag, "settings": map[string]any{"port": 3000}}})
		digests, _ := json.Marshal(map[string]any{g.web.String(): map[string]any{"image": image, "digest": "sha256:f", "commit": commit('f'), "repo": "harbourpine/booking", "installationId": 42}})
		if _, err := g.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, source, snapshot, image_digests, created_at, finished_at)
			values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'failed', 'git', $5, $6, now() - $7::interval, now() - $7::interval)`,
			uuid.Must(uuid.NewV7()), g.ws, g.env, g.web, snap, digests, fmt.Sprintf("%d seconds", int(ago.Seconds()))); err != nil {
			t.Fatal(err)
		}
	}
	g.wentLive(t, g.env, "stackstead/web:production-b1", "sha256:1", 5*time.Hour)
	failed("stackstead/web:production-b2", 3*time.Hour)
	if err := g.e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	if keep := g.h.lastDesired().KeepImages; !slices.Contains(keep, "stackstead/web:production-b2") {
		t.Fatalf("the failed deploy's image is not kept for a retry: %v", keep)
	}
	g.wentLive(t, g.env, "stackstead/web:production-b3", "sha256:3", time.Hour)
	if err := g.e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	if keep := g.h.lastDesired().KeepImages; slices.Contains(keep, "stackstead/web:production-b2") {
		t.Fatalf("the failed deploy's image is kept after a later deploy went live: %v", keep)
	}
}
