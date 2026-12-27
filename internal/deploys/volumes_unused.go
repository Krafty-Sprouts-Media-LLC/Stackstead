package deploys

// Volumes nothing uses on a server (#227, design 0018, part 3): the
// helper's list of every volume, sorted by what Stackstead knows. A volume
// is offered only when no container mounts it and no Swarm service names
// it, it is not Stackstead's (by its label or a name Stackstead uses) unless
// a deleted or moved app left it (leftBy),
// nothing Stackstead keeps names it, it is not held back as maybe a stopped
// part's data, and nobody marked it Keep. Any lookup that fails offers
// nothing: an unknown answer is never read as unused.

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ownVolumeNames are the volumes Stackstead uses by name, offered never,
// even without its label (agent.OwnVolumeNames).
var ownVolumeNames = []string{"stackstead-restic-cache", "stackstead-buildkit", "stackstead-proxy-data", "stackstead-proxy-config", "stackstead-proxy-admin"}

// OwnVolume says whether a volume is one Stackstead itself uses.
func OwnVolume(name string) bool { return slices.Contains(ownVolumeNames, name) }

// managedVolume says whether labels are Stackstead's (docker.LabelManaged).
func managedVolume(labels map[string]string) bool { return labels["stackstead.managed"] == "true" }

// projectOf is the other tool's app labels name: a Compose project or a
// Swarm stack (docker.ProjectOf).
func projectOf(labels map[string]string) string {
	return cmp.Or(labels["com.docker.compose.project"], labels["com.docker.stack.namespace"])
}

// UnusedVolumes lists a server's volumes nothing uses, freshly.
func (e *Engine) UnusedVolumes(ctx context.Context, serverID uuid.UUID) (servers.VolumesView, error) {
	o, err := loadOwners(ctx, e.d.Pool, serverID)
	if err != nil {
		return servers.VolumesView{}, err
	}
	res, err := e.job(ctx, serverID, proto.Job{ID: uuid.NewString(), Kind: proto.JobVolumeList, VolumeImages: o.stoppedImages(), Timeout: proto.DiskJobTimeout})
	if err != nil {
		return servers.VolumesView{}, err
	}
	if !res.OK || res.VolumeList == nil {
		return servers.VolumesView{}, errors.New(cmp.Or(res.Message, "the helper could not list the volumes"))
	}
	var name string
	if err := e.d.Pool.QueryRow(ctx, `select name from servers where id = $1`, serverID).Scan(&name); err != nil {
		return servers.VolumesView{}, err
	}
	named, err := o.namedBy(ctx, e.d.Pool, res.VolumeList.Volumes)
	if err != nil {
		return servers.VolumesView{}, err
	}
	kept := map[string]bool{}
	rows, err := e.d.Pool.Query(ctx, `select name from kept_volumes where server_id = $1`, serverID)
	if err != nil {
		return servers.VolumesView{}, err
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return servers.VolumesView{}, err
		}
		kept[n] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return servers.VolumesView{}, err
	}
	left, err := leftBy(ctx, e.d.Pool, serverID, res.VolumeList.Volumes)
	if err != nil {
		return servers.VolumesView{}, err
	}
	return sortVolumes(name, *res.VolumeList, o, named, kept, left), nil
}

