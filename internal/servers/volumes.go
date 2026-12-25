// Volumes nothing uses on a server (#227, design 0018, part 3): the list
// the server's Overview shows, Keep (for good, until undone) and Remove,
// which removes each chosen volume only after the control server and then
// the helper find it unused again, right before.
package servers

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// VolumesView is a server's volumes as its Overview shows them.
type VolumesView struct {
	At time.Time `json:"at"`
	// Unused are offered with Keep and Remove; Held may be a stopped
	// part's data and have no Remove; Kept were marked Keep.
	Unused []UnusedVolume `json:"unused"`
	Held   []UnusedVolume `json:"held"`
	Kept   []UnusedVolume `json:"kept"`
	// Blocked says why nothing is offered on this server (it may be in a
	// Swarm whose services cannot be read); NothingMounts is then the size
	// of the volumes no container mounts.
	Blocked       string `json:"blocked,omitempty"`
	NothingMounts int64  `json:"nothingMounts,omitempty"`
}

// UnusedVolume is one volume on the list.
type UnusedVolume struct {
	Name      string            `json:"name"`
	Size      int64             `json:"size"` // -1 when unknown
	Guess     string            `json:"guess"`
	CreatedAt time.Time         `json:"createdAt"`
	Changed   *time.Time        `json:"changed,omitempty"`
	Labels    map[string]string `json:"labels,omitempty"`
	// App is the other tool's app its labels name (a Compose project or a
	// Swarm stack); Stopped says Stackstead knows that app runs nothing here.
	App     string `json:"app,omitempty"`
	Stopped bool   `json:"stopped,omitempty"`
	// Held says whose data it may be ("may be shop-db's data, stopped
	// since 2 Oct").
	Held string `json:"held,omitempty"`
	// Left says which deleted or moved app left it ("left by Blog, deleted
	// 20 Dec"): Stackstead's own volume, which no app here has any more.
	Left string `json:"left,omitempty"`
	// Removable is false when its size or folder could not be read: the
	// helper could not check it again.
	Removable bool `json:"removable"`
}

// Total is the size of the volumes offered.
func (v VolumesView) Total() int64 {
	var n int64
	for _, x := range v.Unused {
		n += max(x.Size, 0)
	}
	return n
}

// maxRemoveVolumes is the most volumes one removal may name.
const maxRemoveVolumes = 200

// removeVolumesWait is how long the control server waits for a helper to
// remove volumes before it records that it could not.
const removeVolumesWait = 15 * time.Minute

// registerVolumes adds server.volumes.keep and server.volumes.remove.
func registerVolumes(reg *actions.Registry, d ActionDeps) {
	reg.Register(actions.Definition{
		Name: "server.volumes.keep", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServerID uuid.UUID
				Name     string
				Keep     bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := getIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if in.Name == "" || len(in.Name) > 255 {
				return actions.Result{}, actions.Invalid("Name the volume to keep.")
			}
			summary := "Kept the volume " + in.Name + " on " + s.Name + ": it leaves the list of volumes nothing uses."
			if in.Keep {
				var by *uuid.UUID
				if c.Actor.UserID != uuid.Nil {
					by = &c.Actor.UserID
				}
				if _, err := tx.Exec(ctx, `insert into kept_volumes (server_id, name, kept_by) values ($1, $2, $3) on conflict do nothing`, s.ID, in.Name, by); err != nil {
					return actions.Result{}, err
				}
			} else {
				if _, err := tx.Exec(ctx, `delete from kept_volumes where server_id = $1 and name = $2`, s.ID, in.Name); err != nil {
					return actions.Result{}, err
				}
				summary = "Put the volume " + in.Name + " on " + s.Name + " back on the list of volumes nothing uses."
			}
			return actions.Result{Output: map[string]any{"kept": in.Keep},
				Activity: activity.Entry{Summary: summary, TargetKind: "server", TargetID: s.ID.String()}}, nil
		},
	})
	const name = "server.volumes.remove"
	reg.Register(actions.Definition{
		Name: name, Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServerID uuid.UUID
				Volumes  []proto.VolumeSeen
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := getIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if len(in.Volumes) == 0 {
				return actions.Result{}, actions.Invalid("Choose at least one volume to remove.")
			}
			if len(in.Volumes) > maxRemoveVolumes {
				return actions.Result{}, actions.Invalid("At most " + strconv.Itoa(maxRemoveVolumes) + " volumes can be removed at once.")
			}
			var seen []proto.VolumeSeen
			for _, v := range in.Volumes {
				v.Left = false // the control server says, never the caller
				if v.Name == "" || v.Size < 0 {
					return actions.Result{}, actions.Invalid("Each volume to remove needs its name and the size you saw.")
				}
				if !slices.ContainsFunc(seen, func(x proto.VolumeSeen) bool { return x.Name == v.Name }) {
					seen = append(seen, v)
				}
			}
			// Never queued for later: the helper must be there to check
			// each volume again right before it goes.
			if d.UnusedVolumes == nil || d.RemoveVolumes == nil || d.Connected == nil || !d.Connected(s.ID) {
				return actions.Result{}, actions.Invalid(s.Name + "'s helper is offline; try again when it is back.")
			}
			return actions.Result{
				Output: map[string]any{"removing": true},
				Activity: activity.Entry{
					Summary:    "Started removing " + countOf(float64(len(seen)), "volume") + " nothing uses on " + s.Name + ": " + volumeNames(seen) + ".",
					TargetKind: "server", TargetID: s.ID.String(),
				},
				AfterCommit: func() { go d.removeVolumes(name, c, s, seen) },
			}, nil
		},
	})
}

