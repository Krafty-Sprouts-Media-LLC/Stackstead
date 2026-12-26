package airequests

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

const groupApps = "Apps"

var appChanges = []Change{
	change(Change{Name: "create_app", Group: groupApps, Label: "Create an app",
		About: "Create an app from a GitHub repository shared with Stackstead, an image, or a Compose file, on a server, and deploy it. Give one of repository, image and compose. Stackstead reads it and finds its parts and databases itself. values sets variables; name a secret in secrets instead, and the person types it."}, createApp),
	change(Change{Name: "deploy", Group: groupApps, Label: "Deploy",
		About: "Deploy an app, or some of its parts, with every change that waits. tag deploys that image tag; left out, the parts' own."}, deployApp),
	change(Change{Name: "restart", Group: groupApps, Label: "Restart",
		About: "Restart one part, or the whole app when part is left out, one copy at a time. Nothing else changes."}, restart),
	change(Change{Name: "stop_or_start", Group: groupApps, Label: "Stop and start",
		About: "Stop an app or one part of it (its data, settings and addresses are kept), or start what was stopped."}, stopStart),
	change(Change{Name: "roll_back", Group: groupApps, Label: "Go back to an earlier version",
		About: "Take the app back to an earlier deploy. Give the deploy's id from list_deployments, or leave it out for the newest one that can be gone back to."}, rollBack),
	change(Change{Name: "promote", Group: groupApps, Label: "Move a version to another environment",
		About: "Deploy what one environment runs, such as staging, to another of the same app, such as production."}, promote),
	change(Change{Name: "set_resources", Group: groupApps, Label: "Change memory, CPU and copies",
		About: "Change a part's memory limit (MB, 0 for none), CPU limit (0 for none) or number of copies, and deploy it. For a database use set_database_size."}, setResources),
	change(Change{Name: "set_part_settings", Group: groupApps, Label: "Change its settings, source and branch",
		About: "Change a part's image or tag, port, start command, schedule (5-field cron) or health path, and deploy it. For the branch an environment follows use set_branch."}, setPartSettings),
	change(Change{Name: "rename_app", Group: groupApps, Label: "Change its name, description and notes",
		About: "Change an app's name or description, or add a To do to it."}, renameApp),
}

type createAppInput struct {
	Name       string            `json:"name,omitempty" jsonschema:"the app's name; from what it is made of when left out"`
	Server     string            `json:"server" jsonschema:"the server's name, from list_servers"`
	Repository string            `json:"repository,omitempty" jsonschema:"owner/name of a GitHub repository shared with Stackstead"`
	Image      string            `json:"image,omitempty" jsonschema:"an image with its tag, such as ghcr.io/org/app:1.2.0"`
	Compose    string            `json:"compose,omitempty" jsonschema:"the text of a Compose file"`
	Values     map[string]string `json:"values,omitempty" jsonschema:"variables to set, by name"`
	Secrets    []string          `json:"secrets,omitempty" jsonschema:"names of variables whose value the person types when approving; you never see them"`
}

