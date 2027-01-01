// Tests for what fills a server's disk and Clear (#845): every kind of image
// that is still needed is kept (a part's, a rollback's, a copy's, a tool's,
// one made lately, other software's), volumes are never removed, and an
// image that became needed between the list and the clear stays.
package agent

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// diskDocker is a fake Docker that reports use and records removals.
type diskDocker struct {
	*fakeDockerLite
	mu       sync.Mutex
	use      docker.DiskUse
	removed  []string
	measured int
	volumes  int             // measures that sized the volumes
	gone     map[string]bool // ids Docker no longer has
}

func (d *diskDocker) DiskUse(_ context.Context, volumes bool) (docker.DiskUse, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.measured++
	u := d.use
	if volumes {
		d.volumes++
	} else {
		// Names only, as Docker's volume list gives them.
		u.Volumes = nil
		for _, v := range d.use.Volumes {
			u.Volumes = append(u.Volumes, docker.DiskVolume{Name: v.Name, Labels: v.Labels, Size: -1})
		}
	}
	return u, nil
}

func (d *diskDocker) RemoveImageID(_ context.Context, id string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.gone[id] {
		return docker.ErrImageGone
	}
	d.removed = append(d.removed, id)
	return nil
}

// Pull downloads nothing: the image is already listed.
func (d *diskDocker) Pull(context.Context, string, *proto.RegistryAuth) error { return nil }

const gb = int64(1) << 30

// diskFixture is a server with one image of each kind.
func diskFixture(t *testing.T) (*Reconciler, *diskDocker) {
	t.Helper()
	d := &diskDocker{fakeDockerLite: &fakeDockerLite{}}
	d.use = docker.DiskUse{
		Images: []docker.DiskImage{
			{ID: "sha256:part", Refs: []string{"ghcr.io/acme/web:v3"}, Size: 1 * gb, Unique: 1 * gb},
			{ID: "sha256:rollback", Refs: []string{"ghcr.io/acme/web:v2"}, Size: 1 * gb, Unique: 1 * gb},
			{ID: "sha256:rollbackdigest", Refs: []string{"ghcr.io/acme/api@sha256:aaa"}, Size: gb, Unique: gb},
			{ID: "sha256:copy", Refs: []string{"ghcr.io/acme/web:v1"}, Size: gb, Unique: gb, Containers: 1},
			{ID: "sha256:restic", Refs: []string{ResticImage}, Size: gb, Unique: gb},
			{ID: "sha256:made", Refs: []string{"stackstead/web:build-7"}, Size: gb, Unique: gb},
			{ID: "sha256:foreign", Refs: []string{"dokploy/dokploy:latest"}, Size: 2 * gb, Unique: 2 * gb},
			{ID: "sha256:stranger", Refs: []string{"postgres:15"}, Size: gb, Unique: gb},
			{ID: "sha256:old", Refs: []string{"ghcr.io/acme/web:v0"}, Size: 3 * gb, Unique: 3 * gb},
			{ID: "sha256:dangling", Refs: []string{"ghcr.io/acme/web@sha256:bbb"}, Size: 2 * gb, Unique: 2 * gb},
			{ID: "sha256:unknown", Refs: []string{"ghcr.io/acme/web:v-1"}, Size: gb, Unique: gb, Containers: -1},
		},
		Volumes: []docker.DiskVolume{
			{Name: "ss-acme-db", Labels: map[string]string{docker.LabelManaged: "true"}, Size: 5 * gb},
			{Name: builderVolume, Size: 4 * gb},
			{Name: "dokploy-postgres", Size: 6 * gb},
		},
		Containers: []docker.DiskContainer{
			{Name: "ss-acme-web-1", ImageID: "sha256:part", Labels: map[string]string{docker.LabelManaged: "true"}, Written: gb / 2, Log: gb / 4},
		},
		ImagesTotal: 16 * gb,
	}
	r, err := NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.Now = time.Now
	r.desired = proto.Desired{
		Services:   []proto.DesiredService{{ID: "web", Image: "ghcr.io/acme/web:v3"}},
		KeepImages: []string{"ghcr.io/acme/web:v2", "ghcr.io/acme/api@sha256:aaa"},
	}
	for _, i := range []string{"ghcr.io/acme/web:v3", "ghcr.io/acme/web:v2", "ghcr.io/acme/web:v1", "ghcr.io/acme/web:v0", "ghcr.io/acme/web:v-1", ResticImage} {
		r.images[i] = true
	}
	r.made["stackstead/web:build-7"] = time.Now().Add(-time.Hour)
	r.images["stackstead/web:build-7"] = true
	r.foreign["dokploy/dokploy:latest"] = true
	r.ownDigests["ghcr.io/acme/web@sha256:bbb"] = true // seen named web:v-2 before it lost its name
	logs, backups := t.TempDir(), t.TempDir()
	logDirs, backupDirs = []string{logs}, []string{backups}
	t.Cleanup(func() {
		logDirs, backupDirs = []string{LogRoot}, []string{DefaultWALSpoolRoot, SnapshotRoot}
	})
	_ = os.WriteFile(filepath.Join(logs, "a.log.gz"), make([]byte, 1000), 0o600)
	_ = os.WriteFile(filepath.Join(backups, "wal"), make([]byte, 500), 0o600)
	_ = os.MkdirAll(filepath.Join(OwnLogDir(r.StateDir), "helper"), 0o700)
	_ = os.WriteFile(filepath.Join(OwnLogDir(r.StateDir), "helper", "d.log.gz"), make([]byte, 200), 0o600)
	return r, d
}

