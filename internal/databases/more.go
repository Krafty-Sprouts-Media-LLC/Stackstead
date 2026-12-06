// More than one database in a PostgreSQL part (#733). A part starts with
// one database (app); Add a database makes another beside it, owned by the
// same role, so each part's own user works in it. Each is its own address:
// a part linked to it gets DATABASE_URL_<NAME>. Every database of the part
// is backed up in the part's one restore point and restored with it (Ref
// names them), moved with it to a new major version, and made again in a
// copy of its environment.
//
// Made before the part's first start, a database is made by that start (a
// script in the image's /docker-entrypoint-initdb.d); once it runs, the
// server makes it at once (proto.JobDBMake). If the server cannot,
// database.add_failed takes it back.
package databases

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// MaxDatabases is how many other databases a part may hold.
const MaxDatabases = 20

// extraName is a name another database may have: it goes into commands,
// addresses and variable names as it is.
var extraName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// InitDBFile is the script a part's first start runs to make its other
// databases.
const InitDBFile = "/docker-entrypoint-initdb.d/stackstead-databases.sql"

// initDBVariable holds InitDBFile's script (never in the environment).
const initDBVariable = "STACKSTEAD_DATABASES_SQL"

// InitDBScript makes each of names, as the image's first start does, run
// as owner (the image's user) in its main database. Each is the data
// role's, as the helper makes them later (pgMakeDatabase), so each part's
// own user works in it from the first start (#740, #733 review).
func InitDBScript(owner string, names []string) string {
	data := owner + "_data" // agent.DataRole
	var b strings.Builder
	b.WriteString(`do $ss$ begin
  if not exists (select 1 from pg_roles where rolname = '` + data + `') then
    create role "` + data + `" nologin nosuperuser nocreatedb nocreaterole noreplication nobypassrls;
  end if;
end $ss$;
`)
	for _, n := range names {
		b.WriteString(`create database "` + n + `" owner "` + data + `";` + "\n")
	}
	return b.String()
}

// setInitDB writes the first start's script for d's other databases.
func setInitDB(ctx context.Context, tx pgx.Tx, box *secrets.Box, wsID, envID, id uuid.UUID, d Settings) error {
	if _, err := tx.Exec(ctx, `delete from variables where workspace_id = $1 and service_id = $2 and name = $3`, wsID, id, initDBVariable); err != nil {
		return err
	}
	if len(d.Databases) == 0 {
		return nil
	}
	return variables.Insert(ctx, tx, box, wsID, envID, &id, initDBVariable, InitDBScript(PostgresUser(d), d.Databases), variables.Meta{AsFile: InitDBFile, Version: 1})
}

// ExtraVariable is the address variable a part linked to name gets.
func ExtraVariable(name string) string { return "DATABASE_URL_" + strings.ToUpper(name) }

// checkExtra refuses a name for another database of d.
func checkExtra(d Settings, partName, name string) error {
	switch {
	case !extraName.MatchString(name):
		return actions.Invalid("A database's name starts with a small letter and has only small letters, digits and _, at most 40.")
	case name == "postgres" || strings.HasPrefix(name, "template"):
		return actions.Invalid("PostgreSQL keeps the name " + name + " for itself. Choose another.")
	case name == PostgresDB(d) || slices.Contains(d.Databases, name):
		return actions.Invalid(partName + " already has a database called " + name + ".")
	case len(d.Databases) >= MaxDatabases:
		return actions.Invalid(partName + " already holds " + PostgresDB(d) + " and 20 more databases, the most a part holds.")
	}
	return nil
}

// setDatabases writes d into the part's settings, and into what runs when
// it has run: the databases are on the server at once, not at a deploy.
func setDatabases(ctx context.Context, tx pgx.Tx, wsID, id uuid.UUID, d Settings) error {
	raw, _ := json.Marshal(d)
	_, err := tx.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', $3::jsonb),
		live_settings = case when live_settings is null then null else jsonb_set(live_settings, '{database,databases}', coalesce($3::jsonb->'databases', '[]'::jsonb)) end
		where workspace_id = $1 and id = $2`, wsID, id, raw)
	return err
}

func registerMoreActions(reg *actions.Registry, box *secrets.Box) {
	reg.Register(actions.Definition{
		Name: "database.add", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				Name       string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, d, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			// One add at a time per part.
			if _, err := tx.Exec(ctx, `select 1 from services where id = $1 for update`, s.ID); err != nil {
				return actions.Result{}, err
			}
			if err := moves.Refuse(ctx, tx, "Databases can be added once the move ends.", s.ID); err != nil {
				return actions.Result{}, err
			}
			if s, d, err = getDatabase(ctx, tx, c, in.DatabaseID); err != nil {
				return actions.Result{}, err
			}
			if d.Engine != Postgres {
				return actions.Result{}, actions.Invalid(s.Name + " is " + EngineName(d.Engine) + ". Only a PostgreSQL part holds more than one database.")
			}
			if s.Settings.Paused || s.LiveSettings != nil && s.LiveSettings.Paused {
				return actions.Result{}, actions.Invalid(s.Name + " is stopped. Start it again first.")
			}
			name := strings.TrimSpace(in.Name)
			if err := checkExtra(d, s.Name, name); err != nil {
				return actions.Result{}, err
			}
			was := *Ref(s.ID.String(), d)
			d.Databases = append(slices.Clone(d.Databases), name)
			if err := setDatabases(ctx, tx, c.WorkspaceID, s.ID, d); err != nil {
				return actions.Result{}, err
			}
			if s.LiveSettings == nil {
				if err := setInitDB(ctx, tx, box, c.WorkspaceID, s.EnvironmentID, s.ID, d); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"started": false, "name": name}, Activity: activity.Entry{
					Summary:    "Added the database " + name + " to " + s.Name + ". It is made at its first start; a part linked to it gets " + ExtraVariable(name) + ".",
					TargetKind: "service", TargetID: s.ID.String()}}, nil
			}
			var server uuid.UUID
			if err := tx.QueryRow(ctx, `select server_id from environments where id = $1`, s.EnvironmentID).Scan(&server); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"started": true, "serverId": server, "ref": was, "name": name}, Activity: activity.Entry{
				Summary:    "Added the database " + name + " to " + s.Name + ". A part linked to it gets " + ExtraVariable(name) + "; it is backed up and restored with " + s.Name + ".",
				TargetKind: "service", TargetID: s.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.add_failed", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				Name       string
				Reason     string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, d, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if !slices.Contains(d.Databases, in.Name) {
				return actions.Result{}, actions.Invalid(s.Name + " has no database called " + in.Name + " to take back.")
			}
			d.Databases = slices.DeleteFunc(slices.Clone(d.Databases), func(n string) bool { return n == in.Name })
			if err := setDatabases(ctx, tx, c.WorkspaceID, s.ID, d); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update database_links set names = array_remove(names, $2) where database_id = $1`, s.ID, in.Name); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{
				Summary:    "Could not make the database " + in.Name + " in " + s.Name + ": " + strings.TrimSuffix(in.Reason, ".") + ". It was taken back; nothing else changed.",
				TargetKind: "service", TargetID: s.ID.String()}}, nil
		},
	})
}
