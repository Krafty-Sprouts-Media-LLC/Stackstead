package airequests

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Who names the AI at the start of a sentence, and who inside one.
func (r Request) Who() string {
	if w := r.who(); strings.HasPrefix(w, "the ") || strings.HasPrefix(w, "an ") {
		return strings.ToUpper(w[:1]) + w[1:]
	}
	return r.who()
}

// How says how a request ended, after "was".
func (r Request) How() string {
	switch r.State {
	case Done:
		return "approved and done"
	case Failed:
		return "approved, and did not work"
	case Declined:
		return "declined"
	case Withdrawn:
		return "taken back by it"
	}
	return "not decided in a week, so it ended"
}

func (r Request) who() string {
	if r.Source == "assistant" {
		return "the assistant"
	}
	if r.Client != "" {
		return r.Client
	}
	return "an AI client"
}

type decideInput struct {
	ID      uuid.UUID         `json:"id"`
	Secrets map[string]string `json:"secrets"`
	Careful bool              `json:"careful"`
	Reason  string            `json:"reason"`
}

// RegisterActions adds a person's side: approving, declining and undoing a
// request, and which changes an AI may ask for. None is ever an AI's.
func (d *Deps) RegisterActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "ai.request.approve", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in decideInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			r, err := d.waiting(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if len(r.Careful) > 0 && !in.Careful {
				return actions.Result{}, actions.Invalid("Tick that you know what it replaces first.")
			}
			for _, n := range r.Secrets {
				if strings.TrimSpace(in.Secrets[n]) == "" {
					return actions.Result{}, actions.Invalid("Type the value of " + n + " first.")
				}
			}
			if _, err := tx.Exec(ctx, `update ai_requests set state = 'running', step = 0, reason = '', decided_by = $2, decided_at = $3 where id = $1`, r.ID, c.Actor.Label, d.now()); err != nil {
				return actions.Result{}, err
			}
			call := actions.Call{Actor: c.Actor, WorkspaceID: c.WorkspaceID}
			secrets := in.Secrets
			return actions.Result{Output: map[string]any{"ok": true},
				Activity:    r.entry("Approved what " + r.who() + " asked for: " + r.Title),
				AfterCommit: func() { go d.run(call, r, secrets) }}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "ai.request.decline", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in decideInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			r, err := d.waiting(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			why := strings.TrimSpace(in.Reason)
			if rs := []rune(why); len(rs) > MaxWhy {
				why = string(rs[:MaxWhy])
			}
			if _, err := tx.Exec(ctx, `update ai_requests set state = 'declined', reason = $2, decided_by = $3, decided_at = $4, finished_at = $4 where id = $1`,
				r.ID, why, c.Actor.Label, d.now()); err != nil {
				return actions.Result{}, err
			}
			r.State = Declined
			return actions.Result{Output: map[string]any{"ok": true}, Activity: r.entry("Declined what " + r.who() + " asked for: " + r.Title),
				AfterCommit: func() { d.settled(context.Background(), r) }}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "ai.request.undo", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in decideInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			r, err := d.get(ctx, tx, c.Actor, c.WorkspaceID, in.ID, " for update of r")
			switch {
			case err != nil:
				return actions.Result{}, err
			case !r.MayDecide:
				return actions.Result{}, actions.ErrForbidden
			case r.State != Done || !r.CanUndo:
				return actions.Result{}, actions.Invalid("There is nothing here to undo.")
			case r.UndoneAt != nil:
				return actions.Result{}, actions.Invalid("This was undone already.")
			}
			if _, err := tx.Exec(ctx, `update ai_requests set undone_at = $2 where id = $1`, r.ID, d.now()); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: r.entry("Undid what " + r.who() + " asked for: " + r.Title)}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "ai.changes.set", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				Change  string
				Allowed bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			ch, ok := find(in.Change)
			if !ok {
				return actions.Result{}, projects.ErrNotFound
			}
			if _, err := tx.Exec(ctx, `insert into ai_changes (workspace_id, change, allowed) values ($1, $2, $3)
				on conflict (workspace_id, change) do update set allowed = excluded.allowed`, c.WorkspaceID, ch.Name, in.Allowed); err != nil {
				return actions.Result{}, err
			}
			what := "An AI may no longer ask to: "
			if in.Allowed {
				what = "An AI may now ask to: "
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: what + ch.Label, TargetKind: "workspace", TargetID: c.WorkspaceID.String()}}, nil
		},
	})
}

func (r Request) entry(summary string) activity.Entry {
	e := activity.Entry{Summary: summary, TargetKind: "workspace", TargetID: r.WorkspaceID.String()}
	if r.ProjectID != nil {
		e.TargetKind, e.TargetID = "project", r.ProjectID.String()
	}
	return e
}

