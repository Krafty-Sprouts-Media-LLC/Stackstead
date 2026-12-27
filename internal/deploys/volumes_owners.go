package deploys

// What the control server knows of whose a server's volumes are (#227,
// design 0018): the parts on it, the anonymous volumes recorded against
// each, and the rule that holds back a volume that may be a stopped part's
// data from before Stackstead recorded owners.

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// volumeOwners is what the control server knows of one server's volumes.
type volumeOwners struct {
	server uuid.UUID
	parts  []services.Service
	// recorded is each anonymous volume's part (part_volumes_seen), for
	// parts that still exist; folders is each part's recorded folders.
	recorded map[string]uuid.UUID
	folders  map[uuid.UUID]map[string]bool
	// firstRun is when each part's first deploy started; serverFirst is
	// the first deploy of any part on the server.
	firstRun    map[uuid.UUID]time.Time
	serverFirst time.Time
	// stoppedSince is when each stopped part's last copy stopped, when known.
	stoppedSince map[uuid.UUID]time.Time
	// deletedKept are when apps whose backups are still kept were deleted,
	// in workspaces with an environment on the server.
	deletedKept []deletedApp
}

type deletedApp struct {
	name string
	at   time.Time
}

// loadOwners reads what the control server knows of server's volumes.
func loadOwners(ctx context.Context, q db.Querier, server uuid.UUID) (volumeOwners, error) {
	o := volumeOwners{server: server, recorded: map[string]uuid.UUID{}, folders: map[uuid.UUID]map[string]bool{},
		firstRun: map[uuid.UUID]time.Time{}, stoppedSince: map[uuid.UUID]time.Time{}}
	var err error
	if o.parts, err = services.OnServer(ctx, q, server); err != nil {
		return o, err
	}
	rows, err := q.Query(ctx, `select p.service_id, p.folder, p.volume from part_volumes_seen p
		where p.server_id = $1 and exists (select 1 from services s where s.id = p.service_id)`, server)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var id uuid.UUID
		var folder, volume string
		if err := rows.Scan(&id, &folder, &volume); err != nil {
			rows.Close()
			return o, err
		}
		o.recorded[volume] = id
		if o.folders[id] == nil {
			o.folders[id] = map[string]bool{}
		}
		o.folders[id][folder] = true
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}
	rows, err = q.Query(ctx, `select s.id, min(coalesce(d.started_at, d.created_at)) from services s
		join environments e on e.id = s.environment_id
		join deployments d on (d.service_id = s.id or s.id = any(d.service_ids)) and d.status = 'succeeded'
		where e.server_id = $1 group by s.id`, server)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var id uuid.UUID
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return o, err
		}
		o.firstRun[id] = at
		if o.serverFirst.IsZero() || at.Before(o.serverFirst) {
			o.serverFirst = at
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}
	rows, err = q.Query(ctx, `select c.service_id, max(c.stopped_at) from stopped_copies c
		join services s on s.id = c.service_id join environments e on e.id = s.environment_id
		where e.server_id = $1 group by c.service_id`, server)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var id uuid.UUID
		var at time.Time
		if err := rows.Scan(&id, &at); err != nil {
			rows.Close()
			return o, err
		}
		o.stoppedSince[id] = at
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return o, err
	}
	rows, err = q.Query(ctx, `select a.name, a.deleted_at from deleted_apps a where a.state = 'kept'
		and exists (select 1 from environments e where e.workspace_id = a.workspace_id and e.server_id = $1)`, server)
	if err != nil {
		return o, err
	}
	for rows.Next() {
		var d deletedApp
		if err := rows.Scan(&d.name, &d.at); err != nil {
			rows.Close()
			return o, err
		}
		o.deletedKept = append(o.deletedKept, d)
	}
	rows.Close()
	return o, rows.Err()
}

// heldStopped reports whether a part ran and is now held stopped.
func heldStopped(s services.Service) bool {
	return s.LiveSettings != nil && (s.Status != "running" || s.LiveSettings.Paused)
}

// liveOf is what a part runs, or will run before its first deploy.
func liveOf(s services.Service) services.Settings {
	if s.LiveSettings != nil {
		return *s.LiveSettings
	}
	return s.Settings
}

