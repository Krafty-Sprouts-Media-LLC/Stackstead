// Restore to a second or a named moment on the helper (Phase 9
// point-in-time, task 5): the copy's data is built in two one-offs on the
// copy's new volumes only, never a live one. The first runs WAL-G alone,
// with its settings only in its secret file, and fetches the base backup
// and a fixed list of change files. The second runs PostgreSQL with no
// network and no secret at all, and copies only from what was fetched.
// Where to stop reaches it as a setting, never typed words; a named moment
// never falls back to somewhere else; a copy holding a change after the
// second is refused; the disk must hold the copy and keep a tenth spare;
// and a restore waits for a slot of its own, never the backups' one.
package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const restoreBase = "base_000000010000000000000003"

func restoreJob(p proto.PITRJob) proto.BackupJob {
	p.ServiceID, p.Prefix = "db1", pitrPrefix
	if p.Base == "" {
		p.Base = restoreBase
	}
	if p.LastFile == "" {
		p.LastFile = "000000010000000000000005"
	}
	if p.Into == nil {
		p.Into = map[string]string{"ss-vol-db-data": "ss-vol-db-data-rabc123"}
	}
	return proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", User: "app", Name: "app"}, PITR: &p}
}

// newRestoreWorld is the base-backup world with the base backup listed
// (8 GB once fetched), a disk with room, and the two one-offs answering
// in turn: fetched, then restored with the line given.
func newRestoreWorld(t *testing.T, restored string) *helperWorld {
	t.Helper()
	h, _, w := newBaseWorld(t)
	w.list = `[{"backup_name":"` + restoreBase + `","finish_time":"2026-11-26T01:30:00Z","compressed_size":2000000000,"uncompressed_size":8000000000}]`
	h.r.RestoreDisk = func(context.Context, string) (uint64, uint64, error) { return 500e9, 1000e9, nil }
	n := 0
	h.f.answer = func([]string, []byte) (string, error) {
		n++
		if n == 1 {
			return "stackstead-fetched\n", nil
		}
		return restored, nil
	}
	return h
}

