// Service actions: create, rename and delete apps; deploy groups and their
// release step; required variables.
package services

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// serviceName: names become network names (other services reach a service by
// its name) and parts of addresses.
var serviceName = regexp.MustCompile(`^[a-z]([a-z0-9-]{0,38}[a-z0-9])?$`)

// CheckName lowercases a name and refuses names that cannot be network
// names, and names starting with ss-, which Stackstead uses for its own
// copies (issue #85).
func CheckName(s string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(s))
	switch {
	case name == "":
		return "", actions.Invalid("Give the service a name, for example web or booking-api.")
	case strings.HasPrefix(strings.ToLower(name), "ss-"):
		return "", actions.Invalid("Service names cannot start with ss-: Stackstead uses those for its own copies.")
	case !serviceName.MatchString(name):
		return "", actions.Invalid("Use lowercase letters, digits and dashes for the service name (for example booking-api), starting with a letter, at most 40 characters.")
	}
	return name, nil
}

// CheckImage trims an image name and refuses one that cannot be pulled, with
// the same message service.create gives. Imports use it too (#108).
func CheckImage(s string) (string, error) { return checkImage(s) }

func checkImage(s string) (string, error) {
	img := strings.TrimSpace(s)
	if img == "" || strings.ContainsAny(img, " \t\n") || strings.Contains(img, "@") && !strings.Contains(img, "@sha256:") {
		return "", actions.Invalid("Give the image without spaces, for example ghcr.io/your-org/app or nginx.")
	}
	return img, nil
}

func nameFree(ctx context.Context, tx pgx.Tx, envID uuid.UUID, name string, except uuid.UUID) error {
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from services where environment_id = $1 and lower(name) = lower($2) and id <> $3)`, envID, name, except).Scan(&taken); err != nil {
		return err
	}
	if taken {
		return actions.Invalid("This environment already has a service called " + strings.ToLower(name) + ". Choose another name.")
	}
	return NamesFree(ctx, tx, envID, except, append([]string{name}, aliasesOf(ctx, tx, except)...))
}

// aliasesOf is a service's extra network names, staged and live.
func aliasesOf(ctx context.Context, q db.Querier, id uuid.UUID) []string {
	if id == uuid.Nil {
		return nil
	}
	var names []string
	_ = q.QueryRow(ctx, `select coalesce(array_agg(distinct a), '{}') from services s,
		jsonb_array_elements_text(coalesce(s.settings->'aliases', '[]') || coalesce(s.live_settings->'aliases', '[]')) a where s.id = $1`, id).Scan(&names)
	return names
}

// NamesFree refuses names a service would answer to on its environment's
// network (its name and its extra names) when another service there already
// answers to one of them, by its name or an extra name, staged or live:
// Docker would then send that name's requests to both, by turns (#374).
func NamesFree(ctx context.Context, q db.Querier, envID, except uuid.UUID, names []string) error {
	lower := make([]string, 0, len(names))
	for _, n := range names {
		if n = strings.ToLower(strings.TrimSpace(n)); n != "" {
			lower = append(lower, n)
		}
	}
	if len(lower) == 0 {
		return nil
	}
	var other, clash string
	err := q.QueryRow(ctx, `select s.name, n from services s, lateral (
			select lower(s.name) as n
			union select lower(a) from jsonb_array_elements_text(coalesce(s.settings->'aliases', '[]') || coalesce(s.live_settings->'aliases', '[]')) a
		) names
		where s.environment_id = $1 and s.id <> $2 and n = any($3) limit 1`, envID, except, lower).Scan(&other, &clash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return actions.Invalid(other + " already answers to " + clash + " in this environment. Two services with one name would share its requests by turns; choose another name.")
}

func saveSettings(ctx context.Context, tx pgx.Tx, wsID, id uuid.UUID, s Settings) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update services set settings = $3 where workspace_id = $1 and id = $2`, wsID, id, b)
	return err
}

// errDatabase: databases change only through their own actions, which need
// an admin (issue #99).
var errDatabase = actions.Invalid("This is a database: change it from its database page (an admin's action), not as an app.")

