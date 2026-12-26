package airequests

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/danger"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/files"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// Environments and previews.

var environmentChanges = []Change{
	change(Change{Name: "copy_environment", Group: "Environments and previews", Label: "Create a copy, such as staging",
		About: "Copy an app's environment to a new one, such as staging, on the same server or another. Its databases start empty; nothing runs until it is deployed."}, copyEnvironment),
	change(Change{Name: "set_branch", Group: "Environments and previews", Label: "Change its branch",
		About: "Change the Git branch an environment follows. The next push to it deploys."}, setBranch),
	change(Change{Name: "decide_preview", Group: "Environments and previews", Label: "Allow or decline a preview",
		About: "Allow or decline the preview of a pull request that waits for an admin, at the commit it is at now."}, decidePreview),
}

type copyEnvironmentInput struct {
	AppInput
	Name   string `json:"name" jsonschema:"the new environment's name, such as staging"`
	Server string `json:"server,omitempty" jsonschema:"the server it runs on; the same one when left out"`
}

func copyEnvironment(ctx context.Context, p *Plan, in copyEnvironmentInput) error {
	e, err := p.env(ctx, in.AppInput)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return actions.Invalid("Name the new environment.")
	}
	var there bool
	if err := p.tx.QueryRow(ctx, `select exists (select 1 from environments where project_id = $1 and lower(name) = lower($2))`, e.ProjectID, name).Scan(&there); err != nil {
		return err
	}
	if there {
		return already("%s has an environment called %s.", e.App, name)
	}
	srv := server{ID: e.ServerID}
	if in.Server != "" {
		if srv, err = p.server(ctx, in.Server); err != nil {
			return err
		}
	} else if err := p.tx.QueryRow(ctx, `select name from servers where id = $1`, e.ServerID).Scan(&srv.Name); err != nil {
		return err
	}
	p.title("Copy %s to %s", e.where(), name)
	p.row("New environment", "", name+", a copy of "+e.Name)
	p.row("Server", "", srv.Name)
	p.effect(e.where() + " is not touched. The copy's databases start empty, and it runs once it is deployed.")
	p.step("Make "+name, "environment.copy", map[string]any{"fromEnvironmentId": e.ID, "name": name, "serverId": srv.ID}, "", nil)
	return nil
}

type branchInput struct {
	AppInput
	Branch string `json:"branch" jsonschema:"the branch to follow"`
}

func setBranch(ctx context.Context, p *Plan, in branchInput) error {
	e, err := p.env(ctx, in.AppInput)
	if err != nil {
		return err
	}
	b := strings.TrimSpace(in.Branch)
	if b == "" {
		return actions.Invalid("Name the branch.")
	}
	if b == e.Branch {
		return already("%s follows %s.", e.where(), b)
	}
	p.title("Have %s follow %s", e.where(), b)
	p.row("Branch", e.Branch, b)
	p.effect("Nothing is deployed now. The next push to " + b + " deploys.")
	p.step("Change the branch", "environment.set_branch", map[string]any{"environmentId": e.ID, "branch": b}, "Follow "+e.Branch+" again",
		back("Follow "+e.Branch+" again", "environment.set_branch", map[string]any{"environmentId": e.ID, "branch": e.Branch}))
	return nil
}

type previewInput struct {
	App         string `json:"app" jsonschema:"the app's name or id"`
	PullRequest int    `json:"pullRequest" jsonschema:"the pull request's number"`
	Allow       bool   `json:"allow" jsonschema:"true to allow its preview, false to decline"`
}

func decidePreview(ctx context.Context, p *Plan, in previewInput) error {
	e, err := p.env(ctx, AppInput{App: in.App})
	if err != nil {
		return err
	}
	list, err := previews.List(ctx, p.tx, p.call.WorkspaceID, e.ProjectID)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(list, func(x previews.Preview) bool { return x.Number == in.PullRequest })
	if i < 0 {
		return actions.Invalid(e.App + " has no preview of pull request #" + strconv.Itoa(in.PullRequest) + ".")
	}
	x := list[i]
	n := "#" + strconv.Itoa(x.Number)
	body := map[string]any{"previewId": x.ID, "sha": x.HeadSHA}
	if in.Allow {
		p.title("Allow a preview of %s on %s", n, e.App)
		p.row("Pull request "+n, "", x.Title+", by "+x.Author)
		p.row("Commit", "", shortTag(x.HeadSHA))
		p.careful("Code from outside your team runs on your server. It gets none of your variables or secrets.")
		p.step("Allow the preview", "preview.allow", body, "", nil)
		return nil
	}
	p.title("Decline a preview of %s on %s", n, e.App)
	p.row("Pull request "+n, "", x.Title+", by "+x.Author)
	p.step("Decline the preview", "preview.decline", body, "", nil)
	return nil
}

