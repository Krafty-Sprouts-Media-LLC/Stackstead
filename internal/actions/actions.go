// Package actions is the single write path. Every change that a person, the
// assistant or an MCP client can make is a registered action with a minimum
// role and a risk tier; Execute checks both, runs the change and writes its
// Activity record in one transaction.
package actions

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Risk is how dangerous an action is (design 5.10).
type Risk int

// Risk tiers, from harmless to never allowed for AI.
const (
	RiskSafe Risk = iota
	RiskLow
	RiskMedium
	RiskHigh
	RiskNeverAI
)

// ActorKind says who or what is acting.
type ActorKind string

// Actor kinds recorded in Activity.
const (
	ActorPerson    ActorKind = "person"
	ActorAssistant ActorKind = "assistant"
	ActorMCP       ActorKind = "mcp"
	ActorGitHub    ActorKind = "github"
	ActorSystem    ActorKind = "system"
)

// Actor is the person or system calling an action. Role is the actor's role in
// the call's workspace; for the assistant and MCP it is the role of the person
// who connected them.
type Actor struct {
	Kind          ActorKind
	UserID        uuid.UUID
	Label         string
	Role          tenancy.Role
	InstanceAdmin bool
	// TokenID is the API token acting, set only by the API when a token
	// started the call (#1339), so a deploy token can tell its own deploys
	// from others'. Never taken from an action's input.
	TokenID uuid.UUID
}

// Call is one invocation of an action.
type Call struct {
	Actor       Actor
	WorkspaceID uuid.UUID
	Input       json.RawMessage
	// Scope narrows a call made with a key (Phase 7); nil for a person in
	// the dashboard. Client is the AI client's own name, as it reports it.
	Scope  *Scope
	Client string
}

// InvalidError is a validation failure with a message written for people
// ("panel.example.com points to 203.0.113.9, not this server ..."). The API
// returns Message as is.
type InvalidError struct{ Message string }

func (e *InvalidError) Error() string { return e.Message }

// Invalid returns an InvalidError with msg.
func Invalid(msg string) error { return &InvalidError{Message: msg} }

// Decode unmarshals the call's input into v, returning ErrInvalidInput on bad JSON.
func (c Call) Decode(v any) error {
	if len(c.Input) == 0 {
		return nil
	}
	if err := json.Unmarshal(c.Input, v); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	return nil
}

// Result is what an action returns: an output for the caller and the Activity
// record to write. Execute fills in the actor fields and the action name.
type Result struct {
	Output   any
	Activity activity.Entry
	// AfterCommit, if set, runs once the change is saved (never on failure),
	// for side effects outside the database such as disconnecting a helper.
	AfterCommit func()
}

// Definition describes one action.
type Definition struct {
	Name          string
	Risk          Risk
	MinRole       tenancy.Role
	InstanceLevel bool
	// Self is an action a person takes on their own account, outside any
	// workspace (turning off their own two-step sign-in, #36): only a person
	// signed in with a session may run it, whatever their role, and its
	// Activity belongs to no workspace unless the action names one.
	Self bool
	// Before, if set, runs before the transaction begins, so a wait in it
	// holds no database connection; what it holds is let go by release once
	// the transaction has ended, saved or not, before AfterCommit runs. It
	// is for a lock the action must hold until its change is saved (#1204).
	Before func(ctx context.Context, c Call) (release func(), err error)
	Run    func(ctx context.Context, tx pgx.Tx, c Call) (Result, error)
}

// Definition gives an action by name, for its role and risk.
func (r *Registry) Definition(name string) (Definition, bool) {
	d, ok := r.defs[name]
	return d, ok
}

// Errors returned by Execute.
var (
	ErrUnknownAction = errors.New("unknown action")
	ErrForbidden     = errors.New("your role does not allow this")
	ErrNeedsApproval = errors.New("this needs a person's approval")
	ErrInvalidInput  = errors.New("invalid input")
)

// Registry holds every action.
type Registry struct {
	pool    *pgxpool.Pool
	defs    map[string]Definition
	queries map[string]Query
}

// NewRegistry returns an empty registry that runs actions on pool.
func NewRegistry(pool *pgxpool.Pool) *Registry {
	return &Registry{pool: pool, defs: map[string]Definition{}}
}

// Register adds an action. Registering a name twice is a programming error and panics.
func (r *Registry) Register(d Definition) {
	if _, dup := r.defs[d.Name]; dup {
		panic("actions: duplicate action " + d.Name)
	}
	r.defs[d.Name] = d
}

// Execute checks permission and risk, runs the action and writes Activity, all
// in one transaction. Nothing is written if any step fails.
func (r *Registry) Execute(ctx context.Context, name string, c Call) (any, error) {
	d, ok := r.defs[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownAction, name)
	}
	if d.Self {
		if c.Actor.Kind != ActorPerson || c.Actor.UserID == uuid.Nil || c.Actor.TokenID != uuid.Nil {
			return nil, ErrForbidden
		}
	} else if d.InstanceLevel {
		if !c.Actor.InstanceAdmin {
			return nil, ErrForbidden
		}
	} else if !c.Actor.Role.AtLeast(d.MinRole) {
		return nil, ErrForbidden
	}
	if c.Actor.Kind != ActorPerson && c.Actor.Kind != ActorSystem && d.Risk > RiskSafe {
		return nil, ErrNeedsApproval
	}

	release := func() {}
	if d.Before != nil {
		rel, err := d.Before(ctx, c)
		if err != nil {
			return nil, err
		}
		release = sync.OnceFunc(rel)
		defer release() // after the rollback below, on any failure
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	res, err := d.Run(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	e := res.Activity
	e.Action = name
	e.ActorKind = string(c.Actor.Kind)
	e.ActorLabel = c.Actor.Label
	if c.Actor.UserID != uuid.Nil {
		id := c.Actor.UserID
		e.ActorID = &id
	}
	if !d.InstanceLevel && !d.Self && e.WorkspaceID == nil {
		ws := c.WorkspaceID
		e.WorkspaceID = &ws
	}
	if err := activity.Insert(ctx, tx, e); err != nil {
		return nil, fmt.Errorf("record activity: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	release()
	if res.AfterCommit != nil {
		res.AfterCommit()
	}
	return res.Output, nil
}

// Followup is the Activity record for something an action started that
// finished after the action committed, such as a job a helper ran: the same
// action, actor and workspace as the action's own record.
func Followup(action string, c Call, e activity.Entry) activity.Entry {
	e.Action = action
	e.ActorKind = string(c.Actor.Kind)
	e.ActorLabel = c.Actor.Label
	if c.Actor.UserID != uuid.Nil {
		id := c.Actor.UserID
		e.ActorID = &id
	}
	if e.WorkspaceID == nil && c.WorkspaceID != uuid.Nil {
		ws := c.WorkspaceID
		e.WorkspaceID = &ws
	}
	return e
}
