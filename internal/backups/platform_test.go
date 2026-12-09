// Tests for the platform's own backup: hourly, with its own key sealed by
// the master key, shown only to instance admins, failures sent to the
// installation's channels, and restic fetched with its published checksum.
package backups_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var instanceAdmin = actions.Actor{Kind: actions.ActorPerson, Label: "root@example.com", Role: tenancy.RoleOwner, InstanceAdmin: true}

// platformWorld is a world with the platform backup set up.
type platformWorld struct {
	*world
	p         *backups.Platform
	mu        sync.Mutex
	calls     [][]string
	fail      error
	failFiles error // fails only the files part
	now       time.Time
	failed    []string
	ok        int
}

func (pw *platformWorld) PlatformFailing(_ context.Context, reason string) {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	pw.failed = append(pw.failed, reason)
}
func (pw *platformWorld) PlatformRecovered(context.Context) {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	pw.ok++
}

func newPlatformWorld(t *testing.T) *platformWorld {
	t.Helper()
	w := newWorld(t)
	d := w.withBackups(t, newFleet())
	dir := t.TempDir()
	key := filepath.Join(dir, "master.key")
	_ = os.WriteFile(key, []byte("the-master-key-bytes"), 0o600)
	pw := &platformWorld{world: w, now: time.Date(2026, 11, 17, 2, 0, 0, 0, time.UTC)}
	pw.p = &backups.Platform{Pool: w.pool, Box: d.Box, DataDir: dir, MasterKeyPath: key, Now: func() time.Time { return pw.now }, Logf: t.Logf, Notify: pw,
		Restic: func(_ context.Context, repo proto.Repo, password []byte, args []string, stdin io.Reader, stdout io.Writer) (string, error) {
			if stdin != nil {
				_, _ = io.Copy(io.Discard, stdin)
			}
			pw.mu.Lock()
			pw.calls = append(pw.calls, args)
			fail := pw.fail
			if pw.failFiles != nil && strings.Contains(strings.Join(args, " "), "part:files") {
				fail = pw.failFiles
			}
			pw.mu.Unlock()
			if fail != nil {
				return "", fail
			}
			switch args[0] {
			case "backup":
				_, _ = io.WriteString(stdout, `{"message_type":"summary","snapshot_id":"abcdef12","data_added":10}`+"\n")
			case "stats":
				_, _ = io.WriteString(stdout, `{"total_size":99}`)
			}
			return "", nil
		},
		Dump: func(context.Context) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader("PGDMP")), nil },
	}
	backups.RegisterPlatformActions(w.reg, pw.p)
	return pw
}

