// ClickHouse as a database Stackstead runs (#715, decision 0015 sections 1
// to 3): its image and lines, the settings and users files Stackstead
// writes, and each linked app's address.
package databases

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	neturl "net/url"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ClickHouse is ClickHouse's engine name.
const ClickHouse = proto.EngineClickHouse

// clickHouseMinMemory is a ClickHouse part's least memory limit (decision
// 0015 section 2): it takes a few hundred MB before any data.
const clickHouseMinMemory = 1 << 30

// OwnDatabaseEach says whether each app linked to a part of engine gets its
// own user and its own database named for it from the start, as MariaDB and
// MySQL (#96) and ClickHouse (#715) do; PostgreSQL apps share the part's.
func OwnDatabaseEach(engine string) bool { return slices.Contains(ownDatabaseEngines, engine) }

// ownDatabaseEngines are the engines OwnDatabaseEach is true for, and
// userEngines every engine whose linked apps get a user of their own. Queries
// take their engines from here, so an engine is never left out of one: 2.4.0's
// deploys made no ClickHouse users, as each query named its engines itself
// (#2086).
var (
	ownDatabaseEngines = []string{MariaDB, MySQL, ClickHouse}
	userEngines        = append([]string{Postgres}, ownDatabaseEngines...)
)

// clickHouseLogs are ClickHouse's own log tables that are kept, for 7 days
// (decision 0015 section 2): left as they come, they fill a small disk. They
// are what helps someone find a fault. The heavy ones
// (proto.ClickHouseHeavyLogs) are off: merging them took more memory than the
// apps' own data, so questions were refused (#2509).
var clickHouseLogs = []string{"query_log", "query_thread_log", "query_views_log",
	"part_log", "processors_profile_log", "error_log", "session_log"}

func clickHouseKept(t string) string {
	return "  <" + t + ">\n    <ttl>event_date + INTERVAL 7 DAY DELETE</ttl>\n  </" + t + ">\n"
}

func clickHouseOff(t string) string { return "  <" + t + " remove=\"1\"/>\n" }

// ClickHouseLogsOff says whether a settings file turns every heavy log off.
func ClickHouseLogsOff(config string) bool {
	for _, t := range proto.ClickHouseHeavyLogs {
		if !strings.Contains(config, clickHouseOff(t)) {
			return false
		}
	}
	return true
}

// clickHouseLighter is a settings file with the heavy logs turned off and the
// rest as it was. It says false when it cannot tell where they go.
func clickHouseLighter(config string) (string, bool) {
	for _, t := range proto.ClickHouseHeavyLogs {
		if strings.Contains(config, clickHouseOff(t)) {
			continue
		}
		config = strings.Replace(config, clickHouseKept(t), "", 1)
		if strings.Contains(config, "<"+t+">") || strings.Count(config, "</clickhouse>") != 1 {
			return "", false
		}
		config = strings.Replace(config, "</clickhouse>", clickHouseOff(t)+"</clickhouse>", 1)
	}
	return config, true
}

// ClickHouseOf is a ClickHouse part and its settings file as it runs now.
func ClickHouseOf(ctx context.Context, q db.Querier, box *secrets.Box, s services.Service) (string, error) {
	d, err := Of(s)
	if err != nil || d.Engine != ClickHouse {
		return "", actions.Invalid(s.Name + " is not a ClickHouse database.")
	}
	return variables.ValueOf(ctx, q, box, s.WorkspaceID, s.ID, "CLICKHOUSE_CONFIG")
}

// TurnClickHouseLogsOff stages a ClickHouse part's settings file with its
// heavy logs off; the deploy that follows restarts it with them.
func TurnClickHouseLogsOff(ctx context.Context, q db.Querier, box *secrets.Box, s services.Service, config string) error {
	lighter, ok := clickHouseLighter(config)
	if !ok {
		return actions.Invalid(s.Name + "'s settings file is not as Stackstead wrote it, so it was left as it is.")
	}
	return variables.ReplaceNext(ctx, q, box, s.WorkspaceID, s.ID, "CLICKHOUSE_CONFIG", lighter)
}

// clickHouseConfig is the server settings file: memory to 80% of the part's
// limit (ClickHouse reads its container's limit), small caches, its own
// useful logs kept 7 days and the heavy ones off, and its server log capped.
func clickHouseConfig() string {
	var b strings.Builder
	b.WriteString("<clickhouse>\n")
	b.WriteString("  <max_server_memory_usage_to_ram_ratio>0.8</max_server_memory_usage_to_ram_ratio>\n")
	b.WriteString("  <mark_cache_size>134217728</mark_cache_size>\n")
	b.WriteString("  <uncompressed_cache_size>0</uncompressed_cache_size>\n")
	b.WriteString("  <logger>\n    <size>50M</size>\n    <count>2</count>\n  </logger>\n")
	for _, t := range clickHouseLogs {
		b.WriteString(clickHouseKept(t))
	}
	for _, t := range proto.ClickHouseHeavyLogs {
		b.WriteString(clickHouseOff(t))
	}
	b.WriteString("</clickhouse>\n")
	return b.String()
}

// clickHouseUsers is the users file: the owner, by the SHA-256 of its
// password, with SQL access management, and no default user.
func clickHouseUsers(password string) string {
	sum := sha256.Sum256([]byte(password))
	return "<clickhouse>\n  <users>\n    <default remove=\"remove\"/>\n" +
		"    <" + proto.ClickHouseOwner + ">\n" +
		"      <password_sha256_hex>" + hex.EncodeToString(sum[:]) + "</password_sha256_hex>\n" +
		"      <networks>\n        <ip>::/0</ip>\n      </networks>\n" +
		"      <profile>default</profile>\n      <quota>default</quota>\n" +
		"      <access_management>1</access_management>\n" +
		"      <named_collection_control>1</named_collection_control>\n" +
		"    </" + proto.ClickHouseOwner + ">\n  </users>\n</clickhouse>\n"
}

