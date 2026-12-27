// Tests for ClickHouse as a database Stackstead runs (#715, decision 0015):
// the part as made (image, port, volume, memory, health, its settings and
// users as files, no default user), the lines offered, a link's variables,
// which name the app's own user and database from the start, the "an app
// that sets one name gets none" rule, and what an imported app's own
// CLICKHOUSE_* variables become.
package databases_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestClickHouse_CreateMakesThePart(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.db(t, "events", "clickhouse", "26.8", nil)
	s, err := services.Get(ctx, f.pool, admin, f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	st := s.Settings
	if s.Image != proto.ClickHouseImageRepo || s.Tag != "26.8" || st.Port != 8123 || len(st.Volumes) != 1 || st.Volumes[0].Path != "/var/lib/clickhouse" {
		t.Fatalf("%s:%s %+v", s.Image, s.Tag, st)
	}
	if st.MemoryBytes != 1<<30 {
		t.Errorf("starts with %d bytes, want 1 GB", st.MemoryBytes)
	}
	if !slices.Equal(st.Health.Command, proto.ClickHouseHealth) {
		t.Errorf("health = %v", st.Health.Command)
	}
	res, err := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{}
	for _, fl := range res.Files {
		files[fl.Path] = string(fl.Content)
	}
	conf := files[proto.ClickHouseConfigFile]
	if !strings.Contains(conf, "<max_server_memory_usage_to_ram_ratio>0.8<") || !strings.Contains(conf, "<query_log>") || !strings.Contains(conf, "INTERVAL 7 DAY DELETE") {
		t.Errorf("settings file = %s", conf)
	}
	// Its own heavy logs are off, and what helps find a fault is kept (#2509).
	if !databases.ClickHouseLogsOff(conf) {
		t.Errorf("a heavy log is on: %s", conf)
	}
	for _, l := range proto.ClickHouseHeavyLogs {
		if strings.Contains(conf, "<"+l+">") {
			t.Errorf("%s is set up as well as turned off", l)
		}
	}
	for _, l := range []string{"query_log", "part_log", "error_log"} {
		if !strings.Contains(conf, "<"+l+">\n    <ttl>event_date + INTERVAL 7 DAY DELETE</ttl>") {
			t.Errorf("%s is not kept for 7 days", l)
		}
	}
	users := files[proto.ClickHouseUsersFile]
	client := files[proto.ClickHouseClientFile]
	if !strings.Contains(users, `<default remove="remove"/>`) || !strings.Contains(users, "<access_management>1<") {
		t.Errorf("users file = %s", users)
	}
	// The client signs in as the owner, with the password whose hash is in
	// the users file; the password itself is in no variable but the client's.
	pw := between(client, "<password>", "</password>")
	sum := sha256.Sum256([]byte(pw))
	if len(pw) < 16 || !strings.Contains(client, "<user>"+proto.ClickHouseOwner+"</user>") || !strings.Contains(users, hex.EncodeToString(sum[:])) {
		t.Errorf("the client file and the users file disagree:\n%s\n%s", client, users)
	}
	if strings.Contains(users, pw) {
		t.Error("the users file holds the password itself")
	}
	for k, v := range res.Env {
		if strings.Contains(v, pw) {
			t.Errorf("%s holds the owner's password", k)
		}
	}
	// The lines offered: 26.8 and 26.3.
	for _, bad := range []string{"25.8", "26.1", "latest"} {
		in := map[string]any{"environmentId": f.env, "name": "x" + strings.ReplaceAll(bad, ".", ""), "engine": "clickhouse", "version": bad}
		if _, err := f.exec(admin, "database.create", in); err == nil {
			t.Errorf("ClickHouse %s was accepted", bad)
		}
	}
	f.db(t, "events263", "clickhouse", "26.3", nil)
}

func between(s, a, b string) string {
	i := strings.Index(s, a)
	if i < 0 {
		return ""
	}
	s = s[i+len(a):]
	j := strings.Index(s, b)
	if j < 0 {
		return ""
	}
	return s[:j]
}

// A link's address names the app's own user and database: the HTTP address
// apart from the sign-in, and the whole address with them in it.
func TestClickHouse_LinkNamesTheAppsOwnUser(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	ev := f.db(t, "events", "clickhouse", "26.8", nil)
	f.must(t, admin, "database.link", map[string]any{"databaseId": ev, "serviceIds": []uuid.UUID{f.web}})
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, err := databases.Automatic(f.box)(ctx, f.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	user, pw, database := auto["CLICKHOUSE_USER"].Value, auto["CLICKHOUSE_PASSWORD"], auto["CLICKHOUSE_DATABASE"].Value
	if user == "" || user == proto.ClickHouseOwner || database != user || !pw.Secret || len(pw.Value) < 16 {
		t.Fatalf("CLICKHOUSE_* = %v", auto)
	}
	if auto["CLICKHOUSE_URL"].Value != "http://events:8123" || auto["CLICKHOUSE_URL"].Secret {
		t.Fatalf("CLICKHOUSE_URL = %+v", auto["CLICKHOUSE_URL"])
	}
	whole := auto["CLICKHOUSE_DATABASE_URL"]
	if !whole.Secret || whole.Value != "http://"+user+":"+pw.Value+"@events:8123/"+database {
		t.Fatalf("CLICKHOUSE_DATABASE_URL = %+v", whole)
	}
	if _, ok := auto["DATABASE_URL"]; ok {
		t.Fatal("ClickHouse set DATABASE_URL, which is the app's main database's")
	}
	var dbs []string
	_ = f.pool.QueryRow(ctx, `select databases from database_links where database_id = $1 and service_id = $2`, ev, f.web).Scan(&dbs)
	if len(dbs) != 1 || dbs[0] != user {
		t.Fatalf("link databases = %v (user %s)", dbs, user)
	}
	// The app sets one of the names itself: it gets none of them.
	svc := f.web
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &svc, "CLICKHOUSE_URL", "http://elsewhere:8123", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	auto, err = databases.Automatic(f.box)(ctx, f.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	for k := range auto {
		if strings.HasPrefix(k, "CLICKHOUSE_") {
			t.Errorf("%s was given though the app sets CLICKHOUSE_URL", k)
		}
	}
}

// An imported app's own CLICKHOUSE_* variables that point at the ClickHouse
// part are dropped, as the link gives them; its database name is kept.
func TestClickHouse_AppVars(t *testing.T) {
	for _, c := range []struct {
		name     string
		vars     map[string]string
		drop     []string
		database string
	}{
		{"countlytics", map[string]string{
			"CLICKHOUSE_URL": "http://clickhouse:8123", "CLICKHOUSE_USER": "countlytics",
			"CLICKHOUSE_PASSWORD": "x", "CLICKHOUSE_DATABASE": "countlytics", "NODE_ENV": "production",
		}, []string{"CLICKHOUSE_DATABASE", "CLICKHOUSE_PASSWORD", "CLICKHOUSE_URL", "CLICKHOUSE_USER"}, "countlytics"},
		{"whole address", map[string]string{"CLICKHOUSE_DATABASE_URL": "http://u:p@clickhouse:8123/plausible_events"},
			[]string{"CLICKHOUSE_DATABASE_URL"}, "plausible_events"},
		{"another host", map[string]string{"CLICKHOUSE_URL": "http://ch.example.com:8123", "CLICKHOUSE_DATABASE": "a"}, nil, ""},
		{"none", map[string]string{"NODE_ENV": "production"}, nil, ""},
	} {
		drop, database := databases.ClickHouseAppVars(c.vars, "clickhouse")
		if !slices.Equal(drop, c.drop) || database != c.database {
			t.Errorf("%s: drop %v, database %q", c.name, drop, database)
		}
	}
}

func TestClickHouse_CreateNeedsAHelperThatCan(t *testing.T) {
	f := setup(t)
	known, can := true, false
	databases.HelperRunsClickHouse = func(uuid.UUID) (bool, bool) { return known, can }
	t.Cleanup(func() { databases.HelperRunsClickHouse = nil })
	in := map[string]any{"environmentId": f.env, "name": "events", "engine": "clickhouse", "version": "26.8"}
	if _, err := f.exec(admin, "database.create", in); err == nil || !strings.Contains(err.Error(), "too old to run a ClickHouse database") {
		t.Fatalf("an old helper = %v", err)
	}
	can = true
	if _, err := f.exec(admin, "database.create", in); err != nil {
		t.Fatalf("a helper that can = %v", err)
	}
}

// oldClickHouseConfig is the settings file of a database made before 3.3.4.
func oldClickHouseConfig() string {
	c := "<clickhouse>\n  <max_server_memory_usage_to_ram_ratio>0.8</max_server_memory_usage_to_ram_ratio>\n  <mark_cache_size>134217728</mark_cache_size>\n" +
		"  <uncompressed_cache_size>0</uncompressed_cache_size>\n  <logger>\n    <size>50M</size>\n    <count>2</count>\n  </logger>\n"
	for _, t := range []string{"query_log", "query_thread_log", "query_views_log", "query_metric_log", "trace_log", "metric_log",
		"part_log", "text_log", "asynchronous_metric_log", "processors_profile_log", "error_log", "session_log"} {
		c += "  <" + t + ">\n    <ttl>event_date + INTERVAL 7 DAY DELETE</ttl>\n  </" + t + ">\n"
	}
	return c + "</clickhouse>\n"
}

// #2509: a database that already runs gets the same file, with nothing else
// of it changed, and one that is not as Stackstead wrote it is left alone.
func TestTurnClickHouseLogsOff(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.db(t, "events", "clickhouse", "26.8", nil)
	s, err := services.Get(ctx, f.pool, admin, f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	next := func() string {
		res, err := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
		if err != nil {
			t.Fatal(err)
		}
		for _, fl := range res.Files {
			if fl.Path == proto.ClickHouseConfigFile {
				return string(fl.Content)
			}
		}
		return ""
	}
	fresh, old := next(), oldClickHouseConfig()
	if databases.ClickHouseLogsOff(old) {
		t.Fatal("the old file is read as having its logs off")
	}
	if err := databases.TurnClickHouseLogsOff(ctx, f.pool, f.box, s, old); err != nil {
		t.Fatal(err)
	}
	if got := next(); got != fresh {
		t.Errorf("a running database's file is not a new one's:\n%s\nwant\n%s", got, fresh)
	}
	mine := strings.Replace(old, "<trace_log>\n    <ttl>event_date + INTERVAL 7 DAY DELETE</ttl>", "<trace_log>\n    <ttl>event_date + INTERVAL 1 DAY DELETE</ttl>", 1)
	if err := databases.TurnClickHouseLogsOff(ctx, f.pool, f.box, s, mine); err == nil || next() != fresh {
		t.Errorf("a file changed by hand was written over (%v)", err)
	}
}
