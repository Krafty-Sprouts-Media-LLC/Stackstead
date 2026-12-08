package docker

// What uses each volume on a server (#227, design 0018): the containers
// that mount it, running or stopped, the Swarm services that name it, and
// the folders an image keeps. It removes nothing but what RemoveVolume is
// asked to.

import (
	"context"
	"slices"
	"strings"
	"time"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/moby/moby/client"
)

// VolumeFact is one volume as Docker lists it, with what mounts it.
type VolumeFact struct {
	Name       string
	Labels     map[string]string
	CreatedAt  time.Time
	Mountpoint string
	MountedBy  []string // containers, running or stopped
}

// ContainerMount is a container that mounts a volume, and where.
type ContainerMount struct {
	Container string
	Service   string // its Stackstead part, when it has one
	Folder    string
	Volume    string
}

// VolumeFacts is every volume and every container mount on the server.
type VolumeFacts struct {
	Volumes []VolumeFact
	Mounts  []ContainerMount
	// Projects are the Compose projects and Swarm stacks any container,
	// running or stopped, carries the label of.
	Projects map[string]bool
}

// ProjectLabels name the app another tool made a container, service or
// volume for: a Compose project, or a Swarm stack (Dokploy's).
var ProjectLabels = []string{"com.docker.compose.project", "com.docker.stack.namespace"}

// ProjectOf is the app labels name, or "".
func ProjectOf(labels map[string]string) string {
	for _, k := range ProjectLabels {
		if v := labels[k]; v != "" {
			return v
		}
	}
	return ""
}

// VolumeFacts lists the server's volumes and every container's volume
// mounts, running or stopped.
func (d *Driver) VolumeFacts(ctx context.Context) (VolumeFacts, error) {
	vl, err := d.c.VolumeList(ctx, client.VolumeListOptions{})
	if err != nil {
		return VolumeFacts{}, err
	}
	cl, err := d.c.ContainerList(ctx, client.ContainerListOptions{All: true})
	if err != nil {
		return VolumeFacts{}, err
	}
	out := VolumeFacts{Projects: map[string]bool{}}
	by := map[string][]string{}
	for _, c := range cl.Items {
		if p := ProjectOf(c.Labels); p != "" {
			out.Projects[p] = true
		}
		name := c.ID
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		for _, m := range c.Mounts {
			if m.Type != mount.TypeVolume || m.Name == "" {
				continue
			}
			by[m.Name] = append(by[m.Name], name)
			out.Mounts = append(out.Mounts, ContainerMount{Container: name, Service: c.Labels[LabelService], Folder: m.Destination, Volume: m.Name})
		}
	}
	for _, v := range vl.Items {
		at, _ := time.Parse(time.RFC3339Nano, v.CreatedAt)
		out.Volumes = append(out.Volumes, VolumeFact{Name: v.Name, Labels: v.Labels, CreatedAt: at, Mountpoint: v.Mountpoint, MountedBy: by[v.Name]})
	}
	return out, nil
}

// SwarmState is the node's LocalNodeState and whether it is a manager.
func (d *Driver) SwarmState(ctx context.Context) (state string, manager bool, err error) {
	in, err := d.c.Info(ctx, client.InfoOptions{})
	if err != nil {
		return "", false, err
	}
	return string(in.Info.Swarm.LocalNodeState), in.Info.Swarm.ControlAvailable, nil
}

// ServiceVolumes are the volumes every Swarm service's spec names, and the
// stacks the services carry the label of. It needs a manager; elsewhere
// Docker refuses.
func (d *Driver) ServiceVolumes(ctx context.Context) (map[string]bool, map[string]bool, error) {
	sl, err := d.c.ServiceList(ctx, client.ServiceListOptions{})
	if err != nil {
		return nil, nil, err
	}
	out, projects := map[string]bool{}, map[string]bool{}
	for _, s := range sl.Items {
		if p := ProjectOf(s.Spec.Labels); p != "" {
			projects[p] = true
		}
		if s.Spec.TaskTemplate.ContainerSpec == nil {
			continue
		}
		for _, m := range s.Spec.TaskTemplate.ContainerSpec.Mounts {
			if m.Type == mount.TypeVolume && m.Source != "" {
				out[m.Source] = true
			}
		}
	}
	return out, projects, nil
}

// ImageVolumes are the folders an image keeps (its VOLUME lines), sorted.
// found is false when the server does not have the image.
func (d *Driver) ImageVolumes(ctx context.Context, ref string) (folders []string, found bool, err error) {
	in, err := d.c.ImageInspect(ctx, ref)
	if err != nil {
		if cerrdefs.IsNotFound(err) {
			return nil, false, nil
		}
		return nil, false, err
	}
	if in.Config != nil {
		for f := range in.Config.Volumes {
			folders = append(folders, f)
		}
	}
	slices.Sort(folders)
	return folders, true, nil
}

// VolumeMountpoint is where a volume's files are on the server.
func (d *Driver) VolumeMountpoint(ctx context.Context, name string) (string, map[string]string, error) {
	in, err := d.c.VolumeInspect(ctx, name, client.VolumeInspectOptions{})
	if err != nil {
		return "", nil, err
	}
	return in.Volume.Mountpoint, in.Volume.Labels, nil
}

// RemoveUnusedVolume removes a volume without force: Docker refuses one in
// use.
func (d *Driver) RemoveUnusedVolume(ctx context.Context, name string) error {
	_, err := d.c.VolumeRemove(ctx, name, client.VolumeRemoveOptions{Force: false})
	return err
}

// VolumeHolder is a container, running or stopped, that mounts a volume.
// "Holds" is used two ways (#1442 item 7). Every container that mounts the
// volume is listed, stopped ones too, as it keeps its image and is a way
// back. A holder is Running, and so blocks an import or a move from
// copying the volume, only while it holds the files in use: see
// holdsFilesInUse.
type VolumeHolder struct {
	Name    string
	ImageID string // the image it was made from, by ID: Docker keeps it while the container is there
	Running bool   // holds the files in use now (holdsFilesInUse)
	Created int64  // Unix seconds
	OneOff  bool   // one of the helper's own short-lived containers
}

// VolumeHolders are the containers, running or stopped, that mount the
// volume name, newest first.
func (d *Driver) VolumeHolders(ctx context.Context, name string) ([]VolumeHolder, error) {
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("volume", name)})
	if err != nil {
		return nil, err
	}
	out := make([]VolumeHolder, 0, len(res.Items))
	for _, c := range res.Items {
		h := VolumeHolder{ImageID: c.ImageID, Running: holdsFilesInUse(c.State),
			Created: c.Created, OneOff: c.Labels[LabelOneOff] == "true"}
		if len(c.Names) > 0 {
			h.Name = strings.TrimPrefix(c.Names[0], "/")
		}
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b VolumeHolder) int { return int(b.Created - a.Created) })
	return out, nil
}

// holdsFilesInUse says whether a container in this state may be using its
// volumes' files: running, restarting (Docker starts it again by itself) or
// paused (frozen, not gone). A container that is created, exited, dead or
// being removed does not count, even though it still mounts the volume: its
// files are not changing, so a copy of them is consistent. A created one
// could be started during a copy; this check does not stop that.
func holdsFilesInUse(state container.ContainerState) bool {
	return state == container.StateRunning || state == container.StateRestarting || state == container.StatePaused
}
