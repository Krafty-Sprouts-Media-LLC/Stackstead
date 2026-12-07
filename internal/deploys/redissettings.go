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
//
// A smaller memory limit, or a policy that deletes keys, can lose data too
// (#116 review): a Redis restarted under a limit below what it holds loads
// everything, then deletes keys down to the limit (an evicting policy) or
// refuses every write (noeviction). So what it holds now (its last read,
// mem_used) is compared first: below it with noeviction is refused; with an
// evicting policy, or a change to one on a Redis near its limit, it is said
// in plain words and applied only on the person's yes. So are the other
// changes staged for it, which its restart takes along.
package deploys

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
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
				// Confirm is the person's yes to what the words asked about.
				Confirm bool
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
			if deployed {
				asks, err := e.redisRisks(ctx, tx, c.WorkspaceID, s, was, now)
				if err != nil {
					return actions.Result{}, err
				}
				if len(asks) > 0 && !in.Confirm {
					return actions.Result{}, actions.Invalid(strings.Join(asks, " ") + " " + RedisConfirmWords)
				}
			}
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
			} else if now.MaxmemoryBytes > 0 && (was.MaxmemoryBytes == 0 || now.MaxmemoryBytes < was.MaxmemoryBytes) && now.Policy != "noeviction" {
				summary += " It restarts once; keys over the new limit are deleted (" + now.Policy + ")."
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

// RedisConfirmWords end the words of a Redis change that needs the person's
// yes; the dashboard asks with the words before them.
const RedisConfirmWords = "Confirm to apply."

// redisFresh is how recent a read of what Redis holds must be to go by.
const redisFresh = 15 * time.Minute

// redisNear is how full of its limit a Redis is "near" it, in percent.
const redisNear = 90

// redisHolds is what a Redis held at its last read (used_memory), and false
// when it was not read in the last redisFresh.
func redisHolds(ctx context.Context, tx pgx.Tx, id uuid.UUID) (int64, bool, error) {
	var used float64
	err := tx.QueryRow(ctx, `select value from database_samples where service_id = $1 and name = 'mem_used' and at > now() - make_interval(secs => $2)
		order by at desc limit 1`, id, redisFresh.Seconds()).Scan(&used)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return int64(used), err == nil, err
}

// redisRisks says what a change of a running Redis's settings would lose, as
// sentences that need the person's yes; a change that would leave it
// refusing writes is refused (an *actions.InvalidError). None: it is safe.
func (e *Engine) redisRisks(ctx context.Context, tx pgx.Tx, ws uuid.UUID, s services.Service, was, now databases.RedisSettings) ([]string, error) {
	var asks []string
	used, known, err := redisHolds(ctx, tx, s.ID)
	if err != nil {
		return nil, err
	}
	lower := now.MaxmemoryBytes > 0 && (was.MaxmemoryBytes == 0 || now.MaxmemoryBytes < was.MaxmemoryBytes)
	evicting := now.Policy != "noeviction"
	toEvicting := evicting && now.Policy != was.Policy
	switch {
	case lower && !known:
		asks = append(asks, fmt.Sprintf("Stackstead has not read how much %s holds in the last %d minutes. If it holds more than %s, after the restart it %s.",
			s.Name, int(redisFresh/time.Minute), sizeWords(now.MaxmemoryBytes), overWords(now.Policy)))
	case lower && used > now.MaxmemoryBytes && !evicting:
		return nil, actions.Invalid(fmt.Sprintf("%s holds %s now, more than %s. With noeviction it would refuse every write after the restart. Choose a limit above %s, or let it delete keys when full.",
			s.Name, sizeWords(used), sizeWords(now.MaxmemoryBytes), sizeWords(used)))
	case lower && used > now.MaxmemoryBytes:
		asks = append(asks, fmt.Sprintf("%s holds %s now. Under a %s limit it %s: about %s goes, and only a backup brings it back.",
			s.Name, sizeWords(used), sizeWords(now.MaxmemoryBytes), overWords(now.Policy), sizeWords(used-now.MaxmemoryBytes)))
	}
	if limit := now.MaxmemoryBytes; toEvicting && limit > 0 && len(asks) == 0 && (!known || used*100 >= limit*redisNear) {
		held := "may be near"
		if known {
			held = fmt.Sprintf("holds %s of", sizeWords(used))
		}
		asks = append(asks, fmt.Sprintf("%s %s its %s limit. With %s it deletes keys to make room when full, instead of refusing writes.",
			s.Name, held, sizeWords(limit), now.Policy))
	}
	if len(asks) == 0 {
		return nil, nil
	}
	staged, err := Pending(ctx, tx, e.d.Box, ws, s.EnvironmentID)
	if err != nil {
		return nil, err
	}
	var others []string
	for _, c := range staged {
		if c.ServiceID != nil && *c.ServiceID == s.ID && c.Target != "REDIS_CONFIG" {
			others = append(others, c.Target)
		}
	}
	if len(others) > 0 {
		asks = append(asks, "The restart also applies the other changes waiting for "+s.Name+": "+strings.Join(slices.Compact(others), ", ")+".")
	}
	return asks, nil
}

// overWords says what a Redis over its limit does with a policy.
func overWords(policy string) string {
	if strings.HasPrefix(policy, "volatile-") {
		return "deletes keys that have an expiry (" + policy + ") until it fits, and refuses writes if those are not enough"
	}
	return "deletes keys (" + policy + ") until it fits"
}
