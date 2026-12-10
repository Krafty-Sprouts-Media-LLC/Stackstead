package databases

// A MariaDB or MySQL service a Compose import makes a database Stackstead
// runs (decision 0020 section 7). The import makes the part and its apps,
// held stopped, and records a run; the run (internal/backups) looks on the
// server for the volume an earlier run of the stack left there:
//
//   - none, or an empty one: the part starts new and empty, the apps are
//     let go, and nothing else happens;
//   - one with data: it is never adopted nor changed. The helper copies it
//     and reads the copy with the exact image the data last ran on, dumps
//     it into the part, on the line at or above the data's own (never
//     down), with each app linked to the database its variables name, its
//     user made there, and the counts, definers and users checked;
//   - several, a running holder, an unknown image, a newer version or a
//     failed check: the part and its apps stay held stopped and empty, the
//     old volume is untouched, and Activity says why. The admin imports
//     again or removes the part.

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// ImportSteps are an import's steps, as Activity names them.
var ImportSteps = []string{
	1: "the look for its data on the server",
	2: "starting the new database",
	3: "the copy and the checks",
}

// ImportSource is what a Compose file says of a MariaDB or MySQL service
// made a database Stackstead runs.
type ImportSource struct {
	Engine string
	Line   string // the planned line
	Moving bool   // the tag names no version
	// DataVolume is the volume the file mounts at the data folder; Project
	// is the stack's name (name:), when the file gives it.
	DataVolume string
	Project    string
	Database   string // the one the image makes
}

// ImportDetail is what an import keeps: no password.
type ImportDetail struct {
	Server     uuid.UUID            `json:"server"`
	Env        uuid.UUID            `json:"env"`
	New        uuid.UUID            `json:"new"`
	NewName    string               `json:"newName"`
	Engine     string               `json:"engine"`
	Line       string               `json:"line"`
	Moving     bool                 `json:"moving,omitempty"`
	DataVolume string               `json:"dataVolume,omitempty"`
	Project    string               `json:"project,omitempty"`
	Database   string               `json:"database,omitempty"`
	Apps       []uuid.UUID          `json:"apps"`
	AppNames   []string             `json:"appNames"`
	AppDBs     map[uuid.UUID]string `json:"appDbs"` // the database each app's variables named
	Volume     string               `json:"volume,omitempty"`
	Version    string               `json:"version,omitempty"`
	NewVolume  string               `json:"newVolume,omitempty"`
	Started    bool                 `json:"started,omitempty"`
	// LetGo is set with the part and its apps let go, in the same
	// transaction: from then on the part holds live data, and a restart
	// finishes the import instead of holding it (review of #1485, 5b).
	LetGo bool `json:"letGo,omitempty"`
}

// MySQLAppVars sorts an app's own Compose variables for a MariaDB or MySQL
// part Stackstead runs as host: drop are the names of each family
// (DATABASE_URL, MYSQL_*, WORDPRESS_DB_*, DB_*) of which one names host,
// which the link fills instead; database is the one they name.
func MySQLAppVars(vars map[string]string, host string) (drop []string, database string) {
	families := map[string]bool{}
	for n, v := range vars {
		if namesHost(v, strings.ToLower(host)) {
			for _, m := range mysqlFamilyOf(n) {
				families[m] = true
			}
		}
	}
	named := map[string]string{}
	for n := range families {
		if _, set := vars[n]; set {
			drop = append(drop, n)
			named[n] = vars[n]
		}
	}
	return drop, databaseNamed(named)
}

// QueueImport records the import of the managed part id, just made by an
// import with apps (held stopped here until the run lets them go). The run
// starts on its own (Deps.StartImports).
func QueueImport(ctx context.Context, tx pgx.Tx, ws, id uuid.UUID, src ImportSource, apps map[uuid.UUID]string, by string) error {
	det := ImportDetail{New: id, Engine: src.Engine, Line: src.Line, Moving: src.Moving, DataVolume: src.DataVolume,
		Project: src.Project, Database: src.Database, Apps: []uuid.UUID{}, AppNames: []string{}, AppDBs: map[uuid.UUID]string{}}
	if err := tx.QueryRow(ctx, `select s.name, s.environment_id, e.server_id from services s join environments e on e.id = s.environment_id
		where s.id = $1 and s.workspace_id = $2`, id, ws).Scan(&det.NewName, &det.Env, &det.Server); err != nil {
		return err
	}
	for app, dbName := range apps {
		var name string
		if err := tx.QueryRow(ctx, `select name from services where id = $1 and workspace_id = $2`, app, ws).Scan(&name); err != nil {
			return err
		}
		det.Apps, det.AppNames = append(det.Apps, app), append(det.AppNames, name)
		if dbName != "" {
			det.AppDBs[app] = dbName
		}
	}
	return queueImport(ctx, tx, ws, det, by)
}

func queueImport(ctx context.Context, tx pgx.Tx, ws uuid.UUID, det ImportDetail, by string) error {
	if err := holdPaused(ctx, tx, append([]uuid.UUID{det.New}, det.Apps...)); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `insert into mysql_conversions (id, workspace_id, database_id, kind, part_name, state, detail, started_by)
		values ($1, $2, $3, 'import', $4, 'running', $5, $6)`, uuid.Must(uuid.NewV7()), ws, det.New, det.NewName, det, by)
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		return actions.Invalid(det.NewName + "'s data is already being imported.")
	}
	return err
}

// holdPaused holds parts stopped, staged and, where they run, live.
func holdPaused(ctx context.Context, q db.Querier, ids []uuid.UUID) error {
	_, err := q.Exec(ctx, `update services set settings = settings || '`+services.HeldJSON+`',
		live_settings = case when live_settings is null then null else live_settings || '`+services.HeldJSON+`' end where id = any($1)`, ids)
	return err
}

func registerImportActions(reg *actions.Registry) {
	// Import again: after a failed import, the same import, once the cause
	// is put right (the old stack stopped, the file's name: set).
	reg.Register(actions.Definition{
		Name: "database.import.again", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var det ImportDetail
			var state string
			err := tx.QueryRow(ctx, `select detail, state from mysql_conversions where workspace_id = $1 and database_id = $2 and kind = 'import'
				order by started_at desc limit 1`, c.WorkspaceID, in.DatabaseID).Scan(&det, &state)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, actions.Invalid("This database was not made by an import.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			if state != "failed" {
				return actions.Result{}, actions.Invalid("Only an import that failed can run again.")
			}
			det.Volume, det.Version, det.Started = "", "", false
			// Only the apps still there.
			var apps []uuid.UUID
			var names []string
			for i, a := range det.Apps {
				var n int
				if err := tx.QueryRow(ctx, `select count(*) from services where id = $1`, a).Scan(&n); err != nil {
					return actions.Result{}, err
				}
				if n == 1 {
					apps, names = append(apps, a), append(names, det.AppNames[i])
				}
			}
			det.Apps, det.AppNames = apps, names
			if err := queueImport(ctx, tx, c.WorkspaceID, det, c.Actor.Label); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"importing": true},
				Activity: activity.Entry{TargetKind: "service", TargetID: in.DatabaseID.String(),
					Summary: fmt.Sprintf("Importing %s's data again.", det.NewName)}}, nil
		},
	})
}
