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
func OwnDatabaseEach(engine string) bool { return MySQLLike(engine) || engine == ClickHouse }

// clickHouseLogs are ClickHouse's own log tables, kept 7 days (decision 0015
// section 2): left as they come, they fill a small disk.
var clickHouseLogs = []string{"query_log", "query_thread_log", "query_views_log", "query_metric_log", "trace_log", "metric_log",
	"part_log", "text_log", "asynchronous_metric_log", "processors_profile_log", "error_log", "session_log"}

// clickHouseConfig is the server settings file: memory to 80% of the part's
// limit (ClickHouse reads its container's limit), small caches, its own logs
// kept 7 days, and its server log capped.
func clickHouseConfig() string {
	var b strings.Builder
	b.WriteString("<clickhouse>\n")
	b.WriteString("  <max_server_memory_usage_to_ram_ratio>0.8</max_server_memory_usage_to_ram_ratio>\n")
	b.WriteString("  <mark_cache_size>134217728</mark_cache_size>\n")
	b.WriteString("  <uncompressed_cache_size>0</uncompressed_cache_size>\n")
	b.WriteString("  <logger>\n    <size>50M</size>\n    <count>2</count>\n  </logger>\n")
	for _, t := range clickHouseLogs {
		b.WriteString("  <" + t + ">\n    <ttl>event_date + INTERVAL 7 DAY DELETE</ttl>\n  </" + t + ">\n")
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
// section 3): its address, and its user, password and database apart.
var clickHouseNames = []string{"CLICKHOUSE_URL", "CLICKHOUSE_USER", "CLICKHOUSE_PASSWORD", "CLICKHOUSE_DATABASE"}

// clickHouseAddress fills a linked app's ClickHouse variables, suffixed for
// a second ClickHouse part, unless the app set one of them itself. The
// address carries the database in its query, the form ClickHouse's HTTP
// interface reads.
func clickHouseAddress(ctx context.Context, q db.Querier, box *secrets.Box, s, d services.Service, suffix string, out map[string]variables.Automatic) error {
	user, pw, dbs, err := mysqlLinkUser(ctx, q, box, s.WorkspaceID, d.ID, s.ID)
	if err != nil {
		return err
	}
	database := dbs[0]
	u := neturl.URL{Scheme: "http", User: neturl.UserPassword(user, pw), Host: d.Name + ":" + strconv.Itoa(proto.ClickHouseHTTPPort), Path: "/",
		RawQuery: neturl.Values{"database": {database}}.Encode()}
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
	values := []string{u.String(), user, pw, database}
	for i, n := range sfxNames {
		out[n] = variables.Automatic{Value: values[i], Secret: i == 0 || i == 2}
	}
	return nil
}