func TestRestoreToASecondOnTheCopysVolumes(t *testing.T) {
	h := newRestoreWorld(t, "pg noise\nstackstead-restored end=1 last=2026-11-26T14:29:58.123456Z\n")
	at := time.Date(2026, 11, 26, 14, 30, 0, 250000000, time.UTC)
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: at}))
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	if res.Backup.Restored == nil || !res.Backup.Restored.ReachedEnd ||
		!res.Backup.Restored.LastChange.Equal(time.Date(2026, 11, 26, 14, 29, 58, 123456000, time.UTC)) {
		t.Fatalf("restored = %+v", res.Backup.Restored)
	}
	if len(h.f.calls) != 2 {
		t.Fatalf("one-offs = %d", len(h.f.calls))
	}
	fetch, replay := h.f.calls[0].o, h.f.calls[1].o

	// Fetching: WAL-G alone, its settings and the fixed list of files in
	// secret files; the copy's new volume, never the live one.
	if fetch.Image != "sha256:pg18" || fetch.Network != "" || len(fetch.Entrypoint) != 3 || fetch.Entrypoint[0] != "sh" {
		t.Fatalf("fetch = %+v", fetch)
	}
	if len(fetch.Mounts) != 3 || fetch.Mounts[0].Volume != "ss-vol-db-data-rabc123" || fetch.Mounts[0].Target != "/var/lib/postgresql" ||
		fetch.Mounts[1].Volume != "ss-vol-db-data-rabc123-wal" || fetch.Mounts[1].Target != "/stackstead/walfetch" ||
		fetch.Mounts[2].Target != "/stackstead/wal-g" || !fetch.Mounts[2].ReadOnly {
		t.Fatalf("fetch mounts = %+v", fetch.Mounts)
	}
	if !slices.Contains(fetch.Env, "BASE="+restoreBase) || !slices.Contains(fetch.Env, "TL=00000001") {
		t.Fatalf("fetch env = %v", fetch.Env)
	}
	if !slices.Contains(fetch.Env, "SSL_CERT_FILE=/run/stackstead/ca.pem") || string(fetch.Files["/run/stackstead/ca.pem"]) != "authorities" {
		t.Fatalf("the fetch does not trust the storage: env %v", fetch.Env)
	}
	if got := string(fetch.Files["/run/stackstead/wal-files"]); got != "000000010000000000000003\n000000010000000000000004\n000000010000000000000005\n" {
		t.Fatalf("files = %q", got)
	}
	var cfg map[string]string
	if err := json.Unmarshal(fetch.Files["/run/stackstead/walg.json"], &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["AWS_SECRET_ACCESS_KEY"] != "s3cr3t-key" || len(cfg["WALG_LIBSODIUM_KEY"]) != 64 || cfg["WALG_S3_PREFIX"] != "s3://b/"+pitrPrefix {
		t.Fatalf("config = %v", cfg)
	}
	if strings.Contains(fetch.Entrypoint[2], "postgres -D") || strings.Contains(fetch.Entrypoint[2], "pg_ctl") {
		t.Fatal("PostgreSQL runs where the secret is")
	}

	// Replaying: PostgreSQL with no network, no secret file, no WAL-G;
	// the fetched files read-only.
	if replay.Network != "none" || len(replay.Files) != 0 {
		t.Fatalf("replay = %+v", replay)
	}
	if len(replay.Mounts) != 2 || replay.Mounts[0].Volume != "ss-vol-db-data-rabc123" ||
		replay.Mounts[1].Volume != "ss-vol-db-data-rabc123-wal" || !replay.Mounts[1].ReadOnly {
		t.Fatalf("replay mounts = %+v", replay.Mounts)
	}
	for _, want := range []string{"PGU=app", "TARGET=recovery_target_time = '2026-11-26 14:30:00.250000+00'", "KIND=time",
		"LAST=000000010000000000000005", "NEXT=000000010000000000000006"} {
		if !slices.Contains(replay.Env, want) {
			t.Fatalf("replay env = %v, lacks %s", replay.Env, want)
		}
	}
	script := replay.Entrypoint[2]
	everywhere := strings.Join(append(slices.Clone(replay.Env), replay.Entrypoint...), " ") + strings.Join(append(slices.Clone(fetch.Env), fetch.Entrypoint...), " ")
	for _, secret := range []string{"s3cr3t-key", cfg["WALG_LIBSODIUM_KEY"]} {
		if strings.Contains(everywhere, secret) {
			t.Fatal("a secret reached a one-off's command or environment")
		}
	}
	for _, never := range []string{"wal-g", "walg.json"} {
		if strings.Contains(script, never) {
			t.Fatalf("the replay script mentions %s", never)
		}
	}
	// Nothing of the recovery is left in the copy's data; the end is
	// accepted only when the last fixed file was replayed and the next
	// was not there.
	for _, want := range []string{"recovery.signal", "recovery_target_action = 'promote'", "archive_mode=off",
		"/# stackstead restore begin/,/# stackstead restore end/d", `grep -qx "got $LAST"`, `grep -qx "miss $NEXT"`} {
		if !strings.Contains(script, want) {
			t.Fatalf("script lacks %q", want)
		}
	}
}

func TestRestoreToAMomentNeverFallsBack(t *testing.T) {
	h := newRestoreWorld(t, "stackstead-restored end=0 last=")
	point := "stackstead-0b6f3c1e-8a52-4f8e-9d55-2f1c3a4b5c6d"
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetName: point}))
	if !res.OK || res.Backup.Restored == nil || res.Backup.Restored.ReachedEnd || !res.Backup.Restored.LastChange.IsZero() {
		t.Fatalf("restore = %+v %+v", res, res.Backup)
	}
	o := h.f.calls[len(h.f.calls)-1].o
	if !slices.Contains(o.Env, "TARGET=recovery_target_name = '"+point+"'") || !slices.Contains(o.Env, "KIND=name") {
		t.Fatalf("env = %v", o.Env)
	}
	// A moment not found fails; only a time target may go to the end.
	script := o.Entrypoint[2]
	name := strings.Index(script, `if [ "$KIND" = name ]`)
	fallback := strings.Index(script, `sed -i -e '/^recovery_target_time/d'`)
	if name < 0 || fallback < 0 || name > fallback || strings.Contains(script, "/^recovery_target_name/d") {
		t.Fatal("a moment could fall back to the end")
	}
}

func TestRestoreHoldingALaterChangeIsRefused(t *testing.T) {
	h := newRestoreWorld(t, "stackstead-restored end=1 last=2026-11-26T14:30:01Z")
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: time.Date(2026, 11, 26, 14, 30, 0, 0, time.UTC)}))
	if res.OK || !strings.Contains(res.Message, "after the second asked for") {
		t.Fatalf("res = %+v", res)
	}
}