// waiting locks a request that still waits and that the caller may decide.
func (d *Deps) waiting(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (Request, error) {
	r, err := d.get(ctx, tx, c.Actor, c.WorkspaceID, id, " for update of r")
	switch {
	case err != nil:
		return r, err
	case !r.MayDecide:
		return r, actions.ErrForbidden
	case r.State == Expired:
		return r, actions.Invalid("This waited more than a week, so it ended. The AI can ask again.")
	case r.State != Waiting:
		return r, actions.Invalid("This was already decided.")
	}
	return r, nil
}

// Approve runs a request as the person approving it. First it is worked out
// again: when it would now do something else than was shown, the new plan is
// kept and ErrChanged returned, for the person to look again.
func (d *Deps) Approve(ctx context.Context, c actions.Call, id uuid.UUID, secrets map[string]string, careful bool) error {
	r, err := d.get(ctx, d.Pool, c.Actor, c.WorkspaceID, id, "")
	if err != nil {
		return err
	}
	if r.State == Waiting && r.MayDecide {
		var plan *Plan
		err := d.readOnly(ctx, func(tx pgx.Tx) error {
			var err error
			plan, err = d.prepare(ctx, tx, actions.Call{Actor: c.Actor, WorkspaceID: c.WorkspaceID}, r.body.Wanted)
			return err
		})
		var so *alreadyError
		var inv *actions.InvalidError
		switch {
		case errors.As(err, &so):
			return actions.Invalid("There is nothing left to do. " + so.msg + " Decline it.")
		case errors.As(err, &inv):
			return actions.Invalid("This can no longer be done. " + inv.Message)
		case err != nil:
			return err
		}
		if !same(plan, r.body.Plan) {
			role, err := d.minRole(plan)
			if err != nil {
				return err
			}
			r.body.Plan = plan
			sealed, err := d.seal(r.ID, r.body)
			if err != nil {
				return err
			}
			if _, err := d.Pool.Exec(ctx, `update ai_requests set sealed = $2, title = $3, min_role = $4 where id = $1 and state = 'waiting'`, r.ID, sealed, plan.Title(), string(role)); err != nil {
				return err
			}
			return ErrChanged
		}
	}
	c.Input = input(decideInput{ID: id, Secrets: secrets, Careful: careful})
	_, err = d.Registry.Execute(ctx, "ai.request.approve", c)
	return err
}

// run does an approved request's steps, one after the other. When one fails
// it takes back those before it, as far as they can be.
func (d *Deps) run(c actions.Call, r Request, secrets map[string]string) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Hour)
	defer cancel()
	steps := r.body.Plan.Steps
	outs := map[string]string{}
	for i, s := range steps {
		out, err := d.do(ctx, c, s, secrets, outs)
		steps[i].Out = maps.Clone(outs)
		if err != nil {
			reason := s.Label + ": " + d.said(err)
			reason += d.takeBack(ctx, c, steps[:i])
			d.end(ctx, r, Failed, reason)
			return
		}
		if out != "" {
			if len(out) > MaxResult {
				out = out[:MaxResult] + "\n(cut: the answer was longer)"
			}
			r.body.Result = out
		}
		if _, err := d.Pool.Exec(ctx, `update ai_requests set step = $2 where id = $1`, r.ID, i+1); err != nil {
			d.logf("airequests: could not note a step: %v", err)
		}
	}
	d.end(ctx, r, Done, "")
}

func (d *Deps) end(ctx context.Context, r Request, state, reason string) {
	ctx = context.WithoutCancel(ctx)
	sealed, err := d.seal(r.ID, r.body)
	if err == nil {
		_, err = d.Pool.Exec(ctx, `update ai_requests set state = $2, reason = $3, finished_at = $4, sealed = $5 where id = $1`, r.ID, state, reason, d.now(), sealed)
	}
	if err != nil {
		d.logf("airequests: could not note the end of a request: %v", err)
	}
	r.State, r.Reason = state, reason
	d.settled(ctx, r)
}

// MaxResult is the longest answer kept for the AI, in bytes.
const MaxResult = 16 << 10

// do runs one step with what the steps before gave (outs, added to), and,
// when it starts a deploy, waits for its end.
func (d *Deps) do(ctx context.Context, c actions.Call, s Step, secrets, outs map[string]string) (string, error) {
	c.Input = s.Input
	if s.Secret != "" || len(s.Secrets) > 0 || len(s.Take) > 0 {
		m := map[string]any{}
		if err := json.Unmarshal(s.Input, &m); err != nil {
			return "", err
		}
		if s.Secret != "" {
			m["value"] = secrets[s.Secret]
		}
		if len(s.Secrets) > 0 {
			vals, _ := m["values"].(map[string]any)
			if vals == nil {
				vals = map[string]any{}
			}
			for _, n := range s.Secrets {
				vals[n] = secrets[n]
			}
			m["values"] = vals
		}
		for field, name := range s.Take {
			if outs[name] == "" {
				return "", actions.Invalid("a step before it gave nothing to go on with.")
			}
			m[field] = outs[name]
		}
		c.Input = input(m)
	}
	switch s.Action {
	case "terminal.open":
		var in struct {
			ServiceID uuid.UUID `json:"serviceId"`
			Command   string    `json:"command"`
		}
		if err := json.Unmarshal(c.Input, &in); err != nil {
			return "", err
		}
		return d.Command(ctx, c, in.ServiceID, in.Command)
	case "files.upload":
		var f File
		if err := json.Unmarshal(c.Input, &f); err != nil {
			return "", err
		}
		return "", d.PutFile(ctx, c, f)
	}
	out, err := d.Registry.Execute(ctx, s.Action, c)
	if err != nil {
		return "", err
	}
	m, _ := out.(map[string]any)
	var ids []uuid.UUID
	for k, v := range m {
		switch v := v.(type) {
		case uuid.UUID:
			outs[k] = v.String()
			if k == "deploymentId" {
				ids = append(ids, v)
			}
		case []uuid.UUID:
			if k == "deploymentIds" {
				ids = append(ids, v...)
			}
		}
	}
	if s.Action == "database.inside.query" {
		var in struct{ SQL string }
		_ = json.Unmarshal(c.Input, &in)
		server, _ := m["serverId"].(uuid.UUID)
		if d.Query == nil {
			return "", actions.Invalid("this control server cannot read databases.")
		}
		return d.Query(ctx, server, m["ref"], in.SQL)
	}
	if !s.Wait {
		return "", nil
	}
	return "", d.follow(ctx, c.WorkspaceID, ids)
}

