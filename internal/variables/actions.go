// Variable actions: set, delete and reveal. Setting and deleting are staged
// (they take effect with the next deploy); revealing a secret is logged.
package variables

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// MaxValue is the largest value a variable can hold (64 KiB).
const MaxValue = 64 << 10

var varName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// where names the place a variable lives, for Activity.
func where(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, serviceID *uuid.UUID, envName string) string {
	if serviceID == nil {
		return envName + " (shared)"
	}
	var name string
	_ = tx.QueryRow(ctx, `select name from services where workspace_id = $1 and id = $2`, wsID, *serviceID).Scan(&name)
	return name
}

// getRow loads one variable and checks the person may see its project.
func getRow(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (row, string, error) {
	var envID uuid.UUID
	err := tx.QueryRow(ctx, `select environment_id from variables where workspace_id = $1 and id = $2`, c.WorkspaceID, id).Scan(&envID)
	if errors.Is(err, pgx.ErrNoRows) {
		return row{}, "", projects.ErrNotFound
	}
	if err != nil {
		return row{}, "", err
	}
	env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, envID)
	if err != nil {
		return row{}, "", err
	}
	rows, err := load(ctx, tx, c.WorkspaceID, envID)
	if err != nil {
		return row{}, "", err
	}
	for _, x := range rows {
		if x.ID == id {
			return x, env.Name, nil
		}
	}
	return row{}, "", projects.ErrNotFound
}

