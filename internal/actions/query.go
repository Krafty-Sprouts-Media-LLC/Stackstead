package actions

// Queries: the reads an AI client may run (Phase 7). A query is checked like
// an action (the person's role now, and for logs the person's role and the
// key's permission) and runs in a read-only transaction, so it can never
// change anything. Activity is not written for reads; the MCP call log is.

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Scope narrows a call made with a key: which projects, and whether logs
// may be read. A nil Scope is a person in the dashboard: no narrowing.
type Scope struct {
	AllProjects bool        // all the person's projects, as they change
	Projects    []uuid.UUID // chosen projects, when not AllProjects
	Logs        bool        // logs and deploy output may be read
}

// Query is a read.
type Query struct {
	Name        string
	Description string // for a model: what it answers
	MinRole     tenancy.Role
	NeedsLogs   bool // reads logs or deploy output: never for viewers, and only with a key that allows logs
	Input       any  // a struct value describing the input, for the schema
	Run         func(ctx context.Context, tx pgx.Tx, c Call) (any, error)
}

// errNoLogs is a key that does not allow logs.
var errNoLogs = fmt.Errorf("%w: this key cannot read logs", ErrForbidden)

// RegisterQuery adds a query. A name used twice panics.
func (r *Registry) RegisterQuery(q Query) {
	if r.queries == nil {
		r.queries = map[string]Query{}
	}
	if _, dup := r.queries[q.Name]; dup {
		panic("actions: duplicate query " + q.Name)
	}
	r.queries[q.Name] = q
}

// Queries lists the queries by name.
func (r *Registry) Queries() []Query {
	out := make([]Query, 0, len(r.queries))
	for _, q := range r.queries {
		out = append(out, q)
	}
	slices.SortFunc(out, func(a, b Query) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// CanAsk reports whether the call may run the query, without running it.
func CanAsk(q Query, c Call) error {
	if !c.Actor.Role.AtLeast(q.MinRole) {
		return ErrForbidden
	}
	if q.NeedsLogs {
		if !c.Actor.Role.AtLeast(tenancy.RoleDeveloper) {
			return ErrForbidden
		}
		if c.Scope != nil && !c.Scope.Logs {
			return errNoLogs
		}
	}
	return nil
}

// Ask runs a query in a read-only transaction, rolled back after.
func (r *Registry) Ask(ctx context.Context, name string, c Call) (any, error) {
	q, ok := r.queries[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrUnknownAction, name)
	}
	if err := CanAsk(q, c); err != nil {
		return nil, err
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	out, err := q.Run(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	if later, ok := out.(Later); ok {
		// Give the connection back before the slow part.
		_ = tx.Rollback(ctx)
		return later(ctx)
	}
	return out, nil
}

// Later is what a query returns when part of its answer is slow and needs
// no database (a log job on a server): Ask runs it after the transaction is
// closed, so the connection is not held while it waits. Everything that
// needs checking is checked in Run, before it returns a Later.
type Later func(ctx context.Context) (any, error)
