package deploys

// Whose each anonymous volume is (#227, design 0018): every report of what
// a server runs records each copy's anonymous volumes against its part, so
// the data of a part whose copy is later removed keeps its owner.

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// NoteVolumes records the anonymous volumes a in a report from server, for
// parts of the server's own workspace.
func NoteVolumes(ctx context.Context, q db.Querier, server uuid.UUID, a proto.Actual, now time.Time) error {
	for _, s := range a.Services {
		id, err := uuid.Parse(s.ID)
		if err != nil {
			continue // the web proxy and other ids that are not parts
		}
		for _, c := range s.Containers {
			for _, v := range c.AnonVolumes {
				if _, err := q.Exec(ctx, `insert into part_volumes_seen (service_id, server_id, folder, volume, first_seen, last_seen)
					select $1, $2, $3, $4, $5, $5 where exists (select 1 from services s join servers v on v.workspace_id = s.workspace_id where s.id = $1 and v.id = $2)
					on conflict (service_id, server_id, folder, volume) do update set last_seen = excluded.last_seen
					where part_volumes_seen.last_seen < excluded.last_seen - interval '10 minutes'`,
					id, server, v.Folder, v.Volume, now); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
