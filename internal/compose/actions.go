// Compose actions: import a file into an environment (everything staged, so
// nothing runs before the first deploy), and import it again after it
// changed (only the differences are staged).
package compose

import (
	"context"
	"encoding/json"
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
	// Its name and extra names (an imported service keeps its old one) must
	// not be another service's in the environment (#374).
	if err := services.NamesFree(ctx, tx, envID, uuid.Nil, append([]string{name}, ps.Settings.Aliases...)); err != nil {
		return uuid.Nil, err
	}
	id := uuid.Must(uuid.NewV7())
	b, _ := json.Marshal(ps.Settings)
	if _, err := tx.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'app', $4, $5, $6, $7)`,
		id, wsID, envID, name, ps.Image, ps.Tag, b); err != nil {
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
					managed[d.Name] = databases.Settings{Engine: d.Engine, Version: d.Version}
				}
			}
			if len(managed) > 0 && !c.Actor.Role.AtLeast(tenancy.RoleAdmin) {
				return actions.Result{}, actions.ErrForbidden // managed databases are an admin's choice
			}
			ids := map[string]uuid.UUID{}
			var created []string
			for _, ps := range p.Services {
				var id uuid.UUID
				if ds, ok := managed[ps.Name]; ok {
					id, err = databases.Create(ctx, tx, box, c.WorkspaceID, env, ps.Name, ds)
					created = append(created, ps.Name+" (managed "+ds.Engine+")")
				} else {
					id, err = CreateApp(ctx, tx, box, c.WorkspaceID, env.ID, ps)
					created = append(created, ps.Name)
				}
				if err != nil {
					return actions.Result{}, err
				}
				ids[ps.Name] = id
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
			made, err := makeSecrets(ctx, tx, box, c.WorkspaceID, env.ID, p.Secrets)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"created": created, "made": made, "report": p.Report},
				Activity: activity.Entry{Summary: "Imported a Compose file into " + env.Name + ": " + strings.Join(created, ", ") + ". Nothing runs until the first deploy.",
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
			added, changed := 0, 0
			var notes []string
			for _, ps := range p.Services {
				s, ok := byName[ps.Name]
				if !ok {
					if _, err := CreateApp(ctx, tx, box, c.WorkspaceID, env.ID, ps); err != nil {
						return actions.Result{}, err
					}
					added++
					continue
				}
				delete(byName, ps.Name)
				if s.Kind != services.KindApp {
					continue // a managed database keeps its own settings
				}
				nb, _ := json.Marshal(ps.Settings)
				ob, _ := json.Marshal(s.Settings)
				if s.Image != ps.Image || s.Tag != ps.Tag || string(nb) != string(ob) {
					if _, err := tx.Exec(ctx, `update services set image = $3, tag = $4, settings = $5 where workspace_id = $1 and id = $2`,
						c.WorkspaceID, s.ID, ps.Image, ps.Tag, nb); err != nil {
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
					if have[i].Secret || have[i].Value != v.Value {
						notes = append(notes, s.Name+": "+v.Name+" differs in the file; change it in Variables if the file is right.")
					}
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
			return actions.Result{
				Output: map[string]any{"added": added, "changed": changed, "made": made, "notes": notes, "report": p.Report},
				Activity: activity.Entry{Summary: "Imported the Compose file into " + env.Name + " again: " + itoa(added) + " added, " + itoa(changed) + " changed, staged for the next deploy",
					TargetKind: "environment", TargetID: env.ID.String()},
			}, nil
		},
	})
}

func itoa(n int) string { return strconv.Itoa(n) }
