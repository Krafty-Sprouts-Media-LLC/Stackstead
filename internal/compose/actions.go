// Compose actions: import a file into an environment (everything staged, so
// nothing runs before the first deploy), and import it again after it
// changed (only the differences are staged).
package compose

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type input struct {
	EnvironmentID uuid.UUID
	File          string
	Files         map[string]string
	Choices       map[string]string // service name -> "managed" for a managed database
}

func (in input) plan(ctx context.Context) (ImportPlan, error) {
	files := map[string][]byte{}
	for k, v := range in.Files {
		files[k] = []byte(v)
	}
	p, err := Plan(ctx, []byte(in.File), files)
	if err != nil {
		return p, actions.Invalid(err.Error())
	}
	return p, nil
}

// CreateApp adds an imported app (staged) with its variables.
func CreateApp(ctx context.Context, tx pgx.Tx, box *secrets.Box, wsID, envID uuid.UUID, ps PlannedService) (uuid.UUID, error) {
	name, err := services.CheckName(ps.Name)
	if err != nil {
		return uuid.Nil, err
	}
	// The same checks service.create makes: the plan only warned (#108).
	image, settings, err := checkPlanned(ps, services.Settings{})
	if err != nil {
		return uuid.Nil, err
	}
	// Its name and extra names (an imported service keeps its old one) must
	// not be another service's in the environment (#374).
	if err := services.NamesFree(ctx, tx, envID, uuid.Nil, append([]string{name}, ps.Settings.Aliases...)); err != nil {
		return uuid.Nil, err
	}
	id := uuid.Must(uuid.NewV7())
	b, _ := json.Marshal(settings)
	if _, err := tx.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'app', $4, $5, $6, $7)`,
		id, wsID, envID, name, image, ps.Tag, b); err != nil {
		if strings.Contains(err.Error(), "services_name") {
			return uuid.Nil, actions.Invalid("This environment already has a service called " + name + ". Import into an empty environment, or use Import again.")
		}
		return uuid.Nil, err
	}
	for _, v := range ps.Vars {
		if err := variables.Insert(ctx, tx, box, wsID, envID, &id, v.Name, v.Value, variables.Meta{Secret: v.Secret, AsFile: v.AsFile, Version: 1, Expand: v.Expand}); err != nil {
			return uuid.Nil, err
		}
	}
	return id, nil
}

// makeSecrets makes the secrets the file asks for at environment level, so
// every part that reads the name gets it. A name the environment already has
// is left alone: a value is never overwritten by an import (#746).
func makeSecrets(ctx context.Context, tx pgx.Tx, box *secrets.Box, wsID, envID uuid.UUID, want []PlannedSecret) ([]string, error) {
	have, err := variables.Copyable(ctx, tx, box, wsID, envID)
	if err != nil {
		return nil, err
	}
	var made []string
	for _, s := range want {
		if slices.ContainsFunc(have, func(h variables.CopyVar) bool { return h.Name == s.Name && h.ServiceID == nil }) {
			continue
		}
		v, err := MakeSecret(s.Kind)
		if err != nil {
			return nil, err
		}
		if err := variables.Insert(ctx, tx, box, wsID, envID, nil, s.Name, v, variables.Meta{Secret: true, Version: 1}); err != nil {
			return nil, err
		}
		made = append(made, s.Name)
	}
	return made, nil
}

// makeGroups makes the deploy groups the file names, in the environment, and
// returns their ids by name. A group the environment already has, under this
// name or renamed since its file was imported (#1337), is used as it is: an import never changes a group's release step over a value it has (#747).
func makeGroups(ctx context.Context, tx pgx.Tx, wsID, envID uuid.UUID, want []PlannedGroup) (map[string]uuid.UUID, error) {
	ids := map[string]uuid.UUID{}
	for _, g := range want {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `select id from deploy_groups where workspace_id = $1 and environment_id = $2 and (lower(name) = lower($3) or lower(compose_name) = lower($3))
			order by (lower(name) = lower($3)) desc, id limit 1`, wsID, envID, g.Name).Scan(&id)
		if err == nil {
			ids[g.Name] = id
			continue
		}
		if !errors.Is(err, pgx.ErrNoRows) {
			return nil, err
		}
		id = uuid.Must(uuid.NewV7())
		var cmd any
		if len(g.ReleaseCommand) > 0 {
			cmd = g.ReleaseCommand
		}
		if _, err := tx.Exec(ctx, `insert into deploy_groups (id, workspace_id, environment_id, name, image_repo, release_command) values ($1, $2, $3, $4, '', $5)`,
			id, wsID, envID, g.Name, cmd); err != nil {
			return nil, err
		}
		ids[g.Name] = id
	}
	return ids, nil
}

// RegisterActions adds compose.import and compose.reimport to reg.
func RegisterActions(reg *actions.Registry, box *secrets.Box) {
	reg.Register(actions.Definition{
		Name: "compose.import", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in input
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			p, err := in.plan(ctx)
			if err != nil {
				return actions.Result{}, err
			}
			managed := map[string]databases.Settings{}
			for _, d := range p.Databases {
				if in.Choices[d.Name] == "managed" {
					s := databases.Settings{Engine: d.Engine, Version: d.Version}
					// The file's own Redis memory and saving are kept (#1987).
					if databases.RedisLike(d.Engine) {
						for _, ps := range p.Services {
							if ps.Name == d.Name {
								s.Redis = databases.RedisFromCommand(ps.Settings.Command)
							}
						}
					}
					managed[d.Name] = s
				}
			}
			if len(managed) > 0 && !c.Actor.Role.AtLeast(tenancy.RoleAdmin) {
				return actions.Result{}, actions.ErrForbidden // managed databases are an admin's choice
			}
			// A database kept as a plain part is not healthy before the parts
			// start: what waited for it waits for it again (#881 review).
			for i := range p.Services {
				ps := &p.Services[i]
				for _, n := range ps.WaitsForDatabases {
					if _, ok := managed[n]; !ok && !slices.Contains(ps.Settings.WaitFor, n) {
						ps.Settings.WaitFor = append(ps.Settings.WaitFor, n)
					}
				}
			}
			// A MariaDB or MySQL Stackstead runs: each app's own variables
			// that name it go (the link fills them), and the database they
			// named is the one the app is given if the import finds data.
			mysqlApps := map[string]map[string]string{} // database -> app -> its database
			wpNames := map[string]map[string]bool{}     // database -> app -> it named it with WORDPRESS_DB_* (#1618)
			lvNames := map[string]map[string]bool{}     // database -> app -> it named it with Laravel's DB_* (#1621)
			for _, d := range p.Databases {
				if _, ok := managed[d.Name]; !ok || !proto.MySQLLike(d.Engine) {
					continue
				}
				mysqlApps[d.Name] = map[string]string{}
				wpNames[d.Name] = map[string]bool{}
				lvNames[d.Name] = map[string]bool{}
				for i := range p.Services {
					ps := &p.Services[i]
					if _, isDB := managed[ps.Name]; isDB {
						continue
					}
					vars := map[string]string{}
					for _, v := range ps.Vars {
						vars[v.Name] = v.Value
					}
					drop, named := databases.MySQLAppVars(vars, d.Name)
					if len(drop) == 0 && !slices.Contains(ps.DependsOn, d.Name) {
						continue
					}
					ps.Vars = slices.DeleteFunc(ps.Vars, func(v PlannedVar) bool { return slices.Contains(drop, v.Name) })
					mysqlApps[d.Name][ps.Name] = cmp.Or(named, d.Database)
					wpNames[d.Name][ps.Name] = databases.NamesWordPress(drop)
					lvNames[d.Name][ps.Name] = databases.NamesLaravel(drop)
				}
			}
			// A ClickHouse Stackstead runs (#715): the same, without a look for
			// data an earlier run left (it starts empty).
			chApps := map[string]map[string]string{} // database -> app -> its database
			for _, d := range p.Databases {
				if _, ok := managed[d.Name]; !ok || d.Engine != proto.EngineClickHouse {
					continue
				}
				chApps[d.Name] = map[string]string{}
				for i := range p.Services {
					ps := &p.Services[i]
					if _, isDB := managed[ps.Name]; isDB {
						continue
					}
					vars := map[string]string{}
					for _, v := range ps.Vars {
						vars[v.Name] = v.Value
					}
					drop, named := databases.ClickHouseAppVars(vars, d.Name)
					if len(drop) == 0 && !slices.Contains(ps.DependsOn, d.Name) {
						continue
					}
					ps.Vars = slices.DeleteFunc(ps.Vars, func(v PlannedVar) bool { return slices.Contains(drop, v.Name) })
					chApps[d.Name][ps.Name] = named
				}
			}
			groups, err := makeGroups(ctx, tx, c.WorkspaceID, env.ID, p.Groups)
			if err != nil {
				return actions.Result{}, err
			}
			ids := map[string]uuid.UUID{}
			var created []string
			var joins []joined
			for _, ps := range p.Services {
				var id uuid.UUID
				if ds, ok := managed[ps.Name]; ok {
					id, err = databases.Create(ctx, tx, box, c.WorkspaceID, env, ps.Name, ds)
					created = append(created, ps.Name+" (managed "+ds.Engine+")")
				} else {
					id, err = CreateApp(ctx, tx, box, c.WorkspaceID, env.ID, ps)
					created = append(created, ps.Name)
					if err == nil && ps.Group != "" {
						_, err = tx.Exec(ctx, `update services set group_id = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, id, groups[ps.Group])
						if err == nil {
							joins = append(joins, joined{name: ps.Name, id: id, to: groups[ps.Group]})
						}
					}
				}
				if err != nil {
					return actions.Result{}, err
				}
				ids[ps.Name] = id
			}
			reads, could, couldIDs, note, err := joinAll(ctx, tx, c.WorkspaceID, env.ID, joins)
			if err != nil {
				return actions.Result{}, err
			}
			// Apps that depended on a database that is now managed get its address.
			for _, ps := range p.Services {
				for _, dep := range ps.DependsOn {
					if _, ok := managed[dep]; !ok {
						continue
					}
					if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2) on conflict do nothing`, ids[dep], ids[ps.Name]); err != nil {
						return actions.Result{}, err
					}
				}
			}
			for _, d := range p.Databases {
				apps, ok := mysqlApps[d.Name]
				if !ok {
					continue
				}
				byID := map[uuid.UUID]string{}
				for app, dbName := range apps {
					if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2) on conflict do nothing`, ids[d.Name], ids[app]); err != nil {
						return actions.Result{}, err
					}
					if wpNames[d.Name][app] {
						if err := databases.MarkWordPressNames(ctx, tx, ids[d.Name], ids[app]); err != nil {
							return actions.Result{}, err
						}
					}
					if lvNames[d.Name][app] {
						if err := databases.MarkLaravelNames(ctx, tx, ids[d.Name], ids[app]); err != nil {
							return actions.Result{}, err
						}
					}
					byID[ids[app]] = dbName
				}
				// Parts that name the same database are one program: they share it (#2010).
				if err := databases.ShareNamed(ctx, tx, ids[d.Name], byID); err != nil {
					return actions.Result{}, err
				}
				src := databases.ImportSource{Engine: d.Engine, Line: d.Version, Moving: d.Moving, DataVolume: d.DataVolume, Project: p.Project, Database: d.Database}
				if err := databases.QueueImport(ctx, tx, c.WorkspaceID, ids[d.Name], src, byID, c.Actor.Label); err != nil {
					return actions.Result{}, err
				}
				note += " " + d.Name + " and its apps wait until Stackstead has looked on the server for data an earlier run of the stack left."
			}
			for db, apps := range chApps {
				byID := map[uuid.UUID]string{}
				for app, dbName := range apps {
					if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2) on conflict do nothing`, ids[db], ids[app]); err != nil {
						return actions.Result{}, err
					}
					if dbName != "" {
						byID[ids[app]] = dbName
					}
				}
				if err := databases.ShareNamed(ctx, tx, ids[db], byID); err != nil {
					return actions.Result{}, err
				}
			}
			made, err := makeSecrets(ctx, tx, box, c.WorkspaceID, env.ID, p.Secrets)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"created": created, "made": made, "report": p.Report, "reads": reads, "could": could, "ids": couldIDs},
				Activity: activity.Entry{Summary: "Imported a Compose file into " + env.Name + ": " + strings.Join(created, ", ") + "." + note + " Nothing runs until the first deploy.",
					TargetKind: "environment", TargetID: env.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "compose.reimport", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in input
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			p, err := in.plan(ctx)
			if err != nil {
				return actions.Result{}, err
			}
			current, err := services.InEnvironment(ctx, tx, c.WorkspaceID, env.ID)
			if err != nil {
				return actions.Result{}, err
			}
			byName := map[string]services.Service{}
			for _, s := range current {
				byName[s.Name] = s
			}
			// A database that is, or is made, a plain part is not healthy
			// before the parts start: what waits for it keeps waiting (#881,
			// Opus review). Only a managed one is.
			for i := range p.Services {
				ps := &p.Services[i]
				for _, n := range ps.WaitsForDatabases {
					if d, ok := byName[n]; ok && d.Kind != services.KindApp {
						continue
					}
					if !slices.Contains(ps.Settings.WaitFor, n) {
						ps.Settings.WaitFor = append(ps.Settings.WaitFor, n)
					}
				}
			}
			groups, err := makeGroups(ctx, tx, c.WorkspaceID, env.ID, p.Groups)
			if err != nil {
				return actions.Result{}, err
			}
			added, changed := 0, 0
			var notes []string
			var joins []joined
			unused, err := variables.UnusedShared(ctx, tx, box, c.WorkspaceID, env.ID)
			if err != nil {
				return actions.Result{}, err
			}
			empty, emptyNames := []uuid.UUID{}, []string{}
			for _, ps := range p.Services {
				s, ok := byName[ps.Name]
				if !ok {
					id, err := CreateApp(ctx, tx, box, c.WorkspaceID, env.ID, ps)
					if err != nil {
						return actions.Result{}, err
					}
					if ps.Group != "" {
						if _, err := tx.Exec(ctx, `update services set group_id = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, id, groups[ps.Group]); err != nil {
							return actions.Result{}, err
						}
						joins = append(joins, joined{name: ps.Name, id: id, to: groups[ps.Group]})
					}
					added++
					continue
				}
				delete(byName, ps.Name)
				if s.Kind != services.KindApp {
					continue // a managed database keeps its own settings
				}
				if ps.Group != "" && (s.GroupID == nil || *s.GroupID != groups[ps.Group]) {
					if _, err := tx.Exec(ctx, `update services set group_id = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, groups[ps.Group]); err != nil {
						return actions.Result{}, err
					}
					joins = append(joins, joined{name: ps.Name, id: s.ID, from: s.GroupID, to: groups[ps.Group]})
					changed++
				}
				// Only what the file says changes; a port or health check set
				// in Stackstead stays (#127). The result is checked like a
				// new app's (#108).
				image, merged, err := checkPlanned(PlannedService{Name: ps.Name, Image: ps.Image, Settings: mergeSettings(s.Settings, ps.Settings)}, s.Settings)
				if err != nil {
					return actions.Result{}, err
				}
				if s.Image != image || s.Tag != ps.Tag || !sameSettings(s.Settings, merged) {
					nb, _ := json.Marshal(merged)
					if _, err := tx.Exec(ctx, `update services set image = $3, tag = $4, settings = $5 where workspace_id = $1 and id = $2`,
						c.WorkspaceID, s.ID, image, ps.Tag, nb); err != nil {
						return actions.Result{}, err
					}
					changed++
				}
				have, err := variables.Copyable(ctx, tx, box, c.WorkspaceID, env.ID)
				if err != nil {
					return actions.Result{}, err
				}
				for _, v := range ps.Vars {
					i := slices.IndexFunc(have, func(h variables.CopyVar) bool { return h.Name == v.Name && h.ServiceID != nil && *h.ServiceID == s.ID })
					if i < 0 {
						if err := variables.Insert(ctx, tx, box, c.WorkspaceID, env.ID, &s.ID, v.Name, v.Value, variables.Meta{Secret: v.Secret, AsFile: v.AsFile, Version: 1, Expand: v.Expand}); err != nil {
							return actions.Result{}, err
						}
						continue
					}
					// A secret's value is not in have: compare the sealed value
					// itself, so an unchanged one says nothing (#128).
					stored, same := have[i].Value, have[i].Value == v.Value
					if have[i].Secret {
						cur, ok, err := variables.NextValueOf(ctx, tx, box, c.WorkspaceID, s.ID, v.Name)
						if err != nil {
							return actions.Result{}, err
						}
						stored, same = cur, ok && cur == v.Value
					}
					if same {
						continue
					}
					// Saved empty by an import before 2.0.9, where the file means
					// "the value set for every part, if any": offered, never
					// done by itself, since an empty value may be meant (#2479).
					if at := slices.IndexFunc(unused, func(u variables.Unused) bool { return u.ServiceID == s.ID && u.Name == v.Name }); at >= 0 && v.Expand && variables.Follows(v.Name, v.Value) {
						empty = append(empty, unused[at].ID)
						if !slices.Contains(emptyNames, v.Name) {
							emptyNames = append(emptyNames, v.Name)
						}
						continue
					}
					// An import before 1.14.1 stored $ signs as the file
					// typed them; the same text in today's form is not a
					// difference, and a database made with the old value
					// still expects it (#1832).
					if old, _, ok := variables.ComposeToDeploy(stored); ok && old == v.Value {
						notes = append(notes, s.Name+": "+v.Name+" was stored by an import before 1.14.1 with its $ signs as the file typed them, so the app gets them as typed, not as Compose reads them. It was kept. If it is a database password, leave it: the database expects it as stored. Otherwise change it in Variables.")
						continue
					}
					notes = append(notes, s.Name+": "+v.Name+" differs in the file; change it in Variables if the file is right.")
				}
			}
			for name := range byName {
				notes = append(notes, name+" is not in the file any more; it was kept. Delete it yourself if it should go.")
			}
			slices.Sort(notes)
			made, err := makeSecrets(ctx, tx, box, c.WorkspaceID, env.ID, p.Secrets)
			if err != nil {
				return actions.Result{}, err
			}
			reads, could, couldIDs, note, err := joinAll(ctx, tx, c.WorkspaceID, env.ID, joins)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"added": added, "changed": changed, "made": made, "notes": notes, "report": p.Report, "reads": reads, "could": could, "ids": couldIDs, "unused": empty, "unusedNames": emptyNames},
				Activity: activity.Entry{Summary: "Imported the Compose file into " + env.Name + " again: " + itoa(added) + " added, " + itoa(changed) + " changed, staged for the next deploy." + note,
					TargetKind: "environment", TargetID: env.ID.String()},
			}, nil
		},
	})
}

func itoa(n int) string { return strconv.Itoa(n) }

// joined is a part an import put in a deploy group, and the group it was in.
type joined struct {
	name string
	id   uuid.UUID
	from *uuid.UUID
	to   uuid.UUID
}

// joinAll gives each part an import put in an app's deploy group the app's
// values, as Add a part does (#1244). It returns, by part, what each now
// reads and what else it could read if a person lets it (with the part's
// id, to let it), and a note for Activity.
func joinAll(ctx context.Context, tx pgx.Tx, wsID, envID uuid.UUID, joins []joined) (reads, could map[string][]string, ids map[string]uuid.UUID, note string, err error) {
	reads, could, ids = map[string][]string{}, map[string][]string{}, map[string]uuid.UUID{}
	for _, j := range joins {
		to := j.to
		r, c, d, _, err := variables.MoveGroup(ctx, tx, wsID, envID, j.id, j.from, &to)
		if err != nil {
			return nil, nil, nil, "", err
		}
		if len(r) > 0 {
			reads[j.name] = r
			note += " " + j.name + " now reads the app's shared variables " + strings.Join(r, ", ") + "."
		}
		if len(d) > 0 {
			note += " " + j.name + " no longer reads " + strings.Join(d, ", ") + "."
		}
		if len(c) > 0 {
			could[j.name] = c
			ids[j.name] = j.id
			note += " " + j.name + " could also read " + strings.Join(c, ", ") + ", limited to other parts by hand; it does not unless someone lets it."
		}
	}
	return reads, could, ids, note, nil
}
