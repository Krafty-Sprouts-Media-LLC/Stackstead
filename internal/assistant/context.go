package assistant

// The page context (design section 12.1): what the page is about, as IDs, a
// metric name and a time range, never text from the screen. Stackstead looks
// up the names itself, only those the person may see, and gives the model
// one short line; the model fetches everything else through the tools, so
// all it reads is cleaned and marked untrusted.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"regexp"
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

// Kinds of question: the dock, or a shortcut.
var kinds = []string{"dock", "explain", "investigate", "debug"}

// PageContext is what the page the person asks from is about.
type PageContext struct {
	Kind          string     `json:"kind"`
	ProjectID     *uuid.UUID `json:"projectId,omitempty"`     // an app (a project)
	EnvironmentID *uuid.UUID `json:"environmentId,omitempty"` // one of its environments
	ServiceID     *uuid.UUID `json:"serviceId,omitempty"`
	ServerID      *uuid.UUID `json:"serverId,omitempty"`
	AlertID       *uuid.UUID `json:"alertId,omitempty"`
	DeploymentID  *uuid.UUID `json:"deploymentId,omitempty"`
	Metric        string     `json:"metric,omitempty"`
	From          *time.Time `json:"from,omitempty"`
	To            *time.Time `json:"to,omitempty"`
	LogCursor     string     `json:"logCursor,omitempty"`
}

var (
	metricName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	cursorText = regexp.MustCompile(`^[A-Za-z0-9:._=-]{1,128}$`)
)

// ErrBadContext is a page context that is not only IDs, a metric and a range.
var ErrBadContext error = sentence("The page context was not understood.")

// DecodeContext reads a page context strictly: unknown fields are refused.
func DecodeContext(raw []byte) (PageContext, error) {
	var pc PageContext
	if len(bytes.TrimSpace(raw)) == 0 {
		return PageContext{Kind: "dock"}, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pc); err != nil {
		return PageContext{}, errors.Join(ErrBadContext, err)
	}
	return pc, pc.check()
}

// check refuses an unknown kind and free text in the metric or cursor.
func (pc *PageContext) check() error {
	if pc.Kind == "" {
		pc.Kind = "dock"
	}
	if !slices.Contains(kinds, pc.Kind) ||
		(pc.Metric != "" && !metricName.MatchString(pc.Metric)) ||
		(pc.LogCursor != "" && !cursorText.MatchString(pc.LogCursor)) {
		return ErrBadContext
	}
	return nil
}

// effort is how hard the model thinks: high for Investigate and Debug.
func (pc PageContext) effort() string {
	if pc.Kind == "investigate" || pc.Kind == "debug" {
		return "high"
	}
	return "low"
}

