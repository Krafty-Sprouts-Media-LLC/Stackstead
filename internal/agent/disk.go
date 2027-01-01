// What fills a server's disk, and clearing what nothing uses (#845).
//
// DiskReport sorts everything Docker and the helper keep into the groups a
// server's page shows. DiskClear removes images a person agreed to remove,
// after looking at each one again. Only images are ever removed, and only
// ones that are Stackstead's own (it pulled, built or copied them, or they
// are an older download of one of those, left without a name) and that
// nothing needs: never an image a part runs, one kept for rolling back, one
// any container still uses (a stopped copy kept after a deploy, say), one
// built or copied in the last day, one the helper's own tools use (backups,
// builds, the web proxy), or one other software brought. Volumes are never
// removed: they hold data.
package agent

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// DiskReportTimeout bounds one measure: Docker sizes every volume, which
// walks every file. Nobody waits on it (the control server shows the last
// figures meanwhile), so a server with millions of files gets its sizes in
// the end (#2521).
const DiskReportTimeout = 30 * time.Minute

// diskFresh is how long one measure answers reports: Docker sizes every
// volume, so a page opened again and again does not measure each time.
const diskFresh = time.Minute

// volumesFresh is how long the volumes' sizes answer reports: sizing them
// walks every database's files, so it happens at most this often (#845
// review). A volume's size changes slowly; images and logs are measured each
// diskFresh.
const volumesFresh = 15 * time.Minute

// sameVolumes says whether two volume lists name the same volumes.
func sameVolumes(a, b []docker.DiskVolume) bool {
	names := func(vs []docker.DiskVolume) []string {
		out := make([]string, 0, len(vs))
		for _, v := range vs {
			out = append(out, v.Name)
		}
		slices.Sort(out)
		return out
	}
	return slices.Equal(names(a), names(b))
}

// diskMeasure is the last measure, with one measure and one clear at a time.
type diskMeasure struct {
	one sync.Mutex // held through a measure; the rest under mu
	mu  sync.Mutex
	at  time.Time
	use docker.DiskUse
	// volsAt is when the volumes in use, and system, were last sized.
	volsAt time.Time
	system int64
	// again counts what asked for a new measure: one under way is then stale
	// as it ends.
	again int
	// clearing holds one clear at a time; cleared counts them.
	clearing sync.Mutex
	cleared  int
}

// diskDriver is what measuring and clearing need from Docker.
type diskDriver interface {
	DiskUse(ctx context.Context, volumes bool) (docker.DiskUse, error)
	RemoveImageID(ctx context.Context, id string) error
}

// toolImages are the images the helper's own work runs: builds, the web
// proxy, backups and moves. They are kept whatever else is true.
var toolImages = []string{BuildkitImage, CaddyImage, ResticImage, RsyncImage, RailpackFrontend}

// diskDirs are the helper's own folders, by group. Tests change them.
var (
	logDirs    = []string{LogRoot}
	backupDirs = []string{DefaultWALSpoolRoot, SnapshotRoot}
)

// normRef writes an image reference the way Docker lists it: "nginx" is
// "docker.io/library/nginx:latest", so the same image matches however it
// was written.
func normRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return ""
	}
	name, digest, hasDigest := strings.Cut(ref, "@")
	first, rest, hasSlash := strings.Cut(name, "/")
	switch {
	case !hasSlash:
		name = "docker.io/library/" + name
	case first == "docker.io" || first == "index.docker.io":
		// Docker Hub written in full: its official images are under library/.
		if !strings.Contains(rest, "/") {
			rest = "library/" + rest
		}
		name = "docker.io/" + rest
	case !strings.ContainsAny(first, ".:") && first != "localhost":
		name = "docker.io/" + name
	}
	if !hasDigest {
		if i := strings.LastIndex(name, ":"); i < 0 || strings.Contains(name[i:], "/") {
			name += ":latest"
		}
		return name
	}
	// A digest names the image; a tag beside it does not matter.
	if i := strings.LastIndex(name, ":"); i >= 0 && !strings.Contains(name[i:], "/") {
		name = name[:i]
	}
	return name + "@" + digest
}

// repoOf is a normalised reference without its tag or digest.
func repoOf(norm string) string {
	if name, _, ok := strings.Cut(norm, "@"); ok {
		return name
	}
	if i := strings.LastIndex(norm, ":"); i >= 0 && !strings.Contains(norm[i:], "/") {
		return norm[:i]
	}
	return norm
}

// imageClass is what an image is to the clean-up.
type imageClass int

