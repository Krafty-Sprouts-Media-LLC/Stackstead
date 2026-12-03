// Tests for rebuilding a control server from its own backup (#782): the
// kit read back as written, the database and data folder chosen from the
// same backup, and the refusals that keep a restore from ever landing on an
// installation in use or with the wrong master key. No database or restic
// is needed: both are stood in for.
package backups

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

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var testMaster = bytes.Repeat([]byte{7}, 32)

// testKey is made, not written out, so no secret scanner reads it as a real key.
var testKey = strings.Repeat("ab", 32)

const testRepo = "s3:https://storage.example.com/bucket/stackstead/platform"

func TestParseKitReadsWhatPlatformKitWrites(t *testing.T) {
	k, err := ParseKit(platformKit(testKey, base64.StdEncoding.EncodeToString(testMaster), testRepo))
	if err != nil {
		t.Fatal(err)
	}
	if k.Key != testKey || !bytes.Equal(k.Master, testMaster) || k.Repo != testRepo {
		t.Fatalf("kit = %+v", k)
	}
	// Windows line ends, as a kit saved on a PC may have.
	text := strings.ReplaceAll(platformKit(testKey, base64.StdEncoding.EncodeToString(testMaster), testRepo), "\n", "\r\n")
	if _, err := ParseKit(text); err != nil {
		t.Fatalf("a kit with Windows line ends: %v", err)
	}
}

func TestParseKitRefusesAnIncompleteKit(t *testing.T) {
	cases := map[string]string{
		"no storage yet": platformKit(testKey, base64.StdEncoding.EncodeToString(testMaster), "s3:https://YOUR-STORAGE/YOUR-BUCKET/stackstead/platform"),
		"short master":   platformKit(testKey, base64.StdEncoding.EncodeToString([]byte("short")), testRepo),
		"no key":         platformKit("", base64.StdEncoding.EncodeToString(testMaster), testRepo),
		"not a kit":      "hello",
	}
	for name, text := range cases {
		if _, err := ParseKit(text); err == nil {
			t.Errorf("%s: read as a kit", name)
		}
	}
}

func snap(id, part string, at time.Time) platformSnapshot {
	return platformSnapshot{ID: id, Time: at, Tags: []string{"platform", "part:" + part}, Paths: []string{"/var/lib/stackstead"}}
}

func TestChoosePairTakesTheNewestFromOneBackup(t *testing.T) {
	t0 := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	snaps := []platformSnapshot{
		snap("db1", "database", t0), snap("f1", "files", t0.Add(time.Minute)),
		snap("db2", "database", t0.Add(time.Hour)), snap("f2", "files", t0.Add(time.Hour+2*time.Minute)),
	}
	db, f, err := choosePair(snaps, time.Time{})
	if err != nil || db.ID != "db2" || f.ID != "f2" {
		t.Fatalf("newest = %s %s %v", db.ID, f.ID, err)
	}
	db, f, err = choosePair(snaps, t0.Add(30*time.Minute))
	if err != nil || db.ID != "db1" || f.ID != "f1" {
		t.Fatalf("at 10:30 = %s %s %v", db.ID, f.ID, err)
	}
}

func TestChoosePairNeverMixesBackups(t *testing.T) {
	t0 := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	// The newest database has no data folder near it (that backup failed half way).
	snaps := []platformSnapshot{snap("db1", "database", t0), snap("f1", "files", t0.Add(time.Minute)), snap("db2", "database", t0.Add(5*time.Hour))}
	if _, _, err := choosePair(snaps, time.Time{}); err == nil || !strings.Contains(err.Error(), "--at") {
		t.Fatalf("a newest database without its data folder = %v; want a refusal naming --at", err)
	}
	if db, f, err := choosePair(snaps, t0.Add(time.Hour)); err != nil || db.ID != "db1" || f.ID != "f1" {
		t.Fatalf("with --at = %s %s %v", db.ID, f.ID, err)
	}
	if _, _, err := choosePair(nil, time.Time{}); err == nil {
		t.Fatal("restored from nothing")
	}
}

// fakeRestic answers the restore's restic calls; restore writes the master
// key it is given into the data folder, as the real data folder holds one.
type fakeRestic struct {
	dataDir string
	master  []byte // the master key the backed-up data folder holds; nil for none
	dump    string
	version string // the version tag the backups carry; empty for none
	calls   []string
}

func (f *fakeRestic) run(_ context.Context, repo proto.Repo, _ []byte, args []string, _ io.Reader, out io.Writer) (string, error) {
	f.calls = append(f.calls, strings.Join(args, " "))
	if repo.URL != testRepo || repo.AccessKeyID != "id" {
		return "", errors.New("wrong repo")
	}
	switch args[0] {
	case "snapshots":
		t0 := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
		db, files := snap("db1", "database", t0), snap("f1", "files", t0.Add(time.Minute))
		if f.version != "" {
			db.Tags = append(db.Tags, "version:"+f.version)
			files.Tags = append(files.Tags, "version:"+f.version)
		}
		return "", json.NewEncoder(out).Encode([]platformSnapshot{db, files})
	case "restore":
		if f.master != nil {
			return "", os.WriteFile(filepath.Join(f.dataDir, "master.key"), f.master, 0o600)
		}
		return "", nil
	case "dump":
		_, err := io.WriteString(out, f.dump)
		return "", err
	}
	return "", errors.New("unexpected " + args[0])
}

