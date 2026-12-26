// A database's Memory & CPU, Stop and Start (#1034), by admins and owners,
// each recorded in Activity.
//
// A new memory or CPU limit restarts it once (a deploy of what runs, with
// the new limits); its data stays. Stop holds it stopped (Paused, in its
// settings and in what runs): its server removes its container and keeps
// its data, and no deploy runs it until Start. While it is stopped, a new
// limit waits; Start deploys what it runs, with any new limits, so the
// server's record of what runs is made anew.
package deploys

import (
	"context"
	"fmt"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// redisRoom is the room a Redis needs above its own memory limit
// (maxmemory) for its connections and its copy-on-write while it saves.
const redisRoom = databases.RedisRoom

// databaseFor is the database id names, which the caller may see.
func databaseFor(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (services.Service, databases.Settings, error) {
	s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, id)
	if err != nil {
		return s, databases.Settings{}, err
	}
	d, err := databases.Of(s)
	if err != nil {
		return s, d, actions.Invalid(s.Name + " is not a database.")
	}
	return s, d, nil
}

// Stopped reports whether a database is held stopped (#1034), or an app part
// someone stopped (#2192). An app part Stackstead itself holds (an import, a
// conversion) has its own rules and is not one.
func Stopped(s services.Service) bool {
	return s.Settings.Paused && (s.Kind == services.KindDatabase || !s.Settings.Held)
}

func (e *Engine) serverOf(ctx context.Context, tx pgx.Tx, s services.Service) (uuid.UUID, error) {
	var server uuid.UUID
	err := tx.QueryRow(ctx, `select server_id from environments where workspace_id = $1 and id = $2`, s.WorkspaceID, s.EnvironmentID).Scan(&server)
	return server, err
}

// pushAfter tells the database's server what to run once the change is
// committed.
func (e *Engine) pushAfter(server uuid.UUID) func() {
	return func() { _ = e.PushDesired(context.Background(), server, nil) }
}

// registerDatabaseControlActions adds database.size, database.stop and
// database.start.
func (e *Engine) registerDatabaseControlActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.size", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID  uuid.UUID
				MemoryBytes *int64
				CPU         *float64
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, d, err := databaseFor(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := refuseMoving(ctx, tx, s); err != nil {
				return actions.Result{}, err
			}
			mem, cpu := s.Settings.MemoryBytes, s.Settings.CPU
			if in.MemoryBytes != nil {
				mem = *in.MemoryBytes
			}
			if in.CPU != nil {
				cpu = *in.CPU
			}
			switch {
			case mem < 0 || cpu < 0 || cpu > 64:
				return actions.Result{}, actions.Invalid("Give a memory limit of 0 or more, and a CPU limit from 0 to 64.")
			case mem > 0 && mem < databases.MinMemoryBytes(d.Engine):
				return actions.Result{}, actions.Invalid(fmt.Sprintf("%s needs at least %s of memory to start and back up. Give it %s or more, or no limit.",
					s.Name, sizeWords(databases.MinMemoryBytes(d.Engine)), sizeWords(databases.MinMemoryBytes(d.Engine))))
			case mem > 0 && databases.RedisLike(d.Engine) && d.Redis.MaxmemoryBytes > 0 && mem < d.Redis.MaxmemoryBytes+redisRoom:
				return actions.Result{}, actions.Invalid(fmt.Sprintf("%s's Redis memory limit lets it keep up to %s, so it needs at least %s. Give it more, or lower the Redis memory limit first.",
					s.Name, sizeWords(d.Redis.MaxmemoryBytes), sizeWords(d.Redis.MaxmemoryBytes+redisRoom)))
			case mem == s.Settings.MemoryBytes && cpu == s.Settings.CPU:
				return actions.Result{}, actions.Invalid("Those are the memory and CPU " + s.Name + " has already.")
			}
			if _, err := tx.Exec(ctx, `update services set settings = settings || jsonb_build_object('memoryBytes', $3::bigint, 'cpu', $4::float8)
				where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, mem, cpu); err != nil {
				return actions.Result{}, err
			}
			summary := "Changed " + s.Name + "'s memory and CPU: " + memoryWords(mem) + ", " + cpuWords(cpu) + "."
			switch {
			case s.LiveSettings == nil || s.LiveTag == "":
				return actions.Result{Output: map[string]any{"ok": true}, Activity: activityEntry(summary+" They apply at its first start.", "service", s.ID)}, nil
			case Stopped(s):
				return actions.Result{Output: map[string]any{"ok": true}, Activity: activityEntry(summary+" It is stopped; they apply when it starts again.", "service", s.ID)}, nil
			}
			id := s.ID
			// What runs, with only the new limits: other staged changes stay
			// staged for the next deploy (#1034 review).
			dep, err := e.Create(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: &id, Tag: s.LiveTag, Trigger: TriggerDashboard, Actor: c.Actor,
				limits: &limits{mem, cpu}, label: labelLimits})
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:      map[string]any{"deploymentId": dep},
				Activity:    activityEntry(summary+" It restarts once; its data stays.", "service", s.ID),
				AfterCommit: func() { e.Start(dep) },
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.stop", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, _, err := databaseFor(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := refuseMoving(ctx, tx, s); err != nil {
				return actions.Result{}, err
			}
			switch {
			case Stopped(s):
				return actions.Result{}, actions.Invalid(s.Name + " is stopped already.")
			case s.LiveSettings == nil:
				return actions.Result{}, actions.Invalid(s.Name + " has not started yet, so there is nothing to stop.")
			}
			if err := busy(ctx, tx, c.WorkspaceID, s); err != nil {
				return actions.Result{}, err
			}
			server, err := e.serverOf(ctx, tx, s)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update services set settings = (settings - 'held') || '{"paused": true}', live_settings = (live_settings - 'held') || '{"paused": true}'
				where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:      map[string]any{"ok": true},
				Activity:    activityEntry("Stopped "+s.Name+". Its data and settings are kept; the parts that use it cannot reach it until it starts again.", "service", s.ID),
				AfterCommit: e.pushAfter(server),
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.start", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, _, err := databaseFor(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := refuseMoving(ctx, tx, s); err != nil {
				return actions.Result{}, err
			}
			if !Stopped(s) {
				return actions.Result{}, actions.Invalid(s.Name + " is not stopped.")
			}
			if _, err := tx.Exec(ctx, `update services set settings = settings - 'paused',
				live_settings = case when live_settings is null then null else live_settings - 'paused' end
				where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID); err != nil {
				return actions.Result{}, err
			}
			// A deploy of what it ran, with any limits changed while stopped;
			// other staged changes stay staged (#1034 review).
			id := s.ID
			dep, err := e.Create(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: &id, Tag: s.LiveTag, Trigger: TriggerDashboard, Actor: c.Actor,
				limits: &limits{s.Settings.MemoryBytes, s.Settings.CPU}, label: labelStarted})
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:      map[string]any{"deploymentId": dep},
				Activity:    activityEntry("Started "+s.Name+" again.", "service", s.ID),
				AfterCommit: func() { e.Start(dep) },
			}, nil
		},
	})
}

