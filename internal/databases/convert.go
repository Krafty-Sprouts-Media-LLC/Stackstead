package databases

// Make it a managed database (#96, decision 0020 section 7): a MariaDB or
// MySQL app part's data moves by a dump into a new managed part, and its
// apps switch to it. Admins only. Nothing is started on the old part's
// data folder and nothing is written to it:
//
//  1. its root password must be known (its variables) and sign in; room is
//     checked; the confirm sheet names the databases found, assigns each to
//     the apps, and names the apps that stop: every part of the environment
//     whose variables name the old part's host, and any the admin adds;
//  2. the new part starts, with each app's link to the databases it is
//     given (kept) and its user;
//  3. the apps stop; the old database is made read-only for the copy and
//     dumped as root into the new part, where definers become each
//     database's locked owner; the counts, the definers and each app's
//     user reading its tables are checked;
//  4. only then are the apps' variables that named the old part replaced by
//     the new part's address, the old part stops, and the apps start.
//
// Any failure removes the new part, leaves the variables as they were, makes
// the old database writable again and starts the apps. A control server
// that restarts mid-way undoes it the same way, or finishes it once the
// switch was recorded. The old part is kept, stopped, with its volume, for
// 30 days, then removed with a notice. The work runs in internal/backups.

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// KeepConvertedFor is how long the old part is kept, stopped, after a
// conversion that succeeded.
const KeepConvertedFor = 30 * 24 * time.Hour

// ConvertSteps are a conversion's steps, as Activity names them.
var ConvertSteps = []string{
	1: "the look at the old database",
	2: "starting the new database",
	3: "stopping the apps",
	4: "the copy and the checks",
	5: "the switch",
}

// ConvertApp is a part that uses the old database, by its variables.
type ConvertApp struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Names are its variables that name the old part; they are replaced
	// by the new part's address at the switch.
	Names []string `json:"names"`
	// Database is the database its variables name, when they name one.
	Database string `json:"database,omitempty"`
}

// ConvertPlan is what a conversion of a part would do, before the look
// inside it. Refused says why it can't, one sentence each.
type ConvertPlan struct {
	PartID    uuid.UUID    `json:"partId"`
	Name      string       `json:"name"`
	Engine    string       `json:"engine"` // from the image: the look says the version
	RootKnown bool         `json:"rootKnown"`
	Apps      []ConvertApp `json:"apps"`
	Refused   []string     `json:"refused"`
	NewName   string       `json:"newName"`
}

// ConvertDetail is what a conversion keeps to finish or undo: no password.
type ConvertDetail struct {
	Server    uuid.UUID              `json:"server"`
	Env       uuid.UUID              `json:"env"`
	Part      uuid.UUID              `json:"part"`
	PartName  string                 `json:"partName"`
	Engine    string                 `json:"engine"`
	Version   string                 `json:"version,omitempty"`
	Line      string                 `json:"line,omitempty"`
	New       uuid.UUID              `json:"new,omitempty"`
	NewName   string                 `json:"newName"`
	NewVolume string                 `json:"newVolume,omitempty"`
	Apps      []uuid.UUID            `json:"apps"`
	AppNames  []string               `json:"appNames"`
	Assign    map[string][]uuid.UUID `json:"assign"` // database -> its apps
	Stopped   bool                   `json:"stopped,omitempty"`
	// ReadOnly and SuperReadOnly are MySQL's read_only and
	// super_read_only before the copy (the look reads them), to set back
	// on any undo: "0" or "1".
	ReadOnly      string `json:"readOnly,omitempty"`
	SuperReadOnly string `json:"superReadOnly,omitempty"`
	Switched      bool   `json:"switched,omitempty"`
	// WasPaused are the apps already held stopped before the conversion
	// stopped them: finish and undo leave them stopped (#1463 item 25).
	WasPaused  []uuid.UUID `json:"wasPaused,omitempty"`
	OldVolumes []string    `json:"oldVolumes,omitempty"`
	// WritableLeft is an undo whose Writable job did not succeed: the old
	// part may be held stopped or read-only, and the control server asks
	// again every round until it does (#1463 item 41).
	WritableLeft bool `json:"writableLeft,omitempty"`
	// WritableTries, WritableNext and WritableSaid pace the retries (backing
	// off to an hour) and say once in Activity that it is still not
	// writable.
	WritableTries int       `json:"writableTries,omitempty"`
	WritableNext  time.Time `json:"writableNext,omitempty"`
	WritableSaid  bool      `json:"writableSaid,omitempty"`
	// ReleaseLeft: an owner said the old part is writable again while its
	// helper may still hold it stopped; a release-only job is sent until
	// the helper says it is let go (#1574).
	ReleaseLeft bool `json:"releaseLeft,omitempty"`
	// FinishLeft: it switched, but its server could not be told, so its apps
	// are still held stopped; it is finished once the server answers (#2272).
	FinishLeft bool `json:"finishLeft,omitempty"`
}

