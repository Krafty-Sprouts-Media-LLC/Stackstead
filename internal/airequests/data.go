package airequests

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// Variables.

var variableChanges = []Change{
	change(Change{Name: "set_variable", Group: "Variables", Label: "Add or change a variable",
		About: "Set a variable of a part, or of every part of the app when part is left out, and deploy what reads it. For a secret leave value out and set secret: the person types the value, and you never see it."}, setVariable),
	change(Change{Name: "remove_variable", Group: "Variables", Label: "Remove a variable",
		About: "Remove a variable and deploy what read it."}, removeVariable),
}

type variableInput struct {
	maybePart
	Name   string  `json:"name" jsonschema:"the variable's name"`
	Value  *string `json:"value,omitempty" jsonschema:"its value; leave it out for a secret, which the person types"`
	Secret bool    `json:"secret,omitempty" jsonschema:"keep it secret; the person types its value"`
}

// scope is where a variable input points: one part, or the environment.
func (p *Plan) scope(ctx context.Context, in maybePart) (environment, *target, []target, error) {
	e, err := p.env(ctx, in.AppInput)
	if err != nil {
		return e, nil, nil, err
	}
	if in.Part != "" {
		t, err := p.part(ctx, PartInput{App: in.App, Environment: in.Environment, Part: in.Part})
		if err == nil && t.Kind == services.KindDatabase {
			err = actions.Invalid(t.Name + " is a database: its variables are changed by hand.")
		}
		return e, &t, []target{t}, err
	}
	list, err := services.InEnvironment(ctx, p.tx, p.call.WorkspaceID, e.ID)
	if err != nil {
		return e, nil, nil, err
	}
	var reads []target
	for _, s := range list {
		if s.Kind != services.KindDatabase && !s.Settings.Paused {
			reads = append(reads, target{Service: s, App: e.App, Environment: e.Name, ServerID: e.ServerID})
		}
	}
	return e, nil, reads, nil
}

func setVariable(ctx context.Context, p *Plan, in variableInput) error {
	in.Name = strings.TrimSpace(in.Name)
	e, own, reads, err := p.scope(ctx, in.maybePart)
	if err != nil {
		return err
	}
	list, err := variables.List(ctx, p.tx, p.d.Box, p.call.Actor, p.call.WorkspaceID, e.ID)
	if err != nil {
		return err
	}
	var had *variables.Entry
	for i, v := range list {
		if v.Name == in.Name && ((own == nil && v.ServiceID == nil) || (own != nil && v.ServiceID != nil && *v.ServiceID == own.ID)) {
			had = &list[i]
		}
	}
	secret := in.Secret || in.Value == nil || (had != nil && had.Secret) || variables.LooksSecret(in.Name)
	where := e.where()
	if own != nil {
		where = own.where()
	}
	body := map[string]any{"environmentId": e.ID, "name": in.Name, "secret": secret}
	if own != nil {
		body["serviceId"] = own.ID
	}
	if had != nil {
		if had.AsFile != "" {
			body["asFile"] = had.AsFile
		}
		// It goes to the parts it went to.
		if len(had.LimitedTo) > 0 {
			body["limitedTo"] = had.LimitedTo
			reads = slices.DeleteFunc(reads, func(t target) bool { return !slices.Contains(had.LimitedTo, t.ID) })
		}
	}
	from := ""
	switch {
	case had == nil:
	case had.Secret:
		from = "A secret value"
	case had.Value != nil:
		from = *had.Value
		if from == "" {
			from = "Empty"
		}
	}
	if in.Value == nil {
		if slices.Contains(p.Secrets, in.Name) {
			return actions.Invalid("Ask for " + in.Name + " once in a request.")
		}
		p.hidden(in.Name, from, "A value you type, kept secret")
		p.Secrets = append(p.Secrets, in.Name)
		p.step("Save "+in.Name, "variable.set", body, "", nil)
		p.last().Secret = in.Name
	} else {
		if had != nil && !had.Secret && had.Value != nil && *had.Value == *in.Value {
			return already("%s is set to that.", in.Name)
		}
		body["value"] = *in.Value
		to := *in.Value
		if secret {
			to = "A value the AI gave, kept secret"
		} else if to == "" {
			to = "Empty"
		}
		p.hidden(in.Name, from, to)
		switch {
		case had == nil:
			p.step("Save "+in.Name, "variable.set", body, "Remove "+in.Name+" again", nil)
			p.last().Undo = &Step{Label: "Remove " + in.Name, Action: "variable.delete", Input: input(map[string]any{}), Take: map[string]string{"id": "id"}}
			p.Undo = append(p.Undo, "Remove "+in.Name+" again")
		case !had.Secret && had.Value != nil:
			was := map[string]any{}
			for k, v := range body {
				was[k] = v
			}
			was["value"], was["secret"] = *had.Value, false
			p.step("Save "+in.Name, "variable.set", body, "Set "+in.Name+" back to "+from, back("Set "+in.Name+" back", "variable.set", was))
		default: // a secret's old value is not known here, so it cannot be put back
			p.step("Save "+in.Name, "variable.set", body, "", nil)
		}
	}
	p.title("Set %s on %s", in.Name, where)
	p.reads(reads)
	return nil
}

