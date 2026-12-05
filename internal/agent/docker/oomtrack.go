package docker

// What the helper's out-of-memory watch needs from Docker (#306, design
// 0016): every running Stackstead container with its main process, so its
// cgroup can be found, and when Docker last said one ran out of memory.

import (
	"context"
	"strings"
	"time"

	"github.com/moby/moby/client"
)

// Running is one running Stackstead container: a part's copy, a release
// step or scheduled run (ServiceID set, OneOff), one of Stackstead's own
// jobs (Job set), the builder or the web proxy.
type Running struct {
	ID        string
	Name      string
	ServiceID string
	Job       string
	OneOff    bool
	// Pid is its main process as the server sees it (Docker's State.Pid).
	Pid int
	// Memory is its memory cap in bytes, 0 for none.
	Memory int64
	// StartedAt is when it last started (a restart in place makes a new
	// cgroup, its counters from 0).
	StartedAt time.Time
}

// Running lists every running Stackstead container, one-offs included.
func (d *Driver) Running(ctx context.Context) ([]Running, error) {
	res, err := d.c.ContainerList(ctx, client.ContainerListOptions{Filters: client.Filters{}.Add("label", LabelManaged+"=true")})
	if err != nil {
		return nil, err
	}
	var out []Running
	for _, s := range res.Items {
		r := Running{ID: s.ID, ServiceID: s.Labels[LabelService], Job: s.Labels[LabelJob], OneOff: s.Labels[LabelOneOff] == "true"}
		if len(s.Names) > 0 {
			r.Name = strings.TrimPrefix(s.Names[0], "/")
		}
		in, err := d.c.ContainerInspect(ctx, s.ID, client.ContainerInspectOptions{})
		if err != nil || in.Container.State == nil || !in.Container.State.Running || in.Container.State.Pid <= 0 {
			continue
		}
		r.Pid = in.Container.State.Pid
		r.StartedAt, _ = time.Parse(time.RFC3339Nano, in.Container.State.StartedAt)
		if in.Container.HostConfig != nil {
			r.Memory = in.Container.HostConfig.Memory
		}
		out = append(out, r)
	}
	return out, nil
}

// oomKeep is how long Docker's word that a container ran out of memory is
// kept for a one-off that asks after it is gone.
const oomKeep = time.Minute

// noteOOM keeps that Docker said container id ran out of memory at at.
func (d *Driver) noteOOM(id string, at time.Time) {
	d.oomMu.Lock()
	defer d.oomMu.Unlock()
	if d.ooms == nil {
		d.ooms = map[string]time.Time{}
	}
	for k, v := range d.ooms {
		if at.Sub(v) > oomKeep {
			delete(d.ooms, k)
		}
	}
	d.ooms[id] = at
}

// oomSaid reports whether Docker said container id ran out of memory.
func (d *Driver) oomSaid(id string) bool {
	d.oomMu.Lock()
	defer d.oomMu.Unlock()
	_, ok := d.ooms[id]
	return ok
}
