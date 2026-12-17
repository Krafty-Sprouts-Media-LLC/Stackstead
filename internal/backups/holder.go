package backups

// A skipped backup's reason says what held the server's backup slot, with
// that service's name ("ingenuary's database base backup had been running on
// biokpo since 03:00 UTC"). Someone limited to some apps must not read the name
// of one they cannot see: at read time it becomes "another app's".

import (
	"context"
	"regexp"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// holderRe is a service's name, strictly its own characters, right after
// "Skipped: ". "a removal of ..." (no name) does not match.
var holderRe = regexp.MustCompile(`Skipped: ([a-z0-9][a-z0-9-]*)'s `)

// HideHolder is reason as someone who sees only the services named in visible
// may read it: a name not in that list, whatever became of its service since,
// reads "another app's". A nil visible is a reader who sees every app.
func HideHolder(reason string, visible map[string]bool) string {
	if visible == nil {
		return reason
	}
	return holderRe.ReplaceAllStringFunc(reason, func(m string) string {
		if visible[holderRe.FindStringSubmatch(m)[1]] {
			return m
		}
		return "Skipped: another app's "
	})
}

// VisibleNames are the names of the services in the projects given, for
// HideHolder; nil when all is true (nothing is hidden).
func VisibleNames(ctx context.Context, q db.Querier, ws uuid.UUID, all bool, projectIDs []uuid.UUID) (map[string]bool, error) {
	if all {
		return nil, nil
	}
	rows, err := q.Query(ctx, `select s.name from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and e.project_id = any($2)`, ws, projectIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out[n] = true
	}
	return out, rows.Err()
}
