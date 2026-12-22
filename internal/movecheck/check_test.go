// #546: the check before a move, against a real Stackstead database and a
// fake helper.
package movecheck_test

import (
	"context"
	"encoding/json"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/movecheck"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/room"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var owner = actions.Actor{Kind: actions.ActorPerson, Label: "o@example.com", Role: tenancy.RoleOwner}

type helper struct {
	mu   sync.Mutex
	jobs []proto.MoveCheckJob
	// answer is what the look inside finds.
	answer proto.MoveCheckResult
}

func (h *helper) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.jobs = append(h.jobs, *j.MoveCheck)
	a := h.answer
	return proto.JobResult{ID: j.ID, OK: true, MoveCheck: &a}, nil
}

type world struct {
	t                 *testing.T
	c                 *movecheck.Checker
	h                 *helper
	reg               *actions.Registry
	pool              *pgxpool.Pool
	ws, env, a, b     uuid.UUID
	web, db           uuid.UUID
	connected, newest map[uuid.UUID]bool
	names             map[string][]net.IP
}

func setup(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &world{t: t, h: &helper{}, pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID, a: uuid.Must(uuid.NewV7()), b: uuid.Must(uuid.NewV7()),
		connected: map[uuid.UUID]bool{}, newest: map[uuid.UUID]bool{}, names: map[string][]net.IP{}}
	w.exec(`insert into servers (id, workspace_id, name, public_ip, mem_total_bytes, disk_total_bytes) values
		($1, $3, 'apps-01', '203.0.113.1', 8589934592, 107374182400), ($2, $3, 'apps-02', '203.0.113.2', 8589934592, 107374182400)`, w.a, w.b, w.ws)
	w.exec(`insert into server_metrics (server_id, at, disk_used_bytes) values ($1, now(), 10737418240)`, w.b)
	for _, s := range []uuid.UUID{w.a, w.b} {
		w.connected[s], w.newest[s] = true, true
	}
	projects.RegisterActions(w.reg)
	services.RegisterActions(w.reg)
	databases.RegisterActions(w.reg, box)
	p := w.must("project.create", map[string]any{"name": "Shop"})
	w.env = w.must("environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": w.a})["id"].(uuid.UUID)
	w.web = w.must("service.create", map[string]any{"environmentId": w.env, "name": "web", "image": "app"})["id"].(uuid.UUID)
	w.db = w.must("database.create", map[string]any{"environmentId": w.env, "name": "db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
	w.exec(`insert into database_links (database_id, service_id) values ($1, $2)`, w.db, w.web)
	w.exec(`insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed, made_at) values ($1, $2, $3, $4, 'shop_web', '\x00', now())`,
		uuid.Must(uuid.NewV7()), w.ws, w.db, w.web)
	w.exec(`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed, checked_at)
		values ($1, $2, 'R2', 'https://abc.r2.cloudflarestorage.com', 'b', 'k', '\x00', now())`, uuid.Must(uuid.NewV7()), w.ws)
	w.backup(w.db, "database", 60*time.Second, 1<<30)
	w.c = &movecheck.Checker{Pool: pool, Jobs: w.h,
		Hello: func(id uuid.UUID) (proto.Hello, bool) {
			return proto.Hello{Caps: &proto.HelperCaps{MoveCheck: w.newest[id], MoveLease: w.newest[id], MoveRestore: w.newest[id], MoveForward: w.newest[id]}}, w.connected[id]
		},
		Resolve: func(_ context.Context, host string) ([]net.IP, error) {
			if ips, ok := w.names[host]; ok {
				return ips, nil
			}
			return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
		}}
	return w
}

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) must(name string, in any) map[string]any {
	w.t.Helper()
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: owner, WorkspaceID: w.ws, Input: raw})
	if err != nil {
		w.t.Fatalf("%s: %v", name, err)
	}
	m, _ := out.(map[string]any)
	return m
}