// reads deploys the parts that read a changed variable and are running.
func (p *Plan) reads(parts []target) {
	var names []string
	for _, t := range parts {
		if t.LiveSettings != nil {
			p.deployAfter(t)
			names = append(names, t.Name)
		}
	}
	if len(names) == 0 {
		p.effect("Nothing that runs reads it, so nothing is deployed.")
		return
	}
	p.effect(words(names) + " " + map[bool]string{true: "is", false: "are"}[len(names) == 1] + " deployed again. What runs now stays until the new copies are healthy.")
}

type removeVariableInput struct {
	maybePart
	Name string `json:"name" jsonschema:"the variable's name"`
}

func removeVariable(ctx context.Context, p *Plan, in removeVariableInput) error {
	e, own, reads, err := p.scope(ctx, in.maybePart)
	if err != nil {
		return err
	}
	list, err := variables.List(ctx, p.tx, p.d.Box, p.call.Actor, p.call.WorkspaceID, e.ID)
	if err != nil {
		return err
	}
	for _, v := range list {
		if v.Name != strings.TrimSpace(in.Name) || (own == nil) != (v.ServiceID == nil) || (own != nil && *v.ServiceID != own.ID) || v.Pending == "deleted" {
			continue
		}
		from := "A secret value"
		var undo *Step
		if !v.Secret && v.Value != nil {
			from = *v.Value
			was := map[string]any{"environmentId": e.ID, "name": v.Name, "value": *v.Value, "secret": false}
			if own != nil {
				was["serviceId"] = own.ID
			}
			if len(v.LimitedTo) > 0 {
				was["limitedTo"] = v.LimitedTo
			}
			if v.AsFile != "" {
				was["asFile"] = v.AsFile
			}
			undo = back("Set "+v.Name+" again", "variable.set", was)
		}
		if len(v.LimitedTo) > 0 {
			reads = slices.DeleteFunc(reads, func(t target) bool { return !slices.Contains(v.LimitedTo, t.ID) })
		}
		p.title("Remove %s from %s", v.Name, e.where())
		p.hidden(v.Name, from, "Removed")
		p.step("Remove "+v.Name, "variable.delete", map[string]any{"id": v.ID}, "Set "+v.Name+" again", undo)
		p.reads(reads)
		return nil
	}
	return already("There is no variable %s there.", in.Name)
}

// Addresses.

var addressChanges = []Change{
	change(Change{Name: "add_domain", Group: "Addresses", Label: "Add a domain",
		About: "Add a domain to a part. main makes it the app's main address; www also sends the other www name to it."}, addDomain),
	change(Change{Name: "set_domain", Group: "Addresses", Label: "Choose the main address, www and upload limit",
		About: "Change a domain an app has: make it the main address, have it redirect to the main one or serve the app itself, send its other www name to it, or change its upload limit in MB (0 for the standard 100)."}, setDomain),
	change(Change{Name: "remove_domain", Group: "Addresses", Label: "Remove a domain",
		About: "Remove a domain from an app."}, removeDomain),
}

