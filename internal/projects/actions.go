// Project actions: create, rename, describe and delete projects, add
// environments, and limit members to projects.
package projects

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// envName: environment names appear in addresses (booking-api-staging.<ip>.sslip.io).
var envName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,29}$`)

// tagPattern is what environment.set_tags takes: * is the only wildcard, as it
// means the same here and in a GitHub workflow.
var tagPattern = regexp.MustCompile(`^[A-Za-z0-9*][A-Za-z0-9._/*+-]{0,99}$`)

// branchName returns s as a Git branch name: "refs/heads/" is dropped, and a
// name Git itself would refuse (git check-ref-format) is refused here, so an
// environment never follows a branch that cannot exist.
func branchName(s string) (string, error) {
	b := strings.TrimPrefix(strings.TrimSpace(s), "refs/heads/")
	bad := actions.Invalid("Give the branch by its name, for example main or release/2026.")
	if b == "" || len(b) > 255 || b == "@" || strings.HasPrefix(b, "refs/") || strings.HasPrefix(b, "-") ||
		strings.HasSuffix(b, ".") || strings.Contains(b, "..") || strings.Contains(b, "@{") {
		return "", bad
	}
	for _, r := range b {
		if r <= 0x20 || r == 0x7f || strings.ContainsRune(`~^:?*[\`, r) {
			return "", bad
		}
	}
	for _, part := range strings.Split(b, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".lock") {
			return "", bad
		}
	}
	return b, nil
}

func projectName(s string) (string, error) {
	name := strings.TrimSpace(s)
	switch {
	case name == "":
		return "", actions.Invalid("Give the project a name, for example Booking or Company website.")
	case len(name) > 60:
		return "", actions.Invalid("Keep the project name under 60 characters.")
	}
	return name, nil
}

// descriptionMax is the longest "what" line: one short sentence under the
// app's name, as in the v6 drawing.
const descriptionMax = 120

// description returns s as an app's "what" line: trimmed, one line, short.
// Empty is allowed and clears it.
func description(s string) (string, error) {
	d := strings.TrimSpace(s)
	switch {
	case strings.ContainsFunc(d, func(r rune) bool { return r < 0x20 || r == 0x7f }):
		return "", actions.Invalid("Keep the description to one line, for example TV and movie tracker.")
	case utf8.RuneCountInString(d) > descriptionMax:
		return "", actions.Invalid(fmt.Sprintf("Keep the description under %d characters. It is one short line under the app's name.", descriptionMax))
	}
	return d, nil
}

func nameTaken(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, name string, except uuid.UUID) (bool, error) {
	var taken bool
	err := tx.QueryRow(ctx, `select exists (select 1 from projects where workspace_id = $1 and lower(name) = lower($2) and id <> $3)`, wsID, name, except).Scan(&taken)
	return taken, err
}

// PartsGone is what a PartsGoing hook did with a deleted app's backups:
// words added to the delete's Activity line, fields added to its output, and
// work to start once the delete is saved.
type PartsGone struct {
	Words       string
	Output      map[string]any
	AfterCommit func()
}

// PartsGoing runs in project.delete's transaction, just before an app's
// parts are deleted with it (#1031): internal/backups keeps their restore
// points for 30 days, or removes them now when deleteBackups is set. It
// lives here as a hook because backups imports this package.
type PartsGoing func(ctx context.Context, tx pgx.Tx, c actions.Call, p Project, deleteBackups bool) (PartsGone, error)

// going holds each registry's PartsGoing hook. It is per registry, so a
// registry without backups (most tests) deletes as before.
var going sync.Map // *actions.Registry -> PartsGoing

// OnPartsGoing sets reg's project.delete to run fn before an app's parts go.
func OnPartsGoing(reg *actions.Registry, fn PartsGoing) { going.Store(reg, fn) }

// Create adds a project named name (checked and free) and returns its id
// and name as stored.
func Create(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, name string) (uuid.UUID, string, error) {
	name, err := projectName(name)
	if err != nil {
		return uuid.Nil, "", err
	}
	if taken, err := nameTaken(ctx, tx, wsID, name, uuid.Nil); err != nil || taken {
		if err == nil {
			err = actions.Invalid("This workspace already has a project called " + name + ". Choose another name.")
		}
		return uuid.Nil, "", err
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, `insert into projects (id, workspace_id, name) values ($1, $2, $3)`, id, wsID, name); err != nil {
		return uuid.Nil, "", err
	}
	return id, name, nil
}

// NameTaken says whether ws already has a project called name (any case).
func NameTaken(ctx context.Context, tx pgx.Tx, wsID uuid.UUID, name string) (bool, error) {
	return nameTaken(ctx, tx, wsID, strings.TrimSpace(name), uuid.Nil)
}

// RegisterActions adds the project actions to reg.
func RegisterActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "project.create", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Name string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			id, name, err := Create(ctx, tx, c.WorkspaceID, in.Name)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"id": id, "name": name},
				Activity: activity.Entry{Summary: "Created project " + name, TargetKind: "project", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "project.rename", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ProjectID uuid.UUID
				Name      string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			p, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			name, err := projectName(in.Name)
			if err != nil {
				return actions.Result{}, err
			}
			if taken, err := nameTaken(ctx, tx, c.WorkspaceID, name, p.ID); err != nil || taken {
				if err == nil {
					err = actions.Invalid("This workspace already has a project called " + name + ". Choose another name.")
				}
				return actions.Result{}, err
			}
			// Its short name follows its name, and the dashboard's address with it (#2184).
			var slug string
			if err := tx.QueryRow(ctx, `update projects set name = $3 where workspace_id = $1 and id = $2 returning slug`, c.WorkspaceID, p.ID, name).Scan(&slug); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"ok": true, "slug": slug},
				Activity: activity.Entry{Summary: "Renamed project " + p.Name + " to " + name, TargetKind: "project", TargetID: p.ID.String()},
			}, nil
		},
	})

	// project.describe sets the app's "what" line. Same role as renaming:
	// both change how the app is named to everyone in the workspace.
	reg.Register(actions.Definition{
		Name: "project.describe", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ProjectID   uuid.UUID
				Description string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			p, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			d, err := description(in.Description)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update projects set description = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, p.ID, d); err != nil {
				return actions.Result{}, err
			}
			summary := "Described " + p.Name + " as: " + d
			if d == "" {
				summary = "Cleared the description of " + p.Name
			}
			return actions.Result{
				Output:   map[string]any{"ok": true, "description": d},
				Activity: activity.Entry{Summary: summary, TargetKind: "project", TargetID: p.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "project.delete", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ProjectID uuid.UUID
				// WithParts deletes the app's parts in the same transaction, so a
				// failure part way leaves everything as it was (#1007 review).
				WithParts bool
				// DeleteBackups deletes the parts' backups now instead of
				// keeping them restorable for 30 days (#1031).
				DeleteBackups bool
				// Unprotect are the protected parts the person was shown and agreed
				// to delete with the app (#2196). One protected since is not in it,
				// and keeps the app.
				Unprotect []uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			p, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			// A part protected from deletion keeps its app (#1034). Protected
			// rows are locked, so Protect turned off meanwhile waits for this
			// delete; Protect turned on meanwhile for a part not yet protected
			// is not waited for: it finds the part gone and says so
			// (database.protect).
			rows, err := tx.Query(ctx, `select s.name, e.name from services s join environments e on e.id = s.environment_id
				where e.workspace_id = $1 and e.project_id = $2 and s.restore_of is null and s.protected and not (s.id = any($3))
				order by s.name, e.name for update of s`, c.WorkspaceID, p.ID, append([]uuid.UUID{}, in.Unprotect...))
			if err != nil {
				return actions.Result{}, err
			}
			type part struct{ name, env string }
			found, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (part, error) {
				var x part
				return x, r.Scan(&x.name, &x.env)
			})
			if err != nil {
				return actions.Result{}, err
			}
			// A name in several copies says which copy (staging, pr-12).
			kept := make([]string, 0, len(found))
			for _, x := range found {
				n := 0
				for _, y := range found {
					if y.name == x.name {
						n++
					}
				}
				if n > 1 {
					kept = append(kept, x.name+" ("+x.env+")")
				} else {
					kept = append(kept, x.name)
				}
			}
			if len(kept) > 0 {
				what, verb := strings.Join(kept, ", "), "is"
				if len(kept) > 1 {
					verb = "are"
				}
				// Say the way to it, one path per part: the app's Settings, the part, its last group (#1425).
				// Only an owner deletes an app and only an owner turns Protect off, so the one who reads this can.
				paths := make([]string, len(kept))
				for i, k := range kept {
					paths[i] = "Settings → " + k + " → Stop or protect → Protect from deletion"
				}
				return actions.Result{}, actions.Invalid(what + " " + verb + " protected from deletion, so " + p.Name + " is kept. Turn Protect off first: " + strings.Join(paths, "; ") + ".")
			}
			return Delete(ctx, tx, reg, c, p, in.WithParts, in.DeleteBackups)
		},
	})

	reg.Register(actions.Definition{
		Name: "environment.create", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: CreateEnvironment,
	})

	reg.Register(actions.Definition{
		Name: "environment.set_branch", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				Branch        string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			p, err := Get(ctx, tx, c.Actor, c.WorkspaceID, env.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			branch, err := branchName(in.Branch)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update environments set git_branch = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, env.ID, branch); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"ok": true, "branch": branch},
				Activity: activity.Entry{Summary: "Environment " + env.Name + " of " + p.Name + " now follows the branch " + branch, TargetKind: "environment", TargetID: env.ID.String()},
			}, nil
		},
	})

	// environment.set_tags chooses what starts a deploy from Git (#1843): a
	// tag that matches a pattern, or, with none, every push to the branch.
	reg.Register(actions.Definition{
		Name: "environment.set_tags", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				EnvironmentID uuid.UUID
				Tags          string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			env, err := GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			p, err := Get(ctx, tx, c.Actor, c.WorkspaceID, env.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			tags := strings.TrimPrefix(strings.TrimSpace(in.Tags), "refs/tags/")
			if tags != "" && (!tagPattern.MatchString(tags) || strings.Contains(tags, "..") || strings.Contains(tags, "**")) {
				return actions.Result{}, actions.Invalid("Give the tags by a pattern such as v* or v2.*: letters, digits, dots, dashes and *.")
			}
			if _, err := tx.Exec(ctx, `update environments set deploy_tags = nullif($3, '') where workspace_id = $1 and id = $2`, c.WorkspaceID, env.ID, tags); err != nil {
				return actions.Result{}, err
			}
			said := "deploys when a tag that matches " + tags + " is pushed, on a commit of " + env.GitBranch + "; a push alone deploys nothing"
			if tags == "" {
				said = "deploys on every push to " + env.GitBranch
			}
			// Its workflow on GitHub says when it runs, so it is written again.
			again := p.BuildWhere == BuildGitHub && env.Production && tags != env.DeployTags
			if again {
				said += ". Set Build on GitHub up again, so its workflow follows"
			}
			return actions.Result{
				Output:   map[string]any{"ok": true, "tags": tags, "setUpAgain": again},
				Activity: activity.Entry{Summary: env.Name + " of " + p.Name + " now " + said + ".", TargetKind: "environment", TargetID: env.ID.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "member.set_projects", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				UserID     uuid.UUID
				ProjectIDs []uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var role tenancy.Role
			var email string
			err := tx.QueryRow(ctx, `select m.role, u.email from memberships m join users u on u.id = m.user_id
				where m.workspace_id = $1 and m.user_id = $2`, c.WorkspaceID, in.UserID).Scan(&role, &email)
			if err == pgx.ErrNoRows {
				return actions.Result{}, ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			if role.AtLeast(tenancy.RoleAdmin) && len(in.ProjectIDs) > 0 {
				return actions.Result{}, actions.Invalid("Owners and admins always see every project. Change their role to developer or viewer first.")
			}
			var names []string
			for _, id := range in.ProjectIDs {
				var name string
				if err := tx.QueryRow(ctx, `select name from projects where workspace_id = $1 and id = $2`, c.WorkspaceID, id).Scan(&name); err != nil {
					if err == pgx.ErrNoRows {
						return actions.Result{}, ErrNotFound
					}
					return actions.Result{}, err
				}
				names = append(names, name)
			}
			if _, err := tx.Exec(ctx, `delete from member_projects where workspace_id = $1 and user_id = $2`, c.WorkspaceID, in.UserID); err != nil {
				return actions.Result{}, err
			}
			// The limit is its own flag, so deleting the chosen projects never
			// lifts it (#87). An empty list clears it.
			if _, err := tx.Exec(ctx, `update memberships set projects_limited = $3 where workspace_id = $1 and user_id = $2`,
				c.WorkspaceID, in.UserID, len(in.ProjectIDs) > 0); err != nil {
				return actions.Result{}, err
			}
			for _, id := range in.ProjectIDs {
				if _, err := tx.Exec(ctx, `insert into member_projects (workspace_id, user_id, project_id) values ($1, $2, $3) on conflict do nothing`,
					c.WorkspaceID, in.UserID, id); err != nil {
					return actions.Result{}, err
				}
			}
			summary := email + " can now see every project"
			if len(names) > 0 {
				summary = email + " can now see only: " + strings.Join(names, ", ")
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: summary, TargetKind: "member", TargetID: in.UserID.String()},
			}, nil
		},
	})
}

// CreateEnvironment is environment.create: a project's new environment on one
// server. Copying an environment uses it too.
func CreateEnvironment(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
	var in struct {
		ProjectID uuid.UUID
		Name      string
		ServerID  uuid.UUID
	}
	if err := c.Decode(&in); err != nil {
		return actions.Result{}, err
	}
	p, err := Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
	if err != nil {
		return actions.Result{}, err
	}
	name := strings.TrimSpace(in.Name)
	if !envName.MatchString(name) {
		return actions.Result{}, actions.Invalid("Use lowercase letters, digits and dashes for the environment name, starting with a letter, for example production or staging.")
	}
	if in.ServerID == uuid.Nil {
		return actions.Result{}, actions.Invalid("Choose the server this environment runs on. Each environment runs on one server.")
	}
	var serverName string
	err = tx.QueryRow(ctx, `select name from servers where workspace_id = $1 and id = $2 and removed_at is null`, c.WorkspaceID, in.ServerID).Scan(&serverName)
	if err == pgx.ErrNoRows {
		return actions.Result{}, ErrNotFound
	}
	if err != nil {
		return actions.Result{}, err
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from environments where project_id = $1 and lower(name) = lower($2))`, p.ID, name).Scan(&taken); err != nil {
		return actions.Result{}, err
	}
	if taken {
		return actions.Result{}, actions.Invalid(p.Name + " already has an environment called " + name + ".")
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, `insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, $4, $5)`,
		id, c.WorkspaceID, p.ID, name, in.ServerID); err != nil {
		return actions.Result{}, err
	}
	return actions.Result{
		Output:   map[string]any{"id": id, "name": name},
		Activity: activity.Entry{Summary: "Added environment " + name + " to " + p.Name + ", on server " + serverName, TargetKind: "environment", TargetID: id.String()},
	}, nil
}

// deletedWords is the Activity line for a deleted app and its parts.
func deletedWords(name string, parts int) string {
	switch parts {
	case 0:
		return "Deleted project " + name
	case 1:
		return "Deleted project " + name + " and its 1 part. Its copies stop on the server; its volumes are kept."
	}
	return fmt.Sprintf("Deleted project %s and its %d parts. Their copies stop on the server; their volumes are kept.", name, parts)
}

// Delete deletes app p in tx, with its parts when withParts (else it must
// have none), as project.delete does. Callers have checked who may and that
// p may go: project.delete for its owner, app.cancel_new for an app that
// never ran (#1005).
func Delete(ctx context.Context, tx pgx.Tx, reg *actions.Registry, c actions.Call, p Project, withParts, deleteBackups bool) (actions.Result, error) {
	var err error
	parts := 0
	var gone PartsGone
	if fn, ok := going.Load(reg); ok && withParts {
		if gone, err = fn.(PartsGoing)(ctx, tx, c, p, deleteBackups); err != nil {
			return actions.Result{}, err
		}
	}
	var servers []uuid.UUID
	if withParts {
		rows, err := tx.Query(ctx, `select distinct e.server_id from environments e join services s on s.environment_id = e.id
			where e.workspace_id = $1 and e.project_id = $2 and e.server_id is not null order by e.server_id`, c.WorkspaceID, p.ID)
		if err != nil {
			return actions.Result{}, err
		}
		if servers, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
			return actions.Result{}, err
		}
		// What it leaves on a server keeps its name (#2491).
		if _, err := tx.Exec(ctx, `insert into gone_apps (environment_id, workspace_id, app, environment)
			select e.id, e.workspace_id, p.name, case when e.id = p.production_env_id then '' else e.name end
			from environments e join projects p on p.id = e.project_id where e.workspace_id = $1 and e.project_id = $2
			on conflict (environment_id) do nothing`, c.WorkspaceID, p.ID); err != nil {
			return actions.Result{}, err
		}
		tag, err := tx.Exec(ctx, `delete from services where workspace_id = $1 and environment_id in (
				select id from environments where workspace_id = $1 and project_id = $2)`, c.WorkspaceID, p.ID)
		if err != nil {
			return actions.Result{}, err
		}
		parts = int(tag.RowsAffected())
	}
	var n int
	if err := tx.QueryRow(ctx, `select count(*) from services s join environments e on e.id = s.environment_id
			where e.workspace_id = $1 and e.project_id = $2`, c.WorkspaceID, p.ID).Scan(&n); err != nil {
		return actions.Result{}, err
	}
	if n > 0 {
		noun := "services"
		if n == 1 {
			noun = "service"
		}
		return actions.Result{}, actions.Invalid(fmt.Sprintf("This project still has %d %s. Delete them first.", n, noun))
	}
	if _, err := tx.Exec(ctx, `delete from projects where workspace_id = $1 and id = $2`, c.WorkspaceID, p.ID); err != nil {
		return actions.Result{}, err
	}
	tell, err := PartsLeft(ctx, tx, reg, servers)
	if err != nil {
		return actions.Result{}, err
	}
	out := map[string]any{"ok": true}
	for k, v := range gone.Output {
		out[k] = v
	}
	return actions.Result{
		Output:   out,
		Activity: activity.Entry{Summary: deletedWords(p.Name, parts) + gone.Words, TargetKind: "project", TargetID: p.ID.String()},
		AfterCommit: func() {
			// Its copies stop first; then what goes with its backups.
			if tell != nil {
				tell()
			}
			if gone.AfterCommit != nil {
				gone.AfterCommit()
			}
		},
	}, nil
}
