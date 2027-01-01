package agent

// Volumes left behind (#227, design 0018): the folders an image keeps and
// where a part's data for each already is, every volume on the server with
// what uses it, and removing the ones a person chose, each only after the
// helper finds it unused again right before.

import (
	"cmp"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// volumeDriver is what the volume jobs need from Docker.
type volumeDriver interface {
	VolumeFacts(ctx context.Context) (docker.VolumeFacts, error)
	SwarmState(ctx context.Context) (state string, manager bool, err error)
	ServiceVolumes(ctx context.Context) (vols, projects map[string]bool, err error)
	ImageVolumes(ctx context.Context, ref string) ([]string, bool, error)
	VolumeMountpoint(ctx context.Context, name string) (string, map[string]string, error)
	RemoveUnusedVolume(ctx context.Context, name string) error
}

// OwnVolumeNames are the volumes Stackstead uses by name, which are never
// offered or removed even without its label: the restic cache (made before
// it had one), BuildKit's state and the web proxy's.
func OwnVolumeNames() []string {
	return []string{resticCache, builderVolume, ProxyServiceID + "-data", ProxyServiceID + "-config", ProxyServiceID + "-admin"}
}

var errNoVolumes = errors.New("this server's Docker cannot list its volumes")

// ImageFolders reads the folders s's image keeps and where s's data for
// them already is: its copies' anonymous volumes, and every anonymous
// volume no container mounts.
func (r *Reconciler) ImageFolders(ctx context.Context, s proto.DesiredService) (proto.ImageFolders, error) {
	d, ok := r.Driver.(volumeDriver)
	if !ok {
		return proto.ImageFolders{}, errNoVolumes
	}
	folders, found, err := d.ImageVolumes(ctx, s.Image)
	if err != nil {
		return proto.ImageFolders{}, err
	}
	if !found {
		return proto.ImageFolders{}, errors.New("the image " + s.Image + " is not on the server")
	}
	out := proto.ImageFolders{Folders: folders}
	if len(folders) == 0 {
		return out, nil
	}
	facts, err := d.VolumeFacts(ctx)
	if err != nil {
		return out, err
	}
	for _, m := range facts.Mounts {
		if m.Service == s.ID && proto.IsAnonVolume(m.Volume) {
			out.Copies = append(out.Copies, proto.AnonMount{Folder: m.Folder, Volume: m.Volume})
		}
	}
	sizes := r.volumeSizes(ctx)
	for _, v := range facts.Volumes {
		if proto.IsAnonVolume(v.Name) && len(v.MountedBy) == 0 {
			out.Unmounted = append(out.Unmounted, describe(v, sizes))
		}
	}
	return out, nil
}

// VolumeList lists every volume on the server and what uses it, and the
// folders each of images keeps.
func (r *Reconciler) VolumeList(ctx context.Context, images []string) (proto.VolumeList, error) {
	d, ok := r.Driver.(volumeDriver)
	if !ok {
		return proto.VolumeList{}, errNoVolumes
	}
	out := proto.VolumeList{At: r.Now().UTC(), Volumes: []proto.VolumeInfo{}, Leftovers: true}
	inService, stacks, err := r.swarmVolumes(ctx, d, &out)
	if err != nil {
		return out, err
	}
	facts, err := d.VolumeFacts(ctx)
	if err != nil {
		return out, err
	}
	for p := range facts.Projects {
		stacks[p] = true
	}
	for p := range stacks {
		out.Projects = append(out.Projects, p)
	}
	slices.Sort(out.Projects)
	sizes := r.volumeSizes(ctx)
	for _, v := range facts.Volumes {
		info := describe(v, sizes)
		info.InService = inService[v.Name]
		out.Volumes = append(out.Volumes, info)
	}
	for _, img := range images {
		folders, found, err := d.ImageVolumes(ctx, img)
		if err != nil {
			return out, err
		}
		out.Images = append(out.Images, proto.ImageKeeps{Image: img, Folders: folders, Unknown: !found})
	}
	return out, nil
}

// swarmVolumes reads the node's Swarm state into out and, on a manager, the
// volumes its services name. Anywhere else in a Swarm, ServicesUnread says
// why they could not be read.
func (r *Reconciler) swarmVolumes(ctx context.Context, d volumeDriver, out *proto.VolumeList) (vols, stacks map[string]bool, err error) {
	state, manager, err := d.SwarmState(ctx)
	if err != nil {
		return nil, nil, err
	}
	out.Swarm = cmp.Or(state, proto.SwarmInactive)
	if out.Swarm == proto.SwarmInactive {
		return map[string]bool{}, map[string]bool{}, nil
	}
	if out.Swarm != "active" {
		out.ServicesUnread = "its Swarm is " + out.Swarm
		return map[string]bool{}, map[string]bool{}, nil
	}
	if !manager {
		out.Worker = true
		out.ServicesUnread = "it is a Swarm worker"
		return map[string]bool{}, map[string]bool{}, nil
	}
	sctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	vols, stacks, err = d.ServiceVolumes(sctx)
	if err != nil {
		out.ServicesUnread = "could not read its Swarm services: " + err.Error()
		return map[string]bool{}, map[string]bool{}, nil
	}
	out.ServicesRead = true
	return vols, stacks, nil
}

// describe is one volume with its size (the last measure), when its folder
// last changed and a guess at what it holds.
func describe(v docker.VolumeFact, sizes map[string]int64) proto.VolumeInfo {
	info := proto.VolumeInfo{Name: v.Name, Labels: v.Labels, CreatedAt: v.CreatedAt.UTC(), MountedBy: v.MountedBy, Size: -1, Guess: "Unknown"}
	if n, ok := sizes[v.Name]; ok {
		info.Size = n
	}
	if v.Mountpoint == "" {
		return info
	}
	if st, err := os.Stat(v.Mountpoint); err == nil {
		info.Changed = st.ModTime().UTC()
	}
	if entries, err := os.ReadDir(v.Mountpoint); err == nil {
		info.Guess = guess(entries)
	}
	return info
}

// guess says what a volume holds from its marker files.
func guess(entries []fs.DirEntry) string {
	if len(entries) == 0 {
		return "Empty"
	}
	has := func(name string, dir bool) bool {
		return slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.Name() == name && e.IsDir() == dir })
	}
	switch {
	case has("PG_VERSION", false):
		return "PostgreSQL data"
	case has("ibdata1", false) || has("mysql", true):
		return "MySQL or MariaDB data"
	case has("dump.rdb", false) || slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return strings.HasPrefix(e.Name(), "appendonly") }):
		return "Redis or Valkey data"
	case has("WiredTiger", false):
		return "MongoDB data"
	}
	return "Files"
}