func createApp(ctx context.Context, p *Plan, in createAppInput) error {
	ws := p.call.WorkspaceID
	if !p.call.Actor.Role.AtLeast(tenancy.RoleAdmin) {
		return actions.Invalid("Creating an app needs an admin.")
	}
	given := 0
	for _, s := range []string{in.Repository, in.Image, in.Compose} {
		if strings.TrimSpace(s) != "" {
			given++
		}
	}
	if given != 1 {
		return actions.Invalid("Give one of repository, image and compose.")
	}
	srv, err := p.server(ctx, in.Server)
	if err != nil {
		return err
	}
	var prop apps.Proposal
	body := map[string]any{"serverId": srv.ID}
	what := ""
	if in.Repository != "" {
		if p.d.Reader == nil {
			return actions.Invalid("GitHub is not connected to this Stackstead.")
		}
		var inst, repo int64
		err := p.tx.QueryRow(ctx, `select r.installation_id, r.repo_id from github_repositories r join github_installations i on i.installation_id = r.installation_id
			where i.workspace_id = $1 and lower(r.full_name) = lower($2) and r.removed_at is null and i.removed_at is null and i.suspended_at is null`, ws, strings.TrimSpace(in.Repository)).Scan(&inst, &repo)
		if errors.Is(err, pgx.ErrNoRows) {
			return actions.Invalid("GitHub does not share " + in.Repository + " with Stackstead. A person can share it with the Stack-Stead app on GitHub.")
		}
		if err != nil {
			return err
		}
		r, err := apps.SharedRepo(ctx, p.tx, ws, inst, repo)
		if err != nil {
			return err
		}
		if prop, err = apps.Read(ctx, p.d.Reader, r); err != nil {
			return actions.Invalid(r.FullName + " could not be read from GitHub. Try again in a moment.")
		}
		body["repo"], what = r, r.FullName
	} else {
		src := apps.Source{Kind: apps.SourceCompose, File: in.Compose}
		if in.Image != "" {
			src = apps.Source{Kind: apps.SourceImage, Image: strings.TrimSpace(in.Image)}
		}
		var look apps.ImageLook
		if p.d.Image != nil {
			look = p.d.Image(ws)
		}
		if prop, err = apps.ReadSource(ctx, src, look); err != nil {
			return err
		}
		body["source"] = src
		what = "a Compose file"
		if src.Image != "" {
			what = src.Image
		}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = prop.Name
	}
	if name, err = apps.FreeName(ctx, p.tx, ws, name); err != nil {
		return err
	}
	fits, err := apps.Fits(ctx, p.tx, ws, prop)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(fits, func(f apps.ServerFit) bool { return f.ID == srv.ID }); i >= 0 && fits[i].FreeMB < fits[i].NeedMB {
		p.careful(srv.Name + " may be too small: the app may use " + size(int64(fits[i].NeedMB)<<20) + " and " + size(int64(fits[i].FreeMB)<<20) + " is free.")
	}
	body["parts"] = prop.Parts
	body["name"] = name
	p.title("Put %s online on %s", name, srv.Name)
	p.row("New app", "", name+", from "+what)
	p.row("Server", "", srv.Name)
	for _, x := range prop.Parts {
		if x.Kind == apps.KindLeftOut {
			continue
		}
		p.row("Part", "", strings.TrimSpace(x.Name+", "+x.What))
	}
	values := map[string]string{}
	for n, v := range in.Values {
		if !validName(n) {
			return actions.Invalid(n + " is not a variable name.")
		}
		values[n] = v
	}
	if len(values) > 0 {
		names := make([]string, 0, len(values))
		for n := range values {
			names = append(names, n)
		}
		slices.Sort(names)
		p.row("Variables", "", strings.Join(names, ", "))
	}
	body["values"] = values
	p.effect("Nothing you already run is touched.")
	if slices.ContainsFunc(prop.Parts, func(x apps.Part) bool { return x.Kind == apps.KindDatabase }) {
		p.effect("Its databases start empty.")
	}
	p.Steps = append(p.Steps, Step{Label: "Create " + name, Action: "app.create", Input: input(body), Secrets: in.Secrets},
		Step{Label: "Deploy it", Action: "deploy.start_app", Input: input(map[string]any{}), Take: map[string]string{"environmentId": "environmentId"}, Wait: true})
	for _, s := range in.Secrets {
		if !validName(s) {
			return actions.Invalid(s + " is not a variable name.")
		}
		p.row("Secret", "", s+", which you type")
		p.Secrets = append(p.Secrets, s)
	}
	return nil
}

type deployInput struct {
	AppInput
	Parts []string `json:"parts,omitempty" jsonschema:"the parts to deploy; every part that is not a database when left out"`
	Tag   string   `json:"tag,omitempty" jsonschema:"an image tag to deploy"`
}

func deployApp(ctx context.Context, p *Plan, in deployInput) error {
	e, err := p.env(ctx, in.AppInput)
	if err != nil {
		return err
	}
	list, err := services.InEnvironment(ctx, p.tx, p.call.WorkspaceID, e.ID)
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	var names []string
	add := func(s services.Service) {
		ids, names = append(ids, s.ID), append(names, s.Name)
		if tag := strings.TrimSpace(in.Tag); tag != "" {
			p.row(s.Name, shortTag(s.LiveTag), tag)
		} else {
			p.row(s.Name, shortTag(s.LiveTag), "Deployed again, with what waits")
		}
	}
	for _, s := range list {
		if len(in.Parts) == 0 && s.Kind != services.KindDatabase && !s.Settings.Paused {
			add(s)
		}
	}
	for _, n := range in.Parts {
		t, err := p.part(ctx, PartInput{App: in.App, Environment: in.Environment, Part: n})
		if err != nil {
			return err
		}
		add(t.Service)
	}
	if len(ids) == 0 {
		return actions.Invalid(e.where() + " has no parts to deploy.")
	}
	waiting, err := deploys.Pending(ctx, p.tx, p.d.Box, p.call.WorkspaceID, e.ID)
	if err != nil {
		return err
	}
	n := 0
	for _, w := range waiting {
		if w.ServiceID == nil || slices.Contains(ids, *w.ServiceID) {
			n++
		}
	}
	if n > 0 {
		p.row("Changes that wait", "", strconv.Itoa(n)+" go live with it")
	}
	p.title("Deploy %s", e.where())
	p.effect("What runs now stays until the new copies are healthy.")
	p.Steps = append(p.Steps, Step{Label: "Deploy " + words(names), Action: "deploy.start_app", Wait: true,
		Input: input(map[string]any{"environmentId": e.ID, "serviceIds": ids, "tag": strings.TrimSpace(in.Tag)})})
	return nil
}

