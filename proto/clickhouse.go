// ClickHouse as a database Stackstead runs (#715, decision 0015): the
// analytics apps' event store (Countlytics, Plausible, Umami, PostHog).
// Stackstead writes its server and users settings, signs in inside the
// part with a client file it mounts, gives each linked app its own user
// and database, and backs it up with ClickHouse's own BACKUP.
package proto

import (
	"strconv"
	"strings"
)

// EngineClickHouse is ClickHouse's engine name.
const EngineClickHouse = "clickhouse"

// ClickHouseImageRepo is the image a ClickHouse part runs.
const ClickHouseImageRepo = "clickhouse/clickhouse-server"

// ClickHouseVersions are the long-term-support lines Stackstead runs, newest
// first (decision 0015 section 1): ClickHouse keeps the March and August
// releases of each year for a year.
var ClickHouseVersions = []string{"26.8", "26.3"}

// ClickHouseVersion is the line Stackstead runs for an image tag: its own
// line when that is one Stackstead runs, else the newest (a newer server
// reads an older one's data; it is never the other way).
func ClickHouseVersion(tag string) string {
	f := strings.SplitN(strings.TrimPrefix(tag, "v"), ".", 3)
	if len(f) >= 2 {
		line := f[0] + "." + f[1]
		for _, v := range ClickHouseVersions {
			if v == line {
				return v
			}
		}
	}
	return ClickHouseVersions[0]
}

// ClickHouse's ports on its private network: HTTP, which every analytics app
// speaks, and the native protocol.
const (
	ClickHouseHTTPPort   = 8123
	ClickHouseNativePort = 9000
)

// The files Stackstead mounts in a ClickHouse part (decision 0015 section 2):
// its server settings, its users (the owner, by a hash of its password), and
// the client's sign-in as that owner, so a client run inside the part needs
// no password on a command line.
const (
	ClickHouseConfigFile = "/etc/clickhouse-server/config.d/stackstead.xml"
	ClickHouseUsersFile  = "/etc/clickhouse-server/users.d/stackstead.xml"
	ClickHouseClientFile = "/etc/clickhouse-client/config.d/stackstead.xml"
)

// ClickHouseOwner is the part's own user, which makes the apps' users.
const ClickHouseOwner = "stackstead"

// ClickHouseDataPath is where the part keeps its data.
const ClickHouseDataPath = "/var/lib/clickhouse"

// ClickHouseSystemDatabase reports whether a database is ClickHouse's own,
// which no app is given and no backup carries.
func ClickHouseSystemDatabase(name string) bool {
	switch strings.ToLower(name) {
	case "system", "information_schema", "default":
		return true
	}
	return false
}

// ClickHouseClientConfig is the client file that signs in as user with
// password. The password is written as XML text.
func ClickHouseClientConfig(user, password string) string {
	return "<config>\n  <user>" + xmlText(user) + "</user>\n  <password>" + xmlText(password) + "</password>\n</config>\n"
}

// ClickHouseHealth asks the server's HTTP ping, which needs no sign-in.
var ClickHouseHealth = []string{"wget", "-qO-", "http://127.0.0.1:" + strconv.Itoa(ClickHouseHTTPPort) + "/ping"}

// xmlText escapes s for an XML element's text.
func xmlText(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
}