// refuseMoving refuses Memory & CPU, Stop and Start of a database a move
// has locked: the move copies it as it is, so nothing restarts or resizes
// it until the move ends (#546).
func refuseMoving(ctx context.Context, tx pgx.Tx, s services.Service) error {
	return moves.Refuse(ctx, tx, "Changing its size, Stop and Start wait until the move ends.", s.ID)
}

// busy refuses to stop a database while it is being deployed, data is put
// back into it (a restore applying, its own or its app's), it moves to a
// new version, or a backup, a point-in-time base backup or a snapshot of it
// runs: each needs it running, and a deploy that ends would run it again.
// A restore test only reads a backup into a copy, so it does not count.
func busy(ctx context.Context, tx pgx.Tx, ws uuid.UUID, s services.Service) error {
	var deploying, restoring, upgrading, backingUp, baseBackup bool
	if err := tx.QueryRow(ctx, `select
			exists (select 1 from deployments where workspace_id = $1 and status in ('queued', 'running') and (service_id = $2 or $2 = any(service_ids))),
			exists (select 1 from restores where workspace_id = $1 and not test and state = 'applying'
				and (service_id = $2 or detail->'members' @> jsonb_build_array(jsonb_build_object('live', $2::text)))),
			exists (select 1 from database_upgrade_runs where workspace_id = $1 and database_id = $2 and state = 'running'),
			exists (select 1 from backup_runs where workspace_id = $1 and service_id = $2 and status = 'running'),
			exists (select 1 from pitr_base_backups where workspace_id = $1 and service_id = $2 and status = 'running')`, ws, s.ID).Scan(&deploying, &restoring, &upgrading, &backingUp, &baseBackup); err != nil {
		return err
	}
	switch {
	case deploying:
		return actions.Invalid(s.Name + " is being deployed. Stop it once that has ended.")
	case restoring:
		return actions.Invalid(s.Name + " is being restored. Stop it once the restore has ended.")
	case upgrading:
		return actions.Invalid(s.Name + " is moving to a new version. Stop it once that has ended.")
	case backingUp:
		return actions.Invalid(s.Name + " is being backed up. Stop it once the backup has ended, so the backup is whole.")
	case baseBackup:
		return actions.Invalid(s.Name + " is taking its point-in-time base backup. Stop it once that has ended.")
	case databases.IsSnapshotting(s.ID):
		return actions.Invalid("A snapshot of " + s.Name + " is being taken. Stop it once that has ended.")
	}
	return nil
}

