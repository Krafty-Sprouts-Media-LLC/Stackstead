// Package dbupdates looks, once a day, for a newer version of each database
// within the major version it runs (#710; redesign/compare-db-minor-updates-
// v1.html). A database runs a moving tag (postgres:18, redis:8), and a server
// that already has it never gets the newer minor's fixes. The newest version
// comes from the engine's own repository (postgres, redis); the image to
// update to is the database's own tag pinned to the digest it points at now,
// so an update is exact and the image on the server stays there to go back
// to. Nothing is updated here: the part panel suggests it.
package dbupdates

import (
	"context"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Registry is what the check needs from a registry (registry.Client).
type Registry interface {
	Tags(ctx context.Context, repo string, auth *proto.RegistryAuth) ([]string, error)
	Digest(ctx context.Context, ref string, auth *proto.RegistryAuth) (string, error)
}

// Checker looks for newer versions.
type Checker struct {
	Pool     *pgxpool.Pool
	Box      *secrets.Box // opens saved registry logins; nil asks without one
	Registry Registry
	Now      func() time.Time
	Logf     func(string, ...any)
}

// Every is how often the registries are asked.
const Every = 24 * time.Hour

func (c *Checker) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Checker) logf(format string, args ...any) {
	if c.Logf != nil {
		c.Logf(format, args...)
	}
}

// Loop checks a few minutes after the start, then once a day.
func (c *Checker) Loop(ctx context.Context) {
	t := time.NewTimer(5 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := c.Check(ctx); err != nil {
			c.logf("database updates: %v", err)
		}
		t.Reset(Every)
	}
}

// part is one database part to check.
type part struct {
	id, ws        uuid.UUID
	engine, major string
	image, tag    string
}

// Check asks the registries once for every database part.
func (c *Checker) Check(ctx context.Context) error {
	rows, err := c.Pool.Query(ctx, `select s.id, s.workspace_id, coalesce(s.live_settings, s.settings)->'database'->>'engine',
			coalesce(s.live_settings, s.settings)->'database'->>'version', coalesce(nullif(s.live_image, ''), s.image), coalesce(nullif(s.live_tag, ''), s.tag)
		from services s where s.kind = 'database'`)
	if err != nil {
		return err
	}
	var parts []part
	for rows.Next() {
		var p part
		var engine, major *string
		if rows.Scan(&p.id, &p.ws, &engine, &major, &p.image, &p.tag) == nil && engine != nil && major != nil {
			p.engine, p.major = *engine, *major
			parts = append(parts, p)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	tags := map[string][]string{} // by engine repository, asked once
	for _, p := range parts {
		repo := engineRepo(p.engine)
		if repo == "" {
			continue
		}
		// One small request first: the digest the database's tag points at.
		moving := MovingTag(p.tag)
		ref := p.image + ":" + moving
		digest, err := c.Registry.Digest(ctx, ref, c.auth(ctx, p.ws, p.image))
		if err != nil {
			c.logf("database updates: could not read %s: %v", ref, err)
			continue
		}
		pinned := moving + "@" + digest
		// The same image as at the last look: nothing new is out, so the
		// long list of versions is not read (PostgreSQL's runs to
		// thousands of tags).
		var known, newestKnown string
		_ = c.Pool.QueryRow(ctx, `select newest_ref, newest from database_versions where service_id = $1`, p.id).Scan(&known, &newestKnown)
		if known == pinned && newestKnown != "" {
			if _, err := c.Pool.Exec(ctx, `update database_versions set checked_at = $2 where service_id = $1`, p.id, c.now()); err != nil {
				return err
			}
			continue
		}
		list, ok := tags[repo]
		if !ok {
			list, err = c.Registry.Tags(ctx, repo, c.auth(ctx, p.ws, repo))
			if err != nil {
				c.logf("database updates: could not list %s's versions: %v", repo, err)
				continue // asked again tomorrow
			}
			tags[repo] = list
		}
		newest := Newest(p.engine, p.major, list)
		if newest == "" {
			continue
		}
		if _, err := c.Pool.Exec(ctx, `insert into database_versions (service_id, newest, newest_ref, checked_at) values ($1, $2, $3, $4)
			on conflict (service_id) do update set newest = $2, newest_ref = $3, checked_at = $4`,
			p.id, newest, pinned, c.now()); err != nil {
			return err
		}
	}
	return nil
}

func (c *Checker) auth(ctx context.Context, ws uuid.UUID, image string) *proto.RegistryAuth {
	if c.Box == nil {
		return nil
	}
	a, err := registry.AuthFor(ctx, c.Pool, c.Box, ws, image)
	if err != nil {
		return nil
	}
	return a
}

// engineRepo is the repository whose tags name an engine's versions.
// pgvector's image follows PostgreSQL's releases, so PostgreSQL's own tags
// say which version is newest for it too.
func engineRepo(engine string) string {
	switch engine {
	case databases.Postgres:
		return "postgres"
	case databases.Redis:
		return "redis"
	case databases.Valkey:
		return "valkey/valkey"
	case databases.MariaDB:
		return "mariadb"
	case databases.MySQL:
		return "mysql"
	}
	return ""
}

// MovingTag is the tag a database follows, without a digest pinned to it:
// "18" for "18@sha256:..." (after an update) and for "18".
func MovingTag(tag string) string {
	t, _, _ := strings.Cut(tag, "@")
	return t
}

var (
	pgMinor    = regexp.MustCompile(`^(\d+)\.(\d+)$`)              // 18.2
	redisPatch = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)       // 8.2.3
	linePatch  = regexp.MustCompile(`^(\d+\.\d+)\.(\d+)(\.\d+)?$`) // 12.3.2: the line, then the patch (MySQL adds a fourth for a hotfix: 8.4.13.1)
)

// Newest is the newest version of major among an engine's tags: "18.2"
// for PostgreSQL 18, "8.2.3" for Redis 8 (and Valkey's, numbered alike).
// MariaDB and MySQL run a line ("12.3", "8.4"), so major is the line and
// the newest is its newest patch ("12.3.2"): a newer line is a move of its
// own, never an update. Other tags (18-alpine, 18rc1, latest, 12.3-ubi,
// 8.4.7-oracle) are not versions and are left out.
func Newest(engine, major string, tags []string) string {
	re := pgMinor
	switch {
	case databases.RedisLike(engine):
		re = redisPatch
	case databases.MySQLLike(engine):
		re = linePatch
	}
	best := ""
	for _, t := range tags {
		m := re.FindStringSubmatch(t)
		if m == nil || m[1] != major {
			continue
		}
		if best == "" || Newer(t, best) {
			best = t
		}
	}
	return best
}

// Newer reports whether version a is after b, number by number ("18.10"
// is after "18.9").
func Newer(a, b string) bool { return databases.NewerVersion(a, b) }
