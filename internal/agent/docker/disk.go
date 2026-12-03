// What Docker keeps on a server's disk (#845): every image with its size and
// how many containers use it, every volume with its size and labels, every
// container with what it wrote beside its image and its log file, and the
// build cache. One `docker system df -v`, then one inspect per container for
// its log file. It removes nothing.
package docker

import (
	"context"
	"errors"
	"os"
	"strings"

	cerrdefs "github.com/containerd/errdefs"
	"github.com/moby/moby/client"
)

// DiskImage is one image on the server.
type DiskImage struct {
	ID string
	// Refs are its tags and digests ("ghcr.io/a/b:v2", "ghcr.io/a/b@sha256:…").
	Refs []string
	// Size is all of its layers; Unique is what removing it alone gives back
	// (its layers no other image shares).
	Size, Unique int64
	// Containers is how many containers, running or stopped, use it; -1 when
	// Docker did not say.
	Containers int64
}

// DiskVolume is one volume on the server.
type DiskVolume struct {
	Name   string
	Labels map[string]string
	Size   int64 // -1 when Docker did not measure it
}

// DiskContainer is one container on the server.
type DiskContainer struct {
	Name    string
	ImageID string
	Labels  map[string]string
	// Written is what it wrote beside its image; Log is its log file.
	Written, Log int64
}

// DiskUse is what Docker keeps on the disk.
type DiskUse struct {
	Images     []DiskImage
	Volumes    []DiskVolume
	Containers []DiskContainer
	BuildCache int64
	// ImagesTotal is every image layer once, however many images share it.
	ImagesTotal int64
}

// Managed says whether labels are Stackstead's.
func Managed(labels map[string]string) bool { return labels[LabelManaged] == "true" }

// DiskUse measures what Docker keeps; volumes' sizes only when asked, since
// Docker sizes a volume by walking its files, which is slow for a big
// database. Without, Volumes lists their names with Size -1. Callers bound ctx.
func (d *Driver) DiskUse(ctx context.Context, volumes bool) (DiskUse, error) {
	du, err := d.c.DiskUsage(ctx, client.DiskUsageOptions{Containers: true, Images: true, Volumes: volumes, BuildCache: true, Verbose: true})
	if err != nil {
		return DiskUse{}, err
	}
	var out DiskUse
	for _, i := range du.Images.Items {
		refs := append(append([]string{}, i.RepoTags...), i.RepoDigests...)
		refs = slicesWithout(refs, "<none>:<none>", "<none>@<none>")
		unique := i.Size
		if i.SharedSize > 0 {
			unique = i.Size - i.SharedSize
		}
		out.Images = append(out.Images, DiskImage{ID: i.ID, Refs: refs, Size: i.Size, Unique: unique, Containers: i.Containers})
	}
	for _, v := range du.Volumes.Items {
		size := int64(-1)
		if v.UsageData != nil {
			size = v.UsageData.Size
		}
		out.Volumes = append(out.Volumes, DiskVolume{Name: v.Name, Labels: v.Labels, Size: size})
	}
	if !volumes {
		// Their names only, which Docker lists without walking their files,
		// so a caller can tell a volume made or removed since it sized them.
		vl, err := d.c.VolumeList(ctx, client.VolumeListOptions{})
		if err != nil {
			return DiskUse{}, err
		}
		out.Volumes = nil
		for _, v := range vl.Items {
			out.Volumes = append(out.Volumes, DiskVolume{Name: v.Name, Labels: v.Labels, Size: -1})
		}
	}
	for _, c := range du.Containers.Items {
		dc := DiskContainer{ImageID: c.ImageID, Labels: c.Labels, Written: c.SizeRw}
		if len(c.Names) > 0 {
			dc.Name = strings.TrimPrefix(c.Names[0], "/")
		}
		if in, err := d.c.ContainerInspect(ctx, c.ID, client.ContainerInspectOptions{}); err == nil && in.Container.LogPath != "" {
			if st, err := os.Stat(in.Container.LogPath); err == nil {
				dc.Log = st.Size()
			}
		}
		out.Containers = append(out.Containers, dc)
	}
	out.BuildCache = du.BuildCache.TotalSize
	out.ImagesTotal = du.Images.TotalSize
	return out, nil
}

// RemoveImageID removes one image by its id, only if no container uses it
// (Docker refuses otherwise) and without removing its parents' other names.
func (d *Driver) RemoveImageID(ctx context.Context, id string) error {
	_, err := d.c.ImageRemove(ctx, id, client.ImageRemoveOptions{Force: false, PruneChildren: true})
	if cerrdefs.IsNotFound(err) {
		return ErrImageGone
	}
	return err
}

// ErrImageGone says the image was already gone: what was asked for is done.
var ErrImageGone = errors.New("the image is already gone")

func slicesWithout(s []string, drop ...string) []string {
	out := s[:0]
	for _, x := range s {
		keep := true
		for _, d := range drop {
			if x == d {
				keep = false
			}
		}
		if keep {
			out = append(out, x)
		}
	}
	return out
}