type maybePart struct {
	AppInput
	Part string `json:"part,omitempty" jsonschema:"one part; the whole app when left out"`
}

func restart(ctx context.Context, p *Plan, in maybePart) error {
	p.effect("One copy at a time. A part with one copy is away for a few seconds.")
	if in.Part != "" {
		t, err := p.part(ctx, PartInput{App: in.App, Environment: in.Environment, Part: in.Part})
		if err != nil {
			return err
		}
		p.title("Restart %s", t.where())
		p.row(t.Name, "", "Restarted")
		p.step("Restart "+t.Name, "service.restart", map[string]any{"serviceId": t.ID}, "", nil)
		return nil
	}
	e, err := p.env(ctx, in.AppInput)
	if err != nil {
		return err
	}
	p.title("Restart %s", e.where())
	p.row(e.where(), "", "Every part restarted")
	p.step("Restart "+e.where(), "environment.restart", map[string]any{"environmentId": e.ID}, "", nil)
	return nil
}

type stopStartInput struct {
	maybePart
	Do string `json:"do" jsonschema:"stop or start"`
}

func stopStart(ctx context.Context, p *Plan, in stopStartInput) error {
	stop := in.Do == "stop"
	if !stop && in.Do != "start" {
		return actions.Invalid("do is stop or start.")
	}
	var name, scope string
	var id uuid.UUID
	var parts []services.Service
	key := "environmentId"
	if in.Part != "" {
		t, err := p.part(ctx, PartInput{App: in.App, Environment: in.Environment, Part: in.Part})
		if err != nil {
			return err
		}
		if t.Kind == services.KindDatabase {
			return actions.Invalid(t.Name + " is a database: use stop_or_start_database.")
		}
		name, scope, id, key, parts = t.where(), "service", t.ID, "serviceId", []services.Service{t.Service}
	} else {
		e, err := p.env(ctx, in.AppInput)
		if err != nil {
			return err
		}
		if parts, err = services.InEnvironment(ctx, p.tx, p.call.WorkspaceID, e.ID); err != nil {
			return err
		}
		name, scope, id = e.where(), "environment", e.ID
	}
	open := slices.ContainsFunc(parts, func(s services.Service) bool { return !s.Settings.Paused })
	stopped := slices.ContainsFunc(parts, func(s services.Service) bool { return s.Settings.Paused && !s.Settings.Held })
	body := map[string]any{key: id}
	if stop {
		if !open {
			return already("%s is stopped.", name)
		}
		p.title("Stop %s", name)
		p.row(name, "Running", "Stopped")
		p.effect("Visitors see that it is not running. Its data, settings, addresses and backups are kept.")
		p.step("Stop "+name, scope+".stop", body, "Start it again", back("Start "+name, scope+".start", body))
		return nil
	}
	if !stopped {
		return already("%s is not stopped.", name)
	}
	p.title("Start %s", name)
	p.row(name, "Stopped", "Running")
	p.effect("It runs what ran before it was stopped.")
	p.step("Start "+name, scope+".start", body, "Stop it again", back("Stop "+name, scope+".stop", body))
	return nil
}

type rollBackInput struct {
	AppInput
	Deploy string `json:"deploy,omitempty" jsonschema:"the id of the deploy to go back to; the newest that can be gone back to when left out"`
}