// RegisterActions adds the variable actions to reg.
func RegisterActions(reg *actions.Registry, box *secrets.Box) {
	reg.Register(actions.Definition{
		Name: "variable.set", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				ServiceID     *uuid.UUID
				Name          string
				Value         string
				Secret        bool
				AsFile        string
				LimitedTo     []uuid.UUID
				// Expand, when sent, says whether references are filled in.
				// The dashboard sends none: it is worked out (#1197).
				Expand *bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			name := strings.TrimSpace(in.Name)
			if !varName.MatchString(name) {
				return actions.Result{}, actions.Invalid("Use letters, digits and underscores for the variable name, starting with a letter or underscore, for example SMTP_HOST.")
			}
			// Stackstead's own names are its to set: one typed by a person
			// would quietly replace what it sets (#529).
			if strings.HasPrefix(strings.ToUpper(name), "STACKSTEAD_") {
				return actions.Result{}, actions.Invalid("Names starting with STACKSTEAD_ are set by Stackstead itself. Choose another name.")
			}
			if len(in.Value) > MaxValue {
				return actions.Result{}, actions.Invalid("A variable can hold at most 64 KB. Put larger files in a volume.")
			}
			if in.AsFile != "" && (!strings.HasPrefix(in.AsFile, "/") || path.Clean(in.AsFile) != in.AsFile || in.AsFile == "/") {
				return actions.Result{}, actions.Invalid("The file path must be a full path inside the app, for example /run/secrets/db_password.")
			}
			inEnv := func(id uuid.UUID) error {
				var ok bool
				if err := tx.QueryRow(ctx, `select exists (select 1 from services where workspace_id = $1 and environment_id = $2 and id = $3)`, c.WorkspaceID, env.ID, id).Scan(&ok); err != nil {
					return err
				}
				if !ok {
					return actions.Invalid("A variable can only be given to services in its own environment.")
				}
				return nil
			}
			if in.ServiceID != nil {
				if len(in.LimitedTo) > 0 {
					return actions.Result{}, actions.Invalid("Only shared variables can be limited to some services.")
				}
				if err := inEnv(*in.ServiceID); err != nil {
					return actions.Result{}, err
				}
				if err := guardDatabase(ctx, tx, c, in.ServiceID, name); err != nil {
					return actions.Result{}, err
				}
			}
			for _, id := range in.LimitedTo {
				if err := inEnv(id); err != nil {
					return actions.Result{}, err
				}
			}
			slices.SortFunc(in.LimitedTo, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
			meta := Meta{Secret: in.Secret, AsFile: in.AsFile, LimitedTo: slices.Compact(in.LimitedTo), Version: 1}
			if in.Expand != nil {
				meta.Expand = *in.Expand
			}

			var id uuid.UUID
			var nextRaw, liveRaw []byte
			err = tx.QueryRow(ctx, `select id, next, live from variables where workspace_id = $1 and environment_id = $2 and service_id is not distinct from $3 and name = $4`,
				c.WorkspaceID, env.ID, in.ServiceID, name).Scan(&id, &nextRaw, &liveRaw)
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				if in.Expand == nil {
					if meta.Expand, err = worksOut(ctx, tx, c.WorkspaceID, env.ID, in.ServiceID, meta.LimitedTo, in.Value, in.Secret, false); err != nil {
						return actions.Result{}, err
					}
				}
				id = uuid.Must(uuid.NewV7())
				sealed, err := box.Seal([]byte(in.Value), aad(id))
				if err != nil {
					return actions.Result{}, err
				}
				mb, _ := json.Marshal(meta)
				if _, err := tx.Exec(ctx, `insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed) values ($1, $2, $3, $4, $5, $6, $7)`,
					id, c.WorkspaceID, env.ID, in.ServiceID, name, mb, sealed); err != nil {
					return actions.Result{}, err
				}
			case err != nil:
				return actions.Result{}, err
			default:
				// What is staged wins over what is live: a change already
				// waiting says whether the value is filled in.
				was := false
				for i, raw := range [][]byte{nextRaw, liveRaw} {
					var m Meta
					if raw == nil || json.Unmarshal(raw, &m) != nil {
						continue
					}
					if m.Version >= meta.Version {
						meta.Version = m.Version + 1
					}
					if i == 0 || nextRaw == nil {
						was = was || m.Expand
					}
				}
				// An edit that says nothing about filling in keeps a value
				// Add an app or an import saved as a reference one while its
				// references are still known; any other value is worked out
				// as a new one (#1197).
				if in.Expand == nil {
					if meta.Expand, err = worksOut(ctx, tx, c.WorkspaceID, env.ID, in.ServiceID, meta.LimitedTo, in.Value, in.Secret, was); err != nil {
						return actions.Result{}, err
					}
				}
				sealed, err := box.Seal([]byte(in.Value), aad(id))
				if err != nil {
					return actions.Result{}, err
				}
				mb, _ := json.Marshal(meta)
				if _, err := tx.Exec(ctx, `update variables set next = $3, next_value_sealed = $4, updated_at = now() where workspace_id = $1 and id = $2`,
					c.WorkspaceID, id, mb, sealed); err != nil {
					return actions.Result{}, err
				}
			}
			kind := "variable"
			if in.Secret {
				kind = "secret"
			}
			return actions.Result{
				Output: map[string]any{"id": id, "version": meta.Version, "expand": meta.Expand},
				Activity: activity.Entry{Summary: "Set " + kind + " " + name + " for " + where(ctx, tx, c.WorkspaceID, in.ServiceID, env.Name) + ". It takes effect with the next deploy.",
					TargetKind: "variable", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "variable.delete", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			x, envName, err := getRow(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := guardDatabase(ctx, tx, c, x.ServiceID, x.Name); err != nil {
				return actions.Result{}, err
			}
			if x.Live == nil {
				_, err = tx.Exec(ctx, `delete from variables where workspace_id = $1 and id = $2`, c.WorkspaceID, x.ID)
			} else {
				_, err = tx.Exec(ctx, `update variables set next = null, next_value_sealed = null, updated_at = now() where workspace_id = $1 and id = $2`, c.WorkspaceID, x.ID)
			}
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Removed variable " + x.Name + " from " + where(ctx, tx, c.WorkspaceID, x.ServiceID, envName) + ". It goes with the next deploy.",
					TargetKind: "variable", TargetID: x.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "variable.reveal", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			x, envName, err := getRow(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			m, sealed := x.Next, x.NextSealed
			if m == nil {
				m, sealed = x.Live, x.LiveSealed
			}
			v, err := box.Open(sealed, aad(x.ID))
			if err != nil {
				return actions.Result{}, err
			}
			kind := "variable"
			if m.Secret {
				kind = "secret"
			}
			return actions.Result{
				Output: map[string]any{"value": string(v)},
				Activity: activity.Entry{Summary: "Revealed " + kind + " " + x.Name + " of " + where(ctx, tx, c.WorkspaceID, x.ServiceID, envName),
					TargetKind: "variable", TargetID: x.ID.String()},
			}, nil
		},
	})
}

// databaseOwned are the variables Stackstead makes for a database it runs:
// its password (and the file it is read from), user, database name and Redis
// settings. They change only through the database's own actions, which
// change the database and its linked apps together (#98).
var databaseOwned = map[string]bool{
	"POSTGRES_PASSWORD": true, "POSTGRES_PASSWORD_FILE": true, "POSTGRES_USER": true, "POSTGRES_DB": true, "REDIS_CONFIG": true,
}

// guardDatabase refuses a variable change on a database part: the names
// Stackstead makes for it are refused for everyone, and any other variable
// needs an owner or admin, as the database's own settings do (#98). Shared
// variables and app parts are not affected; an app may use these names for
// itself.
func guardDatabase(ctx context.Context, tx pgx.Tx, c actions.Call, serviceID *uuid.UUID, name string) error {
	if serviceID == nil {
		return nil
	}
	var kind string
	err := tx.QueryRow(ctx, `select kind from services where workspace_id = $1 and id = $2`, c.WorkspaceID, *serviceID).Scan(&kind)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && kind != "database") {
		return nil
	}
	if err != nil {
		return err
	}
	if !c.Actor.Role.AtLeast(tenancy.RoleAdmin) && c.Actor.Kind != actions.ActorSystem {
		return actions.ErrForbidden
	}
	if databaseOwned[strings.ToUpper(strings.TrimSpace(name))] {
		return actions.Invalid(name + " is the database's own, set by Stackstead. Change its password or settings on the database's page, so the database and the apps that use it change together.")
	}
	return nil
}

// worksOut says whether a value typed with no word on filling in (as the
// dashboard sends it) is filled in at deploy (#1197): see Fills. The names
// known are the ones the value can read where it is set, and the ones
// Stackstead sets there. A secret is filled in only when it was filled in
// before (an import's DATABASE_URL), and only while its references are
// still all known; otherwise it is kept as typed.
func worksOut(ctx context.Context, tx pgx.Tx, wsID, envID uuid.UUID, serviceID *uuid.UUID, limitedTo []uuid.UUID, value string, secret, was bool) (bool, error) {
	if !strings.Contains(value, "${") || (secret && !was) {
		return false, nil
	}
	have, err := readable(ctx, tx, wsID, envID, serviceID, limitedTo)
	if err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `select name from services where workspace_id = $1 and environment_id = $2`, wsID, envID)
	if err != nil {
		return false, err
	}
	parts, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return false, err
	}
	return Fills(value, secret, func(n string) bool { return have[n] || StacksteadSets(n, parts) }), nil
}

