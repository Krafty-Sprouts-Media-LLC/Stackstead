package backups

// A deleted app's backups (#1031, the owner's decision of 2026-11-30).
// Deleting an app deletes its parts, and with them their backup records, but
// a mistaken delete must not lose data. So, in the same transaction as the
// delete (project.delete calls keepDeleted through projects.OnPartsGoing):
//
//   - its restore points are copied into deleted_app_points, and what a
//     restore needs to rebuild it (environments, deploy groups, parts with
//     their settings, links, variables: secrets by name only) is sealed into
//     deleted_apps.plan_sealed;
//   - by default they stay restorable for 30 days: Backups lists the deleted
//     app with "Restore into a new app", which builds a new app from them;
//   - after 30 days, or at once when the person chose "Delete its backups
//     now", the scheduler forgets exactly those restore points in their
//     storages (removeDeleted), and Activity says so.
//
// A restore never reuses the deleted app: it makes a new one, under a name
// that is free (never the old one silently when it is taken), new parts
// with new ids, new databases with new passwords, and puts the data back
// from the restore points.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// DeletedKeep is how long a deleted app's backups stay restorable.
const DeletedKeep = 30 * 24 * time.Hour

// Deleted app states.
const (
	DeletedKept     = "kept"
	DeletedRemoving = "removing"
	DeletedRemoved  = "removed"
)

// DeletedApp is a deleted app whose backups are kept, as Backups lists it.
type DeletedApp struct {
	ID          uuid.UUID     `json:"id"`
	ProjectID   uuid.UUID     `json:"projectId"` // the deleted app's own id
	Name        string        `json:"name"`
	Description string        `json:"description"`
	DeletedAt   time.Time     `json:"deletedAt"`
	DeletedBy   string        `json:"deletedBy"`
	KeepUntil   time.Time     `json:"keepUntil"`
	State       string        `json:"state"` // kept, or removing
	DeleteNow   bool          `json:"deleteNow"`
	Points      int           `json:"points"`
	Bytes       int64         `json:"bytes"`
	Newest      *time.Time    `json:"newest"` // its newest restore point
	Parts       []DeletedPart `json:"parts"`
	// Restore is its newest restore into a new app, or nil.
	Restore *DeletedRestore `json:"restore"`
}

// DeletedPart is one part of a deleted app.
type DeletedPart struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Kind        string    `json:"kind"`
	Environment string    `json:"environment"`
	Engine      string    `json:"engine,omitempty"`
	// Parts are what it has restore points of: database, volumes, settings.
	Parts []string `json:"parts"`
}

// DeletedRestore is a restore of a deleted app into a new app.
type DeletedRestore struct {
	ID        uuid.UUID  `json:"id"`
	State     string     `json:"state"` // preparing, ready, failed
	ProjectID *uuid.UUID `json:"projectId"`
	Project   string     `json:"project"` // the new app's name, while it exists
	Detail    string     `json:"detail"`  // what was restored, and what is left to do
	Error     string     `json:"error"`
	CreatedAt time.Time  `json:"createdAt"`
}

// deletedPlan is what a restore rebuilds, sealed at rest.
type deletedPlan struct {
	Environments []planEnv `json:"environments"`
}

type planEnv struct {
	ID       uuid.UUID `json:"id"`
	Name     string    `json:"name"`
	ServerID uuid.UUID `json:"serverId"`
	Branch   string    `json:"branch"`
	Tags     string    `json:"tags,omitempty"` // what deploys it, when not every push (#1843)
	// Production is the copy the app marked as production (#1306). Plans
	// sealed before it was kept have none, and the oldest copy is used.
	Production bool        `json:"production,omitempty"`
	Groups     []planGroup `json:"groups"`
	Parts      []planPart  `json:"parts"`
	Variables  []planVar   `json:"variables"`
}

type planGroup struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	ImageRepo      string    `json:"imageRepo"`
	ReleaseCommand []string  `json:"releaseCommand,omitempty"`
	ReleasePart    string    `json:"releasePart,omitempty"`
}

type planPart struct {
	ID       uuid.UUID       `json:"id"`
	Name     string          `json:"name"`
	Kind     string          `json:"kind"`
	Image    string          `json:"image"`
	Tag      string          `json:"tag"`
	Group    *uuid.UUID      `json:"group,omitempty"`
	Settings json.RawMessage `json:"settings"`
	Source   json.RawMessage `json:"source,omitempty"`
	// Databases are the databases it is linked to, by their old ids.
	Databases []uuid.UUID `json:"databases,omitempty"`
	// Names are, by the old database's id, the other databases of that
	// PostgreSQL part it is linked to as well (#733).
	Names map[string][]string `json:"names,omitempty"`
	// DBs are, by the old database's id, the databases a MariaDB or MySQL
	// link holds (database_links.databases), so a revived app's user is
	// granted on its own data again, not a new empty database (#96).
	DBs map[string][]string `json:"dbs,omitempty"`
	// WordPressNames are the old databases whose link fills WordPress's names
	// (database_links.wordpress_names, #1618); none in a snapshot from
	// before it.
	WordPressNames []uuid.UUID `json:"wordpressNames,omitempty"`
	// LaravelNames: the same, for Laravel's (database_links.laravel_names,
	// #1621).
	LaravelNames []uuid.UUID `json:"laravelNames,omitempty"`
}

// planVar is a variable: a secret by its name only, never its value.
type planVar struct {
	Name      string      `json:"name"`
	Part      *uuid.UUID  `json:"part,omitempty"`
	Secret    bool        `json:"secret,omitempty"`
	Value     string      `json:"value,omitempty"`
	AsFile    string      `json:"asFile,omitempty"`
	LimitedTo []uuid.UUID `json:"limitedTo,omitempty"`
	// Expand and ForApp keep the value's meaning when the app comes back
	// (#1225). An app deleted before they were kept has neither.
	Expand bool `json:"expand,omitempty"`
	ForApp bool `json:"forApp,omitempty"`
	// Linked is a secret made only of references, kept with its Value.
	Linked bool `json:"linked,omitempty"`
}

func planAAD(id uuid.UUID) string { return "deleted-app:" + id.String() }