// backup records a finished backup of a part that took took.
func (w *world) backup(svc uuid.UUID, part string, took time.Duration, bytes int64) {
	w.t.Helper()
	var st uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select id from backup_storages where workspace_id = $1 limit 1`, w.ws).Scan(&st); err != nil {
		w.t.Fatal(err)
	}
	end := time.Now().Add(-time.Hour)
	w.exec(`insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, bytes, source_bytes, started_at, finished_at)
		values ($1, $2, $3, $4, $5, 'succeeded', $6, $6, $7, $8)`, uuid.Must(uuid.NewV7()), w.ws, svc, st, part, bytes, end.Add(-took), end)
}

func (w *world) check() movecheck.Report {
	w.t.Helper()
	r, err := w.c.Check(context.Background(), w.ws, w.env, w.b)
	if err != nil {
		w.t.Fatal(err)
	}
	return r
}

func has(r movecheck.Report, words string) bool {
	return slices.ContainsFunc(r.Refusals, func(s string) bool { return strings.Contains(s, words) })
}

func TestCheckPassesAMoveThatCanStart(t *testing.T) {
	w := setup(t)
	r := w.check()
	if len(r.Refusals) != 0 || !r.Fits || r.Long {
		t.Fatalf("report = %+v", r)
	}
	// 60 s backup twice (no restore test yet), plus the usual deploy (1 min).
	if r.Quiet != 180 {
		t.Fatalf("quiet = %d s, want 180", r.Quiet)
	}
	if r.NeedDisk != (1<<30)+(1<<30)/5 || !r.DiskKnown {
		t.Fatalf("disk = %d (known %v)", r.NeedDisk, r.DiskKnown)
	}
	if len(w.h.jobs) != 1 || len(w.h.jobs[0].Postgres) != 1 || !slices.Equal(w.h.jobs[0].Postgres[0].Users, []string{"shop_web"}) {
		t.Fatalf("look inside = %+v", w.h.jobs)
	}
}

func TestCheckRefusesWhatTheDesignRefuses(t *testing.T) {
	w := setup(t)
	w.connected[w.b] = false
	w.newest[w.a] = false
	if r := w.check(); !has(r, "apps-02 is not connected") || !has(r, "Update apps-01's helper first") || len(w.h.jobs) != 0 {
		t.Fatalf("refusals = %q, jobs %d", r.Refusals, len(w.h.jobs))
	}
	w.connected[w.b], w.newest[w.a] = true, true

	// Storage on A, by address, then by name.
	w.exec(`update backup_storages set endpoint = 'http://203.0.113.1:9000'`)
	if r := w.check(); !has(r, "The backup storage is on apps-01. Use storage that is not on this server.") {
		t.Fatalf("storage at A's address: %q", r.Refusals)
	}
	w.exec(`update backup_storages set endpoint = 'https://minio.example.com'`)
	w.names["minio.example.com"] = []net.IP{net.ParseIP("203.0.113.1")}
	if r := w.check(); !has(r, "The backup storage is on apps-01") {
		t.Fatalf("storage named for A: %q", r.Refusals)
	}
	w.exec(`update backup_storages set check_error = 'denied'`)
	if r := w.check(); !has(r, "Connect backup storage first") {
		t.Fatalf("no storage: %q", r.Refusals)
	}
	w.exec(`update backup_storages set check_error = '', endpoint = 'https://abc.r2.cloudflarestorage.com'`)

	// Room, a stopped part, a part with no user of its own, a deploy.
	w.exec(`update servers set mem_total_bytes = 268435456 where id = $1`, w.b)
	w.exec(`update services set settings = settings || '{"paused": true}', live_settings = coalesce(live_settings, settings) || '{"paused": true}' where id = $1`, w.db)
	w.exec(`update database_users set made_at = null`)
	w.exec(`insert into deployments (id, workspace_id, environment_id, service_id, service_ids, tag, trigger, status) values ($1, $2, $4, $3, array[$3]::uuid[], 'v1', 'dashboard', 'queued')`,
		uuid.Must(uuid.NewV7()), w.ws, w.web, w.env)
	r := w.check()
	// Short of memory is said, not refused (#2050).
	if !slices.ContainsFunc(r.Warnings, func(s string) bool { return strings.HasPrefix(s, "Tight: apps-02 has 0 MB of room for new apps") }) {
		t.Errorf("warnings %q lack the tight memory", r.Warnings)
	}
	for _, want := range []string{
		"db is stopped. Start it again first",
		"web connects as the database's main user. Give it its own user first.",
		"web is being deployed. Wait for the deploy to end.",
	} {
		if !has(r, want) {
			t.Errorf("refusals %q lack %q", r.Refusals, want)
		}
	}
}

// A part counts as stopped by its deployed settings, as its booking does
// (#1756): a pause saved and not deployed leaves it running.
func TestCheckReadsPausedFromTheDeployedSettings(t *testing.T) {
	w := setup(t)
	w.exec(`update services set live_settings = coalesce(live_settings, settings), settings = settings || '{"paused": true}' where id = $1`, w.db)
	if r := w.check(); has(r, "db is stopped") {
		t.Fatalf("a pause only saved refuses: %q", r.Refusals)
	}
	w.exec(`update services set live_settings = live_settings || '{"paused": true}', settings = settings - 'paused' where id = $1`, w.db)
	if r := w.check(); !has(r, "db is stopped") {
		t.Fatalf("a deployed pause does not refuse: %q", r.Refusals)
	}
}

func TestCheckQuietTimeLimit(t *testing.T) {
	w := setup(t)
	w.backup(w.db, "database", 20*time.Minute, 1<<30)
	if r := w.check(); !r.Long || !has(r, "The quiet time would be about 41 minutes, longer than the 30 minutes a move allows.") {
		t.Fatalf("report = %+v", r)
	}
	w.exec(`delete from backup_runs`)
	if r := w.check(); !has(r, "Back up db once first, so the quiet time can be estimated.") {
		t.Fatalf("refusals = %q", r.Refusals)
	}
}

func TestCheckReadsInsideTheDatabases(t *testing.T) {
	w := setup(t)
	w.must("database.create", map[string]any{"environmentId": w.env, "name": "cache", "engine": "redis", "version": "8"})
	w.h.answer = proto.MoveCheckResult{
		Postgres: []proto.MoveCheckPGResult{{ServiceID: w.db.String(),
			Owned:    []proto.MoveOwned{{User: "shop_web", Database: "app", Object: "table orders"}, {User: "shop_web", Database: "app", Object: "sequence orders_id_seq"}},
			Definers: []string{"app: add_order(integer)"},
			Outside:  []string{"10.0.0.7"},
		}},
	}
	for _, s := range w.cacheIDs() {
		w.h.answer.Redis = append(w.h.answer.Redis, proto.MoveCheckRedisResult{ServiceID: s, Version: "6.0.16"})
	}
	r := w.check()
	if !has(r, "web owns table orders, sequence orders_id_seq. Give them to the data role first.") || !has(r, "cache runs a Redis too old to pause writes. Upgrade it first.") {
		t.Fatalf("refusals = %q", r.Refusals)
	}
	if len(r.Owned) != 1 || r.Owned[0].AppID != w.web || r.Owned[0].DatabaseID != w.db {
		t.Fatalf("owned = %+v", r.Owned)
	}
	if len(r.Definers) != 1 || r.Definers[0] != "During the quiet time add_order(integer) can't be called. Parts that call it fail until the move ends." {
		t.Fatalf("definers = %q", r.Definers)
	}
	if len(r.Warnings) != 2 || !strings.Contains(r.Warnings[1], "Something at 10.0.0.7 logs in to db as its main user.") {
		t.Fatalf("warnings = %q", r.Warnings)
	}
}

func (w *world) cacheIDs() []string {
	var id uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select id from services where name = 'cache'`).Scan(&id); err != nil {
		w.t.Fatal(err)
	}
	return []string{id.String()}
}

