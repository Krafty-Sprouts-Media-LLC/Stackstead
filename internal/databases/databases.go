// Package databases creates and connects managed databases: real, full
// PostgreSQL (16 to 18, optionally with pgvector) and Redis. A database is a
// service of kind "database" that always runs one copy, keeps its data on a
// volume, and is reachable only on its environment's private network.
// Passwords are generated, sealed, and never put in a container's
// environment. Linking a database to a service fills in its address.
package databases

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	neturl "net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Engines and the versions offered.
const (
	Postgres = "postgres"
	Redis    = proto.EngineRedis
	// Valkey is the open fork of Redis (#864): the same protocol, settings
	// and data, so it shares Redis's code; only its image and commands
	// differ.
	Valkey = proto.EngineValkey
)

// RedisLike says whether engine is Redis or Valkey.
func RedisLike(engine string) bool { return proto.RedisLike(engine) }

// MinMemoryBytes is the least memory limit a database of engine may be
// given: Redis and Valkey start in 64 MB; PostgreSQL's shared buffers, a
// backup's pg_dump and a few connections need 256 MB (#1034 review). The
// dashboard's picker reads it from the server, so the two never differ.
func MinMemoryBytes(engine string) int64 {
	switch {
	case RedisLike(engine):
		return 64 << 20
	case engine == MySQL:
		return 512 << 20 // MySQL alone takes a few hundred MB (decision 0020, section 4)
	case engine == ClickHouse:
		return clickHouseMinMemory // decision 0015 section 2
	}
	return 256 << 20
}

// PGVectorBase is the Debian release a new database with pgvector runs on:
// the one the official postgres images run on (#1453).
const PGVectorBase = "trixie"

// pgvectorBases are the Debian releases pgvector publishes images on.
var pgvectorBases = []string{"trixie", "bookworm"}

var (
	postgresVersions = []string{"16", "17", "18"}
	redisVersions    = []string{"8"}
	// valkeyVersions: 9 for new databases, 8 for ones brought from elsewhere.
	valkeyVersions = proto.ValkeyVersions
	redisPolicies  = []string{"noeviction", "allkeys-lru", "allkeys-lfu", "allkeys-random", "volatile-lru", "volatile-lfu", "volatile-random", "volatile-ttl"}
)

// StatementsCommand starts PostgreSQL with pg_stat_statements loaded, which
// only takes effect at a start (the image's entrypoint still runs first).
var StatementsCommand = []string{"postgres", "-c", "shared_preload_libraries=pg_stat_statements"}

// ArchiveCommand is StatementsCommand that also sends each change off the
// server with WAL-G (proto.ArchiveFlags), for one timeline, so it can go
// back to any second. Archiving, too, only takes effect at a start.
func ArchiveCommand(timeline string) []string {
	return append(slices.Clone(StatementsCommand), proto.ArchiveFlags(timeline)...)
}

// Paths inside the database containers.
const (
	PostgresPasswordFile = "/run/secrets/postgres_password"
	RedisConfigFile      = "/usr/local/etc/redis/stackstead.conf"
)

// RedisSettings are one Redis instance's own settings.
type RedisSettings struct {
	MaxmemoryBytes int64  `json:"maxmemoryBytes,omitempty"`
	Policy         string `json:"policy,omitempty"`
	Persistence    string `json:"persistence,omitempty"` // none, rdb or aof
}