// keepDeleted keeps the backups of the app p, about to be deleted with its
// parts: restorable for 30 days, or removed now when deleteNow is set. An
// app without a restore point keeps nothing.
func (d *Deps) keepDeleted(ctx context.Context, tx pgx.Tx, c actions.Call, p projects.Project, deleteNow bool) (projects.PartsGone, error) {
	now := d.now()
	// Its backups still running are held until the delete ends, so each
	// one either finishes first (and its restore point is kept below) or
	// finds its run gone and is handled as late (lateOfDeleted, #1174).
	if _, err := tx.Exec(ctx, `select 1 from backup_runs r join services s on s.id = r.service_id
		join environments e on e.id = s.environment_id
		where r.workspace_id = $1 and s.workspace_id = $1 and e.workspace_id = $1 and e.project_id = $2
		and r.status in ('queued', 'running') order by r.id for update of r`, c.WorkspaceID, p.ID); err != nil {
		return projects.PartsGone{}, err
	}
	// Counted first: an app without restore points keeps nothing, and its
	// delete reads nothing more than before (#1031 review). A restore
	// copy's points are not kept, so they are not counted (#1174).
	var points int
	if err := tx.QueryRow(ctx, `select count(*) from backup_runs r join services s on s.id = r.service_id
		join environments e on e.id = s.environment_id
		where r.workspace_id = $1 and s.workspace_id = $1 and e.workspace_id = $1 and e.project_id = $2
		and s.restore_of is null and r.status = 'succeeded' and r.snapshot_id <> ''`, c.WorkspaceID, p.ID).Scan(&points); err != nil {
		return projects.PartsGone{}, err
	}
	if deleteNow {
		// Its databases' changes go too, once their last ones are sent,
		// whether or not it has nightly restore points.
		if _, err := tx.Exec(ctx, `update pitr_generations set drop_now = true where workspace_id = $1 and service_id in (
			select s.id from services s join environments e on e.id = s.environment_id where s.workspace_id = $1 and e.project_id = $2)`,
			c.WorkspaceID, p.ID); err != nil {
			return projects.PartsGone{}, err
		}
	}
	if points == 0 {
		return projects.PartsGone{}, nil // nothing to keep
	}
	rows, err := tx.Query(ctx, `select e.id, e.name, e.server_id, e.git_branch, coalesce(e.deploy_tags, ''), e.id is not distinct from p.production_env_id
		from environments e join projects p on p.id = e.project_id
		where e.workspace_id = $1 and e.project_id = $2 order by e.created_at, e.id`, c.WorkspaceID, p.ID)
	if err != nil {
		return projects.PartsGone{}, err
	}
	envs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (planEnv, error) {
		var e planEnv
		return e, r.Scan(&e.ID, &e.Name, &e.ServerID, &e.Branch, &e.Tags, &e.Production)
	})
	if err != nil {
		return projects.PartsGone{}, err
	}
	var ids []uuid.UUID
	var parts []DeletedPart
	for i := range envs {
		e := &envs[i]
		groups, err := services.Groups(ctx, tx, c.WorkspaceID, e.ID)
		if err != nil {
			return projects.PartsGone{}, err
		}
		for _, g := range groups {
			e.Groups = append(e.Groups, planGroup{ID: g.ID, Name: g.Name, ImageRepo: g.ImageRepo, ReleaseCommand: g.ReleaseCommand, ReleasePart: g.ReleasePart})
		}
		rows, err := tx.Query(ctx, `select s.id, s.name, s.kind, s.image, s.tag, s.group_id, s.settings, s.source,
				coalesce((select array_agg(l.database_id order by l.created_at, ld.name) from database_links l join services ld on ld.id = l.database_id
					where l.service_id = s.id and ld.workspace_id = $1), '{}'),
				(select jsonb_object_agg(l.database_id::text, to_jsonb(l.names)) from database_links l
					where l.service_id = s.id and cardinality(l.names) > 0),
				(select jsonb_object_agg(l.database_id::text, to_jsonb(l.databases)) from database_links l
					where l.service_id = s.id and cardinality(l.databases) > 0),
				coalesce((select array_agg(l.database_id) from database_links l where l.service_id = s.id and l.wordpress_names), '{}'),
				coalesce((select array_agg(l.database_id) from database_links l where l.service_id = s.id and l.laravel_names), '{}')
			from services s where s.workspace_id = $1 and s.environment_id = $2 and s.restore_of is null order by lower(s.name), s.id`,
			c.WorkspaceID, e.ID)
		if err != nil {
			return projects.PartsGone{}, err
		}
		e.Parts, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (planPart, error) {
			var x planPart
			return x, r.Scan(&x.ID, &x.Name, &x.Kind, &x.Image, &x.Tag, &x.Group, &x.Settings, &x.Source, &x.Databases, &x.Names, &x.DBs, &x.WordPressNames, &x.LaravelNames)
		})
		if err != nil {
			return projects.PartsGone{}, err
		}
		vars, err := variables.Copyable(ctx, tx, d.Box, c.WorkspaceID, e.ID)
		if err != nil {
			return projects.PartsGone{}, err
		}
		for _, v := range vars {
			pv := planVar{Name: v.Name, Part: v.ServiceID, Secret: v.Secret, AsFile: v.AsFile, LimitedTo: v.LimitedTo, Expand: v.Expand, ForApp: v.ForApp, Linked: v.Linked}
			if !v.Secret || v.Linked {
				pv.Value = v.Value
			}
			e.Variables = append(e.Variables, pv)
		}
		for _, x := range e.Parts {
			ids = append(ids, x.ID)
			dp := DeletedPart{ID: x.ID, Name: x.Name, Kind: x.Kind, Environment: e.Name, Parts: []string{}}
			if x.Kind == services.KindDatabase {
				var st services.Settings
				if json.Unmarshal(x.Settings, &st) == nil {
					var ds databases.Settings
					if json.Unmarshal(st.Database, &ds) == nil {
						dp.Engine = ds.Engine
					}
				}
			}
			parts = append(parts, dp)
		}
	}
	for i := range parts {
		rows, err := tx.Query(ctx, `select distinct part from backup_runs where workspace_id = $1 and service_id = $2
			and status = 'succeeded' and snapshot_id <> ''`, c.WorkspaceID, parts[i].ID)
		if err != nil {
			return projects.PartsGone{}, err
		}
		got, err := pgx.CollectRows(rows, pgx.RowTo[string])
		if err != nil {
			return projects.PartsGone{}, err
		}
		for _, p := range []string{PartDatabase, PartVolumes, PartSettings} {
			if slices.Contains(got, p) {
				parts[i].Parts = append(parts[i].Parts, p)
			}
		}
	}
	id := uuid.Must(uuid.NewV7())
	raw, err := json.Marshal(deletedPlan{Environments: envs})
	if err != nil {
		return projects.PartsGone{}, err
	}
	sealed, err := d.Box.Seal(raw, planAAD(id))
	if err != nil {
		return projects.PartsGone{}, err
	}
	partsJSON, _ := json.Marshal(parts)
	keepUntil, state := now.Add(DeletedKeep), DeletedKept
	if deleteNow {
		keepUntil, state = now, DeletedRemoving
	}
	if _, err := tx.Exec(ctx, `insert into deleted_apps (id, workspace_id, project_id, name, description, deleted_at, deleted_by,
			keep_until, state, delete_now, parts, plan_sealed) values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`,
		id, c.WorkspaceID, p.ID, p.Name, p.Description, now, c.Actor.Label, keepUntil, state, deleteNow, partsJSON, sealed); err != nil {
		return projects.PartsGone{}, err
	}
	if _, err := tx.Exec(ctx, `insert into deleted_app_points (id, deleted_app_id, workspace_id, service_id, storage_id, part, snapshot_id, bytes, volumes, finished_at, pinned, undo, queued_at)
		select r.id, $1, r.workspace_id, r.service_id, r.storage_id, r.part, r.snapshot_id, r.bytes, r.volumes, coalesce(r.finished_at, r.queued_at),
			r.kept or r.trigger = 'undo', r.trigger = 'undo', r.queued_at
		from backup_runs r where r.workspace_id = $2 and r.service_id = any($3) and r.status = 'succeeded' and r.snapshot_id <> ''`,
		id, c.WorkspaceID, ids); err != nil {
		return projects.PartsGone{}, err
	}
	noun := "restore points"
	if points == 1 {
		noun = "restore point"
	}
	if deleteNow {
		return projects.PartsGone{
			Words:       fmt.Sprintf(" As asked, its backups (%d %s) are being deleted too; Activity says when they are gone.", points, noun),
			Output:      map[string]any{"backupsDeleted": points},
			AfterCommit: d.kickScheduler,
		}, nil
	}
	return projects.PartsGone{
		Words: fmt.Sprintf(" Its backups (%d %s) are kept until %s: Backups can restore them into a new app until then.",
			points, noun, keepUntil.UTC().Format("2 Jan 2006 15:04 UTC")),
		Output: map[string]any{"backupsKeptUntil": keepUntil, "backupsKept": points},
	}, nil
}