func (pw *platformWorld) execAs(t *testing.T, a actions.Actor, name string, in any) (map[string]any, error) {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := pw.reg.Execute(context.Background(), name, actions.Call{Actor: a, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

func (pw *platformWorld) setUp(t *testing.T) {
	t.Helper()
	out, err := pw.execAs(t, instanceAdmin, "platform.backup.storage.save", storageInput())
	if err != nil {
		t.Fatal(err)
	}
	if res, err := pw.execAs(t, instanceAdmin, "platform.backup.storage.test", map[string]any{"id": out["id"]}); err != nil || res["ok"] != true {
		t.Fatalf("test = %v, %v", res, err)
	}
}

func (pw *platformWorld) count(word string) int {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	n := 0
	for _, c := range pw.calls {
		if c[0] == word {
			n++
		}
	}
	return n
}

func TestPlatformBackupHourly(t *testing.T) {
	pw := newPlatformWorld(t)
	ctx := context.Background()
	pw.setUp(t)
	for _, at := range []time.Duration{0, 30 * time.Minute, 61 * time.Minute} {
		pw.now = time.Date(2026, 11, 17, 2, 0, 0, 0, time.UTC).Add(at)
		if err := pw.p.Tick(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := pw.count("backup"); n != 4 { // the database and the files, twice
		t.Fatalf("backups = %d, want 4", n)
	}
	var forget []string
	for _, c := range pw.calls {
		if c[0] == "forget" {
			forget = c
		}
	}
	got := strings.Join(forget, " ")
	for _, want := range []string{"--tag platform", "--keep-hourly 48", "--keep-daily 30", "--keep-tag keep"} {
		if !strings.Contains(got, want) {
			t.Fatalf("forget %q lacks %q", got, want)
		}
	}
	var files []string
	for _, c := range pw.calls {
		if c[0] == "backup" && !strings.Contains(strings.Join(c, " "), "--stdin") {
			files = c
		}
	}
	if !strings.Contains(strings.Join(files, " "), pw.p.DataDir) || !strings.Contains(strings.Join(files, " "), "--exclude") {
		t.Fatalf("files backup = %v", files)
	}
}

func TestPlatformKeySealed(t *testing.T) {
	pw := newPlatformWorld(t)
	pw.setUp(t)
	var sealed []byte
	if err := pw.pool.QueryRow(context.Background(), `select key_sealed from instance_backup where id = 1`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	key, err := pw.p.Box.Open(sealed, "platform-backup")
	if err != nil || len(key) != 32 || bytes.Contains(sealed, key) {
		t.Fatalf("platform key: %d bytes, %v", len(key), err)
	}
}

func TestPlatformActionsForInstanceAdminsOnly(t *testing.T) {
	pw := newPlatformWorld(t)
	if _, err := pw.execAs(t, actions.Actor{Kind: actions.ActorPerson, Label: "o@example.com", Role: tenancy.RoleOwner}, "platform.backup.storage.save", storageInput()); err == nil {
		t.Fatal("a workspace owner set the platform's storage")
	}
}

func TestPlatformRowOnlyForInstanceAdmins(t *testing.T) {
	pw := newPlatformWorld(t)
	ctx := context.Background()
	coverage, err := backups.PlatformCoverage(ctx, pw.pool, pw.now)
	if err != nil {
		t.Fatal(err)
	}
	const wantReason = "Choose a storage in Settings, Its own backup. Get the recovery kit once State says Covered."
	if coverage.State != backups.StateNone || coverage.Reason != wantReason {
		t.Fatalf("platform coverage = %s, %q; want %s, %q", coverage.State, coverage.Reason, backups.StateNone, wantReason)
	}
	pw.setUp(t)
	if err := pw.p.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	row := func(a actions.Actor) *backups.ServiceCoverage {
		list, err := backups.Coverage(ctx, pw.pool, pw.ws, a, pw.now)
		if err != nil {
			t.Fatal(err)
		}
		for i := range list {
			if list[i].Name == "Stackstead itself" {
				return &list[i]
			}
		}
		return nil
	}
	if row(owner) != nil {
		t.Fatal("a workspace owner sees the platform's backup")
	}
	r := row(instanceAdmin)
	if r == nil || r.State != "covered" {
		t.Fatalf("platform row = %+v", r)
	}
}

func TestPlatformFailureNotifiesInstance(t *testing.T) {
	pw := newPlatformWorld(t)
	pw.setUp(t)
	pw.fail = errors.New("Access Denied")
	_ = pw.p.Tick(context.Background())
	if len(pw.failed) != 1 || !strings.Contains(pw.failed[0], "Access Denied") {
		t.Fatalf("failed = %v", pw.failed)
	}
}

func TestPlatformKitForInstanceAdmins(t *testing.T) {
	pw := newPlatformWorld(t)
	pw.setUp(t)
	out, err := pw.execAs(t, instanceAdmin, "platform.backup.kit", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	key, _ := out["key"].(string)
	kit, _ := out["kit"].(string)
	if len(key) != 64 || !strings.Contains(kit, "the-master-key-bytes") && !strings.Contains(kit, "dGhlLW1hc3Rlci1rZXktYnl0ZXM") {
		t.Fatalf("kit = %q key %q", kit, key)
	}
	var n int
	_ = pw.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id is null and summary like 'Showed the platform recovery kit%'`).Scan(&n)
	if n != 1 {
		t.Fatalf("activity = %d", n)
	}
}

func TestLocalResticRefusesBadChecksum(t *testing.T) {
	dir := t.TempDir()
	l := &backups.LocalRestic{Dir: dir, Arch: "amd64",
		Fetch: func(context.Context, string) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("not restic")), nil
		}}
	if _, err := l.Ensure(context.Background()); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("err = %v", err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "restic") {
			t.Fatalf("a refused download was kept: %s", e.Name())
		}
	}
	sum := sha256.Sum256([]byte("not restic"))
	l.Sums = map[string]string{"amd64": hex.EncodeToString(sum[:])}
	if _, err := l.Ensure(context.Background()); err == nil {
		t.Fatal("a download that is not bzip2 was taken")
	}
}

func TestLocalResticVersionMatchesHelper(t *testing.T) {
	if !strings.Contains(agent.ResticImage, ":"+backups.ResticVersion+"@") {
		t.Fatalf("the control server's restic %s is not the helpers' %s", backups.ResticVersion, agent.ResticImage)
	}
}

// A dump that fails part way never stays as the newest platform backup: if
// restic saved what it got, that point is forgotten.
func TestPlatformTruncatedDumpIsForgotten(t *testing.T) {
	pw := newPlatformWorld(t)
	pw.setUp(t)
	restic := pw.p.Restic
	pw.p.Restic = func(ctx context.Context, repo proto.Repo, password []byte, args []string, stdin io.Reader, stdout io.Writer) (string, error) {
		if args[0] == "backup" && stdin != nil {
			_, _ = io.Copy(io.Discard, stdin)
			_, _ = io.WriteString(stdout, `{"message_type":"summary","snapshot_id":"badd0123badd0123","data_added":5}`+"\n")
			return "", errors.New("pg_dump failed: connection lost")
		}
		return restic(ctx, repo, password, args, stdin, stdout)
	}
	if err := pw.p.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	forgot := false
	for _, c := range pw.calls {
		if c[0] == "forget" && strings.Contains(strings.Join(c, " "), "badd0123badd0123") {
			forgot = true
		}
	}
	if !forgot || len(pw.failed) != 1 {
		t.Fatalf("calls %v, failed %v", pw.calls, pw.failed)
	}
}

// Back up now, for an update (design 2026-11-20, section 7 step 3).
func TestBackUpNowIgnoresSchedule(t *testing.T) {
	pw := newPlatformWorld(t)
	ctx := context.Background()
	pw.setUp(t)
	if err := pw.p.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if err := pw.p.BackUp(ctx, "update"); err != nil {
		t.Fatal(err)
	}
	if n := pw.count("backup"); n != 4 {
		t.Fatalf("backups = %d, want 4 (the hourly one and the update one)", n)
	}
	var n int
	_ = pw.pool.QueryRow(ctx, `select count(*) from backup_runs where workspace_id is null and trigger = 'update' and status = 'succeeded'`).Scan(&n)
	if n != 2 {
		t.Fatalf("update runs = %d, want 2", n)
	}
}

func TestBackUpNowFailsOnEitherPart(t *testing.T) {
	pw := newPlatformWorld(t)
	pw.setUp(t)
	pw.failFiles = errors.New("Access Denied")
	err := pw.p.BackUp(context.Background(), "update")
	if err == nil || !strings.Contains(err.Error(), "files") {
		t.Fatalf("err = %v", err)
	}
	if len(pw.failed) != 1 {
		t.Fatalf("alerts = %v", pw.failed)
	}
}

func TestBackedUpWithin(t *testing.T) {
	pw := newPlatformWorld(t)
	ctx := context.Background()
	pw.setUp(t)
	start := pw.now
	if err := pw.p.BackUp(ctx, "update"); err != nil {
		t.Fatal(err)
	}
	pw.now = start.Add(10 * time.Minute)
	if ok, err := pw.p.BackedUpWithin(ctx, 15*time.Minute); err != nil || !ok {
		t.Fatalf("at 10 minutes = %v, %v", ok, err)
	}
	pw.now = start.Add(20 * time.Minute)
	if ok, _ := pw.p.BackedUpWithin(ctx, 15*time.Minute); ok {
		t.Fatal("a backup 20 minutes old counted")
	}
	pw.failFiles = errors.New("Access Denied")
	_ = pw.p.BackUp(ctx, "update")
	if ok, _ := pw.p.BackedUpWithin(ctx, 15*time.Minute); ok {
		t.Fatal("a backup with a failed part counted")
	}
}

func TestNoPlatformBackupSaysSo(t *testing.T) {
	pw := newPlatformWorld(t)
	if err := pw.p.BackUp(context.Background(), "update"); !errors.Is(err, backups.ErrNoPlatformBackup) {
		t.Fatalf("err = %v", err)
	}
	if ok, err := pw.p.BackedUpWithin(context.Background(), time.Hour); ok || err != nil {
		t.Fatalf("within = %v, %v", ok, err)
	}
}

// Stackstead's own backup storage gets the same expiry warning as a
// workspace's: the control server reads the bucket's rules itself (#777).
func TestPlatformStorageTestWarnsAboutBucketExpiry(t *testing.T) {
	pw := newPlatformWorld(t)
	pw.p.Expiry = func(context.Context, proto.Repo) *proto.ExpiryCheck {
		return &proto.ExpiryCheck{State: proto.ExpiryRules, Rules: []string{"tidy"}, Prefix: "stackstead/"}
	}
	out, err := pw.execAs(t, instanceAdmin, "platform.backup.storage.save", storageInput())
	if err != nil {
		t.Fatal(err)
	}
	res, err := pw.execAs(t, instanceAdmin, "platform.backup.storage.test", map[string]any{"id": out["id"]})
	if err != nil || res["ok"] != true || !strings.Contains(fmt.Sprint(res["warning"]), "tidy") {
		t.Fatalf("test = %v, %v", res, err)
	}
}

// Each platform backup carries the version that made it (#1307), so a
// rehearsal installs that version to open it.
func TestPlatformBackupTagsTheVersion(t *testing.T) {
	pw := newPlatformWorld(t)
	pw.p.Version = "1.7.0"
	pw.setUp(t)
	if err := pw.p.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, c := range pw.calls {
		if c[0] != "backup" {
			continue
		}
		n++
		if !strings.Contains(strings.Join(c, " "), "--tag version:1.7.0") {
			t.Fatalf("backup %v has no version tag", c)
		}
	}
	if n != 2 {
		t.Fatalf("backups = %d, want 2", n)
	}
}
