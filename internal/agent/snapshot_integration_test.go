// Going back to a snapshot against real PostgreSQL keeps the owners of the
// app's tables (#808). It needs Docker on Linux.
package agent

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/wait"
)

func TestSnapshotRestoreKeepsOwners(t *testing.T) {
	env := map[string]string{"POSTGRES_USER": "app", "POSTGRES_DB": "app", "POSTGRES_PASSWORD": "pw"}
	d, name := realDatabase(t, "postgres:18", env, nil,
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute))
	ctx := context.Background()
	run := func(sql string) string {
		t.Helper()
		var out bytes.Buffer
		if stderr, err := d.ExecIn(ctx, name, []string{"psql", "-v", "ON_ERROR_STOP=1", "-U", "app", "-d", "app", "-tAc", sql}, nil, &out); err != nil {
			t.Fatalf("%s: %v %s", sql, err, stderr)
		}
		return strings.TrimSpace(out.String())
	}
	run(`create role owner1 login password 'pw1'; create role reader nologin`)
	run(`create table items (id int); insert into items values (1); alter table items owner to owner1; grant select on items to reader`)
	s := &Snapshots{Root: t.TempDir(), Exec: func(ctx context.Context, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
		return d.ExecIn(ctx, name, cmd, stdin, stdout)
	}}
	snap, err := s.Take(ctx, "db1", "dep1", "", 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	run(`drop table items; drop role reader`)
	if _, err := s.Restore(ctx, "db1", snap.Path, snap.SHA256); err != nil {
		t.Fatal(err)
	}
	if got := run(`select tableowner || '|' || has_table_privilege('reader', 'items', 'select') from pg_tables where tablename = 'items'`); got != "owner1|true" {
		t.Fatalf("after going back: %q, want owner1 owning items and reader's grant back", got)
	}
}