// kickScheduler makes the scheduler look now, when one runs.
func (d *Deps) kickScheduler() {
	if d.kick != nil {
		d.kick()
	}
}

// OnDelete is what deleting an app would do with its backups, for the
// delete dialog: how many restore points, of which parts, kept until when.
type OnDelete struct {
	Points    int           `json:"points"`
	Bytes     int64         `json:"bytes"`
	KeepUntil time.Time     `json:"keepUntil"`
	Parts     []DeletedPart `json:"parts"` // only parts with restore points
	Storages  []string      `json:"storages"`
}

// KeptOnDelete says what deleting the app project would keep, at now.
func KeptOnDelete(ctx context.Context, q db.Querier, ws uuid.UUID, a actions.Actor, project uuid.UUID, now time.Time) (OnDelete, error) {
	p, err := projects.Get(ctx, q, a, ws, project)
	if err != nil {
		return OnDelete{}, err
	}
	out := OnDelete{KeepUntil: now.Add(DeletedKeep), Parts: []DeletedPart{}, Storages: []string{}}
	rows, err := q.Query(ctx, `select s.id, s.name, s.kind, e.name, coalesce(s.settings->'database'->>'engine', ''),
			array_agg(distinct r.part order by r.part), count(*), coalesce(sum(r.bytes), 0)::bigint
		from backup_runs r join services s on s.id = r.service_id join environments e on e.id = s.environment_id
		where r.workspace_id = $1 and e.project_id = $2 and s.restore_of is null and r.status = 'succeeded' and r.snapshot_id <> ''
		group by s.id, s.name, s.kind, e.name order by lower(e.name), lower(s.name), s.id`, ws, p.ID)
	if err != nil {
		return OnDelete{}, err
	}
	for rows.Next() {
		var x DeletedPart
		var n int
		var b int64
		if err := rows.Scan(&x.ID, &x.Name, &x.Kind, &x.Environment, &x.Engine, &x.Parts, &n, &b); err != nil {
			rows.Close()
			return OnDelete{}, err
		}
		out.Parts = append(out.Parts, x)
		out.Points += n
		out.Bytes += b
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return OnDelete{}, err
	}
	rows, err = q.Query(ctx, `select distinct st.name from backup_runs r join services s on s.id = r.service_id
		join environments e on e.id = s.environment_id join backup_storages st on st.id = r.storage_id
		where r.workspace_id = $1 and e.project_id = $2 and s.restore_of is null and r.status = 'succeeded' and r.snapshot_id <> '' order by st.name`, ws, p.ID)
	if err != nil {
		return OnDelete{}, err
	}
	if out.Storages, err = pgx.CollectRows(rows, pgx.RowTo[string]); err != nil {
		return OnDelete{}, err
	}
	if out.Storages == nil {
		out.Storages = []string{}
	}
	return out, nil
}

// DeletedApps lists a workspace's deleted apps whose backups are still
// kept (or being removed), newest first. A deleted app is no longer a
// project anyone can be limited to, so a member limited to some projects
// sees none.
func DeletedApps(ctx context.Context, q db.Querier, ws uuid.UUID, a actions.Actor) ([]DeletedApp, error) {
	all, _, err := projects.Visible(ctx, q, a, ws)
	if err != nil {
		return nil, err
	}
	out := []DeletedApp{}
	if !all {
		return out, nil
	}
	rows, err := q.Query(ctx, `select a.id, a.project_id, a.name, a.description, a.deleted_at, a.deleted_by, a.keep_until, a.state, a.delete_now, a.parts,
			(select count(*) from deleted_app_points p where p.deleted_app_id = a.id and p.snapshot_id <> ''),
			(select coalesce(sum(p.bytes), 0)::bigint from deleted_app_points p where p.deleted_app_id = a.id and p.snapshot_id <> ''),
			(select max(p.finished_at) from deleted_app_points p where p.deleted_app_id = a.id and p.snapshot_id <> '')
		from deleted_apps a where a.workspace_id = $1 and a.state <> 'removed' order by a.deleted_at desc, a.id`, ws)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (DeletedApp, error) {
		var x DeletedApp
		var parts []byte
		if err := r.Scan(&x.ID, &x.ProjectID, &x.Name, &x.Description, &x.DeletedAt, &x.DeletedBy, &x.KeepUntil, &x.State, &x.DeleteNow, &parts,
			&x.Points, &x.Bytes, &x.Newest); err != nil {
			return x, err
		}
		x.Parts = []DeletedPart{}
		_ = json.Unmarshal(parts, &x.Parts)
		return x, nil
	})
	if err != nil {
		return nil, err
	}
	for i := range list {
		var x DeletedRestore
		err := q.QueryRow(ctx, `select r.id, r.state, r.project_id, coalesce(p.name, ''), r.words, r.error, r.created_at
			from deleted_app_restores r left join projects p on p.id = r.project_id and p.workspace_id = r.workspace_id
			where r.workspace_id = $1 and r.deleted_app_id = $2 order by r.created_at desc, r.id desc limit 1`, ws, list[i].ID).
			Scan(&x.ID, &x.State, &x.ProjectID, &x.Project, &x.Detail, &x.Error, &x.CreatedAt)
		if err == nil {
			list[i].Restore = &x
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
	}
	return append(out, list...), nil
}

