// Tests that the helper runs a database's dump, restore and snapshot as the
// database's own user and database, not always app (an imported database
// keeps the names it had in Dokploy).
package agent_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestBackupDumpUsesTheDatabasesUser(t *testing.T) {
	h := newHelperWorld(t)
	res := h.job(proto.JobBackup, proto.BackupJob{Parts: []string{"database"},
		Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", User: "shop", Name: "shop"}, Tags: []string{"service:db1"}})
	if !res.OK {
		t.Fatalf("backup failed: %s", res.Message)
	}
	if got := strings.Join(h.d.findExec("pg_dump"), " "); !strings.Contains(got, "pg_dump -U shop -d shop") {
		t.Fatalf("dump command = %q", got)
	}
	if got := strings.Join(h.d.findExec("psql"), " "); !strings.Contains(got, "psql -U shop -d shop") {
		t.Fatalf("count command = %q", got)
	}
}

func TestRestoreUsesTheDatabasesUser(t *testing.T) {
	h := restoreWorld(t, 100<<30, 1<<30)
	h.d.execOut = func(cmd []string) (string, bool) { return "", cmd[0] == "psql" }
	res := h.job(proto.JobBackupRestore, proto.BackupJob{SnapshotID: "abcd1234",
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: "db1", Engine: "postgres", User: "shop", Name: "orders"}}})
	if !res.OK {
		t.Fatalf("restore failed: %s", res.Message)
	}
	for _, cmd := range h.d.execs {
		got := strings.Join(cmd, " ")
		if got == "pg_restore --schema-only -f -" { // reads the dump's roles (#808); connects to nothing
			continue
		}
		if !strings.Contains(got, "-U shop -d orders") {
			t.Fatalf("command = %q", got)
		}
	}
}

func TestSnapshotUsesTheDatabasesUser(t *testing.T) {
	var cmds []string
	pg := &fakePG{dump: []byte(strings.Repeat("PGDMP", 100)), size: "1000"}
	s, _ := newSnapshots(t, pg)
	s.User, s.DB = "shop", "shop"
	inner := s.Exec
	s.Exec = func(ctx context.Context, cmd []string, in io.Reader, out io.Writer) (string, error) {
		cmds = append(cmds, strings.Join(cmd, " "))
		return inner(ctx, cmd, in, out)
	}
	if _, err := s.Take(context.Background(), "db1", "dep1", "", 3, 0); err != nil {
		t.Fatal(err)
	}
	for _, c := range cmds {
		if !strings.Contains(c, "-U shop -d shop") {
			t.Fatalf("command = %q", c)
		}
	}
	var _ = agent.Snapshots{}
}