type addDomainInput struct {
	PartInput
	Host string `json:"host" jsonschema:"the domain, such as shop.example.com"`
	Main bool   `json:"main,omitempty" jsonschema:"make it the app's main address"`
	WWW  bool   `json:"www,omitempty" jsonschema:"send the other www name to it too"`
}

func addDomain(ctx context.Context, p *Plan, in addDomainInput) error {
	t, err := p.appPart(ctx, in.PartInput)
	if err != nil {
		return err
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(in.Host), "."))
	if host == "" || strings.ContainsAny(host, "/: ") {
		return actions.Invalid("host is a domain on its own, such as shop.example.com.")
	}
	list, err := domains.OfService(ctx, p.tx, t.ID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(d domains.Domain) bool { return d.Host == host }) {
		return already("%s has the address %s.", t.where(), host)
	}
	p.title("Add %s to %s", host, t.App)
	p.row("New address", "", host)
	body := map[string]any{"serviceId": t.ID, "host": host, "wwwRedirect": in.WWW}
	if in.Main {
		body["role"] = domains.RoleMain
		p.row("Main address", mainOf(list), host)
	}
	if in.WWW {
		p.row("Its other www name", "", "Sends visitors to it")
	}
	p.effect("Nothing restarts. It works once its DNS points to the server; the certificate follows by itself.")
	p.Steps = append(p.Steps, Step{Label: "Add " + host, Action: "domain.add", Input: input(body),
		Undo: &Step{Label: "Remove " + host, Action: "domain.remove", Input: input(map[string]any{}), Take: map[string]string{"id": "id"}}})
	p.Undo = append(p.Undo, "Remove "+host)
	return nil
}

func mainOf(list []domains.Domain) string {
	for _, d := range list {
		if d.Role == domains.RoleMain {
			return d.Host
		}
	}
	return "Its Stackstead address"
}

type setDomainInput struct {
	Host     string `json:"host" jsonschema:"the domain, as the app has it"`
	Role     string `json:"role,omitempty" jsonschema:"main, redirect (to the main address) or serves (the app itself)"`
	WWW      *bool  `json:"www,omitempty" jsonschema:"send its other www name to it"`
	UploadMB *int64 `json:"uploadMb,omitempty" jsonschema:"the largest upload in MB; 0 for the standard 100"`
}

// domain finds a domain of a part the call may see.
func (p *Plan) domain(ctx context.Context, host string) (domains.Domain, target, []domains.Domain, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	var svc, project uuid.UUID
	var app, env string
	err := p.tx.QueryRow(ctx, `select d.service_id, e.project_id, p.name, e.name from domains d join services s on s.id = d.service_id
		join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where d.workspace_id = $1 and d.host = $2 order by d.created_at limit 1`, p.call.WorkspaceID, host).Scan(&svc, &project, &app, &env)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.Domain{}, target{}, nil, actions.Invalid("No app has the address " + host + ".")
	}
	if err != nil {
		return domains.Domain{}, target{}, nil, err
	}
	t, err := p.part(ctx, PartInput{App: project.String(), Environment: env, Part: svc.String()})
	if err != nil {
		return domains.Domain{}, target{}, nil, err
	}
	list, err := domains.OfService(ctx, p.tx, t.ID)
	if err != nil {
		return domains.Domain{}, target{}, nil, err
	}
	i := slices.IndexFunc(list, func(d domains.Domain) bool { return d.Host == host })
	return list[i], t, list, nil
}