// RegisterActions adds the service and deploy group actions to reg.
func RegisterActions(reg *actions.Registry) {
	// service.book_full: the part counts at its whole memory limit on its
	// server (#2034), at once: it changes only what Stackstead counts, not
	// what runs, so it needs no deploy.
	reg.Register(actions.Definition{
		Name: "service.book_full", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID `json:"serviceId"`
				On        bool      `json:"on"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update services set book_full = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, in.On); err != nil {
				return actions.Result{}, err
			}
			summary := s.Name + " now counts at its whole memory limit on its server, whatever it uses."
			if !in.On {
				summary = s.Name + " counts what it really uses at its busiest on its server again, not its whole memory limit."
			}
			return actions.Result{Output: map[string]any{"on": in.On},
				Activity: activity.Entry{Summary: summary, TargetKind: "service", TargetID: s.ID.String()}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "service.create", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				Kind          string
				Name          string
				Image         string
				Tag           string
				Settings      json.RawMessage
				// GroupID puts the part in a deploy group: Add a part sends
				// its app's, so the part is one of the app's parts (#1244).
				GroupID *uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			if in.Kind != "" && in.Kind != KindApp {
				return actions.Result{}, actions.Invalid("Create databases from Databases, New database.")
			}
			name, err := CheckName(in.Name)
			if err != nil {
				return actions.Result{}, err
			}
			image, err := checkImage(in.Image)
			if err != nil {
				return actions.Result{}, err
			}
			tag := strings.TrimSpace(in.Tag)
			if tag == "" {
				tag = "latest"
			}
			settings, err := ParseSettings(in.Settings)
			if err != nil {
				return actions.Result{}, err
			}
			if err := nameFree(ctx, tx, env.ID, name, uuid.Nil); err != nil {
				return actions.Result{}, err
			}
			if err := NamesFree(ctx, tx, env.ID, uuid.Nil, settings.Aliases); err != nil {
				return actions.Result{}, err
			}
			groupNote := ""
			if in.GroupID != nil {
				g, err := GetGroup(ctx, tx, c.Actor, c.WorkspaceID, *in.GroupID)
				if err != nil {
					return actions.Result{}, err
				}
				if g.EnvironmentID != env.ID {
					return actions.Result{}, actions.Invalid("A service can only join a deploy group in its own environment.")
				}
				groupNote = " It deploys with group " + g.Name + "."
			}
			id := uuid.Must(uuid.NewV7())
			b, _ := json.Marshal(settings)
			if _, err := tx.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, group_id) values ($1, $2, $3, 'app', $4, $5, $6, $7, $8)`,
				id, c.WorkspaceID, env.ID, name, image, tag, b, in.GroupID); err != nil {
				return actions.Result{}, err
			}
			reads, could := []string{}, []string{}
			if in.GroupID != nil {
				if reads, could, err = variables.JoinGroup(ctx, tx, c.WorkspaceID, env.ID, id, *in.GroupID); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{
				Output: map[string]any{"id": id, "name": name, "reads": nonNil(reads), "could": nonNil(could)},
				Activity: activity.Entry{Summary: "Added app " + name + " (" + image + ":" + tag + ") to " + env.Name + "." + groupNote + valuesNote(reads, could, nil) + " It starts with the first deploy.",
					TargetKind: "service", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "service.update_settings", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID
				Settings  json.RawMessage
				Image     string
				Tag       string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if s.Kind == KindDatabase {
				return actions.Result{}, errDatabase
			}
			// Fields not sent keep their value. A setting changed by hand is
			// no longer read from a variable (#1236).
			if len(in.Settings) > 0 && string(in.Settings) != "null" {
				before := s.Settings
				// Unmarshal reuses a slice's backing array: before keeps its own.
				before.Volumes, before.ImageFolders = slices.Clone(before.Volumes), slices.Clone(before.ImageFolders)
				before.Command, before.Entrypoint = slices.Clone(before.Command), slices.Clone(before.Entrypoint)
				for i := range before.ImageFolders {
					before.ImageFolders[i].Ask = slices.Clone(before.ImageFolders[i].Ask)
				}
				if err := json.Unmarshal(in.Settings, &s.Settings); err != nil {
					return actions.Result{}, actions.Invalid("Some settings are not in the expected format: " + err.Error())
				}
				s.Settings.KeepFromVars(before)
				s.Settings.KeepDeployFacts(before)
			}
			if err := s.Settings.Check(); err != nil {
				return actions.Result{}, err
			}
			if slices.Contains(s.Settings.WaitFor, s.Name) {
				return actions.Result{}, actions.Invalid(s.Name + " cannot wait for itself. Name the other parts it starts after.")
			}
			if err := NamesFree(ctx, tx, s.EnvironmentID, s.ID, append([]string{s.Name}, s.Settings.Aliases...)); err != nil {
				return actions.Result{}, err
			}
			image, tag, _, err := imageVersion(in.Image, in.Tag, s.Image, s.Tag)
			if err != nil {
				return actions.Result{}, err
			}
			b, _ := json.Marshal(s.Settings)
			if _, err := tx.Exec(ctx, `update services set settings = $3, image = $4, tag = $5 where workspace_id = $1 and id = $2`,
				c.WorkspaceID, s.ID, b, image, tag); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Changed the settings of " + s.Name + ". They take effect with the next deploy.", TargetKind: "service", TargetID: s.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "service.rename", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID
				Name      string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			name, err := CheckName(in.Name)
			if err != nil {
				return actions.Result{}, err
			}
			if err := nameFree(ctx, tx, s.EnvironmentID, name, s.ID); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update services set name = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, name); err != nil {
				return actions.Result{}, err
			}
			// A release step that runs in its image keeps doing so (#1267).
			if _, err := tx.Exec(ctx, `update deploy_groups set release_part = $4 where workspace_id = $1 and environment_id = $2 and release_part = $3`,
				c.WorkspaceID, s.EnvironmentID, s.Name, name); err != nil {
				return actions.Result{}, err
			}
			// A part that waits for it to be healthy goes on doing so (#881).
			for _, col := range []string{"settings", "live_settings"} {
				if _, err := tx.Exec(ctx, `update services set `+col+` = jsonb_set(`+col+`, '{waitFor}',
					(select jsonb_agg(case when x = $3 then $4 else x end) from jsonb_array_elements_text(`+col+`->'waitFor') x))
					where workspace_id = $1 and environment_id = $2 and `+col+`->'waitFor' @> to_jsonb($3::text)`,
					c.WorkspaceID, s.EnvironmentID, s.Name, name); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{
				Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Renamed " + s.Name + " to " + name + ". Other services reach it by the new name after its next deploy.",
					TargetKind: "service", TargetID: s.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "service.delete", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ServiceID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			// A part that keeps data goes only with its app: deleting its row
			// alone also deletes its backup plan and runs, so its backups could
			// no longer be listed or restored (#1028 review).
			// Restore points of its data count too, even after its volumes were
			// removed from its settings.
			var points bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from backup_runs where service_id = $1 and status = 'succeeded' and part <> 'settings')`, s.ID).Scan(&points); err != nil {
				return actions.Result{}, err
			}
			if s.Kind == KindDatabase || points || len(s.Settings.Volumes) > 0 || (s.LiveSettings != nil && len(s.LiveSettings.Volumes) > 0) {
				return actions.Result{}, actions.Invalid(s.Name + " keeps data, so it is deleted only with its app. Deleting it alone would remove its backups from Stackstead.")
			}
			if _, err := tx.Exec(ctx, `delete from services where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Deleted " + s.Name + ". Its copies stop on the server; its volumes are kept.", TargetKind: "service", TargetID: s.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "service.set_required_vars", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID  uuid.UUID
				Names      []string
				EnvExample string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			names := append(slices.Clone(in.Names), VarsFromEnvExample(in.EnvExample)...)
			slices.Sort(names)
			s.Settings.RequiredVars = slices.Compact(names)
			if err := s.Settings.Check(); err != nil {
				return actions.Result{}, err
			}
			if err := saveSettings(ctx, tx, c.WorkspaceID, s.ID, s.Settings); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"requiredVars": s.Settings.RequiredVars},
				Activity: activity.Entry{Summary: "Set the variables " + s.Name + " needs: " + strings.Join(s.Settings.RequiredVars, ", "),
					TargetKind: "service", TargetID: s.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "group.create", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				Name          string
				ImageRepo     string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			name, err := CheckName(in.Name)
			if err != nil {
				return actions.Result{}, err
			}
			var taken bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from deploy_groups where environment_id = $1 and lower(name) = lower($2))`, env.ID, name).Scan(&taken); err != nil {
				return actions.Result{}, err
			}
			if taken {
				return actions.Result{}, actions.Invalid("This environment already has a deploy group called " + name + ".")
			}
			id := uuid.Must(uuid.NewV7())
			if _, err := tx.Exec(ctx, `insert into deploy_groups (id, workspace_id, environment_id, name, image_repo) values ($1, $2, $3, $4, $5)`,
				id, c.WorkspaceID, env.ID, name, strings.TrimSpace(in.ImageRepo)); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"id": id, "name": name},
				Activity: activity.Entry{Summary: "Created deploy group " + name + " in " + env.Name, TargetKind: "group", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "group.update", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				GroupID uuid.UUID
				// Each is left as it is when not given (#947).
				Name      *string
				ImageRepo *string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			g, err := GetGroup(ctx, tx, c.Actor, c.WorkspaceID, in.GroupID)
			if err != nil {
				return actions.Result{}, err
			}
			var said []string
			if in.Name != nil {
				name, err := CheckName(*in.Name)
				if err != nil {
					return actions.Result{}, err
				}
				if name != g.Name {
					var taken bool
					if err := tx.QueryRow(ctx, `select exists (select 1 from deploy_groups where environment_id = $1 and lower(name) = lower($2) and id <> $3)`,
						g.EnvironmentID, name, g.ID).Scan(&taken); err != nil {
						return actions.Result{}, err
					}
					if taken {
						return actions.Result{}, actions.Invalid("This environment already has a deploy group called " + name + ".")
					}
					if _, err := tx.Exec(ctx, `update deploy_groups set name = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, g.ID, name); err != nil {
						return actions.Result{}, err
					}
					said = append(said, "renamed it to "+name)
				}
			}
			if in.ImageRepo != nil {
				repo := strings.TrimSpace(*in.ImageRepo)
				// Only a new value is checked: a repository saved before
				// this check keeps the group editable.
				if repo != "" && repo != g.ImageRepo {
					if repo, err = checkImage(repo); err != nil {
						return actions.Result{}, err
					}
					if last := repo[strings.LastIndex(repo, "/")+1:]; strings.Contains(last, ":") || strings.Contains(repo, "@") {
						return actions.Result{}, actions.Invalid("Give the image repository without a tag, for example ghcr.io/your-org/app.")
					}
				}
				if repo != g.ImageRepo {
					// Another repository is watched afresh: what the old one
					// pointed at says nothing of it.
					if _, err := tx.Exec(ctx, `update deploy_groups set image_repo = $3, watch_last = null, watch_checked_at = null where workspace_id = $1 and id = $2`,
						c.WorkspaceID, g.ID, repo); err != nil {
						return actions.Result{}, err
					}
					if repo == "" {
						said = append(said, "removed its image repository")
					} else {
						said = append(said, "set its image repository to "+repo)
					}
				}
			}
			if len(said) == 0 {
				return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{
					Summary: "Saved the deploy group " + g.Name + "; nothing changed.", TargetKind: "group", TargetID: g.ID.String()}}, nil
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{
				Summary: "Changed the deploy group " + g.Name + ": " + strings.Join(said, ", and ") + ".", TargetKind: "group", TargetID: g.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "group.set_release", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				GroupID uuid.UUID
				Command []string
				// Before and After are left as they are when not given (#732).
				Before *[]string
				After  *[]string
				// Part is the part whose image the step runs in; left as it
				// is when not given, "" for the first part built from the
				// repository (#947).
				Part *string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			g, err := GetGroup(ctx, tx, c.Actor, c.WorkspaceID, in.GroupID)
			if err != nil {
				return actions.Result{}, err
			}
			var cmd any
			summary := "Removed the release step of " + g.Name
			if len(in.Command) > 0 {
				cmd = in.Command
				summary = "Set the release step of " + g.Name + " to: " + strings.Join(in.Command, " ")
			}
			if _, err := tx.Exec(ctx, `update deploy_groups set release_command = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, g.ID, cmd); err != nil {
				return actions.Result{}, err
			}
			if in.Part != nil {
				part := strings.ToLower(strings.TrimSpace(*in.Part))
				if part != "" {
					members, err := InGroup(ctx, tx, c.WorkspaceID, g.ID)
					if err != nil {
						return actions.Result{}, err
					}
					if !slices.ContainsFunc(members, func(m Service) bool { return m.Name == part }) {
						return actions.Result{}, actions.Invalid(part + " is not in the deploy group " + g.Name + ". Choose one of its parts.")
					}
				}
				var val any
				if part != "" {
					val = part
				}
				if _, err := tx.Exec(ctx, `update deploy_groups set release_part = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, g.ID, val); err != nil {
					return actions.Result{}, err
				}
				if part != "" && len(in.Command) > 0 {
					summary += "; it runs in " + part + "'s image"
				} else if len(in.Command) > 0 {
					summary += "; it runs in the first part built from the repository"
				}
			}
			for col, v := range map[string]*[]string{"before_release": in.Before, "after_deploy": in.After} {
				if v == nil {
					continue
				}
				var val any
				if len(*v) > 0 {
					val = *v
				}
				if _, err := tx.Exec(ctx, `update deploy_groups set `+col+` = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, g.ID, val); err != nil {
					return actions.Result{}, err
				}
				word := map[string]string{"before_release": "before the release step", "after_deploy": "after each deploy"}[col]
				if len(*v) > 0 {
					summary += "; " + word + ": " + strings.Join(*v, " ")
				} else {
					summary += "; nothing " + word
				}
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{Summary: summary, TargetKind: "group", TargetID: g.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "group.set_watch", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				GroupID uuid.UUID
				Pattern string
				Every   Duration
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			g, err := GetGroup(ctx, tx, c.Actor, c.WorkspaceID, in.GroupID)
			if err != nil {
				return actions.Result{}, err
			}
			pattern := strings.TrimSpace(in.Pattern)
			if pattern == "" {
				if _, err := tx.Exec(ctx, `update deploy_groups set watch_pattern = null, watch_last = null, watch_checked_at = null where workspace_id = $1 and id = $2`, c.WorkspaceID, g.ID); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{Summary: "Stopped watching the registry for " + g.Name, TargetKind: "group", TargetID: g.ID.String()}}, nil
			}
			if g.ImageRepo == "" {
				return actions.Result{}, actions.Invalid("Set the deploy group's image repository first, for example ghcr.io/your-org/app.")
			}
			if _, err := path.Match(pattern, "x"); err != nil || strings.ContainsAny(pattern, " /:@") {
				return actions.Result{}, actions.Invalid("Follow a tag (latest) or a version pattern such as v* or v2.*.")
			}
			every := in.Every.Duration
			if every == 0 {
				every = time.Minute
			}
			if every < time.Minute || every > time.Hour {
				return actions.Result{}, actions.Invalid("Check the registry every 1 minute at least, and at most every hour.")
			}
			if _, err := tx.Exec(ctx, `update deploy_groups set watch_pattern = $3, watch_every = $4, watch_last = null, watch_checked_at = null where workspace_id = $1 and id = $2`,
				c.WorkspaceID, g.ID, pattern, every); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{
				Summary: "Watching " + g.ImageRepo + " for " + pattern + " every " + every.String() + "; new images in " + g.Name + " deploy by themselves", TargetKind: "group", TargetID: g.ID.String()}}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "service.set_group", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID
				GroupID   *uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if s.Kind == KindDatabase {
				return actions.Result{}, errDatabase
			}
			summary := s.Name + " no longer deploys with a group."
			if in.GroupID != nil {
				g, err := GetGroup(ctx, tx, c.Actor, c.WorkspaceID, *in.GroupID)
				if err != nil {
					return actions.Result{}, err
				}
				if g.EnvironmentID != s.EnvironmentID {
					return actions.Result{}, actions.Invalid("A service can only join a deploy group in its own environment.")
				}
				summary = s.Name + " now deploys with group " + g.Name + "."
			}
			if _, err := tx.Exec(ctx, `update services set group_id = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, in.GroupID); err != nil {
				return actions.Result{}, err
			}
			reads, could, dropped, kept, err := variables.MoveGroup(ctx, tx, c.WorkspaceID, s.EnvironmentID, s.ID, s.GroupID, in.GroupID)
			if err != nil {
				return actions.Result{}, err
			}
			note := valuesNote(reads, could, dropped)
			if len(kept) > 0 {
				them := "them"
				if len(kept) == 1 {
					them = "it"
				}
				note += " It still reads " + strings.Join(kept, ", ") + ": it is the only part listed, and taking it off would give " + them + " to every part."
			}
			return actions.Result{
				Output:   map[string]any{"ok": true, "reads": nonNil(reads), "could": nonNil(could), "noLonger": nonNil(dropped), "stillReads": nonNil(kept)},
				Activity: activity.Entry{Summary: summary + note, TargetKind: "service", TargetID: s.ID.String()},
			}, nil
		},
	})
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

// valuesNote says, for Activity, which of the app's shared values a part
// now reads or no longer reads, and which others it could read if a person
// lets it (#1244).
func valuesNote(reads, could, dropped []string) string {
	out := ""
	if len(reads) > 0 {
		out += " It now reads the app's shared variables " + strings.Join(reads, ", ") + " (with its next deploy)."
	}
	if len(dropped) > 0 {
		out += " It no longer reads the app's shared variables " + strings.Join(dropped, ", ") + " (with its next deploy)."
	}
	if len(could) > 0 {
		out += " It could also read " + strings.Join(could, ", ") + ", limited to other parts by hand; it does not unless someone lets it."
	}
	return out
}
