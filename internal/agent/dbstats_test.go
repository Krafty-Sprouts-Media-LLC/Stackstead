// Tests that the helper reads each database's own numbers from its engine
// about once a minute, as the database's own user, and sends nothing (never
// zeros) for a database that is not running or cannot be read.
package agent_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const redisInfo = `# Server
redis_version:8.0.0

# Memory
used_memory:50331648
maxmemory:134217728

# Stats
keyspace_hits:90
keyspace_misses:10
evicted_keys:%d

# Keyspace
db0:keys=40,expires=0,avg_ttl=0
db1:keys=2,expires=0,avg_ttl=0
`

// dbWorld is a reconciler whose desired state has a PostgreSQL and a Redis
// database, both running, with a clock the test moves.
func dbWorld(t *testing.T) (*agent.Reconciler, *dbDocker, *time.Time) {
	t.Helper()
	d := &dbDocker{fakeDocker: newFakeDocker()}
	r, err := agent.NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return now }
	des := proto.Desired{Revision: 1, Networks: []proto.Network{{Name: "ss-env"}}, Services: []proto.DesiredService{
		{ID: "pg1", Name: "db", Image: "postgres:18", Network: "ss-env", Replicas: 1,
			Env: map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders"}},
		{ID: "rd1", Name: "cache", Image: "redis:8", Network: "ss-env", Replicas: 1,
			Command: []string{"redis-server", "/usr/local/etc/redis/stackstead.conf"}},
		{ID: "web1", Name: "web", Image: "nginx:1", Network: "ss-env", Replicas: 1},
	}}
	if err := r.Apply(context.Background(), des); err != nil {
		t.Fatal(err)
	}
	return r, d, &now
}

func TestDatabaseStatsReadsBothEngines(t *testing.T) {
	r, d, now := dbWorld(t)
	xacts, evicted := 1000, 3
	d.execOut = func(cmd []string) (string, bool) {
		j := strings.Join(cmd, " ")
		switch {
		case strings.HasPrefix(j, "psql"):
			return "12|100|" + strconv.Itoa(xacts) + "|52428800|99.25\n", true
		case strings.Contains(j, "redis-cli)\" INFO"):
			return strings.Replace(redisInfo, "%d", strconv.Itoa(evicted), 1), true
		}
		return "", false
	}
	first := byService(r.DatabaseStats(context.Background()))
	pg, rd := first["pg1"], first["rd1"]
	if pg["connections"] != 12 || pg["max_connections"] != 100 || pg["size_bytes"] != 52428800 || pg["cache_hit_pct"] != 99.25 {
		t.Fatalf("postgres = %v", pg)
	}
	if _, ok := pg["queries_per_s"]; ok {
		t.Fatalf("queries a second needs two reads, got %v", pg)
	}
	if rd["keys"] != 42 || rd["mem_used"] != 50331648 || rd["mem_max"] != 134217728 || rd["hit_pct"] != 90 {
		t.Fatalf("redis = %v", rd)
	}
	if _, ok := rd["evicted"]; ok {
		t.Fatalf("keys pushed out needs two reads, got %v", rd)
	}
	if _, ok := first["web1"]; ok {
		t.Fatal("an app was read as a database")
	}
	if got := strings.Join(d.findExec("psql"), " "); !strings.Contains(got, "psql -U shop -d orders") {
		t.Fatalf("read as %q, want the database's own user and database", got)
	}

	// Within the minute: nothing is read again.
	*now = now.Add(30 * time.Second)
	if again := r.DatabaseStats(context.Background()); again != nil {
		t.Fatalf("read again within a minute: %v", again)
	}
	*now = now.Add(30 * time.Second)
	xacts, evicted = 1600, 5
	second := byService(r.DatabaseStats(context.Background()))
	if second["pg1"]["queries_per_s"] != 10 {
		t.Fatalf("queries a second = %v, want 600 over 60 s", second["pg1"]["queries_per_s"])
	}
	if second["rd1"]["evicted"] != 2 {
		t.Fatalf("keys pushed out = %v, want 2 since the last read", second["rd1"]["evicted"])
	}
}

func TestNoNumbersWhileStarting(t *testing.T) {
	r, d, _ := dbWorld(t)
	d.execOut = func(cmd []string) (string, bool) {
		// PostgreSQL is not accepting connections yet; Redis is loading.
		return "", false
	}
	d.mu.Lock()
	for _, c := range d.containers {
		if c.ServiceID == "rd1" {
			c.State = "restarting"
		}
	}
	d.mu.Unlock()
	d.execErr = func(cmd []string) error {
		if cmd[0] == "psql" {
			return errString("could not connect: the database system is starting up")
		}
		return nil
	}
	if got := r.DatabaseStats(context.Background()); len(got) != 0 {
		t.Fatalf("a starting database sent %v, want no sample", got)
	}
}