func setDomain(ctx context.Context, p *Plan, in setDomainInput) error {
	d, t, list, err := p.domain(ctx, in.Host)
	if err != nil {
		return err
	}
	n := len(p.Steps)
	roles := map[string]string{domains.RoleMain: "The main address", domains.RoleRedirect: "Sends visitors to the main address", domains.RoleServes: "Shows the app itself"}
	if in.Role != "" && in.Role != d.Role {
		if roles[in.Role] == "" {
			return actions.Invalid("role is main, redirect or serves.")
		}
		p.row(d.Host, roles[d.Role], roles[in.Role])
		undo := back("Put the addresses back", "domain.set_role", map[string]any{"id": d.ID, "role": d.Role})
		if in.Role == domains.RoleMain {
			p.effect("The address that was main now sends its visitors to " + d.Host + ".")
			// Taking it back makes the earlier main address main again.
			if i := slices.IndexFunc(list, func(x domains.Domain) bool { return x.Role == domains.RoleMain }); i >= 0 {
				undo = back("Make "+list[i].Host+" main again", "domain.set_role", map[string]any{"id": list[i].ID, "role": domains.RoleMain})
			}
		}
		p.step("Change what "+d.Host+" does", "domain.set_role", map[string]any{"id": d.ID, "role": in.Role}, "Put the addresses back as they were", undo)
	}
	if in.WWW != nil && *in.WWW != d.WWWRedirect {
		p.row("Its other www name", onOff(d.WWWRedirect), onOff(*in.WWW))
		p.step("Change its other www name", "domain.www", map[string]any{"id": d.ID, "on": *in.WWW}, "Turn www "+strings.ToLower(onOff(d.WWWRedirect))+" again",
			back("Put www back", "domain.www", map[string]any{"id": d.ID, "on": d.WWWRedirect}))
	}
	if in.UploadMB != nil && *in.UploadMB<<20 != d.MaxBodyBytes {
		words := func(b int64) string {
			if b == 0 {
				return "100 MB, the standard"
			}
			return size(b)
		}
		p.row("Largest upload", words(d.MaxBodyBytes), words(*in.UploadMB<<20))
		p.step("Change the upload limit", "domain.upload_limit", map[string]any{"id": d.ID, "bytes": *in.UploadMB << 20}, "Set uploads back to "+words(d.MaxBodyBytes),
			back("Put the upload limit back", "domain.upload_limit", map[string]any{"id": d.ID, "bytes": d.MaxBodyBytes}))
	}
	if len(p.Steps) == n {
		return already("%s is set that way.", d.Host)
	}
	p.title("Change %s on %s", d.Host, t.App)
	p.effect("It applies at once. Nothing restarts.")
	return nil
}

type hostInput struct {
	Host string `json:"host" jsonschema:"the domain, as the app has it"`
}

func removeDomain(ctx context.Context, p *Plan, in hostInput) error {
	d, t, _, err := p.domain(ctx, in.Host)
	if err != nil {
		var inv *actions.InvalidError
		if errors.As(err, &inv) {
			return already("%s", inv.Message)
		}
		return err
	}
	p.title("Remove %s from %s", d.Host, t.App)
	p.row(d.Host, "An address of "+t.App, "Removed")
	p.careful(d.Host + " stops working for visitors.")
	if d.BasicAuth != "" {
		p.step("Remove "+d.Host, "domain.remove", map[string]any{"id": d.ID}, "", nil) // its password is not known, so it cannot be made again
		return nil
	}
	p.step("Remove "+d.Host, "domain.remove", map[string]any{"id": d.ID}, "Add "+d.Host+" again",
		back("Add "+d.Host+" again", "domain.add", map[string]any{"serviceId": t.ID, "host": d.Host, "forceHttps": d.ForceHTTPS, "wwwRedirect": d.WWWRedirect, "pathPrefix": d.PathPrefix, "role": d.Role}))
	return nil
}

// Databases.