func rollBack(ctx context.Context, p *Plan, in rollBackInput) error {
	e, err := p.env(ctx, in.AppInput)
	if err != nil {
		return err
	}
	list, err := deploys.Entries(ctx, p.tx, p.call.WorkspaceID, e.ID, deploys.EntryFilter{Limit: 50})
	if err != nil {
		return err
	}
	var live, to *deploys.Entry
	for i := range list.Deploys {
		x := &list.Deploys[i]
		if x.Live && live == nil {
			live = x
		}
		if to == nil && canRollBack(*x) && (in.Deploy == "" || x.ID.String() == in.Deploy || slices.ContainsFunc(x.DeploymentIDs, func(id uuid.UUID) bool { return id.String() == in.Deploy })) {
			to = x
		}
	}
	if to == nil {
		return actions.Invalid("There is no earlier deploy of " + e.where() + " to go back to. One built from Git is not gone back to: deploy the earlier commit instead.")
	}
	from := ""
	if live != nil {
		from = shortTag(live.Tag)
	}
	p.title("Take %s back to %s", e.where(), shortTag(to.Tag))
	p.row("Live version", from, shortTag(to.Tag)+", from "+to.CreatedAt.UTC().Format("2 Jan 15:04 UTC"))
	p.effect("Visitors move over once the older version is healthy. Data in the databases is not changed.")
	p.Steps = append(p.Steps, Step{Label: "Go back to " + shortTag(to.Tag), Action: "deploy.rollback_app", Wait: true, Input: input(map[string]any{"deployId": to.ID})})
	return nil
}

// canRollBack is the Deployments tab's own rule (canRollBack in
// web/src/routes/apps/deploy-entries.ts: keep the two the same): some of it
// went live, it is not what runs now, and it was not built from Git.
func canRollBack(e deploys.Entry) bool {
	went := e.State == "succeeded" || e.State == "partial" ||
		e.State == "cancelled" && slices.ContainsFunc(e.Parts, func(p deploys.PartResult) bool { return p.State == "live" })
	return went && !e.Live && !e.VersionLive && e.Source != "git"
}

type promoteInput struct {
	App  string `json:"app" jsonschema:"the app's name or id"`
	Part string `json:"part" jsonschema:"the part to move; parts that deploy together move together"`
	From string `json:"from" jsonschema:"the environment it runs in now, such as staging"`
	To   string `json:"to" jsonschema:"the environment to deploy it to, such as production"`
}

func promote(ctx context.Context, p *Plan, in promoteInput) error {
	t, err := p.appPart(ctx, PartInput{App: in.App, Environment: in.From, Part: in.Part})
	if err != nil {
		return err
	}
	to, err := p.env(ctx, AppInput{App: in.App, Environment: in.To})
	if err != nil {
		return err
	}
	if to.ID == t.EnvironmentID {
		return actions.Invalid("from and to are the same environment.")
	}
	if t.LiveTag == "" {
		return actions.Invalid(t.where() + " has not been deployed yet.")
	}
	var now string
	dest, err := services.InEnvironment(ctx, p.tx, p.call.WorkspaceID, to.ID)
	if err != nil {
		return err
	}
	if i := slices.IndexFunc(dest, func(s services.Service) bool { return s.Name == t.Name }); i >= 0 {
		now = shortTag(dest[i].LiveTag)
	}
	p.title("Move %s from %s to %s", t.App, t.Environment, to.Name)
	p.row(t.Name+" in "+to.Name, now, shortTag(t.LiveTag))
	p.effect("What " + to.Name + " runs now stays until the new copies are healthy.")
	body := map[string]any{"toEnvironmentId": to.ID}
	if t.GroupID != nil {
		body["fromGroupId"] = t.GroupID
	} else {
		body["fromServiceId"] = t.ID
	}
	p.Steps = append(p.Steps, Step{Label: "Deploy it to " + to.Name, Action: "deploy.promote", Wait: true, Input: input(body)})
	return nil
}

type resourcesInput struct {
	PartInput
	MemoryMB *int64   `json:"memoryMb,omitempty" jsonschema:"the memory limit in MB; 0 for none"`
	CPU      *float64 `json:"cpu,omitempty" jsonschema:"the CPU limit in cores, such as 0.5; 0 for none"`
	Copies   *int     `json:"copies,omitempty" jsonschema:"how many copies run"`
}

