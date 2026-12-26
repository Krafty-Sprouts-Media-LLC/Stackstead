// Adding an environment by copying another: its apps, deploy groups and
// variables come along (staged, so nothing runs until the first deploy).
// Secret values never do: their names join each service's required
// variables, so the first deploy says which to set.
package deploys

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// copyOptions changes a copy into a preview's (#1306, decision 0019 "The
// copy"); the zero value is an ordinary copy.
type copyOptions struct {
	pullRequest int  // > 0: the copy is this pull request's preview
	outside     bool // an outside pull request's: none of the app's variables
	noSecrets   bool // no secret's value, even one let into previews (from production)
}

func copyEnvironment(ctx context.Context, tx pgx.Tx, box *secrets.Box, c actions.Call, from projects.Environment, name string, serverID uuid.UUID) (actions.Result, error) {
	res, _, err := copyEnv(ctx, tx, box, c, from, name, serverID, copyOptions{})
	return res, err
}

func copyEnv(ctx context.Context, tx pgx.Tx, box *secrets.Box, c actions.Call, from projects.Environment, name string, serverID uuid.UUID, o copyOptions) (actions.Result, []string, error) {
	preview := o.pullRequest > 0
	raw, _ := json.Marshal(map[string]any{"projectId": from.ProjectID, "name": name, "serverId": serverID})
	// The new environment goes through the same checks as one made from scratch.
	env, err := createEnvironment(ctx, tx, c, raw)
	if err != nil {
		return actions.Result{}, nil, err
	}
	// It builds what the original builds: the same branch, or tags (#2273).
	if _, err := tx.Exec(ctx, `update environments e set git_branch = f.git_branch, deploy_tags = f.deploy_tags from environments f where e.id = $1 and f.id = $2`, env, from.ID); err != nil {
		return actions.Result{}, nil, err
	}
	if preview {
		// Marked before anything is in it; never production (00108, 00110).
		if _, err := tx.Exec(ctx, `update environments set pull_request = $2 where id = $1`, env, o.pullRequest); err != nil {
			return actions.Result{}, nil, err
		}
	}
	groups, err := services.Groups(ctx, tx, c.WorkspaceID, from.ID)
	if err != nil {
		return actions.Result{}, nil, err
	}
	newGroup := map[uuid.UUID]uuid.UUID{}
	for _, g := range groups {
		id := uuid.Must(uuid.NewV7())
		var cmd any
		if len(g.ReleaseCommand) > 0 {
			cmd = g.ReleaseCommand
		}
		repo := g.ImageRepo
		if preview {
			// A preview's group has no image repository: nothing of the
			// pull request goes to, or is watched for in, the app's own
			// (review of #1393). Its parts run the commit they are built from.
			repo = ""
		}
		if _, err := tx.Exec(ctx, `insert into deploy_groups (id, workspace_id, environment_id, name, image_repo, release_command, release_part, compose_name)
			values ($1, $2, $3, $4, $5, $6, nullif($7, ''), (select compose_name from deploy_groups where id = $8))`,
			id, c.WorkspaceID, env, g.Name, repo, cmd, g.ReleasePart, g.ID); err != nil {
			return actions.Result{}, nil, err
		}
		newGroup[g.ID] = id
	}
	svcs, err := services.InEnvironment(ctx, tx, c.WorkspaceID, from.ID)
	if err != nil {
		return actions.Result{}, nil, err
	}
	newSvc := map[uuid.UUID]uuid.UUID{}
	var copied, notRun []string
	newEnv, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, env)
	if err != nil {
		return actions.Result{}, nil, err
	}
	for _, s := range svcs {
		if s.Kind == services.KindDatabase {
			// A new, empty database of the same kind, with its own password.
			ds, err := databases.Of(s)
			if err != nil {
				continue
			}
			ds.AllowDeveloperTunnel = false
			id, err := databases.Create(ctx, tx, box, c.WorkspaceID, newEnv, s.Name, ds)
			if err != nil {
				return actions.Result{}, nil, err
			}
			if preview {
				// The preview limits, as for every part (the source's when lower).
				if _, err := tx.Exec(ctx, `update services set settings = jsonb_set(jsonb_set(settings, '{memoryBytes}', to_jsonb($2::bigint)), '{cpu}', to_jsonb($3::float8))
					where id = $1`, id, previewMemory(s.Settings.MemoryBytes), previewCPU(s.Settings.CPU)); err != nil {
					return actions.Result{}, nil, err
				}
				// Previews take no backups: a new PostgreSQL database sends
				// each change off the server from its first start, so a
				// preview's is made without that.
				cmd, _ := json.Marshal(databases.StatementsCommand)
				if _, err := tx.Exec(ctx, `update services set settings = jsonb_set(jsonb_set(settings #- '{database,timeline}', '{database,archive}', 'false'), '{command}', $2::jsonb)
					where id = $1 and settings -> 'database' ->> 'archive' = 'true'`, id, cmd); err != nil {
					return actions.Result{}, nil, err
				}
			}
			newSvc[s.ID] = id
			copied = append(copied, s.Name+" (new and empty)")
			continue
		}
		if s.Kind != services.KindApp {
			continue
		}
		settings := s.Settings
		if preview {
			if settings.Schedule != "" {
				notRun = append(notRun, s.Name)
				continue
			}
			settings = PreviewSettings(settings)
		}
		// Never the source's adopted volume: on the same server the copy
		// would mount, and write, the source's own data (#1399).
		settings = OwnVolumes(settings)
		id := uuid.Must(uuid.NewV7())
		newSvc[s.ID] = id
		var group any
		if s.GroupID != nil {
			group = newGroup[*s.GroupID]
		}
		b, _ := json.Marshal(settings)
		if _, err := tx.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, group_id, image, tag, settings, source, source_access_lost_at)
			select $1, $2, $3, 'app', $4, $5, $6, $7, $8, source, source_access_lost_at from services where id = $9`,
			id, c.WorkspaceID, env, s.Name, group, s.Image, s.Tag, b, s.ID); err != nil {
			return actions.Result{}, nil, err
		}
		if o.outside {
			// None of the app's values reach an outside pull request's build.
			if _, err := tx.Exec(ctx, `update services set source = source #- '{git,buildArgs}' #- '{git,secretBuildArgs}' where id = $1`, id); err != nil {
				return actions.Result{}, nil, err
			}
		}
		copied = append(copied, s.Name)
	}
	if preview {
		// Previews take no backups (00130 keeps the default policy off
		// them; this holds whatever attached one).
		if _, err := tx.Exec(ctx, `delete from service_backup where service_id in (select id from services where environment_id = $1)`, env); err != nil {
			return actions.Result{}, nil, err
		}
	}
	// Links between the copied apps and databases, each made when the
	// original was: the first linked keeps DATABASE_URL (#1257).
	olds, news := pairs(newSvc)
	for old, id := range newSvc {
		if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id, created_at, names, wordpress_names, laravel_names)
			select $2, n.new, l.created_at, l.names, l.wordpress_names, l.laravel_names from database_links l join unnest($3::uuid[], $4::uuid[]) as n(old, new) on n.old = l.service_id
			where l.database_id = $1 on conflict do nothing`, old, id, olds, news); err != nil {
			return actions.Result{}, nil, err
		}
	}
	var vars []variables.CopyVar
	switch {
	case o.outside:
		// None of the app's variables: only Stackstead's own values (its
		// empty databases' addresses and passwords), made with them.
	case preview && o.noSecrets:
		vars, err = variables.Copyable(ctx, tx, box, c.WorkspaceID, from.ID)
	case preview:
		vars, err = variables.CopyableForPreview(ctx, tx, box, c.WorkspaceID, from.ID)
	default:
		vars, err = variables.Copyable(ctx, tx, box, c.WorkspaceID, from.ID)
	}
	if err != nil {
		return actions.Result{}, nil, err
	}
	databaseIDs := map[uuid.UUID]bool{}
	for _, s := range svcs {
		if s.Kind == services.KindDatabase {
			databaseIDs[s.ID] = true
		}
	}
	needs := map[uuid.UUID][]string{} // service -> secret names to set
	var toSet []string
	for _, v := range vars {
		var svc *uuid.UUID
		if v.ServiceID != nil {
			id, ok := newSvc[*v.ServiceID]
			if !ok || databaseIDs[*v.ServiceID] {
				continue // a new database made its own variables
			}
			svc = &id
		}
		if v.Secret && !v.Linked && !v.InPreviews {
			toSet = append(toSet, v.Name)
			for old, id := range newSvc {
				// Only the parts that read it need it (review of #1224).
				if databaseIDs[old] || len(v.LimitedTo) > 0 && !slices.Contains(v.LimitedTo, old) {
					continue
				}
				if v.ServiceID == nil || *v.ServiceID == old {
					needs[id] = append(needs[id], v.Name)
				}
			}
			continue
		}
		var limited []uuid.UUID
		for _, l := range v.LimitedTo {
			if id, ok := newSvc[l]; ok {
				limited = append(limited, id)
			}
		}
		if len(v.LimitedTo) > 0 && len(limited) == 0 {
			continue // its parts are gone: no part reads it, and an empty list would mean every part
		}
		if err := variables.Insert(ctx, tx, box, c.WorkspaceID, env, svc, v.Name, v.Value, v.Meta(limited)); err != nil {
			return actions.Result{}, nil, err
		}
	}
	for id, names := range needs {
		s, err := services.Get(ctx, tx, actions.Actor{Kind: actions.ActorSystem}, c.WorkspaceID, id)
		if err != nil {
			return actions.Result{}, nil, err
		}
		s.Settings.RequiredVars = append(s.Settings.RequiredVars, names...)
		slices.Sort(s.Settings.RequiredVars)
		s.Settings.RequiredVars = slices.Compact(s.Settings.RequiredVars)
		b, _ := json.Marshal(s.Settings)
		if _, err := tx.Exec(ctx, `update services set settings = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, id, b); err != nil {
			return actions.Result{}, nil, err
		}
	}
	slices.Sort(toSet)
	toSet = slices.Compact(toSet)
	summary := fmt.Sprintf("Made environment %s as a copy of %s (%s). Nothing runs until its first deploy.", name, from.Name, strings.Join(copied, ", "))
	if preview {
		summary = fmt.Sprintf("Made preview %s of pull request #%d as a copy of %s (%s).", name, o.pullRequest, from.Name, strings.Join(copied, ", "))
		if o.outside {
			summary += " It is from outside, so it has none of the app's variables."
		}
		if len(notRun) > 0 {
			summary += " Not run in previews (scheduled jobs): " + strings.Join(notRun, ", ") + "."
		}
	}
	if len(toSet) > 0 {
		summary += " Secrets to set before it: " + strings.Join(toSet, ", ") + "."
	}
	return actions.Result{
		Output:   map[string]any{"id": env, "secretsToSet": toSet},
		Activity: activity.Entry{Summary: summary, TargetKind: "environment", TargetID: env.String()},
	}, notRun, nil
}

// createEnvironment runs environment.create's checks and insert (shared with it).
func createEnvironment(ctx context.Context, tx pgx.Tx, c actions.Call, raw json.RawMessage) (uuid.UUID, error) {
	c.Input = raw
	res, err := projects.CreateEnvironment(ctx, tx, c)
	if err != nil {
		return uuid.Nil, err
	}
	return res.Output.(map[string]any)["id"].(uuid.UUID), nil
}

// pairs lists a map's keys and values in matching order.
func pairs(m map[uuid.UUID]uuid.UUID) (ks, vs []uuid.UUID) {
	for k, v := range m {
		ks, vs = append(ks, k), append(vs, v)
	}
	return ks, vs
}
