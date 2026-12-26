package airequests

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// States of a request.
const (
	Waiting   = "waiting"
	Running   = "running"
	Done      = "done"
	Failed    = "failed"
	Declined  = "declined"
	Withdrawn = "withdrawn"
	Expired   = "expired"
)

// payload is what is sealed: it can hold variable values.
type payload struct {
	Wanted []Wanted `json:"wanted"`
	Why    string   `json:"why"`
	Plan   *Plan    `json:"plan"`
	// Result is what an answering change gave back, for the AI that asked.
	Result string `json:"result,omitempty"`
}

// Request is one request, as people see it.
type Request struct {
	ID        uuid.UUID  `json:"id"`
	Source    string     `json:"source"`
	Client    string     `json:"client"`
	Person    string     `json:"person"` // whose AI it is
	ProjectID *uuid.UUID `json:"projectId"`
	Project   string     `json:"project,omitempty"`
	Title     string     `json:"title"`
	Why       string     `json:"why"`
	Rows      []Row      `json:"rows"`
	Effects   []string   `json:"effects"`
	Careful   []string   `json:"careful"`
	Secrets   []string   `json:"secrets"`
	Undo      []string   `json:"undo"`
	CanUndo   bool       `json:"canUndo"`
	Steps     []string   `json:"steps"`
	State     string     `json:"state"`
	Step      int        `json:"step"`
	Reason    string     `json:"reason,omitempty"`
	MinRole   string     `json:"minRole"`
	MayDecide bool       `json:"mayDecide"`
	DecidedBy string     `json:"decidedBy,omitempty"`
	DecidedAt *time.Time `json:"decidedAt"`
	UndoneAt  *time.Time `json:"undoneAt"`
	CreatedAt time.Time  `json:"createdAt"`
	Finished  *time.Time `json:"finishedAt"`

	WorkspaceID uuid.UUID `json:"-"`
	userID      uuid.UUID
	tokenID     *uuid.UUID
	body        payload
}

func aad(id uuid.UUID) string { return "ai_requests:" + id.String() }

const reqCols = `r.id, r.workspace_id, r.source, r.client, coalesce(u.email, ''), r.project_id, coalesce(p.name, ''), r.title, r.min_role, r.sealed, r.state, r.step, r.reason,
	r.decided_by, r.decided_at, r.undone_at, r.created_at, r.finished_at, r.user_id, r.token_id`

const reqFrom = ` from ai_requests r left join users u on u.id = r.user_id left join projects p on p.id = r.project_id `

func (d *Deps) scan(row pgx.Row) (Request, error) {
	var r Request
	var sealed []byte
	if err := row.Scan(&r.ID, &r.WorkspaceID, &r.Source, &r.Client, &r.Person, &r.ProjectID, &r.Project, &r.Title, &r.MinRole, &sealed, &r.State, &r.Step, &r.Reason,
		&r.DecidedBy, &r.DecidedAt, &r.UndoneAt, &r.CreatedAt, &r.Finished, &r.userID, &r.tokenID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			err = projects.ErrNotFound
		}
		return r, err
	}
	b, err := d.Box.Open(sealed, aad(r.ID))
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r.body); err != nil {
		return r, err
	}
	pl := r.body.Plan
	r.Why, r.Rows, r.Effects, r.Careful, r.Secrets, r.Undo, r.CanUndo = r.body.Why, orEmpty(pl.Rows), orEmpty(pl.Effects), orEmpty(pl.Careful), orEmpty(pl.Secrets), orEmpty(pl.Undo), pl.CanUndo()
	r.Steps = []string{}
	for _, s := range pl.Steps {
		r.Steps = append(r.Steps, s.Label)
	}
	if r.State == Waiting && d.now().Sub(r.CreatedAt) > KeepWaiting {
		r.State = Expired
	}
	return r, nil
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// get reads one request of the workspace that actor may see. One about no
// app (a server, a new app) is for admins and the person whose AI asked.
func (d *Deps) get(ctx context.Context, q db.Querier, a actions.Actor, ws, id uuid.UUID, lock string) (Request, error) {
	r, err := d.scan(q.QueryRow(ctx, `select `+reqCols+reqFrom+`where r.workspace_id = $1 and r.id = $2`+lock, ws, id))
	if err != nil {
		return r, err
	}
	all, ids, err := projects.Visible(ctx, q, a, ws)
	if err != nil {
		return r, err
	}
	if !sees(r, a, all, ids) {
		return r, projects.ErrNotFound
	}
	r.MayDecide = a.Role.AtLeast(tenancy.Role(r.MinRole))
	return r, nil
}

