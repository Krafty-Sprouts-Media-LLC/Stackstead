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
// mem_used) is compared first: below it with noeviction is refused, and so
// is a lower limit with noeviction when it was not read lately; with an
// evicting policy, or a change to one on a Redis near its limit, it is said
// in plain words and applied only on the person's yes. Any other staged
// change its restart applies is named, before and after, and needs the yes
// too; Activity says what the restart did.
package deploys

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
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
			var risk redisRisk
			if deployed {
				if risk, err = e.redisRisks(ctx, tx, c.WorkspaceID, s, was, now); err != nil {
					return actions.Result{}, err
				}
				if len(risk.asks) > 0 && !in.Confirm {
					return actions.Result{}, actions.Invalid(strings.Join(risk.asks, " ") + " " + RedisConfirmWords)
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
				IncludeStaged: true, keepTag: true, label: "Changed its Redis settings"})
			if err != nil {
				return actions.Result{}, err
			}
			// What the restart does to its data, from what redisRisks found.
			switch {
			case now.Persistence == "none" && was.Persistence != "none":
				summary += " It keeps no data across restarts now, so this restart empties it."
			case risk.loses != "":
				summary += " It restarts once; " + risk.loses + "."
			default:
				summary += " It restarts once; its data stays."
			}
			if len(risk.others) > 0 {
				summary += " The restart also applied: " + strings.Join(risk.others, "; ") + "."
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
const redisFresh = 3 * time.Minute // readings come every minute (#1494 item 13)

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

// redisRisk is what a change of a running Redis's settings would do beyond
// the settings themselves.
type redisRisk struct {
	// asks are sentences that need the person's yes.
	asks []string
	// loses says, for Activity, which keys the change lets Redis delete;
	// empty when it deletes none.
	loses string
	// others are the other staged changes its restart applies, in words.
	others []string
}

// redisRisks says what a change of a running Redis's settings would lose
// and what else its restart applies; a change that would leave it refusing
// writes is refused (an *actions.InvalidError).
func (e *Engine) redisRisks(ctx context.Context, tx pgx.Tx, ws uuid.UUID, s services.Service, was, now databases.RedisSettings) (redisRisk, error) {
	var r redisRisk
	used, known, err := redisHolds(ctx, tx, s.ID)
	if err != nil {
		return r, err
	}
	lower := now.MaxmemoryBytes > 0 && (was.MaxmemoryBytes == 0 || now.MaxmemoryBytes < was.MaxmemoryBytes)
	evicting := now.Policy != "noeviction"
	toEvicting := evicting && now.Policy != was.Policy
	// To noeviction from one that deletes keys: once full, every write is
	// refused (#1494 item 15).
	toNoeviction := !evicting && was.Policy != "noeviction"
	switch {
	case lower && !known && !evicting:
		return r, actions.Invalid(fmt.Sprintf("Stackstead has not read how much %s holds in the last %d minutes, so a lower limit was not applied: if it holds more than %s, with noeviction it would refuse every write after the restart. Try again once it has been read (its server's helper reads it every minute while it is connected).",
			s.Name, int(redisFresh/time.Minute), sizeWords(now.MaxmemoryBytes)))
	case lower && !known:
		r.asks = append(r.asks, fmt.Sprintf("Stackstead has not read how much %s holds in the last %d minutes. If it holds more than %s, after the restart it %s.",
			s.Name, int(redisFresh/time.Minute), sizeWords(now.MaxmemoryBytes), overWords(now.Policy)))
		r.loses = "any keys over the new limit are deleted (" + now.Policy + ")"
	case lower && used > now.MaxmemoryBytes && !evicting:
		return r, actions.Invalid(fmt.Sprintf("%s holds %s now, more than %s. With noeviction it would refuse every write after the restart. Choose a limit above %s, or let it delete keys when full.",
			s.Name, sizeWords(used), sizeWords(now.MaxmemoryBytes), sizeWords(used)))
	case lower && used > now.MaxmemoryBytes:
		r.asks = append(r.asks, fmt.Sprintf("%s holds %s now. Under a %s limit it %s: about %s goes, and only a backup brings it back.",
			s.Name, sizeWords(used), sizeWords(now.MaxmemoryBytes), overWords(now.Policy), sizeWords(used-now.MaxmemoryBytes)))
		r.loses = "keys over the new limit, about " + sizeWords(used-now.MaxmemoryBytes) + ", are deleted (" + now.Policy + ")"
	case lower && used*100 >= now.MaxmemoryBytes*redisNear:
		// Close to the new limit, with no room left (#1494 item 14).
		r.asks = append(r.asks, fmt.Sprintf("%s holds %s now, close to the new %s limit. When full it %s.",
			s.Name, sizeWords(used), sizeWords(now.MaxmemoryBytes), overWords(now.Policy)))
		r.loses = "when full it now " + overWords(now.Policy)
	}
	if limit := now.MaxmemoryBytes; (toEvicting || toNoeviction) && limit > 0 && len(r.asks) == 0 && (!known || used*100 >= limit*redisNear) {
		held := "may be near"
		if known {
			held = fmt.Sprintf("holds %s of", sizeWords(used))
		}
		r.asks = append(r.asks, fmt.Sprintf("%s %s its %s limit. With %s, when full it %s.",
			s.Name, held, sizeWords(limit), now.Policy, overWords(now.Policy)))
		r.loses = "when full it now " + overWords(now.Policy)
	}
	if r.others, err = e.redisAlong(ctx, tx, ws, s); err != nil {
		return r, err
	}
	if len(r.others) > 0 {
		r.asks = append(r.asks, "The restart also applies the other changes waiting for "+s.Name+": "+strings.Join(r.others, "; ")+".")
	}
	return r, nil
}

// redisAlong says the other staged changes a Redis settings deploy applies:
// its own staged settings and image (its tag stays the live one), and the
// staged variables it resolves, the environment's shared ones included
// (variables.Refs). Its REDIS_CONFIG is the change itself.
func (e *Engine) redisAlong(ctx context.Context, tx pgx.Tx, ws uuid.UUID, s services.Service) ([]string, error) {
	staged, err := Pending(ctx, tx, e.d.Box, ws, s.EnvironmentID)
	if err != nil {
		return nil, err
	}
	refs, deleted, err := variables.Refs(ctx, tx, ws, s.ID)
	if err != nil {
		return nil, err
	}
	resolves := map[string]bool{}
	for _, r := range refs {
		resolves[r.ID.String()] = true
	}
	for _, id := range deleted {
		resolves[id.String()] = true
	}
	var out []string
	for _, c := range staged {
		own := c.ServiceID != nil && *c.ServiceID == s.ID
		switch {
		case c.Kind == KindVariable && own && c.Target == "REDIS_CONFIG":
		case c.Kind == KindVariable && resolves[c.ID]:
			out = append(out, variableWords(c))
		case c.Kind == KindSettings && own:
			out = append(out, "its setting "+c.Target+", from "+quoteShort(c.Before)+" to "+quoteShort(c.After))
		case c.Kind == KindImage && own && c.Target == "image":
			out = append(out, "its image, from "+c.Before+" to "+s.Image+":"+s.LiveTag)
		}
	}
	return out, nil
}

// variableWords says a staged variable change, never a secret's value.
func variableWords(c StagedChange) string {
	name := "the variable " + c.Target
	if c.ServiceID == nil {
		name = "the shared variable " + c.Target
	}
	switch {
	case c.Change == "deleted":
		return name + ", deleted"
	case c.Secret:
		return name + ", " + c.Change + " (secret)"
	case c.Change == "added":
		return name + ", set to " + quoteShort(c.After)
	default:
		return name + ", from " + quoteShort(c.Before) + " to " + quoteShort(c.After)
	}
}

// quoteShort quotes a value, cut to a length that fits in a sentence.
func quoteShort(v string) string {
	if r := []rune(v); len(r) > 40 {
		v = string(r[:40]) + "…"
	}
	return strconv.Quote(v)
}

// overWords says what a Redis over its limit does with a policy.
func overWords(policy string) string {
	switch {
	case policy == "noeviction":
		return "keeps every key and refuses every write"
	case strings.HasPrefix(policy, "volatile-"):
		return "deletes keys that have an expiry (" + policy + ") until it fits, and refuses writes if those are not enough"
	}
	return "deletes keys (" + policy + ") until it fits"
}
