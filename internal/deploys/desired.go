// The desired state of a server: every deployed service of every environment
// on it, built from what is live, and pushed to the server's helper with a
// new revision whenever it changes.
package deploys

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// KeepBuilt and KeepFor say which images a server keeps for rollback
// (#2056): of an image built from Git, the live one and the one before; of
// one from a registry, only the live one; a deploy's image that did not go
// live, for a day.
const (
	KeepBuilt = 2
	KeepFor   = 24 * time.Hour
)

// NetworkName is an environment's private network.
func NetworkName(envID uuid.UUID) string { return "ss-env-" + proto.ShortID(envID.String(), 12) }

// VolumeName is a named volume of an environment. Services in one
// environment that name the same volume share it.
func VolumeName(envID uuid.UUID, name string) string {
	return "ss-vol-" + proto.ShortID(envID.String(), 12) + "-" + name
}

// PartVolume is the Docker name of a part's volume: VolumeName, or an
// adopted volume's own name (#227).
func PartVolume(envID uuid.UUID, v services.Volume) string {
	if v.Adopted {
		return v.Name
	}
	return VolumeName(envID, v.Name)
}

func labels(s services.Service) map[string]string {
	return map[string]string{
		"stackstead.workspace":   s.WorkspaceID.String(),
		"stackstead.environment": s.EnvironmentID.String(),
		"stackstead.service":     s.ID.String(),
	}
}

// nameLabels adds a part's app (its short name, as in the dashboard's
// address) and its own name to the labels of what is deployed.
func nameLabels(ctx context.Context, q db.Querier, s services.Service, labels map[string]string) error {
	var app string
	if err := q.QueryRow(ctx, `select p.slug from environments e join projects p on p.id = e.project_id where e.id = $1`, s.EnvironmentID).Scan(&app); err != nil {
		return err
	}
	labels[proto.LabelApp], labels[proto.LabelPart] = app, s.Name
	return nil
}

// wanted reports whether a deployed service should run: one held stopped
// (Paused) is left out, so its server removes its containers.
func wanted(s services.Service) bool {
	return s.LiveSettings == nil || !s.LiveSettings.Paused
}

// toDesired turns a service's settings, image and resolved variables into
// what its helper runs.
func toDesired(s services.Service, image string, st services.Settings, res variables.Resolved, auth *proto.RegistryAuth) proto.DesiredService {
	d := proto.DesiredService{
		ID: s.ID.String(), Name: s.Name, Image: image, Command: st.Command, Entrypoint: st.Entrypoint, NoEntrypoint: st.NoEntrypoint, Env: res.Env, Files: res.Files,
		Network: NetworkName(s.EnvironmentID), Aliases: append([]string{s.Name}, st.Aliases...), Replicas: st.Replicas,
		CPU: st.CPU, MemoryBytes: st.MemoryBytes, ShmBytes: st.ShmBytes, User: st.User, StopGrace: st.StopGrace.Duration, Labels: labels(s),
		OneCopyAtATime: st.OneCopyAtATime, Schedule: st.Schedule, Auth: auth,
		Health: proto.HealthCheck{Kind: st.Health.Kind, Path: st.Health.Path, Port: st.Health.Port, Command: st.Health.Command, Timeout: st.Health.Timeout.Duration},
	}
	d.ManagedDatabase = s.Kind == services.KindDatabase
	if s.Kind == services.KindDatabase {
		d.OneCopyAtATime, d.Replicas = true, 1
		// MariaDB and MySQL run with options from their line and memory
		// limit, so a new limit is a new buffer pool (#96, section 4).
		if cmd, ok := databases.MySQLCommandFor(st); ok {
			d.Command = cmd
		}
		// A Redis with no memory limit of its own gets one under its part's,
		// so it evicts or refuses writes instead of being killed (#1987).
		if cmd, ok := databases.RedisCommandFor(st); ok {
			d.Command = cmd
		}
	}
	for _, v := range st.Volumes {
		d.Volumes = append(d.Volumes, proto.Mount{Volume: PartVolume(s.EnvironmentID, v), Path: v.Path, ReadOnly: v.ReadOnly, Adopted: v.Adopted})
	}
	// A kept image folder is one folder for every copy: never two at once
	// (#227; two or more copies are refused in Settings.Check).
	// A deploy with more copies is refused at its image-folders step; this
	// holds even when that step could not read the image.
	if len(st.KeptImageFolders()) > 0 {
		d.OneCopyAtATime, d.Replicas = true, min(d.Replicas, 1)
	}
	d.DropFolders, d.KeepVolumes = st.DropFolders(), st.KeepVolumes()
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
	auto, err := e.automatic(ctx, q, s, *s.LiveSettings)
	if err != nil {
		return proto.DesiredService{}, variables.Resolved{}, err
	}
	res, err := variables.Resolve(ctx, q, e.d.Box, s.WorkspaceID, s.ID, auto, variables.Live)
	if err != nil {
		return proto.DesiredService{}, variables.Resolved{}, err
	}
	if outside, err := previewOutside(ctx, q, s.EnvironmentID); err != nil {
		return proto.DesiredService{}, variables.Resolved{}, err
	} else if outside {
		res = stackOwnOnly(res) // an outside pull request's preview: Stackstead's own values only
	}
	image := s.LiveImage + ":" + s.LiveTag
	auth, err := e.auth(ctx, q, s.WorkspaceID, image)
	if err != nil {
		return proto.DesiredService{}, variables.Resolved{}, err
	}
	// A setting written with a variable that can't be read now keeps its
	// value with no variable set, rather than stop what runs (#1236).
	st, unreadable := s.LiveSettings.Filled(res.Env)
	if len(unreadable) > 0 {
		// The command and entrypoint stay filled in: as written, a Compose
		// file's ${X} or $$ would reach the container as text (#1427).
		command, entrypoint := st.Command, st.Entrypoint
		st = *s.LiveSettings
		st.Command, st.Entrypoint = command, entrypoint
	}
	return toDesired(s, image, st, res, auth), res, nil
}

