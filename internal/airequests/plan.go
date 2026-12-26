package airequests

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Plan is what a request does, as Stackstead works it out from the input.
type Plan struct {
	Titles  []string `json:"titles"`
	Rows    []Row    `json:"rows"`
	Effects []string `json:"effects"`
	// Careful are warnings the person must tick before approving.
	Careful []string `json:"careful,omitempty"`
	// Secrets are the values the person types when approving, by name.
	Secrets []string `json:"secrets,omitempty"`
	// Undo says how to take it back: "Set it back to 512 MB".
	Undo  []string `json:"undo,omitempty"`
	Steps []Step   `json:"steps"`

	Project *uuid.UUID `json:"project,omitempty"`

	d    *Deps
	tx   pgx.Tx
	call actions.Call
	// deploys are the parts to deploy once, after every other step.
	deploys []deployment
	// several is set when the changes are about more than one app.
	several bool
}

type deployment struct {
	env   uuid.UUID
	app   string
	parts []uuid.UUID
	names []string
}

func (p *Plan) title(format string, a ...any) { p.Titles = append(p.Titles, fmt.Sprintf(format, a...)) }
func (p *Plan) row(label, from, to string) {
	p.Rows = append(p.Rows, Row{Label: label, From: from, To: to})
}

// hidden is a row whose From is a variable's value, which no AI reads.
func (p *Plan) hidden(label, from, to string) {
	p.Rows = append(p.Rows, Row{Label: label, From: from, To: to, Hidden: from != ""})
}

func (p *Plan) effect(s string) {
	if !slices.Contains(p.Effects, s) {
		p.Effects = append(p.Effects, s)
	}
}
func (p *Plan) careful(s string) { p.Careful = append(p.Careful, s) }

// step adds an action; undo (may be nil) takes it back, in the words undoWords.
func (p *Plan) step(label, action string, in any, undoWords string, undo *Step) {
	p.Steps = append(p.Steps, Step{Label: label, Action: action, Input: input(in), Undo: undo})
	if undo != nil {
		p.Undo = append(p.Undo, undoWords)
	}
}

func back(label, action string, in any) *Step {
	return &Step{Label: label, Action: action, Input: input(in)}
}

// last is the step added last, to say more about it.
func (p *Plan) last() *Step { return &p.Steps[len(p.Steps)-1] }

// about notes which app the plan is about, for who may see it.
func (p *Plan) about(project uuid.UUID) {
	if p.Project != nil && *p.Project != project {
		p.several = true
	}
	p.Project = &project
}

// deployAfter deploys the part once the plan's other steps are done.
func (p *Plan) deployAfter(t target) {
	i := slices.IndexFunc(p.deploys, func(d deployment) bool { return d.env == t.EnvironmentID })
	if i < 0 {
		p.deploys = append(p.deploys, deployment{env: t.EnvironmentID, app: t.App})
		i = len(p.deploys) - 1
	}
	d := &p.deploys[i]
	if !slices.Contains(d.parts, t.ID) {
		d.parts, d.names = append(d.parts, t.ID), append(d.names, t.Name)
	}
}

// alreadyError is a change that is already so: nothing to do for it. A
// request whose every change is so is also how Undo knows that nobody
// changed the same things since.
type alreadyError struct{ msg string }

func (e *alreadyError) Error() string { return e.msg }

func already(format string, a ...any) error { return &alreadyError{fmt.Sprintf(format, a...)} }

// everything refuses a call that sees only some apps, for a change that is
// about none of them: a server, a new app, a move.
func (p *Plan) everything(ctx context.Context) error {
	all, _, err := projects.VisibleTo(ctx, p.tx, p.call)
	if err == nil && !all {
		err = actions.Invalid("This needs a connection that sees every app; this one sees only some.")
	}
	return err
}