var databaseChanges = []Change{
	change(Change{Name: "create_database", Group: "Databases", Label: "Create a database and link it",
		About: "Create a database in an app's environment, link it to parts of the app, and deploy them. engine is postgres, redis, valkey, mariadb, mysql or clickhouse."}, createDatabase),
	change(Change{Name: "set_database_size", Group: "Databases", Label: "Change its size",
		About: "Change a database's memory (MB, 0 for no limit) or CPU limit. It restarts once; its data stays."}, databaseSize),
	change(Change{Name: "update_database", Group: "Databases", Label: "Update it to a newer minor version",
		About: "Update a database to the newest minor version of what it runs."}, updateDatabase),
	change(Change{Name: "upgrade_database", Group: "Databases", Label: "Try or run an upgrade to a new major version",
		About: "Try an upgrade to a new major version on a copy (try), or run one that was tried (run). Only owners approve these."}, upgradeDatabase),
	change(Change{Name: "stop_or_start_database", Group: "Databases", Label: "Stop and start it",
		About: "Stop a database (its data is kept) or start it again."}, stopStartDatabase),
	change(Change{Name: "query_database", Group: "Databases", Label: "Read data in a database", Off: true,
		Hint:  "What it reads is sent to the AI.",
		About: "Run one read-only SQL question in a PostgreSQL or ClickHouse database. Read the answer with get_request once a person approved it."}, queryDatabase),
}

type createDatabaseInput struct {
	AppInput
	Name    string   `json:"name" jsonschema:"the database part's name, such as db or cache"`
	Engine  string   `json:"engine" jsonschema:"postgres, redis, valkey, mariadb, mysql or clickhouse"`
	Version string   `json:"version,omitempty" jsonschema:"the major version; the newest when left out"`
	LinkTo  []string `json:"linkTo,omitempty" jsonschema:"parts that get its address as a variable"`
}

func createDatabase(ctx context.Context, p *Plan, in createDatabaseInput) error {
	e, err := p.env(ctx, in.AppInput)
	if err != nil {
		return err
	}
	name, err := services.CheckName(in.Name)
	if err != nil {
		return err
	}
	newest := databases.Newest(in.Engine)
	if newest == "" {
		return actions.Invalid("engine is postgres, redis, valkey, mariadb, mysql or clickhouse.")
	}
	version := strings.TrimSpace(in.Version)
	if version == "" {
		version = newest
	}
	list, err := services.InEnvironment(ctx, p.tx, p.call.WorkspaceID, e.ID)
	if err != nil {
		return err
	}
	if slices.ContainsFunc(list, func(s services.Service) bool { return strings.EqualFold(s.Name, name) }) {
		return already("%s has a part called %s.", e.where(), name)
	}
	what := databases.EngineName(in.Engine) + " " + version
	p.title("Create a %s database for %s", databases.EngineName(in.Engine), e.where())
	p.row("New database", "", name+", "+what)
	p.step("Create "+name, "database.create", map[string]any{"environmentId": e.ID, "name": name, "engine": in.Engine, "version": version}, "", nil)
	var ids []uuid.UUID
	var names []string
	for _, n := range in.LinkTo {
		t, err := p.appPart(ctx, PartInput{App: in.App, Environment: in.Environment, Part: n})
		if err != nil {
			return err
		}
		ids, names = append(ids, t.ID), append(names, t.Name)
		p.deployAfter(t)
	}
	if len(ids) > 0 {
		p.row("Linked to", "", words(names))
		p.step("Link it to "+words(names), "database.link", map[string]any{"serviceIds": ids}, "", nil)
		p.last().Take = map[string]string{"databaseId": "id"}
		p.effect("Its address is added to " + words(names) + ", which " + map[bool]string{true: "is", false: "are"}[len(ids) == 1] + " deployed with it.")
	} else {
		p.effect("It starts with the next deploy of a part linked to it.")
	}
	return nil
}

type databaseSizeInput struct {
	PartInput
	MemoryMB *int64   `json:"memoryMb,omitempty" jsonschema:"the memory limit in MB; 0 for none"`
	CPU      *float64 `json:"cpu,omitempty" jsonschema:"the CPU limit in cores; 0 for none"`
}