// stoppedImages are the images of the stopped parts, whose kept folders the
// held-back rule needs.
func (o volumeOwners) stoppedImages() []string {
	var out []string
	for _, s := range o.parts {
		if heldStopped(s) && s.LiveImage != "" {
			out = append(out, s.LiveImage+":"+s.LiveTag)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// holder is a part a volume may be the data of.
type holder struct {
	id    uuid.UUID // nil for a deleted app
	name  string
	since time.Time // stopped since, when known
}

// words say whose data a held-back volume may be: "may be shop-db's data,
// stopped since 2 Oct".
func (h holder) words() string {
	if h.id == uuid.Nil {
		return "may be the deleted app " + h.name + "'s data"
	}
	if h.since.IsZero() {
		return "may be " + h.name + "'s data, stopped"
	}
	return "may be " + h.name + "'s data, stopped since " + h.since.Format("2 Jan")
}

// heldBy is the stopped parts (and deleted apps whose backups are kept) an
// unmounted anonymous volume may be the data of: it was made while the part
// existed, the part's image keeps a folder it has no recorded or adopted
// volume for, or what its image keeps is unknown. Volumes made before
// Stackstead first ran a part on the server are held only for a deleted app.
func (o volumeOwners) heldBy(v proto.VolumeInfo, images map[string]proto.ImageKeeps) []holder {
	if !proto.IsAnonVolume(v.Name) || len(v.MountedBy) > 0 {
		return nil
	}
	if _, ok := o.recorded[v.Name]; ok {
		return nil // its owner is on record
	}
	var out []holder
	// A deleted app's parts and deploys are gone, so the first-deploy cutoff
	// below knows nothing of it: its rule comes first.
	for _, d := range o.deletedKept {
		if !v.CreatedAt.After(d.at) {
			out = append(out, holder{name: d.name})
		}
	}
	if o.serverFirst.IsZero() || v.CreatedAt.Before(o.serverFirst) {
		return out
	}
	for _, s := range o.parts {
		if !heldStopped(s) {
			continue
		}
		from, ok := o.firstRun[s.ID]
		if !ok {
			from = s.CreatedAt
		}
		if v.CreatedAt.Before(from) || !o.missesFolder(s, images) {
			continue
		}
		out = append(out, holder{id: s.ID, name: s.Name, since: o.stoppedSince[s.ID]})
	}
	return out
}

// missesFolder reports whether a stopped part's image keeps a folder the
// part has no recorded or adopted volume for, or what it keeps is unknown.
func (o volumeOwners) missesFolder(s services.Service, images map[string]proto.ImageKeeps) bool {
	k, ok := images[s.LiveImage+":"+s.LiveTag]
	if !ok || k.Unknown {
		return true
	}
	st := liveOf(s)
	for _, f := range k.Folders {
		if o.folders[s.ID][f] || coveredBy(f, st.Volumes) != "" {
			continue
		}
		if i := slices.IndexFunc(st.ImageFolders, func(x services.ImageFolder) bool { return x.Path == f }); i >= 0 && !st.ImageFolders[i].Keep {
			continue // Don't keep: nothing of it is kept
		}
		return true
	}
	return false
}

// coveredBy says how a part's volumes cover a folder an image keeps:
// "same" when one is mounted at it, "inside" when one is mounted inside
// it, else "". A volume at a parent folder does not cover it: Docker still
// mounts an anonymous volume at the folder itself, over the parent's.
func coveredBy(folder string, vols []services.Volume) string {
	inside := false
	for _, v := range vols {
		switch p := strings.TrimSuffix(v.Path, "/"); {
		case p == strings.TrimSuffix(folder, "/"):
			return "same"
		case strings.HasPrefix(p, strings.TrimSuffix(folder, "/")+"/"):
			inside = true
		}
	}
	if inside {
		return "inside"
	}
	return ""
}

// What namedBy says of a volume only a backup names. A backup is a copy in
// the storage, never the volume itself, so it does not hold a leftover back.
const (
	namedByBackup = "a backup"
	namedByPoint  = "a deleted app's restore point"
	// A restore or an upgrade that is over names volumes too: those of a part
	// that is here stay (it may be undone), but not what an app left (#2491).
	namedByPastRestore = "an earlier restore"
	namedByPastUpgrade = "an earlier database upgrade"
)

// overForLeft says whether what names a leftover volume is no reason to hold it back.
func overForLeft(why string) bool {
	return slices.Contains([]string{namedByBackup, namedByPoint, namedByPastRestore, namedByPastUpgrade}, why)
}

// leftBy says, for each of Stackstead's own volumes among vols that no app on
// server has any more, which app left it: one deleted, or one that now runs
// on another server with its move over (#2225). A volume of a copy that still
// runs here is never among them, whether or not a part names it. One a
// container still mounts is, so the panel can say what holds it (#2491), and
// so is a restore's copy whose app is gone.
func leftBy(ctx context.Context, q db.Querier, server uuid.UUID, vols []proto.VolumeInfo) (map[string]string, error) {
	out := map[string]string{}
	for _, v := range vols {
		env, err := uuid.Parse(v.Labels["stackstead.environment"])
		if err != nil || !managedVolume(v.Labels) || v.InService || v.Labels[proto.LabelPreview] != "" {
			continue
		}
		var app, to string
		var here, moving bool
		err = q.QueryRow(ctx, `select p.name, sv.name, e.server_id = $2, exists (select 1 from moves m where m.environment_id = e.id and m.ended_at is null)
			from environments e join projects p on p.id = e.project_id join servers sv on sv.id = e.server_id where e.id = $1`, env, server).Scan(&app, &to, &here, &moving)
		switch {
		case err == nil && v.Labels["stackstead.restore"] != "":
			continue // a restore of an app that is here has its own clean-up
		case err == nil && !here && !moving:
			out[v.Name] = "left by " + app + ", which runs on " + to + " now"
		case errors.Is(err, pgx.ErrNoRows):
			var at time.Time
			err = q.QueryRow(ctx, `select a.name, a.deleted_at from deleted_app_points dp join deleted_apps a on a.id = dp.deleted_app_id
				where $1 = any(dp.volumes) order by a.deleted_at desc limit 1`, v.Name).Scan(&app, &at)
			switch {
			case err == nil:
				out[v.Name] = "left by " + app + ", deleted " + at.Format("2 Jan")
			case errors.Is(err, pgx.ErrNoRows):
				// No backups were kept: its name alone was (#2491). Apps deleted
				// before names were kept have none.
				var copyName string
				err = q.QueryRow(ctx, `select g.app, g.environment, g.deleted_at from gone_apps g join servers sv on sv.workspace_id = g.workspace_id
					where g.environment_id = $1 and sv.id = $2`, env, server).Scan(&app, &copyName, &at)
				switch {
				case err == nil && copyName != "":
					out[v.Name] = "left by " + app + " (" + copyName + "), deleted " + at.Format("2 Jan")
				case err == nil:
					out[v.Name] = "left by " + app + ", deleted " + at.Format("2 Jan")
				case errors.Is(err, pgx.ErrNoRows):
					out[v.Name] = "left by a deleted app"
				default:
					return nil, err
				}
			default:
				return nil, err
			}
		case err != nil:
			return nil, err
		}
	}
	return out, nil
}

// namedBy is what Stackstead keeps that names each volume on the server:
// parts' volumes (draft and live, adopted among them), recorded anonymous
// volumes of parts that exist, backups, deleted apps' restore points,
// restores and database upgrades. A volume in the map is never offered.
func (o volumeOwners) namedBy(ctx context.Context, q db.Querier, vols []proto.VolumeInfo) (map[string]string, error) {
	out := map[string]string{}
	for _, s := range o.parts {
		for _, st := range []*services.Settings{&s.Settings, s.LiveSettings} {
			if st == nil {
				continue
			}
			for _, v := range st.Volumes {
				out[PartVolume(s.EnvironmentID, v)] = s.Name + "'s volume"
			}
		}
	}
	// A volume adopted before Don't keep: an old copy may still hold it,
	// and it may be on no record yet.
	for _, s := range o.parts {
		for _, st := range []*services.Settings{&s.Settings, s.LiveSettings} {
			if st == nil {
				continue
			}
			for _, v := range st.KeepVolumes() {
				out[v] = s.Name + "'s data"
			}
		}
	}
	for v, id := range o.recorded {
		if i := slices.IndexFunc(o.parts, func(s services.Service) bool { return s.ID == id }); i >= 0 {
			out[v] = o.parts[i].Name + "'s data"
		}
	}
	for _, v := range vols {
		if _, ok := out[v.Name]; ok {
			continue
		}
		var why string
		err := q.QueryRow(ctx, `select case
				when exists (select 1 from restores where state in ('preparing', 'checking', 'ready', 'applying') and (position($2 in detail::text) > 0 or position($2 in copies::text) > 0)) then 'a restore'
				when exists (select 1 from database_upgrade_runs where state = 'running' and position($2 in detail::text) > 0) then 'a database upgrade'
				when exists (select 1 from restores where position($2 in detail::text) > 0 or position($2 in copies::text) > 0) then '`+namedByPastRestore+`'
				when exists (select 1 from database_upgrade_runs where position($2 in detail::text) > 0) then '`+namedByPastUpgrade+`'
				when exists (select 1 from backup_runs where $1 = any(volumes)) then '`+namedByBackup+`'
				when exists (select 1 from deleted_app_points where $1 = any(volumes)) then '`+strings.ReplaceAll(namedByPoint, "'", "''")+`'
				else '' end`, v.Name, fmt.Sprintf("%q", v.Name)).Scan(&why)
		if err != nil {
			return nil, err
		}
		if why != "" {
			out[v.Name] = why
		}
	}
	return out, nil
}
