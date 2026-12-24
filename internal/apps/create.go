package apps

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// CreateInput is what the page sends: the repository, the app's name and
// server, the parts as kept and changed, and the values only a person has.
type CreateInput struct {
	Repo     Repo              `json:"repo"`
	Name     string            `json:"name"`
	ServerID uuid.UUID         `json:"serverId"`
	Parts    []Part            `json:"parts"`
	Values   map[string]string `json:"values"`
	// Empty names variables the person chose to leave empty (#810): the app
	// starts without them, and they can be set later in Variables.
	Empty []string `json:"empty,omitempty"`
	// ReleaseStep is the release step the person accepted (#1195), split
	// into words; empty runs none. Not sent, only a step the repository
	// declares itself is saved, never one Stackstead guessed.
	ReleaseStep *[]string `json:"releaseStep,omitempty"`
	// Share names variables every app part sets the same that the person
	// chose to make one value for the app (#1088). Only names the parts, as
	// made, still all set the same are shared.
	Share []string `json:"share,omitempty"`
	// Source is an image or a pasted Compose file, in place of Repo (#192).
	// The control server reads it again here: of the page, only the person's
	// choices (memory, port, server, values, parts left out, shared
	// variables) are used, never the parts it was shown.
	Source *Source `json:"source,omitempty"`
	// Watch turns following an image's tag line off when it is false
	// (#192). Absent means on, as a tag that names a version is watched.
	// Only an app from an image has it.
	Watch *bool `json:"watch,omitempty"`
}

// SharedRepo is a repository GitHub shares with the workspace, by its ids.
func SharedRepo(ctx context.Context, q db.Querier, ws uuid.UUID, installationID, repoID int64) (Repo, error) {
	r := Repo{InstallationID: installationID, ID: repoID}
	err := q.QueryRow(ctx, `select r.full_name, r.default_branch from github_repositories r join github_installations i on i.installation_id = r.installation_id
		where i.workspace_id = $1 and r.installation_id = $2 and r.repo_id = $3 and r.removed_at is null and i.removed_at is null and i.suspended_at is null`,
		ws, installationID, repoID).Scan(&r.FullName, &r.DefaultBranch)
	if errors.Is(err, pgx.ErrNoRows) {
		return r, actions.Invalid("GitHub does not share that repository with Stackstead. Share it with the Stack-Stead app on GitHub, then try again.")
	}
	return r, err
}

// RepoReader reads a repository's details from GitHub, as the installation.
// *github.Access satisfies it.
type RepoReader interface {
	Repository(ctx context.Context, installationID, repoID int64) (github.Repo, error)
}

// RefreshRepo brings the repository's row up to date with GitHub: its name,
// default branch and whether it is private, which change on GitHub after the
// App is installed (#1610). The App's `repository` event does this as it
// happens; this covers an App installed before it listened to that event.
// GitHub being out of reach, or refusing, leaves the row as it is.
func RefreshRepo(ctx context.Context, q db.Querier, rr RepoReader, installationID, repoID int64) {
	r, err := rr.Repository(ctx, installationID, repoID)
	if err != nil || r.ID != repoID || r.FullName == "" {
		return
	}
	_, _ = q.Exec(ctx, `update github_repositories set full_name = $3, default_branch = coalesce(nullif($4, ''), default_branch), private = $5
		where installation_id = $1 and repo_id = $2 and removed_at is null`, installationID, repoID, r.FullName, r.DefaultBranch, r.Private)
}

// madeSecret makes the value of a secret the app asks for, as Import a Compose
// file makes it (compose.MakeSecret): APP_KEY as Laravel reads it, "base64:"
// and 32 random bytes (#1821), any other as 48 random letters and digits.
func madeSecret(name string) (string, error) {
	if name == "APP_KEY" {
		return compose.MakeSecret(compose.KindAppKey)
	}
	return compose.MakeSecret(compose.KindPassword)
}

// unreadable is the refusal when the repository can no longer be read.
func unreadable(repo string) error {
	return actions.Invalid("Stackstead can no longer read " + repo + ". Share it with the Stack-Stead app on GitHub, then try again.")
}