func sees(r Request, a actions.Actor, all bool, ids []uuid.UUID) bool {
	if !a.Role.AtLeast(tenancy.RoleDeveloper) {
		return false // it may show variable values
	}
	if r.ProjectID == nil {
		return a.Role.AtLeast(tenancy.RoleAdmin) || r.userID == a.UserID
	}
	if all {
		return true
	}
	for _, id := range ids {
		if id == *r.ProjectID {
			return true
		}
	}
	return false
}

// List gives the workspace's requests the person may see, newest first: the
// open ones and those that ended in the last days, or (history) every one.
func (d *Deps) List(ctx context.Context, a actions.Actor, ws uuid.UUID, history bool) ([]Request, error) {
	out := []Request{}
	if !a.Role.AtLeast(tenancy.RoleDeveloper) {
		return out, nil
	}
	all, ids, err := projects.Visible(ctx, d.Pool, a, ws)
	if err != nil {
		return nil, err
	}
	since := d.now().Add(-24 * time.Hour)
	rows, err := d.Pool.Query(ctx, `select `+reqCols+reqFrom+`where r.workspace_id = $1
		and ($2 or r.state in ('waiting', 'running') or r.finished_at > $3) order by r.created_at desc limit 200`, ws, history, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		r, err := d.scan(rows)
		if err != nil {
			return nil, err
		}
		if !sees(r, a, all, ids) || (!history && r.State == Expired) {
			continue
		}
		r.MayDecide = a.Role.AtLeast(tenancy.Role(r.MinRole))
		out = append(out, r)
	}
	return out, rows.Err()
}