// reviveMember is one part a restore of a deleted app rebuilds.
type reviveMember struct {
	Old    uuid.UUID `json:"old"`
	New    uuid.UUID `json:"new"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind"`
	Engine string    `json:"engine,omitempty"`
	// Points are the restore point of each part it has: the newest.
	Points map[string]revivePoint `json:"points"`
	// Needs are the secrets to set before it can start.
	Needs []string `json:"needs,omitempty"`
}

type revivePoint struct {
	Snapshot string    `json:"snapshot"`
	Storage  uuid.UUID `json:"storage"`
	Volumes  []string  `json:"volumes,omitempty"`
}

type reviveEnv struct {
	Old     uuid.UUID      `json:"old"`
	New     uuid.UUID      `json:"new"`
	Name    string         `json:"name"`
	Server  uuid.UUID      `json:"server"`
	Members []reviveMember `json:"members"`
}

type reviveDetail struct {
	Environments []reviveEnv `json:"environments"`
}

func registerDeletedActions(reg *actions.Registry, d *Deps) {
	projects.OnPartsGoing(reg, d.keepDeleted)
	reg.Register(actions.Definition{
		Name: "backup.deleted.restore", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID   uuid.UUID `json:"id"`
				Name string    `json:"name"`
				// ServerID is where its environments go when a server they
				// ran on is gone.
				ServerID *uuid.UUID `json:"serverId"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			return d.startRevive(ctx, tx, c, in.ID, in.Name, in.ServerID)
		},
	})
}

// startRevive builds the new app and records the restore; its data goes in
// once the transaction is saved.
func (d *Deps) startRevive(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID, name string, server *uuid.UUID) (actions.Result, error) {
	if all, _, err := projects.Visible(ctx, tx, c.Actor, c.WorkspaceID); err != nil || !all {
		if err == nil {
			err = projects.ErrNotFound
		}
		return actions.Result{}, err
	}
	var oldName, description, state string
	var keepUntil time.Time
	var sealed []byte
	err := tx.QueryRow(ctx, `select name, description, state, keep_until, plan_sealed from deleted_apps
		where workspace_id = $1 and id = $2 for update`, c.WorkspaceID, id).Scan(&oldName, &description, &state, &keepUntil, &sealed)
	if errors.Is(err, pgx.ErrNoRows) {
		return actions.Result{}, projects.ErrNotFound
	}
	if err != nil {
		return actions.Result{}, err
	}
	now := d.now()
	if state != DeletedKept || !now.Before(keepUntil) {
		return actions.Result{}, actions.Invalid("The backups of the deleted app " + oldName + " have been removed, so there is nothing left to restore.")
	}
	var busy bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from deleted_app_restores where workspace_id = $1 and deleted_app_id = $2
		and state = 'preparing')`, c.WorkspaceID, id).Scan(&busy); err != nil {
		return actions.Result{}, err
	}
	if busy {
		return actions.Result{}, actions.Invalid(oldName + " is being restored already. Wait for that restore to finish.")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = oldName
	}
	if taken, err := projects.NameTaken(ctx, tx, c.WorkspaceID, name); err != nil {
		return actions.Result{}, err
	} else if taken {
		return actions.Result{}, actions.Invalid("An app called " + name + " already exists. Give the restored app another name, for example " + oldName + " restored.")
	}
	raw, err := d.Box.Open(sealed, planAAD(id))
	if err != nil {
		return actions.Result{}, err
	}
	var plan deletedPlan
	if err := json.Unmarshal(raw, &plan); err != nil {
		return actions.Result{}, err
	}
	project, name, err := projects.Create(ctx, tx, c.WorkspaceID, name)
	if err != nil {
		return actions.Result{}, err
	}
	if description != "" {
		if _, err := tx.Exec(ctx, `update projects set description = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, project, description); err != nil {
			return actions.Result{}, err
		}
	}
	var detail reviveDetail
	var made []string
	for _, e := range plan.Environments {
		re, err := d.reviveEnvironment(ctx, tx, c, id, project, e, server)
		if err != nil {
			return actions.Result{}, err
		}
		for _, m := range re.Members {
			made = append(made, m.Name)
		}
		detail.Environments = append(detail.Environments, re)
		if e.Production {
			// The first copy made took the mark; give it back to the one
			// the deleted app had (#1306).
			if _, err := tx.Exec(ctx, `update projects set production_env_id = $3 where workspace_id = $1 and id = $2`,
				c.WorkspaceID, project, re.New); err != nil {
				return actions.Result{}, err
			}
		}
	}
	rid := uuid.Must(uuid.NewV7())
	b, _ := json.Marshal(detail)
	if _, err := tx.Exec(ctx, `insert into deleted_app_restores (id, workspace_id, deleted_app_id, project_id, state, detail, created_at, updated_at)
		values ($1, $2, $3, $4, 'preparing', $5, $6, $6)`, rid, c.WorkspaceID, id, project, b, now); err != nil {
		return actions.Result{}, err
	}
	return actions.Result{
		Output: map[string]any{"id": rid, "projectId": project, "name": name},
		Activity: activity.Entry{Summary: fmt.Sprintf("Started restoring the deleted app %s into a new app, %s (%s), from its backups",
			oldName, name, strings.Join(made, ", ")), TargetKind: "project", TargetID: project.String()},
		AfterCommit: func() { d.goRestore(func(ctx context.Context) { d.revive(ctx, c.WorkspaceID, rid) }) },
	}, nil
}

// reviveEnvironment makes one environment of the new app as the deleted
// one was: its deploy groups, parts, links and variables, nothing deployed.
// Databases are new and empty with new passwords; their data comes from
// the restore points. Secrets come back by name, as variables to set.
func (d *Deps) reviveEnvironment(ctx context.Context, tx pgx.Tx, c actions.Call, deleted, project uuid.UUID, e planEnv, server *uuid.UUID) (reviveEnv, error) {
	where := e.ServerID
	if server != nil {
		where = *server
	} else {
		var here bool
		if err := tx.QueryRow(ctx, `select exists (select 1 from servers where workspace_id = $1 and id = $2 and removed_at is null)`,
			c.WorkspaceID, e.ServerID).Scan(&here); err != nil {
			return reviveEnv{}, err
		}
		if !here {
			return reviveEnv{}, actions.Invalid("The server its " + e.Name + " environment ran on has been removed. Choose a server to restore it onto.")
		}
	}
	// Not onto the control server's own machine unless an instance admin
	// allowed apps there, before anything is made or restored (#1462).
	if d.MayDeployServer != nil {
		if err := d.MayDeployServer(ctx, tx, where); err != nil {
			return reviveEnv{}, err
		}
	}
	raw, _ := json.Marshal(map[string]any{"projectId": project, "name": e.Name, "serverId": where})
	cc := c
	cc.Input = raw
	res, err := projects.CreateEnvironment(ctx, tx, cc)
	if err != nil {
		return reviveEnv{}, err
	}
	env := res.Output.(map[string]any)["id"].(uuid.UUID)
	if e.Branch != "" {
		if _, err := tx.Exec(ctx, `update environments set git_branch = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, env, e.Branch); err != nil {
			return reviveEnv{}, err
		}
	}
	if e.Tags != "" {
		if _, err := tx.Exec(ctx, `update environments set deploy_tags = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, env, e.Tags); err != nil {
			return reviveEnv{}, err
		}
	}
	newEnv, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, env)
	if err != nil {
		return reviveEnv{}, err
	}
	out := reviveEnv{Old: e.ID, New: env, Name: e.Name, Server: where}
	groups := map[uuid.UUID]uuid.UUID{}
	for _, g := range e.Groups {
		gid := uuid.Must(uuid.NewV7())
		var cmd any
		if len(g.ReleaseCommand) > 0 {
			cmd = g.ReleaseCommand
		}
		if _, err := tx.Exec(ctx, `insert into deploy_groups (id, workspace_id, environment_id, name, image_repo, release_command, release_part) values ($1, $2, $3, $4, $5, $6, nullif($7, ''))`,
			gid, c.WorkspaceID, env, g.Name, g.ImageRepo, cmd, g.ReleasePart); err != nil {
			return reviveEnv{}, err
		}
		groups[g.ID] = gid
	}
	ids := map[uuid.UUID]uuid.UUID{}
	isDB := map[uuid.UUID]bool{}
	for _, p := range e.Parts {
		m := reviveMember{Old: p.ID, Name: p.Name, Kind: p.Kind, Points: map[string]revivePoint{}}
		st := services.Defaults()
		if err := json.Unmarshal(p.Settings, &st); err != nil {
			return reviveEnv{}, err
		}
		switch p.Kind {
		case services.KindDatabase:
			ds, err := databases.Of(services.Service{Kind: p.Kind, Settings: st})
			if err != nil {
				return reviveEnv{}, err
			}
			ds.AllowDeveloperTunnel = false
			m.Engine = ds.Engine
			if m.New, err = databases.Create(ctx, tx, d.Box, c.WorkspaceID, newEnv, p.Name, ds); err != nil {
				return reviveEnv{}, err
			}
			isDB[p.ID] = true
		case services.KindApp:
			m.New = uuid.Must(uuid.NewV7())
			var group any
			if p.Group != nil {
				if g, ok := groups[*p.Group]; ok {
					group = g
				}
			}
			source := p.Source
			if len(source) == 0 {
				source = json.RawMessage(`{"active":"registry"}`)
			}
			settings := p.Settings
			if raw, ok := unadopt(st); ok {
				settings = raw
			}
			if _, err := tx.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, group_id, image, tag, settings, source)
				values ($1, $2, $3, 'app', $4, $5, $6, $7, $8, $9)`, m.New, c.WorkspaceID, env, p.Name, group, p.Image, p.Tag, settings, source); err != nil {
				return reviveEnv{}, err
			}
		default:
			continue
		}
		ids[p.ID] = m.New
		rows, err := tx.Query(ctx, `select distinct on (part) part, snapshot_id, storage_id, volumes from deleted_app_points
			where workspace_id = $1 and deleted_app_id = $2 and service_id = $3 and not undo and snapshot_id <> '' order by part, finished_at desc, id desc`, c.WorkspaceID, deleted, p.ID)
		if err != nil {
			return reviveEnv{}, err
		}
		for rows.Next() {
			var part string
			var pt revivePoint
			if err := rows.Scan(&part, &pt.Snapshot, &pt.Storage, &pt.Volumes); err != nil {
				rows.Close()
				return reviveEnv{}, err
			}
			if snapshotName.MatchString(pt.Snapshot) {
				m.Points[part] = pt
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return reviveEnv{}, err
		}
		out.Members = append(out.Members, m)
	}
	for _, p := range e.Parts {
		app, ok := ids[p.ID]
		if !ok || isDB[p.ID] {
			continue
		}
		// In the order they were linked, a moment apart: the first keeps
		// DATABASE_URL (#1257).
		for i, db := range p.Databases {
			if to, ok := ids[db]; ok {
				names := p.Names[db.String()]
				if names == nil {
					names = []string{}
				}
				dbs := p.DBs[db.String()]
				if dbs == nil {
					dbs = []string{}
				}
				if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id, created_at, names, databases, databases_kept, wordpress_names, laravel_names) values ($1, $2, now() + $3::int * interval '1 millisecond', $4, $5, cardinality($5::text[]) > 0, $6, $7) on conflict do nothing`, to, app, i, names, dbs, slices.Contains(p.WordPressNames, db), slices.Contains(p.LaravelNames, db)); err != nil {
					return reviveEnv{}, err
				}
			}
		}
	}
	needs := map[uuid.UUID][]string{}
	for _, v := range e.Variables {
		var part *uuid.UUID
		if v.Part != nil {
			to, ok := ids[*v.Part]
			if !ok || isDB[*v.Part] {
				continue // a new database made its own
			}
			part = &to
		}
		if v.Secret && !v.Linked {
			for old, to := range ids {
				if !isDB[old] && (v.Part == nil || *v.Part == old) && (len(v.LimitedTo) == 0 || slices.Contains(v.LimitedTo, old)) {
					needs[to] = append(needs[to], v.Name)
				}
			}
			continue
		}
		var limited []uuid.UUID
		for _, l := range v.LimitedTo {
			if to, ok := ids[l]; ok {
				limited = append(limited, to)
			}
		}
		if len(v.LimitedTo) > 0 && len(limited) == 0 {
			continue // its parts are gone: no part reads it, and an empty list would mean every part
		}
		meta := variables.CopyVar{Secret: v.Secret, AsFile: v.AsFile, Expand: v.Expand, ForApp: v.ForApp}.Meta(limited)
		if err := variables.Insert(ctx, tx, d.Box, c.WorkspaceID, env, part, v.Name, v.Value, meta); err != nil {
			return reviveEnv{}, err
		}
	}
	for i := range out.Members {
		m := &out.Members[i]
		names := needs[m.New]
		if len(names) == 0 {
			continue
		}
		slices.Sort(names)
		m.Needs = slices.Compact(names)
		s, err := services.Get(ctx, tx, actions.Actor{Kind: actions.ActorSystem}, c.WorkspaceID, m.New)
		if err != nil {
			return reviveEnv{}, err
		}
		s.Settings.RequiredVars = append(s.Settings.RequiredVars, m.Needs...)
		slices.Sort(s.Settings.RequiredVars)
		s.Settings.RequiredVars = slices.Compact(s.Settings.RequiredVars)
		b, _ := json.Marshal(s.Settings)
		if _, err := tx.Exec(ctx, `update services set settings = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, m.New, b); err != nil {
			return reviveEnv{}, err
		}
	}
	return out, nil
}

// storageRestore runs a restore job from a storage on a server.
func (d *Deps) storageRestore(ctx context.Context, ws, storage, server uuid.UUID, b *proto.BackupJob) (proto.JobResult, error) {
	st, err := GetStorage(ctx, d.Pool, ws, storage)
	if err != nil {
		return proto.JobResult{}, err
	}
	secret, err := d.secretOf(st)
	if err != nil {
		return proto.JobResult{}, err
	}
	// The current generation: restic opens every point, old or new, with it.
	wrapped, err := d.CurrentWrap(ctx, ws, server)
	if err != nil {
		return proto.JobResult{}, err
	}
	b.Repo, b.Wrapped = RepoFor(st, ws, secret), wrapped
	res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobBackupRestore, Timeout: backupTimeout, Backup: b}, nil)
	if err != nil {
		return res, fmt.Errorf("could not reach the server: %w", err)
	}
	if !res.OK {
		return res, errors.New(res.Message)
	}
	return res, nil
}