func TestRestoreRefusedBeforeAnythingRuns(t *testing.T) {
	at := time.Date(2026, 11, 26, 14, 30, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		p    proto.PITRJob
		want string
	}{
		{"no place", proto.PITRJob{}, "did not say where to stop"},
		{"both", proto.PITRJob{TargetTime: at, TargetName: "stackstead-0b6f3c1e-8a52-4f8e-9d55-2f1c3a4b5c6d"}, "both a moment and a second"},
		{"typed words", proto.PITRJob{TargetName: "x'; drop table orders; --"}, "not a moment Stackstead named"},
		{"bad base", proto.PITRJob{TargetTime: at, Base: "base_1; rm -rf /"}, "did not name a base backup"},
		{"bad last file", proto.PITRJob{TargetTime: at, LastFile: "../../etc/passwd"}, "which change file is the last"},
		{"last before the base", proto.PITRJob{TargetTime: at, LastFile: "000000010000000000000002"}, "othing was sent after the base backup began"},
		{"another timeline", proto.PITRJob{TargetTime: at, LastFile: "000000020000000000000009"}, "different timelines"},
		{"live volume", proto.PITRJob{TargetTime: at, Into: map[string]string{"ss-vol-db-data": "ss-vol-db-data"}}, "no new volume"},
		{"another volume", proto.PITRJob{TargetTime: at, Into: map[string]string{"ss-vol-db-data": "ss-vol-other-data-r1"}}, "no new volume"},
		{"none", proto.PITRJob{TargetTime: at, Into: map[string]string{}}, "no new volume"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := newRestoreWorld(t, "")
			res := h.job(proto.JobPITRRestore, restoreJob(c.p))
			if res.OK || !strings.Contains(res.Message, c.want) {
				t.Fatalf("res = %+v", res)
			}
			if len(h.f.calls) != 0 {
				t.Fatalf("ran %d one-offs", len(h.f.calls))
			}
		})
	}
}

// The files run across a log number: …00FF is followed by …0100.
func TestRestoreFetchesAcrossALogNumber(t *testing.T) {
	h := newRestoreWorld(t, "stackstead-restored end=0 last=2026-11-26T14:29:00Z")
	h.r.WALGRun = (&walgCalls{list: `[{"backup_name":"base_0000000100000000000000FE","finish_time":"2026-11-26T01:30:00Z","compressed_size":1,"uncompressed_size":1}]`}).run
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: time.Date(2026, 11, 26, 14, 30, 0, 0, time.UTC),
		Base: "base_0000000100000000000000FE", LastFile: "000000010000000100000001"}))
	if !res.OK {
		t.Fatal(res.Message)
	}
	want := "0000000100000000000000FE\n0000000100000000000000FF\n000000010000000100000000\n000000010000000100000001\n"
	if got := string(h.f.calls[0].o.Files["/run/stackstead/wal-files"]); got != want {
		t.Fatalf("files = %q", got)
	}
	if !slices.Contains(h.f.calls[1].o.Env, "NEXT=000000010000000100000002") {
		t.Fatalf("env = %v", h.f.calls[1].o.Env)
	}
}

// The disk must hold the copy (8 GB), its changes (64 files, 1 GB) and a
// tenth of the disk spare; the numbers are said.
func TestRestoreNeedsRoomOnTheDisk(t *testing.T) {
	h := newRestoreWorld(t, "")
	var asked string
	h.r.RestoreDisk = func(_ context.Context, vol string) (uint64, uint64, error) {
		asked = vol
		return 15 << 30, 100 << 30, nil
	}
	h.r.WALGRun = (&walgCalls{list: `[{"backup_name":"` + restoreBase + `","finish_time":"2026-11-26T01:30:00Z","compressed_size":1,"uncompressed_size":8589934592}]`}).run
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: time.Now(), LastFile: "000000010000000000000042"}))
	if res.OK || !strings.Contains(res.Message, "The server has 15 GB free, and the copy needs about 19 GB (8 GB of data, 1 GB of changes to replay, and 10 GB kept free so live keeps running)") {
		t.Fatalf("res = %+v", res)
	}
	if asked != "ss-vol-db-data" || len(h.f.calls) != 0 {
		t.Fatalf("asked %q, ran %d one-offs", asked, len(h.f.calls))
	}
}