func databaseSize(ctx context.Context, p *Plan, in databaseSizeInput) error {
	t, err := p.database(ctx, in.PartInput)
	if err != nil {
		return err
	}
	mem, cpu := t.Settings.MemoryBytes, t.Settings.CPU
	var was []string
	if in.MemoryMB != nil && *in.MemoryMB<<20 != mem {
		p.row(t.Name+" memory", size(mem), size(*in.MemoryMB<<20))
		was = append(was, size(mem))
		mem = *in.MemoryMB << 20
	}
	if in.CPU != nil && *in.CPU != cpu {
		p.row(t.Name+" CPU", cores(cpu), cores(*in.CPU))
		was = append(was, cores(cpu))
		cpu = *in.CPU
	}
	if len(was) == 0 {
		return already("%s has that memory and CPU.", t.where())
	}
	p.title("Change the size of %s", t.where())
	p.effect("The database restarts once. The parts that use it cannot save for a few seconds; its data stays.")
	p.step("Give "+t.Name+" its new size", "database.size", map[string]any{"databaseId": t.ID, "memoryBytes": mem, "cpu": cpu}, "Set it back to "+words(was),
		back("Give "+t.Name+" its old size", "database.size", map[string]any{"databaseId": t.ID, "memoryBytes": t.Settings.MemoryBytes, "cpu": t.Settings.CPU}))
	p.last().Wait = true
	return nil
}

func updateDatabase(ctx context.Context, p *Plan, in PartInput) error {
	t, err := p.database(ctx, in)
	if err != nil {
		return err
	}
	d, err := databases.Of(t.Service)
	if err != nil {
		return err
	}
	var running, newest string
	err = p.tx.QueryRow(ctx, `select running, newest from database_versions where service_id = $1`, t.ID).Scan(&running, &newest)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (running == "" || newest == "" || !databases.NewerVersion(newest, running))) {
		return already("%s runs the newest version Stackstead knows of.", t.where())
	}
	if err != nil {
		return err
	}
	engine := databases.EngineName(d.Engine)
	p.title("Update %s to %s %s", t.where(), engine, newest)
	p.row(t.Name, engine+" "+running, engine+" "+newest)
	p.effect("The database restarts once. The parts that use it cannot save for a few seconds; its data stays.")
	p.Steps = append(p.Steps, Step{Label: "Update " + t.Name, Action: "database.update", Wait: true, Input: input(map[string]any{"databaseId": t.ID})})
	return nil
}

type upgradeInput struct {
	PartInput
	Version string `json:"version" jsonschema:"the major version to go to"`
	Do      string `json:"do" jsonschema:"try (on a copy) or run (the live database, after a try that worked)"`
}

func upgradeDatabase(ctx context.Context, p *Plan, in upgradeInput) error {
	t, err := p.database(ctx, in.PartInput)
	if err != nil {
		return err
	}
	d, err := databases.Of(t.Service)
	if err != nil {
		return err
	}
	engine := databases.EngineName(d.Engine)
	if d.Version == in.Version {
		return already("%s runs %s %s.", t.where(), engine, d.Version)
	}
	body := map[string]any{"databaseId": t.ID, "version": in.Version}
	switch in.Do {
	case "try":
		p.title("Try %s %s on a copy of %s", engine, in.Version, t.where())
		p.row("Tried on a copy", engine+" "+d.Version, engine+" "+in.Version)
		p.effect("The live database is not touched.")
		p.step("Start the try", "database.upgrade.rehearse", body, "", nil)
	case "run":
		p.title("Upgrade %s to %s %s", t.where(), engine, in.Version)
		p.row(t.Name, engine+" "+d.Version, engine+" "+in.Version)
		p.effect("The app is away while its data is moved. The old data is kept for 7 days, and a person can go back to it.")
		p.careful("The app is not available while its database is upgraded.")
		p.step("Start the upgrade", "database.upgrade.run", body, "", nil)
	default:
		return actions.Invalid("do is try or run.")
	}
	return nil
}

type stopStartDatabaseInput struct {
	PartInput
	Do string `json:"do" jsonschema:"stop or start"`
}

