# Phase 9, database tools, task 1: numbers read from the database itself

Issue #629 (part of #628). Design: `docs/superpowers/specs/2026-11-26-phase-9-database-tools-design.md`, section 5.1. Plan: `docs/superpowers/plans/2026-11-26-phase-9-database-tools.md`, Task 1.

## What it does

- The helper (`internal/agent/dbstats.go`) reads each running database on its server about once a minute, inside the database's own container (`docker exec`, as backups do):
  - PostgreSQL, as the database's own user and database, one `psql` query: client connections (the reading connection left out), `max_connections`, transactions committed and rolled back (turned into queries a second between two reads), `pg_database_size`, and the share of blocks found in memory from `pg_stat_database`.
  - Redis, `redis-cli INFO` with the password read from its file inside the container: keys (every `dbN` summed), `used_memory`, `maxmemory` (left out when 0, no limit), the share of lookups that found a key, and keys pushed out since the last read.
- They ride the existing metrics message as `Metrics.Databases` (`proto.DatabaseSample`: a service id and named values). A name not read is left out, never sent as zero.
- The control server stores them in `database_samples` (migration 00054), one row per number, rolls them up as kind `database` like every other number, and keeps them as long (raw 2 hours, minutes 7 days, hours 30 days).
- `GET …/services/{id}/metrics` for a database part adds `engine`: `{latest, at, growthWeekBytes, evictedDay}`. `engine` is null when nothing was read in the last 5 minutes (starting, stopped, or a helper from before this release), so the panel (task 3) can say "Its numbers show once it is running" instead of zeros.

## Who may see it, what is never recorded, what a failure leaves

- **Who:** any member who can see the app's project, the same as the part's other charts. Nothing here changes data.
- **Never recorded:** no query text, no rows and no password. The helper reads statistics views only; the Redis password stays in the container's file and is read there.
- **On failure:** a database that cannot be read (starting, not running, a stuck query past 10 seconds) is skipped for that minute. Nothing is written to it; reading never takes a lock beyond what `pg_stat_*` and `INFO` take.

## Where main differs from the plan

- The plan has the samples ride a new metrics "kind"; there were no per-name metrics tables, so a small long-format table (`database_samples`) was added rather than columns per number, because PostgreSQL and Redis keep different names.
- The helper knows a part is a database from what the control server already sends it: PostgreSQL gets `POSTGRES_USER`, and Redis runs `redis-server` on Stackstead's config file. No new field on `DesiredService`, so no database restarts when helpers update.
- "Queries a second" is transactions a second (`xact_commit + xact_rollback`), which PostgreSQL keeps without any extension; `pg_stat_statements` (task 2) is not on everywhere.
- "Keys pushed out today" is the last 24 hours (`evictedDay`), so it does not depend on a time zone.

## Tests

- `internal/agent/dbstats_integration_test.go` (real PostgreSQL 18 and Redis 8): `TestPostgresStats` (connections and max read; size grows after an insert; cache share between 0 and 100; queries a second after a second read), `TestRedisStats` (keys after SETs, used and max memory, nothing pushed out).
- `internal/agent/dbstats_test.go`: `TestDatabaseStatsReadsBothEngines` (own user and database, once a minute, rates on the second read, an app is not read), `TestNoNumbersWhileStarting`, `TestNoCacheShareBeforeAnyRead`.
- `internal/metrics/metrics_test.go`: `TestDatabaseEngineLatestAndGrowthThisWeek`, `TestDatabaseEngineNoneWhileStarting`, `TestDatabaseEngineRedisPushedOutToday`.
- `internal/api/service_metrics_handlers_test.go`: `TestServiceMetricsDatabaseEngine`.