// Settings is a database's part of its service settings.
type Settings struct {
	Engine     string   `json:"engine"`
	Version    string   `json:"version"`
	Extensions []string `json:"extensions,omitempty"`
	// Base is the Debian release under a pgvector image ("trixie",
	// "bookworm"; #1453): the one the database ran on before, so its text
	// sorts the same (the C library's collation). Empty is pgvector's own
	// default tag, as databases made before it have.
	Base                 string        `json:"base,omitempty"`
	Redis                RedisSettings `json:"redis,omitzero"`
	AllowDeveloperTunnel bool          `json:"allowDeveloperTunnel,omitempty"`
	// Statements is whether PostgreSQL loads pg_stat_statements (where its
	// time goes). New databases have it; older ones get it with Turn on,
	// which restarts the database once.
	Statements bool `json:"statements,omitempty"`
	// Archive is whether a PostgreSQL database sends each change off the
	// server as it happens (going back to any second). Databases get it
	// with Turn on, which restarts them once (new ones too, until the
	// disk guard lands).
	// Timeline names its history since it was made, or since a restore, an
	// Undo or an upgrade replaced its data: each has its own spool folder
	// (proto.WALSpoolPath) and its own place in the storage, so two
	// histories never mix.
	Archive  bool   `json:"archive,omitempty"`
	Timeline string `json:"timeline,omitempty"`
	// User and DBName are a Postgres database's user and database; empty
	// means app. Only an imported database has others: it keeps its own.
	User   string `json:"user,omitempty"`
	DBName string `json:"dbName,omitempty"`
	// Databases are a PostgreSQL part's other databases, beside DBName
	// (#733), in the order they were added: each its own address, backed up
	// and restored with the part.
	Databases []string `json:"databases,omitempty"`
}

// PostgresUser is the user a Postgres database's commands and address use.
func PostgresUser(d Settings) string { return cmp.Or(d.User, "app") }

// PostgresDB is the database a Postgres database's commands and address use.
func PostgresDB(d Settings) string { return cmp.Or(d.DBName, "app") }

// Ref names the database for a helper job, with its user and database.
func Ref(serviceID string, d Settings) *proto.DBRef {
	r := &proto.DBRef{ServiceID: serviceID, Engine: d.Engine}
	if d.Engine == Postgres {
		r.User, r.Name = PostgresUser(d), PostgresDB(d)
		r.Also = slices.Clone(d.Databases)
	}
	return r
}