// The check gives the storage a move uses, and a move that starts checks it
// again (#1416: StartMove trusted any storage it was given).
func TestCheckGivesTheStorageAndChecksItAgain(t *testing.T) {
	w := setup(t)
	ctx := context.Background()
	r := w.check()
	var st uuid.UUID
	if err := w.pool.QueryRow(ctx, `select id from backup_storages where workspace_id = $1`, w.ws).Scan(&st); err != nil {
		t.Fatal(err)
	}
	if r.Storage != st {
		t.Fatalf("storage = %s, want %s", r.Storage, st)
	}
	if err := w.c.StorageOK(ctx, w.ws, w.a, st); err != nil {
		t.Fatalf("a storage the check gave = %v", err)
	}
	// Since the check: moved onto A, failed its check, gone.
	w.exec(`update backup_storages set endpoint = 'http://203.0.113.1:9000'`)
	if err := w.c.StorageOK(ctx, w.ws, w.a, st); err == nil || !strings.Contains(err.Error(), "is on apps-01") {
		t.Fatalf("storage now on A = %v", err)
	}
	w.exec(`update backup_storages set endpoint = 'https://abc.r2.cloudflarestorage.com', check_error = 'denied'`)
	if err := w.c.StorageOK(ctx, w.ws, w.a, st); err == nil || !strings.Contains(err.Error(), "failed its last check") {
		t.Fatalf("storage that failed its check = %v", err)
	}
	if err := w.c.StorageOK(ctx, w.ws, w.a, uuid.Must(uuid.NewV7())); err == nil || !strings.Contains(err.Error(), "is gone") {
		t.Fatalf("storage that is gone = %v", err)
	}
	// Another workspace's storage is never taken.
	other, _ := tenancy.NewStore(w.pool).CreateWorkspace(ctx, w.pool, "Other")
	theirs := uuid.Must(uuid.NewV7())
	w.exec(`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed, checked_at)
		values ($1, $2, 'R2', 'https://abc.r2.cloudflarestorage.com', 'b', 'k', '\x00', now())`, theirs, other.ID)
	if err := w.c.StorageOK(ctx, w.ws, w.a, theirs); err == nil || !strings.Contains(err.Error(), "is gone") {
		t.Fatalf("another workspace's storage = %v", err)
	}
}

