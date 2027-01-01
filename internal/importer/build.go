package importer

// Planning and building a move (design sections 5a, 6 and 6a): read the
// chosen Dokploy project's details, store what each item becomes, then make
// the Stackstead project, its environments and services, staged and not
// deployed. Domains are added at each service's switch, not here: before
// the switch the web services run on their temporary addresses.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// FetchDetails reads everything the mapping needs about a project.
func FetchDetails(ctx context.Context, cl *dokploy.Client, p dokploy.Project) (Details, error) {
	d := Details{Apps: map[string]dokploy.Application{}, Composes: map[string]dokploy.Compose{}, ComposeFiles: map[string]string{},
		DBs: map[string]DB{}, Schedules: map[string][]dokploy.Schedule{}}
	for _, e := range p.Environments {
		for _, r := range e.Applications {
			a, err := cl.Application(ctx, r.ID)
			if err != nil {
				return d, fmt.Errorf("reading the application %s: %w", r.Name, err)
			}
			d.Apps[r.ID] = a
			if d.Schedules[r.ID], err = cl.Schedules(ctx, r.ID, "application"); err != nil {
				return d, fmt.Errorf("reading the schedules of %s: %w", r.Name, err)
			}
		}
		for _, r := range e.Compose {
			c, err := cl.Compose(ctx, r.ID)
			if err != nil {
				return d, fmt.Errorf("reading the compose stack %s: %w", r.Name, err)
			}
			d.Composes[r.ID] = c
			if d.ComposeFiles[r.ID], err = cl.ComposeFile(ctx, r.ID); err != nil {
				return d, fmt.Errorf("reading the compose file of %s: %w", r.Name, err)
			}
			if d.Schedules[r.ID], err = cl.Schedules(ctx, r.ID, "compose"); err != nil {
				return d, fmt.Errorf("reading the schedules of %s: %w", r.Name, err)
			}
		}
		for engine, refs := range map[string][]dokploy.ServiceRef{"postgres": e.Postgres, "mysql": e.Mysql, "mariadb": e.Mariadb,
			"mongo": e.Mongo, "redis": e.Redis, "libsql": e.Libsql} {
			for _, r := range refs {
				db, err := cl.Database(ctx, engine, r.ID)
				if err != nil {
					return d, fmt.Errorf("reading the database %s: %w", r.Name, err)
				}
				if db.ID == "" {
					db.ID = r.ID
				}
				d.DBs[r.ID] = DB{Engine: engine, Database: db}
			}
		}
	}
	return d, nil
}

// storeReport replaces a move's items with the report's.
func storeReport(ctx context.Context, tx pgx.Tx, box *secrets.Box, moveID uuid.UUID, r Report) error {
	if _, err := tx.Exec(ctx, `delete from import_items where move_id = $1`, moveID); err != nil {
		return err
	}
	for _, it := range r.Items {
		// Stored without its secrets: the password sealed apart, variable
		// values, file contents and the Compose file not at all (the build
		// reads them from Dokploy again).
		safe := it.Becomes
		var sealed []byte
		if safe.Password != "" {
			var err error
			if sealed, err = box.Seal([]byte(safe.Password), itemAAD(moveID, it.Key)); err != nil {
				return err
			}
		}
		safe.Password, safe.ComposeFile = "", ""
		safe.Vars = nil
		safe.Files = nil
		b, err := json.Marshal(safe)
		if err != nil {
			return err
		}
		state := "planned"
		if it.Grade == Stays {
			state = "stays"
		}
		if _, err := tx.Exec(ctx, `insert into import_items (id, move_id, key, kind, name, dokploy_id, dokploy_server_id, grade, note, becomes, state, size_bytes, secrets_sealed)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)`, uuid.Must(uuid.NewV7()), moveID, it.Key, it.Kind, it.Name,
			it.DokployID, it.DokployServerID, string(it.Grade), it.Note, b, state, it.SizeBytes, sealed); err != nil {
			return err
		}
	}
	return nil
}

var notName = regexp.MustCompile(`[^a-z0-9]+`)