// pgName is a Postgres user or database name Stackstead accepts: it goes
// into commands and addresses as it is.
var pgName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,62}$`)

// Of reads a database service's settings.
func Of(s services.Service) (Settings, error) {
	var d Settings
	if s.Kind != services.KindDatabase || len(s.Settings.Database) == 0 {
		return d, errors.New("not a database")
	}
	return d, json.Unmarshal(s.Settings.Database, &d)
}

// ErrTunnelForbidden means this person may not connect to this database.
var ErrTunnelForbidden = errors.New("Only owners and admins can connect to this database from their computer. An admin can allow developers in the database's settings.") //nolint:staticcheck // a sentence for people

// Password returns 32 random letters and digits.
func Password() string {
	const alphabet = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, 32)
	for i := range b {
		n, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[n.Int64()]
	}
	return string(b)
}

// checkPassword refuses a chosen password that cannot be stored as it is:
// none, a control character, or (Redis, whose config file holds it) a
// space or a quote.
func checkPassword(engine, pw string) error {
	if pw == "" || len(pw) > 512 {
		return actions.Invalid("The database password must be 1 to 512 characters.")
	}
	for _, r := range pw {
		if r < 0x20 || r == 0x7f || RedisLike(engine) && (r == ' ' || r == '"' || r == '\'') {
			return actions.Invalid("The database password has a character that cannot be stored as it is (a line break, a control character, or for Redis a space or a quote).")
		}
	}
	return nil
}

// redisConfig is the whole Redis configuration, password included.
func redisConfig(password string, r RedisSettings) string {
	var b strings.Builder
	fmt.Fprintf(&b, "requirepass %s\nbind * -::*\ndir /data\n", password)
	if r.MaxmemoryBytes > 0 {
		fmt.Fprintf(&b, "maxmemory %d\n", r.MaxmemoryBytes)
	}
	fmt.Fprintf(&b, "maxmemory-policy %s\n", r.Policy)
	switch r.Persistence {
	case "none":
		b.WriteString("save \"\"\nappendonly no\n")
	case "aof":
		b.WriteString("appendonly yes\n")
	default:
		b.WriteString("save 3600 1 300 100 60 10000\nappendonly no\n")
	}
	return b.String()
}

func checkRedis(r *RedisSettings) error {
	if r.Policy == "" {
		r.Policy = "noeviction"
	}
	if !slices.Contains(redisPolicies, r.Policy) {
		return actions.Invalid("The eviction policy must be one of " + strings.Join(redisPolicies, ", ") + ".")
	}
	if r.Persistence == "" {
		r.Persistence = "rdb"
	}
	if r.Persistence != "none" && r.Persistence != "rdb" && r.Persistence != "aof" {
		return actions.Invalid("Persistence is none (a cache), rdb (snapshots) or aof (every write).")
	}
	if r.MaxmemoryBytes < 0 {
		return actions.Invalid("The memory limit cannot be negative.")
	}
	return nil
}

// postgresImage is a PostgreSQL database's image, tag and data folder.
// With Base set the tag names its Debian release (18-trixie), so a minor
// update never moves the database onto another release: a new C library
// can sort text differently under the data and its indexes (#1494 item 7).
func postgresImage(d Settings) (image, tag, path string) {
	image, tag = "postgres", d.Version
	if d.Base != "" {
		tag += "-" + d.Base
	}
	if slices.Contains(d.Extensions, "pgvector") {
		image, tag = "pgvector/pgvector", "pg"+d.Version
		if d.Base != "" {
			tag += "-" + d.Base
		}
	}
	path = "/var/lib/postgresql/data"
	if d.Version >= "18" {
		path = "/var/lib/postgresql" // PostgreSQL 18 images keep data in a versioned folder under it
	}
	return image, tag, path
}

// plan works out a new database's image, settings and variables.
func plan(d *Settings, name string) (image, tag string, st services.Settings, err error) {
	st = services.Defaults()
	st.Replicas, st.OneCopyAtATime = 1, true
	st.StopGrace = services.Duration{Duration: time.Minute}
	switch d.Engine {
	case Postgres:
		if !slices.Contains(postgresVersions, d.Version) {
			return "", "", st, actions.Invalid("PostgreSQL " + d.Version + " is not offered. Choose 16, 17 or 18.")
		}
		for _, x := range d.Extensions {
			if x != "pgvector" {
				return "", "", st, actions.Invalid("The extension " + x + " needs its own image; pgvector is offered. Others that come with PostgreSQL can be turned on with CREATE EXTENSION.")
			}
		}
		if d.Base == "" {
			// Every new database is pinned to the Debian release the official
			// image runs on now (#1494 item 7), with pgvector or without, so
			// the two sort text alike (#1453) and an update never changes it.
			d.Base = PGVectorBase
		} else if d.Base != "" && !slices.Contains(pgvectorBases, d.Base) {
			return "", "", st, actions.Invalid("pgvector's image is offered on Debian " + strings.Join(pgvectorBases, " or ") + ".")
		}
		var path string
		image, tag, path = postgresImage(*d)
		st.Port = 5432
		// A new PostgreSQL database sends each change from its first start
		// (going back to any second), now that the disk guard keeps it up
		// when sending stops (Phase 9 point-in-time, task 3).
		d.Statements, d.Archive, d.Timeline = true, true, NewTimeline()
		st.Command = ArchiveCommand(d.Timeline)
		st.Volumes = []services.Volume{{Name: "db-" + name, Path: path}}
		if d.User != "" && !pgName.MatchString(d.User) || d.DBName != "" && !pgName.MatchString(d.DBName) {
			return "", "", st, actions.Invalid("A database user or name may use letters, digits, _ . and -, at most 63 characters.")
		}
		for i, n := range d.Databases {
			if !extraName.MatchString(n) || n == PostgresDB(*d) || slices.Contains(d.Databases[:i], n) {
				return "", "", st, actions.Invalid("The database name " + n + " cannot be used.")
			}
		}
		st.Health = services.Health{Kind: "exec", Command: []string{"pg_isready", "-U", PostgresUser(*d), "-d", PostgresDB(*d)}}
	case Redis:
		if !slices.Contains(redisVersions, d.Version) {
			return "", "", st, actions.Invalid("Redis " + d.Version + " is not offered. Choose 8.")
		}
		if err := checkRedis(&d.Redis); err != nil {
			return "", "", st, err
		}
		image, tag = "redis", d.Version
		st.Port = 6379
		st.Command = []string{proto.RedisServer(Redis), RedisConfigFile}
		st.Volumes = []services.Volume{{Name: "db-" + name, Path: "/data"}}
		d.User, d.DBName, d.Databases = "", "", nil
		st.Health = redisHealth()
	case Valkey:
		if !slices.Contains(valkeyVersions, d.Version) {
			return "", "", st, actions.Invalid("Valkey " + d.Version + " is not offered. Choose 9 (or 8 for a database brought from elsewhere).")
		}
		if err := checkRedis(&d.Redis); err != nil {
			return "", "", st, err
		}
		image, tag = "valkey/valkey", d.Version
		st.Port = 6379
		st.Command = []string{proto.RedisServer(Valkey), RedisConfigFile}
		st.Volumes = []services.Volume{{Name: "db-" + name, Path: "/data"}}
		d.User, d.DBName, d.Databases = "", "", nil
		st.Health = redisHealth()
	case MariaDB, MySQL:
		if image, tag, err = mysqlPlan(d, name, &st); err != nil {
			return "", "", st, err
		}
	case ClickHouse:
		if image, tag, err = clickHousePlan(d, name, &st); err != nil {
			return "", "", st, err
		}
	default:
		return "", "", st, actions.Invalid("Choose postgres, redis, valkey, mariadb, mysql or clickhouse.")
	}
	raw, _ := json.Marshal(d)
	st.Database = raw
	return image, tag, st, st.Check()
}

// EngineName is how an engine is said: PostgreSQL, Redis, Valkey.
func EngineName(engine string) string {
	switch engine {
	case Postgres, "": // rows from before engines were named are PostgreSQL
		return "PostgreSQL"
	case Redis:
		return "Redis"
	case Valkey:
		return "Valkey"
	case MariaDB:
		return "MariaDB"
	case MySQL:
		return "MySQL"
	case ClickHouse:
		return "ClickHouse"
	}
	return engine
}

// redisHealth pings a Redis-family database with the password from its
// config file (proto.RedisAuth sets both clients' variables).
func redisHealth() services.Health {
	return services.Health{Kind: "exec", Command: []string{"sh", "-c", proto.RedisAuth(RedisConfigFile) + proto.RedisCLIShell + ` ping | grep -q PONG`}}
}

// Create adds a database service with a new password to an environment.
// Copying an environment uses it too, so copies get new, empty databases.
func Create(ctx context.Context, tx pgx.Tx, box *secrets.Box, wsID uuid.UUID, env projects.Environment, name string, d Settings) (uuid.UUID, error) {
	return CreateWith(ctx, tx, box, wsID, env, name, d, Password())
}

// CreateWith is Create with a chosen password, as an imported database
// keeps the one it had (Redis: written into requirepass).
func CreateWith(ctx context.Context, tx pgx.Tx, box *secrets.Box, wsID uuid.UUID, env projects.Environment, name string, d Settings, password string) (uuid.UUID, error) {
	if err := checkPassword(d.Engine, password); err != nil {
		return uuid.Nil, err
	}
	name, err := services.CheckName(name)
	if err != nil {
		return uuid.Nil, err
	}
	image, tag, st, err := plan(&d, name)
	if err != nil {
		return uuid.Nil, err
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from services where environment_id = $1 and lower(name) = $2)`, env.ID, name).Scan(&taken); err != nil {
		return uuid.Nil, err
	}
	if taken {
		return uuid.Nil, actions.Invalid("This environment already has a service called " + name + ".")
	}
	if err := services.NamesFree(ctx, tx, env.ID, uuid.Nil, []string{name}); err != nil {
		return uuid.Nil, err
	}
	id := uuid.Must(uuid.NewV7())
	b, _ := json.Marshal(st)
	if _, err := tx.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, protected) values ($1, $2, $3, 'database', $4, $5, $6, $7, true)`,
		id, wsID, env.ID, name, image, tag, b); err != nil {
		return uuid.Nil, err
	}
	pw := password
	set := func(n, v string, m variables.Meta) error {
		return variables.Insert(ctx, tx, box, wsID, env.ID, &id, n, v, m)
	}
	switch d.Engine {
	case Postgres:
		err = errors.Join(
			set("POSTGRES_PASSWORD", pw, variables.Meta{Secret: true, AsFile: PostgresPasswordFile, Version: 1}),
			set("POSTGRES_PASSWORD_FILE", PostgresPasswordFile, variables.Meta{Version: 1}),
			set("POSTGRES_USER", PostgresUser(d), variables.Meta{Version: 1}),
			set("POSTGRES_DB", PostgresDB(d), variables.Meta{Version: 1}),
		)
		// A copy of a part with more databases makes them at its first start.
		if err == nil {
			err = setInitDB(ctx, tx, box, wsID, env.ID, id, d)
		}
	case Redis, Valkey:
		// The password lives only in the config file; REDIS_URL reads it from there.
		err = set("REDIS_CONFIG", redisConfig(pw, d.Redis), variables.Meta{Secret: true, AsFile: RedisConfigFile, Version: 1})
	case MariaDB, MySQL:
		err = MySQLVariables(d.Engine, pw, set)
	case ClickHouse:
		err = ClickHouseVariables(pw, set)
	}
	return id, err
}

// Automatic fills in the addresses of the databases linked to a service. With
// several of one engine, the first linked keeps DATABASE_URL (or REDIS_URL)
// and the others get the database's name as a suffix (DATABASE_URL_ANALYTICS).
func Automatic(box *secrets.Box) func(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
	return func(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
		rows, err := q.Query(ctx, `select d.id, l.names from database_links l join services d on d.id = l.database_id
			where l.service_id = $1 and d.workspace_id = $2 order by l.created_at, d.name`, s.ID, s.WorkspaceID)
		if err != nil {
			return nil, err
		}
		type link struct {
			id    uuid.UUID
			names []string
		}
		links, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (link, error) {
			var l link
			return l, r.Scan(&l.id, &l.names)
		})
		if err != nil {
			return nil, err
		}
		out := map[string]variables.Automatic{}
		seen := map[string]bool{}
		firstMySQL := true
		// The part's other databases' addresses, after every main one, so a
		// main one keeps the name it had (#733).
		var others []func()
		for _, l := range links {
			id := l.id
			d, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, s.WorkspaceID, id)
			if err != nil {
				continue
			}
			ds, err := Of(d)
			if err != nil {
				continue
			}
			var base, url, unproved string
			switch ds.Engine {
			case Postgres:
				pw, err := variables.ValueOf(ctx, q, box, s.WorkspaceID, d.ID, "POSTGRES_PASSWORD")
				if err != nil {
					return nil, err
				}
				user := PostgresUser(ds)
				// The app's own user once made and proved (design 5.4).
				if name, own, ok, proved, err := ownUser(ctx, q, box, s.WorkspaceID, d.ID, s.ID); err != nil {
					return nil, err
				} else if ok {
					user, pw = name, own
					if !proved {
						unproved = name
					}
				}
				u := neturl.URL{Scheme: "postgresql", User: neturl.UserPassword(user, pw), Host: d.Name + ":5432", Path: "/" + PostgresDB(ds)}
				base, url = "DATABASE_URL", u.String()
				for _, n := range l.names {
					if !slices.Contains(ds.Databases, n) {
						continue
					}
					x := u
					x.Path = "/" + n
					part := d.Name
					others = append(others, func() {
						key := ExtraVariable(n)
						if seen[key] {
							key = "DATABASE_URL_" + strings.ToUpper(strings.ReplaceAll(part, "-", "_")) + "_" + strings.ToUpper(n)
						}
						seen[key] = true
						out[key] = variables.Automatic{Value: x.String(), Secret: true, OwnUser: true}
					})
				}
			case Redis, Valkey:
				conf, err := variables.ValueOf(ctx, q, box, s.WorkspaceID, d.ID, "REDIS_CONFIG")
				if err != nil {
					return nil, err
				}
				pw := redisPassword(conf)
				u := neturl.URL{Scheme: "redis", User: neturl.UserPassword("", pw), Host: d.Name + ":6379", Path: "/0"}
				base, url = "REDIS_URL", u.String()
			case MariaDB, MySQL:
				// Its own user from the start (decision 0020, section 3), with
				// MYSQL_* beside it and, for the first such part, the names
				// WordPress and Laravel read.
				base = "DATABASE_URL"
				sfx := strings.TrimPrefix(linkKey(seen, base, d.Name), base)
				if url, err = mysqlAddress(ctx, q, box, s, d, sfx, firstMySQL, out); err != nil {
					return nil, err
				}
				firstMySQL = false
			case ClickHouse:
				// Its own user and database from the start (decision 0015
				// section 3): CLICKHOUSE_URL and the names apart.
				sfx := strings.TrimPrefix(linkKey(seen, "CLICKHOUSE_URL", d.Name), "CLICKHOUSE_URL")
				if err := clickHouseAddress(ctx, q, box, s, d, sfx, out); err != nil {
					return nil, err
				}
				seen["CLICKHOUSE_URL"], seen["CLICKHOUSE_URL"+sfx] = true, true
				continue
			default:
				continue
			}
			key := linkKey(seen, base, d.Name)
			seen[base] = true
			seen[key] = true
			out[key] = variables.Automatic{Value: url, Secret: true, OwnUser: ds.Engine == Postgres, Unproved: unproved}
		}
		for _, f := range others {
			f()
		}
		return out, nil
	}
}

func getDatabase(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (services.Service, Settings, error) {
	s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, id)
	if err != nil {
		return s, Settings{}, err
	}
	d, err := Of(s)
	if err != nil {
		return s, d, projects.ErrNotFound
	}
	return s, d, nil
}

// HelperRunsMySQL says whether a server's helper is connected (known) and
// does MariaDB and MySQL parts' jobs (proto.HelperCaps.MySQLParts). Nil:
// every helper does. The control server sets it from its helpers' hellos.
var HelperRunsMySQL func(server uuid.UUID) (known, can bool)

// HelperRunsClickHouse says whether a server's helper is connected and does
// ClickHouse parts' jobs (#715): helpers before 2.4.0 do not.
var HelperRunsClickHouse func(server uuid.UUID) (known, can bool)

// RegisterActions adds the database actions to reg.
func RegisterActions(reg *actions.Registry, box *secrets.Box) {
	registerInsideActions(reg)
	registerChangesActions(reg)
	registerUserActions(reg)
	registerConvertActions(reg, box)
	registerImportActions(reg)
	registerPasswordAction(reg)
	registerRetryAction(reg)
	registerShareAction(reg)
	registerGiveAction(reg)
	registerProtectAction(reg)
	registerUpgradeActions(reg)
	registerMoreActions(reg, box)
	reg.Register(actions.Definition{
		Name: "database.create", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				Name          string
				Engine        string
				Version       string
				Extensions    []string
				Redis         RedisSettings
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			// A new MariaDB part picks a current line; the older ones are kept
			// for imports and parts that already run them (owner, 2026-12-06).
			if in.Engine == MariaDB && !slices.Contains(proto.MariaDBNewVersions, in.Version) {
				return actions.Result{}, actions.Invalid("A new MariaDB database runs " + strings.Join(proto.MariaDBNewVersions, " or ") + ".")
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			// A helper that cannot do a MariaDB or MySQL part's jobs would
			// run it and refuse its users and backups (#1463 item 5).
			if MySQLLike(in.Engine) && HelperRunsMySQL != nil {
				if known, can := HelperRunsMySQL(env.ServerID); known && !can {
					return actions.Result{}, actions.Invalid("This server's helper is too old to run a " + EngineName(in.Engine) + " database. " + proto.UpdateForMySQLWords)
				}
			}
			if in.Engine == ClickHouse && HelperRunsClickHouse != nil {
				if known, can := HelperRunsClickHouse(env.ServerID); known && !can {
					return actions.Result{}, actions.Invalid("This server's helper is too old to run a ClickHouse database. " + proto.UpdateForMySQLWords)
				}
			}
			id, err := Create(ctx, tx, box, c.WorkspaceID, env, in.Name, Settings{Engine: in.Engine, Version: in.Version, Extensions: in.Extensions, Redis: in.Redis})
			if err != nil {
				return actions.Result{}, err
			}
			what := "PostgreSQL " + in.Version
			if RedisLike(in.Engine) || MySQLLike(in.Engine) || in.Engine == ClickHouse {
				what = EngineName(in.Engine) + " " + in.Version
			}
			return actions.Result{
				Output:   map[string]any{"id": id},
				Activity: activity.Entry{Summary: "Created database " + in.Name + " (" + what + ") in " + env.Name + ". It starts with its first deploy.", TargetKind: "service", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.link", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				ServiceIDs []uuid.UUID
				Unlink     bool
				// Database is one of the part's other databases (#733):
				// linking adds its own address, unlinking takes only that
				// away.
				Database string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			d, ds, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if in.Database != "" && !slices.Contains(ds.Databases, in.Database) {
				return actions.Result{}, actions.Invalid(d.Name + " has no database called " + in.Database + ".")
			}
			var names []string
			for _, sid := range in.ServiceIDs {
				s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, sid)
				if err != nil {
					return actions.Result{}, err
				}
				if s.EnvironmentID != d.EnvironmentID || s.Kind != services.KindApp {
					return actions.Result{}, actions.Invalid("A database can be linked to apps in its own environment.")
				}
				switch {
				case in.Unlink && in.Database != "":
					_, err = tx.Exec(ctx, `update database_links set names = array_remove(names, $3) where database_id = $1 and service_id = $2`, d.ID, s.ID, in.Database)
				case in.Unlink:
					_, err = tx.Exec(ctx, `delete from database_links where database_id = $1 and service_id = $2`, d.ID, s.ID)
				case in.Database != "":
					_, err = tx.Exec(ctx, `insert into database_links (database_id, service_id, names) values ($1, $2, array[$3::text])
						on conflict (database_id, service_id) do update set names = case when $3 = any(database_links.names) then database_links.names else database_links.names || $3::text end`, d.ID, s.ID, in.Database)
				default:
					_, err = tx.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2) on conflict do nothing`, d.ID, s.ID)
				}
				if err != nil {
					return actions.Result{}, err
				}
				names = append(names, s.Name)
			}
			what := d.Name
			if in.Database != "" {
				what = d.Name + "'s database " + in.Database
			}
			verb := "Linked " + what + " to "
			if in.Unlink {
				verb = "Unlinked " + what + " from "
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{
				Summary: verb + strings.Join(names, ", ") + ". Their connection address changes with their next deploy.", TargetKind: "service", TargetID: d.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.set_tunnel_access", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				Allow      bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, d, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			d.AllowDeveloperTunnel = in.Allow
			raw, _ := json.Marshal(d)
			if _, err := tx.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', $3::jsonb),
				live_settings = case when live_settings is null then null else jsonb_set(live_settings, '{database}', $3::jsonb) end
				where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, raw); err != nil {
				return actions.Result{}, err
			}
			summary := "Developers can no longer connect to " + s.Name + " from their computers"
			if in.Allow {
				summary = "Developers can now connect to " + s.Name + " from their computers (full access to its data)"
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{Summary: summary, TargetKind: "service", TargetID: s.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "tunnel.open", Risk: actions.RiskHigh, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				From       string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, d, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			// A tunnel gives full access to the data: owners and admins, or
			// developers where an admin allowed it.
			allowed := c.Actor.Role.AtLeast(tenancy.RoleAdmin) || c.Actor.Role == tenancy.RoleDeveloper && d.AllowDeveloperTunnel
			if !allowed {
				return actions.Result{}, ErrTunnelForbidden
			}
			var server uuid.UUID
			if err := tx.QueryRow(ctx, `select server_id from environments where id = $1`, s.EnvironmentID).Scan(&server); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"serverId": server, "serviceId": s.ID, "port": s.Settings.Port, "name": s.Name},
				Activity: activity.Entry{Summary: "Opened a database tunnel to " + s.Name + " (from " + in.From + ")", TargetKind: "service", TargetID: s.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.upgrade", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				Version    string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, d, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			// A new major version is tried on a copy first (design 5.5).
			return startRehearsal(ctx, tx, c, s, d, in.Version)
		},
	})
}