// A move does not copy a MariaDB or MySQL part yet: it would arrive empty,
// so the move is refused, naming it (#96).
func TestCheckRefusesAMySQLLikePart(t *testing.T) {
	w := setup(t)
	w.exec(`update services set settings = jsonb_set(settings, '{database,engine}', '"mariadb"') where id = $1`, w.db)
	if r := w.check(); !has(r, "db is a MariaDB or MySQL database, which a move does not copy yet") {
		t.Fatalf("refusals = %q", r.Refusals)
	}
}

// Nor a ClickHouse part (#2086).
func TestCheckRefusesAClickHousePart(t *testing.T) {
	w := setup(t)
	w.exec(`update services set settings = jsonb_set(settings, '{database,engine}', '"clickhouse"') where id = $1`, w.db)
	if r := w.check(); !has(r, "db is a ClickHouse database, which a move does not copy yet") {
		t.Fatalf("refusals = %q", r.Refusals)
	}
}

// #1434 item 2: a server with no public address cannot be forwarded to:
// a warning, not a refusal (it may be reached another way).
func TestCheckWarnsWhenTheNewServerHasNoPublicAddress(t *testing.T) {
	w := setup(t)
	if r := w.check(); slices.ContainsFunc(r.Warnings, func(s string) bool { return strings.Contains(s, "no public address") }) {
		t.Fatalf("warned with a public address: %q", r.Warnings)
	}
	w.exec(`update servers set public_ip = null where id = $1`, w.b)
	r := w.check()
	if len(r.Refusals) != 0 {
		t.Fatalf("refused: %q", r.Refusals)
	}
	if !slices.ContainsFunc(r.Warnings, func(s string) bool {
		return strings.Contains(s, "apps-02 has no public address, so apps-01 cannot forward visitors to it")
	}) {
		t.Fatalf("warnings = %q", r.Warnings)
	}
}

// #1395 item 3: B's free disk not reported yet is said, not passed over.
func TestCheckWarnsWhenTheDiskIsNotKnown(t *testing.T) {
	w := setup(t)
	w.exec(`delete from server_metrics where server_id = $1`, w.b)
	r := w.check()
	if r.DiskKnown || !slices.ContainsFunc(r.Warnings, func(s string) bool {
		return strings.Contains(s, "does not know yet how much disk apps-02 has free") && strings.Contains(s, "1.2 GB")
	}) {
		t.Fatalf("known %v, warnings %q", r.DiskKnown, r.Warnings)
	}
	if len(r.Refusals) != 0 {
		t.Fatalf("refused: %q", r.Refusals)
	}
}