// stacksteadName turns a Dokploy name into a service or environment name:
// lowercase letters, digits and dashes, starting with a letter, at most max.
func stacksteadName(s string, max int) string {
	n := strings.Trim(notName.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if n == "" || n[0] < 'a' || n[0] > 'z' {
		n = "x-" + n
	}
	if len(n) > max {
		n = strings.TrimRight(n[:max], "-")
	}
	return n
}

// storedItem is an item as stored, with what it becomes.
type storedItem struct {
	ID              uuid.UUID
	Key, Kind, Name string
	DokployID       string
	DokployServerID string
	Grade           string
	Becomes         Becomes
	ServiceID       *uuid.UUID
	State           string
}

// itemAAD is the sealing context of an item's password.
func itemAAD(moveID uuid.UUID, key string) string {
	return "import-item:" + moveID.String() + ":" + key
}

// loadItems reads a move's items; with box, a database's password is
// opened into its Becomes.
func loadItems(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, box *secrets.Box, moveID uuid.UUID) ([]storedItem, error) {
	rows, err := q.Query(ctx, `select id, key, kind, name, dokploy_id, dokploy_server_id, grade, becomes, service_id, state, secrets_sealed
		from import_items where move_id = $1 order by key`, moveID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (storedItem, error) {
		var it storedItem
		var raw, sealed []byte
		if err := r.Scan(&it.ID, &it.Key, &it.Kind, &it.Name, &it.DokployID, &it.DokployServerID, &it.Grade, &raw, &it.ServiceID, &it.State, &sealed); err != nil {
			return it, err
		}
		if err := json.Unmarshal(raw, &it.Becomes); err != nil {
			return it, err
		}
		if box != nil && sealed != nil {
			pw, err := box.Open(sealed, itemAAD(moveID, it.Key))
			if err != nil {
				return it, err
			}
			it.Becomes.Password = string(pw)
		}
		return it, nil
	})
}

// itemEnvs maps each item to its Dokploy environment.
func itemEnvs(items []Item) map[string]string {
	m := map[string]string{}
	for _, it := range items {
		m[it.Key] = it.DokployEnvID
	}
	return m
}

// settingsOf builds an app's settings from what it becomes.
func settingsOf(b Becomes) services.Settings {
	st := services.Defaults()
	st.Port, st.Replicas, st.MemoryBytes, st.CPU = b.Port, max(b.Replicas, 1), b.MemoryBytes, b.CPU
	if b.Command != "" {
		st.Command = []string{"sh", "-c", b.Command}
	}
	for _, v := range b.Volumes {
		st.Volumes = append(st.Volumes, services.Volume{Name: stacksteadName(v.Name, 63), Path: v.MountPath})
	}
	if b.Alias != "" {
		st.Aliases = []string{b.Alias}
	}
	st.Schedule = b.Schedule
	return st
}

func plannedVars(b Becomes) []compose.PlannedVar {
	var out []compose.PlannedVar
	for _, v := range b.Vars {
		out = append(out, compose.PlannedVar{Name: v.Name, Value: v.Value, Secret: v.Secret})
	}
	for _, f := range b.Files {
		out = append(out, compose.PlannedVar{Name: "FILE_" + strings.ToUpper(strings.Trim(notName.ReplaceAllString(strings.ToLower(f.Path), "_"), "_")), Value: f.Content, AsFile: f.Path})
	}
	return out
}

// build makes the Stackstead project of a planned move, staged. targets
// chooses each Dokploy environment's server (the move's target otherwise).
func build(ctx context.Context, tx pgx.Tx, d Deps, c actions.Call, m Move, rep Report, targets map[string]uuid.UUID) (uuid.UUID, error) {
	name := strings.TrimSpace(*m.ProjectName)
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from projects where workspace_id = $1 and lower(name) = lower($2))`, c.WorkspaceID, name).Scan(&taken); err != nil {
		return uuid.Nil, err
	}
	if taken {
		return uuid.Nil, actions.Invalid("A project called " + name + " already exists. Choose another name for the moved project.")
	}
	projectID := uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, `insert into projects (id, workspace_id, name) values ($1, $2, $3)`, projectID, c.WorkspaceID, name); err != nil {
		return uuid.Nil, err
	}
	envs := map[string]projects.Environment{}
	for _, e := range rep.Environments {
		server := *m.TargetServerID
		if s, ok := targets[e.DokployEnvID]; ok && s != server {
			// The move's key line lets only the target server in.
			return uuid.Nil, actions.Invalid("Every environment moves to the move's server for now: its SSH line lets only that server copy.")
		}
		raw, _ := json.Marshal(map[string]any{"projectId": projectID, "name": stacksteadName(e.Name, 30), "serverId": server})
		ec := c
		ec.Input = raw
		res, err := projects.CreateEnvironment(ctx, tx, ec)
		if err != nil {
			return uuid.Nil, fmt.Errorf("making the environment %s: %w", e.Name, err)
		}
		id := res.Output.(map[string]any)["id"].(uuid.UUID)
		if e.Branch != "" {
			if _, err := tx.Exec(ctx, `update environments set git_branch = $2 where id = $1`, id, e.Branch); err != nil {
				return uuid.Nil, err
			}
		}
		env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, id)
		if err != nil {
			return uuid.Nil, err
		}
		envs[e.DokployEnvID] = env
		if e.Default {
			// The first copy made took the mark; Dokploy's default is production (#1306).
			if _, err := tx.Exec(ctx, `update projects set production_env_id = $2 where id = $1`, projectID, id); err != nil {
				return uuid.Nil, err
			}
		}
	}
	envOf := itemEnvs(rep.Items)
	made := map[string]uuid.UUID{} // Dokploy id, or a stack's id/part -> service
	varsOf := map[uuid.UUID][]compose.PlannedVar{}
	setService := func(key string, id uuid.UUID) error {
		_, err := tx.Exec(ctx, `update import_items set service_id = $3 where move_id = $1 and key = $2`, m.ID, key, id)
		return err
	}
	// Databases and apps first; scheduled services need their app's image.
	for _, pass := range []string{"database", "app", "compose", "scheduled"} {
		for _, it := range rep.Items {
			b := it.Becomes
			if b.Kind != pass || it.Grade == Stays {
				continue
			}
			env, ok := envs[envOf[it.Key]]
			if !ok {
				continue
			}
			var id uuid.UUID
			var err error
			switch pass {
			case "database":
				ext := []string(nil)
				if len(b.Extensions) > 0 {
					ext = []string{"pgvector"}
				}
				id, err = databases.CreateWith(ctx, tx, d.Box, c.WorkspaceID, env, stacksteadName(b.Name, 40),
					databases.Settings{Engine: b.Engine, Version: b.Version, Extensions: ext, User: b.User, DBName: b.DBName}, b.Password)
				if err == nil && b.Alias != "" {
					_, err = tx.Exec(ctx, `update services set settings = jsonb_set(settings, '{aliases}', $2) where id = $1`, id, mustJSON([]string{b.Alias}))
				}
			case "app", "scheduled":
				ps := compose.PlannedService{Name: stacksteadName(b.Name, 40), Image: b.Image, Tag: b.Tag, Settings: settingsOf(b), Vars: plannedVars(b)}
				if pass == "scheduled" {
					parent, ok := made[b.Of+"/"+b.Part]
					if !ok {
						parent, ok = made[b.Of]
					}
					if !ok {
						continue
					}
					// It runs with its app's variables and files (#2298).
					ps.Vars = varsOf[parent]
					var image, tag string
					var raw []byte
					if err := tx.QueryRow(ctx, `select image, tag, settings from services where id = $1`, parent).Scan(&image, &tag, &raw); err != nil {
						return uuid.Nil, err
					}
					var pst services.Settings
					_ = json.Unmarshal(raw, &pst)
					ps.Image, ps.Tag = image, tag
					ps.Settings.Volumes = pst.Volumes
					ps.Settings.Aliases = nil
				}
				if ps.Tag == "" {
					ps.Tag = "latest"
				}
				id, err = compose.CreateApp(ctx, tx, d.Box, c.WorkspaceID, env.ID, ps)
				varsOf[id] = ps.Vars
			case "compose":
				var plan compose.ImportPlan
				plan, err = compose.PlanWith(ctx, []byte(b.ComposeFile), nil, compose.Options{
					BuiltImages: builtImages(b.Alias, b.ComposeFile), BindToVolume: true, StripDokploy: true,
					// The parts are made as <stack>-<part>: the addresses Stackstead sets are named so (#1698).
					Rename: func(n string) string { return stacksteadName(b.Name+"-"+n, 40) }})
				for _, ps := range plan.Services {
					if err != nil {
						break
					}
					part := ps.Name
					ps.Name = stacksteadName(b.Name+"-"+ps.Name, 40)
					id, err = compose.CreateApp(ctx, tx, d.Box, c.WorkspaceID, env.ID, ps)
					made[it.DokployID+"/"+part], varsOf[id] = id, ps.Vars
				}
			}
			if err != nil {
				return uuid.Nil, fmt.Errorf("making %s: %w", it.Name, err)
			}
			made[it.DokployID] = id
			if err := setService(it.Key, id); err != nil {
				return uuid.Nil, err
			}
		}
	}
	if _, err := tx.Exec(ctx, `update import_moves set project_id = $2 where id = $1`, m.ID, projectID); err != nil {
		return uuid.Nil, err
	}
	return projectID, nil
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}