// clickHousePlan is plan for ClickHouse.
func clickHousePlan(d *Settings, name string, st *services.Settings) (image, tag string, err error) {
	if !slices.Contains(proto.ClickHouseVersions, d.Version) {
		return "", "", actions.Invalid("ClickHouse " + d.Version + " is not offered. Choose " + strings.Join(proto.ClickHouseVersions, " or ") + ".")
	}
	if len(d.Extensions) > 0 {
		return "", "", actions.Invalid("ClickHouse takes no extensions here.")
	}
	image, tag = proto.ClickHouseImageRepo, d.Version
	st.Port = proto.ClickHouseHTTPPort
	st.Volumes = []services.Volume{{Name: "db-" + name, Path: proto.ClickHouseDataPath}}
	d.User, d.DBName, d.Databases, d.Redis = "", "", nil, RedisSettings{}
	d.Statements, d.Archive, d.Timeline = false, false, ""
	// A memory limit is required (decision 0015 section 2): without one,
	// ClickHouse takes most of the server.
	if st.MemoryBytes == 0 {
		st.MemoryBytes = clickHouseMinMemory
	}
	st.Health = services.Health{Kind: "exec", Command: proto.ClickHouseHealth}
	return image, tag, nil
}

// ClickHouseVariables are a new ClickHouse part's own variables: its
// settings, its users with the owner's password hash, and the client's
// sign-in as the owner. Only the hash and the client file hold the password,
// and both are secret.
func ClickHouseVariables(password string, set func(n, v string, m variables.Meta) error) error {
	return errors.Join(
		set("CLICKHOUSE_CONFIG", clickHouseConfig(), variables.Meta{AsFile: proto.ClickHouseConfigFile, Version: 1}),
		set("CLICKHOUSE_USERS", clickHouseUsers(password), variables.Meta{Secret: true, AsFile: proto.ClickHouseUsersFile, Version: 1}),
		set("CLICKHOUSE_CLIENT", proto.ClickHouseClientConfig(proto.ClickHouseOwner, password), variables.Meta{Secret: true, AsFile: proto.ClickHouseClientFile, Version: 1}),
	)
}

// clickHouseNames are the variables a linked app is given (decision 0015
// section 3, as Countlytics reads them): the server's HTTP address, the
// user, password and database apart, and the whole address with them in it
// (http://user:password@host:8123/database, as Plausible reads it).
var clickHouseNames = []string{"CLICKHOUSE_URL", "CLICKHOUSE_USER", "CLICKHOUSE_PASSWORD", "CLICKHOUSE_DATABASE", "CLICKHOUSE_DATABASE_URL"}

// ClickHouseAppVars names, of an app's own variables, those a ClickHouse
// part Stackstead runs (named host) fills through its link, when one of the
// app's addresses names it: they go, so the app's own user (which the part
// never has) does not win over its own. database is the database they name.
func ClickHouseAppVars(vars map[string]string, host string) (drop []string, database string) {
	names := false
	for _, n := range []string{"CLICKHOUSE_URL", "CLICKHOUSE_DATABASE_URL", "CLICKHOUSE_HOST"} {
		if namesHost(vars[n], strings.ToLower(host)) {
			names = true
		}
	}
	if !names {
		return nil, ""
	}
	for _, n := range clickHouseNames {
		if _, set := vars[n]; set {
			drop = append(drop, n)
		}
	}
	sort.Strings(drop)
	database = cmpOrStr(vars["CLICKHOUSE_DATABASE"], vars["CLICKHOUSE_DB"])
	if database == "" {
		if u, err := neturl.Parse(vars["CLICKHOUSE_DATABASE_URL"]); err == nil {
			database = strings.Trim(u.Path, "/")
		}
	}
	return drop, database
}

func cmpOrStr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// clickHouseAddress fills a linked app's ClickHouse variables, suffixed for
// a second ClickHouse part, unless the app set one of them itself.
func clickHouseAddress(ctx context.Context, q db.Querier, box *secrets.Box, s, d services.Service, suffix string, out map[string]variables.Automatic) error {
	user, pw, dbs, err := mysqlLinkUser(ctx, q, box, s.WorkspaceID, d.ID, s.ID)
	if err != nil {
		return err
	}
	database := dbs[0]
	host := d.Name + ":" + strconv.Itoa(proto.ClickHouseHTTPPort)
	plain := neturl.URL{Scheme: "http", Host: host}
	whole := neturl.URL{Scheme: "http", User: neturl.UserPassword(user, pw), Host: host, Path: "/" + database}
	sfxNames := make([]string, len(clickHouseNames))
	for i, n := range clickHouseNames {
		sfxNames[i] = n + suffix
	}
	set, err := variables.NamesSetFor(ctx, q, s.WorkspaceID, s.ID, sfxNames)
	if err != nil {
		return err
	}
	for _, n := range sfxNames {
		if set[n] {
			return nil // the app set one itself: none of the family
		}
	}
	values := []string{plain.String(), user, pw, database, whole.String()}
	for i, n := range sfxNames {
		out[n] = variables.Automatic{Value: values[i], Secret: i == 2 || i == 4}
	}
	return nil
}
