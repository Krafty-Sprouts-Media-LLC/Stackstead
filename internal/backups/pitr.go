// Where a database that keeps every change sends it (Phase 9 point-in-time,
// design 5.1): the storage of its open generation (its backup policy's
// first storage when the generation started), under
// stackstead/wal/<database id>/<generation id> (generations.go). The control server passes the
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

// ArchiveFor is where database s sends each timeline it spools from server,
// and false when it does not send. A database no policy covers gets Off.
// Its current timeline goes to its open generation; until the scheduler has
// started one (within a minute of the database starting to keep its
// changes, or of a new timeline or storage), the entry is Keep and spooled
// changes wait. A timeline it left in the last hour is listed too, sent to
// its own generation. When an entry is definitely missing a part (no key
// for that server, a storage secret that does not open), it goes without
// it: the helper then sends nothing, the spooled changes wait and it says
// so, rather than leaving a gap. A passing error gives Keep: the helper
// goes on as it was.
func (d *Deps) ArchiveFor(ctx context.Context, q db.Querier, server uuid.UUID, s services.Service) ([]proto.Archive, bool) {
	if s.Kind != services.KindDatabase || !databases.ArchiveOn(s) {
		return nil, false
	}
	_, set, _ := databases.Running(s)
	cur := proto.Archive{ServiceID: s.ID.String(), Timeline: set.Timeline}
	_, covered, err := primaryStorage(ctx, q, s.WorkspaceID, s.ID)
	if err != nil {
		d.logf("could not read where %s sends its changes: %v", s.Name, err)
		cur.Keep = true
		return []proto.Archive{cur}, true
	}
	if !covered {
		cur.Off = true
		return []proto.Archive{cur}, true
	}
	open, older, err := d.generationsToSend(ctx, q, s, set.Timeline)
	if err != nil {
		d.logf("could not read where %s sends its changes: %v", s.Name, err)
		cur.Keep = true
		return []proto.Archive{cur}, true
	}
	var out []proto.Archive
	if open == nil {
		cur.Keep = true
		out = append(out, cur)
	} else {
		out = append(out, d.archiveTo(ctx, q, server, s, *open))
	}
	for _, g := range older {
		out = append(out, d.archiveTo(ctx, q, server, s, g))
	}
	return out, true
}

// archiveTo is where generation g's timeline is sent from server.
func (d *Deps) archiveTo(ctx context.Context, q db.Querier, server uuid.UUID, s services.Service, g Generation) proto.Archive {
	a := proto.Archive{ServiceID: s.ID.String(), Timeline: g.Timeline, Prefix: g.Prefix}
	st, err := GetStorage(ctx, q, s.WorkspaceID, g.StorageID)
	if err != nil {
		d.logf("could not read the storage %s sends its changes to: %v", s.Name, err)
		a.Keep = !errors.Is(err, ErrNotFound)
		return a
	}
	secret, err := d.secretOf(st)
	if err != nil {
		d.logf("%s cannot send its changes: %v", s.Name, err)
		return a
	}
	a.Repo = RepoFor(st, s.WorkspaceID, secret)
	if a.Wrapped, err = d.wrappedWith(ctx, q, s.WorkspaceID, server); err != nil {
		d.logf("%s cannot send its changes yet: %v", s.Name, err)
		if !errors.Is(err, ErrNoWrap) {
			a.Keep, a.Repo = true, proto.Repo{}
		}
	}
	return a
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

// newTimeline gives database id a new timeline when it keeps every change:
// its settings and what runs (returned, to be saved by the caller), and ds,
// the spec its server runs. A database that does not keep its changes
// comes back as it is.
func newTimeline(ctx context.Context, q db.Querier, ws, id uuid.UUID, ds *proto.DesiredService) (settings, live []byte, err error) {
	if err := q.QueryRow(ctx, `select settings, live_settings from services where id = $1 and workspace_id = $2`, id, ws).Scan(&settings, &live); err != nil {
		return nil, nil, err
	}
	tl := databases.NewTimeline()
	if settings, _, err = databases.NewTimelineIn(settings, tl); err != nil {
		return nil, nil, err
	}
	if live == nil {
		return settings, nil, nil
	}
	var changed bool
	if live, changed, err = databases.NewTimelineIn(live, tl); err != nil {
		return nil, nil, err
	}
	if changed && ds != nil && proto.Archives(ds.Command) {
		ds.Command = databases.ArchiveCommand(tl)
	}
	return settings, live, nil
}
