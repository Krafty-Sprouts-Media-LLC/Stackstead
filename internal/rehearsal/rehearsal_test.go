// Tests for the checks of a rehearsed rebuild (#1307): what the restored
// database holds is counted, every sealed value is opened with the restored
// key and the ones that do not open are named (never shown), and each
// storage's restore points are looked for in its bucket.
package rehearsal

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// world is a restored database: one workspace with an app of two parts (and
// a restore copy, which is not a part), three variables, a server, a storage
// with a policy, and its restore points.
type world struct {
	t       *testing.T
	pool    *pgxpool.Pool
	box     *secrets.Box
	ws      uuid.UUID
	storage backups.Storage
	web, db uuid.UUID
	vars    []uuid.UUID
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	if err != nil {
		t.Fatal(err)
	}
	w := &world{t: t, pool: pool, box: box}
	ws, err := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "Acme")
	if err != nil {
		t.Fatal(err)
	}
	w.ws = ws.ID
	server, project, env := id(), id(), id()
	w.web, w.db = id(), id()
	w.exec(`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, server, w.ws)
	w.exec(`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, project, w.ws)
	w.exec(`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, env, w.ws, project, server)
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'web', 'x'), ($4, $2, $3, 'database', 'db', 'postgres')`,
		w.web, w.ws, env, w.db)
	w.exec(`insert into services (id, workspace_id, environment_id, kind, name, image, restore_of) values ($1, $2, $3, 'database', 'db-copy', 'postgres', $4)`,
		id(), w.ws, env, w.db)
	for i, secret := range []bool{true, false, false} {
		v := id()
		sealed, err := box.Seal([]byte("value-"+string(rune('a'+i))), "variables:"+v.String())
		if err != nil {
			t.Fatal(err)
		}
		meta := `{"secret": false}`
		if secret {
			meta = `{"secret": true}`
		}
		w.exec(`insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed, live, live_value_sealed)
			values ($1, $2, $3, $4, $5, $6, $7, $6, $7)`, v, w.ws, env, w.web, "NAME_"+string(rune('A'+i)), meta, sealed)
		w.vars = append(w.vars, v)
	}
	w.storage = backups.Storage{WorkspaceID: w.ws, Name: "Main bucket", Endpoint: "https://s3.example.com", Bucket: "b", Region: "eu", AccessKeyID: "id"}
	w.storage.ID = id()
	if w.storage.SecretSealed, err = box.Seal([]byte("storage-secret"), "backup-storage:"+w.storage.ID.String()); err != nil {
		t.Fatal(err)
	}
	if err := backups.SaveStorage(ctx, pool, &w.storage); err != nil {
		t.Fatal(err)
	}
	w.exec(`insert into backup_policies (id, workspace_id, name, every, keep_daily) values ($1, $2, 'Daily', 'day', 7)`, id(), w.ws)
	return w
}

func id() uuid.UUID { return uuid.Must(uuid.NewV7()) }

func (w *world) exec(sql string, args ...any) {
	w.t.Helper()
	if _, err := w.pool.Exec(context.Background(), sql, args...); err != nil {
		w.t.Fatal(err)
	}
}

// point records a restore point of a part, made at.
func (w *world) point(service uuid.UUID, part, snapshot string, at time.Time, status string) {
	w.t.Helper()
	w.exec(`insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, snapshot_id, queued_at, finished_at)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $8)`, id(), w.ws, service, w.storage.ID, part, status, snapshot, at)
}

func TestCountsWhatTheBackupHolds(t *testing.T) {
	w := newWorld(t)
	t0 := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	w.point(w.web, "volumes", "aaaa1111", t0, "succeeded")
	w.point(w.db, "database", "bbbb2222", t0, "succeeded")
	w.point(w.db, "database", "", t0.Add(time.Hour), "failed")
	l := Counts(context.Background(), w.pool)
	if !l.OK {
		t.Fatalf("counts failed: %+v", l)
	}
	for _, want := range []string{"1 workspace", "1 app", "2 parts", "3 variables (1 secret, 2 plain)", "1 server", "1 backup storage", "1 backup policy", "2 restore points"} {
		if !strings.Contains(l.Text, want) {
			t.Fatalf("counts %q lack %q", l.Text, want)
		}
	}
}