func stopStartDatabase(ctx context.Context, p *Plan, in stopStartDatabaseInput) error {
	t, err := p.database(ctx, in.PartInput)
	if err != nil {
		return err
	}
	body := map[string]any{"databaseId": t.ID}
	stopped := t.Settings.Paused
	switch {
	case in.Do == "stop" && stopped:
		return already("%s is stopped.", t.where())
	case in.Do == "start" && !stopped:
		return already("%s is not stopped.", t.where())
	case in.Do == "stop":
		p.title("Stop %s", t.where())
		p.row(t.where(), "Running", "Stopped")
		p.careful("The parts that use " + t.Name + " cannot reach it until it starts again.")
		p.step("Stop "+t.Name, "database.stop", body, "Start it again", back("Start "+t.Name, "database.start", body))
	case in.Do == "start":
		p.title("Start %s", t.where())
		p.row(t.where(), "Stopped", "Running")
		p.step("Start "+t.Name, "database.start", body, "Stop it again", back("Stop "+t.Name, "database.stop", body))
	default:
		return actions.Invalid("do is stop or start.")
	}
	return nil
}

type queryInput struct {
	PartInput
	SQL string `json:"sql" jsonschema:"one SQL question; it can only read"`
}

func queryDatabase(ctx context.Context, p *Plan, in queryInput) error {
	t, err := p.database(ctx, in.PartInput)
	if err != nil {
		return err
	}
	d, err := databases.Of(t.Service)
	if err != nil {
		return err
	}
	if d.Engine != databases.Postgres && d.Engine != databases.ClickHouse {
		return actions.Invalid("Only a PostgreSQL or ClickHouse database can be read this way.")
	}
	sql := strings.TrimSpace(in.SQL)
	if sql == "" {
		return actions.Invalid("Give the SQL question.")
	}
	p.title("Read data in %s", t.where())
	p.row("Question", "", sql)
	p.effect("It can only read. The answer is sent to the AI.")
	p.step("Ask "+t.Name, "database.inside.query", map[string]any{"databaseId": t.ID, "sql": sql}, "", nil)
	p.last().Answer = true
	return nil
}

// Backups.

var backupChanges = []Change{
	change(Change{Name: "back_up_now", Group: "Backups", Label: "Back up now",
		About: "Back up one part now, as its plan does every night."}, backUpNow),
	change(Change{Name: "set_backup_plan", Group: "Backups", Label: "Choose what is backed up",
		About: "Choose the backup plan a part follows, by name. It never stops a part's backups."}, setBackupPlan),
	change(Change{Name: "test_restore", Group: "Backups", Label: "Test a restore",
		About: "Restore a part's newest backup, or the one before a time, into a test copy beside the live part. Nothing live changes."}, testRestore),
	change(Change{Name: "restore", Group: "Backups", Label: "Restore over live data",
		Hint:  "Shows a warning, and needs a tick from you.",
		About: "Replace a part's live data with its newest backup, or the one before a time."}, restore),
}

func backUpNow(ctx context.Context, p *Plan, in PartInput) error {
	t, err := p.part(ctx, in)
	if err != nil {
		return err
	}
	a, err := backups.AttachmentOf(ctx, p.tx, t.ID)
	if err != nil {
		return err
	}
	if a == nil {
		return actions.Invalid(t.where() + " has no backup plan. Give it one with set_backup_plan.")
	}
	p.title("Back up %s now", t.where())
	p.row(t.Name, "", "Backed up now")
	p.effect("Nothing stops while it runs.")
	p.step("Start the backup", "backup.run", map[string]any{"serviceId": t.ID}, "", nil)
	return nil
}

type backupPlanInput struct {
	PartInput
	Plan string `json:"plan" jsonschema:"the backup plan's name"`
}

