// Look inside a database (Phase 9 database tools, design 4.2 and 5.3): who
// may, and the record of each question. Looking inside reads every row, so it
// follows the same rule as reaching the data from a computer (the tunnel):
// admins and owners, and developers where an admin allowed it. The question's
// text is recorded in Activity; its answer never is.
package databases

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ErrInsideForbidden means this person may not look inside this database.
var ErrInsideForbidden = errors.New("Only owners and admins can look inside this database. An admin can allow developers in the database's Settings: Developers may open it from their computer.") //nolint:staticcheck // a sentence for people

// ErrInsideAdminsOnly is ErrInsideForbidden for ClickHouse, whose settings
// have no From your computer to allow developers in.
var ErrInsideAdminsOnly = errors.New("Only owners and admins can look inside this database.") //nolint:staticcheck // a sentence for people

// MaxQueryText is the longest question accepted, and recorded.
const MaxQueryText = 20000

// CanLookInside reports whether role may look inside a database with d.
func CanLookInside(role tenancy.Role, d Settings) bool {
	return role.AtLeast(tenancy.RoleAdmin) || role == tenancy.RoleDeveloper && d.AllowDeveloperTunnel
}

// Inside is what a look inside needs: the database, its server, and how a
// helper job names it.
type Inside struct {
	Service  services.Service
	ServerID uuid.UUID
	Ref      proto.DBRef
}

// LookInside checks that the caller may look inside the database id and
// that it is PostgreSQL or ClickHouse (#2467), and finds its server.
func LookInside(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (Inside, error) {
	return lookInside(ctx, tx, c, id, false)
}

// LookInsideForChanges is LookInside for Database changes, which MariaDB and
// MySQL have too (decision 0020 section 3) and ClickHouse does not.
func LookInsideForChanges(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (Inside, error) {
	return lookInside(ctx, tx, c, id, true)
}

func lookInside(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID, changes bool) (Inside, error) {
	s, d, err := getDatabase(ctx, tx, c, id)
	if err != nil {
		return Inside{}, err
	}
	if !CanLookInside(c.Actor.Role, d) {
		if d.Engine == ClickHouse {
			return Inside{}, ErrInsideAdminsOnly
		}
		return Inside{}, ErrInsideForbidden
	}
	// Changes are for PostgreSQL, MariaDB and MySQL; tables and questions for PostgreSQL and ClickHouse.
	can := d.Engine == Postgres || d.Engine == ClickHouse
	if changes {
		can = d.Engine == Postgres || MySQLLike(d.Engine)
	}
	if !can {
		return Inside{}, actions.Invalid(s.Name + " is " + EngineName(d.Engine) + ". Its Terminal tab opens its own client.")
	}
	in := Inside{Service: s, Ref: *Ref(s.ID.String(), d)}
	if err := tx.QueryRow(ctx, `select server_id from environments where id = $1`, s.EnvironmentID).Scan(&in.ServerID); err != nil {
		return Inside{}, err
	}
	return in, nil
}

// registerInsideActions adds database.inside.query. Listing the tables is
// checked with LookInside alone: it changes nothing worth a record.
func registerInsideActions(reg *actions.Registry) {
	type input struct {
		DatabaseID uuid.UUID
		SQL        string
	}
	out := func(in Inside) map[string]any {
		return map[string]any{"serverId": in.ServerID, "ref": in.Ref, "name": in.Service.Name}
	}
	reg.Register(actions.Definition{
		Name: "database.inside.query", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var i input
			if err := c.Decode(&i); err != nil {
				return actions.Result{}, err
			}
			sql := strings.TrimSpace(i.SQL)
			if sql == "" {
				return actions.Result{}, actions.Invalid("Type a question in SQL first.")
			}
			if len(sql) > MaxQueryText {
				return actions.Result{}, actions.Invalid("The question is over 20,000 characters. Ask a shorter one.")
			}
			in, err := LookInside(ctx, tx, c, i.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: out(in), Activity: activity.Entry{
				Summary:    "Asked " + in.Service.Name + " (reading only): " + sql,
				TargetKind: "service", TargetID: in.Service.ID.String(),
			}}, nil
		},
	})
}