// ReleaseHold is a release of a held part the action approved, for the
// caller to send to the part's server (#1574).
type ReleaseHold struct {
	PartID   uuid.UUID
	PartName string
	Server   uuid.UUID
}

// ConvertStart is a conversion the action recorded, to run once saved.
type ConvertStart struct {
	RunID  uuid.UUID
	PartID uuid.UUID
	Name   string
	Detail ConvertDetail
	Call   actions.Call
}

// mysqlImageEngine is the engine of a MariaDB or MySQL image, or "".
func mysqlImageEngine(image string) string {
	switch imageBase(image) {
	case "mariadb":
		return MariaDB
	case "mysql", "mysql-server", "percona-server":
		return MySQL
	}
	return ""
}

// MySQLLine is the line a source of version moves into: the oldest line
// Stackstead offers at or above it. ok is false when it is above every
// line: it is never moved down (decision 0020 section 7).
func MySQLLine(engine, version string) (line string, ok bool) {
	lines := proto.MySQLVersionsOf(engine)
	v := versionNumbers(version)
	if v == nil {
		return "", false
	}
	for i := len(lines) - 1; i >= 0; i-- {
		l := versionNumbers(lines[i] + ".0")
		if v[0] < l[0] || v[0] == l[0] && v[1] <= l[1] {
			return lines[i], true
		}
	}
	return "", false
}

// MySQLVersionKnown says whether a tag or version names a line (11.4,
// 8.0.36), not a moving one (latest, lts, 11).
func MySQLVersionKnown(version string) bool { return versionNumbers(version) != nil }

// MySQLNewest is the newest line a new part may pick.
func MySQLNewest(engine string) string {
	if engine == MySQL {
		return proto.MySQLVersions[0]
	}
	return proto.MariaDBNewVersions[0]
}

var versionNumbersRe = regexp.MustCompile(`^(\d+)\.(\d+)`)

func versionNumbers(v string) []int {
	m := versionNumbersRe.FindStringSubmatch(v)
	if m == nil {
		return nil
	}
	var a, b int
	_, _ = fmt.Sscan(m[1], &a)
	_, _ = fmt.Sscan(m[2], &b)
	return []int{a, b}
}

// namesHost says whether a variable's value names host: alone, or in an
// address (host:3306, @host, //host/).
func namesHost(value, host string) bool {
	re := regexp.MustCompile(`(?i)(^|[^a-z0-9_.-])` + regexp.QuoteMeta(host) + `($|[^a-z0-9_.-])`)
	return re.MatchString(value)
}

// mysqlFamilyOf is the family of names a variable belongs to, the ones the
// new part's link fills, or nil.
func mysqlFamilyOf(name string) []string {
	if name == "DATABASE_URL" {
		return []string{"DATABASE_URL"}
	}
	for _, f := range [][]string{mysqlSplit, wordpress, laravel} {
		if slices.Contains(f, name) {
			return f
		}
	}
	return nil
}

