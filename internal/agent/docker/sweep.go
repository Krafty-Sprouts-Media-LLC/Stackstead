package docker

// Clearing up after one-off containers (#2491). Exec and RunOnce remove
// their own when they end, but not when the helper stops or updates while
// one runs, or when Docker does not answer at that moment. What is left is
// stopped, unseen, and still mounts its volumes: three such runs held a
// deleted app's 24 GB.

import (
	"context"
	"errors"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

// SweptAfter is how long ago a one-off container must have ended (or been
// made, when it never started) before the sweep takes it: whoever ran it
// reads its output and removes it within seconds. Another process of the
// helper may have made it, so what runs is told by time and not by memory.
const SweptAfter = 10 * time.Minute

// neverStartedAfter is the same for one that was made and never started.
const neverStartedAfter = time.Hour

// SweepOneOffs removes the one-off containers that ended before now less
// SweptAfter, with their anonymous volumes; named volumes stay. One that
// still runs is left alone, and so are the SFTP containers, which have their
// own keeper. It returns how many it removed.
func (d *Driver) SweepOneOffs(ctx context.Context, now time.Time) (int, error) {
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{All: true,
		Filters: client.Filters{}.Add("label", LabelManaged+"=true").Add("label", LabelOneOff+"=true")})
	if err != nil {
		return 0, err
	}
	n := 0
	var errs []error
	for _, c := range res.Items {
		if c.Labels[LabelSFTP] != "" || holdsFilesInUse(c.State) {
			continue
		}
		in, err := d.c.ContainerInspect(ctx, c.ID, client.ContainerInspectOptions{})
		if err != nil {
			continue // it went by itself, most likely
		}
		st := in.Container.State
		if st == nil || holdsFilesInUse(st.Status) || !endedBefore(st, time.Unix(c.Created, 0), now) {
			continue
		}
		// Not forced: one started again since is kept.
		if _, err := d.c.ContainerRemove(ctx, c.ID, client.ContainerRemoveOptions{RemoveVolumes: true}); err != nil {
			errs = append(errs, err)
			continue
		}
		n++
	}
	return n, errors.Join(errs...)
}

// endedBefore says whether a container that does not run ended long enough
// before now to be nobody's any more.
func endedBefore(st *container.State, created, now time.Time) bool {
	ended, err := time.Parse(time.RFC3339Nano, st.FinishedAt)
	if err != nil || ended.Year() < 2000 { // Docker's zero time: it never ran
		return now.Sub(created) > neverStartedAfter
	}
	return now.Sub(ended) > SweptAfter
}