func TestSecretsOpenWithTheRestoredKeyAndNameWhatDoesNot(t *testing.T) {
	w := newWorld(t)
	l := Secrets(context.Background(), w.pool, w.box)
	// Three variables, next and live each, and the storage's secret key.
	if !l.OK || !strings.Contains(l.Text, "7 of 7") {
		t.Fatalf("secrets = %+v", l)
	}
	// One variable sealed with another key: it is named, by table and row,
	// and its value never shows.
	other, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "other.key"))
	if err != nil {
		t.Fatal(err)
	}
	sealed, _ := other.Seal([]byte("hidden-value"), "variables:"+w.vars[0].String())
	w.exec(`update variables set live_value_sealed = $2 where id = $1`, w.vars[0], sealed)
	l = Secrets(context.Background(), w.pool, w.box)
	if l.OK || !strings.Contains(l.Text, "6 of 7") {
		t.Fatalf("secrets with one that does not open = %+v", l)
	}
	all := l.Text + strings.Join(l.Notes, "\n")
	if !strings.Contains(all, "variables "+w.vars[0].String()) || strings.Contains(all, "hidden-value") || strings.Contains(all, "value-") {
		t.Fatalf("report = %q", all)
	}
}

func TestStoragesFindTheRestorePoints(t *testing.T) {
	w := newWorld(t)
	t0 := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	w.point(w.web, "volumes", "aaaa1111", t0, "succeeded")
	w.point(w.web, "volumes", "aaaa2222", t0.Add(24*time.Hour), "succeeded")
	w.point(w.db, "database", "bbbb1111", t0, "succeeded")
	w.point(w.db, "database", "bbbb2222", t0.Add(24*time.Hour), "succeeded")
	var asked []proto.Repo
	list := func(ids ...string) func(context.Context, proto.Repo) ([]string, error) {
		return func(_ context.Context, r proto.Repo) ([]string, error) {
			asked = append(asked, r)
			var full []string
			for _, s := range ids {
				full = append(full, s+strings.Repeat("0", 56))
			}
			return full, nil
		}
	}
	ctx := context.Background()

	lines := Storages(ctx, w.pool, w.box, list("aaaa1111", "aaaa2222", "bbbb1111", "bbbb2222"))
	if len(lines) != 1 || !lines[0].OK || !strings.Contains(lines[0].Text, "4 of 4") || !strings.Contains(lines[0].Name, "Main bucket") {
		t.Fatalf("all there = %+v", lines)
	}
	if len(asked) != 1 || asked[0].SecretKey != "storage-secret" || !strings.HasSuffix(asked[0].URL, "/b/stackstead/"+w.ws.String()) {
		t.Fatalf("asked %+v", asked)
	}

	// An older point removed since (keep rules thin old points every day):
	// named, but the check passes.
	lines = Storages(ctx, w.pool, w.box, list("aaaa2222", "bbbb1111", "bbbb2222"))
	if !lines[0].OK || !strings.Contains(lines[0].Text, "3 of 4") || !strings.Contains(strings.Join(lines[0].Notes, " "), "aaaa1111") {
		t.Fatalf("an older point gone = %+v", lines)
	}

	// Even the newest point the backup recorded may be gone since: a newer
	// one came after the backup and keep rules removed it. Named, passes.
	lines = Storages(ctx, w.pool, w.box, list("aaaa1111", "aaaa2222", "bbbb1111"))
	if !lines[0].OK || !strings.Contains(strings.Join(lines[0].Notes, " "), "bbbb2222") {
		t.Fatalf("the newest point gone = %+v", lines)
	}

	// A point kept for good is never removed: missing, it fails.
	w.exec(`update backup_runs set kept = true where snapshot_id = 'bbbb2222'`)
	lines = Storages(ctx, w.pool, w.box, list("aaaa1111", "aaaa2222", "bbbb1111"))
	if lines[0].OK || !strings.Contains(strings.Join(lines[0].Notes, " "), "kept for good") {
		t.Fatalf("a kept point gone = %+v", lines)
	}
	w.exec(`update backup_runs set kept = false`)

	// None of the recorded points there: another place, or all lost. Fails.
	lines = Storages(ctx, w.pool, w.box, list("cccc1111"))
	if lines[0].OK || !strings.Contains(lines[0].Text, "0 of 4") {
		t.Fatalf("none there = %+v", lines)
	}

	// A storage that does not answer fails with its error.
	lines = Storages(ctx, w.pool, w.box, func(context.Context, proto.Repo) ([]string, error) { return nil, errors.New("access denied") })
	if lines[0].OK || !strings.Contains(lines[0].Text, "access denied") {
		t.Fatalf("no answer = %+v", lines)
	}

	// A secret key that does not open fails before the bucket is asked.
	other, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "other.key"))
	asked = nil
	lines = Storages(ctx, w.pool, other, list("aaaa1111"))
	if lines[0].OK || len(asked) != 0 || !strings.Contains(lines[0].Text, "secret key") {
		t.Fatalf("secret that does not open = %+v, asked %v", lines, asked)
	}
}