// Servers and alerts.

var serverChanges = []Change{
	change(Change{Name: "set_server", Group: "Servers and alerts", Label: "Rename a server or change its build limits",
		About: "Change a server's name, or the memory (MB) and CPUs builds may use on it."}, setServer),
	change(Change{Name: "set_uptime_check", Group: "Servers and alerts", Label: "Change an uptime check",
		About: "Change the path an address's uptime check asks for, and a word the page must have."}, setUptime),
	change(Change{Name: "snooze_alert", Group: "Servers and alerts", Label: "Snooze or mute an alert",
		About: "Snooze an open alert (1h, 1d, or resolved for until it resolves), or mute its rule for that app or server (mute). Give the alert's id from list_alerts."}, snoozeAlert),
}

type server struct {
	ID   uuid.UUID
	Name string
}

// server finds a server by name or id.
func (p *Plan) server(ctx context.Context, name string) (server, error) {
	if err := p.everything(ctx); err != nil {
		return server{}, err
	}
	rows, err := p.tx.Query(ctx, `select id, name from servers where workspace_id = $1 and removed_at is null order by lower(name)`, p.call.WorkspaceID)
	if err != nil {
		return server{}, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (server, error) {
		var s server
		return s, r.Scan(&s.ID, &s.Name)
	})
	if err != nil {
		return server{}, err
	}
	var names []string
	for _, s := range list {
		if strings.EqualFold(s.Name, strings.TrimSpace(name)) || s.ID.String() == name {
			return s, nil
		}
		names = append(names, s.Name)
	}
	return server{}, actions.Invalid("The servers are " + words(names) + ". Name one of them.")
}

type setServerInput struct {
	Server        string   `json:"server" jsonschema:"the server's name"`
	Name          string   `json:"name,omitempty" jsonschema:"its new name"`
	BuildMemoryMB *int64   `json:"buildMemoryMb,omitempty" jsonschema:"the memory builds may use, in MB"`
	BuildCPU      *float64 `json:"buildCpu,omitempty" jsonschema:"the CPUs builds may use"`
}

func setServer(ctx context.Context, p *Plan, in setServerInput) error {
	s, err := p.server(ctx, in.Server)
	if err != nil {
		return err
	}
	n := len(p.Steps)
	if x := strings.TrimSpace(in.Name); x != "" && x != s.Name {
		p.row("Name", s.Name, x)
		p.step("Rename it", "server.rename", map[string]any{"serverId": s.ID, "name": x}, "Name it "+s.Name+" again",
			back("Name it "+s.Name+" again", "server.rename", map[string]any{"serverId": s.ID, "name": s.Name}))
	}
	if in.BuildMemoryMB != nil || in.BuildCPU != nil {
		now, err := buildLimits(ctx, p.tx, p.call.WorkspaceID, s.ID)
		if err != nil {
			return err
		}
		set, was := map[string]any{"serverId": s.ID}, map[string]any{"serverId": s.ID}
		if in.BuildMemoryMB != nil && *in.BuildMemoryMB<<20 != now.MemoryBytes {
			p.row("Memory for builds", size(now.MemoryBytes), size(*in.BuildMemoryMB<<20))
			set["memoryBytes"], was["memoryBytes"] = *in.BuildMemoryMB<<20, now.MemoryBytes
		}
		if in.BuildCPU != nil && *in.BuildCPU != now.CPU {
			p.row("CPUs for builds", cores(now.CPU), cores(*in.BuildCPU))
			set["cpu"], was["cpu"] = *in.BuildCPU, now.CPU
		}
		if len(set) > 1 {
			p.effect("The next builds use it.")
			p.step("Save the build limits", "server.set_build_limits", set, "Put the build limits back", back("Put the build limits back", "server.set_build_limits", was))
		}
	}
	if len(p.Steps) == n {
		return already("%s is set that way.", s.Name)
	}
	p.title("Change the server %s", s.Name)
	return nil
}