// databaseNamed is the database a family's variables name, or "".
func databaseNamed(vals map[string]string) string {
	for _, n := range []string{"WORDPRESS_DB_NAME", "MYSQL_DATABASE", "DB_DATABASE"} {
		if v := vals[n]; v != "" {
			return v
		}
	}
	if u, err := url.Parse(vals["DATABASE_URL"]); err == nil && len(u.Path) > 1 {
		return strings.TrimPrefix(u.Path, "/")
	}
	return ""
}

// PlanConvert looks at what converting part would do, from Stackstead's own
// records: its root password, the parts whose variables name it, and what
// would stop it. rootPW is root's password, never shown.
func PlanConvert(ctx context.Context, q db.Querier, box *secrets.Box, ws uuid.UUID, part services.Service) (ConvertPlan, string, error) {
	p := ConvertPlan{PartID: part.ID, Name: part.Name, Engine: mysqlImageEngine(part.Image), Apps: []ConvertApp{}, Refused: []string{}}
	refuse := func(format string, args ...any) { p.Refused = append(p.Refused, fmt.Sprintf(format, args...)) }
	if part.Kind == services.KindDatabase || p.Engine == "" {
		return p, "", actions.Invalid(part.Name + " is not a MariaDB or MySQL app part.")
	}
	vals, err := runningValues(ctx, q, box, ws, part.EnvironmentID)
	if err != nil {
		return p, "", err
	}
	// Root's password: the image's own names, or the file one names.
	own := map[string]string{}
	files := map[string]string{}
	for _, v := range vals {
		if v.ServiceID == nil || *v.ServiceID == part.ID {
			if _, set := own[v.Name]; !set || v.ServiceID != nil {
				own[v.Name] = v.Value
			}
			if v.AsFile != "" {
				files[v.AsFile] = v.Value
			}
		}
	}
	rootPW := ""
	for _, n := range []string{"MARIADB_ROOT_PASSWORD", "MYSQL_ROOT_PASSWORD"} {
		if rootPW == "" && own[n] != "" {
			rootPW = own[n]
		}
		if rootPW == "" && own[n+"_FILE"] != "" {
			rootPW = strings.TrimRight(files[own[n+"_FILE"]], "\r\n")
		}
	}
	// An undone conversion not yet writable again, said on the sheet before
	// anything starts (#1541 item 3); start refuses it too. (A running one
	// is not refused here: its own run plans with this.)
	var pending bool
	if err := q.QueryRow(ctx, `select exists (select 1 from mysql_conversions where part_id = $1 and state = 'failed'
		and coalesce((detail->>'writableLeft')::boolean, false))`, part.ID).Scan(&pending); err != nil {
		return p, "", err
	}
	if pending {
		refuse("%s's last conversion was undone, but it has not been made writable again yet. Stackstead keeps trying; an owner who made it writable by hand can say so on its Settings.", part.Name)
	}
	p.RootKnown = rootPW != ""
	if !p.RootKnown {
		refuse("Its root password is not in its variables (MARIADB_ROOT_PASSWORD or MYSQL_ROOT_PASSWORD, or a _FILE one Stackstead mounts), so its databases can't be listed or dumped.")
	}
	// The parts that name it.
	host := strings.ToLower(part.Name)
	names := map[uuid.UUID][]string{}
	byApp := map[uuid.UUID]map[string]string{}
	for _, v := range vals {
		if v.ServiceID != nil && *v.ServiceID == part.ID || !namesHost(v.Value, host) {
			continue
		}
		if v.ServiceID == nil {
			refuse("The environment's own variable %s names %s, and every part reads it. Set it on each app that needs it instead, then try again.", v.Name, part.Name)
			continue
		}
		names[*v.ServiceID] = append(names[*v.ServiceID], v.Name)
	}
	for _, v := range vals {
		if v.ServiceID != nil {
			if byApp[*v.ServiceID] == nil {
				byApp[*v.ServiceID] = map[string]string{}
			}
			byApp[*v.ServiceID][v.Name] = v.Value
		}
	}
	for app, ns := range names {
		var name, image, kind string
		if err := q.QueryRow(ctx, `select name, image, kind from services where id = $1 and workspace_id = $2`, app, ws).Scan(&name, &image, &kind); err != nil {
			return p, "", err
		}
		if kind == services.KindDatabase {
			continue
		}
		a := ConvertApp{ID: app, Name: name, Names: []string{}}
		replaced := map[string]bool{}
		for _, n := range ns {
			f := mysqlFamilyOf(n)
			if f == nil {
				refuse("%s's variable %s names %s, and Stackstead does not know what to put there instead. Change or remove it, then try again.", name, n, part.Name)
				continue
			}
			for _, m := range f {
				if _, set := byApp[app][m]; set && !replaced[m] {
					replaced[m] = true
					a.Names = append(a.Names, m)
				}
			}
			// WordPress's names are filled for any image once the conversion
			// marks the link (#1618).
			// Laravel's too, with DB_CONNECTION when the app does not set it (#1621).
			// An app that says another driver is refused: its DB_* would go and
			// nothing would fill them (review of #1632).
			if conn := byApp[app]["DB_CONNECTION"]; slices.Contains(laravel, n) && conn != "" && conn != "mysql" && conn != "mariadb" {
				refuse("%s's variable %s names %s, but its DB_CONNECTION is %s, not mysql or mariadb. Change it, then try again.", name, n, part.Name, conn)
			}
		}
		slices.Sort(a.Names)
		a.Database = databaseNamed(byApp[app])
		p.Apps = append(p.Apps, a)
	}
	slices.SortFunc(p.Apps, func(a, b ConvertApp) int { return strings.Compare(a.Name, b.Name) })
	p.NewName = part.Name + "-managed"
	if len(p.NewName) > 63 {
		p.NewName = part.Name[:55] + "-managed"
	}
	var taken bool
	if err := q.QueryRow(ctx, `select exists (select 1 from services where environment_id = $1 and lower(name) = lower($2))`, part.EnvironmentID, p.NewName).Scan(&taken); err != nil {
		return p, "", err
	}
	if taken {
		refuse("This environment already has a part called %s, the name the new database would take. Rename it, then try again.", p.NewName)
	}
	return p, rootPW, nil
}

