package agent_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1428: a MySQL or MariaDB app part is dumped in its own container before
// its files are copied; the password stays inside the container.
func TestBackupVolumesDumpsMySQLFirst(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execOut = func([]string) (string, bool) { return "", true }
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	if res.Backup.Dumped != proto.DumpedDump {
		t.Fatalf("dumped = %q, want %q", res.Backup.Dumped, proto.DumpedDump)
	}
	cmd := h.d.findExec("mariadb-dump")
	if cmd == nil {
		t.Fatal("nothing was dumped")
	}
	if cmd[0] != "sh" || cmd[len(cmd)-1] != "/var/lib/mysql" {
		t.Fatalf("dump command = %q", cmd)
	}
	script := cmd[2]
	for _, want := range []string{"--single-transaction", "--routines", "--events", "--triggers", "Dump completed", proto.DumpFile, `MARIADB_ROOT_PASSWORD`, `MYSQL_ROOT_PASSWORD`, "MYSQL_PWD"} {
		if !strings.Contains(script, want) {
			t.Fatalf("the dump script lacks %q", want)
		}
	}
	// The password is read from the container's own environment: no value
	// is ever on the command line, and none is in the job.
	if strings.Contains(script, "--password") || strings.Contains(script, " -p") {
		t.Fatal("the dump script passes a password as an argument")
	}
	// The dump comes before the copy.
	if len(h.f.find("backup")) != 1 {
		t.Fatalf("%d copies, want 1", len(h.f.find("backup")))
	}
}

// A dump that fails makes no restore point: a copy that may not restore
// is never recorded as good.
func TestBackupVolumesDumpFailureFailsTheBackup(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execErr = func(cmd []string) error {
		if strings.Contains(strings.Join(cmd, " "), "mariadb-dump") {
			return errors.New("mariadb-dump: Got error: 1045: Access denied for user 'root'@'localhost'")
		}
		return nil
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if res.OK {
		t.Fatal("the backup passed although the dump failed")
	}
	if !strings.Contains(res.Message, "could not be dumped") || !strings.Contains(res.Message, "Access denied") {
		t.Fatalf("message = %q", res.Message)
	}
	if len(h.f.find("backup")) != 0 {
		t.Fatal("the files were copied although the dump failed")
	}
	if len(res.Backup.SnapshotIDs) != 0 {
		t.Fatalf("a restore point was recorded: %v", res.Backup.SnapshotIDs)
	}
}

// A stopped part's files are whole: copied without a dump, and said so.
func TestBackupVolumesOfAStoppedMySQLNeedNoDump(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if !res.OK || res.Backup.Dumped != proto.DumpedStopped {
		t.Fatalf("ok %v, dumped %q: %s", res.OK, res.Backup.Dumped, res.Message)
	}
	if h.d.findExec("mariadb-dump") != nil {
		t.Fatal("a stopped part was dumped")
	}
}

// A data folder that is not a plain path never reaches a shell.
func TestBackupVolumesDumpRefusesAnOddPath(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	for _, p := range []string{"var/lib/mysql", "/var/lib/../etc", "/var/lib/mysql\nrm"} {
		res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
			Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: p}})
		if res.OK {
			t.Fatalf("path %q was taken", p)
		}
	}
	if h.d.findExec("mariadb-dump") != nil {
		t.Fatal("an odd path reached the container")
	}
}

func TestSQLImage(t *testing.T) {
	for image, want := range map[string]bool{
		"mariadb": true, "mariadb:11.4": true, "docker.io/library/mysql:8.4": true, "mysql@sha256:abc": true,
		"bitnami/mariadb:11": true, "mysql/mysql-server:8.0": true, "percona:8": true,
		"postgres:18": false, "ghcr.io/acme/mariadb-backup:1": false, "wordpress:6": false, "": false,
	} {
		if got := proto.SQLImage(image); got != want {
			t.Errorf("SQLImage(%q) = %v, want %v", image, got, want)
		}
	}
}

// #1441: the script reads a password kept in a file, checks room first,
// and says plainly when its user has no database to dump.
func TestSQLDumpScriptFollowUps(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execOut = func([]string) (string, bool) { return "", true }
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	script := h.d.findExec("mariadb-dump")[2]
	for _, want := range []string{"_FILE", "not enough free disk", "names no database", "df -Pk"} {
		if !strings.Contains(script, want) {
			t.Fatalf("the dump script lacks %q", want)
		}
	}
}

// A password changed since the part first started is the usual reason a
// dump is refused: the message says what to do.
func TestBackupVolumesDumpAccessDeniedSaysWhatToDo(t *testing.T) {
	h := newHelperWorld(t)
	h.d.containers["ss-wp-db-1"] = &proto.ContainerState{Name: "ss-wp-db-1", ServiceID: "svc1", State: "running"}
	h.d.execErr = func(cmd []string) error {
		if strings.Contains(strings.Join(cmd, " "), "mariadb-dump") {
			return errors.New("mariadb-dump: Got error: 1045: Access denied for user 'root'@'localhost' (using password: YES)")
		}
		return nil
	}
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"volumes"}, Volumes: []string{"ss-vol-a-data"},
		Tags: []string{"service:svc1", "run:r1"}, Dump: &proto.VolumeDump{Engine: "mysql", Path: "/var/lib/mysql"}})
	if res.OK || !strings.Contains(res.Message, "changed after the part first started") {
		t.Fatalf("ok %v: %q", res.OK, res.Message)
	}
}