type uptimeInput struct {
	Address string  `json:"address" jsonschema:"the address, as the app has it"`
	Path    string  `json:"path,omitempty" jsonschema:"the path to ask for, such as /health"`
	Word    *string `json:"word,omitempty" jsonschema:"a word the page must have; empty for none"`
}

func setUptime(ctx context.Context, p *Plan, in uptimeInput) error {
	host := strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(in.Address), "https://"), "/")
	var id, svc, project uuid.UUID
	var address, path, word, env string
	err := p.tx.QueryRow(ctx, `select c.id, c.address, c.path, c.word, c.service_id, e.project_id, e.name from uptime_checks c
		join services s on s.id = c.service_id join environments e on e.id = s.environment_id
		where c.workspace_id = $1 and (c.address = $2 or c.address = 'https://' || $2)`, p.call.WorkspaceID, host).Scan(&id, &address, &path, &word, &svc, &project, &env)
	if errors.Is(err, pgx.ErrNoRows) {
		return actions.Invalid("There is no uptime check of " + host + ".")
	}
	if err != nil {
		return err
	}
	if _, err := p.part(ctx, PartInput{App: project.String(), Environment: env, Part: svc.String()}); err != nil {
		return err
	}
	toPath, toWord := path, word
	if x := strings.TrimSpace(in.Path); x != "" {
		toPath = x
	}
	if in.Word != nil {
		toWord = strings.TrimSpace(*in.Word)
	}
	if toPath == path && toWord == word {
		return already("The check of %s is set that way.", host)
	}
	none := func(s string) string {
		if s == "" {
			return "None"
		}
		return s
	}
	p.title("Change the uptime check of %s", host)
	if toPath != path {
		p.row("Page it asks for", path, toPath)
	}
	if toWord != word {
		p.row("Word it looks for", none(word), none(toWord))
	}
	p.step("Save the check", "uptime.check.set", map[string]any{"id": id, "path": toPath, "word": toWord}, "Put the check back",
		back("Put the check back", "uptime.check.set", map[string]any{"id": id, "path": path, "word": word}))
	return nil
}

type snoozeInput struct {
	Alert string `json:"alert" jsonschema:"the alert's id, from list_alerts"`
	Until string `json:"until" jsonschema:"1h, 1d, resolved, or mute to turn its rule off for that app or server"`
}

func snoozeAlert(ctx context.Context, p *Plan, in snoozeInput) error {
	id, err := uuid.Parse(strings.TrimSpace(in.Alert))
	if err != nil {
		return actions.Invalid("alert is the alert's id, from list_alerts.")
	}
	var kind, title, subjectKind string
	var subject uuid.UUID
	err = p.tx.QueryRow(ctx, `select kind, title, subject_kind, subject_id from alerts where id = $1 and workspace_id = $2 and state = 'open'`, id, p.call.WorkspaceID).Scan(&kind, &title, &subjectKind, &subject)
	if errors.Is(err, pgx.ErrNoRows) {
		return already("That alert is not open.")
	}
	if err != nil {
		return err
	}
	if subjectKind == "service" {
		// Seen only when the part is.
		s, err := services.Get(ctx, p.tx, p.call.Actor, p.call.WorkspaceID, subject)
		if err != nil {
			return err
		}
		if _, err := p.part(ctx, PartInput{App: s.ProjectID.String(), Environment: envName(ctx, p.tx, s.EnvironmentID), Part: s.ID.String()}); err != nil {
			return err
		}
	} else if err := p.everything(ctx); err != nil {
		return err
	}
	if in.Until == "mute" {
		p.title("Mute the alert “%s”", title)
		p.row(title, "Tells you", "Muted for this app or server")
		p.careful("You are not told of this problem again until someone turns it back on.")
		body := map[string]any{"kind": kind, "subjectId": subject}
		p.step("Mute it", "alert.mute", body, "Turn it back on", back("Turn it back on", "alert.unmute", body))
		return nil
	}
	how := map[string]string{"1h": "for an hour", "1d": "for a day", "resolved": "until it resolves"}[in.Until]
	if how == "" {
		return actions.Invalid("until is 1h, 1d, resolved or mute.")
	}
	p.title("Snooze the alert “%s” %s", title, how)
	p.row(title, "Tells you", "Quiet "+how)
	p.step("Snooze it", "alert.snooze", map[string]any{"id": id, "until": in.Until}, "", nil)
	return nil
}