// getConvertPart is the app part a conversion is about.
func getConvertPart(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (services.Service, error) {
	s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, id)
	if err != nil {
		return s, err
	}
	if s.Kind == services.KindDatabase || mysqlImageEngine(s.Image) == "" {
		return s, actions.Invalid(s.Name + " is not a MariaDB or MySQL app part.")
	}
	if s.LiveSettings == nil || s.LiveSettings.Paused {
		return s, actions.Invalid(s.Name + " is not running. Start it first: its data is copied from it while it runs.")
	}
	return s, nil
}

func registerConvertActions(reg *actions.Registry, box *secrets.Box) {
	reg.Register(actions.Definition{
		Name: "database.convert.check", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ PartID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := getConvertPart(ctx, tx, c, in.PartID)
			if err != nil {
				return actions.Result{}, err
			}
			p, _, err := PlanConvert(ctx, tx, box, c.WorkspaceID, s)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: p}, nil
		},
	})
	// An owner who made the old part writable by hand ends the retry
	// (#1541 item 2): when it can never succeed (its root password changed,
	// the helper can't reach it), only a person can say it is done.
	reg.Register(actions.Definition{
		Name: "database.convert.writable_done", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ PartID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.PartID)
			if err != nil {
				return actions.Result{}, err
			}
			tag, err := tx.Exec(ctx, `update mysql_conversions set detail = detail || '{"writableLeft": false, "releaseLeft": true}',
				reason = reason || ' ' || $3 where workspace_id = $1 and part_id = $2 and state = 'failed'
				and coalesce((detail->>'writableLeft')::boolean, false)`, c.WorkspaceID, s.ID, c.Actor.Label+" said it is writable again.")
			if err != nil {
				return actions.Result{}, err
			}
			if tag.RowsAffected() == 0 {
				return actions.Result{}, actions.Invalid(s.Name + " is not waiting to be made writable.")
			}
			return actions.Result{
				Output: map[string]any{"ok": true},
				Activity: activity.Entry{TargetKind: "service", TargetID: s.ID.String(),
					Summary: "Said " + s.Name + " is writable again after its undone conversion: Stackstead stopped trying, and a new conversion may start."},
			}, nil
		},
	})
	// An owner lets the helper go of a part it holds stopped with no
	// conversion waiting on it (#1574): the record that would send the
	// release is gone or no longer waiting, so nothing else will. Only the
	// owner, as with "it is writable again": the part may then run. The
	// release-only job is sent by the caller once this is saved.
	reg.Register(actions.Definition{
		Name: "database.convert.release_hold", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ PartID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.PartID)
			if err != nil {
				return actions.Result{}, err
			}
			if s.Kind == services.KindDatabase || mysqlImageEngine(s.Image) == "" {
				return actions.Result{}, actions.Invalid(s.Name + " is not a MariaDB or MySQL app part.")
			}
			var running, waiting bool
			if err := tx.QueryRow(ctx, `select
				exists (select 1 from mysql_conversions where part_id = $1 and state = 'running'),
				exists (select 1 from mysql_conversions where part_id = $1 and state = 'failed'
					and coalesce((detail->>'writableLeft')::boolean, false))`, s.ID).Scan(&running, &waiting); err != nil {
				return actions.Result{}, err
			}
			switch {
			case running:
				return actions.Result{}, actions.Invalid("A conversion of " + s.Name + " is under way; it lets the old part go itself when it ends.")
			case waiting:
				return actions.Result{}, actions.Invalid(s.Name + "'s last conversion was undone and Stackstead is still making it writable. If you made it writable by hand, say so on its Settings.")
			}
			rel := ReleaseHold{PartID: s.ID, PartName: s.Name}
			if err := tx.QueryRow(ctx, `select e.server_id from environments e join servers sv on sv.id = e.server_id
				where e.id = $1 and sv.removed_at is null`, s.EnvironmentID).Scan(&rel.Server); err != nil {
				return actions.Result{}, actions.Invalid(s.Name + "'s server is not there to ask.")
			}
			return actions.Result{
				Output: rel,
				Activity: activity.Entry{TargetKind: "service", TargetID: s.ID.String(),
					Summary: c.Actor.Label + " asked the helper to let go of " + s.Name + ", held stopped after a conversion, so it may run again."},
			}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "database.convert", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				PartID    uuid.UUID
				Databases map[string][]uuid.UUID // database -> the apps given it
				Stop      []uuid.UUID            // apps to stop beside those that name the part
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := getConvertPart(ctx, tx, c, in.PartID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := moves.Refuse(ctx, tx, "Making a database managed waits until the move ends.", s.ID); err != nil {
				return actions.Result{}, err
			}
			p, _, err := PlanConvert(ctx, tx, box, c.WorkspaceID, s)
			if err != nil {
				return actions.Result{}, err
			}
			if len(p.Refused) > 0 {
				return actions.Result{}, actions.Invalid(p.Refused[0])
			}
			det := ConvertDetail{Part: s.ID, PartName: s.Name, Engine: p.Engine, NewName: p.NewName, Env: s.EnvironmentID,
				Apps: []uuid.UUID{}, AppNames: []string{}, Assign: map[string][]uuid.UUID{}}
			if err := tx.QueryRow(ctx, `select server_id from environments where id = $1`, s.EnvironmentID).Scan(&det.Server); err != nil {
				return actions.Result{}, err
			}
			stop := map[uuid.UUID]bool{}
			for _, a := range p.Apps {
				stop[a.ID] = true
			}
			for _, id := range in.Stop {
				stop[id] = true
			}
			for db, apps := range in.Databases {
				if !mysqlDBName.MatchString(db) || proto.MySQLSystemDatabase(db) {
					return actions.Result{}, actions.Invalid("The database " + db + " is not one Stackstead can move.")
				}
				for _, a := range apps {
					if !stop[a] {
						return actions.Result{}, actions.Invalid("An app given a database must be one that stops for the copy.")
					}
				}
				det.Assign[db] = slices.Clone(apps)
			}
			// Every app that names the part loses those variables at the
			// switch, so each must be given a database: the one its own
			// variables name when the sheet gave it none.
			given := map[uuid.UUID]bool{}
			for _, apps := range det.Assign {
				for _, a := range apps {
					given[a] = true
				}
			}
			for _, a := range p.Apps {
				switch {
				case given[a.ID]:
				case a.Database != "" && mysqlDBName.MatchString(a.Database) && !proto.MySQLSystemDatabase(a.Database):
					det.Assign[a.Database] = append(det.Assign[a.Database], a.ID)
				default:
					return actions.Result{}, actions.Invalid(a.Name + " uses " + s.Name + " but was given no database. Choose the one it uses.")
				}
			}
			for id := range stop {
				var name, kind string
				var env uuid.UUID
				if err := tx.QueryRow(ctx, `select name, kind, environment_id from services where id = $1 and workspace_id = $2`, id, c.WorkspaceID).Scan(&name, &kind, &env); err != nil {
					if errors.Is(err, pgx.ErrNoRows) {
						return actions.Result{}, actions.Invalid("An app to stop is not in this workspace.")
					}
					return actions.Result{}, err
				}
				if env != s.EnvironmentID || kind == services.KindDatabase || id == s.ID {
					return actions.Result{}, actions.Invalid(name + " is not an app of " + s.Name + "'s environment.")
				}
				det.Apps, det.AppNames = append(det.Apps, id), append(det.AppNames, name)
			}
			// An earlier undo that has not made it writable yet is still
			// being retried: a new conversion would read the wrong
			// read-only values, and the retry could release this one's hold
			// mid-run (review of #1540).
			var pending bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from mysql_conversions where part_id = $1 and state = 'failed'
				and coalesce((detail->>'writableLeft')::boolean, false))`, s.ID).Scan(&pending); err != nil {
				return actions.Result{}, err
			}
			if pending {
				return actions.Result{}, actions.Invalid(s.Name + "'s last conversion was undone, but it has not been made writable again yet. Stackstead keeps trying; start again once Activity says it is writable.")
			}
			id := uuid.Must(uuid.NewV7())
			if _, err := tx.Exec(ctx, `insert into mysql_conversions (id, workspace_id, part_id, part_name, state, detail, started_by)
				values ($1, $2, $3, $4, 'running', $5, $6)`, id, c.WorkspaceID, s.ID, s.Name, det, c.Actor.Label); err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23505" {
					return actions.Result{}, actions.Invalid(s.Name + " is already being made a managed database.")
				}
				return actions.Result{}, err
			}
			stopping := "Nothing else stops."
			if len(det.AppNames) > 0 {
				stopping = strings.Join(det.AppNames, ", ") + " stop until it is done."
			}
			return actions.Result{
				Output: ConvertStart{RunID: id, PartID: s.ID, Name: s.Name, Detail: det, Call: c},
				Activity: activity.Entry{TargetKind: "service", TargetID: s.ID.String(),
					Summary: fmt.Sprintf("Making %s a managed database, %s: its data is copied by a dump. %s", s.Name, p.NewName, stopping)},
			}, nil
		},
	})
}

// mysqlDBName is a database name Stackstead writes into commands.
var mysqlDBName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_$-]{0,63}$`)