// reviveActor deploys a restored app's parts.
var reviveActor = actions.Actor{Kind: actions.ActorSystem, Label: "Backups", Role: tenancy.RoleOwner}

// revive puts a deleted app's data into its new app, environment by
// environment: files into the new volumes and Redis data in place before
// anything starts, then the databases start and PostgreSQL's data goes in,
// then the apps start, except those waiting for a secret.
func (d *Deps) revive(ctx context.Context, ws, id uuid.UUID) {
	var raw []byte
	if err := d.Pool.QueryRow(ctx, `select detail from deleted_app_restores where workspace_id = $1 and id = $2 and state = 'preparing'`, ws, id).Scan(&raw); err != nil {
		d.logf("backups: restoring a deleted app (%s): %v", id, err)
		return
	}
	var detail reviveDetail
	if err := json.Unmarshal(raw, &detail); err != nil {
		d.logf("backups: restoring a deleted app (%s): %v", id, err)
		return
	}
	fail := func(err error) {
		if _, err2 := d.Pool.Exec(context.WithoutCancel(ctx), `update deleted_app_restores set state = 'failed', error = $2, updated_at = $3
			where id = $1 and state = 'preparing'`, id, sentence(err), d.now()); err2 != nil {
			d.logf("backups: restoring a deleted app (%s): %v", id, err2)
		}
	}
	var words []string
	for _, e := range detail.Environments {
		w, err := d.reviveData(ctx, ws, e)
		if err != nil {
			fail(err)
			return
		}
		words = append(words, w...)
	}
	if _, err := d.Pool.Exec(ctx, `update deleted_app_restores set state = 'ready', words = $2, updated_at = $3 where id = $1 and state = 'preparing'`,
		id, strings.Join(words, " "), d.now()); err != nil {
		d.logf("backups: restoring a deleted app (%s): %v", id, err)
	}
}