const (
	imageKept   imageClass = iota // needed: a part, a rollback, a copy, a tool, made lately
	imageUnused                   // Stackstead's and nothing needs it: Clear removes it
	imageOther                    // other software's: never touched
	imageLeft                     // no record of it, but of a repository a part runs: only on a person's word
)

// diskView is what the helper needs to sort images, taken under r.mu.
type diskView struct {
	keep    map[string]string // normalised ref -> why it is kept
	tracked map[string]bool   // normalised refs Stackstead pulled, built or copied
	foreign map[string]bool   // normalised refs other software brought
	// foreignRepos are their repositories: an older download without a name
	// in one of them may be other software's.
	foreignRepos map[string]bool
	// ownDigests are digests seen under Stackstead's names: an image without
	// a name is Stackstead's only when its digest is one of them.
	ownDigests map[string]bool
	// partRepos are the repositories the parts here run, but for Docker Hub's
	// official images, which any software uses.
	partRepos map[string]bool
}

// left is the class of an image nothing says is Stackstead's: imageLeft when
// every name it has is of a repository a part here runs and other software
// never brought one of it, as an image is that a deploy downloaded and never
// started, before downloads were tracked (#2083).
func (v diskView) left(refs []string) imageClass {
	for _, n := range refs {
		if repo := repoOf(n); !v.partRepos[repo] || v.foreignRepos[repo] {
			return imageOther
		}
	}
	return imageLeft
}

// pulledKept is how long an image pulled for a deploy is kept although no
// part runs it yet: the deploy's next step starts it.
const pulledKept = time.Hour

func (r *Reconciler) diskView() diskView {
	r.mu.Lock()
	defer r.mu.Unlock()
	v := diskView{keep: map[string]string{}, tracked: map[string]bool{}, foreign: map[string]bool{}, foreignRepos: map[string]bool{}, ownDigests: map[string]bool{}, partRepos: map[string]bool{}}
	for _, s := range r.desired.Services {
		v.keep[normRef(s.Image)] = "a part runs it"
		if repo := repoOf(normRef(s.Image)); !strings.HasPrefix(repo, "docker.io/library/") {
			v.partRepos[repo] = true
		}
	}
	for _, i := range r.desired.KeepImages {
		if _, ok := v.keep[normRef(i)]; !ok {
			v.keep[normRef(i)] = "it is kept for rolling back"
		}
	}
	for _, i := range toolImages {
		v.keep[normRef(i)] = "Stackstead's own backups, builds or web proxy use it"
	}
	now := r.Now()
	for i, at := range r.made {
		if now.Sub(at) < madeKept {
			if _, ok := v.keep[normRef(i)]; !ok {
				v.keep[normRef(i)] = "it was built, copied or downloaded here in the last day, for a deploy that may still be on its way"
			}
		}
	}
	for i, at := range r.pulled {
		if now.Sub(at) >= pulledKept {
			delete(r.pulled, i)
			continue
		}
		if _, ok := v.keep[normRef(i)]; !ok {
			v.keep[normRef(i)] = "it was just downloaded for a deploy that is on its way"
		}
	}
	for i := range r.images {
		n := normRef(i)
		v.tracked[n] = true
	}
	for i := range r.ownDigests {
		v.ownDigests[normRef(i)] = true
	}
	for i := range r.foreign {
		n := normRef(i)
		v.foreign[n] = true
		v.foreignRepos[repoOf(n)] = true
	}
	return v
}

// classify says what one image is, and why it is kept when it is.
func (v diskView) classify(img docker.DiskImage, used map[string]bool) (imageClass, string) {
	if img.Containers != 0 || used[img.ID] { // -1 (not said) counts as used
		return imageKept, "a copy on this server uses it"
	}
	var tags, digests []string
	for _, ref := range img.Refs {
		n := normRef(ref)
		if why, ok := v.keep[n]; ok {
			return imageKept, why
		}
		if strings.Contains(n, "@") {
			digests = append(digests, n)
		} else {
			tags = append(tags, n)
		}
	}
	for _, n := range append(slices.Clone(tags), digests...) {
		if v.foreign[n] {
			return imageOther, ""
		}
	}
	if len(tags) > 0 {
		// A named image is Stackstead's when one of its names is.
		for _, n := range tags {
			if v.tracked[n] {
				return imageUnused, ""
			}
		}
		return v.left(append(tags, digests...)), ""
	}
	// Without a name: an older download of a name Stackstead uses again
	// (":latest" pulled anew leaves the old one nameless) only when that very
	// digest was seen under one of its names; anything else may be other
	// software's, which may use the same repository (#845 review).
	if len(digests) == 0 {
		return imageOther, ""
	}
	// Deployed by its digest, it never had a name, and its digest is what
	// Stackstead tracks (#2083).
	for _, n := range digests {
		if v.tracked[n] {
			return imageUnused, ""
		}
	}
	for _, n := range digests {
		if !v.ownDigests[n] || v.foreignRepos[repoOf(n)] {
			return v.left(digests), ""
		}
	}
	return imageUnused, ""
}

