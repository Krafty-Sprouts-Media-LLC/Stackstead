// The desired state of a server: every deployed service of every environment
// on it, built from what is live, and pushed to the server's helper with a
// new revision whenever it changes.
package deploys

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// KeepDeployments and KeepFor say which images a server keeps for rollback:
// those of each service's last 5 deployments from the past 24 hours.
const (
	KeepDeployments = 5
	KeepFor         = 24 * time.Hour
)

// NetworkName is an environment's private network.
func NetworkName(envID uuid.UUID) string { return "ss-env-" + proto.ShortID(envID.String(), 12) }

// VolumeName is a named volume of an environment. Services in one
// environment that name the same volume share it.
func VolumeName(envID uuid.UUID, name string) string {
	return "ss-vol-" + proto.ShortID(envID.String(), 12) + "-" + name
}

func labels(s services.Service) map[string]string {
	return map[string]string{
		"stackstead.workspace":   s.WorkspaceID.String(),
		"stackstead.environment": s.EnvironmentID.String(),
		"stackstead.service":     s.ID.String(),
	}
}

// toDesired turns a service's settings, image and resolved variables into
// what its helper runs.
func toDesired(s services.Service, image string, st services.Settings, res variables.Resolved, auth *proto.RegistryAuth) proto.DesiredService {
	d := proto.DesiredService{
		ID: s.ID.String(), Name: s.Name, Image: image, Command: st.Command, Env: res.Env, Files: res.Files,
		Network: NetworkName(s.EnvironmentID), Aliases: []string{s.Name}, Replicas: st.Replicas,
		CPU: st.CPU, MemoryBytes: st.MemoryBytes, StopGrace: st.StopGrace.Duration, Labels: labels(s),
		OneCopyAtATime: st.OneCopyAtATime, Schedule: st.Schedule, Auth: auth,
		Health: proto.HealthCheck{Kind: st.Health.Kind, Path: st.Health.Path, Port: st.Health.Port, Command: st.Health.Command, Timeout: st.Health.Timeout.Duration},
	}
	if s.Kind == services.KindDatabase {
		d.OneCopyAtATime, d.Replicas = true, 1
	}
	for _, v := range st.Volumes {
		d.Volumes = append(d.Volumes, proto.Mount{Volume: VolumeName(s.EnvironmentID, v.Name), Path: v.Path})
	}
	for _, p := range st.Ports {
		d.Ports = append(d.Ports, proto.PublishedPort{Host: p.Host, Container: p.Container, Proto: p.Proto})
	}
	if d.Env == nil {
		d.Env = map[string]string{}
	}
	return d
}

// liveService builds the desired form of a deployed service from what is live.
func (e *Engine) liveService(ctx context.Context, q db.Querier, s services.Service) (proto.DesiredService, variables.Resolved, error) {
	auto, err := e.automatic(ctx, q, s)
	if err != nil {
		return proto.DesiredService{}, variables.Resolved{}, err
	}
	res, err := variables.Resolve(ctx, q, e.d.Box, s.WorkspaceID, s.ID, auto, variables.Live)
	if err != nil {
		return proto.DesiredService{}, variables.Resolved{}, err
	}
	image := s.LiveImage + ":" + s.LiveTag
	auth, err := e.auth(ctx, q, s.WorkspaceID, image)
	if err != nil {
		return proto.DesiredService{}, variables.Resolved{}, err
	}
	return toDesired(s, image, *s.LiveSettings, res, auth), res, nil
}

