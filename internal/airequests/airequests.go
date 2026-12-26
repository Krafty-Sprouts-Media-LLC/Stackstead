// Package airequests lets an AI ask for a change and a person decide (#2452).
// The assistant or an MCP client names one or more changes from the
// catalogue; Stackstead, not the AI, works out what each does: what changes,
// from what to what, what it means for visitors, and how to undo it. Nothing
// runs until a person whose role allows it approves. It then runs as that
// person, through the same actions as the dashboard, which check their role
// and write Activity again.
//
// What an AI may never ask for is simply not in the catalogue: deleting an
// app, database, server or backup, reading a secret value, people and roles,
// keys and connections, servers, and Stackstead itself.
package airequests

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Limits.
const (
	// MaxChanges is how many changes one request may hold.
	MaxChanges = 20
	// MaxWaiting is how many requests of one person's AIs may wait at once.
	MaxWaiting = 20
	// KeepWaiting is how long a request waits before it ends by itself.
	KeepWaiting = 7 * 24 * time.Hour
	// MaxWhy is the longest reason, in characters.
	MaxWhy = 600
)

// Row is one thing a request changes. From is empty for something new.
type Row struct {
	Label string `json:"label"`
	From  string `json:"from,omitempty"`
	To    string `json:"to"`
	// Hidden is a From the AI must not read: a variable's value.
	Hidden bool `json:"hidden,omitempty"`
}

// Step is one action a request runs, with the words for its line.
type Step struct {
	Label  string          `json:"label"`
	Action string          `json:"action"`
	Input  json.RawMessage `json:"input"`
	// Secret is the name of a value the person types when they approve; it
	// goes into Input's "value" as the step runs and is never kept.
	Secret string `json:"secret,omitempty"`
	// Wait follows the deploy the action starts to its end.
	Wait bool `json:"wait,omitempty"`
	// Secrets are more such values, put into Input's "values" by name.
	Secrets []string `json:"secrets,omitempty"`
	// Take copies what the steps before gave (an id) into Input: field to name.
	Take map[string]string `json:"take,omitempty"`
	// Answer keeps what the step gives back, for the AI that asked.
	Answer bool `json:"answer,omitempty"`
	// Out is the ids the step gave when it ran, for Undo.
	Out map[string]string `json:"out,omitempty"`
	// Undo, if set, takes the step back.
	Undo *Step `json:"undo,omitempty"`
}

// Wanted is one change as the AI asked for it.
type Wanted struct {
	Change string          `json:"change"`
	Input  json.RawMessage `json:"input"`
}

// Change is a kind of change an AI may ask for.
type Change struct {
	Name  string // as the AI names it: set_variable
	Group string // the panel it is in on "What it may do"
	Label string // the line people read
	Hint  string // a short sentence under it, if any
	About string // for the model: what it does and what to give
	Off   bool   // off until someone turns it on
	Input any    // a struct value describing the input, for the schema
	plan  func(ctx context.Context, p *Plan, raw json.RawMessage) error
}

// Deps are what the package needs.
type Deps struct {
	Pool     *pgxpool.Pool
	Box      *secrets.Box
	Registry *actions.Registry
	Now      func() time.Time
	Logf     func(string, ...any)
	// Reader reads a repository for create_app; nil without GitHub.
	Reader apps.Reader
	// Image reads an image for create_app, with the workspace's logins.
	Image func(ws uuid.UUID) apps.ImageLook
	// Asked is told of a new request, to say so in the workspace.
	Asked func(ctx context.Context, r Request)
	// Settled is told when a request no longer waits.
	Settled func(ctx context.Context, r Request)
	// Query runs a question database.inside.query allowed, and Command a
	// command in a part, as the person in c; PutFile writes a file into a
	// part's volume. Each is nil where this control server cannot.
	Query   func(ctx context.Context, server uuid.UUID, ref any, sql string) (string, error)
	Command func(ctx context.Context, c actions.Call, service uuid.UUID, command string) (string, error)
	PutFile func(ctx context.Context, c actions.Call, f File) error
	// Poll is how often a deploy is looked at while a request runs.
	Poll time.Duration
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *Deps) logf(format string, args ...any) {
	if d.Logf != nil {
		d.Logf(format, args...)
	}
}

// File is a file an AI writes.
type File struct {
	ServiceID uuid.UUID `json:"serviceId"`
	Volume    string    `json:"volume"`
	Path      string    `json:"path"`
	Content   string    `json:"content"`
	Replace   bool      `json:"replace"`
}

// Caller is who asks: the person the AI acts for, with the key's scope, and
// the AI itself.
type Caller struct {
	actions.Call
	Source  string // assistant or mcp
	TokenID *uuid.UUID
}

// Errors.
var (
	// ErrNotWaiting is a request someone already decided.
	ErrNotWaiting = errors.New("this request was already decided")
	// ErrChanged is a request whose effect is no longer what was shown: it
	// was worked out again, for the person to look at.
	ErrChanged = errors.New("something changed since this was asked")
)

// Changes is the catalogue, in the order people read it.
func Changes() []Change {
	return slices.Concat(appChanges, variableChanges, addressChanges, databaseChanges, backupChanges, environmentChanges, serverChanges, movingChanges)
}

func find(name string) (Change, bool) {
	all := Changes()
	i := slices.IndexFunc(all, func(c Change) bool { return c.Name == name })
	if i < 0 {
		return Change{}, false
	}
	return all[i], true
}

// Schema is a change's input as JSON Schema.
func (c Change) Schema() json.RawMessage {
	s, err := jsonschema.ForType(reflect.TypeOf(c.Input), nil)
	if err != nil {
		return json.RawMessage(`{"type":"object"}`)
	}
	b, _ := json.Marshal(s)
	return b
}

// Allowed says which changes the workspace lets an AI ask for.
func Allowed(ctx context.Context, q db.Querier, ws uuid.UUID) (map[string]bool, error) {
	out := map[string]bool{}
	for _, c := range Changes() {
		out[c.Name] = !c.Off
	}
	rows, err := q.Query(ctx, `select change, allowed from ai_changes where workspace_id = $1`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		var on bool
		if err := rows.Scan(&name, &on); err != nil {
			return nil, err
		}
		if _, known := out[name]; known {
			out[name] = on
		}
	}
	return out, rows.Err()
}

// MayAsk says whether a call may ask for changes at all: a developer or
// more, as every change needs at least that.
func MayAsk(c actions.Call) bool { return c.Actor.Role.AtLeast(tenancy.RoleDeveloper) }

// decode reads a change's input strictly: a misspelled field must not be
// dropped silently, as the person would approve less than was meant.
func decode[T any](raw json.RawMessage) (T, error) {
	var in T
	if len(raw) == 0 {
		raw = json.RawMessage(`{}`)
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return in, actions.Invalid("The input is not valid: " + strings.TrimPrefix(err.Error(), "json: ") + ".")
	}
	return in, nil
}

// change builds a catalogue entry whose plan reads its input as T.
func change[T any](c Change, plan func(ctx context.Context, p *Plan, in T) error) Change {
	var zero T
	c.Input = zero
	c.plan = func(ctx context.Context, p *Plan, raw json.RawMessage) error {
		in, err := decode[T](raw)
		if err != nil {
			return err
		}
		return plan(ctx, p, in)
	}
	return c
}

func input(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // the inputs are maps and structs of plain values
	}
	return b
}

// readOnly runs fn in a transaction that is always rolled back.
func (d *Deps) readOnly(ctx context.Context, fn func(tx pgx.Tx) error) error {
	tx, err := d.Pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return fn(tx)
}
