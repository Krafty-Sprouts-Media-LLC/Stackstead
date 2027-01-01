// What fills a server's disk, as last measured (#2521), and what one app
// takes and how it grew (#2524). Looking at it never waits for a measure: the
// last one is shown at once, and a new one runs behind it.
package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/diskuse"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// diskFirstWait is how long the first look at a server waits for its first
// measure, which a small server ends in a moment.
const diskFirstWait = 8 * time.Second

// diskError says why a measure failed.
func diskError(err error) error {
	switch {
	case errors.Is(err, diskuse.ErrTooOld) || strings.Contains(err.Error(), diskuse.ErrTooOld.Error()):
		return errDiskOld
	case strings.Contains(err.Error(), "not connected"):
		return errDiskAway
	}
	return invalid("The disk could not be measured: " + err.Error())
}

// lastDisk is a server's last measure, with a new one started when it is no
// longer fresh. fresh waits for a new one (the list Clear acts on). measuring
// says one is under way. An error is given only with nothing to show.
func (s *server) lastDisk(ctx context.Context, server uuid.UUID, fresh bool) (last diskuse.Last, measuring bool, err error) {
	last, _, err = diskuse.Read(ctx, s.Pool, server)
	if err != nil {
		return last, false, err
	}
	now := s.Now()
	stale := last.At == nil || now.Sub(*last.At) >= diskuse.Fresh || now.Before(*last.At)
	// One that just failed is not asked again by each look.
	waits := last.Error != "" && now.Sub(last.TriedAt) < 2*time.Minute && last.At != nil
	if fresh || stale && !waits {
		done, errOf := s.Disk.Start(server)
		wait := time.Duration(0)
		switch {
		case fresh:
			wait = proto.DiskJobTimeout
		case last.At == nil:
			wait = diskFirstWait
		}
		if wait > 0 {
			t := time.NewTimer(wait)
			defer t.Stop()
			select {
			case <-done:
				if err := errOf(); err != nil && (fresh || last.At == nil) {
					return last, false, diskError(err)
				}
				if last, _, err = diskuse.Read(ctx, s.Pool, server); err != nil {
					return last, false, err
				}
			case <-t.C:
			case <-ctx.Done():
				return last, false, ctx.Err()
			}
		}
	}
	return last, s.Disk.Measuring(server), nil
}

// appStorage is what one copy of an app keeps on its server's disk, by part,
// how it grew, and each day's total for a month.
func (s *server) appStorage(w http.ResponseWriter, r *http.Request) {
	ctx, ws := r.Context(), workspaceFrom(r)
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	env, err := projects.GetEnvironment(ctx, s.Pool, actorFrom(r), ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if s.Disk == nil {
		WriteError(w, errDiskNoJobs, s.Logf)
		return
	}
	last, measuring, err := s.lastDisk(ctx, env.ServerID, false)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	svcs, err := services.InEnvironment(ctx, s.Pool, ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	before, err := diskuse.ReadBefore(ctx, s.Pool, env.ServerID, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	partOf, whatOf := map[string]string{}, map[string]string{}
	for _, v := range volumesOf(svcs) {
		partOf[v.Name], whatOf[v.Name] = v.Part, v.What
	}
	names := map[string]string{}
	for _, x := range svcs {
		names[x.ID.String()] = x.Name
	}
	items := []diskThing{}
	var total int64
	zero := int64(0)
	grew := diskuse.Grew{Day: &zero, Week: &zero, Month: &zero}
	for _, d := range last.Report.Data {
		if d.Environment != id.String() {
			continue
		}
		t := diskThing{Name: d.Volume, Bytes: d.Bytes, Grew: before.Of(diskuse.Thing(d), d.Bytes)}
		switch {
		case d.Service != "":
			t.Part, t.What, t.Outside = names[d.Service], "Files outside its volumes", true
		case d.Restore != "":
			t.Part, t.What = "A restore’s copy", d.Volume
		default:
			t.Part, t.What = partOf[d.Volume], whatOf[d.Volume]
			if t.What == "" {
				t.What = d.Volume
			}
		}
		total += d.Bytes
		grew = grew.Add(t.Grew)
		items = append(items, t)
	}
	type dayTotal struct {
		Day   string `json:"day"`
		Bytes int64  `json:"bytes"`
	}
	days := []dayTotal{}
	rows, err := s.Pool.Query(ctx, `select to_char(day, 'YYYY-MM-DD'), sum(bytes)::bigint from disk_days
		where environment_id = $1 and server_id = $2 and day > $3::date - 31 group by day order by day`, id, env.ServerID, s.Now().UTC().Format(time.DateOnly))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var d dayTotal
		if err := rows.Scan(&d.Day, &d.Bytes); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		days = append(days, d)
	}
	if err := rows.Err(); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"at": last.At, "measuring": measuring, "bytes": total, "grew": grew, "items": items, "days": days})
}