func setResources(ctx context.Context, p *Plan, in resourcesInput) error {
	t, err := p.appPart(ctx, in.PartInput)
	if err != nil {
		return err
	}
	set, was := map[string]any{}, map[string]any{}
	var undo []string
	if in.MemoryMB != nil && *in.MemoryMB<<20 != t.Settings.MemoryBytes {
		if *in.MemoryMB < 0 || (*in.MemoryMB > 0 && *in.MemoryMB < 16) {
			return actions.Invalid("memoryMb is 0 for no limit, or at least 16.")
		}
		set["memoryBytes"], was["memoryBytes"] = *in.MemoryMB<<20, t.Settings.MemoryBytes
		p.row(t.Name+" memory", size(t.Settings.MemoryBytes), size(*in.MemoryMB<<20))
		undo = append(undo, size(t.Settings.MemoryBytes))
	}
	if in.CPU != nil && *in.CPU != t.Settings.CPU {
		set["cpu"], was["cpu"] = *in.CPU, t.Settings.CPU
		p.row(t.Name+" CPU", cores(t.Settings.CPU), cores(*in.CPU))
		undo = append(undo, cores(t.Settings.CPU))
	}
	if in.Copies != nil && *in.Copies != t.Settings.Replicas {
		set["replicas"], was["replicas"] = *in.Copies, t.Settings.Replicas
		p.row(t.Name+" copies", strconv.Itoa(t.Settings.Replicas), strconv.Itoa(*in.Copies))
		undo = append(undo, strconv.Itoa(t.Settings.Replicas)+" copies")
	}
	if len(set) == 0 {
		return already("%s has these limits.", t.where())
	}
	if len(p.Titles) == 0 && in.MemoryMB != nil && len(set) == 1 {
		if *in.MemoryMB == 0 {
			p.title("Take the memory limit off %s", t.where())
		} else {
			p.title("Give %s %s of memory", t.where(), size(*in.MemoryMB<<20))
		}
	} else {
		p.title("Change the size of %s", t.where())
	}
	p.effect("Only " + t.Name + " is deployed again. What runs now stays until the new copy is healthy.")
	p.settings(t, "Save the new size of "+t.Name, set, was, "Set it back to "+words(undo))
	return nil
}

// settings adds a change of a part's settings, its undo, and the deploy.
func (p *Plan) settings(t target, label string, set, was map[string]any, undo string) {
	p.step(label, "service.update_settings", map[string]any{"serviceId": t.ID, "settings": set}, undo,
		back("Put back the settings of "+t.Name, "service.update_settings", map[string]any{"serviceId": t.ID, "settings": was}))
	p.deployAfter(t)
}

type partSettingsInput struct {
	PartInput
	Image      string    `json:"image,omitempty" jsonschema:"the image it runs, without its tag"`
	Tag        string    `json:"tag,omitempty" jsonschema:"the image tag it runs"`
	Port       *int      `json:"port,omitempty" jsonschema:"the port it listens on; 0 for none"`
	Command    *[]string `json:"command,omitempty" jsonschema:"its start command, one word per item; empty for the image's own"`
	Schedule   *string   `json:"schedule,omitempty" jsonschema:"a 5-field cron schedule; empty to run all the time"`
	HealthPath *string   `json:"healthPath,omitempty" jsonschema:"the path that says it is healthy, such as /healthz"`
}

