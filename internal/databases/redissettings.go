package databases

// A Redis's settings changed after it was made (#116): its memory limit,
// what it does when memory is full, and how it keeps its data. They live in
// its config file (the REDIS_CONFIG variable, mounted as a file) and in its
// settings; both change here, and the deploy that follows restarts it with
// them. A change of persistence needs the running Redis readied first
// (proto/redis.go), which the caller does before this.

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// CheckRedis checks Redis settings and fills in the defaults.
func CheckRedis(r *RedisSettings) error { return checkRedis(r) }

// RedisOf is a Redis (or Valkey) database's service and its settings now.
func RedisOf(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (services.Service, RedisSettings, error) {
	s, d, err := getDatabase(ctx, tx, c, id)
	if err != nil {
		return s, RedisSettings{}, err
	}
	if !RedisLike(d.Engine) {
		return s, RedisSettings{}, actions.Invalid(s.Name + " is PostgreSQL; these settings are Redis's and Valkey's.")
	}
	r := d.Redis
	_ = checkRedis(&r) // the defaults it runs with
	return s, r, nil
}

// SaveRedis writes new Redis settings to its config file and its settings,
// keeping its password.
func SaveRedis(ctx context.Context, tx pgx.Tx, box *secrets.Box, c actions.Call, id uuid.UUID, r RedisSettings) error {
	s, d, err := getDatabase(ctx, tx, c, id)
	if err != nil {
		return err
	}
	conf, err := variables.ValueOf(ctx, tx, box, c.WorkspaceID, s.ID, "REDIS_CONFIG")
	if err != nil {
		return err
	}
	pw := ""
	for _, l := range strings.Split(conf, "\n") {
		if p, ok := strings.CutPrefix(l, "requirepass "); ok {
			pw = strings.TrimSpace(p)
		}
	}
	if pw == "" {
		return actions.Invalid(s.Name + "'s config file has no password, so it was left as it is.")
	}
	if err := variables.ReplaceNext(ctx, tx, box, c.WorkspaceID, s.ID, "REDIS_CONFIG", redisConfig(pw, r)); err != nil {
		return err
	}
	d.Redis = r
	raw, _ := json.Marshal(d)
	_, err = tx.Exec(ctx, `update services set
		settings = jsonb_set(settings, '{database}', $3::jsonb),
		live_settings = case when live_settings is null then null else jsonb_set(live_settings, '{database}', $3::jsonb) end
		where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, raw)
	return err
}