// reviveData restores one environment's data and starts what can start; it
// returns what it did and what is left, in sentences.
func (d *Deps) reviveData(ctx context.Context, ws uuid.UUID, e reviveEnv) ([]string, error) {
	var dbs, apps []uuid.UUID
	var restored, waiting []string
	for _, m := range e.Members {
		s, err := services.Get(ctx, d.Pool, actions.Actor{Kind: actions.ActorSystem}, ws, m.New)
		if err != nil {
			return nil, fmt.Errorf("%s is no longer in the new app", m.Name)
		}
		if pt, ok := m.Points[PartVolumes]; ok && len(s.Settings.Volumes) > 0 {
			current := map[string]string{}
			for _, v := range s.Settings.Volumes {
				current[deploys.PartVolume(e.Old, v)] = deploys.PartVolume(e.New, v)
			}
			into, err := storedVolumes(e.Old, pt.Volumes, current)
			if err != nil {
				return nil, fmt.Errorf("restoring the files of %s: %w", m.Name, err)
			}
			if _, err := d.storageRestore(ctx, ws, pt.Storage, e.Server, &proto.BackupJob{SnapshotID: pt.Snapshot, Into: &proto.RestoreTarget{Volumes: into}}); err != nil {
				return nil, fmt.Errorf("restoring the files of %s: %w", m.Name, err)
			}
		}
		if pt, ok := m.Points[PartDatabase]; ok && databases.RedisLike(m.Engine) && len(s.Settings.Volumes) > 0 {
			data := deploys.VolumeName(e.New, s.Settings.Volumes[0].Name)
			if _, err := d.storageRestore(ctx, ws, pt.Storage, e.Server, &proto.BackupJob{SnapshotID: pt.Snapshot, Into: &proto.RestoreTarget{
				Database: &proto.DBRef{ServiceID: m.New.String(), Engine: m.Engine}, Volumes: map[string]string{"data": data}}}); err != nil {
				return nil, fmt.Errorf("restoring the data of %s: %w", m.Name, err)
			}
		}
		if len(m.Points) > 0 {
			restored = append(restored, m.Name)
		}
		switch {
		case m.Kind == services.KindDatabase:
			dbs = append(dbs, m.New)
		case len(m.Needs) > 0:
			waiting = append(waiting, fmt.Sprintf("Set %s on %s, then deploy it.", strings.Join(m.Needs, ", "), m.Name))
		default:
			apps = append(apps, m.New)
		}
	}
	if d.Deploy == nil {
		return nil, errors.New("this control server cannot start services")
	}
	if len(dbs) > 0 {
		if err := d.Deploy(ctx, ws, reviveActor, dbs); err != nil {
			return nil, fmt.Errorf("starting its databases: %w", err)
		}
	}
	for _, m := range e.Members {
		pt, ok := m.Points[PartDatabase]
		if !ok || (m.Engine != databases.Postgres && !databases.OwnDatabaseEach(m.Engine)) {
			continue
		}
		s, err := services.Get(ctx, d.Pool, actions.Actor{Kind: actions.ActorSystem}, ws, m.New)
		if err != nil {
			return nil, err
		}
		ds, err := databases.Of(s)
		if err != nil {
			return nil, err
		}
		// A MariaDB or MySQL part's old users come back locked, as every
		// restore makes them; its apps take them back when their users are
		// made (#96).
		into := &proto.RestoreTarget{Database: databases.Ref(m.New.String(), ds)}
		if _, err := d.storageRestore(ctx, ws, pt.Storage, e.Server, &proto.BackupJob{SnapshotID: pt.Snapshot, Into: into}); err != nil {
			return nil, fmt.Errorf("restoring the data of %s: %w", m.Name, err)
		}
	}
	var words []string
	if len(restored) > 0 {
		words = append(words, "Restored "+strings.Join(restored, ", ")+" in "+e.Name+".")
	}
	if len(apps) > 0 {
		if err := d.Deploy(ctx, ws, reviveActor, apps); err != nil {
			// The data is back; the person can deploy again.
			words = append(words, "Its apps did not start: "+sentence(err)+" Deploy them again from the new app.")
		}
	}
	return append(words, waiting...), nil
}

