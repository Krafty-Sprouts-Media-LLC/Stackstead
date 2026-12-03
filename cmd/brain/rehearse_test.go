// Tests for rehearsing a rebuild (#1307): the backup is restored without a
// lock, the copy is checked and a report kept, the platform backup is off in
// the copy, and serve never starts on a machine that holds a rehearsal.
package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/rehearsal"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tlsx"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// rehearsalWorld stands in for the bucket: restic's answers, and a "dump"
// that, once loaded, is a migrated database with one workspace, a variable
// and a storage with a restore point, sealed with the backed-up master key.
type rehearsalWorld struct {
	t      *testing.T
	cfg    config.Config
	master []byte
	calls  []string
	listed []string // the snapshot ids the workspace's bucket holds
}

func newRehearsalWorld(t *testing.T) *rehearsalWorld {
	t.Helper()
	master := bytes.Repeat([]byte{7}, 32)
	return &rehearsalWorld{t: t, master: master, listed: []string{"aaaa1111" + strings.Repeat("0", 56)},
		cfg: config.Config{DatabaseURL: dbtest.URL(t), DataDir: t.TempDir(), TLS: tlsx.Off, PublicURL: "https://rehearsal.invalid"}}
}

func (w *rehearsalWorld) kit() string {
	path := filepath.Join(w.t.TempDir(), "kit.txt")
	text := "Stackstead platform recovery kit\nPlatform backup key: " + strings.Repeat("ab", 32) + "\nMaster key: " +
		base64.StdEncoding.EncodeToString(w.master) + "\nWhere the backups are: s3:https://s3.example.com/b/stackstead/platform\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		w.t.Fatal(err)
	}
	return path
}

func (w *rehearsalWorld) deps() rehearseDeps {
	return rehearseDeps{
		Restic: func(_ context.Context, repo proto.Repo, _ []byte, args []string, _ io.Reader, out io.Writer) (string, error) {
			w.calls = append(w.calls, strings.Join(args, " "))
			t0 := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
			switch args[0] {
			case "snapshots":
				return "", json.NewEncoder(out).Encode([]map[string]any{
					{"id": "db1", "time": t0, "tags": []string{"platform", "part:database", "version:v1.7.0"}, "paths": []string{"/var/lib/stackstead"}},
					{"id": "f1", "time": t0.Add(time.Minute), "tags": []string{"platform", "part:files", "version:v1.7.0"}, "paths": []string{"/var/lib/stackstead"}},
				})
			case "restore":
				return "", os.WriteFile(filepath.Join(w.cfg.DataDir, "master.key"), w.master, 0o600)
			case "dump":
				_, err := io.WriteString(out, "PGDMP")
				return "", err
			}
			return "", errors.New("unexpected " + args[0])
		},
		LoadDump: func(ctx context.Context, r io.Reader) error {
			_, _ = io.Copy(io.Discard, r)
			return w.seed(ctx)
		},
		List: func(context.Context, proto.Repo) ([]string, error) { return w.listed, nil },
	}
}

