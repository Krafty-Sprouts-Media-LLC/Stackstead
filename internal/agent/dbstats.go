// Numbers read from each database on this server by the engine itself:
// PostgreSQL's statistics views, MariaDB's and MySQL's status, and Redis's INFO, about once a minute,
// through the database's own container as the shared owner user (as backups
// do). A database that is starting, or that cannot be read, sends nothing,
// so the dashboard shows a gap and never a zero.
package agent

import (
	"bufio"
	"bytes"
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// DBStatsEvery is how often databases' own numbers are read.
const DBStatsEvery = time.Minute

// dbStatsTimeout bounds one database's reading, so a stuck database never
// holds up the server's samples.
const dbStatsTimeout = 10 * time.Second

// dbMark is a database's running totals at the last read, for rates.
type dbMark struct {
	at      time.Time
	xacts   float64 // PostgreSQL: transactions committed and rolled back
	evicted float64 // Redis: keys pushed out since it started
	// PostgreSQL's statement totals: when last read, and whether they were on.
	stmtsAt time.Time
	stmtsOn bool
	// version is the engine's exact version ("18.1", "8.2.3"), so newer
	// ones within the same major can be suggested (#710).
	version string
	// vector: pgvector's extension is made in the database (#1453).
	vector bool
}

// postgresStats is one row: other client connections, the most allowed,
// transactions so far, the database's size, and the share of blocks found
// in memory (-1 when nothing was read yet). The reading connection itself is
// left out of the count.
const postgresStats = `/* stackstead */ select
 (select count(*) - 1 from pg_stat_activity where backend_type = 'client backend'),
 current_setting('max_connections')::int,
 (select xact_commit + xact_rollback from pg_stat_database where datname = current_database()),
 pg_database_size(current_database()),
 (select coalesce(round(100.0 * blks_hit / nullif(blks_hit + blks_read, 0), 2), -1) from pg_stat_database where datname = current_database()),
 split_part(current_setting('server_version'), ' ', 1),
 exists (select 1 from pg_extension where extname = 'vector')`

// databaseOf says which engine a desired service runs, and for PostgreSQL its
// user and database, from what the control server sends for every database:
// PostgreSQL gets POSTGRES_USER, Redis runs redis-server (Valkey
// valkey-server) on Stackstead's file.
func databaseOf(s proto.DesiredService) (engine, user, db string) {
	// pgvector's image is PostgreSQL too, though its name does not say so
	// (#1453).
	if u := s.Env["POSTGRES_USER"]; u != "" && (strings.Contains(s.Image, "postgres") || proto.PGVectorImage(s.Image)) {
		return "postgres", u, cmpOr(s.Env["POSTGRES_DB"], u)
	}
	// MariaDB and MySQL are known by the [client] file Stackstead mounts
	// (decision 0020 section 7), the engine by the image.
	for _, f := range s.Files {
		if f.Path == proto.MySQLClientFile {
			if strings.Contains(strings.ToLower(s.Image), "mysql") {
				return proto.EngineMySQL, "", ""
			}
			return proto.EngineMariaDB, "", ""
		}
	}
	if len(s.Command) == 2 && s.Command[1] == redisConfigFile {
		switch s.Command[0] {
		case proto.RedisServer(proto.EngineRedis):
			return proto.EngineRedis, "", ""
		case proto.RedisServer(proto.EngineValkey):
			return proto.EngineValkey, "", ""
		}
	}
	return "", "", ""
}

// DatabaseStats reads every running database's own numbers when a minute has
// passed since the last read, and returns nothing otherwise.
func (r *Reconciler) DatabaseStats(ctx context.Context) []proto.DatabaseSample {
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return nil
	}
	now := r.Now()
	r.mu.Lock()
	if !r.dbRead.IsZero() && now.Sub(r.dbRead) < DBStatsEvery {
		r.mu.Unlock()
		return nil
	}
	r.dbRead = now
	svcs := append([]proto.DesiredService(nil), r.desired.Services...)
	prev := r.dbMarks
	r.mu.Unlock()

	marks := map[string]dbMark{}
	var out []proto.DatabaseSample
	for _, s := range svcs {
		engine, user, db := databaseOf(s)
		if engine == "" {
			continue
		}
		name, err := r.runningContainer(ctx, s.ID)
		if err != nil {
			continue // not running: no numbers rather than zeros
		}
		rctx, cancel := context.WithTimeout(ctx, dbStatsTimeout)
		var vals map[string]float64
		var m dbMark
		switch engine {
		case "postgres":
			vals, m, err = readPostgres(rctx, ex, name, user, db, now, prev[s.ID])
		case proto.EngineRedis, proto.EngineValkey:
			vals, m, err = readRedis(rctx, ex, name, now, prev[s.ID])
		case proto.EngineMariaDB, proto.EngineMySQL:
			vals, m, err = readMySQL(rctx, ex, name, engine, now, prev[s.ID])
		}
		cancel()
		if err != nil || len(vals) == 0 {
			continue
		}
		// Not during a move's quiet time, which keeps the database as it is, and
		// only in a database part Stackstead manages: never in an app's own
		// container that happens to run the pgvector image (#1494).
		if _, _, held := r.underLease(s.ID); engine == "postgres" && s.ManagedDatabase && !m.vector && proto.PGVectorImage(s.Image) && !held {
			vctx, cancel := context.WithTimeout(ctx, dbStatsTimeout)
			m.vector = makeVector(vctx, ex, name, user, db) == nil
			cancel()
		}
		sample := proto.DatabaseSample{ServiceID: s.ID, Values: vals, Version: m.version}
		if p := prev[s.ID]; engine == "postgres" {
			m.stmtsAt, m.stmtsOn = p.stmtsAt, p.stmtsOn
			if p.stmtsAt.IsZero() || !p.stmtsOn || now.Sub(p.stmtsAt) >= StatementsEvery {
				sctx, cancel := context.WithTimeout(ctx, statementsTimeout)
				if set, err := readStatements(sctx, ex, name, user, db, s.ManagedDatabase); err == nil {
					sample.Statements = set
					m.stmtsAt, m.stmtsOn = now, set.On
				}
				cancel()
			}
		}
		marks[s.ID] = m
		out = append(out, sample)
	}
	r.mu.Lock()
	r.dbMarks = marks
	r.mu.Unlock()
	return out
}