// resolveContext checks the page context against what the person may see
// and returns it as one line for the system prompt ("" when there is
// nothing). Something they may not see is not found, as everywhere else;
// a log line needs a role that may read logs.
func resolveContext(ctx context.Context, q db.Querier, actor actions.Actor, ws uuid.UUID, pc PageContext) (string, error) {
	all, visible, err := projects.Visible(ctx, q, actor, ws)
	if err != nil {
		return "", err
	}
	// sees reports whether every service in ids is in a project the person
	// may see, in this workspace.
	sees := func(ids []uuid.UUID) (bool, error) {
		var projs []uuid.UUID
		rows, err := q.Query(ctx, `select e.project_id from services s join environments e on e.id = s.environment_id
			where s.id = any($1) and s.workspace_id = $2`, ids, ws)
		if err != nil {
			return false, err
		}
		if projs, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
			return false, err
		}
		if len(projs) != len(ids) {
			return false, nil
		}
		for _, p := range projs {
			if !all && !slices.Contains(visible, p) {
				return false, nil
			}
		}
		return true, nil
	}
	var parts []string
	if pc.ProjectID != nil {
		var name, env string
		var envID *uuid.UUID
		if pc.EnvironmentID != nil {
			envID = pc.EnvironmentID
		}
		err := q.QueryRow(ctx, `select p.name, coalesce(e.name, '') from projects p
			left join environments e on e.project_id = p.id and e.id = $3
			where p.id = $1 and p.workspace_id = $2`, *pc.ProjectID, ws, envID).Scan(&name, &env)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !all && !slices.Contains(visible, *pc.ProjectID) {
			return "", projects.ErrNotFound
		}
		if err != nil {
			return "", err
		}
		line := "the app " + name
		if env != "" {
			line += " (its " + env + " environment)"
		}
		parts = append(parts, line+", id "+pc.ProjectID.String())
	}
	if pc.ServiceID != nil {
		var svc, env, proj string
		var projID uuid.UUID
		err := q.QueryRow(ctx, `select s.name, e.name, p.name, p.id from services s
			join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
			where s.id = $1 and p.workspace_id = $2`, *pc.ServiceID, ws).Scan(&svc, &env, &proj, &projID)
		if errors.Is(err, pgx.ErrNoRows) || err == nil && !all && !slices.Contains(visible, projID) {
			return "", projects.ErrNotFound
		}
		if err != nil {
			return "", err
		}
		parts = append(parts, "the service "+svc+" ("+env+", "+proj+"), id "+pc.ServiceID.String())
	}
	if pc.ServerID != nil {
		var name string
		err := q.QueryRow(ctx, `select name from servers where id = $1 and workspace_id = $2`, *pc.ServerID, ws).Scan(&name)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", projects.ErrNotFound
		}
		if err != nil {
			return "", err
		}
		parts = append(parts, "the server "+name+", id "+pc.ServerID.String())
	}
	if pc.Metric != "" {
		chart := "the " + pc.Metric + " chart"
		if pc.From != nil && pc.To != nil {
			chart += " from " + pc.From.UTC().Format("2006-01-02 15:04") + " to " + pc.To.UTC().Format("2006-01-02 15:04") + " UTC"
		}
		parts = append(parts, chart)
	} else if pc.From != nil && pc.To != nil {
		parts = append(parts, "the time from "+pc.From.UTC().Format(time.RFC3339)+" to "+pc.To.UTC().Format(time.RFC3339))
	}
	if pc.AlertID != nil {
		var kind string
		var subject uuid.UUID
		err := q.QueryRow(ctx, `select subject_kind, subject_id from alerts where id = $1 and workspace_id = $2`, *pc.AlertID, ws).Scan(&kind, &subject)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", projects.ErrNotFound
		}
		if err != nil {
			return "", err
		}
		if kind == "service" {
			if ok, err := sees([]uuid.UUID{subject}); err != nil || !ok {
				return "", errors.Join(projects.ErrNotFound, err)
			}
		}
		parts = append(parts, "the alert with id "+pc.AlertID.String()+" (see list_alerts, which gives its id; a grouped backup alert lists every part it holds, so read the whole group, and list_backup_runs says why)")
	}
	if pc.DeploymentID != nil {
		var ids []uuid.UUID
		err := q.QueryRow(ctx, `select array_remove(array_append(service_ids, service_id), null) from deployments where id = $1 and workspace_id = $2`,
			*pc.DeploymentID, ws).Scan(&ids)
		if errors.Is(err, pgx.ErrNoRows) {
			return "", projects.ErrNotFound
		}
		if err != nil {
			return "", err
		}
		slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
		ids = slices.Compact(ids)
		if ok, err := sees(ids); err != nil || !ok {
			return "", errors.Join(projects.ErrNotFound, err)
		}
		parts = append(parts, "the deployment with id "+pc.DeploymentID.String()+" (see deployment_detail)")
	}
	if pc.LogCursor != "" {
		if !actor.Role.AtLeast(tenancy.RoleDeveloper) {
			return "", actions.ErrForbidden
		}
		parts = append(parts, "the log line with cursor "+pc.LogCursor+" (see log_context)")
	}
	if len(parts) == 0 {
		return "", nil
	}
	return "\n\nThe person is looking at " + strings.Join(parts, "; ") + ".", nil
}