// Ask makes a request of the changes wanted. It checks them as the person
// the AI acts for, so an AI never asks for more than that person may do.
func (d *Deps) Ask(ctx context.Context, c Caller, why string, wanted []Wanted) (Request, error) {
	why = strings.TrimSpace(why)
	switch {
	case !MayAsk(c.Call):
		return Request{}, actions.Invalid("This person may not make changes, so nothing was asked.")
	case len(wanted) == 0:
		return Request{}, actions.Invalid("Name at least one change. list_changes names them all.")
	case len(wanted) > MaxChanges:
		return Request{}, actions.Invalid("A request holds at most 20 changes. Ask for them in smaller steps.")
	case why == "":
		return Request{}, actions.Invalid("Say why, in a sentence or two for the person who decides.")
	}
	if r := []rune(why); len(r) > MaxWhy {
		why = string(r[:MaxWhy])
	}
	var plan *Plan
	err := d.readOnly(ctx, func(tx pgx.Tx) error {
		var err error
		plan, err = d.prepare(ctx, tx, c.Call, wanted)
		return err
	})
	var so *alreadyError
	if errors.As(err, &so) {
		return Request{}, actions.Invalid("Nothing would change. " + so.msg)
	}
	if err != nil {
		return Request{}, err
	}
	role, err := d.minRole(plan)
	if err != nil {
		return Request{}, err
	}
	if !c.Actor.Role.AtLeast(role) {
		return Request{}, actions.Invalid("The person you act for may not do this: it needs the role " + string(role) + ".")
	}
	project := plan.Project
	if plan.several {
		project = nil // about more than one app: for people who see them all
	}
	id := uuid.Must(uuid.NewV7())
	sealed, err := d.seal(id, payload{Wanted: wanted, Why: why, Plan: plan})
	if err != nil {
		return Request{}, err
	}
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return Request{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// One at a time for a person, so the limit holds.
	if _, err := tx.Exec(ctx, `select 1 from users where id = $1 for update`, c.Actor.UserID); err != nil {
		return Request{}, err
	}
	var open int
	if err := tx.QueryRow(ctx, `select count(*) from ai_requests where workspace_id = $1 and user_id = $2 and state = 'waiting' and created_at > $3`,
		c.WorkspaceID, c.Actor.UserID, d.now().Add(-KeepWaiting)).Scan(&open); err != nil {
		return Request{}, err
	}
	if open >= MaxWaiting {
		return Request{}, actions.Invalid("20 requests wait for a person already. Wait until some are decided, or withdraw one.")
	}
	if _, err := tx.Exec(ctx, `insert into ai_requests (id, workspace_id, project_id, source, client, token_id, user_id, title, min_role, sealed, created_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		id, c.WorkspaceID, project, c.Source, c.Client, c.TokenID, c.Actor.UserID, plan.Title(), string(role), sealed, d.now()); err != nil {
		return Request{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Request{}, err
	}
	r, err := d.scan(d.Pool.QueryRow(ctx, `select `+reqCols+reqFrom+`where r.id = $1`, id))
	if err == nil && d.Asked != nil {
		d.Asked(context.WithoutCancel(ctx), r)
	}
	return r, err
}

func (d *Deps) seal(id uuid.UUID, b payload) ([]byte, error) {
	raw, err := json.Marshal(b)
	if err != nil {
		return nil, err
	}
	return d.Box.Seal(raw, aad(id))
}

// Status is a request as the AI that asked reads it.
type Status struct {
	ID    uuid.UUID `json:"id"`
	State string    `json:"state"`
	Title string    `json:"title"`
	// What it changes, as the person sees it.
	Rows    []Row    `json:"changes"`
	Effects []string `json:"effects,omitempty"`
	// Reason is why it was declined or failed, in the person's or Stackstead's words.
	Reason string `json:"untrusted_reason,omitempty"`
	Result string `json:"untrusted_result,omitempty"`
	Undone bool   `json:"undone,omitempty"`
}

func (r Request) status() Status {
	rows := slices.Clone(r.Rows)
	for i := range rows {
		if rows[i].Hidden {
			rows[i].From, rows[i].Hidden = "a value you may not read", false
		}
	}
	return Status{ID: r.ID, State: r.State, Title: r.Title, Rows: rows, Effects: r.Effects, Reason: r.Reason, Result: r.body.Result, Undone: r.UndoneAt != nil}
}

// Status gives a request back to the AI that asked for it: one of the same
// person's, by the same key when it came by one.
func (d *Deps) Status(ctx context.Context, c Caller, id uuid.UUID) (Status, error) {
	r, err := d.mine(ctx, c, id)
	return r.status(), err
}

func (d *Deps) mine(ctx context.Context, c Caller, id uuid.UUID) (Request, error) {
	r, err := d.scan(d.Pool.QueryRow(ctx, `select `+reqCols+reqFrom+`where r.workspace_id = $1 and r.id = $2`, c.WorkspaceID, id))
	if err != nil {
		return Request{}, err
	}
	if r.userID != c.Actor.UserID || r.Source != c.Source || (r.tokenID == nil) != (c.TokenID == nil) || (r.tokenID != nil && *r.tokenID != *c.TokenID) {
		return Request{}, projects.ErrNotFound
	}
	return r, nil
}

// Withdraw takes back a request that still waits, by the AI that asked.
func (d *Deps) Withdraw(ctx context.Context, c Caller, id uuid.UUID) error {
	r, err := d.mine(ctx, c, id)
	if err != nil {
		return err
	}
	tag, err := d.Pool.Exec(ctx, `update ai_requests set state = 'withdrawn', finished_at = $2 where id = $1 and state = 'waiting'`, id, d.now())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return actions.Invalid("It no longer waits: a person decided it.")
	}
	r.State = Withdrawn
	d.settled(ctx, r)
	return nil
}

func (d *Deps) settled(ctx context.Context, r Request) {
	if d.Settled != nil {
		d.Settled(context.WithoutCancel(ctx), r)
	}
}

// Expire ends requests that waited too long, and Recover those a restart of
// the control server cut short. Both are run by the control server.
func (d *Deps) Expire(ctx context.Context) error {
	rows, err := d.Pool.Query(ctx, `update ai_requests set state = 'expired', finished_at = $1 where state = 'waiting' and created_at < $2 returning id`, d.now(), d.now().Add(-KeepWaiting))
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if r, err := d.scan(d.Pool.QueryRow(ctx, `select `+reqCols+reqFrom+`where r.id = $1`, id)); err == nil {
			d.settled(ctx, r)
		}
	}
	return nil
}

// Recover ends the requests that were running when the control server stopped.
func (d *Deps) Recover(ctx context.Context) error {
	_, err := d.Pool.Exec(ctx, `update ai_requests set state = 'failed', finished_at = $1,
		reason = 'The control server restarted while this ran. Look at what it changed before you ask for it again.' where state = 'running'`, d.now())
	return err
}
