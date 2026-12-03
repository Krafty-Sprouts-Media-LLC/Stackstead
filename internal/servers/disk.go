// Clearing the images nothing uses on a server (#845). The action takes only
// image ids, from the list the person saw; the helper looks again at each one
// and removes it only if nothing needs it then. Volumes are never removed.
package servers

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// imageID is the only kind of name a clear accepts: a full image id.
var imageID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// maxClearImages is the most images one clear may name.
const maxClearImages = 1000

// clearDiskWait is how long the control server waits for a helper to clear
// images before it records that it could not.
const clearDiskWait = 10 * time.Minute

// registerClearDisk adds server.clear_unused_images. The action answers at
// once and the helper removes the images in the background; a second
// Activity record says what that removed and what it kept.
func registerClearDisk(reg *actions.Registry, d ActionDeps) {
	const name = "server.clear_unused_images"
	reg.Register(actions.Definition{
		Name: name, Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServerID uuid.UUID
				Images   []string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := getIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if len(in.Images) == 0 {
				return actions.Result{}, actions.Invalid("Choose at least one image to remove.")
			}
			if len(in.Images) > maxClearImages {
				return actions.Result{}, actions.Invalid("At most " + strconv.Itoa(maxClearImages) + " images can be removed at once.")
			}
			var ids []string
			for _, id := range in.Images {
				if !imageID.MatchString(id) {
					return actions.Result{}, actions.Invalid("Only images can be cleared, by their id. Volumes and named images are never removed.")
				}
				if !slices.Contains(ids, id) {
					ids = append(ids, id)
				}
			}
			if d.ClearDisk == nil || d.Connected == nil || !d.Connected(s.ID) {
				return actions.Result{}, actions.Invalid(s.Name + " is not connected, so nothing can be cleared now. Try again once its helper is back.")
			}
			return actions.Result{
				Output: map[string]any{"clearing": true},
				Activity: activity.Entry{
					Summary:    "Started removing " + countOf(float64(len(ids)), "image") + " nothing uses on " + s.Name + ".",
					TargetKind: "server", TargetID: s.ID.String(),
				},
				AfterCommit: func() { go d.clearDisk(name, c, s, ids) },
			}, nil
		},
	})
}

// clearDisk has s's helper remove ids and records how it went.
func (d ActionDeps) clearDisk(name string, c actions.Call, s Server, ids []string) {
	ctx, cancel := context.WithTimeout(context.Background(), clearDiskWait)
	defer cancel()
	out, err := d.ClearDisk(ctx, s.ID, ids)
	summary, detail := clearedRecord(s.Name, out, err)
	e := actions.Followup(name, c, activity.Entry{Summary: summary, Detail: detail, TargetKind: "server", TargetID: s.ID.String()})
	// Nothing is left to tell if even this fails: the helper's own log has it.
	_ = activity.Insert(context.WithoutCancel(ctx), d.Store.pool, e)
}

// clearedRecord says in one line what a clear on server did, and keeps, as
// the record's detail, every image it removed and why it kept each other one.
func clearedRecord(server string, out proto.DiskCleared, err error) (string, map[string]any) {
	if err != nil {
		return "Could not remove unused images on " + server + ": " + strings.TrimSuffix(err.Error(), ".") + ".", nil
	}
	// A reason can carry Docker's own error: kept short (#845 review).
	kept := make([]proto.DiskKept, 0, len(out.Kept))
	for _, k := range out.Kept {
		kept = append(kept, proto.DiskKept{ID: k.ID, Why: shortReason(k.Why)})
	}
	out.Kept = kept
	return clearedSummary(server, out), map[string]any{"removed": out.Removed, "kept": out.Kept}
}

// shortReason cuts a reason to at most 200 characters.
func shortReason(why string) string {
	if r := []rune(why); len(r) > 200 {
		return string(r[:199]) + "…"
	}
	return why
}

// clearedSummary says in one line what a clear on server did.
func clearedSummary(server string, out proto.DiskCleared) string {
	var freed int64
	var names []string
	for _, x := range out.Removed {
		freed += x.Bytes
		if len(names) < 5 {
			names = append(names, x.Name)
		}
	}
	summary := "Removed nothing on " + server + "."
	if len(out.Removed) > 0 {
		used := countOf(float64(len(out.Removed)), "image") + " nothing used on " + server
		summary = "Removed " + used + " (" + sizeOf(freed) + "): " + strings.Join(names, ", ")
		if more := len(out.Removed) - len(names); more > 0 {
			summary += " and " + strconv.Itoa(more) + " more"
		}
		summary += "."
	}
	if len(out.Kept) > 0 {
		// Kept for many reasons (in use again, not Stackstead's, refused):
		// the first three say theirs here, and the detail keeps every one.
		var why []string
		for _, k := range out.Kept[:min(3, len(out.Kept))] {
			why = append(why, strings.TrimSuffix(k.Why, "."))
		}
		summary += " Kept " + strconv.Itoa(len(out.Kept)) + ": " + strings.Join(why, "; ")
		if more := len(out.Kept) - len(why); more > 0 {
			summary += "; and " + strconv.Itoa(more) + " more, each with its reason in this record's detail"
		}
		summary += "."
	}
	return summary
}