func TestRestoreSaysWhyItFailed(t *testing.T) {
	h := newRestoreWorld(t, "")
	h.f.answer = func([]string, []byte) (string, error) {
		return "", &docker.ExitError{Code: 8, Stderr: "Could not fetch the change file 000000010000000000000004: object not found"}
	}
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: time.Now()}))
	if res.OK || !strings.Contains(res.Message, "could not be built") || len(h.f.calls) != 1 {
		t.Fatalf("res = %+v, one-offs %d", res, len(h.f.calls))
	}
	h.f.answer = func([]string, []byte) (string, error) { return "", errors.New("exit status 3") }
	if res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: time.Now()})); res.OK {
		t.Fatal("a failed one-off was taken")
	}
}

// A restore replaying for hours holds its own slot: a removal of old
// changes runs beside it.
func TestRestoreDoesNotHoldTheBackupSlot(t *testing.T) {
	h := newRestoreWorld(t, "stackstead-restored end=0 last=")
	h.f.gate = make(chan struct{})
	done := make(chan proto.JobResult, 1)
	go func() { done <- h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: time.Now()})) }()
	drop := make(chan proto.JobResult, 1)
	go func() {
		drop <- h.job(proto.JobPITRDrop, proto.BackupJob{PITR: &proto.PITRJob{ServiceID: "db1", Prefix: pitrPrefix}})
	}()
	select {
	case res := <-drop:
		if !res.OK {
			t.Fatalf("drop = %+v", res)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the removal waited behind the restore")
	}
	close(h.f.gate)
	if res := <-done; !res.OK {
		t.Fatalf("restore = %+v", res)
	}
}

// A restore across a key change (#251): one place for each backup key
// generation, each fetched with its own key from its own secret file, and
// a file is taken from the first place that holds it.
func TestRestoreFetchesEachKeyGenerationWithItsOwnKey(t *testing.T) {
	h := newRestoreWorld(t, "stackstead-restored end=1 last=2026-11-26T14:29:58Z\n")
	priv, err := agent.LoadOrCreateBackupKey(h.dir)
	if err != nil {
		t.Fatal(err)
	}
	newer, _ := keywrap.Wrap(priv.PublicKey(), bytes.Repeat([]byte{0x43}, 32))
	later := pitrPrefix + "/g2"
	j := restoreJob(proto.PITRJob{TargetTime: time.Date(2026, 11, 26, 14, 30, 0, 0, time.UTC),
		Parts: []proto.PITRPart{{Prefix: pitrPrefix, Wrapped: h.wrapped}, {Prefix: later, Wrapped: newer}}})
	res := h.job(proto.JobPITRRestore, j)
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	fetch := h.f.calls[0].o
	if !slices.Contains(fetch.Env, "N=2") {
		t.Fatalf("fetch env = %v", fetch.Env)
	}
	var first, second map[string]string
	if err := json.Unmarshal(fetch.Files["/run/stackstead/walg.json"], &first); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(fetch.Files["/run/stackstead/walg-1.json"], &second); err != nil {
		t.Fatal(err)
	}
	if first["WALG_S3_PREFIX"] != "s3://b/"+pitrPrefix || second["WALG_S3_PREFIX"] != "s3://b/"+later {
		t.Fatalf("places = %q, %q", first["WALG_S3_PREFIX"], second["WALG_S3_PREFIX"])
	}
	if first["WALG_LIBSODIUM_KEY"] == second["WALG_LIBSODIUM_KEY"] || len(second["WALG_LIBSODIUM_KEY"]) != 64 {
		t.Fatal("the two places were not given their own generation's key")
	}
	everywhere := strings.Join(append(slices.Clone(fetch.Env), fetch.Entrypoint...), " ")
	for _, k := range []string{first["WALG_LIBSODIUM_KEY"], second["WALG_LIBSODIUM_KEY"]} {
		if strings.Contains(everywhere, k) {
			t.Fatal("a key reached the one-off's command or environment")
		}
	}
	if !strings.Contains(fetch.Entrypoint[2], `walg-$1.json`) {
		t.Fatal("the fetch script does not read each place's settings")
	}
}

// A place that is not this database's is refused before anything runs.
func TestRestoreRefusesAPartOfAnotherDatabase(t *testing.T) {
	h := newRestoreWorld(t, "")
	j := restoreJob(proto.PITRJob{TargetTime: time.Now(),
		Parts: []proto.PITRPart{{Prefix: pitrPrefix, Wrapped: h.wrapped}, {Prefix: "stackstead/wal/db2/0a1b/g2", Wrapped: h.wrapped}}})
	if res := h.job(proto.JobPITRRestore, j); res.OK || len(h.f.calls) != 0 {
		t.Fatalf("restore = %+v, one-offs = %d", res, len(h.f.calls))
	}
}