// readPostgres runs postgresStats in the database's container.
func readPostgres(ctx context.Context, ex ContainerExec, name, user, db string, now time.Time, prev dbMark) (map[string]float64, dbMark, error) {
	var out bytes.Buffer
	if _, err := ex.ExecIn(ctx, name, []string{"psql", "-U", user, "-d", db, "-tA", "-F", "|", "-c", postgresStats}, nil, &out); err != nil {
		return nil, dbMark{}, err
	}
	return parsePostgres(out.String(), now, prev)
}

// parsePostgres reads postgresStats's row. Queries a second needs a previous
// read, so the first read has none.
func parsePostgres(row string, now time.Time, prev dbMark) (map[string]float64, dbMark, error) {
	f := strings.Split(strings.TrimSpace(row), "|")
	if len(f) < 5 || len(f) > 7 {
		return nil, dbMark{}, strconv.ErrSyntax
	}
	version, vector := "", false
	if len(f) == 7 {
		vector, f = strings.TrimSpace(f[6]) == "t", f[:6]
	}
	if len(f) == 6 {
		version, f = strings.TrimSpace(f[5]), f[:5]
	}
	n := make([]float64, 5)
	for i, x := range f {
		v, err := strconv.ParseFloat(strings.TrimSpace(x), 64)
		if err != nil {
			return nil, dbMark{}, err
		}
		n[i] = v
	}
	vals := map[string]float64{"connections": max(n[0], 0), "max_connections": n[1], "size_bytes": n[3]}
	if n[4] >= 0 {
		vals["cache_hit_pct"] = n[4]
	}
	m := dbMark{at: now, xacts: n[2], version: version, vector: vector}
	if secs := now.Sub(prev.at).Seconds(); !prev.at.IsZero() && secs > 0 && n[2] >= prev.xacts {
		vals["queries_per_s"] = (n[2] - prev.xacts) / secs
	}
	return vals, m, nil
}

// mysqlStats are MariaDB's and MySQL's numbers, as name and value lines:
// connections and the most allowed, questions so far (for queries a
// second), the buffer pool's reads from memory and from disk, the version,
// and the size of the data in every database but the server's own.
const mysqlStats = `SHOW GLOBAL STATUS WHERE Variable_name IN ('Threads_connected', 'Questions', 'Innodb_buffer_pool_read_requests', 'Innodb_buffer_pool_reads');
SHOW GLOBAL VARIABLES WHERE Variable_name IN ('max_connections', 'version');
SELECT 'size_bytes', COALESCE(SUM(data_length + index_length), 0) FROM information_schema.tables
 WHERE table_schema NOT IN ('mysql', 'sys', 'information_schema', 'performance_schema');`