// volumeSizes are the volumes' last measured sizes. They are measured now
// only when they never were: on a server with much data that takes long, and
// the list waits for it (#2521).
func (r *Reconciler) volumeSizes(ctx context.Context) map[string]int64 {
	out := map[string]int64{}
	r.disk.mu.Lock()
	never := r.disk.volsAt.IsZero()
	r.disk.mu.Unlock()
	if never {
		if _, err := r.DiskReport(ctx); err != nil {
			return out
		}
	}
	r.disk.mu.Lock()
	defer r.disk.mu.Unlock()
	for _, v := range r.disk.use.Volumes {
		if v.Size >= 0 {
			out[v.Name] = v.Size
		}
	}
	return out
}

// VolumeRemoveUnused removes each volume in seen that the helper finds
// unused right before, without force, and says each result.
func (r *Reconciler) VolumeRemoveUnused(ctx context.Context, seen []proto.VolumeSeen) []proto.VolumeRemoved {
	out := make([]proto.VolumeRemoved, 0, len(seen))
	no := func(name, why string) { out = append(out, proto.VolumeRemoved{Name: name, Why: why}) }
	d, ok := r.Driver.(volumeDriver)
	if !ok {
		for _, s := range seen {
			no(s.Name, "this server's Docker cannot list its volumes")
		}
		return out
	}
	var list proto.VolumeList
	inService, _, err := r.swarmVolumes(ctx, d, &list)
	swarmWhy := ""
	switch {
	case err != nil:
		swarmWhy = "could not tell whether the server is in a Swarm"
	case list.Swarm != proto.SwarmInactive && !list.ServicesRead:
		swarmWhy = "the server is in a Swarm and its services could not be read (" + list.ServicesUnread + ")"
	}
	named := r.namedVolumes()
	own := OwnVolumeNames()
	for _, s := range seen {
		if swarmWhy != "" {
			no(s.Name, swarmWhy)
			continue
		}
		// A fresh container list for each volume: one started meanwhile counts.
		facts, err := d.VolumeFacts(ctx)
		if err != nil {
			no(s.Name, "could not list the server's containers")
			continue
		}
		i := slices.IndexFunc(facts.Volumes, func(v docker.VolumeFact) bool { return v.Name == s.Name })
		switch {
		case i < 0:
			no(s.Name, "it is already gone")
			continue
		case docker.Managed(facts.Volumes[i].Labels) && (!s.Left || facts.Volumes[i].Labels["stackstead.environment"] == ""):
			no(s.Name, "it is Stackstead's")
			continue
		case slices.Contains(own, s.Name):
			no(s.Name, "Stackstead uses it")
			continue
		case len(facts.Volumes[i].MountedBy) > 0:
			no(s.Name, "a container mounts it: "+strings.Join(facts.Volumes[i].MountedBy, ", "))
			continue
		case inService[s.Name]:
			no(s.Name, "a Swarm service names it")
			continue
		case named[s.Name]:
			no(s.Name, "a part, backup, restore or move names it")
			continue
		}
		size, ok := volumeSize(facts.Volumes[i].Mountpoint)
		if !ok {
			no(s.Name, "its folder could not be read to measure it again")
			continue
		}
		if size > s.Size {
			no(s.Name, "it grew since the list was made")
			continue
		}
		if err := d.RemoveUnusedVolume(ctx, s.Name); err != nil {
			no(s.Name, "Docker refused: "+err.Error())
			continue
		}
		out = append(out, proto.VolumeRemoved{Name: s.Name, Removed: true})
	}
	return out
}