func setPartSettings(ctx context.Context, p *Plan, in partSettingsInput) error {
	t, err := p.appPart(ctx, in.PartInput)
	if err != nil {
		return err
	}
	set, was := map[string]any{}, map[string]any{}
	n := len(p.Rows)
	none := func(s string) string {
		if s == "" {
			return "None"
		}
		return s
	}
	if in.Port != nil && *in.Port != t.Settings.Port {
		set["port"], was["port"] = *in.Port, t.Settings.Port
		p.row(t.Name+" port", none(portWords(t.Settings.Port)), none(portWords(*in.Port)))
	}
	if in.Command != nil && !slices.Equal(*in.Command, t.Settings.Command) {
		if t.Settings.FillCommand {
			return actions.Invalid(t.Name + "’s command is its Compose file's and filled in from variables. Change it by hand in its Settings.")
		}
		set["command"], was["command"] = *in.Command, orEmpty(t.Settings.Command)
		p.row(t.Name+" command", none(strings.Join(t.Settings.Command, " ")), none(strings.Join(*in.Command, " ")))
	}
	if in.Schedule != nil && strings.TrimSpace(*in.Schedule) != t.Settings.Schedule {
		set["schedule"], was["schedule"] = strings.TrimSpace(*in.Schedule), t.Settings.Schedule
		p.row(t.Name+" schedule", none(t.Settings.Schedule), none(strings.TrimSpace(*in.Schedule)))
	}
	if in.HealthPath != nil && strings.TrimSpace(*in.HealthPath) != t.Settings.Health.Path {
		h := t.Settings.Health
		was["health"] = h
		h.Kind, h.Path = "http", strings.TrimSpace(*in.HealthPath)
		if h.Path == "" {
			h.Kind = "stays-up"
		}
		set["health"] = h
		p.row(t.Name+" health check", none(t.Settings.Health.Path), none(h.Path))
	}
	image, tag := strings.TrimSpace(in.Image), strings.TrimSpace(in.Tag)
	version := (image != "" && image != t.Image) || (tag != "" && tag != t.Tag)
	if version {
		if t.Source.Active == services.SourceGit {
			return actions.Invalid(t.Name + " is built from Git, so it has no image to choose. Change its branch with set_branch.")
		}
		if image == "" {
			image = t.Image
		}
		if tag == "" {
			tag = t.Tag
		}
		p.row(t.Name+" image", t.Image+":"+shortTag(t.Tag), image+":"+tag)
	}
	if len(p.Rows) == n {
		return already("%s has these settings.", t.where())
	}
	p.title("Change the settings of %s", t.where())
	p.effect("Only " + t.Name + " is deployed again. What runs now stays until the new copy is healthy.")
	do, undo := map[string]any{"serviceId": t.ID}, map[string]any{"serviceId": t.ID}
	if len(set) > 0 {
		do["settings"], undo["settings"] = set, was
	}
	if version {
		do["image"], do["tag"], undo["image"], undo["tag"] = image, tag, t.Image, t.Tag
	}
	p.step("Save the settings of "+t.Name, "service.update_settings", do, "Put the settings back as they were", back("Put back the settings of "+t.Name, "service.update_settings", undo))
	p.deployAfter(t)
	return nil
}

func portWords(p int) string {
	if p == 0 {
		return ""
	}
	return strconv.Itoa(p)
}

func cores(c float64) string {
	if c == 0 {
		return "No limit"
	}
	return strconv.FormatFloat(c, 'f', -1, 64) + " CPU"
}

type renameInput struct {
	App         string `json:"app" jsonschema:"the app's name or id"`
	Name        string `json:"name,omitempty" jsonschema:"its new name"`
	Description string `json:"description,omitempty" jsonschema:"its new description"`
	Todo        string `json:"todo,omitempty" jsonschema:"a To do to add, one sentence"`
}

func renameApp(ctx context.Context, p *Plan, in renameInput) error {
	// Any of its environments will do: the name is the app's.
	var id uuid.UUID
	var name, desc string
	e, err := p.env(ctx, AppInput{App: in.App})
	if err != nil {
		return err
	}
	if err := p.tx.QueryRow(ctx, `select id, name, coalesce(description, '') from projects where id = $1`, e.ProjectID).Scan(&id, &name, &desc); err != nil {
		return err
	}
	n := len(p.Steps)
	if x := strings.TrimSpace(in.Name); x != "" && x != name {
		p.row("Name", name, x)
		p.step("Rename it", "project.rename", map[string]any{"projectId": id, "name": x}, "Name it "+name+" again",
			back("Name it "+name+" again", "project.rename", map[string]any{"projectId": id, "name": name}))
	}
	if x := strings.TrimSpace(in.Description); x != "" && x != desc {
		p.row("Description", desc, x)
		p.step("Save the description", "project.describe", map[string]any{"projectId": id, "description": x}, "Put the old description back",
			back("Put the old description back", "project.describe", map[string]any{"projectId": id, "description": desc}))
	}
	if x := strings.TrimSpace(in.Todo); x != "" {
		p.row("To do", "", x)
		p.step("Add the To do", "app.note_add", map[string]any{"projectId": id, "kind": "todo", "text": x}, "", nil)
	}
	if len(p.Steps) == n {
		return already("%s has that name and description.", name)
	}
	p.title("Change %s’s name or notes", name)
	p.effect("Nothing is deployed.")
	return nil
}

// shortTag is a version as people read it: without its digest, a commit's
// first 7 characters.
func shortTag(tag string) string {
	name, _, _ := strings.Cut(tag, "@")
	if len(name) == 40 && strings.Trim(name, "0123456789abcdef") == "" {
		return name[:7]
	}
	return name
}

var nameOK = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func validName(n string) bool { return nameOK.MatchString(n) }
