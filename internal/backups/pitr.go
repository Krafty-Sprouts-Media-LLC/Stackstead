// Where a database that keeps every change sends it (Phase 9 point-in-time,
// design 5.1): its backup policy's first storage, under
// stackstead/wal/<database id>/<generation>. The control server passes the
// storage and the workspace key wrapped to the database's server; the
// helper derives the database's key in memory and gives it, with the
// storage, to WAL-G alone as it sends the database's spooled changes from
// outside the container. The control server never has the plain key.
package backups

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// NoPolicyWords say why a database cannot go back to any second.
const NoPolicyWords = "No backup policy covers it, so it cannot go back to any second."

// ArchiveFor is where database s sends its changes from server, and false
// when it does not send them. A database no policy covers gets Off. When
// the answer is definitely missing a part (no key for that server, a
// storage secret that does not open), the entry goes without it: the helper
// then sends nothing, the spooled changes wait and it says so, rather than
// leaving a gap. A passing error (reading the database) gives Keep: the
// helper goes on as it was.
func (d *Deps) ArchiveFor(ctx context.Context, q db.Querier, server uuid.UUID, s services.Service) (proto.Archive, bool) {
	if s.Kind != services.KindDatabase || !databases.ArchiveOn(s) {
		return proto.Archive{}, false
	}
	_, set, _ := databases.Running(s)
	a := proto.Archive{ServiceID: s.ID.String(), Timeline: set.Timeline}
	var storage uuid.UUID
	err := q.QueryRow(ctx, `select ps.storage_id from service_backup b
		join backup_policy_storages ps on ps.policy_id = b.policy_id
		join backup_storages st on st.id = ps.storage_id and st.workspace_id = $1
		where b.service_id = $2 order by ps.storage_id limit 1`, s.WorkspaceID, s.ID).Scan(&storage)
	if errors.Is(err, pgx.ErrNoRows) {
		a.Off = true
		return a, true
	}
	if err != nil {
		d.logf("could not read where %s sends its changes: %v", s.Name, err)
		a.Keep = true
		return a, true
	}
	// Until generations have their own record (task 2), one per timeline.
	a.Prefix = databases.WALPrefix(s.ID, set.Timeline)
	st, err := GetStorage(ctx, q, s.WorkspaceID, storage)
	if err != nil {
		d.logf("could not read the storage %s sends its changes to: %v", s.Name, err)
		a.Keep = !errors.Is(err, ErrNotFound)
		return a, true
	}
	secret, err := d.secretOf(st)
	if err != nil {
		d.logf("%s cannot send its changes: %v", s.Name, err)
		return a, true
	}
	a.Repo = RepoFor(st, s.WorkspaceID, secret)
	if a.Wrapped, err = d.wrappedWith(ctx, q, s.WorkspaceID, server); err != nil {
		d.logf("%s cannot send its changes yet: %v", s.Name, err)
		if !errors.Is(err, ErrNoWrap) {
			a.Keep, a.Repo = true, proto.Repo{}
		}
	}
	return a, true
}

// wrappedWith is WrappedFor through q.
func (d *Deps) wrappedWith(ctx context.Context, q db.Querier, ws, server uuid.UUID) ([]byte, error) {
	var w []byte
	err := q.QueryRow(ctx, `select wrapped from backup_key_wraps where workspace_id = $1 and server_id = $2`, ws, server).Scan(&w)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoWrap
	}
	return w, err
}
