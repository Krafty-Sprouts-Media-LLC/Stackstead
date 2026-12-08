// MariaDB and MySQL as databases Stackstead runs (#96, decision 0020): the
// part (sections 1, 4 and 6), and its links (section 3). Root's password is
// a secret mounted as a file and root signs in only from inside the
// container (127.0.0.1); Stackstead's own work signs in with a [client]
// file mounted the same way. Each linked app gets its own user, granted on
// the databases its link holds, and its address carries that user from the
// start: there is no shared user an app could fall back on, as PostgreSQL's
// owner is.
package databases

import (
	"context"
	"encoding/json"
	"errors"
	neturl "net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// MariaDB and MySQL engine names.
const (
	MariaDB = proto.EngineMariaDB
	MySQL   = proto.EngineMySQL
)

// MySQLLike says whether engine is MariaDB or MySQL.
func MySQLLike(engine string) bool { return proto.MySQLLike(engine) }

// MySQLClientVariable is the secret that holds a MySQL-like part's [client]
// file (proto.MySQLClientFile): root's name and password.
const MySQLClientVariable = "MYSQL_CLIENT_CONFIG"

// mysqlHealthTimeout is how long a MySQL-like part may take to be ready: a
// first start makes the system tables before the server listens.
const mysqlHealthTimeout = 5 * time.Minute

// mysqlNewMemory is the memory a new part starts with (section 4).
func mysqlNewMemory(engine string) int64 {
	if engine == MySQL {
		return 1 << 30
	}
	return 512 << 20
}

// rootVariable is the image's own name for root's password: MARIADB_ or
// MYSQL_ROOT_PASSWORD, with _FILE and _HOST beside it.
func rootPrefix(engine string) string {
	if engine == MySQL {
		return "MYSQL"
	}
	return "MARIADB"
}

// mysqlVersionWords say which lines may be picked.
func mysqlVersionWords(engine string) string {
	if engine == MySQL {
		return "MySQL " + strings.Join(proto.MySQLVersions, " or ")
	}
	return "MariaDB " + strings.Join(proto.MariaDBVersions, ", ")
}

// mysqlPlan fills in a MySQL-like part's image and settings. The server's
// options depend on its memory, so the deploy puts them on (MySQLCommand).
func mysqlPlan(d *Settings, name string, st *services.Settings) (image, tag string, err error) {
	if !slices.Contains(proto.MySQLVersionsOf(d.Engine), d.Version) {
		return "", "", actions.Invalid(EngineName(d.Engine) + " " + d.Version + " is not offered. Choose " + mysqlVersionWords(d.Engine) + ".")
	}
	if len(d.Extensions) > 0 {
		return "", "", actions.Invalid(EngineName(d.Engine) + " takes no extensions here.")
	}
	image, tag = d.Engine, d.Version
	st.Port = proto.MySQLPort
	st.Volumes = []services.Volume{{Name: "db-" + name, Path: "/var/lib/mysql"}}
	d.User, d.DBName, d.Databases, d.Redis = "", "", nil, RedisSettings{}
	d.Statements, d.Archive, d.Timeline = false, false, ""
	if st.MemoryBytes == 0 {
		st.MemoryBytes = mysqlNewMemory(d.Engine)
	}
	st.Health = services.Health{Kind: "exec", Command: MySQLHealth(d.Engine), Timeout: services.Duration{Duration: mysqlHealthTimeout}}
	return image, tag, nil
}

// MySQLHealth signs in as root over TCP to 127.0.0.1 and asks SELECT 1.
// Both images first run a temporary server with networking off (and
// MariaDB's upgrade step does too); over TCP the check cannot pass then, as
// a socket ping would (section 4).
func MySQLHealth(engine string) []string {
	return []string{proto.MySQLClient(engine), "--defaults-extra-file=" + proto.MySQLClientFile, "--protocol=TCP", "-h", "127.0.0.1",
		"-P", strconv.Itoa(proto.MySQLPort), "-N", "-e", "SELECT 1"}
}

// MySQLCommand is what a MySQL-like part runs with: the image's own server
// (through its entrypoint) and Stackstead's options for its line and
// memory limit.
func MySQLCommand(engine, version string, memoryBytes int64) []string {
	server := "mariadbd"
	if engine == MySQL {
		server = "mysqld"
	}
	return append([]string{server}, proto.MySQLServerFlags(engine, version, memoryBytes)...)
}

// MySQLCommandFor is MySQLCommand for a database service's settings, and
// false when it is not MySQL-like.
func MySQLCommandFor(st services.Settings) ([]string, bool) {
	if len(st.Database) == 0 {
		return nil, false
	}
	var d Settings
	if err := json.Unmarshal(st.Database, &d); err != nil || !MySQLLike(d.Engine) {
		return nil, false
	}
	return MySQLCommand(d.Engine, d.Version, st.MemoryBytes), true
}

// MySQLVariables are a new MySQL-like part's own variables: root's password
// as a file the image reads at its first start, root kept to the container
// itself, and Stackstead's [client] file.
func MySQLVariables(engine, password string, set func(n, v string, m variables.Meta) error) error {
	p := rootPrefix(engine)
	return errors.Join(
		set(p+"_ROOT_PASSWORD", password, variables.Meta{Secret: true, AsFile: proto.MySQLRootPasswordFile, Version: 1}),
		set(p+"_ROOT_PASSWORD_FILE", proto.MySQLRootPasswordFile, variables.Meta{Version: 1}),
		// Root may sign in from inside the container only (the image also
		// makes root@localhost for its socket): never from the network, so
		// it is never an app's.
		set(p+"_ROOT_HOST", "127.0.0.1", variables.Meta{Version: 1}),
		set(MySQLClientVariable, proto.MySQLClientConfig("root", password), variables.Meta{Secret: true, AsFile: proto.MySQLClientFile, Version: 1}),
	)
}

// maxMySQLUser is the longest user name Stackstead makes in MariaDB or
// MySQL: MySQL keeps 32 characters, and the turn-taking partner adds _b.
const maxMySQLUser = 30

// mysqlKept are names a MySQL-like user or database may not take.
func mysqlKept(n string) bool {
	return n == "root" || n == "mysql" || n == "mariadb" || n == "sys" || n == "app" || strings.HasPrefix(n, "stackstead_") ||
		proto.MySQLSystemDatabase(n) || strings.HasSuffix(n, "_owner")
}

// MySQLUserName is UserName within MySQL's length, never a name the server
// or Stackstead keeps.
func MySQLUserName(app, part string, taken func(string) bool) string {
	return userNameWithin(app, part, func(n string) bool {
		return mysqlKept(n) || taken != nil && taken(n)
	}, maxMySQLUser)
}

// linkDatabases reads the databases a link holds.
func linkDatabases(ctx context.Context, q db.Querier, dbID, appID uuid.UUID) ([]string, error) {
	var dbs []string
	err := q.QueryRow(ctx, `select databases from database_links where database_id = $1 and service_id = $2`, dbID, appID).Scan(&dbs)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	return dbs, err
}

// mysqlLinkUser is the user and databases a MySQL-like link gives its app:
// its active user (made, or recorded to be made by the users loop or the
// deploy), with its password. A link with none yet gets one recorded now,
// with a database of its own named for it (section 3: a new link), so the
// app's address is the same from its first deploy on.
func mysqlLinkUser(ctx context.Context, q db.Querier, box *secrets.Box, ws, dbID, appID uuid.UUID) (name, password string, dbs []string, err error) {
	for try := 0; try <= maxNameTries; try++ {
		var id uuid.UUID
		var sealed []byte
		err = q.QueryRow(ctx, `select id, name, password_sealed from database_users where workspace_id = $1 and database_id = $2
			and service_id = $3 and active and unlinked_at is null`, ws, dbID, appID).Scan(&id, &name, &sealed)
		if err == nil {
			pw, err := box.Open(sealed, userAAD(id))
			if err != nil {
				return "", "", nil, err
			}
			dbs, err = linkDatabases(ctx, q, dbID, appID)
			if err != nil {
				return "", "", nil, err
			}
			if len(dbs) == 0 {
				dbs = []string{name}
				if _, err := q.Exec(ctx, `update database_links set databases = $3 where database_id = $1 and service_id = $2 and databases = '{}'`, dbID, appID, dbs); err != nil {
					return "", "", nil, err
				}
				if dbs, err = linkDatabases(ctx, q, dbID, appID); err != nil {
					return "", "", nil, err
				}
			}
			return name, string(pw), dbs, nil
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return "", "", nil, err
		}
		// None yet: record one. Two callers may meet here; the loser of the
		// race reads the winner's row on the next turn.
		if err := recordMySQLUser(ctx, q, box, ws, dbID, appID); err != nil {
			var pe *pgconn.PgError
			if !errors.As(err, &pe) || pe.Code != "23505" {
				return "", "", nil, err
			}
		}
	}
	return "", "", nil, errors.New("no user could be recorded for the app")
}

// recordMySQLUser records a user to make for a MySQL-like link, named for
// its app and part, with a made password.
func recordMySQLUser(ctx context.Context, q db.Querier, box *secrets.Box, ws, dbID, appID uuid.UUID) error {
	var appName, partName string
	if err := q.QueryRow(ctx, `select p.name, s.name from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where s.id = $1`, appID).Scan(&appName, &partName); err != nil {
		return err
	}
	rows, err := q.Query(ctx, `select name from database_users where database_id = $1
		union select unnest(databases) from database_links where database_id = $1`, dbID)
	if err != nil {
		return err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	used := map[string]bool{}
	for _, n := range names {
		used[strings.ToLower(n)] = true
		used[otherName(n)] = true
	}
	name := MySQLUserName(appName, partName, func(n string) bool { return used[n] || used[otherName(n)] })
	id := uuid.Must(uuid.NewV7())
	sealed, err := box.Seal([]byte(Password()), userAAD(id))
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed)
		values ($1, $2, $3, $4, $5, $6)`, id, ws, dbID, appID, name, sealed)
	return err
}

// mysqlFamilies are the names a linked app is given beside DATABASE_URL,
// by family (section 3). If an app sets any name of a family itself,
// Stackstead fills none of that family.
var (
	mysqlSplit = []string{"MYSQL_HOST", "MYSQL_PORT", "MYSQL_USER", "MYSQL_PASSWORD", "MYSQL_DATABASE"}
	wordpress  = []string{"WORDPRESS_DB_HOST", "WORDPRESS_DB_USER", "WORDPRESS_DB_PASSWORD", "WORDPRESS_DB_NAME"}
	laravel    = []string{"DB_HOST", "DB_PORT", "DB_DATABASE", "DB_USERNAME", "DB_PASSWORD"}
)

// mysqlAddress is one MySQL-like link's address and the names that go with
// it. suffix is "" for the first MySQL-like part, else _<NAME>; first says
// it is the first MySQL-like part, which alone fills the WordPress and
// Laravel names.
func mysqlAddress(ctx context.Context, q db.Querier, box *secrets.Box, s, d services.Service, suffix string, first bool, out map[string]variables.Automatic) (string, error) {
	user, pw, dbs, err := mysqlLinkUser(ctx, q, box, s.WorkspaceID, d.ID, s.ID)
	if err != nil {
		return "", err
	}
	database := dbs[0]
	port := strconv.Itoa(proto.MySQLPort)
	u := neturl.URL{Scheme: "mysql", User: neturl.UserPassword(user, pw), Host: d.Name + ":" + port, Path: "/" + database}
	set, err := variables.NamesSetFor(ctx, q, s.WorkspaceID, s.ID, slices.Concat(mysqlSplit, wordpress, laravel, []string{"DB_CONNECTION"}))
	if err != nil {
		return "", err
	}
	fill := func(names []string, values []string, secret []bool, sfx string) {
		for _, n := range names {
			if set[n+sfx] {
				return // the app set one itself: none of the family
			}
		}
		for i, n := range names {
			out[n+sfx] = variables.Automatic{Value: values[i], Secret: secret[i]}
		}
	}
	fill(mysqlSplit, []string{d.Name, port, user, pw, database}, []bool{false, false, false, true, false}, suffix)
	if !first {
		return u.String(), nil
	}
	// WordPress's names: for the wordpress image, or an app whose own
	// WORDPRESS_DB_* were dropped for this database (#1618).
	var wpNames, lvNames bool
	if err := q.QueryRow(ctx, `select wordpress_names, laravel_names from database_links where database_id = $1 and service_id = $2`, d.ID, s.ID).Scan(&wpNames, &lvNames); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if imageBase(s.Image) == "wordpress" || wpNames {
		fill(wordpress, []string{d.Name + ":" + port, user, pw, database}, []bool{false, false, true, false}, "")
	}
	conn, connSet, err := variables.SetFor(ctx, q, box, s.WorkspaceID, s.ID, "DB_CONNECTION")
	if err != nil {
		return "", err
	}
	switch {
	case connSet && (conn == "mysql" || conn == "mariadb"):
		fill(laravel, []string{d.Name, port, database, user, pw}, []bool{false, false, false, false, true}, "")
	case !connSet && lvNames:
		// The app's own DB_* were dropped for this database (#1621): Laravel
		// is told which driver too, unless the app says.
		fill(append(slices.Clone(laravel), "DB_CONNECTION"), []string{d.Name, port, database, user, pw, "mysql"}, []bool{false, false, false, false, true, false}, "")
	}
	return u.String(), nil
}

// imageBase is an image's last name, without registry, path or tag:
// "wordpress" for docker.io/library/wordpress:6-php8.3.
func imageBase(image string) string {
	image, _, _ = strings.Cut(image, "@")
	b := path.Base(image)
	if i := strings.LastIndex(b, ":"); i >= 0 {
		b = b[:i]
	}
	return strings.ToLower(b)
}

// MySQLRestoreUsers are the apps' users of a MariaDB or MySQL part, with
// the databases each is granted on, for a restore to make again in its
// copy (#1442.5): a dump holds no users. A user whose link names no
// database yet has its own name's.
func MySQLRestoreUsers(ctx context.Context, q db.Querier, box *secrets.Box, databaseID uuid.UUID) ([]proto.MySQLUser, error) {
	users, err := PartUsers(ctx, q, box, databaseID)
	if err != nil {
		return nil, err
	}
	out := make([]proto.MySQLUser, 0, len(users))
	for _, u := range users {
		var dbs []string
		err := q.QueryRow(ctx, `select l.databases from database_links l join database_users x
			on x.database_id = l.database_id and x.service_id = l.service_id
			where x.database_id = $1 and x.name = $2 and x.active`, databaseID, u.Name).Scan(&dbs)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		if len(dbs) == 0 {
			dbs = []string{u.Name}
		}
		out = append(out, proto.MySQLUser{Name: u.Name, Password: u.Password, Databases: dbs})
	}
	return out, nil
}

// NamesWordPress says whether names, an app's own variables dropped for a
// database Stackstead runs, hold WordPress's (WORDPRESS_DB_*): the link
// then fills them for any image (#1618).
func NamesWordPress(names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return slices.Contains(wordpress, n) })
}

// MarkWordPressNames records on the link between a database and an app that
// the app reads WordPress's names (#1618).
func MarkWordPressNames(ctx context.Context, q db.Querier, dbID, appID uuid.UUID) error {
	_, err := q.Exec(ctx, `update database_links set wordpress_names = true where database_id = $1 and service_id = $2`, dbID, appID)
	return err
}

// NamesLaravel says whether names, an app's own variables dropped for a
// database Stackstead runs, hold Laravel's (DB_HOST and its family): the
// link then fills them, DB_CONNECTION too (#1621).
func NamesLaravel(names []string) bool {
	return slices.ContainsFunc(names, func(n string) bool { return slices.Contains(laravel, n) })
}

// MarkLaravelNames records on the link between a database and an app that
// the app reads Laravel's names (#1621).
func MarkLaravelNames(ctx context.Context, q db.Querier, dbID, appID uuid.UUID) error {
	_, err := q.Exec(ctx, `update database_links set laravel_names = true where database_id = $1 and service_id = $2`, dbID, appID)
	return err
}