func restoreFor(t *testing.T, f *fakeRestic, empty bool) (PlatformRestore, *bytes.Buffer) {
	t.Helper()
	loaded := &bytes.Buffer{}
	return PlatformRestore{
		Restic:        f.run,
		DatabaseEmpty: func(context.Context) (bool, error) { return empty, nil },
		LoadDump: func(_ context.Context, r io.Reader) error {
			_, err := io.Copy(loaded, r)
			return err
		},
		DataDir: f.dataDir,
	}, loaded
}

func testKit() Kit { return Kit{Key: testKey, Master: testMaster, Repo: testRepo} }

func TestPlatformRestorePutsBothBack(t *testing.T) {
	f := &fakeRestic{dataDir: t.TempDir(), master: testMaster, dump: "PGDMP the database"}
	p, loaded := restoreFor(t, f, true)
	got, err := p.Run(context.Background(), testKit(), proto.Repo{AccessKeyID: "id", SecretKey: "s"}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if loaded.String() != "PGDMP the database" || got.At.IsZero() {
		t.Fatalf("loaded %q, at %v", loaded.String(), got.At)
	}
	if !strings.Contains(strings.Join(f.calls, "|"), "restore f1:/var/lib/stackstead --target "+f.dataDir) {
		t.Fatalf("calls = %v", f.calls)
	}
}

func TestPlatformRestoreRefusesAnInstallationInUse(t *testing.T) {
	f := &fakeRestic{dataDir: t.TempDir(), master: testMaster}
	if err := os.WriteFile(filepath.Join(f.dataDir, "master.key"), bytes.Repeat([]byte{1}, 32), 0o600); err != nil {
		t.Fatal(err)
	}
	p, _ := restoreFor(t, f, true)
	if _, err := p.Run(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{}); err == nil || !strings.Contains(err.Error(), "already has a master key") {
		t.Fatalf("restore over a data folder with a master key = %v", err)
	}
	if len(f.calls) != 0 {
		t.Fatalf("restic ran: %v", f.calls)
	}
}

func TestPlatformRestoreRefusesADatabaseWithTables(t *testing.T) {
	f := &fakeRestic{dataDir: t.TempDir(), master: testMaster}
	p, _ := restoreFor(t, f, false)
	if _, err := p.Run(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{}); err == nil || !strings.Contains(err.Error(), "empty database") {
		t.Fatalf("restore into a database with tables = %v", err)
	}
}

func TestPlatformRestoreStopsOnAnotherMasterKey(t *testing.T) {
	f := &fakeRestic{dataDir: t.TempDir(), master: bytes.Repeat([]byte{9}, 32), dump: "PGDMP"}
	p, loaded := restoreFor(t, f, true)
	if _, err := p.Run(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{}); err == nil || !strings.Contains(err.Error(), "not the kit's") {
		t.Fatalf("restore with a different master key = %v", err)
	}
	if loaded.Len() != 0 {
		t.Fatal("the database was loaded though the master key did not match")
	}
}

func TestPlatformRestoreWritesTheKitsMasterWhenTheBackupHasNone(t *testing.T) {
	f := &fakeRestic{dataDir: t.TempDir(), dump: "PGDMP"}
	p, _ := restoreFor(t, f, true)
	if _, err := p.Run(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(f.dataDir, "master.key"))
	if err != nil || !bytes.Equal(got, testMaster) {
		t.Fatalf("master.key = %x %v", got, err)
	}
}

// A rehearsal (#1307) reads the live backup bucket: every restic call it
// makes carries --no-lock, so restic writes no lock file there.
func TestPlatformRestoreWithNoLockLocksNothing(t *testing.T) {
	f := &fakeRestic{dataDir: t.TempDir(), master: testMaster, dump: "PGDMP"}
	p, _ := restoreFor(t, f, true)
	p.NoLock = true
	if _, err := p.Run(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if len(f.calls) != 3 {
		t.Fatalf("calls = %v", f.calls)
	}
	for _, c := range f.calls {
		if !strings.Contains(c, "--no-lock") {
			t.Fatalf("%q runs without --no-lock", c)
		}
	}
	// The real rebuild keeps restic's usual locking.
	f2 := &fakeRestic{dataDir: t.TempDir(), master: testMaster, dump: "PGDMP"}
	p2, _ := restoreFor(t, f2, true)
	if _, err := p2.Run(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.Join(f2.calls, "|"), "--no-lock") {
		t.Fatalf("the rebuild ran with --no-lock: %v", f2.calls)
	}
}

// The rehearsal installs the version that made the backup: Newest says which
// backup a restore would use and its version tag, without a lock, and Run
// reports the same.
func TestPlatformRestoreNewestReadsTheVersion(t *testing.T) {
	f := &fakeRestic{dataDir: t.TempDir(), master: testMaster, dump: "PGDMP", version: "1.7.0"}
	p, _ := restoreFor(t, f, true)
	p.NoLock = true
	b, err := p.Newest(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{})
	if err != nil {
		t.Fatal(err)
	}
	if b.Version != "1.7.0" || b.Database != "db1" || b.Files != "f1" || b.At.IsZero() {
		t.Fatalf("newest = %+v", b)
	}
	if len(f.calls) != 1 || !strings.Contains(f.calls[0], "--no-lock") {
		t.Fatalf("calls = %v", f.calls)
	}
	got, err := p.Run(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{})
	if err != nil || got.Version != "1.7.0" {
		t.Fatalf("restored = %+v, %v", got, err)
	}
	// An older backup has no version tag.
	f.version = ""
	if b, err := p.Newest(context.Background(), testKit(), proto.Repo{AccessKeyID: "id"}, time.Time{}); err != nil || b.Version != "" {
		t.Fatalf("untagged = %+v, %v", b, err)
	}
}