// buildDesired is everything a server should run: each deployed service as
// its last deploy sent it. overrides replace that (the exact copies a deploy
// just started). A service deployed before such records existed gets its
// live form, recorded through q from then on.
func (e *Engine) buildDesired(ctx context.Context, q db.Querier, serverID uuid.UUID, revision int64, overrides map[uuid.UUID]proto.DesiredService) (proto.Desired, error) {
	d := proto.Desired{Revision: revision, Networks: []proto.Network{}, Volumes: []proto.Volume{}, Services: []proto.DesiredService{}}
	var err error
	if d.ServerName, d.Builds, d.BuildsOff, err = servers.HelperBuilds(ctx, q, serverID); err != nil {
		return d, err
	}
	// An environment whose move waits for the owner to choose a copy runs
	// nothing on either server meanwhile (#546): neither takes a write.
	rows, err := q.Query(ctx, `select id, workspace_id, pull_request is not null from environments e where server_id = $1
		and not exists (select 1 from moves mv where mv.environment_id = e.id and mv.state = 'choose') order by created_at`, serverID)
	if err != nil {
		return d, err
	}
	type env struct {
		id, ws  uuid.UUID
		preview bool
	}
	var envs []env
	for rows.Next() {
		var x env
		if err := rows.Scan(&x.id, &x.ws, &x.preview); err != nil {
			rows.Close()
			return d, err
		}
		envs = append(envs, x)
	}
	rows.Close()
	// A list cut off midway would tell the server to stop what is not in it (#2277).
	if err := rows.Err(); err != nil {
		return d, err
	}
	volumes := map[string]bool{}
	nets := map[string]bool{}
	// Parts someone stopped (#2192): not run, but their addresses stay with
	// the proxy, which says the app is not running and keeps its certificate.
	var stopped []proto.DesiredService
	addCopies := func(env, ws uuid.UUID) error {
		copies, err := e.testCopies(ctx, q, env, serverID)
		if err != nil {
			return err
		}
		for _, ds := range copies {
			d.Services = append(d.Services, ds)
			labels := map[string]string{"stackstead.workspace": ws.String(), "stackstead.environment": env.String(), "stackstead.restore": ds.Labels["stackstead.restore"]}
			if !nets[ds.Network] {
				nets[ds.Network] = true
				d.Networks = append(d.Networks, proto.Network{Name: ds.Network, Labels: labels})
			}
			for _, m := range ds.Volumes {
				if !volumes[m.Volume] {
					volumes[m.Volume] = true
					d.Volumes = append(d.Volumes, proto.Volume{Name: m.Volume, Labels: labels})
				}
			}
		}
		return nil
	}
	// A preview runs only on a helper that closes it off (#1306); to such a
	// helper the state lists every preview, so what it has of one not
	// listed is a deleted preview's.
	d.Previews = e.d.PreviewWalls != nil && e.d.PreviewWalls(serverID)
	for _, en := range envs {
		if en.preview && !d.Previews {
			continue
		}
		if en.preview {
			d.PreviewEnvironments = append(d.PreviewEnvironments, en.id.String())
		}
		svcs, err := services.InEnvironment(ctx, q, en.ws, en.id)
		if err != nil {
			return d, err
		}
		rec, err := e.running(ctx, q, en.id)
		if err != nil {
			return d, err
		}
		outside := false
		if en.preview {
			if outside, err = previewOutside(ctx, q, en.id); err != nil {
				return d, err
			}
		}
		any := false
		for _, s := range svcs {
			ds, ok := overrides[s.ID]
			if !ok {
				if s.LiveSettings == nil || s.LiveTag == "" {
					continue // never deployed
				}
				if !wanted(s) {
					// Held stopped: its containers go, but a database that
					// keeps every change stays listed where it sends them,
					// so the helper keeps its folder and sends what it spooled
					// before it stopped, instead of deleting it (#995).
					if s.Kind == services.KindDatabase && e.d.Archive != nil {
						if a, ok := e.d.Archive(ctx, q, serverID, s); ok {
							d.Archives = append(d.Archives, a...)
						}
					}
					if s.Kind != services.KindDatabase && Stopped(s) && !en.preview {
						if ds, err = e.runningService(ctx, q, s, rec); err != nil {
							return d, fmt.Errorf("%s: %w", s.Name, err)
						}
						stopped = append(stopped, ds)
					}
					continue
				}
				// What its last deploy sent, never values that changed since (#133).
				// An outside pull request's preview gets Stackstead's own values
				// only, read now, even if its pull request turned outside after
				// a deploy with the app's (owner's review of #1409, 2).
				if outside {
					if ds, _, err = e.liveService(ctx, q, s); err != nil {
						return d, fmt.Errorf("%s: %w", s.Name, err)
					}
				} else if ds, err = e.runningService(ctx, q, s, rec); err != nil {
					return d, fmt.Errorf("%s: %w", s.Name, err)
				}
			}
			// A stored spec from before 1.11 has no mark: a database part is
			// Stackstead's own whatever its spec says (#1494; not in SpecHash).
			ds.ManagedDatabase = s.Kind == services.KindDatabase
			if en.preview {
				if ds.Schedule != "" {
					continue // previews run no scheduled jobs
				}
				ds = AsPreview(ds)
			}
			any = true
			d.Services = append(d.Services, ds)
			// Where a database that keeps every change sends it: beside
			// the service, never in it (proto.Archive).
			if e.d.Archive != nil {
				if a, ok := e.d.Archive(ctx, q, serverID, s); ok && proto.Archives(ds.Command) {
					d.Archives = append(d.Archives, a...)
				}
			}
			for _, m := range ds.Volumes {
				if !volumes[m.Volume] {
					volumes[m.Volume] = true
					labels := map[string]string{"stackstead.workspace": en.ws.String(), "stackstead.environment": en.id.String()}
					if en.preview {
						labels[proto.LabelPreview] = "true" // removed by the helper once the preview is gone
					}
					d.Volumes = append(d.Volumes, proto.Volume{Name: m.Volume, Adopted: m.Adopted, Labels: labels})
				}
			}
		}
		if any {
			labels := map[string]string{"stackstead.workspace": en.ws.String(), "stackstead.environment": en.id.String()}
			if en.preview {
				labels[proto.LabelPreview] = "true"
			}
			d.Networks = append(d.Networks, proto.Network{Name: NetworkName(en.id), Labels: labels})
		}
		// A restore's test copies, on their own network.
		if err := addCopies(en.id, en.ws); err != nil {
			return d, err
		}
	}
	// A move's copies of an environment that runs elsewhere (#546).
	here, err := copiesHere(ctx, q, serverID)
	if err != nil {
		return d, err
	}
	for _, x := range here {
		if err := addCopies(x[0], x[1]); err != nil {
			return d, err
		}
	}
	if e.d.Routes != nil {
		if d.Proxy.Routes, err = e.d.Routes(ctx, q, serverID, append(slices.Clone(d.Services), stopped...)); err != nil {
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
	if e.d.Forwards != nil {
		routes, certs, err := e.d.Forwards(ctx, q, serverID)
		if err != nil {
			return d, err
		}
		d.Proxy.Routes = append(d.Proxy.Routes, routes...)
		d.Proxy.Certs = append(d.Proxy.Certs, certs...)
	}
	if e.d.Dashboard != nil {
		d.Proxy.DashboardUpstream, d.Proxy.DashboardHosts = e.d.Dashboard(serverID)
	}
	keep, err := keepImages(ctx, q, serverID)
	if err != nil {
		return d, err
	}
	d.KeepImages = keep
	if e.d.SFTP != nil {
		all, err := e.d.SFTP(ctx, q, serverID)
		if err != nil {
			return d, err
		}
		// Only a volume a part here mounts: one whose part stopped running
		// here (paused, moved, its volume taken off) is not served.
		have := map[string]bool{}
		for _, v := range d.Volumes {
			have[v.Name] = true
		}
		for _, a := range all {
			if have[a.Volume] {
				d.SFTP = append(d.SFTP, a)
			}
		}
	}
	return d, nil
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
// (it lost its state, or was offline when it changed). A server that was
// never sent one (just joined, revision 0) is sent its first: it carries
// the build limits and the server's name, and a deploy from Git builds
// before it sends any.
func (e *Engine) resend(ctx context.Context, serverID uuid.UUID, have int64) {
	var rev int64
	// A server that was removed is not sent anything (#1612).
	if err := e.d.Pool.QueryRow(ctx, `select desired_revision from servers where id = $1 and removed_at is null`, serverID).Scan(&rev); err != nil {
		return
	}
	if rev == 0 && have == 0 {
		// The first state is claimed by moving the revision from 0 to 1, so
		// two reports at once send it once: the one that loses finds no row.
		err := e.d.Pool.QueryRow(ctx, `update servers set desired_revision = 1 where id = $1 and desired_revision = 0 and removed_at is null returning desired_revision`, serverID).Scan(&rev)
		if errors.Is(err, pgx.ErrNoRows) {
			return // another report got there first
		}
		if err != nil {
			e.d.Logf("could not claim the first desired state of server %s: %v", serverID, err)
			return
		}
	} else if have >= rev {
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
