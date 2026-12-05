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
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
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
	// endpoint is where the workspace's storage is.
	endpoint string
}

func newRehearsalWorld(t *testing.T) *rehearsalWorld {
	t.Helper()
	master := bytes.Repeat([]byte{7}, 32)
	return &rehearsalWorld{t: t, master: master, listed: []string{"aaaa1111" + strings.Repeat("0", 56)}, endpoint: "https://s3.example.com",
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
		{`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 'Main', $4, 'bkt', 'id', $3)`, []any{st, ws, sealedSt, w.endpoint}},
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

// rehearse start never marks a machine that is, or may be, a live control
// server (#1316): the checks come before the marker, so a run by mistake on
// the live server changes nothing there.
func TestRehearseStartNeverMarksALiveServer(t *testing.T) {
	t.Setenv("STACKSTEAD_RESTORE_ACCESS_KEY_ID", "id")
	t.Setenv("STACKSTEAD_RESTORE_SECRET_KEY", "secret")
	cases := map[string]func(w *rehearsalWorld){
		"a database with tables": func(w *rehearsalWorld) {
			pool, err := db.Open(context.Background(), w.cfg.DatabaseURL)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			if err := db.Migrate(context.Background(), pool); err != nil {
				t.Fatal(err)
			}
		},
		"a master key": func(w *rehearsalWorld) {
			if err := os.WriteFile(filepath.Join(w.cfg.DataDir, "master.key"), w.master, 0o600); err != nil {
				t.Fatal(err)
			}
		},
		"the control server's service": func(*rehearsalWorld) {
			unit := filepath.Join(t.TempDir(), "stackstead-brain.service")
			if err := os.WriteFile(unit, []byte("[Unit]\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			old := controlUnit
			controlUnit = unit
			t.Cleanup(func() { controlUnit = old })
		},
		"a real address": func(w *rehearsalWorld) { w.cfg.PublicURL = "https://panel.example.com" },
	}
	for name, setUp := range cases {
		t.Run(name, func(t *testing.T) {
			w := newRehearsalWorld(t)
			setUp(w)
			var out bytes.Buffer
			err := rehearse(context.Background(), w.cfg, []string{"start", "--kit", w.kit(), "--report", filepath.Join(t.TempDir(), "r.txt")}, &out, w.deps())
			if err == nil {
				t.Fatal("rehearse start ran")
			}
			if rehearsal.Marked(w.cfg.DataDir) {
				t.Fatalf("marked after refusing: %v", err)
			}
			if len(w.calls) != 0 {
				t.Fatalf("restic ran: %v", w.calls)
			}
		})
	}
}

// The real restic runner (its argument order, --retry-lock added before
// --no-lock) with the reachable network held to two local stand-ins (#1316):
// restic is a script that refuses any call without --no-lock and says where
// its secret files are; the workspace bucket is a local S3 that refuses
// anything but a read. Any request through Go's default HTTP transport (the
// clients for DNS, mail, alerts, GitHub and updates use it) fails the test.
// What it does not cover: minio's own transport (only the bucket list uses
// it, pointed at the stand-in) and raw dials such as SMTP, which no code the
// rehearsal runs makes.
func TestRehearseWithTheRealResticRunnerAndHTTPBlocked(t *testing.T) {
	t.Setenv("STACKSTEAD_RESTORE_ACCESS_KEY_ID", "id")
	t.Setenv("STACKSTEAD_RESTORE_SECRET_KEY", "secret")
	var mu sync.Mutex
	var s3 []string
	srv := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		mu.Lock()
		s3 = append(s3, r.Method+" "+r.URL.Path)
		mu.Unlock()
		if r.Method != http.MethodGet {
			rw.WriteHeader(http.StatusForbidden)
			return
		}
		prefix := r.URL.Query().Get("prefix")
		_, _ = fmt.Fprintf(rw, `<?xml version="1.0" encoding="UTF-8"?><ListBucketResult xmlns="http://s3.amazonaws.com/doc/2006-03-01/"><Name>bkt</Name><Prefix>%s</Prefix><KeyCount>1</KeyCount><MaxKeys>1000</MaxKeys><IsTruncated>false</IsTruncated><Contents><Key>%saaaa1111%s</Key><Size>1</Size><ETag>"x"</ETag><LastModified>2026-12-01T10:00:00.000Z</LastModified></Contents></ListBucketResult>`,
			prefix, prefix, strings.Repeat("0", 56))
	}))
	defer srv.Close()
	// Everything else that speaks HTTP through the default transport fails.
	var stray []string
	old := http.DefaultTransport
	http.DefaultTransport = roundTrip(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		stray = append(stray, r.URL.String())
		mu.Unlock()
		return nil, errors.New("networking is blocked in this test")
	})
	t.Cleanup(func() { http.DefaultTransport = old })

	w := newRehearsalWorld(t)
	w.endpoint = srv.URL
	tools := filepath.Join(w.cfg.DataDir, "tools")
	if err := os.MkdirAll(tools, 0o700); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 3, 20, 0, 0, 0, time.UTC)
	snaps, _ := json.Marshal([]map[string]any{
		{"id": "db1", "time": t0, "tags": []string{"platform", "part:database", "version:v1.7.0"}, "paths": []string{"/var/lib/stackstead"}},
		{"id": "f1", "time": t0.Add(time.Minute), "tags": []string{"platform", "part:files", "version:v1.7.0"}, "paths": []string{"/var/lib/stackstead"}},
	})
	for name, body := range map[string][]byte{"snapshots.json": snaps, "backed-up-master.key": w.master} {
		if err := os.WriteFile(filepath.Join(tools, name), body, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	script := `#!/bin/sh
echo "$* | $RESTIC_PASSWORD_FILE" >>"$HOME/calls.log"
case " $* " in *" --no-lock "*) ;; *) echo "this call would lock the repository" >&2; exit 9 ;; esac
case "$1" in
snapshots) cat "$HOME/snapshots.json" ;;
restore)
	while [ $# -gt 0 ]; do [ "$1" = --target ] && target=$2; shift; done
	cp "$HOME/backed-up-master.key" "$target/master.key" ;;
dump) printf PGDMP ;;
*) echo "unexpected $1" >&2; exit 9 ;;
esac
`
	bin := filepath.Join(tools, "restic-"+backups.ResticVersion+"-"+runtime.GOARCH)
	if err := os.WriteFile(bin, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	d := liveRehearseDeps(w.cfg)
	d.LoadDump = w.deps().LoadDump // pg_restore here is older than the test database
	var out bytes.Buffer
	if err := rehearse(context.Background(), w.cfg, []string{"start", "--kit", w.kit(), "--report", filepath.Join(t.TempDir(), "r.txt")}, &out, d); err != nil {
		t.Fatalf("rehearse: %v\n%s", err, out.String())
	}
	log, err := os.ReadFile(filepath.Join(tools, "calls.log"))
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSpace(string(log)), "\n")
	if len(calls) != 3 {
		t.Fatalf("restic calls = %q", calls)
	}
	for _, c := range calls {
		args, pw, _ := strings.Cut(c, " | ")
		if !strings.Contains(args, "--retry-lock 30m") || !strings.Contains(args, "--no-lock") {
			t.Fatalf("restic ran %q", args)
		}
		// Its password and credentials are kept in the data folder, so they
		// go when the rehearsal is removed, even if it was killed.
		if !strings.HasPrefix(pw, w.cfg.DataDir+string(os.PathSeparator)) {
			t.Fatalf("restic's secret files were in %s, not the data folder", pw)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if len(stray) != 0 {
		t.Fatalf("requests outside the stand-ins: %v", stray)
	}
	for _, r := range s3 {
		if !strings.HasPrefix(r, "GET ") {
			t.Fatalf("the bucket was asked %s", r)
		}
	}
	if len(s3) == 0 || !strings.Contains(out.String(), "Passed") {
		t.Fatalf("s3 %v, out:\n%s", s3, out.String())
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// A restore that fails quoting rows (#1316) says only its first line, with
// the quoted values hidden: no row reaches the terminal or the journal.
func TestRehearseFailureQuotesNoRow(t *testing.T) {
	t.Setenv("STACKSTEAD_RESTORE_ACCESS_KEY_ID", "id")
	t.Setenv("STACKSTEAD_RESTORE_SECRET_KEY", "secret")
	w := newRehearsalWorld(t)
	d := w.deps()
	d.LoadDump = func(context.Context, io.Reader) error {
		return errors.New("pg_restore: error: COPY failed for table \"people\": invalid input syntax: \"alice@example.com\"\nCONTEXT: COPY people, line 3: \"3\talice@example.com\tsecret-value\"")
	}
	// Reading the dump stops too, with pg_restore's words: they reach the
	// progress lines, which must not quote the row either.
	restic := d.Restic
	d.Restic = func(ctx context.Context, repo proto.Repo, pw []byte, args []string, in io.Reader, out io.Writer) (string, error) {
		if slices.Contains(args, "dump") {
			return "", errors.New("pg_restore: error: COPY failed for table \"people\": \"alice@example.com\"\nCONTEXT: \"secret-value\"")
		}
		return restic(ctx, repo, pw, args, in, out)
	}
	var stdout strings.Builder
	err := rehearse(context.Background(), w.cfg, []string{"start", "--kit", w.kit(), "--report", filepath.Join(t.TempDir(), "r.txt")}, &stdout, d)
	if err == nil {
		t.Fatal("a failed restore passed")
	}
	if s := stdout.String(); strings.Contains(s, "alice@example.com") || strings.Contains(s, "secret-value") || !strings.Contains(s, "also stopped") {
		t.Fatalf("the progress lines quote a row: %q", s)
	}
	if s := err.Error(); strings.Contains(s, "alice@example.com") || strings.Contains(s, "secret-value") || strings.Contains(s, "\n") {
		t.Fatalf("the error quotes a row: %q", s)
	}
	if !strings.Contains(err.Error(), "COPY failed") || !strings.Contains(err.Error(), "--remove-rehearsal") {
		t.Fatalf("the error no longer says what failed or what to do: %q", err)
	}
}

// The rebuild's progress lines (restore-platform) quiet every error too.
func TestQuietLogfHidesRows(t *testing.T) {
	var b strings.Builder
	quietLogf(&b)("stopped: %v (%s)", errors.New("ERROR: \"alice@example.com\"\nCONTEXT: \"secret-value\""), "plain")
	if s := b.String(); strings.Contains(s, "alice") || strings.Contains(s, "secret-value") || s != "stopped: ERROR: \"…\" (plain)\n" {
		t.Fatalf("got %q", s)
	}
}