// follow waits until every deploy ended, and gives the first one's failure.
func (d *Deps) follow(ctx context.Context, ws uuid.UUID, ids []uuid.UUID) error {
	poll := d.Poll
	if poll <= 0 {
		poll = 2 * time.Second
	}
	for len(ids) > 0 {
		x, err := deploys.Get(ctx, d.Pool, ws, ids[0])
		if err != nil {
			return err
		}
		switch x.Status {
		case deploys.StatusSucceeded:
			ids = ids[1:]
			continue
		case deploys.StatusFailed, deploys.StatusCancelled:
			if x.Reason == "" {
				return actions.Invalid("the deploy did not finish. What ran before still runs.")
			}
			return actions.Invalid(x.Reason)
		}
		select {
		case <-ctx.Done():
			return actions.Invalid("it did not end within three hours.")
		case <-time.After(poll):
		}
	}
	return nil
}

// takeBack undoes the steps done, last first, and says how that went.
func (d *Deps) takeBack(ctx context.Context, c actions.Call, done []Step) string {
	if len(done) == 0 {
		return " Nothing was changed."
	}
	var left []string
	deployed := false
	for _, s := range slices.Backward(done) {
		deployed = deployed || s.Wait
		if s.Undo == nil {
			if !s.Wait {
				left = append(left, s.Label)
			}
			continue
		}
		if _, err := d.do(ctx, c, *s.Undo, nil, maps.Clone(s.Out)); err != nil {
			d.logf("airequests: could not take a step back: %v", err)
			left = append(left, s.Label)
		}
	}
	if deployed {
		for _, s := range done {
			if s.Wait {
				s.Wait = false // started, not waited for: the failure is what matters now
				if _, err := d.do(ctx, c, s, nil, map[string]string{}); err != nil {
					left = append(left, s.Label)
				}
			}
		}
	}
	if len(left) > 0 {
		slices.Reverse(left)
		return " These steps were done and stay: " + strings.Join(left, "; ") + "."
	}
	return " What it had changed was put back."
}

// Undo takes back a finished request, as the person. It refuses when someone
// changed the same things since: undoing would lose that.
func (d *Deps) Undo(ctx context.Context, c actions.Call, id uuid.UUID) error {
	r, err := d.get(ctx, d.Pool, c.Actor, c.WorkspaceID, id, "")
	if err != nil {
		return err
	}
	if r.State == Done && r.MayDecide && r.UndoneAt == nil {
		err := d.readOnly(ctx, func(tx pgx.Tx) error {
			_, err := d.prepare(ctx, tx, actions.Call{Actor: c.Actor, WorkspaceID: c.WorkspaceID}, r.body.Wanted)
			return err
		})
		var so *alreadyError
		if !errors.As(err, &so) {
			return actions.Invalid("Something it changed was changed again since, so undoing it would lose that. Change it by hand instead.")
		}
	}
	c.Input = input(decideInput{ID: id})
	if _, err := d.Registry.Execute(ctx, "ai.request.undo", c); err != nil {
		return err
	}
	call := actions.Call{Actor: c.Actor, WorkspaceID: c.WorkspaceID}
	if said := d.takeBack(ctx, call, r.body.Plan.Steps); strings.HasPrefix(said, " These") {
		return actions.Invalid("Not all of it could be undone." + said)
	}
	return nil
}

// said is an error in words for people: Stackstead's own sentences only.
func (d *Deps) said(err error) string {
	var inv *actions.InvalidError
	var running *deploys.RunningError
	switch {
	case errors.As(err, &inv):
		return inv.Message
	case errors.As(err, &running):
		return running.Error()
	case errors.Is(err, actions.ErrForbidden):
		return "the person who approved it may not do this."
	case errors.Is(err, projects.ErrNotFound):
		return "what it is about is no longer there."
	}
	d.logf("airequests: a step failed: %v", err)
	return "something went wrong on the control server."
}
