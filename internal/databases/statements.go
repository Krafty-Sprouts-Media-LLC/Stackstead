// Where a PostgreSQL database's time goes (design 5.2): the helper sends its
// 50 statements with the most total time about once an hour, as running
// totals; the last 24 hours is the newest sample less the one from a day
// before. Turning it on for a database made before this sets
// pg_stat_statements to load, which needs one restart.
package databases

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// Statement is one statement's part of a database's time over a period.
type Statement struct {
	Query      string  `json:"query"`
	SharePct   float64 `json:"sharePct"`
	MsPerCall  float64 `json:"msPerCall"`
	Calls      int64   `json:"calls"`
	WholeTable bool    `json:"wholeTable"`
}

// StatementsOn reports whether a database loads pg_stat_statements, by what
// is running: its live settings, or its settings before its first deploy.
func StatementsOn(s services.Service) bool {
	st := s.Settings
	if s.LiveSettings != nil {
		st = *s.LiveSettings
	}
	var d Settings
	if len(st.Database) == 0 || json.Unmarshal(st.Database, &d) != nil || d.Engine != Postgres {
		return false
	}
	return d.Statements && (slices.Equal(st.Command, StatementsCommand) || slices.Equal(st.Command, ArchiveCommand(d.Timeline)))
}

// TopStatements returns the n statements with the most time between since
// and now, each with its share of the time of all statements sampled.
// Counters that went down (the database's statistics were reset, or it was
// replaced) count from zero.
func TopStatements(ctx context.Context, q db.Querier, serviceID uuid.UUID, since, now time.Time, n int) ([]Statement, error) {
	rows, err := q.Query(ctx, `
		with newest as (select max(at) as at from statement_samples where service_id = $1 and at <= $3),
		oldest as (select max(at) as at from statement_samples where service_id = $1 and at <= $2),
		cur as (select s.* from statement_samples s, newest where s.service_id = $1 and s.at = newest.at),
		old as (select s.* from statement_samples s, oldest where s.service_id = $1 and s.at = oldest.at),
		d as (
			select cur.query, cur.whole_table,
			       case when old.calls is null or cur.calls < old.calls or cur.total_ms < old.total_ms
			            then cur.calls else cur.calls - old.calls end as calls,
			       case when old.total_ms is null or cur.calls < old.calls or cur.total_ms < old.total_ms
			            then cur.total_ms else cur.total_ms - old.total_ms end as ms
			from cur left join old on old.queryid = cur.queryid and (select at from oldest) < (select at from newest))
		select query, whole_table, calls, ms, coalesce(100 * ms / nullif(sum(ms) over (), 0), 0)
		from d where calls > 0 order by ms desc limit $4`, serviceID, since, now, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Statement{}
	for rows.Next() {
		var s Statement
		var ms float64
		if err := rows.Scan(&s.Query, &s.WholeTable, &s.Calls, &ms, &s.SharePct); err != nil {
			return nil, err
		}
		s.MsPerCall = ms / float64(s.Calls)
		out = append(out, s)
	}
	return out, rows.Err()
}

// EnableStatements sets a PostgreSQL database to load pg_stat_statements,
// in its settings and in what runs, so the next start of the same version
// has it. The caller restarts it. A database that has it already, or is not
// PostgreSQL, is refused.
func EnableStatements(ctx context.Context, tx pgx.Tx, c actions.Call, id uuid.UUID) (services.Service, error) {
	s, d, err := getDatabase(ctx, tx, c, id)
	if err != nil {
		return s, err
	}
	if d.Engine != Postgres {
		return s, actions.Invalid(s.Name + " is Redis, which has no statements to track.")
	}
	if StatementsOn(s) {
		return s, actions.Invalid(s.Name + " already tracks where its time goes.")
	}
	if s.LiveSettings == nil || s.LiveTag == "" {
		return s, actions.Invalid(s.Name + " has not started yet. It tracks where its time goes from its first start.")
	}
	d.Statements = true
	raw, _ := json.Marshal(d)
	cmd, _ := json.Marshal(StatementsCommand)
	_, err = tx.Exec(ctx, `update services set
		settings = jsonb_set(jsonb_set(settings, '{database}', $3::jsonb), '{command}', $4::jsonb),
		live_settings = jsonb_set(jsonb_set(live_settings, '{database}', $3::jsonb), '{command}', $4::jsonb)
		where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, raw, cmd)
	if err != nil {
		return s, err
	}
	return services.Get(ctx, tx, c.Actor, c.WorkspaceID, s.ID)
}