// readable is the names of the variables a value set at serviceID (nil for
// a shared one, limited to limitedTo) reads at deploy: for a part, its own
// and the shared ones that reach it; for a shared value, the shared ones that
// reach every part it reaches. A variable staged for removal is not read.
func readable(ctx context.Context, tx pgx.Tx, wsID, envID uuid.UUID, serviceID *uuid.UUID, limitedTo []uuid.UUID) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `select name, service_id, next from variables where workspace_id = $1 and environment_id = $2 and next is not null and (service_id is null or service_id is not distinct from $3)`,
		wsID, envID, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name string
		var owner *uuid.UUID
		var raw []byte
		if err := rows.Scan(&name, &owner, &raw); err != nil {
			return nil, err
		}
		var m Meta
		_ = json.Unmarshal(raw, &m)
		switch {
		case owner != nil, len(m.LimitedTo) == 0:
			out[name] = true
		case serviceID != nil:
			out[name] = out[name] || slices.Contains(m.LimitedTo, *serviceID)
		case len(limitedTo) > 0:
			out[name] = out[name] || !slices.ContainsFunc(limitedTo, func(id uuid.UUID) bool { return !slices.Contains(m.LimitedTo, id) })
		}
	}
	return out, rows.Err()
}

// Fills says whether a value a person typed is a reference to fill in at
// deploy: it refers to names, and known says each of them is set (so a
// typed ${STACKSTEAD_URL_WEB} reaches the app as the address). A script's
// ${HOME}, or any name nothing sets, keeps the value as typed. A value whose
// only ${ is $${ is filled in too, so $${NAME} reaches the app as ${NAME},
// unless it is a secret: a password with $${ in it is never altered.
func Fills(value string, secret bool, known func(string) bool) bool {
	required, optional := References(value)
	names := append(required, optional...)
	if len(names) == 0 {
		return !secret && strings.Contains(value, "$${")
	}
	for _, n := range names {
		if !known(n) {
			return false
		}
	}
	return true
}

// stacksteadNames are the names Stackstead fills in for a part: its address,
// its port, a linked database's address, and a mail service's settings.
var stacksteadNames = map[string]bool{
	"PUBLIC_URL": true, "PORT": true, "DATABASE_URL": true, "REDIS_URL": true,
	"STACKSTEAD_APP": true, "STACKSTEAD_PART": true, "STACKSTEAD_ENVIRONMENT": true,
	"MAIL_MAILER": true, "MAIL_HOST": true, "MAIL_PORT": true, "MAIL_USERNAME": true, "MAIL_PASSWORD": true,
	"MAIL_ENCRYPTION": true, "MAIL_SCHEME": true, "MAIL_FROM_ADDRESS": true, "MAIL_FROM_NAME": true,
	"SMTP_HOST": true, "SMTP_PORT": true, "SMTP_USER": true, "SMTP_PASS": true, "SMTP_FROM": true,
}

// StacksteadSets reports whether Stackstead fills in a name for a part of an
// environment whose parts are named parts: the names above, its own
// STACKSTEAD_APP, STACKSTEAD_PART and STACKSTEAD_ENVIRONMENT, and a part's
// STACKSTEAD_URL_<PART>, DATABASE_URL_<NAME> or REDIS_URL_<NAME>. A name for
// a part that is not there (a typo) is not one.
func StacksteadSets(name string, parts []string) bool {
	if stacksteadNames[name] {
		return true
	}
	for _, prefix := range []string{"STACKSTEAD_URL_", "DATABASE_URL_", "REDIS_URL_"} {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			return slices.ContainsFunc(parts, func(p string) bool { return partSuffix(p) == rest })
		}
	}
	return false
}

// partSuffix is a part's name as the names Stackstead sets for it end:
// upper case, anything not a letter or digit an underscore.
func partSuffix(part string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(part) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}
