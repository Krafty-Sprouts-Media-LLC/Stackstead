// Staged variable changes: what differs between the next and live values,
// putting changes live with a deploy, and discarding them.
package variables

import (
	"context"
	"slices"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// Change is how the next deploy changes a variable.
type Change string

// Kinds of change.
const (
	Added   Change = "added"
	Changed Change = "changed"
	Deleted Change = "deleted"
)

func change(x row) Change {
	switch {
	case x.Live == nil && x.Next != nil:
		return Added
	case x.Next == nil && x.Live != nil:
		return Deleted
	case x.Next != nil && x.Live != nil && x.Next.Version != x.Live.Version:
		return Changed
	}
	return ""
}

// StagedVar is one variable change waiting for a deploy. Before and After are
// only filled for variables that are not secret.
type StagedVar struct {
	ID        uuid.UUID  `json:"id"`
	Name      string     `json:"name"`
	ServiceID *uuid.UUID `json:"serviceId"`
	Change    Change     `json:"change"`
	Secret    bool       `json:"secret"`
	Before    string     `json:"before,omitempty"`
	After     string     `json:"after,omitempty"`
}

// Pending lists an environment's variable changes not deployed yet.
func Pending(ctx context.Context, q db.Querier, box *secrets.Box, wsID, envID uuid.UUID) ([]StagedVar, error) {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return nil, err
	}
	var out []StagedVar
	for _, x := range rows {
		c := change(x)
		if c == "" {
			continue
		}
		s := StagedVar{ID: x.ID, Name: x.Name, ServiceID: x.ServiceID, Change: c}
		s.Secret = x.Next != nil && x.Next.Secret || x.Live != nil && x.Live.Secret
		if !s.Secret {
			if x.Live != nil {
				v, err := box.Open(x.LiveSealed, aad(x.ID))
				if err != nil {
					return nil, err
				}
				s.Before = string(v)
			}
			if x.Next != nil {
				v, err := box.Open(x.NextSealed, aad(x.ID))
				if err != nil {
					return nil, err
				}
				s.After = string(v)
			}
		}
		out = append(out, s)
	}
	return out, nil
}

// inScope reports whether a row belongs to the deploy: shared rows always,
// service rows when their service is deployed (nil serviceIDs means all).
func inScope(x row, serviceIDs []uuid.UUID) bool {
	return serviceIDs == nil || x.ServiceID == nil || slices.Contains(serviceIDs, *x.ServiceID)
}

// ApplyNext puts staged changes live for a deploy of serviceIDs (nil: the
// whole environment). Shared variables apply to the environment.
func ApplyNext(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, serviceIDs ...uuid.UUID) error {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return err
	}
	if len(serviceIDs) == 0 {
		serviceIDs = nil
	}
	for _, x := range rows {
		if change(x) == "" || !inScope(x, serviceIDs) {
			continue
		}
		if x.Next == nil {
			if _, err := q.Exec(ctx, `delete from variables where workspace_id = $1 and id = $2`, wsID, x.ID); err != nil {
				return err
			}
			continue
		}
		if _, err := q.Exec(ctx, `update variables set live = next, live_value_sealed = next_value_sealed where workspace_id = $1 and id = $2`, wsID, x.ID); err != nil {
			return err
		}
	}
	return nil
}

// Discard drops staged changes (only ids, or all when ids is nil): a changed
// variable goes back to its live value, a new one is removed.
func Discard(ctx context.Context, q db.Querier, wsID, envID uuid.UUID, ids []uuid.UUID) error {
	rows, err := load(ctx, q, wsID, envID)
	if err != nil {
		return err
	}
	for _, x := range rows {
		if change(x) == "" || ids != nil && !slices.Contains(ids, x.ID) {
			continue
		}
		if x.Live == nil {
			if _, err := q.Exec(ctx, `delete from variables where workspace_id = $1 and id = $2`, wsID, x.ID); err != nil {
				return err
			}
			continue
		}
		if _, err := q.Exec(ctx, `update variables set next = live, next_value_sealed = live_value_sealed where workspace_id = $1 and id = $2`, wsID, x.ID); err != nil {
			return err
		}
	}
	return nil
}
