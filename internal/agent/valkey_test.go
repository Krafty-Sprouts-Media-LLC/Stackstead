// Valkey on the helper (#864): it is backed up, counted, restored and read
// like Redis, through its own client (valkey-cli in its image).
package agent_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestValkeyBackupDumpsAndCountsKeys(t *testing.T) {
	h := newHelperWorld(t)
	h.d.execOut = func(cmd []string) (string, bool) {
		if strings.Contains(strings.Join(cmd, " "), "INFO keyspace") {
			return "# Keyspace\r\ndb0:keys=5,expires=0,avg_ttl=0\r\n", true
		}
		return "", false
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"database"}, Database: &proto.DBRef{ServiceID: "db1", Engine: "valkey"},
		Tags: []string{"service:db1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	got := strings.Join(h.d.findExec("--rdb"), " ")
	if !strings.Contains(got, "valkey-cli") || !strings.Contains(got, "--rdb -") || !strings.Contains(got, "REDISCLI_AUTH") {
		t.Fatalf("valkey dump command = %q", got)
	}
	if !strings.Contains(strings.Join(h.f.find("backup")[0].o.Cmd, " "), "--stdin-filename database.rdb") {
		t.Fatal("valkey dump is not named database.rdb")
	}
	if res.Backup.Saved == nil || res.Backup.Saved.Keys != 5 {
		t.Fatalf("Saved = %+v; want Keys 5", res.Backup.Saved)
	}
}

func TestRestoreValkeyWritesRDBBeforeStart(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234",
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db1", Engine: "valkey"}, Volumes: map[string]string{"data": "ss-vol-e-data-rqwert"}}})
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	c := h.f.calls[len(h.f.calls)-1]
	if !strings.Contains(strings.Join(c.o.Cmd, " "), "dump --retry-lock 30m abcd1234 database.rdb > /out/dump.rdb") {
		t.Fatalf("valkey restore = %v", c.o.Cmd)
	}
}

func TestDatabaseStatsReadsValkey(t *testing.T) {
	d := &dbDocker{fakeDocker: newFakeDocker()}
	r, err := agent.NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	des := proto.Desired{Revision: 1, Networks: []proto.Network{{Name: "ss-env"}}, Services: []proto.DesiredService{
		{ID: "vk1", Name: "cache", Image: "valkey/valkey:9", Network: "ss-env", Replicas: 1,
			Command: []string{"valkey-server", "/usr/local/etc/redis/stackstead.conf"}},
	}}
	if err := r.Apply(context.Background(), des); err != nil {
		t.Fatal(err)
	}
	d.execOut = func(cmd []string) (string, bool) {
		if j := strings.Join(cmd, " "); strings.Contains(j, "valkey-cli") && strings.Contains(j, " INFO") {
			return strings.Replace(redisInfo, "%d", "3", 1), true
		}
		return "", false
	}
	got := byService(r.DatabaseStats(context.Background()))
	if got["vk1"]["keys"] != 42 {
		t.Fatalf("valkey = %v", got["vk1"])
	}
}