func TestDiskReportGroups(t *testing.T) {
	r, _ := diskFixture(t)
	rep, err := r.DiskReport(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, x := range rep.Clearable {
		ids = append(ids, x.ID)
	}
	// Only Stackstead's own image nothing needs, and the nameless older
	// download of one of its names, are offered; the bigger first.
	if !slices.Equal(ids, []string{"sha256:old", "sha256:dangling"}) || rep.Unused != 5*gb {
		t.Fatalf("clearable = %v (%d), want old and dangling, 5 GiB", ids, rep.Unused)
	}
	if rep.AppsData != 5*gb+gb/2 || rep.BuildCache != 4*gb || rep.Other != 6*gb+2*gb+gb || rep.OtherName != "Dokploy" {
		t.Fatalf("groups = %+v", rep)
	}
	// Kept: the part, both rollbacks, the copy, restic, the one made lately,
	// the one Docker said nothing about (7 GiB), and the 1 GiB of layers
	// images share.
	if rep.Kept != 8*gb {
		t.Fatalf("kept = %d GiB, want 8", rep.Kept/gb)
	}
	if rep.Logs != gb/4+1000+200 || rep.Backups != 500 {
		t.Fatalf("logs = %d, backups = %d", rep.Logs, rep.Backups)
	}
}

func TestDiskClearKeepsEveryNeededKind(t *testing.T) {
	r, d := diskFixture(t)
	all := []string{}
	for _, i := range d.use.Images {
		all = append(all, i.ID)
	}
	// Asked to clear every image there is, and a volume's name too, it
	// removes only the images nothing needs: never a volume.
	out, err := r.DiskClear(context.Background(), append(all, "ss-acme-db", builderVolume))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(d.removed)
	if !slices.Equal(d.removed, []string{"sha256:dangling", "sha256:old"}) {
		t.Fatalf("removed %v, want only old and dangling", d.removed)
	}
	if len(out.Kept) != len(all)-2 {
		t.Fatalf("kept = %+v", out.Kept)
	}
	if r.images["ghcr.io/acme/web:v0"] {
		t.Fatal("a removed image is still tracked")
	}
}

func TestDiskClearLooksAgain(t *testing.T) {
	r, d := diskFixture(t)
	rep, _ := r.DiskReport(context.Background())
	// Between the list and the clear, a rollback starts to run the old image.
	d.mu.Lock()
	d.use.Containers = append(d.use.Containers, docker.DiskContainer{Name: "ss-acme-web-2", ImageID: "sha256:old"})
	d.mu.Unlock()
	var ids []string
	for _, x := range rep.Clearable {
		ids = append(ids, x.ID)
	}
	out, _ := r.DiskClear(context.Background(), ids)
	if slices.Contains(d.removed, "sha256:old") || len(out.Removed) != 1 {
		t.Fatalf("removed %v; an image a copy now uses must stay", d.removed)
	}
}

func TestNormRef(t *testing.T) {
	for in, want := range map[string]string{
		"nginx":                        "docker.io/library/nginx:latest",
		"nginx:1.27":                   "docker.io/library/nginx:1.27",
		"acme/web":                     "docker.io/acme/web:latest",
		"ghcr.io/acme/web:v3":          "ghcr.io/acme/web:v3",
		"localhost:5000/web":           "localhost:5000/web:latest",
		"ghcr.io/acme/web:v3@sha256:a": "ghcr.io/acme/web@sha256:a",
		// Docker Hub written in full, either way, is the same image (#845 review).
		"docker.io/nginx:1.25":        "docker.io/library/nginx:1.25",
		"docker.io/library/nginx":     "docker.io/library/nginx:latest",
		"index.docker.io/acme/web:v1": "docker.io/acme/web:v1",
		"index.docker.io/nginx":       "docker.io/library/nginx:latest",
	} {
		if got := normRef(in); got != want {
			t.Errorf("normRef(%q) = %q, want %q", in, got, want)
		}
	}
}

// An image with neither a name nor a digest cannot be told apart from other
// software's: it counts with what other software left, and the report says
// how much of that it is, so the page can say why it is never cleared.
func TestDiskReportCountsNamelessImages(t *testing.T) {
	r, d := diskFixture(t)
	d.use.Images = append(d.use.Images, docker.DiskImage{ID: "sha256:nameless", Size: 2 * gb, Unique: 2 * gb})
	d.use.ImagesTotal += 2 * gb
	rep, err := r.DiskReport(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rep.Nameless != 2*gb || rep.Other != 6*gb+2*gb+gb+2*gb {
		t.Fatalf("nameless = %d, other = %d", rep.Nameless, rep.Other)
	}
	for _, x := range rep.Clearable {
		if x.ID == "sha256:nameless" {
			t.Fatal("a nameless image was offered")
		}
	}
}

func TestDiskReportMeasuresOnceAMinute(t *testing.T) {
	r, d := diskFixture(t)
	now := time.Now()
	r.Now = func() time.Time { return now }
	ctx := context.Background()
	_, _ = r.DiskReport(ctx)
	d.mu.Lock()
	d.use.ImagesTotal = 99 * gb // a change Docker would show
	d.mu.Unlock()
	if _, _ = r.DiskReport(ctx); d.measured != 1 {
		t.Fatalf("measured %d times in a minute, want once", d.measured)
	}
	// A clear measures again, and the report after it too.
	_, _ = r.DiskClear(ctx, []string{"sha256:old"})
	_, _ = r.DiskReport(ctx)
	if d.measured != 3 {
		t.Fatalf("measured %d times, want 3 (report, clear, report)", d.measured)
	}
	now = now.Add(2 * time.Minute)
	if _, _ = r.DiskReport(ctx); d.measured != 4 {
		t.Fatalf("measured %d times, want a fresh measure after a minute", d.measured)
	}
}

// Sizing volumes walks every database's files, so it happens at most once in
// a quarter of an hour (#845 review); the reports between keep the last
// sizes, and a clear never sizes them.
func TestDiskReportSizesVolumesRarely(t *testing.T) {
	r, d := diskFixture(t)
	now := time.Now()
	r.Now = func() time.Time { return now }
	ctx := context.Background()
	first, err := r.DiskReport(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		now = now.Add(2 * time.Minute)
		rep, err := r.DiskReport(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if rep.AppsData != first.AppsData || rep.BuildCache != first.BuildCache || rep.Other != first.Other {
			t.Fatalf("report without sizing volumes = %+v, want the last sizes %+v", rep, first)
		}
	}
	_, _ = r.DiskClear(ctx, []string{"sha256:old"})
	if d.measured != 7 || d.volumes != 1 {
		t.Fatalf("measured %d times, volumes %d times; want 7 and 1", d.measured, d.volumes)
	}
	now = now.Add(6 * time.Minute) // 16 minutes after the first
	_, _ = r.DiskReport(ctx)
	if d.volumes != 2 {
		t.Fatalf("volumes sized %d times, want again after a quarter of an hour", d.volumes)
	}
	// A volume made or removed since: sized again at once, never an old list.
	d.mu.Lock()
	d.use.Volumes = d.use.Volumes[:1]
	d.mu.Unlock()
	now = now.Add(2 * time.Minute)
	rep, _ := r.DiskReport(ctx)
	if d.volumes != 3 || rep.BuildCache != 0 || rep.AppsData != 5*gb+gb/2 { // the builder volume is gone
		t.Fatalf("after a volume went: sized %d times, report %+v", d.volumes, rep)
	}
}

// A rollback written "docker.io/nginx:1.25" keeps the image Docker lists as
// "nginx:1.25", whatever spelling the helper tracked it under.
func TestDiskClearKeepsARollbackWrittenInFull(t *testing.T) {
	r, d := diskFixture(t)
	d.use.Images = append(d.use.Images, docker.DiskImage{ID: "sha256:hub", Refs: []string{"nginx:1.25"}, Size: gb, Unique: gb})
	r.images["nginx:1.25"] = true
	r.desired.KeepImages = append(r.desired.KeepImages, "docker.io/nginx:1.25")
	if _, err := r.DiskClear(context.Background(), []string{"sha256:hub"}); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(d.removed, "sha256:hub") {
		t.Fatal("a rollback written in full was removed")
	}
}

// An older download without a name is left alone when other software uses
// the same repository: it may be theirs (Dokploy upgraded its postgres:16).
func TestDiskClearLeavesANamelessImageOtherSoftwareMayOwn(t *testing.T) {
	r, d := diskFixture(t)
	d.use.Images = append(d.use.Images, docker.DiskImage{ID: "sha256:oldpg", Refs: []string{"postgres@sha256:ccc"}, Size: gb, Unique: gb})
	r.images["postgres:16"] = true
	r.foreign["postgres:16"] = true
	rep, err := r.DiskReport(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range rep.Clearable {
		if x.ID == "sha256:oldpg" {
			t.Fatal("a nameless image of a repository other software uses is offered")
		}
	}
	if _, _ = r.DiskClear(context.Background(), []string{"sha256:oldpg"}); slices.Contains(d.removed, "sha256:oldpg") {
		t.Fatal("a nameless image of a repository other software uses was removed")
	}
}

// An image pulled for a deploy that has not started yet stays: the deploy's
// next step runs it.
func TestDiskClearKeepsAnImageJustPulled(t *testing.T) {
	r, d := diskFixture(t)
	if err := r.pullImage(context.Background(), "ghcr.io/acme/web:v0", nil); err != nil {
		t.Fatal(err)
	}
	if _, _ = r.DiskClear(context.Background(), []string{"sha256:old"}); slices.Contains(d.removed, "sha256:old") {
		t.Fatal("an image just pulled for a deploy was removed")
	}
}

// An image already gone when it is removed counts as removed, and the helper
// stops tracking it under the name it was written with.
func TestDiskClearCountsAGoneImageAndForgetsItsName(t *testing.T) {
	r, d := diskFixture(t)
	d.use.Images = append(d.use.Images, docker.DiskImage{ID: "sha256:hubold", Refs: []string{"nginx:1.24"}, Size: gb, Unique: gb})
	r.images["docker.io/library/nginx:1.24"] = true
	out, err := r.DiskClear(context.Background(), []string{"sha256:hubold"})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Removed) != 1 {
		t.Fatalf("removed = %+v", out.Removed)
	}
	if r.images["docker.io/library/nginx:1.24"] {
		t.Fatal("a removed image is still tracked under its written name")
	}
}

// An older download without a name is offered only when Stackstead saw that
// very digest under one of its own names: other software that arrived later
// may use the same repository (#845 review 2).
func TestDiskClearLeavesANamelessImageItNeverSawNamed(t *testing.T) {
	r, d := diskFixture(t)
	d.use.Images = append(d.use.Images, docker.DiskImage{ID: "sha256:pg15", Refs: []string{"postgres@sha256:ccc"}, Size: gb, Unique: gb})
	r.images["postgres:16"] = true
	if _, _ = r.DiskClear(context.Background(), []string{"sha256:pg15"}); slices.Contains(d.removed, "sha256:pg15") {
		t.Fatal("a nameless image Stackstead never had was removed")
	}
}

// Measuring notes the digests of Stackstead's named images, and keeps the
// note across restarts, so their copies can be cleared once they lose
// their names.
func TestDiskReportNotesItsOwnDigests(t *testing.T) {
	r, d := diskFixture(t)
	d.use.Images[0].Refs = append(d.use.Images[0].Refs, "ghcr.io/acme/web@sha256:ddd")
	if _, err := r.DiskReport(context.Background()); err != nil {
		t.Fatal(err)
	}
	again, err := NewReconciler(d, r.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	if !again.ownDigests["ghcr.io/acme/web@sha256:ddd"] {
		t.Fatalf("own digests = %v", again.ownDigests)
	}
}

// An image whose id is gone counts as removed, but its names stay tracked:
// the tag may have moved to a newer image of Stackstead's (#845 review).
func TestDiskClearKeepsTheNamesOfAnImageAlreadyGone(t *testing.T) {
	r, d := diskFixture(t)
	d.gone = map[string]bool{"sha256:old": true}
	out, err := r.DiskClear(context.Background(), []string{"sha256:old"})
	if err != nil || len(out.Removed) != 1 {
		t.Fatalf("removed = %+v, %v", out.Removed, err)
	}
	if !r.images["ghcr.io/acme/web:v0"] {
		t.Fatal("the name of an image already gone is no longer tracked")
	}
}

// #2083: an app deployed by its image's digest never has a named image; it
// is Stackstead's all the same once nothing needs it.
func TestDiskReportOffersATrackedImageThatNeverHadAName(t *testing.T) {
	r, d := diskFixture(t)
	d.use.Images = append(d.use.Images, docker.DiskImage{ID: "sha256:olddigest", Refs: []string{"ghcr.io/acme/api@sha256:ccc"}, Size: gb, Unique: gb})
	r.images["ghcr.io/acme/api@sha256:ccc"] = true
	rep, err := r.DiskReport(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(rep.Clearable, func(i proto.DiskItem) bool { return i.ID == "sha256:olddigest" }) {
		t.Fatalf("clearable = %+v, want the old digest among them", rep.Clearable)
	}
}

// removingDocker also records what the hourly clean-up removes, and has
// every image it was asked to pull.
type removingDocker struct {
	*diskDocker
	had   map[string]bool
	swept []string
}

func (d *removingDocker) HasImage(_ context.Context, ref string) bool { return d.had[ref] }

func (d *removingDocker) Pull(_ context.Context, ref string, _ *proto.RegistryAuth) error {
	d.had[ref] = true
	return nil
}

func (d *removingDocker) RemoveImage(_ context.Context, ref string) error {
	d.swept = append(d.swept, ref)
	return nil
}

// #2083: a deploy that failed after its download leaves an image no part
// runs. It is kept a day, then removed; downloading it again on a retry does
// not make it other software's. One that was here before stays.
func TestAnImageOfAFailedDeployIsRemovedADayLater(t *testing.T) {
	r, base := diskFixture(t)
	d := &removingDocker{diskDocker: base, had: map[string]bool{"redis:8": true}}
	r.Driver = d
	ctx := context.Background()
	const failed = "ghcr.io/acme/web@sha256:fff"
	for _, i := range []string{failed, failed, "redis:8", ResticImage} {
		if err := r.pullImage(ctx, i, nil); err != nil {
			t.Fatal(err)
		}
	}
	if r.foreign[failed] || !r.foreign["redis:8"] {
		t.Fatalf("other software's = %v, want redis:8 and not the deploy's", r.foreign)
	}
	delete(r.images, ResticImage) // the fixture tracks it as a part's
	_ = r.CollectImages(ctx)
	if slices.Contains(d.swept, failed) {
		t.Fatal("removed while its deploy may still be on its way")
	}
	r.Now = func() time.Time { return time.Now().Add(madeKept + time.Minute) }
	if err := r.CollectImages(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(d.swept, failed) || slices.Contains(d.swept, "redis:8") || slices.Contains(d.swept, ResticImage) {
		t.Fatalf("removed %v, want the failed deploy's image and not redis:8 or a tool's", d.swept)
	}
}

// #2083: an older image of a repository a part here runs, that the helper has
// no record of, is offered as unsure and removed only when asked for by id.
// One of a repository other software brought, or an official image, is not.
func TestDiskOffersOlderImagesOfTheAppsAsUnsure(t *testing.T) {
	r, d := diskFixture(t)
	r.desired.Services = append(r.desired.Services, proto.DesiredService{ID: "db", Image: "postgres:18"})
	d.use.Images = append(d.use.Images,
		docker.DiskImage{ID: "sha256:left", Refs: []string{"ghcr.io/acme/web@sha256:eee"}, Size: 4 * gb, Unique: 4 * gb},
		docker.DiskImage{ID: "sha256:pgold", Refs: []string{"postgres@sha256:ccc"}, Size: gb, Unique: gb})
	unsure := func() (ids []string) {
		t.Helper()
		rep, err := r.DiskReport(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		for _, x := range rep.Clearable {
			if x.Unsure {
				ids = append(ids, x.ID)
			}
		}
		return ids
	}
	if got := unsure(); !slices.Equal(got, []string{"sha256:left"}) {
		t.Fatalf("unsure = %v, want only the app's own older image", got)
	}
	if _, err := r.DiskClear(context.Background(), []string{"sha256:left", "sha256:pgold"}); err != nil || !slices.Equal(d.removed, []string{"sha256:left"}) {
		t.Fatalf("removed %v (%v), want only the one offered", d.removed, err)
	}
	r.foreign["ghcr.io/acme/web:theirs"] = true
	if got := unsure(); len(got) != 0 {
		t.Fatalf("unsure = %v, though other software brought an image of that repository", got)
	}
}

// #2193: the apps' data is said volume by volume and part by part.
func TestDiskReportNamesTheAppsData(t *testing.T) {
	r, d := diskFixture(t)
	d.use.Volumes[0].Labels["stackstead.environment"] = "env-1"
	d.use.Containers[0].Labels[docker.LabelService] = "web"
	rep, err := r.DiskReport(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := []proto.DiskData{{Volume: "ss-acme-db", Environment: "env-1", Bytes: 5 * gb}, {Service: "web", Bytes: gb / 2}}
	if !slices.Equal(rep.Data, want) {
		t.Fatalf("data = %+v, want %+v", rep.Data, want)
	}
}

// slowSizes is a Docker whose volumes take long to size.
type slowSizes struct {
	*diskDocker
	sizing, end chan struct{}
}

func (d *slowSizes) DiskUse(ctx context.Context, volumes bool) (docker.DiskUse, error) {
	u, err := d.diskDocker.DiskUse(ctx, volumes)
	if volumes {
		d.sizing <- struct{}{}
		<-d.end
	}
	return u, err
}

// A clear does not wait for a long measure under way, which is then no
// longer taken as what is there now (#2521).
func TestDiskClearDoesNotWaitForAMeasure(t *testing.T) {
	r, d := diskFixture(t)
	slow := &slowSizes{diskDocker: d, sizing: make(chan struct{}), end: make(chan struct{})}
	r.Driver = slow
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = r.DiskReport(t.Context())
	}()
	<-slow.sizing
	if out, err := r.DiskClear(t.Context(), []string{"sha256:old"}); err != nil || len(out.Removed) != 1 {
		t.Fatalf("clear while measuring = %+v, %v", out, err)
	}
	close(slow.end)
	<-done
	before := d.measured
	if _, err := r.DiskReport(t.Context()); err != nil || d.measured != before+1 || d.volumes != 1 {
		t.Fatalf("after it: %d measures more, volumes sized %d times, %v", d.measured-before, d.volumes, err)
	}
}