// apply takes a person's changes to the proposal, by part name: kept or
// left out, a database made plain, the port, memory, Dockerfile and folder.
func apply(p *Proposal, edits []Part) error {
	by := map[string]Part{}
	for _, e := range edits {
		by[e.Name] = e
	}
	for i := range p.Parts {
		x := &p.Parts[i]
		e, ok := by[x.Name]
		if !ok {
			continue
		}
		switch {
		case x.Kind == KindLeftOut && x.KeepAs != "" && e.Kind != KindLeftOut:
			// A service only in a profile, kept: made as it was read, a
			// database too, unless the person asks for a plain part (#1278).
			x.Kind, x.What = x.KeepAs, x.KeepWhat
			if x.Kind == KindDatabase && e.Kind == KindImage && x.Planned != nil {
				x.Kind, x.Image, x.Tag = KindImage, x.Planned.Image, x.Planned.Tag
			}
		case x.Kind == KindLeftOut && e.Kind != KindLeftOut && x.Planned != nil && x.Planned.Build != nil:
			// A proxy built from the repository, kept: built again.
			x.Kind, x.Dockerfile, x.Context, x.Target = KindBuild, x.Planned.Build.Dockerfile, x.Planned.Build.Context, x.Planned.Build.Target
		case x.Kind == KindLeftOut && e.Kind != KindLeftOut && x.Planned != nil:
			x.Kind, x.Image, x.Tag = KindImage, x.Planned.Image, x.Planned.Tag
		case x.Kind != KindLeftOut && e.Kind == KindLeftOut:
			x.Kind = KindLeftOut
		case x.Kind == KindDatabase && e.Kind == KindImage && x.Planned != nil:
			x.Kind, x.Image, x.Tag = KindImage, x.Planned.Image, x.Planned.Tag
		}
		if e.Port > 0 && e.Port < 65536 && e.Port != x.Port {
			// The health check moves with the port it was made for.
			if x.Health != nil && x.Health.Kind == "http" && (x.Health.Port == x.Port || x.Health.Port == 0) {
				x.Health.Port = e.Port
			}
			x.Port = e.Port
		}
		if x.Health == nil && x.Kind == KindBuild {
			x.Health = fillHealth(nil, x.Port)
		}
		if e.MemoryMB >= 32 && e.MemoryMB <= 64*1024 {
			x.MemoryMB = e.MemoryMB
		}
		if x.Kind == KindBuild && e.Dockerfile != "" {
			for _, s := range []string{e.Dockerfile, e.Context} {
				if c := path.Clean("/" + s); strings.Contains(s, "..") || c == "/" && s != "." && s != "" {
					return actions.Invalid("Give the Dockerfile and its folder as paths inside the repository, for example app/Dockerfile and app.")
				}
			}
			x.Dockerfile, x.Context = path.Clean(e.Dockerfile), path.Clean(e.Context)
		}
		if e.Public && x.Port == 0 && x.Kind == KindBuild {
			return actions.Invalid("Say which port " + x.Name + " answers on.")
		}
		x.Public = e.Public && x.Port > 0 && x.Kind != KindDatabase && x.Kind != KindLeftOut
	}
	// A database made a plain part is not healthy before the parts start:
	// what waited for it in the Compose file waits for it again (#881 review).
	plain := map[string]bool{}
	for _, x := range p.Parts {
		if x.Kind == KindImage {
			plain[x.Name] = true
		}
	}
	for i := range p.Parts {
		x := &p.Parts[i]
		if x.Planned == nil || x.Kind == KindLeftOut {
			continue
		}
		for _, n := range x.Planned.WaitsForDatabases {
			if plain[n] && !slices.Contains(x.Planned.Settings.WaitFor, n) {
				planned := *x.Planned
				planned.Settings.WaitFor = append(slices.Clone(planned.Settings.WaitFor), n)
				x.Planned = &planned
			}
		}
	}
	return nil
}

// ImageReader reads an image's config from its registry for a workspace, with
// its saved logins (#192). nil reads nothing: a port is then asked for.
// platform is the processor of the server the app will run on
// ("linux/arm64"), or empty for any the image offers (#1924).
type ImageReader func(ctx context.Context, ws uuid.UUID, image, platform string) (registry.ImageConfig, error)

// RegisterActions adds app.create and app.note_done. r reads repositories
// as the GitHub App; images, when given, reads an image's registry for an app
// made from an image.
func RegisterActions(reg *actions.Registry, box *secrets.Box, r Reader, images ...ImageReader) {
	var image ImageReader
	if len(images) > 0 {
		image = images[0]
	}
	registerMailOffer(reg)
	registerNotes(reg)
	registerCancelNew(reg)
	reg.Register(actions.Definition{
		Name: "app.note_done", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID   uuid.UUID
				Done bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var text string
			err := tx.QueryRow(ctx, `update project_notes n set done_at = case when $3 then now() else null end
				from projects p where p.id = n.project_id and p.workspace_id = $1 and n.id = $2 and n.kind = 'todo' returning n.text`,
				c.WorkspaceID, in.ID, in.Done).Scan(&text)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			summary := "Ticked off: " + text
			if !in.Done {
				summary = "Put back on the To do: " + text
			}
			return actions.Result{Activity: activity.Entry{Summary: summary, TargetKind: "project-note", TargetID: in.ID.String()}}, nil
		},
	})
	reg.Register(actions.Definition{
		// Making a project and the databases Stackstead runs is an admin's.
		Name: "app.create", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in CreateInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			return create(ctx, tx, box, r, image, c, in)
		},
	})
}

// Note is one item of an app's To do, or one of its exceptions.
type Note struct {
	ID     uuid.UUID  `json:"id"`
	Kind   string     `json:"kind"`
	Text   string     `json:"text"`
	DoneAt *time.Time `json:"doneAt"`
}