// noteDigests remembers the digests of images under names Stackstead tracks,
// and forgets ones no image on the server has any more.
func (r *Reconciler) noteDigests(images []docker.DiskImage) {
	r.mu.Lock()
	tracked := map[string]bool{}
	for i := range r.images {
		tracked[normRef(i)] = true
	}
	present := map[string]bool{}
	changed := false
	for _, img := range images {
		var digests []string
		ours := false
		for _, ref := range img.Refs {
			n := normRef(ref)
			if strings.Contains(n, "@") {
				digests = append(digests, n)
				present[n] = true
			} else if tracked[n] {
				ours = true
			}
		}
		for _, n := range digests {
			if ours && !r.ownDigests[n] {
				r.ownDigests[n], changed = true, true
			}
		}
	}
	for n := range r.ownDigests {
		if !present[normRef(n)] {
			delete(r.ownDigests, n)
			changed = true
		}
	}
	list := slices.Sorted(maps.Keys(r.ownDigests))
	r.mu.Unlock()
	if changed && r.StateDir != "" {
		if err := saveJSON(r.StateDir, ownDigestsFile, list); err != nil {
			r.Logf("could not save the digests of Stackstead's images: %v", err)
		}
	}
}

// imageName is how an image is said on screen.
func imageName(img docker.DiskImage) string {
	for _, ref := range img.Refs {
		if !strings.Contains(ref, "@") {
			return ref
		}
	}
	if len(img.Refs) > 0 {
		repo := repoOf(img.Refs[0])
		return repo + " (an older download, without a name)"
	}
	return "An image without a name (" + strings.TrimPrefix(img.ID, "sha256:")[:min(12, len(strings.TrimPrefix(img.ID, "sha256:")))] + ")"
}

// dirSize adds up the files under each of dirs; missing ones are empty.
func dirSize(dirs ...string) int64 {
	var n int64
	for _, d := range dirs {
		_ = filepath.WalkDir(d, func(_ string, e fs.DirEntry, err error) error {
			if err != nil {
				return nil //nolint:nilerr // an unreadable entry is left out of the count
			}
			if e.Type().IsRegular() {
				if fi, err := e.Info(); err == nil {
					n += fi.Size()
				}
			}
			return nil
		})
	}
	return n
}

// lastVolumeSize is a volume's size at the last measure, 0 when unknown.
func (r *Reconciler) lastVolumeSize(name string) int64 {
	r.disk.mu.Lock()
	defer r.disk.mu.Unlock()
	for _, v := range r.disk.use.Volumes {
		if v.Name == name && v.Size > 0 {
			return v.Size
		}
	}
	return 0
}

// remeasureDisk makes the next disk report measure everything again,
// volumes included, as after a clean-up (#2057).
func (r *Reconciler) remeasureDisk() {
	r.disk.mu.Lock()
	r.disk.at, r.disk.volsAt = time.Time{}, time.Time{}
	r.disk.again++
	r.disk.mu.Unlock()
}

