// When the version each copy of an app runs now went live (#2483): one time,
// for the lists of apps and for the app's own page.
package deploys

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// LiveSince is, for each environment of a workspace that has one, when
// visitors last got a new version of one of its app parts. A deployment
// still under way, a failed or a cancelled one does not count, and neither
// does one of a database, a cache or another data part alone. The time is
// when traffic was switched; for deployments from before that was recorded,
// when they finished.
func LiveSince(ctx context.Context, q db.Querier, ws uuid.UUID) (map[uuid.UUID]time.Time, error) {
	rows, err := q.Query(ctx, `select s.environment_id, s.kind, s.name, s.image,
			coalesce(s.settings ->> 'schedule', ''), coalesce((s.settings ->> 'port')::int, 0),
			max(coalesce(d.switched_at, d.finished_at))
		from services s join deployments d on d.environment_id = s.environment_id and s.id = any(d.service_ids)
		where s.workspace_id = $1 and s.kind <> 'database' and s.restore_of is null
			and (d.switched_at is not null or d.status = 'succeeded')
		group by s.id`, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[uuid.UUID]time.Time{}
	for rows.Next() {
		var env uuid.UUID
		var kind, name, image, schedule string
		var port int
		var at *time.Time
		if err := rows.Scan(&env, &kind, &name, &image, &schedule, &port, &at); err != nil {
			return nil, err
		}
		if at == nil || services.IsData(services.Role(kind, port, schedule, image, "", name)) {
			continue
		}
		if at.After(out[env]) {
			out[env] = *at
		}
	}
	return out, rows.Err()
}
