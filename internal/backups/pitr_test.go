// Where a database that keeps every change sends it: its policy's first
// storage under its own generation, with the key wrapped to its server;
// nothing when it does not send; Off when no policy covers it; no key when
// that server has none yet (its sending then fails and says so).
package backups_test

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// archivingDatabase is a started PostgreSQL database that keeps every
// change, on timeline.
func (w *world) archivingDatabase(t *testing.T, name, timeline string) uuid.UUID {
	t.Helper()
	id := w.database(t, name)
	cmd, _ := json.Marshal(databases.ArchiveCommand(timeline))
	if _, err := w.pool.Exec(context.Background(), `update services set settings = jsonb_set(jsonb_set(settings, '{command}', $2::jsonb),
		'{database}', settings->'database' || jsonb_build_object('archive', true, 'statements', true, 'timeline', $3::text)) where id = $1`,
		id, cmd, timeline); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(context.Background(), `update services set live_settings = settings, live_image = 'postgres', live_tag = '18' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (w *world) get(t *testing.T, id uuid.UUID) services.Service {
	t.Helper()
	s, err := services.Get(context.Background(), w.pool, owner, w.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestArchiveForPolicyPrimary(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	plain := x.database(t, "plain-db")
	d := x.d

	if _, ok := d.ArchiveFor(ctx, x.pool, x.server, x.get(t, plain)); ok {
		t.Fatal("a database that does not send got an archive")
	}
	if _, ok := d.ArchiveFor(ctx, x.pool, x.server, x.get(t, x.app)); ok {
		t.Fatal("an app got an archive")
	}
	// No policy covers it yet.
	if _, err := x.pool.Exec(ctx, `delete from service_backup where service_id = $1`, db); err != nil {
		t.Fatal(err)
	}
	list, ok := d.ArchiveFor(ctx, x.pool, x.server, x.get(t, db))
	if !ok || len(list) != 1 || !list[0].Off || list[0].Repo.URL != "" || list[0].Wrapped != nil {
		t.Fatalf("no policy: %+v %v", list, ok)
	}
	if backups.NoPolicyWords != "No backup policy covers it, so it cannot go back to any second." {
		t.Fatal(backups.NoPolicyWords)
	}

	x.cover(t, db)
	// Covered, but the scheduler has not started its generation yet: the
	// changes wait.
	list, _ = d.ArchiveFor(ctx, x.pool, x.server, x.get(t, db))
	if len(list) != 1 || !list[0].Keep || list[0].Repo.URL != "" {
		t.Fatalf("before its generation: %+v", list)
	}
	x.tick(t, at(14, 0))
	g := x.gens(t, db)[0]
	list, ok = d.ArchiveFor(ctx, x.pool, x.server, x.get(t, db))
	if !ok || len(list) != 1 {
		t.Fatalf("archive = %+v %v", list, ok)
	}
	a := list[0]
	if a.Off || a.Keep || a.ServiceID != db.String() || a.Prefix != "stackstead/wal/"+db.String()+"/"+g.ID.String() || a.Timeline != "0a1" {
		t.Fatalf("archive = %+v", a)
	}
	if a.Repo.URL != "s3:https://s3.eu-central-003.backblazeb2.com/shop-backups/stackstead/"+x.ws.String() || a.Repo.SecretKey != "K003-very-secret" {
		t.Fatalf("repo = %+v", a.Repo)
	}
	wrap, err := d.WrappedFor(ctx, x.ws, x.server, 1)
	if err != nil || !bytes.Equal(a.Wrapped, wrap) {
		t.Fatalf("wrapped = %x, want %x (%v)", a.Wrapped, wrap, err)
	}
	// A server with no wrap yet: the entry goes without the key.
	list, ok = d.ArchiveFor(ctx, x.pool, uuid.Must(uuid.NewV7()), x.get(t, db))
	if !ok || len(list) != 1 || list[0].Wrapped != nil || list[0].Repo.URL == "" {
		t.Fatalf("no wrap: %+v %v", list, ok)
	}
}