func envName(ctx context.Context, tx pgx.Tx, id uuid.UUID) string {
	var n string
	_ = tx.QueryRow(ctx, `select name from environments where id = $1`, id).Scan(&n)
	return n
}

// Moving in, files and commands.

var movingChanges = []Change{
	change(Change{Name: "import_compose", Group: "Moving in and files", Label: "Import a Compose file",
		About: "Add the services of a Compose file to an app's environment, databases as ones Stackstead runs. Nothing runs until it is deployed. For a new app use create_app."}, importCompose),
	change(Change{Name: "move_from_dokploy", Group: "Moving in and files", Label: "Move an app in from Dokploy",
		About: "Go on with a move from Dokploy that a person connected: copy its data (copy), or switch its services over (switch). Name the app as Dokploy does. Only owners approve these."}, moveFromDokploy),
	change(Change{Name: "write_file", Group: "Moving in and files", Label: "Upload a file",
		About: "Write a text file into one of a part's volumes. Set replace to overwrite one that is there."}, writeFile),
	change(Change{Name: "run_command", Group: "Moving in and files", Label: "Run a command inside an app", Off: true,
		Hint:  "You see the exact command before it runs.",
		About: "Run one shell command inside a running part, such as a migration or a cache clear, and read its output with get_request. It is refused when nothing would undo it, such as deleting data."}, runCommand),
}

type importComposeInput struct {
	AppInput
	Compose string `json:"compose" jsonschema:"the text of the Compose file"`
}

func importCompose(ctx context.Context, p *Plan, in importComposeInput) error {
	e, err := p.env(ctx, in.AppInput)
	if err != nil {
		return err
	}
	parts, dbs, err := readCompose(ctx, in.Compose)
	if err != nil {
		return err
	}
	list, err := services.InEnvironment(ctx, p.tx, p.call.WorkspaceID, e.ID)
	if err != nil {
		return err
	}
	for _, n := range parts {
		if slices.ContainsFunc(list, func(s services.Service) bool { return strings.EqualFold(s.Name, n) }) {
			return already("%s has a part called %s.", e.where(), n)
		}
	}
	p.title("Import a Compose file into %s", e.where())
	choices := map[string]string{}
	for _, n := range parts {
		if slices.Contains(dbs, n) {
			choices[n] = "managed"
			p.row("New database", "", n)
			continue
		}
		p.row("New part", "", n)
	}
	p.effect("Nothing runs until the app is deployed.")
	p.step("Import it", "compose.import", map[string]any{"environmentId": e.ID, "file": in.Compose, "choices": choices}, "", nil)
	return nil
}

type dokployInput struct {
	App string `json:"app" jsonschema:"the project's name, as Dokploy has it"`
	Do  string `json:"do" jsonschema:"copy or switch"`
}

func moveFromDokploy(ctx context.Context, p *Plan, in dokployInput) error {
	if err := p.everything(ctx); err != nil {
		return err
	}
	var id uuid.UUID
	var project *uuid.UUID
	var name, state string
	err := p.tx.QueryRow(ctx, `select id, project_id, project_name, state from import_moves where workspace_id = $1 and lower(project_name) = lower($2)
		and state in ('planned', 'copying') order by created_at desc limit 1`, p.call.WorkspaceID, strings.TrimSpace(in.App)).Scan(&id, &project, &name, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		return actions.Invalid("No move of " + in.App + " from Dokploy is open. A person connects Dokploy and chooses the project first, under Apps, Import from Dokploy.")
	}
	if err != nil {
		return err
	}
	if project != nil {
		p.about(*project)
	}
	rows, err := p.tx.Query(ctx, `select id, name, state from import_items where move_id = $1 and grade <> 'stays' order by name`, id)
	if err != nil {
		return err
	}
	type item struct {
		ID          uuid.UUID
		Name, State string
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
		var x item
		return x, r.Scan(&x.ID, &x.Name, &x.State)
	})
	if err != nil {
		return err
	}
	want, action := []string{"planned", "failed", "copied"}, "import.copy"
	switch in.Do {
	case "copy":
		p.title("Copy %s from Dokploy", name)
		p.effect("It keeps running on Dokploy while it is copied.")
	case "switch":
		want, action = []string{"copied"}, "import.switch"
		p.title("Switch %s over from Dokploy", name)
		p.careful(name + " stops on Dokploy and starts here. Visitors reach it once its DNS points to the new server.")
	default:
		return actions.Invalid("do is copy or switch.")
	}
	var ids []uuid.UUID
	for _, x := range items {
		if slices.Contains(want, x.State) {
			ids = append(ids, x.ID)
			p.row(x.Name, "On Dokploy", map[bool]string{true: "Copied to Stackstead", false: "Running on Stackstead"}[in.Do == "copy"])
		}
	}
	if len(ids) == 0 {
		return actions.Invalid("Nothing of " + name + " is ready for that yet.")
	}
	p.step(map[bool]string{true: "Start the copy", false: "Start the switch"}[in.Do == "copy"], action, map[string]any{"id": id, "itemIds": ids}, "", nil)
	return nil
}