// redisPassword reads requirepass from a Redis configuration.
func redisPassword(conf string) string {
	for _, line := range strings.Split(conf, "\n") {
		if v, ok := strings.CutPrefix(line, "requirepass "); ok {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// Reshape changes a database that has never started to d: another version,
// extensions, user or database name, as when it is to take a copy from
// Dokploy (Add an app, its data from Dokploy). Its memory and password are
// kept. A database that has started is refused: its files are made, and
// POSTGRES_USER and POSTGRES_DB only take effect on the first start.
func Reshape(ctx context.Context, tx pgx.Tx, box *secrets.Box, wsID, id uuid.UUID, d Settings) error {
	s, err := services.Get(ctx, tx, actions.Actor{Kind: actions.ActorSystem}, wsID, id)
	if err != nil {
		return err
	}
	if s.Kind != "database" {
		return actions.Invalid(s.Name + " is not a database.")
	}
	if s.LiveSettings != nil {
		return actions.Invalid(s.Name + " has already started, so it keeps its user, database and version. Pair it with a database that matches, or start a new app.")
	}
	cur, err := Of(s)
	if err != nil {
		return err
	}
	if d.Redis == (RedisSettings{}) {
		d.Redis = cur.Redis
	}
	d.AllowDeveloperTunnel = cur.AllowDeveloperTunnel
	image, tag, st, err := plan(&d, s.Name)
	if err != nil {
		return err
	}
	st.MemoryBytes, st.CPU = s.Settings.MemoryBytes, s.Settings.CPU
	b, _ := json.Marshal(st)
	if _, err := tx.Exec(ctx, `update services set image = $3, tag = $4, settings = $5 where workspace_id = $1 and id = $2`, wsID, id, image, tag, b); err != nil {
		return err
	}
	if d.Engine != Postgres {
		return nil
	}
	if _, err := tx.Exec(ctx, `delete from variables where workspace_id = $1 and service_id = $2 and name in ('POSTGRES_USER', 'POSTGRES_DB')`, wsID, id); err != nil {
		return err
	}
	return errors.Join(
		variables.Insert(ctx, tx, box, wsID, s.EnvironmentID, &id, "POSTGRES_USER", PostgresUser(d), variables.Meta{Version: 1}),
		variables.Insert(ctx, tx, box, wsID, s.EnvironmentID, &id, "POSTGRES_DB", PostgresDB(d), variables.Meta{Version: 1}),
	)
}

// NewerVersion reports whether version a is after b, number by number
// ("18.10" is after "18.9"). A missing number counts as 0 (#710).
func NewerVersion(a, b string) bool {
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	// A part's digits count: "11.8.10-MariaDB" is 11.8.10, not 11.8.0
	// (#1463 item 39).
	num := func(parts []string, i int) (n int) {
		if i < len(parts) {
			digits := strings.IndexFunc(parts[i], func(r rune) bool { return r < '0' || r > '9' })
			if digits < 0 {
				digits = len(parts[i])
			}
			n, _ = strconv.Atoi(parts[i][:digits])
		}
		return n
	}
	for i := range max(len(as), len(bs)) {
		x, y := num(as, i), num(bs, i)
		if x != y {
			return x > y
		}
	}
	return false
}

// Newest is the major version a new database of engine runs when none is
// chosen; "" for an engine Stackstead does not run.
func Newest(engine string) string {
	switch engine {
	case Postgres:
		return postgresVersions[len(postgresVersions)-1]
	case Redis:
		return redisVersions[0]
	case Valkey:
		return valkeyVersions[0]
	case MariaDB:
		return proto.MariaDBNewVersions[0]
	case MySQL:
		return proto.MySQLVersions[0]
	case ClickHouse:
		return proto.ClickHouseVersions[0]
	}
	return ""
}