// readMySQL reads mysqlStats as root, from the [client] file.
func readMySQL(ctx context.Context, ex ContainerExec, name, engine string, now time.Time, prev dbMark) (map[string]float64, dbMark, error) {
	var out bytes.Buffer
	if _, err := ex.ExecIn(ctx, name, mysqlRoot(engine, "-e", mysqlStats), nil, &out); err != nil {
		return nil, dbMark{}, err
	}
	return parseMySQL(out.String(), now, prev)
}

// parseMySQL reads mysqlStats's lines. The reading connection itself is
// left out of the count; queries a second needs a previous read.
func parseMySQL(lines string, now time.Time, prev dbMark) (map[string]float64, dbMark, error) {
	kv := map[string]string{}
	for line := range strings.SplitSeq(lines, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(line), "\t"); ok {
			kv[strings.ToLower(k)] = strings.TrimSpace(v)
		}
	}
	num := func(k string) (float64, bool) {
		v, err := strconv.ParseFloat(kv[k], 64)
		return v, err == nil
	}
	conns, ok1 := num("threads_connected")
	maxConns, ok2 := num("max_connections")
	questions, ok3 := num("questions")
	size, ok4 := num("size_bytes")
	if !ok1 || !ok2 || !ok3 || !ok4 {
		return nil, dbMark{}, strconv.ErrSyntax
	}
	vals := map[string]float64{"connections": max(conns-1, 0), "max_connections": maxConns, "size_bytes": size}
	// A server just started has read more pages from disk than it has
	// been asked for (MariaDB counts its own warm-up): no share yet.
	if req, ok := num("innodb_buffer_pool_read_requests"); ok && req > 0 {
		if disk, _ := num("innodb_buffer_pool_reads"); disk <= req {
			vals["cache_hit_pct"] = 100 * (req - disk) / req
		}
	}
	version, _, _ := strings.Cut(kv["version"], "-")
	m := dbMark{at: now, xacts: questions, version: version}
	if secs := now.Sub(prev.at).Seconds(); !prev.at.IsZero() && secs > 0 && questions >= prev.xacts {
		vals["queries_per_s"] = (questions - prev.xacts) / secs
	}
	return vals, m, nil
}

// readRedis runs INFO in the Redis container, signed in from its own file.
func readRedis(ctx context.Context, ex ContainerExec, name string, now time.Time, prev dbMark) (map[string]float64, dbMark, error) {
	var out bytes.Buffer
	if _, err := ex.ExecIn(ctx, name, []string{"sh", "-c", redisAuth + proto.RedisCLIShell + " INFO"}, nil, &out); err != nil {
		return nil, dbMark{}, err
	}
	return parseRedis(out.String(), now, prev)
}

// parseRedis reads Redis's INFO. Keys pushed out are counted since the
// previous read (a restart of Redis starts its count again).
func parseRedis(info string, now time.Time, prev dbMark) (map[string]float64, dbMark, error) {
	kv := map[string]string{}
	var keys float64
	sawKeyspace := false
	sc := bufio.NewScanner(strings.NewReader(info))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			if line == "# Keyspace" {
				sawKeyspace = true
			}
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "db") {
			// db0:keys=12,expires=0,avg_ttl=0
			for _, p := range strings.Split(v, ",") {
				if n, ok := strings.CutPrefix(p, "keys="); ok {
					x, _ := strconv.ParseFloat(n, 64)
					keys += x
				}
			}
			continue
		}
		kv[k] = v
	}
	num := func(k string) (float64, bool) {
		v, err := strconv.ParseFloat(kv[k], 64)
		return v, err == nil
	}
	used, ok := num("used_memory")
	if !ok || !sawKeyspace {
		return nil, dbMark{}, strconv.ErrSyntax
	}
	vals := map[string]float64{"keys": keys, "mem_used": used}
	if mx, ok := num("maxmemory"); ok && mx > 0 {
		vals["mem_max"] = mx
	}
	hits, _ := num("keyspace_hits")
	misses, _ := num("keyspace_misses")
	if hits+misses > 0 {
		vals["hit_pct"] = 100 * hits / (hits + misses)
	}
	ev, _ := num("evicted_keys")
	// Valkey reports redis_version:7.2.4 for its clients and its own version
	// in valkey_version (#1288).
	version := strings.TrimSpace(kv["valkey_version"])
	if version == "" {
		version = strings.TrimSpace(kv["redis_version"])
	}
	m := dbMark{at: now, evicted: ev, version: version}
	if !prev.at.IsZero() {
		if ev >= prev.evicted {
			vals["evicted"] = ev - prev.evicted
		} else {
			vals["evicted"] = ev // Redis restarted and began counting again
		}
	}
	return vals, m, nil
}
