// One database for the parts of an app that are one program (#2010). A
// MariaDB or MySQL link gets a database of its own, named for its user
// (section 3). WordPress's web and worker, though, are one site: the Compose
// file names the same database for both, and the worker must read the
// site's tables. So:
//
//   - On adding an app or importing a Compose file, parts whose own
//     variables named the same database share it: each link holds that
//     database, kept, and each part's own user is granted on it.
//   - On a part already linked (an app added before this), "Use web's
//     database" (database.link.share) points its link at another linked
//     part's database, and its user is granted on it at once. Its own
//     database is left as it is; nothing is dropped.
package databases

import (
	"context"
	"errors"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ShareNamed gives the apps linked to the MariaDB or MySQL part dbID whose
// variables named the same database (apps: app to the name, "" for none)
// that one database: two or more naming it share it. An app alone with its
// name keeps a database of its own, as before. A name Stackstead does not
// write into commands is left out.
func ShareNamed(ctx context.Context, q db.Querier, dbID uuid.UUID, apps map[uuid.UUID]string) error {
	by := map[string][]uuid.UUID{}
	names := map[string]string{}
	for app, name := range apps {
		if name == "" || !mysqlDBName.MatchString(name) || proto.MySQLSystemDatabase(name) || proto.ClickHouseSystemDatabase(name) {
			continue
		}
		k := strings.ToLower(name)
		by[k] = append(by[k], app)
		if _, ok := names[k]; !ok {
			names[k] = name
		}
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		ids := by[k]
		if len(ids) < 2 {
			continue
		}
		if _, err := q.Exec(ctx, `update database_links set databases = array[$3::text], databases_kept = true
			where database_id = $1 and service_id = any($2)`, dbID, ids, names[k]); err != nil {
			return err
		}
	}
	return nil
}

// LinkShare is what database.link.share checked: the part whose user is
// granted on its new database now (with Users.Retry).
type LinkShare struct {
	UserRetry
	Databases []string `json:"databases"`
}

// registerShareAction adds database.link.share.
func registerShareAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.link.share", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID, ServiceID, From uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			d, set, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if !OwnDatabaseEach(set.Engine) {
				return actions.Result{}, actions.Invalid("Only a MariaDB, MySQL or ClickHouse part's links name their database.")
			}
			if in.ServiceID == in.From {
				return actions.Result{}, actions.Invalid("Choose another part's database.")
			}
			if err := moves.Refuse(ctx, tx, HeldWords, d.ID); err != nil {
				return actions.Result{}, err
			}
			type link struct {
				name string
				dbs  []string
			}
			read := func(id uuid.UUID) (link, error) {
				var l link
				err := tx.QueryRow(ctx, `select s.name, l.databases from database_links l join services s on s.id = l.service_id
					where l.database_id = $1 and l.service_id = $2 and s.workspace_id = $3 for update of l`, d.ID, id, c.WorkspaceID).Scan(&l.name, &l.dbs)
				if errors.Is(err, pgx.ErrNoRows) {
					return l, actions.Invalid("That part is not linked to " + d.Name + ".")
				}
				return l, err
			}
			app, err := read(in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			from, err := read(in.From)
			if err != nil {
				return actions.Result{}, err
			}
			if len(from.dbs) == 0 {
				return actions.Result{}, actions.Invalid(from.name + " has no database in " + d.Name + " yet. Deploy it first.")
			}
			if slices.Equal(app.dbs, from.dbs) {
				return actions.Result{}, actions.Invalid(app.name + " already uses " + from.name + "'s database.")
			}
			if _, err := tx.Exec(ctx, `update database_links set databases = $3, databases_kept = true
				where database_id = $1 and service_id = $2`, d.ID, in.ServiceID, from.dbs); err != nil {
				return actions.Result{}, err
			}
			summary := app.name + " now uses " + from.name + "'s database in " + d.Name + " (" + strings.Join(from.dbs, ", ") + "), signing in as its own user. It reads it from its next deploy."
			if len(app.dbs) > 0 {
				summary += " Its own database (" + strings.Join(app.dbs, ", ") + ") is left as it is."
			}
			return actions.Result{
				Output:   LinkShare{UserRetry: UserRetry{DatabaseID: d.ID, ServiceID: in.ServiceID}, Databases: from.dbs},
				Activity: activity.Entry{Summary: summary, TargetKind: "service", TargetID: d.ID.String()},
			}, nil
		},
	})
}
