// Changing a Redis's settings after it was made (#116): its memory limit,
// what it does when memory is full, and how it keeps its data. Admins and
// owners; it restarts once with the new settings, recorded in Activity.
//
// How it keeps its data is the dangerous one: a Redis restarted with
// appendonly yes and no append-only file starts empty (tested on
// redis:8.12). So before anything is saved, the running Redis is readied on
// its server (proto/redis.go): appendonly on and its file written, or a
// snapshot saved. If that fails, nothing changes. Moving to "none" keeps no
// data across restarts at all, which the dashboard says before.
package deploys

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// registerRedisSettingsAction adds database.redis.settings.
func (e *Engine) registerRedisSettingsAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.redis.settings", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID     uuid.UUID
				MaxmemoryBytes *int64
				Policy         *string
				Persistence    *string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, was, err := databases.RedisOf(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			now := was
			if in.MaxmemoryBytes != nil {
				now.MaxmemoryBytes = *in.MaxmemoryBytes
			}
			if in.Policy != nil {
				now.Policy = *in.Policy
			}
			if in.Persistence != nil {
				now.Persistence = *in.Persistence
			}
			if err := databases.CheckRedis(&now); err != nil {
				return actions.Result{}, err
			}
			if now == was {
				return actions.Result{}, actions.Invalid("Those are the settings " + s.Name + " has already.")
			}
			// What Redis keeps must fit in its memory limit, with room (#1034).
			if lim := s.Settings.MemoryBytes; lim > 0 && now.MaxmemoryBytes > 0 && now.MaxmemoryBytes+redisRoom > lim {
				return actions.Result{}, actions.Invalid(fmt.Sprintf("%s may use %s of memory, so Redis may keep up to %s. Raise its memory under Memory & CPU first, or keep less.",
					s.Name, sizeWords(lim), sizeWords(lim-redisRoom)))
			}
			deployed := s.LiveSettings != nil && s.LiveTag != ""
			// Ready the running Redis before anything is saved.
			if deployed && now.Persistence != was.Persistence && now.Persistence != "none" {
				var server uuid.UUID
				if err := tx.QueryRow(ctx, `select server_id from environments where id = $1`, s.EnvironmentID).Scan(&server); err != nil {
					return actions.Result{}, err
				}
				res, err := e.job(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobRedisPersist, Timeout: 12 * time.Minute,
					Service: proto.DesiredService{ID: s.ID.String(), Name: s.Name}, RedisPersist: &proto.RedisPersistJob{Persistence: now.Persistence}})
				switch {
				case err != nil:
					return actions.Result{}, actions.Invalid("The server running " + s.Name + " did not answer, so nothing was changed. Try again when it is back.")
				case !res.OK:
					return actions.Result{}, actions.Invalid(res.Message + " Nothing was changed.")
				}
			}
			if err := databases.SaveRedis(ctx, tx, e.d.Box, c, s.ID, now); err != nil {
				return actions.Result{}, err
			}
			summary := "Changed " + s.Name + "'s Redis settings: " + redisWords(now) + "."
			if !deployed {
				return actions.Result{Output: map[string]any{"ok": true}, Activity: activityEntry(summary+" They apply at its first deploy.", "service", s.ID)}, nil
			}
			id := s.ID
			dep, err := e.Create(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: &id, Tag: s.LiveTag, Trigger: TriggerDashboard, Actor: c.Actor,
				IncludeStaged: true, label: "Changed its Redis settings"})
			if err != nil {
				return actions.Result{}, err
			}
			if now.Persistence == "none" && was.Persistence != "none" {
				summary += " It keeps no data across restarts now, so this restart empties it."
			} else {
				summary += " It restarts once; its data stays."
			}
			return actions.Result{
				Output:      map[string]any{"deploymentId": dep},
				Activity:    activityEntry(summary, "service", s.ID),
				AfterCommit: func() { e.Start(dep) },
			}, nil
		},
	})
}

// redisWords says Redis settings as people read them.
func redisWords(r databases.RedisSettings) string {
	limit := "no memory limit"
	if r.MaxmemoryBytes > 0 {
		limit = "a memory limit of " + strconv.FormatInt(r.MaxmemoryBytes>>20, 10) + " MB"
	}
	keeps := map[string]string{"none": "keeps nothing (a cache)", "rdb": "snapshots", "aof": "every write"}[r.Persistence]
	return limit + ", " + r.Policy + " when full, " + keeps
}