// LinkKept links app to a MariaDB or MySQL part on databases that come
// with the data (an import or a conversion: kept), and records its user,
// marked made: the import makes it in the part with the data and proves
// it, so the users loop neither makes it first nor renames it. It gives
// the user with its password, for the import.
func LinkKept(ctx context.Context, q db.Querier, box *secrets.Box, ws, dbID, appID uuid.UUID, dbs []string) (proto.MySQLUser, error) {
	if _, err := q.Exec(ctx, `insert into database_links (database_id, service_id, databases, databases_kept) values ($1, $2, $3, true)
		on conflict (database_id, service_id) do update set databases = excluded.databases, databases_kept = true`, dbID, appID, dbs); err != nil {
		return proto.MySQLUser{}, err
	}
	// One recorded already (an import again) is the one made again.
	var have bool
	if err := q.QueryRow(ctx, `select exists (select 1 from database_users where database_id = $1 and service_id = $2 and active)`, dbID, appID).Scan(&have); err != nil {
		return proto.MySQLUser{}, err
	}
	if !have {
		if err := recordMySQLUser(ctx, q, box, ws, dbID, appID); err != nil {
			return proto.MySQLUser{}, err
		}
	}
	if _, err := q.Exec(ctx, `update database_users set made_at = now(), proof_at = now() where database_id = $1 and service_id = $2 and active`, dbID, appID); err != nil {
		return proto.MySQLUser{}, err
	}
	name, pw, got, err := mysqlLinkUser(ctx, q, box, ws, dbID, appID)
	if err != nil {
		return proto.MySQLUser{}, err
	}
	return proto.MySQLUser{Name: name, Password: pw, Databases: got}, nil
}

