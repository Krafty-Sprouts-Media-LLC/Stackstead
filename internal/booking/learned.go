// What a new part books from the owner's own apps of its kind (#2034): a
// part with no day of its own history books what the workspace's measured
// parts of the same image and the same name book (the most of them), before
// any figure measured elsewhere, and long before half its ceiling. A new
// StacksteadPress site's web, worker, mariadb and redis book what the
// owner's other StacksteadPress sites really use, not half of their limits.
package booking

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// repoSQL is Repository in SQL, for the image column of the services row s.
func repoSQL(s string) string {
	return fmt.Sprintf(`lower(split_part(regexp_replace(split_part(%s.image, '@', 1), '^.*/', ''), ':', 1))`, s)
}

// learnedSQL is the SQL for the most a measured part of the same workspace,
// image repository and name as the part s books, 0 when there is none. A
// restore's or move's copy and a preview's part are not learned from, nor
// is the part itself.
func learnedSQL(s string) string {
	return fmt.Sprintf(`coalesce((select max(lo.booked_bytes) from services lo
		join environments le on le.id = lo.environment_id and le.pull_request is null
		where lo.workspace_id = %[1]s.workspace_id and lo.id <> %[1]s.id and lo.restore_of is null
		and lo.booked_why = 'measured' and lo.booked_bytes is not null
		and lower(lo.name) = lower(%[1]s.name) and %[2]s <> '' and %[3]s = %[2]s), 0)`, s, repoSQL(s), repoSQL("lo"))
}

// Key is what Learned is keyed by: an image's repository and a part's name.
func Key(image, name string) string {
	repo := Repository(image)
	if repo == "" {
		return ""
	}
	return repo + "/" + strings.ToLower(name)
}

// Learned is, for the workspace ws, the most each kind of part (Key) books
// among its measured parts, outside previews and restores' copies.
func Learned(ctx context.Context, q db.Querier, ws uuid.UUID) (map[string]int64, error) {
	rows, err := q.Query(ctx, `select s.image, s.name, s.booked_bytes from services s
		join environments e on e.id = s.environment_id and e.pull_request is null
		where s.workspace_id = $1 and s.restore_of is null and s.booked_why = 'measured' and s.booked_bytes is not null`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int64{}
	for rows.Next() {
		var image, name string
		var b int64
		if err := rows.Scan(&image, &name, &b); err != nil {
			return nil, err
		}
		if k := Key(image, name); k != "" && b > out[k] {
			out[k] = b
		}
	}
	return out, rows.Err()
}