// words joins names as people say them: a, b and c.
func words(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// prepare works out the plan of the changes wanted, as c would run them.
// Nothing is changed: it reads in tx, which the caller rolls back.
func (d *Deps) prepare(ctx context.Context, tx pgx.Tx, c actions.Call, wanted []Wanted) (*Plan, error) {
	p := &Plan{d: d, tx: tx, call: c}
	allowed, err := Allowed(ctx, tx, c.WorkspaceID)
	if err != nil {
		return nil, err
	}
	var already []string
	for i, w := range wanted {
		ch, ok := find(w.Change)
		if !ok {
			return nil, actions.Invalid("There is no change called " + w.Change + ". list_changes names them all.")
		}
		if !allowed[ch.Name] {
			return nil, actions.Invalid(ch.Label + " is turned off for AIs in this workspace. A person can turn it on under AI, What it may do.")
		}
		if err := ch.plan(ctx, p, w.Input); err != nil {
			var so *alreadyError
			if errors.As(err, &so) {
				already = append(already, so.msg)
				continue
			}
			var inv *actions.InvalidError
			switch {
			case errors.Is(err, projects.ErrNotFound):
				err = actions.Invalid("What " + w.Change + " names was not found among what this person may see.")
			case errors.As(err, &inv) && len(wanted) > 1:
				err = actions.Invalid("Change " + strconv.Itoa(i+1) + ", " + w.Change + ": " + inv.Message)
			}
			return nil, err
		}
	}
	for _, x := range p.deploys {
		p.Steps = append(p.Steps, Step{Label: "Deploy " + words(x.names), Action: "deploy.start_app", Wait: true,
			Input: input(map[string]any{"environmentId": x.env, "serviceIds": x.parts})})
	}
	if len(p.Steps) == 0 {
		return nil, &alreadyError{strings.Join(already, " ")}
	}
	return p, nil
}

// minRole is the least role that may approve the plan: that of its most
// demanding step.
func (d *Deps) minRole(p *Plan) (tenancy.Role, error) {
	least := tenancy.RoleDeveloper
	for _, s := range p.Steps {
		def, ok := d.Registry.Definition(s.Action)
		if !ok || def.InstanceLevel || def.Self || def.Risk == actions.RiskNeverAI {
			// The catalogue must never reach these; a mistake in it fails here.
			return "", fmt.Errorf("airequests: %s may not be asked for", s.Action)
		}
		if def.MinRole.AtLeast(least) {
			least = def.MinRole
		}
	}
	return least, nil
}

// Title is the plan in one line.
func (p *Plan) Title() string {
	if len(p.Titles) == 0 {
		return "A change"
	}
	if n := len(p.Titles) - 1; n == 1 {
		return p.Titles[0] + ", and 1 more change"
	} else if n > 1 {
		return p.Titles[0] + ", and " + strconv.Itoa(n) + " more changes"
	}
	return p.Titles[0]
}

// CanUndo says whether one button takes the whole plan back: every step but
// a deploy has its undo.
func (p *Plan) CanUndo() bool {
	any := false
	for _, s := range p.Steps {
		if s.Undo != nil {
			any = true
		} else if !s.Wait {
			return false
		}
	}
	return any
}

// same says whether two plans do and show the same.
func same(a, b *Plan) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// target is a part an AI named, among those the call may see.
type target struct {
	services.Service
	App, Environment string
	ServerID         uuid.UUID
}

// where is the part's app and name, and its environment when it is not
// production: "Telema's worker".
func (t target) where() string {
	s := t.App + "’s " + t.Name
	if strings.EqualFold(t.App, t.Name) {
		s = t.App
	}
	if !strings.EqualFold(t.Environment, "production") {
		s += " (" + t.Environment + ")"
	}
	return s
}

// PartInput names one part of an app.
type PartInput struct {
	App         string `json:"app" jsonschema:"the app's name or id"`
	Part        string `json:"part" jsonschema:"the part's name or id, such as web or worker"`
	Environment string `json:"environment,omitempty" jsonschema:"the environment's name; production, or the app's only one, when left out"`
}

// AppInput names an app's environment.
type AppInput struct {
	App         string `json:"app" jsonschema:"the app's name or id"`
	Environment string `json:"environment,omitempty" jsonschema:"the environment's name; production, or the app's only one, when left out"`
}

type environment struct {
	ID, ProjectID, ServerID uuid.UUID
	App, Name               string
	Branch                  string
}

func (e environment) where() string {
	if strings.EqualFold(e.Name, "production") {
		return e.App
	}
	return e.App + " (" + e.Name + ")"
}

// env finds the environment an input names.
func (p *Plan) env(ctx context.Context, in AppInput) (environment, error) {
	all, ids, err := projects.VisibleTo(ctx, p.tx, p.call)
	if err != nil {
		return environment{}, err
	}
	rows, err := p.tx.Query(ctx, `select e.id, e.project_id, e.server_id, p.name, e.name, coalesce(e.git_branch, ''), e.id is not distinct from p.production_env_id
		from environments e join projects p on p.id = e.project_id
		where e.workspace_id = $1 and ($2 or p.id = any($3)) and (lower(p.name) = lower($4) or lower(p.slug) = lower($4) or p.id::text = $4) order by e.created_at`,
		p.call.WorkspaceID, all, ids, strings.TrimSpace(in.App))
	if err != nil {
		return environment{}, err
	}
	type found struct {
		environment
		production bool
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (found, error) {
		var f found
		return f, r.Scan(&f.ID, &f.ProjectID, &f.ServerID, &f.App, &f.Name, &f.Branch, &f.production)
	})
	if err != nil {
		return environment{}, err
	}
	if len(list) == 0 {
		return environment{}, actions.Invalid("There is no app called " + strings.TrimSpace(in.App) + " among those this person may see.")
	}
	want := strings.TrimSpace(in.Environment)
	var names []string
	for _, f := range list {
		names = append(names, f.Name)
		if want != "" && strings.EqualFold(f.Name, want) || want == "" && (f.production || len(list) == 1) {
			p.about(f.ProjectID)
			return f.environment, nil
		}
	}
	return environment{}, actions.Invalid(list[0].App + " has the environments " + words(names) + ". Name one of them.")
}

// part finds the part an input names.
func (p *Plan) part(ctx context.Context, in PartInput) (target, error) {
	e, err := p.env(ctx, AppInput{App: in.App, Environment: in.Environment})
	if err != nil {
		return target{}, err
	}
	list, err := services.InEnvironment(ctx, p.tx, p.call.WorkspaceID, e.ID)
	if err != nil {
		return target{}, err
	}
	want := strings.TrimSpace(in.Part)
	var names []string
	for _, s := range list {
		names = append(names, s.Name)
		if strings.EqualFold(s.Name, want) || s.ID.String() == want || want == "" && len(list) == 1 {
			return target{Service: s, App: e.App, Environment: e.Name, ServerID: e.ServerID}, nil
		}
	}
	return target{}, actions.Invalid(e.where() + " has the parts " + words(names) + ". Name one of them.")
}

// app finds a part that is not a database, and database one that is.
func (p *Plan) appPart(ctx context.Context, in PartInput) (target, error) {
	t, err := p.part(ctx, in)
	if err == nil && t.Kind == services.KindDatabase {
		err = actions.Invalid(t.Name + " is a database: use the changes for databases.")
	}
	return t, err
}

func (p *Plan) database(ctx context.Context, in PartInput) (target, error) {
	t, err := p.part(ctx, in)
	if err == nil && t.Kind != services.KindDatabase {
		err = actions.Invalid(t.Name + " is not a database Stackstead runs.")
	}
	return t, err
}

// size is bytes as people read them; 0 is no limit.
func size(b int64) string {
	switch {
	case b == 0:
		return "No limit"
	case b%(1<<30) == 0:
		return strconv.FormatInt(b>>30, 10) + " GB"
	case b >= 1<<30:
		return strconv.FormatFloat(float64(b)/(1<<30), 'f', 1, 64) + " GB"
	}
	return strconv.FormatInt(b>>20, 10) + " MB"
}

func onOff(on bool) string {
	if on {
		return "On"
	}
	return "Off"
}