func memoryWords(b int64) string {
	if b <= 0 {
		return "no memory limit"
	}
	return sizeWords(b)
}

func sizeWords(b int64) string {
	if b >= 1<<30 && b%(1<<30) == 0 {
		return strconv.FormatInt(b>>30, 10) + " GB"
	}
	return strconv.FormatInt(b>>20, 10) + " MB"
}

func cpuWords(c float64) string {
	switch {
	case c <= 0:
		return "no CPU limit"
	case c == 0.5:
		return "half a CPU"
	case c == 1:
		return "1 CPU"
	}
	return strconv.FormatFloat(c, 'f', -1, 64) + " CPUs"
}

// The labels of the deploys a database's own controls make. A retry of one
// deploys what it planned and nothing staged, as the first attempt did.
const (
	labelLimits  = "Changed its memory and CPU"
	labelStarted = "Started again"
	// labelPGVector marks database.pgvector.on's deploy: only Turn on
	// itself runs it again (#1453 review).
	labelPGVector = "Turned on pgvector"
)

// stoppedWords says why a database is held stopped, as far as Stackstead's
// records go (#1683): its import is still looking on the server for data an
// earlier run of the stack left (a deploy goes on once that is done), the
// import failed (it stays held until imported again), or someone stopped it.
func stoppedWords(ctx context.Context, q db.Querier, s services.Service) error {
	if s.Kind != services.KindDatabase {
		return actions.Invalid(s.Name + " is stopped, so nothing was deployed. Choose Start first.")
	}
	var state, reason string
	err := q.QueryRow(ctx, `select state, reason from mysql_conversions
		where workspace_id = $1 and database_id = $2 and kind = 'import' order by started_at desc limit 1`, s.WorkspaceID, s.ID).Scan(&state, &reason)
	switch {
	case err == nil && state == "running":
		return actions.Invalid(s.Name + " waits while Stackstead looks on the server for data an earlier run of the stack left. It can be deployed when that is done, a few seconds.")
	case err == nil && state == "failed":
		return actions.Invalid(s.Name + " is held: its import failed. " + reason + " Open " + s.Name + " to import again, or remove it.")
	}
	return actions.Invalid(s.Name + " is stopped. Start it again on its Settings first.")
}