// seed is the backed-up database: as the live control server had it, with
// its own backup on.
func (w *rehearsalWorld) seed(ctx context.Context) error {
	pool, err := db.Open(ctx, w.cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}
	box, err := secrets.LoadOrCreateKey(filepath.Join(w.cfg.DataDir, "master.key"))
	if err != nil {
		return err
	}
	ws, server, project, env, svc, v, st := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	sealedVar, _ := box.Seal([]byte("v"), "variables:"+v.String())
	sealedSt, _ := box.Seal([]byte("s"), "backup-storage:"+st.String())
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into workspaces (id, name) values ($1, 'Acme')`, []any{ws}},
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, []any{server, ws}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Shop')`, []any{project, ws}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws, project, server}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, 'app', 'web', 'x')`, []any{svc, ws, env}},
		{`insert into variables (id, workspace_id, environment_id, service_id, name, next, next_value_sealed) values ($1, $2, $3, $4, 'A', '{"secret": true}', $5)`, []any{v, ws, env, svc, sealedVar}},
		{`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 'Main', 'https://s3.example.com', 'b', 'id', $3)`, []any{st, ws, sealedSt}},
		{`insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, snapshot_id, finished_at) values ($1, $2, $3, $4, 'volumes', 'succeeded', 'aaaa1111', now())`, []any{uuid.New(), ws, svc, st}},
		{`insert into instance_backup (id, storage_id, enabled) values (1, $1, true) on conflict (id) do update set enabled = true`, []any{st}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			return err
		}
	}
	return nil
}

func TestRehearseRestoresChecksAndReports(t *testing.T) {
	w := newRehearsalWorld(t)
	t.Setenv("STACKSTEAD_RESTORE_ACCESS_KEY_ID", "id")
	t.Setenv("STACKSTEAD_RESTORE_SECRET_KEY", "secret")
	report := filepath.Join(t.TempDir(), "report.txt")
	var out bytes.Buffer
	err := rehearse(context.Background(), w.cfg, []string{"start", "--kit", w.kit(), "--report", report}, &out, w.deps())
	if err != nil {
		t.Fatalf("rehearse: %v\n%s", err, out.String())
	}
	kept, rerr := os.ReadFile(report)
	if rerr != nil {
		t.Fatal(rerr)
	}
	text := string(kept)
	for _, want := range []string{"v1.7.0", "1 workspace", "2 of 2 sealed", "1 of 1 restore points", "How long it took", "Passed"} {
		if !strings.Contains(text, want) {
			t.Fatalf("report lacks %q:\n%s", want, text)
		}
	}
	if !strings.Contains(out.String(), "Passed") {
		t.Fatalf("the report was not printed: %s", out.String())
	}
	// Nothing written to the bucket: every restic call reads without a lock.
	for _, c := range w.calls {
		if !strings.Contains(c, "--no-lock") {
			t.Fatalf("restic ran %q without --no-lock", c)
		}
	}
	if !rehearsal.Marked(w.cfg.DataDir) {
		t.Fatal("no rehearsal marker in the data folder")
	}
	// The copy's own backup is off, so it can never write to the live bucket.
	conn, cerr := pgx.Connect(context.Background(), w.cfg.DatabaseURL)
	if cerr != nil {
		t.Fatal(cerr)
	}
	defer func() { _ = conn.Close(context.Background()) }()
	var on bool
	if err := conn.QueryRow(context.Background(), `select enabled from instance_backup where id = 1`).Scan(&on); err != nil || on {
		t.Fatalf("platform backup enabled = %v, %v", on, err)
	}
}

func TestRehearseFailsWhenACheckFails(t *testing.T) {
	w := newRehearsalWorld(t)
	w.listed = nil // the newest restore point is not in the bucket
	t.Setenv("STACKSTEAD_RESTORE_ACCESS_KEY_ID", "id")
	t.Setenv("STACKSTEAD_RESTORE_SECRET_KEY", "secret")
	var out bytes.Buffer
	err := rehearse(context.Background(), w.cfg, []string{"start", "--kit", w.kit(), "--report", filepath.Join(t.TempDir(), "r.txt")}, &out, w.deps())
	if err == nil || !strings.Contains(out.String(), "Failed: 1 check") {
		t.Fatalf("err %v, out:\n%s", err, out.String())
	}
}

func TestRehearseVersionNamesTheBackupsVersion(t *testing.T) {
	w := newRehearsalWorld(t)
	t.Setenv("STACKSTEAD_RESTORE_ACCESS_KEY_ID", "id")
	t.Setenv("STACKSTEAD_RESTORE_SECRET_KEY", "secret")
	var out bytes.Buffer
	if err := rehearse(context.Background(), w.cfg, []string{"version", "--kit", w.kit()}, &out, w.deps()); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "v1.7.0" || len(w.calls) != 1 || !strings.Contains(w.calls[0], "--no-lock") {
		t.Fatalf("out %q, calls %v", out.String(), w.calls)
	}
	if rehearsal.Marked(w.cfg.DataDir) {
		t.Fatal("reading the version marked the machine")
	}
}

func TestServeRefusesOnARehearsalMachine(t *testing.T) {
	cfg := config.Config{DatabaseURL: dbtest.URL(t), DataDir: t.TempDir(), TLS: tlsx.Off, HTTPAddr: "127.0.0.1:0", HelperAddr: "127.0.0.1:0",
		PublicURL: "http://127.0.0.1"}
	if err := rehearsal.Mark(cfg.DataDir, time.Now()); err != nil {
		t.Fatal(err)
	}
	err := serve(context.Background(), cfg, serveOptions{Logf: t.Logf, Ready: func(string, string) { t.Error("serve started on a rehearsal machine") }})
	if err == nil || !strings.Contains(err.Error(), "--remove-rehearsal") {
		t.Fatalf("serve = %v", err)
	}
}
