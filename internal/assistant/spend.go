package assistant

// Spending and the monthly cap (design section 8): each model call's cost is
// recorded; the month (UTC) is summed against the workspace's cap; at the
// cap the assistant pauses and an alert is raised once, and it is cleared
// when the month turns or the cap is raised.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// ErrCapReached is a workspace at its monthly cap.
var ErrCapReached error = sentence("The assistant is paused: this month's spending cap is reached. It starts again next month, or when an admin raises the cap.")

// CapNotifier raises and clears the cap alert (alerts.Assistant).
type CapNotifier interface {
	CapReached(ctx context.Context, ws uuid.UUID, capCents int)
	CapCleared(ctx context.Context, ws uuid.UUID)
}

// RecordUsage records one model call's cost at a time.
func RecordUsage(ctx context.Context, q db.Querier, ws uuid.UUID, user *uuid.UUID, u Usage, at time.Time) error {
	_, err := q.Exec(ctx, `insert into assistant_usage (id, workspace_id, user_id, at, model, input_tokens, output_tokens, cost_micros, cost_known)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, uuid.Must(uuid.NewV7()), ws, user, at, u.Model, u.InputTokens, u.OutputTokens, u.CostMicros, u.CostKnown)
	return err
}

// monthStart is the first instant of now's month in UTC.
func monthStart(now time.Time) time.Time {
	n := now.UTC()
	return time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// MonthSpend is the workspace's spend this UTC month in millionths of a
// dollar, and whether every call's price was known (if not, it is "at least").
func MonthSpend(ctx context.Context, q db.Querier, ws uuid.UUID, now time.Time) (int64, bool, error) {
	from := monthStart(now)
	var micros int64
	var unknown int
	err := q.QueryRow(ctx, `select coalesce(sum(cost_micros), 0), count(*) filter (where not cost_known)
		from assistant_usage where workspace_id = $1 and at >= $2 and at < $3`, ws, from, from.AddDate(0, 1, 0)).Scan(&micros, &unknown)
	return micros, unknown == 0, err
}

// CheckCap returns ErrCapReached when this month's spend is at the cap, and
// raises or clears the cap alert to match.
func CheckCap(ctx context.Context, q db.Querier, ws uuid.UUID, now time.Time, n CapNotifier) error {
	var capCents int
	if err := q.QueryRow(ctx, `select assistant_cap_cents from workspaces where id = $1`, ws).Scan(&capCents); err != nil {
		return err
	}
	spent, _, err := MonthSpend(ctx, q, ws, now)
	if err != nil {
		return err
	}
	if spent >= int64(capCents)*10_000 {
		if n != nil {
			n.CapReached(ctx, ws, capCents)
		}
		return ErrCapReached
	}
	if n != nil {
		n.CapCleared(ctx, ws)
	}
	return nil
}

// RecheckCaps runs CheckCap for every workspace with the assistant on, so a
// cap alert ends when the month turns even if nobody asks a question. Run
// hourly; one workspace failing does not stop the others.
func RecheckCaps(ctx context.Context, q db.Querier, now time.Time, n CapNotifier) error {
	rows, err := q.Query(ctx, `select id from workspaces where assistant_on`)
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var first error
	for _, id := range ids {
		if err := CheckCap(ctx, q, id, now, n); err != nil && !errors.Is(err, ErrCapReached) && first == nil {
			first = err
		}
	}
	return first
}