func setBackupPlan(ctx context.Context, p *Plan, in backupPlanInput) error {
	t, err := p.part(ctx, in.PartInput)
	if err != nil {
		return err
	}
	list, err := backups.Policies(ctx, p.tx, p.call.WorkspaceID)
	if err != nil {
		return err
	}
	a, err := backups.AttachmentOf(ctx, p.tx, t.ID)
	if err != nil {
		return err
	}
	var to *backups.Policy
	from := "Not backed up"
	var names []string
	for i, x := range list {
		names = append(names, x.Name)
		if strings.EqualFold(x.Name, strings.TrimSpace(in.Plan)) {
			to = &list[i]
		}
		if a != nil && a.PolicyID == x.ID {
			from = x.Name
		}
	}
	switch {
	case len(list) == 0:
		return actions.Invalid("This workspace has no backup plan yet. A person sets the first one up under Backups.")
	case to == nil:
		return actions.Invalid("The backup plans are " + words(names) + ". Name one of them.")
	case a != nil && a.PolicyID == to.ID:
		return already("%s follows the plan %s.", t.where(), to.Name)
	}
	lost, ask, err := backups.AttachLost(ctx, p.tx, p.call.WorkspaceID, t.ID, *to)
	if err != nil {
		return err
	}
	parts := backups.PartsOf(t.Kind)
	body := map[string]any{"serviceId": t.ID, "policyId": to.ID, "parts": parts}
	if ask {
		body["confirmLower"], body["confirmedRemoves"] = true, lost
		p.careful(to.Name + " keeps fewer backups: " + strconv.Itoa(lost) + " older ones are removed at the next backup.")
	}
	p.title("Back up %s with the plan %s", t.where(), to.Name)
	p.row(t.Name+" backups", from, to.Name)
	p.effect("It applies from the next backup.")
	p.step("Change the plan", "backup.attach", body, "", nil)
	if !ask && a != nil {
		p.last().Undo = back("Put the old plan back", "backup.attach", map[string]any{"serviceId": t.ID, "policyId": a.PolicyID, "parts": a.Parts})
		p.Undo = append(p.Undo, "Back it up with "+from+" again")
	}
	return nil
}

type restoreIn struct {
	PartInput
	Before time.Time `json:"before,omitzero" jsonschema:"use the newest backup made before this time (RFC 3339); now when left out"`
}

// point is the newest backup of the part before a time: when, where, and of what.
func (p *Plan) point(ctx context.Context, t target, before time.Time) (at time.Time, storage uuid.UUID, parts []string, err error) {
	if before.IsZero() {
		before = p.d.now()
	}
	err = p.tx.QueryRow(ctx, `select finished_at, storage_id from backup_runs where service_id = $1 and status = 'succeeded' and snapshot_id <> ''
		and part in ('database', 'volumes') and finished_at <= $2 order by finished_at desc limit 1`, t.ID, before).Scan(&at, &storage)
	if errors.Is(err, pgx.ErrNoRows) {
		return at, storage, nil, actions.Invalid("There is no backup of " + t.where() + " from before then.")
	}
	part := backups.PartVolumes
	if t.Kind == services.KindDatabase {
		part = backups.PartDatabase
	}
	return at, storage, []string{part}, err
}

func testRestore(ctx context.Context, p *Plan, in restoreIn) error {
	t, err := p.part(ctx, in.PartInput)
	if err != nil {
		return err
	}
	at, storage, parts, err := p.point(ctx, t, in.Before)
	if err != nil {
		return err
	}
	p.title("Test a restore of %s", t.where())
	p.row("Test copy", "", t.Name+" as it was on "+at.UTC().Format("2 Jan 15:04 UTC"))
	p.effect("Nothing live changes. The copy is under Backups, where a person looks at it and removes it.")
	p.step("Start the test copy", "backup.restore.start", map[string]any{"serviceId": t.ID, "storageId": storage, "at": at, "parts": parts}, "", nil)
	return nil
}

func restore(ctx context.Context, p *Plan, in restoreIn) error {
	t, err := p.part(ctx, in.PartInput)
	if err != nil {
		return err
	}
	at, storage, parts, err := p.point(ctx, t, in.Before)
	if err != nil {
		return err
	}
	when := at.UTC().Format("2 Jan 15:04 UTC")
	p.title("Restore %s from %s", t.where(), when)
	p.row(t.where()+" data", "As it is now", "As it was on "+when)
	p.careful("Everything saved in " + t.where() + " since " + when + " is replaced.")
	p.effect("It is restored into a copy and checked first; the live data is replaced only when the checks pass. A person can undo it under Backups.")
	p.step("Start the restore", "backup.restore.replace", map[string]any{"serviceId": t.ID, "storageId": storage, "at": at, "parts": parts, "confirmName": t.Name}, "", nil)
	return nil
}