// #1395 item 2: a storage reached only on A itself (a container's name,
// localhost, a loopback or unspecified address, a name that looks up to
// one) counts as on A; a private address, maybe on a network A and B
// share, does not. The refusal says "only reachable on" for these, as it is
// not a claim that the storage's own machine is A (#1395, review of #1552).
func TestCheckStorageOnlyReachableOnA(t *testing.T) {
	for endpoint, onA := range map[string]bool{
		"http://minio:9000":        true,
		"http://localhost:9000":    true,
		"http://s3.localhost:9000": true,
		"http://127.0.0.1:9000":    true,
		"http://[::1]:9000":        true,
		"http://0.0.0.0:9000":      true,
		"http://[::]:9000":         true,
		"http://self.example.com":  true,
		"http://10.0.0.5:9000":     false,
		"https://s3.example.com/":  false,
	} {
		w := setup(t)
		w.names["s3.example.com"] = []net.IP{net.ParseIP("198.51.100.20")}
		w.names["self.example.com"] = []net.IP{net.ParseIP("127.0.0.1")}
		w.exec(`update backup_storages set endpoint = $1 where workspace_id = $2`, endpoint, w.ws)
		r := w.check()
		if got := has(r, "The backup storage is only reachable on apps-01. Use storage that is not on this server."); got != onA {
			t.Errorf("%s: on A = %v, want %v (%q)", endpoint, got, onA, r.Refusals)
		}
		if has(r, "The backup storage is on apps-01") {
			t.Errorf("%s: said it is on apps-01, but only A can reach it: %q", endpoint, r.Refusals)
		}
	}
	// The move's own recheck says the same.
	w := setup(t)
	w.exec(`update backup_storages set endpoint = 'http://minio:9000'`)
	var st uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `select id from backup_storages where workspace_id = $1`, w.ws).Scan(&st); err != nil {
		t.Fatal(err)
	}
	if err := w.c.StorageOK(context.Background(), w.ws, w.a, st); err == nil || !strings.Contains(err.Error(), "only reachable on apps-01") {
		t.Fatalf("StorageOK for a name only A reaches = %v", err)
	}
}

// #1395 item 3: with no backup of the app there is no size to compare, so
// B's unreported disk is not warned about.
func TestCheckDoesNotWarnAboutDiskWhenNoBackupExists(t *testing.T) {
	w := setup(t)
	w.exec(`delete from backup_runs`)
	w.exec(`delete from server_metrics where server_id = $1`, w.b)
	r := w.check()
	if r.NeedDisk != 0 || slices.ContainsFunc(r.Warnings, func(s string) bool { return strings.Contains(s, "how much disk") }) {
		t.Fatalf("need %d, warnings %q", r.NeedDisk, r.Warnings)
	}
}

// #1395 item 3: B's disk is checked against what the last backups read
// (the data's own size), not what they added to the storage (compressed,
// only what changed). A backup from a helper that did not say is still
// counted by what it added, and the check says the data may need more.
func TestCheckDiskFromWhatTheBackupsRead(t *testing.T) {
	w := setup(t)
	older := func(r movecheck.Report) bool {
		return slices.ContainsFunc(r.Warnings, func(s string) bool { return strings.Contains(s, "Update the helper on apps-01") })
	}
	w.exec(`update backup_runs set source_bytes = null`) // from a helper before 1.11.2
	r := w.check()
	if r.NeedDisk != (1<<30)+(1<<30)/5 || !older(r) {
		t.Fatalf("from older backups: disk = %d, warnings %q", r.NeedDisk, r.Warnings)
	}
	// An older helper's backup of data that did not change added nothing:
	// counted as 0, still said (review of #1608).
	w.exec(`update backup_runs set bytes = 0`)
	if r = w.check(); r.NeedDisk != 0 || !older(r) {
		t.Fatalf("from older backups that added nothing: disk = %d, warnings %q", r.NeedDisk, r.Warnings)
	}
	w.exec(`update backup_runs set bytes = 1073741824`)
	w.exec(`update backup_runs set source_bytes = bytes * 5`)
	r = w.check()
	if read := int64(5 << 30); r.NeedDisk != read+read/5 || older(r) {
		t.Fatalf("from what was read: disk = %d, warnings %q", r.NeedDisk, r.Warnings)
	}
	// db is a database: its backup is a dump, so room to spare is asked for.
	if !slices.ContainsFunc(r.Warnings, func(s string) bool { return strings.Contains(s, "take more room once restored") }) {
		t.Fatalf("no word about dumps: %q", r.Warnings)
	}
	// 100 GB of data, of which backups added 1 GB, does not fit in 90 GB.
	w.exec(`update backup_runs set source_bytes = 107374182400`)
	if r = w.check(); r.Fits || !has(r, "of disk and has") {
		t.Fatalf("100 GB of data on 90 GB free: report = %+v", r)
	}
}

