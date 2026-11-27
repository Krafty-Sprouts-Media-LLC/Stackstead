// Restore to a second or a named moment on the helper (Phase 9
// point-in-time, task 5): the copy's data is built in a one-off on the
// copy's new volumes only, never a live one, with WAL-G's settings only in
// its secret file; where to stop reaches the one-off as a setting, never
// typed words; a job without a base backup, a new volume or a valid place
// to stop is refused before anything runs.
package agent_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const restoreBase = "base_000000010000000000000003"

func restoreJob(p proto.PITRJob) proto.BackupJob {
	p.ServiceID, p.Prefix = "db1", pitrPrefix
	if p.Base == "" {
		p.Base = restoreBase
	}
	if p.Into == nil {
		p.Into = map[string]string{"ss-vol-db-data": "ss-vol-db-data-rabc123"}
	}
	return proto.BackupJob{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", User: "app", Name: "app"}, PITR: &p}
}

func TestRestoreToASecondOnTheCopysVolumes(t *testing.T) {
	h, _, _ := newBaseWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		if len(args) == 0 {
			return "pg noise\nstackstead-restored end=1 last=2026-11-26T14:29:58.123456Z\n", nil
		}
		return "", nil
	}
	at := time.Date(2026, 11, 26, 14, 30, 0, 250000000, time.UTC)
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: at}))
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	if res.Backup.Restored == nil || !res.Backup.Restored.ReachedEnd ||
		!res.Backup.Restored.LastChange.Equal(time.Date(2026, 11, 26, 14, 29, 58, 123456000, time.UTC)) {
		t.Fatalf("restored = %+v", res.Backup.Restored)
	}
	var o = h.f.calls[len(h.f.calls)-1].o
	if o.Image != "sha256:pg18" || o.Network != "" || len(o.Entrypoint) != 3 || o.Entrypoint[0] != "sh" {
		t.Fatalf("one-off = %+v", o)
	}
	// Only the copy's new volume, never the live one, and the binary
	// read-only.
	if len(o.Mounts) != 2 || o.Mounts[0].Volume != "ss-vol-db-data-rabc123" || o.Mounts[0].Target != "/var/lib/postgresql" ||
		o.Mounts[1].Target != "/stackstead/wal-g" || !o.Mounts[1].ReadOnly {
		t.Fatalf("mounts = %+v", o.Mounts)
	}
	if !slices.Contains(o.Env, "BASE="+restoreBase) || !slices.Contains(o.Env, "PGU=app") ||
		!slices.Contains(o.Env, "TARGET=recovery_target_time = '2026-11-26 14:30:00.250000+00'") {
		t.Fatalf("env = %v", o.Env)
	}
	var cfg map[string]string
	if err := json.Unmarshal(o.Files["/run/stackstead/walg.json"], &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["AWS_SECRET_ACCESS_KEY"] != "s3cr3t-key" || len(cfg["WALG_LIBSODIUM_KEY"]) != 64 || cfg["WALG_S3_PREFIX"] != "s3://b/"+pitrPrefix {
		t.Fatalf("config = %v", cfg)
	}
	everywhere := strings.Join(append(slices.Clone(o.Env), o.Entrypoint...), " ")
	if strings.Contains(everywhere, "s3cr3t-key") || strings.Contains(everywhere, cfg["WALG_LIBSODIUM_KEY"]) {
		t.Fatal("a secret reached the one-off's command or environment")
	}
	// Nothing of the recovery is left in the copy's data.
	script := o.Entrypoint[2]
	for _, want := range []string{"backup-fetch", "recovery.signal", "recovery_target_action = 'promote'", "archive_mode=off",
		"/# stackstead restore begin/,/# stackstead restore end/d", "rm -f /tmp/walg.json"} {
		if !strings.Contains(script, want) {
			t.Fatalf("script lacks %q", want)
		}
	}
}

func TestRestoreToAMoment(t *testing.T) {
	h, _, _ := newBaseWorld(t)
	h.f.answer = func(args []string, _ []byte) (string, error) {
		return "stackstead-restored end=0 last=", nil
	}
	point := "stackstead-0b6f3c1e-8a52-4f8e-9d55-2f1c3a4b5c6d"
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetName: point}))
	if !res.OK || res.Backup.Restored == nil || res.Backup.Restored.ReachedEnd || !res.Backup.Restored.LastChange.IsZero() {
		t.Fatalf("restore = %+v %+v", res, res.Backup)
	}
	o := h.f.calls[len(h.f.calls)-1].o
	if !slices.Contains(o.Env, "TARGET=recovery_target_name = '"+point+"'") {
		t.Fatalf("env = %v", o.Env)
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
		{"live volume", proto.PITRJob{TargetTime: at, Into: map[string]string{"ss-vol-db-data": "ss-vol-db-data"}}, "no new volume"},
		{"another volume", proto.PITRJob{TargetTime: at, Into: map[string]string{"ss-vol-db-data": "ss-vol-other-data-r1"}}, "no new volume"},
		{"none", proto.PITRJob{TargetTime: at, Into: map[string]string{}}, "no new volume"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, _, _ := newBaseWorld(t)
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

func TestRestoreSaysWhyItFailed(t *testing.T) {
	h, _, _ := newBaseWorld(t)
	h.f.answer = func([]string, []byte) (string, error) {
		return "", errors.New("exit status 3")
	}
	res := h.job(proto.JobPITRRestore, restoreJob(proto.PITRJob{TargetTime: time.Now()}))
	if res.OK || !strings.Contains(res.Message, "could not be built") {
		t.Fatalf("res = %+v", res)
	}
}