func TestReportEndsWithTheVerdict(t *testing.T) {
	r := Report{Made: time.Date(2026, 12, 3, 21, 0, 0, 0, time.UTC), Version: "v1.7.0"}
	r.Add(Line{Name: "Counts", OK: true, Text: "1 workspace"})
	if r.Failed() != 0 || !strings.HasSuffix(strings.TrimSpace(r.Text()), "Passed") {
		t.Fatalf("report = %q", r.Text())
	}
	r.Add(Line{Name: "Secrets", Text: "6 of 7 opened", Notes: []string{"variables x"}})
	r.Add(Line{Name: "Storage", Text: "access denied"})
	text := r.Text()
	if r.Failed() != 2 || !strings.HasSuffix(strings.TrimSpace(text), "Failed: 2 checks") || !strings.Contains(text, "variables x") {
		t.Fatalf("report = %q", text)
	}
}

func TestMarkerIsSeen(t *testing.T) {
	dir := t.TempDir()
	if Marked(dir) {
		t.Fatal("marked before Mark")
	}
	if err := Mark(dir, time.Now()); err != nil {
		t.Fatal(err)
	}
	if !Marked(dir) {
		t.Fatal("not marked after Mark")
	}
}

// Errors from pg_restore or the bucket can quote a row (#1316): only their
// first line is kept, and quoted values are hidden.
func TestQuietKeepsNoRowData(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"pg_restore: error: COPY failed for table \"people\": ERROR:  invalid input syntax for type integer: \"alice@example.com\"\nCONTEXT:  COPY people, line 3: \"3\talice@example.com\tsecret\"",
			`pg_restore: error: COPY failed for table "…": ERROR:  invalid input syntax for type integer: "…"`},
		{"ERROR: duplicate key value violates unique constraint \"people_email_key\" (SQLSTATE 23505)\nDETAIL: Key (email)=(bob@example.com) already exists.",
			`ERROR: duplicate key value violates unique constraint "…" (SQLSTATE 23505)`},
		{"Key (email)=(bob@example.com) already exists", "Key (…)=(…) already exists"},
		{"The specified key 'stackstead/w/people.csv' does not exist", "The specified key '…' does not exist"},
		{"plain error", "plain error"},
	} {
		if got := Quiet(errors.New(c.in)); got != c.want {
			t.Errorf("Quiet(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
	if Quiet(nil) != "" {
		t.Error("nil")
	}
}
