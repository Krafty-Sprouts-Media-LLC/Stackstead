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

func (w *world) archivingDatabase(t *testing.T, name, timeline string) uuid.UUID {
	t.Helper()
	id := w.database(t, name)
	cmd, _ := json.Marshal(databases.ArchiveCommand(timeline))
	if _, err := w.pool.Exec(context.Background(), `update services set settings = jsonb_set(jsonb_set(settings, '{command}', $2::jsonb),
		'{database}', settings->'database' || jsonb_build_object('archive', true, 'statements', true, 'timeline', $3::text)) where id = $1`,
		id, cmd, timeline); err != nil {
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
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	ctx := context.Background()
	db := w.archivingDatabase(t, "orders-db", "0a1")
	plain := w.database(t, "plain-db")

	if _, ok := d.ArchiveFor(ctx, w.pool, w.server, w.get(t, plain)); ok {
		t.Fatal("a database that does not send got an archive")
	}
	if _, ok := d.ArchiveFor(ctx, w.pool, w.server, w.get(t, w.app)); ok {
		t.Fatal("an app got an archive")
	}
	// No policy covers it yet.
	_, _ = w.pool.Exec(ctx, `delete from service_backup where service_id = $1`, db)
	a, ok := d.ArchiveFor(ctx, w.pool, w.server, w.get(t, db))
	if !ok || !a.Off || a.Repo.URL != "" || a.Wrapped != nil {
		t.Fatalf("no policy: %+v %v", a, ok)
	}
	if backups.NoPolicyWords != "No backup policy covers it, so it cannot go back to any second." {
		t.Fatal(backups.NoPolicyWords)
	}

	st := w.readyStorage(t, f)
	def, _ := backups.DefaultPolicy(ctx, w.pool, w.ws)
	if _, err := w.pool.Exec(ctx, `insert into service_backup (service_id, policy_id, parts) values ($1, $2, '{database,settings}')
		on conflict (service_id) do update set policy_id = excluded.policy_id`, db, def.ID); err != nil {
		t.Fatal(err)
	}
	a, ok = d.ArchiveFor(ctx, w.pool, w.server, w.get(t, db))
	if !ok || a.Off || a.ServiceID != db.String() || a.Prefix != "stackstead/wal/"+db.String()+"/0a1" || a.Timeline != "0a1" {
		t.Fatalf("archive = %+v %v", a, ok)
	}
	if a.Repo.URL != "s3:https://s3.eu-central-003.backblazeb2.com/shop-backups/stackstead/"+w.ws.String() || a.Repo.SecretKey != "K003-very-secret" {
		t.Fatalf("repo = %+v (storage %s)", a.Repo, st)
	}
	wrap, err := d.WrappedFor(ctx, w.ws, w.server)
	if err != nil || !bytes.Equal(a.Wrapped, wrap) {
		t.Fatalf("wrapped = %x, want %x (%v)", a.Wrapped, wrap, err)
	}
	// A server with no wrap yet: the entry goes without the key.
	a, ok = d.ArchiveFor(ctx, w.pool, uuid.Must(uuid.NewV7()), w.get(t, db))
	if !ok || a.Wrapped != nil || a.Repo.URL == "" {
		t.Fatalf("no wrap: %+v %v", a, ok)
	}
}
