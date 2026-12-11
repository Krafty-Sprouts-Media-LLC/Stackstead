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

// Options are what the variable actions need from outside this package.
type Options struct {
	// Automatic gives the values Stackstead fills in for a part (its
	// address, port, linked databases, mail), the same as a deploy, so a
	// reference a person types on a part is worked out against what that
	// part really gets (#1216). Nil works it out from the part's settings
	// and links alone (tests).
	Automatic AutomaticFunc
}

// AutomaticFunc gives a part's automatic values, read in tx.
type AutomaticFunc func(ctx context.Context, tx pgx.Tx, wsID, serviceID uuid.UUID) (map[string]Automatic, error)

// RegisterActions adds the variable actions to reg.
func RegisterActions(reg *actions.Registry, box *secrets.Box, opts ...Options) {
	var o Options
	if len(opts) > 0 {
		o = opts[0]
	}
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
				// LimitedToWas, when sent, is the parts the form showed: only
				// what the person changed from it is applied, so a part that
				// joined the app since keeps the value (#1244).
				LimitedToWas *[]uuid.UUID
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
			var nextRaw, liveRaw, nextSealed, liveSealed []byte
			// Locked, so a part joining or leaving the app meanwhile is not
			// undone by this write (#1244).
			err = tx.QueryRow(ctx, `select id, next, live, next_value_sealed, live_value_sealed from variables where workspace_id = $1 and environment_id = $2 and service_id is not distinct from $3 and name = $4 for update`,
				c.WorkspaceID, env.ID, in.ServiceID, name).Scan(&id, &nextRaw, &liveRaw, &nextSealed, &liveSealed)
			// kept says why a value with a reference is kept as typed, for
			// the screen: a secret, a file, as it was before, or a name
			// nothing here sets (#1216).
			kept := ""
			work := func(was bool) (bool, error) {
				switch {
				// A file (a config or a template) is never filled in unless
				// asked, or it was before (#1216).
				case in.AsFile != "" && !was:
					kept = "file"
					return false, nil
				case in.Secret && !was:
					kept = "secret"
					return false, nil
				}
				ok, err := worksOut(ctx, tx, o.Automatic, c.WorkspaceID, env.ID, in.ServiceID, meta.LimitedTo, name, in.Value, in.Secret, was)
				if !ok {
					kept = "unknown"
				}
				return ok, err
			}
			switch {
			case errors.Is(err, pgx.ErrNoRows):
				if in.Expand == nil {
					if meta.Expand, err = work(false); err != nil {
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
				// waiting says whether the value is filled in, and what it was.
				was, before := false, []byte(nil)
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
						before = [][]byte{nextSealed, liveSealed}[i]
						// Where a shared value goes (#1244). An edit that says
						// nothing keeps its parts: it never gives a limited
						// value to every part. A form's list changes only what
						// the person changed, so a part that joined the app
						// since keeps it.
						sameReach := true
						if in.ServiceID == nil {
							switch {
							case in.LimitedToWas != nil:
								sameReach = sameParts(meta.LimitedTo, *in.LimitedToWas)
								if len(meta.LimitedTo) > 0 {
									meta.LimitedTo = changedFrom(m.LimitedTo, *in.LimitedToWas, meta.LimitedTo)
									if len(meta.LimitedTo) == 0 {
										return actions.Result{}, actions.Invalid("The parts " + name + " is for changed while it was open. Open it again, then save.")
									}
								}
							case in.LimitedTo == nil:
								meta.LimitedTo = m.LimitedTo
							default:
								sameReach = sameParts(meta.LimitedTo, m.LimitedTo)
							}
						}
						// Still the app's value, which joining and leaving its
						// group follow, only while a person has not chosen its
						// parts by hand. One added again after its removal was
						// staged is a new value.
						meta.ForApp = m.ForApp && i == 0 && in.ServiceID == nil && sameReach
					}
				}
				// An edit that says nothing about filling in keeps the value's
				// meaning (#1216): one saved with a ${ in it stays as it was,
				// filled in while its references are still known (#1197), or
				// kept as typed. Only a value that had no ${ before is worked
				// out as a new one, and the screen says which.
				if in.Expand == nil {
					// Kept as it was only while it refers to the same names: a
					// reference changed (a typo fixed) is worked out anew.
					had := false
					if before != nil {
						if v, err := box.Open(before, aad(id)); err == nil {
							had = strings.Contains(string(v), "${") && sameReferences(string(v), in.Value)
						}
					}
					switch {
					case had && !was:
						meta.Expand, kept = false, "before"
					default:
						if meta.Expand, err = work(was); err != nil {
							return actions.Result{}, err
						}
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
				Output: map[string]any{"id": id, "version": meta.Version, "expand": meta.Expand, "kept": keptWhy(kept, meta.Expand, in.Value)},
				Activity: activity.Entry{Summary: "Set " + kind + " " + name + " for " + where(ctx, tx, c.WorkspaceID, in.ServiceID, env.Name) + ". It takes effect with the next deploy.",
					TargetKind: "variable", TargetID: id.String()},
			}, nil
		},
	})

	// variable.share_with lets a part read shared values a person limited to
	// other parts: what joining the app's group never does by itself, since
	// it may be a secret (#1244). The part gets them with its next deploy.
	// A value given by hand is no longer one joining hands out.
	reg.Register(actions.Definition{
		Name: "variable.share_with", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID
				Names     []string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var envID uuid.UUID
			var svc string
			err := tx.QueryRow(ctx, `select environment_id, name from services where workspace_id = $1 and id = $2`, c.WorkspaceID, in.ServiceID).Scan(&envID, &svc)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, envID)
			if err != nil {
				return actions.Result{}, err
			}
			if len(in.Names) == 0 {
				return actions.Result{}, actions.Invalid("Name the shared variables " + svc + " should read.")
			}
			// A secret limited to other parts is widened only by those who can
			// reveal it (admins), or by setting it again with its value (#1301).
			if !c.Actor.Role.AtLeast(tenancy.RoleAdmin) && c.Actor.Kind != actions.ActorSystem {
				secret, err := names(ctx, tx, `select v.name from variables v
					where v.workspace_id = $1 and v.environment_id = $2 and v.service_id is null and v.next is not null
					  and (v.next->>'secret')::boolean is true and jsonb_typeof(v.next->'limitedTo') = 'array'
					  and not v.next->'limitedTo' ? $3 and v.name = any($4)
					order by v.name`, c.WorkspaceID, env.ID, in.ServiceID.String(), in.Names)
				if err != nil {
					return actions.Result{}, err
				}
				if len(secret) > 0 {
					what, it := " is a secret", "it"
					if len(secret) > 1 {
						what, it = " are secrets", "them"
					}
					return actions.Result{}, actions.Invalid(strings.Join(secret, ", ") + what + " limited to other parts. An admin can let " + svc + " read " + it + ", or you can set " + it + " again with the value and choose the parts there.")
				}
			}
			given, err := names(ctx, tx, `update variables v
				set next = jsonb_set(jsonb_set(v.next, '{limitedTo}', (v.next->'limitedTo') || to_jsonb($3::text)),
				        '{version}', to_jsonb(greatest(coalesce((v.next->>'version')::int, 0), coalesce((v.live->>'version')::int, 0)) + 1))
				        - 'forApp'
				where v.workspace_id = $1 and v.environment_id = $2 and v.service_id is null and v.next is not null
				  and jsonb_typeof(v.next->'limitedTo') = 'array' and not v.next->'limitedTo' ? $3 and v.name = any($4)
				returning v.name`, c.WorkspaceID, env.ID, in.ServiceID.String(), in.Names)
			if err != nil {
				return actions.Result{}, err
			}
			if len(given) == 0 {
				return actions.Result{}, actions.Invalid(svc + " already reads these, or they are not shared variables limited to some parts.")
			}
			return actions.Result{
				Output: map[string]any{"given": given},
				Activity: activity.Entry{Summary: "Let " + svc + " read the shared variables " + strings.Join(given, ", ") + " in " + env.Name + ". It takes effect with its next deploy.",
					TargetKind: "service", TargetID: in.ServiceID.String()},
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

	// "In previews" (#1306, decision 0019 [R6], the owner's ruling of
	// 2026-12-04): a secret of a copy that is not production may be copied
	// into inside previews made from that copy. Turning it on widens who can
	// read the value, so it needs the role that reveals it; turning it off
	// is open to developers.
	reg.Register(actions.Definition{
		Name: "variable.in_previews", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID
				On bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			x, envName, err := getRow(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			m := x.Next
			if m == nil {
				m = x.Live
			}
			if in.On {
				if !c.Actor.Role.AtLeast(tenancy.RoleAdmin) {
					return actions.Result{}, actions.ErrForbidden
				}
				if m == nil || !m.Secret {
					return actions.Result{}, actions.Invalid(x.Name + " is not a secret. Plain values reach previews of pull requests from the repository itself, never from outside.")
				}
				// Hold the app still: a move of production waits for this.
				if _, err := tx.Exec(ctx, `select 1 from projects p join environments e on e.project_id = p.id join variables v on v.environment_id = e.id
					where v.id = $1 for share of p`, x.ID); err != nil {
					return actions.Result{}, err
				}
				var production bool
				if err := tx.QueryRow(ctx, `select exists (select 1 from variables v join environments e on e.id = v.environment_id join projects p on p.id = e.project_id
					where v.id = $1 and p.production_env_id = e.id)`, x.ID).Scan(&production); err != nil {
					return actions.Result{}, err
				}
				if production {
					return actions.Result{}, actions.Invalid("Production's secrets never reach a preview. Set " + x.Name + " on the copy previews are made from instead.")
				}
			}
			if _, err := tx.Exec(ctx, `update variables set in_previews = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, x.ID, in.On); err != nil {
				return actions.Result{}, err
			}
			words := "Let secret " + x.Name + " of " + where(ctx, tx, c.WorkspaceID, x.ServiceID, envName) + " into previews of pull requests from the repository itself."
			if !in.On {
				words = "Kept secret " + x.Name + " of " + where(ctx, tx, c.WorkspaceID, x.ServiceID, envName) + " out of previews."
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: words, TargetKind: "variable", TargetID: x.ID.String()},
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
	n := strings.ToUpper(strings.TrimSpace(name))
	if databaseOwned[n] {
		return actions.Invalid(name + " is the database's own, set by Stackstead. Change its password or settings on the database's page, so the database and the apps that use it change together.")
	}
	if why := mysqlRootWords(n); why != "" {
		return actions.Invalid(name + " is the database's own, set by Stackstead: " + why)
	}
	return nil
}

// mysqlRootWords says why a MariaDB or MySQL image's root setting is
// Stackstead's (#1463 item 3), or "" for any other name. The images read
// both MARIADB_ and MYSQL_ names.
func mysqlRootWords(n string) string {
	rest, ok := strings.CutPrefix(n, "MARIADB_")
	if !ok {
		rest, ok = strings.CutPrefix(n, "MYSQL_")
	}
	switch {
	case n == "MYSQL_CLIENT_CONFIG":
		return "Stackstead signs in to the database as root with it, for backups, restores and the apps' users. Changed, those would stop working."
	case !ok:
		return ""
	case strings.HasPrefix(rest, "ROOT_PASSWORD"), rest == "RANDOM_ROOT_PASSWORD",
		strings.HasPrefix(rest, "ALLOW_EMPTY") && strings.HasSuffix(rest, "PASSWORD"):
		return "it is root's password, which Stackstead signs in with for backups, restores and the apps' users. Each app has its own user and password, shown on the database's page."
	case rest == "ROOT_HOST":
		return "it keeps root to signing in from inside the database only. Changed, root could be reached from the network."
	}
	return ""
}

// sameReferences says whether two values refer to the same names.
func sameReferences(a, b string) bool {
	names := func(v string) map[string]bool {
		out := map[string]bool{}
		required, optional := References(v)
		for _, n := range append(required, optional...) {
			out[n] = true
		}
		return out
	}
	x, y := names(a), names(b)
	if len(x) != len(y) {
		return false
	}
	for n := range x {
		if !y[n] {
			return false
		}
	}
	return true
}

// keptWhy is why a value with a reference is kept as typed, or "" when it
// is filled in or has none.
func keptWhy(why string, expand bool, value string) string {
	required, optional := References(value)
	if expand || len(required)+len(optional) == 0 {
		return ""
	}
	if why == "" {
		return "asked"
	}
	return why
}

// worksOut says whether a value typed with no word on filling in (as the
// dashboard sends it) is filled in at deploy (#1197): see Fills. The names
// known are the ones the value can read where it is set, and the ones
// Stackstead sets there. A secret is filled in only when it was filled in
// before (an import's DATABASE_URL), and only while its references are
// still all known; otherwise it is kept as typed.
func worksOut(ctx context.Context, tx pgx.Tx, automatic AutomaticFunc, wsID, envID uuid.UUID, serviceID *uuid.UUID, limitedTo []uuid.UUID, name, value string, secret, was bool) (bool, error) {
	if !strings.Contains(value, "${") || (secret && !was) {
		return false, nil
	}
	have, err := readable(ctx, tx, wsID, envID, serviceID, limitedTo, name)
	if err != nil {
		return false, err
	}
	rows, err := tx.Query(ctx, `select id, name, kind, coalesce(settings->'database'->>'engine', ''), coalesce((settings->>'port')::int, 0), coalesce(settings->>'schedule', '') <> ''
		from services where workspace_id = $1 and environment_id = $2 and restore_of is null order by name`, wsID, envID)
	if err != nil {
		return false, err
	}
	var parts []Part
	at := -1
	for rows.Next() {
		var id uuid.UUID
		var x Part
		var kind string
		if err := rows.Scan(&id, &x.Name, &kind, &x.Engine, &x.Port, &x.Scheduled); err != nil {
			rows.Close()
			return false, err
		}
		x.Database = kind == "database"
		parts = append(parts, x)
		if serviceID != nil && id == *serviceID {
			at = len(parts) - 1
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	var self *Part
	if at >= 0 {
		self = &parts[at]
	}
	// A part's own value is held at deploy when it comes out empty, so for a
	// part the names are exactly those it gets: its port, its own STACKSTEAD_
	// names and the addresses of the databases linked to it.
	var linked map[string]bool
	if self != nil {
		if self.Database {
			return false, nil
		}
		// The values a deploy fills in for this part, exactly: a worker's
		// PUBLIC_URL is its app's (#1216), a mail name only with the switch on.
		if automatic != nil {
			auto, err := automatic(ctx, tx, wsID, *serviceID)
			if err != nil {
				return false, err
			}
			return Fills(value, secret, func(n string) bool {
				_, ok := auto[n]
				// A mail name is never counted for a part's own value: it
				// stops being set once the part has a mail variable of its own.
				return have[n] || (ok && !mailNames[n]) || n == "STACKSTEAD_VERSION"
			}), nil
		}
		if linked, err = linkedNames(ctx, tx, *serviceID); err != nil {
			return false, err
		}
	}
	return Fills(value, secret, func(n string) bool {
		switch {
		case have[n]:
			return true
		case self == nil:
			return StacksteadSets(n, parts)
		case n == "PORT":
			return self.Port > 0
		case n == "PUBLIC_URL":
			return self.Addressed()
		case isLinkName(n):
			return linked[n]
		case mailNames[n]:
			// Set only when the part sends with the workspace's mail, and
			// then only its framework's names: never counted for its own value.
			return false
		}
		return StacksteadSets(n, parts)
	}), nil
}

// linkedNames is the address names the databases linked to a part give it,
// as databases.Automatic names them: the first of each engine DATABASE_URL
// or REDIS_URL, the others with the database's name after.
func linkedNames(ctx context.Context, tx pgx.Tx, serviceID uuid.UUID) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `select d.name, coalesce(d.settings->'database'->>'engine', '') from database_links l join services d on d.id = l.database_id
		where l.service_id = $1 order by l.created_at, d.name`, serviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var name, engine string
		if err := rows.Scan(&name, &engine); err != nil {
			return nil, err
		}
		base := linkBase(engine)
		if base == "" {
			continue
		}
		if out[base] {
			out[base+"_"+strings.ToUpper(strings.ReplaceAll(name, "-", "_"))] = true
		} else {
			out[base] = true
		}
	}
	return out, rows.Err()
}

// linkBase is the address name a database engine fills in.
func linkBase(engine string) string {
	switch engine {
	case "postgres", "mariadb", "mysql": // as databases.baseVariable (#1650)
		return "DATABASE_URL"
	case "redis", "valkey": // Valkey speaks Redis's protocol (#864)
		return "REDIS_URL"
	}
	return ""
}

func isLinkName(n string) bool {
	return n == "DATABASE_URL" || n == "REDIS_URL" || strings.HasPrefix(n, "DATABASE_URL_") || strings.HasPrefix(n, "REDIS_URL_")
}

// readable is the names of the variables a value set at serviceID (nil for
// a shared one, limited to limitedTo) reads at deploy: for a part, its own
// and the shared ones that reach it; for a shared value, the shared ones that
// reach every part it reaches. A variable staged for removal is not read.
func readable(ctx context.Context, tx pgx.Tx, wsID, envID uuid.UUID, serviceID *uuid.UUID, limitedTo []uuid.UUID, self string) (map[string]bool, error) {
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
		// The value being set is not under itself: ${SELF} reads the layer below.
		if name == self && (owner == nil) == (serviceID == nil) {
			continue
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
		default:
			// A shared value for every part reads it on the parts it is
			// limited to, as an app's values from Add an app (review of #1224).
			out[name] = true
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
//
// A reference needs its name known, or a default that itself fills
// (${SITE_URL:-${PUBLIC_URL}} with PUBLIC_URL known): a name only in a
// default need not be (#1702). A default with no name in it (${HOME:-/root})
// does not count, so a script's own default stays as typed.
func Fills(value string, secret bool, known func(string) bool) bool {
	refers, ok := false, true
	var r Reader
	r.At = func(name, op, arg string) string {
		refers = true
		switch {
		case known(name):
			// The other value of :+ is used when the name is set.
			if op == ":+" || op == "+" {
				r.Read(arg)
			}
		case (op == ":-" || op == "-") && hasRef(arg):
			r.Read(arg)
		default:
			ok = false
		}
		return ""
	}
	r.Read(value)
	if !refers {
		return !secret && strings.Contains(value, "$${")
	}
	return ok
}

// hasRef says a default refers to a name.
func hasRef(arg string) bool {
	required, optional := References(arg)
	return len(required)+len(optional) > 0
}

// stacksteadNames are the names Stackstead fills in for a part: its address,
// its port, a linked database's address, and a mail service's settings.
var stacksteadNames = map[string]bool{
	"PUBLIC_URL": true, "PORT": true, "DATABASE_URL": true, "REDIS_URL": true,
	"STACKSTEAD_APP": true, "STACKSTEAD_PART": true, "STACKSTEAD_ENVIRONMENT": true, "STACKSTEAD_VERSION": true,
	PanelURL: true,
}

// mailNames are the names a mail service fills in for a part that sends
// with the workspace's mail.
var mailNames = map[string]bool{
	"MAIL_MAILER": true, "MAIL_HOST": true, "MAIL_PORT": true, "MAIL_USERNAME": true, "MAIL_PASSWORD": true,
	"MAIL_ENCRYPTION": true, "MAIL_SCHEME": true, "MAIL_FROM_ADDRESS": true, "MAIL_FROM_NAME": true,
	"SMTP_HOST": true, "SMTP_PORT": true, "SMTP_USER": true, "SMTP_PASS": true, "SMTP_PASSWORD": true, "SMTP_FROM": true,
	"EMAIL_FROM": true, "MAIL_FROM": true,
}

// Part is what StacksteadSets needs to know of a part of the environment.
type Part struct {
	Name      string
	Database  bool
	Engine    string // a database's: postgres, redis or valkey
	Port      int
	Scheduled bool // a part that runs on a schedule has no address
}

// Addressed says whether the part has an address of its own, as
// domains.Automatic gives one: an app part with a port that is not scheduled.
func (p Part) Addressed() bool { return !p.Database && p.Port > 0 && !p.Scheduled }

// StacksteadSets reports whether Stackstead fills in a name for a part of an
// environment whose parts are parts: the names above, an app part's own
// STACKSTEAD_ names, the address of a part with a port (STACKSTEAD_URL_<PART>),
// and DATABASE_URL_<NAME> or REDIS_URL_<NAME> of a database of that engine.
// A name for a part that is not there (a typo) is not one.
func StacksteadSets(name string, parts []Part) bool {
	if stacksteadNames[name] || mailNames[name] {
		return true
	}
	if rest, ok := strings.CutPrefix(name, "STACKSTEAD_URL_"); ok {
		return slices.ContainsFunc(parts, func(p Part) bool { return p.Addressed() && partSuffix(p.Name) == rest })
	}
	for _, base := range []string{"DATABASE_URL", "REDIS_URL"} {
		if rest, ok := strings.CutPrefix(name, base+"_"); ok {
			return slices.ContainsFunc(parts, func(p Part) bool { return p.Database && linkBase(p.Engine) == base && partSuffix(p.Name) == rest })
		}
	}
	return false
}

// PanelURL is the name of the panel's own address, the one people open the
// dashboard at, which Stackstead sets on every app part (#1689): a
// self-updating app's way back to the panel that runs it.
const PanelURL = "STACKSTEAD_PANEL_URL"

// AddressOf says whose address a name is when Stackstead sets it for part:
// PUBLIC_URL is part's own when part is one of addressed (the parts with an
// address of their own), else its app's; STACKSTEAD_URL_<PART> that of the
// part of addressed it names; STACKSTEAD_PANEL_URL the panel's. ok is false
// for any other name, for a STACKSTEAD_URL_ that names no part with an
// address (a worker with no port, a database, a typo), and for PUBLIC_URL
// when no part has an address (#1698): nothing sets those.
func AddressOf(name, part string, addressed []string) (whose string, ok bool) {
	switch name {
	case "PUBLIC_URL":
		if slices.Contains(addressed, part) {
			return part + "'s address", true
		}
		if len(addressed) == 0 {
			return "", false
		}
		return "its app's address", true
	case PanelURL:
		return "the panel's address", true
	}
	rest, found := strings.CutPrefix(name, "STACKSTEAD_URL_")
	if !found {
		return "", false
	}
	for _, p := range addressed {
		if partSuffix(p) == rest {
			return p + "'s address", true
		}
	}
	return "", false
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

// changedFrom applies to a value's parts now only what a form changed from
// the parts it showed: those it added, less those it took off. A part added
// since the form opened (a join) stays (#1244).
func changedFrom(now, shown, sent []uuid.UUID) []uuid.UUID {
	out := slices.Clone(now)
	for _, id := range sent {
		if !slices.Contains(shown, id) && !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	out = slices.DeleteFunc(out, func(id uuid.UUID) bool { return slices.Contains(shown, id) && !slices.Contains(sent, id) })
	slices.SortFunc(out, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return slices.Compact(out)
}

// sameParts says whether two lists name the same parts.
func sameParts(a, b []uuid.UUID) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	cmp := func(p, q uuid.UUID) int { return strings.Compare(p.String(), q.String()) }
	slices.SortFunc(x, cmp)
	slices.SortFunc(y, cmp)
	return slices.Equal(slices.Compact(x), slices.Compact(y))
}