// ConvertVariables are the ids of app's own variables a conversion
// replaces: every name of each family (DATABASE_URL, MYSQL_*, WORDPRESS_DB_*,
// DB_*) of which one names the old part. The link fills them anew; wordpress
// says WordPress's names were among them, so it fills those for any image
// (#1618). laravel says the same of Laravel's (#1621).
// Both what runs now and what is staged are read (#1463 item 31): the switch
// removes these variables outright and the apps deploy with what runs now,
// so a staged change that no longer names the part still has its live
// value removed, and one staged to name it is removed too.
func ConvertVariables(ctx context.Context, q db.Querier, box *secrets.Box, ws, env, app uuid.UUID, partName string) (ids []uuid.UUID, wordpress, laravel bool, err error) {
	vals, err := variables.EnvValuesOf(ctx, q, box, ws, env, variables.Live)
	if err != nil {
		return nil, false, false, err
	}
	staged, err := variables.EnvValues(ctx, q, box, ws, env)
	if err != nil {
		return nil, false, false, err
	}
	vals = append(vals, staged...)
	families := map[string]bool{}
	for _, v := range vals {
		if v.ServiceID != nil && *v.ServiceID == app && namesHost(v.Value, strings.ToLower(partName)) {
			for _, n := range mysqlFamilyOf(v.Name) {
				families[n] = true
			}
		}
	}
	var names []string
	seen := map[uuid.UUID]bool{}
	for _, v := range vals {
		if v.ServiceID != nil && *v.ServiceID == app && families[v.Name] && !seen[v.ID] {
			seen[v.ID] = true
			ids = append(ids, v.ID)
			names = append(names, v.Name)
		}
	}
	return ids, NamesWordPress(names), NamesLaravel(names), nil
}

// runningValues are an environment's variables as they run now, and the
// staged value of one never deployed (#1463 item 31): root's password and
// who names the part are what runs, not a change waiting for a deploy.
func runningValues(ctx context.Context, q db.Querier, box *secrets.Box, ws, env uuid.UUID) ([]variables.EnvValue, error) {
	live, err := variables.EnvValuesOf(ctx, q, box, ws, env, variables.Live)
	if err != nil {
		return nil, err
	}
	staged, err := variables.EnvValues(ctx, q, box, ws, env)
	if err != nil {
		return nil, err
	}
	have := map[uuid.UUID]bool{}
	for _, v := range live {
		have[v.ID] = true
	}
	for _, v := range staged {
		if !have[v.ID] {
			live = append(live, v)
		}
	}
	return live, nil
}