// removeDeleted removes deleted apps' backups from their storages: those
// whose 30 days ended, and those the person chose to delete now. Without a
// server online that holds the key, it waits for the next tick.
//
// Retention never clears the records of the restore points it forgets, so
// most recorded points of a long-lived app no longer exist and forgetting
// them by name would fail (#1031 review). So, per storage, the app's parts'
// restore points go by their service:<part id> tags, as retention with
// nothing to keep (only what is tagged keep or undo stays), and then those
// kept for good and the undo points go by name. A part's tag names only its
// own restore points, never another app's or the platform's.
func (s *Scheduler) removeDeleted(ctx context.Context, now time.Time) error {
	if err := s.d.dueDeleted(ctx, now); err != nil {
		return err
	}
	rows, err := s.d.Pool.Query(ctx, `select id, workspace_id, name, delete_now, parts from deleted_apps where state = 'removing' order by keep_until, id limit 20`)
	if err != nil {
		return err
	}
	type due struct {
		id, ws    uuid.UUID
		name      string
		deleteNow bool
		parts     []byte
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
		var x due
		return x, r.Scan(&x.id, &x.ws, &x.name, &x.deleteNow, &x.parts)
	})
	if err != nil {
		return err
	}
	var unfinished error
	for _, a := range list {
		rows, err := s.d.Pool.Query(ctx, `select storage_id, array_agg(distinct service_id), array_agg(id),
				coalesce(array_agg(snapshot_id order by snapshot_id) filter (where pinned and snapshot_id <> ''), '{}')
			from deleted_app_points where workspace_id = $1 and deleted_app_id = $2 group by storage_id order by storage_id`, a.ws, a.id)
		if err != nil {
			return err
		}
		type batch struct {
			storage  uuid.UUID
			services []uuid.UUID
			points   []uuid.UUID
			pinned   []string
		}
		batches, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (batch, error) {
			var b batch
			return b, r.Scan(&b.storage, &b.services, &b.points, &b.pinned)
		})
		if err != nil {
			return err
		}
		left := len(batches)
		var removed int
		for _, b := range batches {
			if err := s.forgetParts(ctx, a.ws, b.storage, b.services, b.pinned); err != nil {
				unfinished = fmt.Errorf("removing the backups of the deleted app %s did not finish: %w", a.name, err)
				continue
			}
			if _, err := s.d.Pool.Exec(ctx, `delete from deleted_app_points where workspace_id = $1 and deleted_app_id = $2 and id = any($3)`,
				a.ws, a.id, b.points); err != nil {
				return err
			}
			if a.deleteNow {
				// Their space comes back now, not at the weekly clean-up.
				if _, err := s.d.Pool.Exec(ctx, `update backup_storages set pruned_at = null where workspace_id = $1 and id = $2`, a.ws, b.storage); err != nil {
					return err
				}
			}
			left--
			removed += len(b.points)
		}
		if left > 0 {
			continue
		}
		if err := s.d.finishRemoved(ctx, a.id, a.ws, a.name, a.deleteNow, a.parts, removed, now); err != nil {
			return err
		}
	}
	return unfinished
}

// lateOfDeleted takes a restore point made by run r after its part was
// deleted with its app: the backup was already running at the helper when
// the delete took the run's record with the part (#1174, #1170). Kept with
// the deleted app while its backups are kept; when they are being removed,
// or were already, it is added to them and the removal runs (again), so the
// storage keeps no restore point Stackstead does not know. A part whose app
// kept nothing (a restore copy, or an app without restore points) has its
// point forgotten by name.
func (s *Scheduler) lateOfDeleted(ctx context.Context, r Run, snap string, bytes int64, volumes []string) {
	var app uuid.UUID
	var state string
	err := s.d.Pool.QueryRow(ctx, `select id, state from deleted_apps where workspace_id = $1
		and parts @> jsonb_build_array(jsonb_build_object('id', $2::text)) order by deleted_at desc, id desc limit 1`,
		r.WorkspaceID, r.ServiceID.String()).Scan(&app, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		j, server, err := s.storageJob(ctx, r.WorkspaceID, r.StorageID, &proto.BackupJob{ForgetIDs: []string{snap}})
		if err == nil {
			var res proto.JobResult
			res, err = s.d.Jobs.RunJob(ctx, server, j, nil)
			if err == nil && !res.OK {
				err = errors.New(res.Message)
			}
		}
		if err != nil {
			// Tried again with the storage's next prune, made due now.
			s.d.logf("backups: the restore point %s made after its part %s was deleted was not removed yet: %v", snap, r.ServiceID, err)
			if _, err := s.d.Pool.Exec(ctx, `insert into late_forgets (storage_id, workspace_id, snapshot_id) values ($1, $2, $3)
				on conflict do nothing`, r.StorageID, r.WorkspaceID, snap); err != nil {
				s.d.logf("backups: could not remember the restore point %s to remove: %v", snap, err)
			}
			_, _ = s.d.Pool.Exec(ctx, `update backup_storages set pruned_at = null where workspace_id = $1 and id = $2`, r.WorkspaceID, r.StorageID)
		}
		return
	}
	if err != nil {
		s.d.logf("backups: run %s ended after its part was deleted: %v", r.ID, err)
		return
	}
	if volumes == nil {
		volumes = []string{}
	}
	// Behind the app's row lock, as finishRemoved: without it the removal could
	// end between the two statements here, with this point listed and nobody
	// left to remove it.
	tx, err := s.d.Pool.Begin(ctx)
	if err != nil {
		s.d.logf("backups: run %s ended after its part was deleted: %v", r.ID, err)
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := tx.QueryRow(ctx, `select state from deleted_apps where id = $1 for update`, app).Scan(&state); err != nil {
		s.d.logf("backups: run %s ended after its part was deleted: %v", r.ID, err)
		return
	}
	if _, err := tx.Exec(ctx, `insert into deleted_app_points (id, deleted_app_id, workspace_id, service_id, storage_id, part, snapshot_id, bytes, volumes, finished_at, queued_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		on conflict (id) do update set volumes = excluded.volumes where deleted_app_points.volumes = '{}'`,
		r.ID, app, r.WorkspaceID, r.ServiceID, r.StorageID, r.Part, snap, bytes, volumes, s.d.now(), r.QueuedAt); err != nil {
		s.d.logf("backups: run %s ended after its part was deleted: %v", r.ID, err)
		return
	}
	// Removed already (even if it was still kept when read above, and its
	// 30 days ended meanwhile): the removal runs again and takes this point
	// too. One being removed now waits for it: finishRemoved waits until no
	// point is left.
	tag, err := tx.Exec(ctx, `update deleted_apps set state = 'removing', removed_at = null where id = $1 and state = 'removed'`, app)
	if err == nil {
		err = tx.Commit(ctx)
	}
	if err != nil {
		s.d.logf("backups: run %s ended after its part was deleted: %v", r.ID, err)
		return
	}
	if tag.RowsAffected() > 0 || state != DeletedKept {
		s.d.kickScheduler()
	}
}

// errNoHolderNow: no server online holds the key; the removal waits.
var errNoHolderNow = errors.New("no server that holds the backup key is online")

// forgetParts forgets every restore point of the parts in a storage: by
// their tags, then the pinned ones (kept for good, undo) by name.
func (s *Scheduler) forgetParts(ctx context.Context, ws, storage uuid.UUID, parts []uuid.UUID, pinned []string) error {
	tags := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == uuid.Nil {
			continue
		}
		tags = append(tags, "service:"+p.String())
	}
	// Never a forget without a part's tag: with nothing to keep it would
	// remove every app's restore points in the storage.
	if len(tags) == 0 {
		return errors.New("no part to remove restore points of")
	}
	run := func(b *proto.BackupJob) error {
		j, server, err := s.storageJob(ctx, ws, storage, b)
		if err != nil {
			return errNoHolderNow
		}
		res, err := s.d.Jobs.RunJob(ctx, server, j, nil)
		if err != nil {
			return err
		}
		if !res.OK {
			return errors.New(res.Message)
		}
		return nil
	}
	// All: a helper that knows it takes the pinned points too, by the names
	// restic lists now (#1170); an older one keeps them, for the step below.
	if err := run(&proto.BackupJob{Tags: tags, Keep: &proto.Retention{}, All: true}); err != nil {
		return err
	}
	// Names go to restic as arguments: only what restic itself names.
	names := slices.DeleteFunc(slices.Clone(pinned), func(x string) bool { return !snapshotName.MatchString(x) })
	if len(names) == 0 {
		return nil
	}
	// A name restic no longer knows is gone already (taken above, or out of
	// date): it never holds the removal up, and goes with the records.
	if err := run(&proto.BackupJob{ForgetIDs: names}); err != nil && !gone(err) {
		return err
	}
	return nil
}

