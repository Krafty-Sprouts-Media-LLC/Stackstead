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

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

// Kinds of question: the dock, or a shortcut.
var kinds = []string{"dock", "explain", "investigate", "debug"}

// PageContext is what the page the person asks from is about.
type PageContext struct {
	Kind         string     `json:"kind"`
	ServiceID    *uuid.UUID `json:"serviceId,omitempty"`
	ServerID     *uuid.UUID `json:"serverId,omitempty"`
	AlertID      *uuid.UUID `json:"alertId,omitempty"`
	DeploymentID *uuid.UUID `json:"deploymentId,omitempty"`
	Metric       string     `json:"metric,omitempty"`
	From         *time.Time `json:"from,omitempty"`
	To           *time.Time `json:"to,omitempty"`
	LogCursor    string     `json:"logCursor,omitempty"`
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

// contextLine is the page context as one line for the system prompt, with
// the names of what the person may see; "" when there is nothing.
func contextLine(ctx context.Context, q db.Querier, actor actions.Actor, ws uuid.UUID, pc PageContext) string {
	var parts []string
	if pc.ServiceID != nil {
		var svc, env, proj string
		var projID uuid.UUID
		err := q.QueryRow(ctx, `select s.name, e.name, p.name, p.id from services s
			join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
			where s.id = $1 and p.workspace_id = $2`, *pc.ServiceID, ws).Scan(&svc, &env, &proj, &projID)
		if err == nil {
			all, ids, verr := projects.Visible(ctx, q, actor, ws)
			if verr == nil && (all || slices.Contains(ids, projID)) {
				parts = append(parts, "the service "+svc+" ("+env+", "+proj+"), id "+pc.ServiceID.String())
			}
		}
	}
	if pc.ServerID != nil {
		var name string
		if q.QueryRow(ctx, `select name from servers where id = $1 and workspace_id = $2`, *pc.ServerID, ws).Scan(&name) == nil {
			parts = append(parts, "the server "+name+", id "+pc.ServerID.String())
		}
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
		parts = append(parts, "the alert with id "+pc.AlertID.String()+" (see list_alerts)")
	}
	if pc.DeploymentID != nil {
		parts = append(parts, "the deployment with id "+pc.DeploymentID.String()+" (see deployment_detail)")
	}
	if pc.LogCursor != "" {
		parts = append(parts, "the log line with cursor "+pc.LogCursor+" (see log_context)")
	}
	if len(parts) == 0 {
		return ""
	}
	return "\n\nThe person is looking at " + strings.Join(parts, "; ") + "."
}