// measureDisk measures again what is no longer fresh. It can take long, so
// only the next measure waits for it, never who reads the last one.
func (r *Reconciler) measureDisk(ctx context.Context, d diskDriver) error {
	r.disk.one.Lock()
	defer r.disk.one.Unlock()
	r.disk.mu.Lock()
	at, volsAt, last, system, again, cleared := r.disk.at, r.disk.volsAt, r.disk.use, r.disk.system, r.disk.again, r.disk.cleared
	r.disk.mu.Unlock()
	now := r.Now()
	if !at.IsZero() && now.Sub(at) < diskFresh && !now.Before(at) {
		return nil
	}
	sizeVolumes := volsAt.IsZero() || now.Sub(volsAt) >= volumesFresh || now.Before(volsAt)
	ctx, cancel := context.WithTimeout(ctx, DiskReportTimeout)
	defer cancel()
	du, err := d.DiskUse(ctx, sizeVolumes)
	if err != nil {
		return err
	}
	if !sizeVolumes && !sameVolumes(du.Volumes, last.Volumes) {
		// A volume was made or removed since they were sized: size
		// them again rather than report a list that is no longer true.
		sizeVolumes = true
		if du, err = d.DiskUse(ctx, true); err != nil {
			return err
		}
	}
	if sizeVolumes {
		volsAt = now
		if r.SystemRoot != "" {
			var whole bool
			if system, whole = systemSize(ctx, r.SystemRoot, r.notSystem()); !whole {
				system = 0
			}
		}
	} else {
		du.Volumes = last.Volumes // the same volumes: their last sizes
	}
	r.disk.mu.Lock()
	r.disk.at, r.disk.volsAt, r.disk.use, r.disk.system = now, volsAt, du, system
	if r.disk.again != again { // something was removed meanwhile
		r.disk.at, r.disk.volsAt = time.Time{}, time.Time{}
	}
	if r.disk.cleared != cleared { // images were: the volumes' sizes stand
		r.disk.at = time.Time{}
	}
	r.disk.mu.Unlock()
	r.noteDigests(du.Images)
	return nil
}

// dockerDirs are where Docker and containerd keep images, containers and
// volumes, which Docker itself sizes.
var dockerDirs = []string{"/var/lib/docker", "/var/lib/containerd"}

// notSystem are the folders counted as something else than the system's.
func (r *Reconciler) notSystem() []string {
	return slices.Concat(dockerDirs, logDirs, backupDirs, []string{OwnLogDir(r.StateDir), "/proc", "/sys", "/dev", "/run"})
}

// DiskReport says what fills the server's disk, measured again when the last
// measure is no longer fresh.
func (r *Reconciler) DiskReport(ctx context.Context) (proto.DiskReport, error) {
	d, ok := r.Driver.(diskDriver)
	if !ok {
		return proto.DiskReport{}, errors.New("this server's Docker cannot say what fills the disk")
	}
	if err := r.measureDisk(ctx, d); err != nil {
		return proto.DiskReport{}, err
	}
	r.disk.mu.Lock()
	du, at, system := r.disk.use, r.disk.at, r.disk.system
	r.disk.mu.Unlock()
	v := r.diskView()
	rep := proto.DiskReport{At: at.UTC(), System: system, Clearable: []proto.DiskItem{}}
	used := map[string]bool{}
	other := map[string]bool{}
	wrote, envOf := map[string]int64{}, map[string]string{}
	for _, c := range du.Containers {
		used[c.ImageID] = true
		rep.Logs += c.Log
		if docker.Managed(c.Labels) {
			rep.AppsData += c.Written
			if id := c.Labels[docker.LabelService]; id != "" && c.Written > 0 {
				wrote[id] += c.Written
				envOf[id] = c.Labels["stackstead.environment"]
			}
		} else {
			rep.Other += c.Written
			other[strings.ToLower(c.Name)] = true
		}
	}
	var unmeasured int
	for _, vol := range du.Volumes {
		if vol.Size < 0 {
			unmeasured++
			continue
		}
		switch {
		case vol.Name == builderVolume:
			rep.BuildCache += vol.Size
		case docker.Managed(vol.Labels):
			rep.AppsData += vol.Size
			rep.Data = append(rep.Data, proto.DiskData{Volume: vol.Name, Environment: vol.Labels["stackstead.environment"], Restore: vol.Labels["stackstead.restore"], Bytes: vol.Size})
		default:
			rep.Other += vol.Size
			other[strings.ToLower(vol.Name)] = true
		}
	}
	for id, n := range wrote {
		rep.Data = append(rep.Data, proto.DiskData{Service: id, Environment: envOf[id], Bytes: n})
	}
	slices.SortFunc(rep.Data, func(a, b proto.DiskData) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.Volume+a.Service, b.Volume+b.Service))
	})
	rep.BuildCache += du.BuildCache
	var unique int64
	for _, img := range du.Images {
		unique += img.Unique
		switch class, _ := v.classify(img, used); class {
		case imageUnused:
			rep.Unused += img.Unique
			rep.Clearable = append(rep.Clearable, proto.DiskItem{ID: img.ID, Name: imageName(img), Bytes: img.Unique})
		case imageLeft:
			rep.Other += img.Unique
			rep.Clearable = append(rep.Clearable, proto.DiskItem{ID: img.ID, Name: imageName(img), Bytes: img.Unique, Unsure: true})
		case imageOther:
			rep.Other += img.Unique
			if len(img.Refs) == 0 {
				rep.Nameless += img.Unique
			}
		default:
			rep.Kept += img.Unique
		}
	}
	// Layers shared between images belong to every one of them; they stay
	// while any of them does, so they count with what is kept.
	if du.ImagesTotal > unique {
		rep.Kept += du.ImagesTotal - unique
	}
	rep.Logs += dirSize(append(slices.Clone(logDirs), OwnLogDir(r.StateDir))...) // its own log too (#880, #1259)
	rep.Backups = dirSize(backupDirs...)
	for name := range other {
		if strings.Contains(name, "dokploy") {
			rep.OtherName = "Dokploy"
		}
	}
	slices.SortFunc(rep.Clearable, func(a, b proto.DiskItem) int {
		return cmp.Or(cmp.Compare(b.Bytes, a.Bytes), strings.Compare(a.Name, b.Name))
	})
	if unmeasured > 0 {
		rep.Partial = "Docker did not measure every volume, so apps' data may be larger than shown."
	}
	return rep, nil
}