func TestNoCacheShareBeforeAnyRead(t *testing.T) {
	r, d, _ := dbWorld(t)
	d.execOut = func(cmd []string) (string, bool) {
		if cmd[0] == "psql" {
			return "0|100|3|8000000|-1\n", true
		}
		return "", false
	}
	pg := byService(r.DatabaseStats(context.Background()))["pg1"]
	if _, ok := pg["cache_hit_pct"]; ok || pg["size_bytes"] != 8000000 {
		t.Fatalf("postgres = %v, want no cache share before anything was read", pg)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func byService(ds []proto.DatabaseSample) map[string]map[string]float64 {
	out := map[string]map[string]float64{}
	for _, d := range ds {
		out[d.ServiceID] = d.Values
	}
	return out
}

func TestLookInsideNeedsARunningPostgres(t *testing.T) {
	r, d, _ := dbWorld(t)
	job := func(ref proto.DBRef) proto.JobResult {
		return r.RunJob(context.Background(), proto.Job{ID: "q1", Kind: proto.JobDBQuery, DBQuery: &proto.DBQueryJob{Database: ref, Mode: proto.DBQueryRead, SQL: "select 1"}})
	}
	if res := job(proto.DBRef{ServiceID: "gone", Engine: "postgres"}); res.OK || !strings.Contains(res.Message, "not running") {
		t.Fatalf("not running = %+v", res)
	}
	if res := job(proto.DBRef{ServiceID: "rd1", Engine: "redis"}); res.OK || !strings.Contains(res.Message, "PostgreSQL") {
		t.Fatalf("redis = %+v", res)
	}
	// The read-only user is made as the owner before the question runs as it.
	d.execOut = func(cmd []string) (string, bool) { return "x\n1\n", true }
	res := job(proto.DBRef{ServiceID: "pg1", Engine: "postgres", User: "shop", Name: "orders"})
	if !res.OK || res.DBQuery == nil || res.DBQuery.RowCount != 1 {
		t.Fatalf("question = %+v %+v", res, res.DBQuery)
	}
	setup, ask := strings.Join(d.execs[len(d.execs)-2], " "), strings.Join(d.execs[len(d.execs)-1], " ")
	if !strings.Contains(setup, "-U shop -d orders") || !strings.Contains(string(d.stdins[len(d.stdins)-2]), "grant pg_read_all_data to stackstead_reader") {
		t.Fatalf("setup = %q", setup)
	}
	if !strings.Contains(ask, "user=stackstead_reader") || !strings.HasSuffix(ask, "-c select 1") {
		t.Fatalf("question ran as %q", ask)
	}
}

// #710: each database's exact version comes with its numbers; an answer
// without it (an older query shape) still reads.
func TestDatabaseStatsCarryTheExactVersion(t *testing.T) {
	for _, pgRow := range []string{"12|100|1000|52428800|99.25|18.1\n", "12|100|1000|52428800|99.25\n"} {
		r, d, _ := dbWorld(t)
		d.execOut = func(cmd []string) (string, bool) {
			j := strings.Join(cmd, " ")
			switch {
			case strings.HasPrefix(j, "psql"):
				return pgRow, true
			case strings.Contains(j, "redis-cli)\" INFO"):
				return strings.Replace(redisInfo, "%d", "0", 1), true
			}
			return "", false
		}
		got := map[string]string{}
		for _, s := range r.DatabaseStats(context.Background()) {
			got[s.ServiceID] = s.Version
		}
		want := "18.1"
		if strings.Count(pgRow, "|") == 4 {
			want = ""
		}
		if got["pg1"] != want || got["rd1"] != "8.0.0" {
			t.Fatalf("%q: versions = %v", pgRow, got)
		}
	}
}

// #1453: in a database on pgvector's image, the helper makes the extension
// as the database's main user in its own database, once it is seen
// missing; a database on the official image gets nothing.
func TestPGVectorExtensionMadeWhereItsImageRuns(t *testing.T) {
	d := &dbDocker{fakeDocker: newFakeDocker()}
	r, err := agent.NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 6, 10, 0, 0, 0, time.UTC)
	r.Now = func() time.Time { return now }
	des := proto.Desired{Revision: 1, Networks: []proto.Network{{Name: "ss-env"}}, Services: []proto.DesiredService{
		{ID: "pg1", Name: "db", Image: "postgres:18@sha256:aa", Network: "ss-env", Replicas: 1,
			Env: map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders"}},
		{ID: "vec1", Name: "search", Image: "pgvector/pgvector:pg18-trixie@sha256:bb", Network: "ss-env", Replicas: 1, ManagedDatabase: true,
			Env: map[string]string{"POSTGRES_USER": "tc", "POSTGRES_DB": "temecms"}},
		// An app of its own on the same image: never touched (#1494).
		{ID: "app1", Name: "vectors", Image: "pgvector/pgvector:pg18-trixie@sha256:bb", Network: "ss-env", Replicas: 1,
			Env: map[string]string{"POSTGRES_USER": "mine", "POSTGRES_DB": "mine"}},
	}}
	if err := r.Apply(context.Background(), des); err != nil {
		t.Fatal(err)
	}
	made := "f"
	d.execOut = func(cmd []string) (string, bool) {
		if strings.HasPrefix(strings.Join(cmd, " "), "psql") {
			return "1|100|10|8192|99|18.1|" + made + "\n", true
		}
		return "", false
	}
	creates := func() []string {
		d.mu.Lock()
		defer d.mu.Unlock()
		var out []string
		for _, c := range d.execs {
			if j := strings.Join(c, " "); strings.Contains(j, "create extension if not exists vector") {
				out = append(out, j)
			}
		}
		return out
	}
	read := byService(r.DatabaseStats(context.Background()))
	if _, ok := read["vec1"]; !ok {
		t.Fatalf("the database on pgvector's image was not read: %v", read)
	}
	got := creates()
	if len(got) != 1 || !strings.Contains(got[0], "-U tc -d temecms") {
		t.Fatalf("made = %q, want once, in temecms as tc", got)
	}
	// A minute later: made, and the read says so, so nothing more.
	made, now = "t", now.Add(time.Minute)
	r.DatabaseStats(context.Background())
	if got := creates(); len(got) != 1 {
		t.Fatalf("made again: %q", got)
	}
}