// namedVolumes are the volumes the newest desired state names: every
// part's volumes (adopted ones among them) and the volumes it asks for.
func (r *Reconciler) namedVolumes() map[string]bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]bool{}
	for _, s := range r.desired.Services {
		for _, m := range s.Volumes {
			out[m.Volume] = true
		}
	}
	for _, v := range r.desired.Volumes {
		out[v.Name] = true
	}
	return out
}

// volumeSize measures a volume's files now, the way Docker does: regular
// files, each hard-linked file once. ok is false when it cannot be read.
func volumeSize(dir string) (int64, bool) {
	if dir == "" {
		return 0, false
	}
	if _, err := os.Stat(dir); err != nil {
		return 0, false
	}
	var n int64
	ok := true
	seen := map[uint64]bool{}
	_ = filepath.WalkDir(dir, func(_ string, e fs.DirEntry, err error) error {
		if err != nil {
			ok = false
			return nil //nolint:nilerr // recorded: the measure is incomplete
		}
		if !e.Type().IsRegular() {
			return nil
		}
		fi, err := e.Info()
		if err != nil {
			ok = false
			return nil //nolint:nilerr // recorded: the measure is incomplete
		}
		if ino, linked := hardLink(fi); linked {
			if seen[ino] {
				return nil
			}
			seen[ino] = true
		}
		n += fi.Size()
		return nil
	})
	return n, ok
}