// volumeNames lists volumes with the size the person saw.
func volumeNames(vs []proto.VolumeSeen) string {
	var out []string
	for _, v := range vs {
		out = append(out, shortVolume(v.Name)+" ("+sizeOf(v.Size)+")")
	}
	return strings.Join(out, ", ")
}

// shortVolume is a volume's name as people read it: an anonymous one's
// first 12 characters.
func shortVolume(name string) string {
	if proto.IsAnonVolume(name) {
		return name[:12] + "…"
	}
	return name
}

// removeVolumes runs the unused test again, fresh, drops any volume no
// longer unused, has s's helper remove the rest (checking each again), and
// records one line per volume.
func (d ActionDeps) removeVolumes(name string, c actions.Call, s Server, seen []proto.VolumeSeen) {
	ctx, cancel := context.WithTimeout(context.Background(), removeVolumesWait)
	defer cancel()
	record := func(summary string) {
		e := actions.Followup(name, c, activity.Entry{Summary: summary, TargetKind: "server", TargetID: s.ID.String()})
		// Nothing is left to tell if even this fails: the helper's own log has it.
		_ = activity.Insert(context.WithoutCancel(ctx), d.Store.pool, e)
	}
	view, err := d.UnusedVolumes(ctx, s.ID)
	if err == nil && view.Blocked != "" {
		err = fmt.Errorf("%s", strings.TrimSuffix(view.Blocked, "."))
	}
	if err != nil {
		record("Removed no volumes on " + s.Name + ": could not check them again (" + strings.TrimSuffix(err.Error(), ".") + ").")
		return
	}
	var send []proto.VolumeSeen
	for _, v := range seen {
		i := slices.IndexFunc(view.Unused, func(u UnusedVolume) bool { return u.Name == v.Name })
		switch {
		case i < 0:
			record("Did not remove the volume " + shortVolume(v.Name) + " on " + s.Name + ": it is no longer one nothing uses.")
		case !view.Unused[i].Removable:
			record("Did not remove the volume " + shortVolume(v.Name) + " on " + s.Name + ": its size could not be checked again.")
		default:
			v.Left = view.Unused[i].Left != ""
			send = append(send, v)
		}
	}
	if len(send) == 0 {
		return
	}
	out, err := d.RemoveVolumes(ctx, s.ID, send)
	if err != nil {
		record("Removed no volumes on " + s.Name + ": " + strings.TrimSuffix(err.Error(), ".") + ".")
		return
	}
	sizes := map[string]int64{}
	for _, v := range send {
		sizes[v.Name] = v.Size
	}
	for _, r := range out {
		if r.Removed {
			record("Removed the volume " + shortVolume(r.Name) + " (" + sizeOf(sizes[r.Name]) + ") on " + s.Name + ".")
		} else {
			record("Did not remove the volume " + shortVolume(r.Name) + " on " + s.Name + ": " + shortReason(strings.TrimSuffix(r.Why, ".")) + ".")
		}
	}
}