// DiskClear removes the images in ids that are still ones nothing needs,
// looking at each one again first. It never removes a volume.
func (r *Reconciler) DiskClear(ctx context.Context, ids []string) (proto.DiskCleared, error) {
	d, ok := r.Driver.(diskDriver)
	if !ok {
		return proto.DiskCleared{}, errors.New("this server's Docker cannot clear images")
	}
	// Always a fresh look at the images, without the volumes' sizes, so it is
	// short and waits for no measure under way; and the next report measures
	// again, also after one that began before the images went.
	r.disk.clearing.Lock()
	defer r.disk.clearing.Unlock()
	defer func() {
		r.disk.mu.Lock()
		r.disk.at = time.Time{}
		r.disk.cleared++
		r.disk.mu.Unlock()
	}()
	mctx, cancel := context.WithTimeout(ctx, DiskReportTimeout)
	du, err := d.DiskUse(mctx, false) // a clear removes images only
	cancel()
	if err != nil {
		return proto.DiskCleared{}, err
	}
	r.noteDigests(du.Images)
	used := map[string]bool{}
	for _, c := range du.Containers {
		used[c.ImageID] = true
	}
	byID := map[string]docker.DiskImage{}
	for _, img := range du.Images {
		byID[img.ID] = img
	}
	out := proto.DiskCleared{Removed: []proto.DiskItem{}}
	removedRefs := map[string]bool{}
	for _, id := range slices.Compact(slices.Sorted(slices.Values(ids))) {
		img, ok := byID[id]
		if !ok {
			continue // gone already
		}
		// Looked at again just before each removal: a deploy may have
		// pulled it a moment ago.
		switch class, why := r.diskView().classify(img, used); class {
		case imageKept:
			out.Kept = append(out.Kept, proto.DiskKept{ID: id, Why: imageName(img) + " is kept: " + why + "."})
			continue
		case imageOther:
			out.Kept = append(out.Kept, proto.DiskKept{ID: id, Why: imageName(img) + " is not Stackstead's, so it is left alone."})
			continue
		}
		err := d.RemoveImageID(ctx, id)
		if errors.Is(err, docker.ErrImageGone) {
			// Gone already; its names may now be a newer image of ours.
			out.Removed = append(out.Removed, proto.DiskItem{ID: id, Name: imageName(img), Bytes: img.Unique})
			continue
		}
		if err != nil {
			out.Kept = append(out.Kept, proto.DiskKept{ID: id, Why: imageName(img) + " could not be removed: " + err.Error()})
			continue
		}
		out.Removed = append(out.Removed, proto.DiskItem{ID: id, Name: imageName(img), Bytes: img.Unique})
		for _, ref := range img.Refs {
			removedRefs[normRef(ref)] = true
		}
	}
	// What was removed is no longer the helper's to keep track of, however
	// its name was written when it was tracked.
	r.mu.Lock()
	for ref := range r.images {
		if removedRefs[normRef(ref)] {
			delete(r.images, ref)
		}
	}
	for ref := range r.made {
		if removedRefs[normRef(ref)] {
			delete(r.made, ref)
		}
	}
	imgs := slices.Sorted(maps.Keys(r.images))
	made := maps.Clone(r.made)
	r.mu.Unlock()
	if len(removedRefs) > 0 && r.StateDir != "" {
		_ = saveJSON(r.StateDir, imagesFile, imgs)
		_ = saveJSON(r.StateDir, madeFile, made)
	}
	return out, nil
}