type fileInput struct {
	PartInput
	Volume  string `json:"volume" jsonschema:"the volume's name, from service_settings"`
	Path    string `json:"path" jsonschema:"the file's path inside the volume"`
	Content string `json:"content" jsonschema:"the file's text"`
	Replace bool   `json:"replace,omitempty" jsonschema:"overwrite a file that is there"`
}

// MaxFile is the longest file an AI may write.
const MaxFile = 256 << 10

func writeFile(ctx context.Context, p *Plan, in fileInput) error {
	t, err := p.part(ctx, in.PartInput)
	if err != nil {
		return err
	}
	if p.d.PutFile == nil {
		return actions.Invalid("This control server cannot write files.")
	}
	path, err := files.Clean(in.Path)
	if err != nil {
		return actions.Invalid(err.Error())
	}
	if len(in.Content) > MaxFile {
		return actions.Invalid("A file is at most 256 KB here.")
	}
	st := t.Settings
	if t.LiveSettings != nil {
		st = *t.LiveSettings
	}
	if !slices.ContainsFunc(st.Volumes, func(v services.Volume) bool { return v.Name == in.Volume }) {
		return actions.Invalid(t.where() + " has no volume called " + in.Volume + ".")
	}
	p.title("Write the file %s in %s", path, t.where())
	p.row("File", "", path+", in the volume "+in.Volume)
	p.row("Its text", "", in.Content)
	if in.Replace {
		p.careful("A file with that name is replaced. Its old text is only in the backups.")
	}
	p.Steps = append(p.Steps, Step{Label: "Write " + path, Action: "files.upload", Input: input(map[string]any{
		"serviceId": t.ID, "volume": in.Volume, "path": path, "content": in.Content, "replace": in.Replace})})
	return nil
}

type commandInput struct {
	PartInput
	Command string `json:"command" jsonschema:"the shell command"`
}

func runCommand(ctx context.Context, p *Plan, in commandInput) error {
	t, err := p.appPart(ctx, in.PartInput)
	if err != nil {
		return err
	}
	if p.d.Command == nil {
		return actions.Invalid("This control server cannot run commands.")
	}
	line := strings.TrimSpace(in.Command)
	if line == "" || strings.ContainsAny(line, "\r\n") || len(line) > 2000 {
		return actions.Invalid("Give one command, on one line.")
	}
	if t.LiveSettings == nil {
		return actions.Invalid(t.where() + " is not running.")
	}
	var data danger.Context
	for _, v := range t.LiveSettings.Volumes {
		data.Volumes = append(data.Volumes, danger.Path{Name: v.Name, Path: v.Path})
	}
	if what, bad := danger.Check(line, data); bad {
		return actions.Invalid(what + ", and nothing undoes it. A person runs that by hand, in the app's Terminal.")
	}
	p.title("Run a command in %s", t.where())
	p.row("Command", "", line)
	p.careful("Stackstead cannot tell what this command changes. Read it first.")
	p.effect("It runs once, in one copy. What it prints is sent to the AI, cleaned of known secrets.")
	p.Steps = append(p.Steps, Step{Label: "Run it in " + t.Name, Action: "terminal.open", Answer: true, Input: input(map[string]any{"serviceId": t.ID, "command": line})})
	return nil
}