// Notes lists a project's To do and exceptions, oldest first.
func Notes(ctx context.Context, q db.Querier, ws, project uuid.UUID) ([]Note, error) {
	rows, err := q.Query(ctx, `select n.id, n.kind, n.text, n.done_at from project_notes n join projects p on p.id = n.project_id
		where p.workspace_id = $1 and p.id = $2 order by n.created_at, n.id`, ws, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Note, error) {
		var n Note
		return n, r.Scan(&n.ID, &n.Kind, &n.Text, &n.DoneAt)
	})
}

func create(ctx context.Context, tx pgx.Tx, box *secrets.Box, r Reader, images ImageReader, c actions.Call, in CreateInput) (actions.Result, error) {
	var p Proposal
	var err error
	changed := "The repository changed since it was read. Read it again, then deploy."
	if in.Source != nil {
		// An image or a pasted file: read again here, from what was sent,
		// whatever the page was shown. No repository is named with it.
		if in.Repo != (Repo{}) {
			return actions.Result{}, actions.Invalid("Choose a repository, or an image or a Compose file, not both.")
		}
		var look ImageLook
		if images != nil {
			// Read for the processor of the server the app was given (#1924).
			platform, err := ServerPlatform(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			look = func(ctx context.Context, image string) (registry.ImageConfig, error) {
				return images(ctx, c.WorkspaceID, image, platform)
			}
		}
		if p, err = ReadSource(ctx, *in.Source, look); err != nil {
			return actions.Result{}, err
		}
		changed = "The file changed since it was read. Read it again, then deploy."
		// Refused exactly when the proposal says canMake is false (#1925), on a
		// server the proposal says it fits: one the image is not built for is
		// shown as not fitting (#1955).
		if !p.CanMake {
			return actions.Result{}, actions.Invalid(p.CantMakeWhy)
		}
		if in.Source.Kind == SourceImage {
			changed = "The image changed since it was read. Read it again, then deploy."
		}
	} else {
		// The repository must be one GitHub shares with this workspace; its
		// name and branch are as GitHub last told us, never as the page says.
		repo, err := SharedRepo(ctx, tx, c.WorkspaceID, in.Repo.InstallationID, in.Repo.ID)
		if err != nil {
			return actions.Result{}, err
		}
		// The Compose file the person chose is read again (#1127).
		repo.ComposeFile = in.Repo.ComposeFile
		in.Repo = repo
		p, err = Read(ctx, r, in.Repo)
		if err != nil {
			if errors.Is(err, github.ErrAccessRemoved) || github.IsNotFound(err) {
				return actions.Result{}, unreadable(in.Repo.FullName)
			}
			return actions.Result{}, fmt.Errorf("reading %s: %w", in.Repo.FullName, err)
		}
	}
	// The page sends the parts it was shown; one the repository no longer
	// has means it changed in between, and what would be made is not what
	// the person saw.
	for _, e := range in.Parts {
		if !taken(p.Parts, e.Name) {
			return actions.Result{}, actions.Invalid(changed)
		}
	}
	release := releaseToSave(p, in.ReleaseStep)
	leftOut := map[string]bool{}
	for _, x := range p.Parts {
		// A service only in a profile is no exception when kept (#1278).
		if x.Kind == KindLeftOut && x.KeepAs == "" {
			leftOut[x.Name] = true
		}
	}
	if err := apply(&p, in.Parts); err != nil {
		return actions.Result{}, err
	}
	// A file mounted from beside the Compose file is needed to start the
	// part that mounts it, once the person's choices are applied (#715).
	if need := needed(p.needAll, p.Parts); len(need) > 0 {
		f := need[0]
		return actions.Result{}, actions.Invalid(f.Path + " is mounted by " + f.Service + " and has not been pasted. Paste it, then deploy.")
	}
	// No part kept: an app with nothing in it is not made (#1686).
	if !slices.ContainsFunc(p.Parts, func(x Part) bool { return x.Kind != KindLeftOut }) && in.Source != nil {
		return actions.Result{}, actions.Invalid("There is nothing to make: every service in the file is left out. Keep one, or use GitHub for the ones that build from source.")
	}
	if !slices.ContainsFunc(p.Parts, func(x Part) bool { return x.Kind != KindLeftOut }) {
		msg := "There is nothing to make: " + in.Repo.FullName + " has no app code and no Compose file was read. Choose a Compose file, or use Import a Compose file."
		// The Railpack part offered left out: keeping it is a way on (#1716).
		for _, x := range p.Parts {
			if x.Kind == KindLeftOut && x.KeepAs == KindBuild && x.Builder == "railpack" && len(x.Profiles) == 0 {
				msg = "There is nothing to make: " + in.Repo.FullName + " has no app code Stackstead knows. Choose a Compose file, keep " + x.Name + " to try a Railpack build, or use Import a Compose file."
			}
		}
		return actions.Result{}, actions.Invalid(msg)
	}
	// An image whose port could not be read has none until the person says
	// it: no port is ever guessed (#192).
	if p.NeedPort {
		for _, x := range p.Parts {
			if x.Kind == KindImage && x.Port == 0 {
				return actions.Result{}, actions.Invalid("Say which port " + x.Name + " answers on.")
			}
		}
	}
	// A kept part in a profile needs what it names kept too (#1278).
	for _, x := range p.Parts {
		if x.KeepAs == "" || x.Kind == KindLeftOut {
			continue
		}
		for _, n := range x.Needs {
			for _, y := range p.Parts {
				if y.Name == n && y.Kind == KindLeftOut && y.KeepAs != "" {
					return actions.Result{}, actions.Invalid(x.Name + " needs " + n + ", which is only in a profile too. Keep " + n + " as well.")
				}
			}
		}
	}
	// The release step the person accepted; a service left out for it is
	// made after all when that step is not saved (#1195), whatever the page
	// sent for it: its migrations must still run. It is no exception.
	keepReleasePart(&p, release)
	if p.releasePart != "" {
		delete(leftOut, p.releasePart) // kept here or on its card, it is no proxy
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = p.Name
	}
	for i, v := range p.Vars {
		if v.State != VarNeed || strings.TrimSpace(in.Values[v.Name]) != "" {
			continue
		}
		// Required by a profiled part that is kept (#1278); with none kept,
		// a value left empty stays empty.
		for _, n := range v.RequiredFor {
			for _, x := range p.Parts {
				if x.Name == n && x.Kind != KindLeftOut {
					v.Required = true
				}
			}
		}
		if v.emptyUnlessKept && !v.Required {
			p.Vars[i].State = VarEmpty
			continue
		}
		// Left empty on purpose (#810): made like Stackstead's own "left empty".
		if slices.Contains(in.Empty, v.Name) && !v.Required {
			p.Vars[i].State = VarEmpty
			continue
		}
		if v.Required {
			return actions.Result{}, actions.Invalid(v.Name + " is required by the Compose file, so " + name + " cannot start without it. Give it a value.")
		}
		return actions.Result{}, actions.Invalid(v.Name + " needs a value before " + name + " can be deployed, or choose Leave it empty.")
	}
	var taken bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from projects where workspace_id = $1 and lower(name) = lower($2))`, c.WorkspaceID, name).Scan(&taken); err != nil {
		return actions.Result{}, err
	}
	if taken {
		return actions.Result{}, actions.Invalid("There is already an app called " + name + ". Call this one " + name + " 2, or open the one you have.")
	}
	var serverName string
	if err := tx.QueryRow(ctx, `select name from servers where workspace_id = $1 and id = $2 and removed_at is null`, c.WorkspaceID, in.ServerID).Scan(&serverName); err != nil {
		return actions.Result{}, actions.Invalid("Choose a server for " + name + " to run on.")
	}
	projectID, envID, groupID := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	// The release step runs once per deploy, after the databases start and
	// before the app's parts (#1195): the one the person accepted.
	var releaseCmd any
	releaseIn := ""
	if len(release) > 0 {
		releaseCmd = release
		// It runs in the image of the part whose folder proposed it (#1267).
		// Left out, it stays named: each deploy says it runs in another
		// part's image rather than doing so silently (#1276 review).
		releaseIn = p.ReleaseIn
	}
	from := in.Repo.FullName
	if in.Source != nil {
		from = fromSource(*in.Source)
	}
	branch := in.Repo.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into projects (id, workspace_id, name) values ($1, $2, $3)`, []any{projectID, c.WorkspaceID, name}},
		{`insert into environments (id, workspace_id, project_id, name, server_id, git_branch) values ($1, $2, $3, 'production', $4, $5)`,
			[]any{envID, c.WorkspaceID, projectID, in.ServerID, branch}},
		{`insert into deploy_groups (id, workspace_id, environment_id, name, release_command, release_part) values ($1, $2, $3, $4, $5, nullif($6, ''))`,
			[]any{groupID, c.WorkspaceID, envID, strings.ToLower(name), releaseCmd, releaseIn}},
	} {
		if _, err := tx.Exec(ctx, q.sql, q.args...); err != nil {
			return actions.Result{}, err
		}
	}
	env, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, envID)
	if err != nil {
		return actions.Result{}, err
	}
	ids := map[string]uuid.UUID{}
	_, same := sharedVars(p)
	shared := map[string]compose.PlannedVar{}
	for _, n := range in.Share {
		if v, ok := same[n]; ok {
			shared[n] = v
		}
	}
	var made []string
	dbIDs := []uuid.UUID{}
	// looking are the databases held while Stackstead looks on the server for
	// data an earlier run of the stack left, linked or not: Add app waits for
	// each look before the first deploy, which a held database refuses (#1704).
	looking := []uuid.UUID{}
	for _, x := range p.Parts {
		if x.Kind == KindLeftOut {
			continue
		}
		var id uuid.UUID
		switch x.Kind {
		case KindDatabase:
			d := databases.Settings{Engine: x.Engine, Version: x.Version}
			// A Compose file's own Redis memory and saving are kept (#1987).
			if databases.RedisLike(x.Engine) && x.Planned != nil {
				d.Redis = databases.RedisFromCommand(x.Planned.Settings.Command)
			}
			id, err = databases.Create(ctx, tx, box, c.WorkspaceID, env, x.Name, d)
			if err == nil {
				_, err = tx.Exec(ctx, `update services set settings = jsonb_set(settings, '{memoryBytes}', to_jsonb($2::bigint)) where id = $1`, id, int64(x.MemoryMB)<<20)
			}
			// A renamed service's old name still reaches it (#1919).
			if err == nil && x.Planned != nil && len(x.Planned.Settings.Aliases) > 0 {
				if err = services.NamesFree(ctx, tx, envID, id, x.Planned.Settings.Aliases); err == nil {
					names, _ := json.Marshal(x.Planned.Settings.Aliases)
					_, err = tx.Exec(ctx, `update services set settings = jsonb_set(settings, '{aliases}', $2::jsonb) where id = $1`, id, names)
				}
			}
		default:
			ps := partService(x, p)
			ps.Vars = slices.DeleteFunc(ps.Vars, func(v compose.PlannedVar) bool { _, ok := shared[v.Name]; return ok })
			id, err = compose.CreateApp(ctx, tx, box, c.WorkspaceID, envID, ps)
			if err == nil && x.Kind == KindBuild {
				err = useGit(ctx, tx, id, in.Repo, x)
			}
		}
		if err != nil {
			return actions.Result{}, err
		}
		ids[x.Name] = id
		made = append(made, x.Name)
		// Databases deploy on their own, once: a push redeploys the group,
		// and a database restarted on every push would drop the app's data
		// connections (and the platform keeps databases out of groups).
		if x.Kind == KindDatabase {
			dbIDs = append(dbIDs, id)
			continue
		}
		if _, err := tx.Exec(ctx, `update services set group_id = $2 where id = $1`, id, groupID); err != nil {
			return actions.Result{}, err
		}
	}
	// An app from an image follows its tag's line, a new version in it
	// deployed by itself, as the page said it would (#192). Only one image
	// is watched: a group follows one repository.
	if in.Source != nil && in.Source.Kind == SourceImage && p.Watch != nil && (in.Watch == nil || *in.Watch) {
		for _, x := range p.Parts {
			if x.Kind == KindImage && x.Planned != nil && ids[x.Name] != uuid.Nil {
				if _, err := tx.Exec(ctx, `update deploy_groups set image_repo = $2, watch_pattern = $3, watch_every = interval '1 hour', watch_last = null, watch_checked_at = null where id = $1`,
					groupID, x.Planned.Image, p.Watch.Pattern); err != nil {
					return actions.Result{}, err
				}
				break
			}
		}
	}
	// Apps reach the databases Stackstead runs through links, which fill in
	// DATABASE_URL and REDIS_URL.
	linked := map[uuid.UUID]bool{}
	for _, x := range p.Parts {
		if x.Kind != KindBuild && x.Kind != KindImage {
			continue
		}
		for _, y := range p.Parts {
			// As the file says (depends_on); a part built here with no
			// depends_on at all reaches every database.
			reaches := contains(x.DependsOn, y.Name) || len(x.DependsOn) == 0 && x.Kind == KindBuild
			if y.Kind == KindDatabase && ids[y.Name] != uuid.Nil && reaches {
				if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2) on conflict do nothing`, ids[y.Name], ids[x.Name]); err != nil {
					return actions.Result{}, err
				}
				linked[ids[y.Name]] = true
			}
		}
	}
	// A MariaDB or MySQL one: the apps that reach it or whose variables
	// name it are linked, and it and they wait for the look for data an
	// earlier run of the stack left on the server (decision 0020 section 7).
	for _, y := range p.Parts {
		if y.Kind != KindDatabase || y.MySQL == nil || ids[y.Name] == uuid.Nil {
			continue
		}
		apps := map[uuid.UUID]string{}
		for _, x := range p.Parts {
			if x.Kind != KindBuild && x.Kind != KindImage || ids[x.Name] == uuid.Nil {
				continue
			}
			vars := map[string]string{}
			if x.Planned != nil {
				for _, v := range x.Planned.Vars {
					vars[v.Name] = v.Value
				}
			}
			drop, named := databases.MySQLAppVars(vars, y.Name)
			reaches := contains(x.DependsOn, y.Name) || len(x.DependsOn) == 0 && x.Kind == KindBuild
			if len(drop) == 0 && !reaches {
				continue
			}
			if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2) on conflict do nothing`, ids[y.Name], ids[x.Name]); err != nil {
				return actions.Result{}, err
			}
			linked[ids[y.Name]] = true
			apps[ids[x.Name]] = cmp.Or(named, y.MySQL.Database)
			if databases.NamesWordPress(drop) {
				if err := databases.MarkWordPressNames(ctx, tx, ids[y.Name], ids[x.Name]); err != nil {
					return actions.Result{}, err
				}
			}
			if databases.NamesLaravel(drop) {
				if err := databases.MarkLaravelNames(ctx, tx, ids[y.Name], ids[x.Name]); err != nil {
					return actions.Result{}, err
				}
			}
		}
		// Parts that name the same database are one program: they share it (#2010).
		if err := databases.ShareNamed(ctx, tx, ids[y.Name], apps); err != nil {
			return actions.Result{}, err
		}
		src := databases.ImportSource{Engine: y.Engine, Line: y.Version, Moving: y.MySQL.Moving, DataVolume: y.MySQL.DataVolume, Project: p.project, Database: y.MySQL.Database}
		if err := databases.QueueImport(ctx, tx, c.WorkspaceID, ids[y.Name], src, apps, c.Actor.Label); err != nil {
			return actions.Result{}, err
		}
		looking = append(looking, ids[y.Name])
	}
	// A ClickHouse one (#715): the parts that reach it or whose addresses
	// name it are linked, each with its own user; parts that name the same
	// database share it, as Countlytics's jobs and web do. It starts empty:
	// moving data from a ClickHouse run before is a later step.
	for _, y := range p.Parts {
		if y.Kind != KindDatabase || y.Engine != proto.EngineClickHouse || ids[y.Name] == uuid.Nil {
			continue
		}
		apps := map[uuid.UUID]string{}
		for _, x := range p.Parts {
			if x.Kind != KindBuild && x.Kind != KindImage || ids[x.Name] == uuid.Nil {
				continue
			}
			vars := map[string]string{}
			if x.Planned != nil {
				for _, v := range x.Planned.Vars {
					vars[v.Name] = v.Value
				}
			}
			drop, named := databases.ClickHouseAppVars(vars, y.Name)
			reaches := contains(x.DependsOn, y.Name) || len(x.DependsOn) == 0 && x.Kind == KindBuild
			if len(drop) == 0 && !reaches {
				continue
			}
			if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2) on conflict do nothing`, ids[y.Name], ids[x.Name]); err != nil {
				return actions.Result{}, err
			}
			linked[ids[y.Name]] = true
			apps[ids[x.Name]] = named
		}
		if err := databases.ShareNamed(ctx, tx, ids[y.Name], apps); err != nil {
			return actions.Result{}, err
		}
	}
	// A linked database is started by the app's first deploy, which takes a
	// new linked database along (#977). Started on its own as well, the two
	// deploys overlapped and the app's was refused ("A deploy of postgres is
	// already running"). Only a database no part reaches is started alone.
	dbIDs = slices.DeleteFunc(dbIDs, func(id uuid.UUID) bool { return linked[id] })
	if err := setVars(ctx, tx, box, c.WorkspaceID, envID, p, in.Values, ids, shared); err != nil {
		return actions.Result{}, err
	}
	// The app standard: the app's To do, and what it keeps that is not the
	// Stackstead way.
	// An exception names its part, so the app's map can flag it.
	notes := [][3]string{}
	for _, t := range p.Todo {
		notes = append(notes, [3]string{"todo", t, ""})
	}
	for _, x := range p.Parts {
		if leftOut[x.Name] && x.Kind != KindLeftOut {
			notes = append(notes, [3]string{"exception", "Runs its own " + x.Name + " in front of the app, not the Stackstead way: Stackstead's proxy does that job.", x.Name})
		}
	}
	for _, n := range notes {
		if _, err := tx.Exec(ctx, `insert into project_notes (id, project_id, kind, text, part) values ($1, $2, $3, $4, $5)`,
			uuid.Must(uuid.NewV7()), projectID, n[0], n[1], n[2]); err != nil {
			return actions.Result{}, err
		}
	}
	svcIDs := make([]uuid.UUID, 0, len(made))
	for _, n := range made {
		svcIDs = append(svcIDs, ids[n])
	}
	return actions.Result{
		Output: map[string]any{"projectId": projectID, "environmentId": envID, "groupId": groupID, "serviceIds": svcIDs, "databaseIds": dbIDs, "looking": looking, "services": ids},
		Activity: activity.Entry{Summary: "Added the app " + name + " from " + from + " on " + serverName + ": " + strings.Join(made, ", "),
			TargetKind: "project", TargetID: projectID.String()},
	}, nil
}

// partService is the service a part becomes: the planner's, with the
// person's port and memory.
// partService is the service a part becomes: the planner's, with the
// person's port and memory. Its own Compose values stay (they win over the
// environment's); a copy that only points at its own name is dropped, so
// the environment's value or a link's address is what it reads, and the
// names Stackstead fills or leaves empty are not required of it.
func partService(x Part, p Proposal) compose.PlannedService {
	ps := compose.PlannedService{Name: x.Name, Image: x.Image, Tag: x.Tag, Settings: services.Defaults()}
	if x.Planned != nil {
		ps = *x.Planned
		ps.Name = x.Name
	}
	// Engines Stackstead runs here: the link fills their addresses.
	runs := map[string]bool{}
	for _, y := range p.Parts {
		if y.Kind == KindDatabase {
			runs[family(y.Engine)] = true
		}
	}
	// A MariaDB or MySQL Stackstead runs: each family of the app's own
	// names of which one names it goes, and the link fills it.
	vars := map[string]string{}
	for _, v := range ps.Vars {
		vars[v.Name] = v.Value
	}
	var mysqlDrop []string
	for _, y := range p.Parts {
		if y.Kind == KindDatabase && proto.MySQLLike(y.Engine) {
			drop, _ := databases.MySQLAppVars(vars, y.Name)
			mysqlDrop = append(mysqlDrop, drop...)
		}
		if y.Kind == KindDatabase && y.Engine == proto.EngineClickHouse {
			drop, _ := databases.ClickHouseAppVars(vars, y.Name)
			mysqlDrop = append(mysqlDrop, drop...)
		}
	}
	var keep []compose.PlannedVar
	for _, v := range ps.Vars {
		if slices.Contains(mysqlDrop, v.Name) {
			continue
		}
		if v.Value == "${"+v.Name+"}" || v.Value == "$"+v.Name {
			continue
		}
		// A Compose file's own address of a database Stackstead runs (a
		// developer's postgresql://telema:telema@postgres/telema) would win
		// over the link's, with a user the database never has: "password
		// authentication failed for user telema" (owner's Telema test,
		// 2026-11-30). The link's address is what it reads.
		if runs["postgres"] && isDatabaseURL(v.Name, "postgres") || runs["redis"] && isDatabaseURL(v.Name, "redis") {
			continue
		}
		keep = append(keep, v)
	}
	ps.Vars = keep
	// The address of a part only in a profile is set only if it is kept;
	// left out, the name is to set (#1698).
	gone := map[string]bool{} // addresses Stackstead would set, of parts left out
	for n, owner := range ps.AddressIfKept {
		if !slices.ContainsFunc(p.Parts, func(y Part) bool { return y.Name == owner && y.Kind != KindLeftOut }) {
			ps.Settings.RequiredVars, gone[n] = append(ps.Settings.RequiredVars, n), true
		}
	}
	slices.Sort(ps.Settings.RequiredVars)
	ps.Settings.RequiredVars = slices.Compact(ps.Settings.RequiredVars)
	state := map[string]string{}
	for _, v := range p.Vars {
		state[v.Name] = v.State
	}
	var required []string
	for _, n := range ps.Settings.RequiredVars {
		if st := state[n]; st == VarNeed || st == VarDefault || st == "" || gone[n] {
			required = append(required, n)
		}
	}
	ps.Settings.RequiredVars = required
	if x.Kind == KindImage && ps.Image == "" {
		ps.Image, ps.Tag = x.Image, x.Tag
	}
	if x.Kind == KindBuild {
		// The image comes from the build; the registry side stays empty.
		ps.Image, ps.Tag = "", ""
	}
	ps.Settings.Port = 0
	if x.Public || x.Port > 0 && x.Kind != KindBuild {
		ps.Settings.Port = x.Port
	}
	if x.Kind == KindBuild && x.Port > 0 {
		ps.Settings.Port = x.Port
	}
	if x.Command != nil {
		// A command chosen here runs as written, not filled in (#1427).
		if !slices.Equal(x.Command, ps.Settings.Command) {
			ps.Settings.FillCommand, ps.Settings.CommandLine = false, ""
		}
		ps.Settings.Command = x.Command
	}
	before := ps.Settings
	ps.Settings.MemoryBytes = int64(x.MemoryMB) << 20
	if x.Health != nil {
		h := *x.Health
		h.Timeout = ps.Settings.Health.Timeout
		ps.Settings.Health = h
	}
	// A memory or health check chosen here is what runs, not the file's
	// variable (#1236). The file's own value, in whole MB, is the same one.
	if x.Planned != nil && int64(x.MemoryMB)<<20 == x.Planned.Settings.MemoryBytes {
		before.MemoryBytes = ps.Settings.MemoryBytes
	}
	if len(before.FromVars) > 0 {
		before.FromVars = maps.Clone(before.FromVars)
		ps.Settings.FromVars = before.FromVars
		ps.Settings.KeepFromVars(before)
	}
	return ps
}

// useGit makes the repository the source in use for a part built from it.
func useGit(ctx context.Context, tx pgx.Tx, id uuid.UUID, repo Repo, x Part) error {
	src := services.Source{Active: services.SourceGit, Git: services.GitSource{InstallationID: repo.InstallationID, RepoID: repo.ID, FullName: repo.FullName,
		Builder: x.Builder, Dockerfile: x.Dockerfile, Context: x.Context, Target: x.Target}}
	b, err := json.Marshal(src)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `update services set source = $2 where id = $1`, id, b)
	return err
}

// setVars sets the variables the proposal says Stackstead or the person
// fills, for the app parts it made.
func setVars(ctx context.Context, tx pgx.Tx, box *secrets.Box, ws, env uuid.UUID, p Proposal, values map[string]string, ids map[string]uuid.UUID, shared map[string]compose.PlannedVar) error {
	port := 0
	for _, x := range p.Parts {
		if x.Kind == KindBuild && x.Public && port == 0 && ids[x.Name] != uuid.Nil {
			port = x.Port
		}
	}
	// The values are the app's own parts': a part added beside them later
	// (New service) does not read them (review of #1221) unless it joins the
	// app's deploy group, which ForApp marks them for (#1244).
	var own []uuid.UUID
	for _, x := range p.Parts {
		if (x.Kind == KindBuild || x.Kind == KindImage) && ids[x.Name] != uuid.Nil {
			own = append(own, ids[x.Name])
		}
	}
	// A variable every part set the same, made one value for the app
	// (#1088): what the parts set, in place of the example's.
	for _, name := range slices.Sorted(maps.Keys(shared)) {
		v := shared[name]
		meta := variables.Meta{Version: 1, Secret: v.Secret || secretName(name), Expand: v.Expand, LimitedTo: own, ForApp: len(own) > 0}
		value := v.Value
		if typed := strings.TrimSpace(values[name]); typed != "" {
			// What the person typed on the page, sealed as any typed value.
			value, meta.Secret, meta.Expand = typed, true, false
		}
		if err := variables.Insert(ctx, tx, box, ws, env, nil, name, value, meta); err != nil {
			return err
		}
	}
	for _, v := range p.Vars {
		if _, ok := shared[v.Name]; ok {
			continue
		}
		var value string
		meta := variables.Meta{Version: 1, Secret: secretName(v.Name), LimitedTo: own, ForApp: len(own) > 0}
		alias, isAlias := dbAlias(v.Name, "postgres")
		if !isAlias {
			alias, isAlias = dbAlias(v.Name, "redis")
		}
		switch {
		case v.State == VarNeed:
			// What a person pastes is sealed: an address may carry a password.
			// A secret is kept exactly as pasted, ${ and $${ included: it is
			// never filled in, as variable.set never fills a new secret
			// (#1216). A reference is typed on the Variables page instead.
			value, meta.Secret = strings.TrimSpace(values[v.Name]), true
		case v.State == VarSet && v.Name == "PUBLIC_URL":
			continue // Stackstead fills it from the app's address
		case v.State == VarSet && isAlias && alias != v.Name:
			value, meta.Expand, meta.Secret = "${"+alias+"}", true, true
		case v.State == VarDefault:
			value, meta.FromExample = v.Value, true
		case v.State == VarSet && v.Name == "PORT" && port > 0:
			value = fmt.Sprint(port)
		case v.State == VarSet && v.made && strings.TrimSpace(values[v.Name]) != "":
			// A secret Stackstead would make, given by the person: theirs is
			// kept exactly as pasted (#1216, #1973).
			value, meta.Secret = strings.TrimSpace(values[v.Name]), true
		case v.State == VarSet && v.made:
			made, err := madeSecret(v.Name)
			if err != nil {
				return err
			}
			value, meta.Secret = made, true
		case v.State == VarSet && ownURLs[v.Name]:
			value, meta.Expand = "${PUBLIC_URL}", true
		default:
			continue // database addresses come from the links; empty and left out stay unset
		}
		// One value for the environment, which the app's own parts read.
		if err := variables.Insert(ctx, tx, box, ws, env, nil, v.Name, value, meta); err != nil {
			return err
		}
	}
	return nil
}

// fromSource says where an app from a source came from, for its Activity:
// "the image louislam/uptime-kuma:1" or "a pasted Compose file".
func fromSource(s Source) string {
	if s.Kind == SourceImage {
		ref, _, _, _, err := imageRef(s.Image)
		if err != nil {
			ref = s.Image
		}
		return "the image " + ref
	}
	return "a pasted Compose file"
}

// ServerPlatform is the platform ("linux/arm64") an app on server id runs
// on, as the server reported it, or empty when no server is chosen yet or it
// has not said (an image is then read for any platform it offers, #1924).
func ServerPlatform(ctx context.Context, q db.Querier, ws, id uuid.UUID) (string, error) {
	if id == uuid.Nil {
		return "", nil
	}
	var arch string
	err := q.QueryRow(ctx, `select coalesce(arch, '') from servers where workspace_id = $1 and id = $2 and removed_at is null`, ws, id).Scan(&arch)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil // create says "Choose a server"
	}
	if err != nil || arch == "" {
		return "", err
	}
	return "linux/" + arch, nil
}