// buildDesired is everything a server should run: each deployed service as
// its last deploy sent it. overrides replace that (the exact copies a deploy
// just started). A service deployed before such records existed gets its
// live form, recorded through q from then on.
func (e *Engine) buildDesired(ctx context.Context, q db.Querier, serverID uuid.UUID, revision int64, overrides map[uuid.UUID]proto.DesiredService) (proto.Desired, error) {
	d := proto.Desired{Revision: revision, Networks: []proto.Network{}, Volumes: []proto.Volume{}, Services: []proto.DesiredService{}}
	var err error
	if d.ServerName, d.Builds, err = servers.HelperBuilds(ctx, q, serverID); err != nil {
		return d, err
	}
	rows, err := q.Query(ctx, `select id, workspace_id from environments where server_id = $1 order by created_at`, serverID)
	if err != nil {
		return d, err
	}
	type env struct{ id, ws uuid.UUID }
	var envs []env
	for rows.Next() {
		var x env
		if err := rows.Scan(&x.id, &x.ws); err != nil {
			rows.Close()
			return d, err
		}
		envs = append(envs, x)
	}
	rows.Close()
	volumes := map[string]bool{}
	for _, en := range envs {
		svcs, err := services.InEnvironment(ctx, q, en.ws, en.id)
		if err != nil {
			return d, err
		}
		rec, err := e.running(ctx, q, en.id)
		if err != nil {
			return d, err
		}
		any := false
		for _, s := range svcs {
			ds, ok := overrides[s.ID]
			if !ok {
				if s.LiveSettings == nil || s.LiveTag == "" {
					continue // never deployed
				}
				// What its last deploy sent, never values that changed since (#133).
				if ds, err = e.runningService(ctx, q, s, rec); err != nil {
					return d, fmt.Errorf("%s: %w", s.Name, err)
				}
			}
			any = true
			d.Services = append(d.Services, ds)
			for _, m := range ds.Volumes {
				if !volumes[m.Volume] {
					volumes[m.Volume] = true
					d.Volumes = append(d.Volumes, proto.Volume{Name: m.Volume, Labels: map[string]string{"stackstead.workspace": en.ws.String(), "stackstead.environment": en.id.String()}})
				}
			}
		}
		if any {
			d.Networks = append(d.Networks, proto.Network{Name: NetworkName(en.id), Labels: map[string]string{"stackstead.workspace": en.ws.String(), "stackstead.environment": en.id.String()}})
		}
	}
	if e.d.Routes != nil {
		if d.Proxy.Routes, err = e.d.Routes(ctx, q, serverID, d.Services); err != nil {
			return d, err
		}
	}
	if d.Proxy.Routes == nil {
		d.Proxy.Routes = []proto.Route{}
	}
	if e.d.Certs != nil {
		if d.Proxy.Certs, err = e.d.Certs(ctx, q, serverID); err != nil {
			return d, err
		}
	}
	if e.d.Dashboard != nil {
		d.Proxy.DashboardUpstream, d.Proxy.DashboardHosts = e.d.Dashboard(serverID)
	}
	keep, err := keepImages(ctx, q, serverID)
	if err != nil {
		return d, err
	}
	d.KeepImages = keep
	return d, nil
}

// keepImages lists the images of each service's last deployments, for rollback,
// and the images a deploy from Git built and did not take live, for a retry.
func keepImages(ctx context.Context, q db.Querier, serverID uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `select d.snapshot from deployments d join environments e on e.id = d.environment_id
		where e.server_id = $1 and d.finished_at > now() - $2::interval and d.snapshot is not null
		and (d.status = 'succeeded' or (d.image_digests is not null and d.status in ('failed', 'cancelled')))
		order by d.created_at desc`, serverID, fmt.Sprintf("%d seconds", int(KeepFor.Seconds())))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	per := map[uuid.UUID]int{}
	var out []string
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		var snaps map[uuid.UUID]ServiceSnapshot
		if json.Unmarshal(raw, &snaps) != nil {
			continue
		}
		for id, s := range snaps {
			if per[id] >= KeepDeployments {
				continue
			}
			per[id]++
			out = append(out, s.Image+":"+s.Tag)
		}
	}
	slices.Sort(out)
	return slices.Compact(out), rows.Err()
}

// PushDesired sends a server its desired state with a new revision.
// overrides replace services' live form (see buildDesired).
func (e *Engine) PushDesired(ctx context.Context, serverID uuid.UUID, overrides map[uuid.UUID]proto.DesiredService) error {
	_, err := e.pushDesired(ctx, e.d.Pool, serverID, overrides)
	return err
}

// pushDesired is PushDesired that also says which revision it sent (0 when
// none was made). It reads and bumps the revision through q, so a deploy can
// send its switch before committing it (#135).
func (e *Engine) pushDesired(ctx context.Context, q db.Querier, serverID uuid.UUID, overrides map[uuid.UUID]proto.DesiredService) (int64, error) {
	var rev int64
	if err := q.QueryRow(ctx, `update servers set desired_revision = desired_revision + 1 where id = $1 returning desired_revision`, serverID).Scan(&rev); err != nil {
		return 0, err
	}
	d, err := e.buildDesired(ctx, q, serverID, rev, overrides)
	if err != nil {
		return 0, err
	}
	return rev, e.d.Hub.Send(ctx, serverID, proto.TypeDesired, d)
}

// resend gives a helper that is behind the current desired state again
// (it lost its state, or was offline when it changed).
func (e *Engine) resend(ctx context.Context, serverID uuid.UUID, have int64) {
	var rev int64
	if err := e.d.Pool.QueryRow(ctx, `select desired_revision from servers where id = $1`, serverID).Scan(&rev); err != nil || have >= rev {
		return
	}
	d, err := e.buildDesired(ctx, e.d.Pool, serverID, rev, nil)
	if err != nil {
		e.d.Logf("could not build the desired state of server %s: %v", serverID, err)
		return
	}
	if err := e.d.Hub.Send(ctx, serverID, proto.TypeDesired, d); err != nil {
		e.d.Logf("could not send the desired state to server %s: %v", serverID, err)
	}
}