// gone reports whether restic's error says the restore point named no
// longer exists. Only that wording: a failure to read the bucket keeps the
// removal waiting, so no point is left behind unrecorded.
func gone(err error) bool {
	return strings.Contains(strings.ToLower(err.Error()), "no matching id")
}

// dueDeleted moves the deleted apps whose 30 days ended to removing, except
// one being restored into a new app now. The rows are locked first, so a
// restore started at the same moment (which locks the row too) is seen by
// the check that follows, in a statement of its own.
func (d *Deps) dueDeleted(ctx context.Context, now time.Time) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	rows, err := tx.Query(ctx, `select id from deleted_apps where state = 'kept' and keep_until <= $1 order by id for update`, now)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `update deleted_apps a set state = 'removing' where id = any($1) and state = 'kept'
		and not exists (select 1 from deleted_app_restores r where r.deleted_app_id = a.id and r.workspace_id = a.workspace_id and r.state = 'preparing')`, ids); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// finishRemoved marks a deleted app's backups gone, takes it out of the
// bucket map, and says so in Activity.
func (d *Deps) finishRemoved(ctx context.Context, id, ws uuid.UUID, name string, deleteNow bool, partsJSON []byte, removed int, now time.Time) error {
	var parts []DeletedPart
	_ = json.Unmarshal(partsJSON, &parts)
	ids := make([]uuid.UUID, 0, len(parts))
	for _, p := range parts {
		ids = append(ids, p.ID)
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The row first, in a statement of its own, so the next one sees a point
	// added by whoever held it.
	if _, err := tx.Exec(ctx, `select 1 from deleted_apps where id = $1 for update`, id); err != nil {
		return err
	}
	// Not while a point is still listed: one that arrived late (a backup
	// that ended after the delete) waits for the next removal (#1174).
	tag, err := tx.Exec(ctx, `update deleted_apps set state = 'removed', removed_at = $2 where id = $1 and state = 'removing'
		and not exists (select 1 from deleted_app_points p where p.deleted_app_id = $1)`, id, now)
	if err != nil || tag.RowsAffected() == 0 {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from backup_map_entries where workspace_id = $1 and service_id = any($2)`, ws, ids); err != nil {
		return err
	}
	{
		why := "its 30 days ended"
		if deleteNow {
			why = "as asked when it was deleted"
		}
		noun := "restore points"
		if removed == 1 {
			noun = "restore point"
		}
		if err := activity.Insert(ctx, tx, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Backups", Action: "backup.deleted.removed",
			TargetKind: "deleted_app", TargetID: id.String(),
			Summary: fmt.Sprintf("Removed the backups of the deleted app %s (%d %s) from their storage, %s. They can no longer be restored.", name, removed, noun, why)}); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// recoverRevives fails restores of deleted apps a previous control server
// left preparing: their work stopped with it.
func (d *Deps) recoverRevives(ctx context.Context) error {
	_, err := d.Pool.Exec(ctx, `update deleted_app_restores set state = 'failed', updated_at = $1,
		error = 'The control server restarted while this restore was putting the data back. Delete the new app and restore it again.'
		where state = 'preparing'`, d.now())
	return err
}

// unadopt gives a revived part a volume of its own where the deleted one
// had adopted Docker's anonymous volume (#227): data-<first 12 characters>,
// which its files backup restores into (storedVolumes matches the names).
// ok is false when nothing was adopted.
func unadopt(st services.Settings) (json.RawMessage, bool) {
	changed := false
	for i := range st.Volumes {
		if v := &st.Volumes[i]; v.Adopted && proto.IsAnonVolume(v.Name) {
			v.Name, v.Adopted, changed = "data-"+v.Name[:12], false, true
		}
	}
	for i := range st.ImageFolders {
		st.ImageFolders[i].Was = "" // the old part's volume, not this one's
	}
	if !changed {
		return nil, false
	}
	raw, err := json.Marshal(st)
	return raw, err == nil
}