// sortVolumes puts each volume the helper listed where the panel shows it.
func sortVolumes(server string, l proto.VolumeList, o volumeOwners, named map[string]string, kept map[string]bool, left map[string]string) servers.VolumesView {
	view := servers.VolumesView{At: l.At, Unused: []servers.UnusedVolume{}, Held: []servers.UnusedVolume{}, Kept: []servers.UnusedVolume{}}
	if why := swarmBlock(server, l); why != "" {
		view.Blocked = why
		for _, v := range l.Volumes {
			if len(v.MountedBy) == 0 && v.Size > 0 && !managedVolume(v.Labels) {
				view.NothingMounts += v.Size
			}
		}
		return view
	}
	images := map[string]proto.ImageKeeps{}
	for _, k := range l.Images {
		images[k.Image] = k
	}
	running := map[string]bool{}
	for _, p := range l.Projects {
		running[p] = true
	}
	for _, v := range l.Volumes {
		if v.InService || managedVolume(v.Labels) && left[v.Name] == "" || slices.Contains(ownVolumeNames, v.Name) {
			continue
		}
		why, isNamed := named[v.Name]
		if left[v.Name] == "" && (len(v.MountedBy) > 0 || isNamed) {
			continue
		}
		u := servers.UnusedVolume{Name: v.Name, Size: v.Size, Guess: v.Guess, CreatedAt: v.CreatedAt, Labels: v.Labels,
			Left: left[v.Name], Removable: v.Size >= 0 && v.Guess != "Unknown"}
		if u.Left != "" && !l.Leftovers {
			continue // an older helper would refuse it: offered once it has updated
		}
		// What an app left is never passed over in silence (#2491): it is
		// offered, or held back with the reason.
		if held := leftoverHeld(v, why, isNamed); u.Left != "" && held != "" {
			u.Held, u.Removable = held, false
			view.Held = append(view.Held, u)
			continue
		}
		if !v.Changed.IsZero() {
			at := v.Changed
			u.Changed = &at
		}
		if app := projectOf(v.Labels); app != "" {
			u.App, u.Stopped = app, !running[app]
		}
		if hs := o.heldBy(v, images); len(hs) > 0 {
			var words []string
			for _, h := range hs {
				words = append(words, h.words())
			}
			u.Held = strings.Join(words, "; ")
			u.Removable = false
			view.Held = append(view.Held, u)
			continue
		}
		if kept[v.Name] {
			view.Kept = append(view.Kept, u)
			continue
		}
		view.Unused = append(view.Unused, u)
	}
	largest := func(a, b servers.UnusedVolume) int {
		return cmp.Or(cmp.Compare(b.Size, a.Size), strings.Compare(a.Name, b.Name))
	}
	slices.SortFunc(view.Unused, largest)
	slices.SortFunc(view.Held, largest)
	slices.SortFunc(view.Kept, largest)
	return view
}

// leftoverHeld says what still holds back a volume a deleted or moved app
// left, or "".
func leftoverHeld(v proto.VolumeInfo, why string, isNamed bool) string {
	switch {
	case len(v.MountedBy) == 1:
		return "the container " + v.MountedBy[0] + " still uses it"
	case len(v.MountedBy) > 1:
		return fmt.Sprintf("%d containers still use it: %s", len(v.MountedBy), strings.Join(v.MountedBy, ", "))
	case isNamed && !overForLeft(why):
		return why + " still uses it"
	}
	return ""
}

// swarmBlock says why nothing is offered on a server that may be in a
// Swarm whose services could not be read, or "".
func swarmBlock(server string, l proto.VolumeList) string {
	if l.Swarm == proto.SwarmInactive || l.ServicesRead {
		return ""
	}
	why := "Stackstead could not read " + server + "'s Swarm services"
	switch {
	case l.Worker:
		why = server + " is a Swarm worker"
	case l.Swarm == "locked":
		why = server + " is in a Swarm that is locked"
	case l.Swarm == "pending":
		why = server + " is still joining its Swarm"
	case l.Swarm == "error":
		why = server + " is in a Swarm that reports an error"
	}
	return why + ", so Stackstead cannot see which volumes its services use. Nothing is offered for removal here."
}

// RemoveVolumes has a server's helper remove the given volumes, each only
// if it finds it unused again right before.
func (e *Engine) RemoveVolumes(ctx context.Context, serverID uuid.UUID, vols []proto.VolumeSeen) ([]proto.VolumeRemoved, error) {
	res, err := e.job(ctx, serverID, proto.Job{ID: uuid.NewString(), Kind: proto.JobVolumeRemoveUnused, VolumeRemove: vols, Timeout: proto.DiskJobTimeout})
	if err != nil {
		return nil, err
	}
	if !res.OK {
		return nil, errors.New(res.Message) // the helper's own sentence
	}
	return res.VolumesRemoved, nil
}