// #2050: B's room is what B really used this week, less its margin and the
// limits of a part added there within the hour; the moving app needs what
// it really used (its limits before it has run). Short is said, not refused.
func TestMoveRoomCountsWhatIsReallyUsed(t *testing.T) {
	w := setup(t)
	const mib = int64(1 << 20)
	w.exec(`update services set settings = settings || '{"memoryBytes": 2147483648}', live_settings = coalesce(live_settings, settings) || '{"memoryBytes": 2147483648}' where id = $1`, w.web)
	w.exec(`update services set settings = settings || '{"memoryBytes": 1073741824}', live_settings = coalesce(live_settings, settings) || '{"memoryBytes": 1073741824}' where id = $1`, w.db)
	at := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Minute)
	w.exec(`insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum) values (60, 'container', $1, 'mem', $2, $3, $3, $3)`, w.web.String(), at, float64(336*mib))
	// B used 1 GiB at its most, and a part with a 5 GiB limit was just added there.
	w.exec(`insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum) values (60, 'server', $1, 'mem', $2, $3, $3, $3)`, w.b.String(), at, float64(1024*mib))
	p := w.must("project.create", map[string]any{"name": "Other"})
	other := w.must("environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": w.b})["id"].(uuid.UUID)
	svc := w.must("service.create", map[string]any{"environmentId": other, "name": "big", "image": "app"})["id"].(uuid.UUID)
	w.exec(`update services set settings = settings || '{"memoryBytes": 5368709120}', live_settings = settings || '{"memoryBytes": 5368709120}' where id = $1`, svc)
	r := w.check()
	// web used 336 MiB at its most; the database has not run: its 1 GiB limit.
	if r.NeedMemory != 336*mib+1024*mib {
		t.Fatalf("need %d MiB", r.NeedMemory/mib)
	}
	if want := int64(8<<30) - room.Margin(8<<30) - 1024*mib - 5120*mib; r.FreeMemory != want || !r.Fits || len(r.Refusals) != 0 {
		t.Fatalf("free %d MiB, want %d; report %+v", r.FreeMemory/mib, want/mib, r)
	}
	if !slices.ContainsFunc(r.Warnings, func(s string) bool { return strings.HasPrefix(s, "Tight: apps-02 has 1 GB of room for new apps") }) {
		t.Fatalf("warnings = %q", r.Warnings)
	}
	// An hour on, B's own measure includes the part: its limit no longer counts.
	w.exec(`update services set created_at = now() - interval '2 hours' where id = $1`, svc)
	if r = w.check(); r.FreeMemory != int64(8<<30)-room.Margin(8<<30)-1024*mib || slices.ContainsFunc(r.Warnings, func(s string) bool { return strings.HasPrefix(s, "Tight") }) {
		t.Fatalf("report = %+v", r)
	}
}

// #1619: a part whose ceiling is more than B can give never moves there,
// whatever it books.
func TestMoveRefusesACeilingLargerThanTheServer(t *testing.T) {
	w := setup(t)
	w.exec(`update services set settings = settings || '{"memoryBytes": 8589934592}', live_settings = coalesce(live_settings, settings) || '{"memoryBytes": 8589934592}' where id = $1`, w.web)
	if r := w.check(); r.Fits || !has(r, "web may use up to 8 GB, more than apps-02 can give") {
		t.Fatalf("report = %+v", r)
	}
}

// A server that never said its memory: the move waits, never fits on 0.
func TestMoveWaitsForAServerThatNeverSaidItsMemory(t *testing.T) {
	w := setup(t)
	w.exec(`update servers set mem_total_bytes = null where id = $1`, w.b)
	if r := w.check(); r.Fits || !has(r, "apps-02 has not said yet how much memory it has") {
		t.Fatalf("report = %+v", r)
	}
}
