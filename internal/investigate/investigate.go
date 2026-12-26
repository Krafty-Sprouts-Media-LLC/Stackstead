// Package investigate holds the read-only tools AI clients use to answer
// "why is it doing this?" (Phase 7, first cut). Each is an actions.Query:
// checked like an action, run read-only, and narrowed to what the person
// and the key may see (projects.VisibleTo). No tool returns a secret value.
package investigate

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Jobs runs a job on a server's helper (deploys.Engine), for the log tools.
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// Deps are what the tools read from.
type Deps struct {
	Pool *pgxpool.Pool
	Box  *secrets.Box
	Jobs Jobs
	// Actual is a server's containers as its helper last reported them.
	Actual func(serverID uuid.UUID) (proto.Actual, bool)
	Now    func() time.Time
	// Update is Stackstead's own update state (the control server's version,
	// the version that is ready); nil when this build does not check.
	Update func(ctx context.Context) (update.State, error)

	slots *logSlots // set by Register
}

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// Register adds every investigation tool to reg.
func Register(reg *actions.Registry, d Deps) {
	d.slots = &logSlots{person: map[uuid.UUID]int{}}
	registerServices(reg, d)
	registerHealth(reg, d)
	registerBackupRuns(reg, d)
	registerStackstead(reg, d)
	registerLogs(reg, d)
}

// ServiceInput names a service: its id, or app/name, or environment/name, or a name used
// once among the services the caller may see.
type ServiceInput struct {
	Service string `json:"service" jsonschema:"the service's id, or app/name, or environment/name, or its name"`
}

// RangeInput is a time range; empty means the last hour.
type RangeInput struct {
	From time.Time `json:"from,omitzero" jsonschema:"start of the range (RFC 3339); default an hour ago"`
	To   time.Time `json:"to,omitzero" jsonschema:"end of the range (RFC 3339); default now"`
}

func (r RangeInput) bounds(now time.Time) (time.Time, time.Time) {
	to, from := r.To, r.From
	if to.IsZero() {
		to = now
	}
	if from.IsZero() || !from.Before(to) {
		from = to.Add(-time.Hour)
	}
	return from, to
}

// target is a service the caller may see.
type target struct {
	ID, EnvironmentID, ProjectID, ServerID uuid.UUID
	Name, Environment, Kind, App           string
}

// visibleServices lists the services the call may see.
func visibleServices(ctx context.Context, tx pgx.Tx, c actions.Call) ([]target, error) {
	all, ids, err := projects.VisibleTo(ctx, tx, c)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `select s.id, s.environment_id, e.project_id, e.server_id, s.name, e.name, s.kind, p.name
		from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where s.workspace_id = $1 and ($2 or e.project_id = any($3)) order by lower(p.name), e.name, s.name`, c.WorkspaceID, all, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (target, error) {
		var t target
		return t, r.Scan(&t.ID, &t.EnvironmentID, &t.ProjectID, &t.ServerID, &t.Name, &t.Environment, &t.Kind, &t.App)
	})
}

// service finds the service an input names among those the call may see;
// any other is not found.
func service(ctx context.Context, tx pgx.Tx, c actions.Call, name string) (target, error) {
	list, err := visibleServices(ctx, tx, c)
	if err != nil {
		return target{}, err
	}
	name = strings.TrimSpace(name)
	if id, err := uuid.Parse(name); err == nil {
		if i := slices.IndexFunc(list, func(t target) bool { return t.ID == id }); i >= 0 {
			return list[i], nil
		}
		return target{}, projects.ErrNotFound
	}
	// app/name or environment/name.
	in, svc, scoped := strings.Cut(name, "/")
	if !scoped {
		svc = name
	}
	var found []target
	for _, t := range list {
		if strings.EqualFold(t.Name, svc) && (!scoped || strings.EqualFold(t.Environment, in) || strings.EqualFold(t.App, in)) {
			found = append(found, t)
		}
	}
	switch len(found) {
	case 0:
		return target{}, projects.ErrNotFound
	case 1:
		return found[0], nil
	}
	return target{}, actions.Invalid("There are several called " + svc + "; use its id from list_services.")
}

// seesNames reports whether the caller may see variable names: not viewers.
func seesNames(c actions.Call) bool { return c.Actor.Role.AtLeast(tenancy.RoleDeveloper) }

// decode reads a query's input.
func decode[T any](c actions.Call) (T, error) {
	var in T
	err := c.Decode(&in)
	return in, err
}

var errNoServer = errors.New("this service has not been deployed to a server yet")
