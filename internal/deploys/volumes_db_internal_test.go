package deploys

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// TestVolumeOwnersInDB records a part's anonymous volume, reads it back as
// the part's data, and finds a volume a backup names.
func TestVolumeOwnersInDB(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "A")
	server, project, env, svc, storage := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-01')`, []any{server, ws.ID}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{project, ws.ID}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws.ID, project, server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'shop-db', 'postgres')`, []any{svc, ws.ID, env}},
		{`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 's', 'https://s3.example.com', 'b', 'k', '\x00')`, []any{storage, ws.ID}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	data, backedUp, loose := anonName("a"), anonName("b"), anonName("c")
	if _, err := pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, volumes)
		values ($1, $2, $3, $4, $5, 'files', 'succeeded', $6)`, uuid.New(), ws.ID, svc, storage, server, []string{backedUp}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	a := proto.Actual{Services: []proto.ActualService{
		{ID: svc.String(), Containers: []proto.ContainerState{{AnonVolumes: []proto.AnonMount{{Folder: "/var/lib/postgresql/data", Volume: data}}}}},
		{ID: uuid.NewString(), Containers: []proto.ContainerState{{AnonVolumes: []proto.AnonMount{{Folder: "/x", Volume: loose}}}}}, // no such part
		{ID: "stackstead-proxy"},
	}}
	if err := NoteVolumes(ctx, pool, server, a, now); err != nil {
		t.Fatal(err)
	}
	if err := NoteVolumes(ctx, pool, server, a, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `select count(*) from part_volumes_seen`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("rows = %d, %v; want only the existing part's volume", n, err)
	}
	o, err := loadOwners(ctx, pool, server)
	if err != nil {
		t.Fatal(err)
	}
	if o.recorded[data] != svc || !o.folders[svc]["/var/lib/postgresql/data"] {
		t.Fatalf("recorded = %v, folders = %v", o.recorded, o.folders)
	}
	named, err := o.namedBy(ctx, pool, []proto.VolumeInfo{{Name: data}, {Name: backedUp}, {Name: loose}})
	if err != nil {
		t.Fatal(err)
	}
	if named[data] != "shop-db's data" || named[backedUp] != "a backup" {
		t.Fatalf("named = %v", named)
	}
	if _, ok := named[loose]; ok {
		t.Fatalf("a volume nothing names is named: %v", named)
	}

	// Moved to another server: its volumes here are the way back for 30
	// days after the move ended.
	other, move := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, []any{other, ws.ID}},
		{`update environments set server_id = $2 where id = $1`, []any{env, other}},
		{`insert into moves (id, workspace_id, environment_id, from_server, to_server, state, ended_at) values ($1, $2, $3, $4, $5, 'done', now() - interval '29 days')`, []any{move, ws.ID, env, server, other}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	if o, err := loadOwners(ctx, pool, server); err != nil || len(o.parts) != 1 {
		t.Fatalf("moved away 29 days ago: %d parts, %v", len(o.parts), err)
	}
	if _, err := pool.Exec(ctx, `update moves set ended_at = now() - interval '31 days' where id = $1`, move); err != nil {
		t.Fatal(err)
	}
	if o, err := loadOwners(ctx, pool, server); err != nil || len(o.parts) != 0 {
		t.Fatalf("moved away 31 days ago: %d parts, %v", len(o.parts), err)
	}
}

// A report naming another workspace's part records nothing for it (#1775).
func TestNoteVolumesOnlyForTheServersWorkspace(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	store := tenancy.NewStore(pool)
	a, _ := store.CreateWorkspace(ctx, pool, "A")
	b, _ := store.CreateWorkspace(ctx, pool, "B")
	serverA, serverB, project, env, svc := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'a-01')`, []any{serverA, a.ID}},
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'b-01')`, []any{serverB, b.ID}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{project, a.ID}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, a.ID, project, serverA}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'web', 'nginx')`, []any{svc, a.ID, env}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	report := proto.Actual{Services: []proto.ActualService{
		{ID: svc.String(), Containers: []proto.ContainerState{{AnonVolumes: []proto.AnonMount{{Folder: "/data", Volume: anonName("d")}}}}},
	}}
	if err := NoteVolumes(ctx, pool, serverB, report, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := NoteVolumes(ctx, pool, serverA, report, time.Now()); err != nil {
		t.Fatal(err)
	}
	var fromB, fromA int
	_ = pool.QueryRow(ctx, `select count(*) filter (where server_id = $1), count(*) filter (where server_id = $2) from part_volumes_seen`, serverB, serverA).Scan(&fromB, &fromA)
	if fromB != 0 || fromA != 1 {
		t.Fatalf("rows from B %d, from A %d; want only A's own", fromB, fromA)
	}
}
