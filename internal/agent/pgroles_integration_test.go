// The role handling of #808 and #1268 against real PostgreSQL (#1290): a
// role comment of several lines, the no-login batch that is all or none,
// and the roles a failed going-back made. It needs Docker on Linux.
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

// realRoles is a real PostgreSQL with app as its main user, and a way to
// run SQL in it.
func realRoles(t *testing.T) (DBExec, func(sql string) string) {
	t.Helper()
	d, name := realDatabase(t, "postgres:18", map[string]string{"POSTGRES_USER": "app", "POSTGRES_DB": "app", "POSTGRES_PASSWORD": "pw"}, nil,
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute))
	exec := func(ctx context.Context, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
		return d.ExecIn(ctx, name, cmd, stdin, stdout)
	}
	run := func(sql string) string {
		t.Helper()
		var out bytes.Buffer
		if stderr, err := exec(context.Background(), []string{"psql", "-X", "-v", "ON_ERROR_STOP=1", "-U", "app", "-d", "app", "-tAc", sql}, nil, &out); err != nil {
			t.Fatalf("%s: %v %s", sql, err, stderr)
		}
		return strings.TrimSpace(out.String())
	}
	return exec, run
}

// A role comment of several lines, one of them a statement about a role
// being copied, is not read as a statement of its own: the role is copied
// with its login and password, and nothing more.
func TestRolesCopyPastACommentOfSeveralLines(t *testing.T) {
	exec, run := realRoles(t)
	ctx := context.Background()
	run(`create role owner1 login password 'pw1'`)
	run("comment on role owner1 is E'the shop''s owner\nALTER ROLE owner1 WITH SUPERUSER;\nCREATE ROLE sneaky;'")
	all := pgSourceRoles(ctx, exec, "app")
	if !strings.Contains(all, "\nALTER ROLE owner1 WITH SUPERUSER;\n") {
		t.Fatalf("pg_dumpall did not write the comment over several lines:\n%s", all)
	}
	script := PGRolesScript(all, []string{"owner1", "sneaky"}, []string{"app"})
	// As in a restore copy on another server: the role is not there yet.
	run(`drop role owner1`)
	noLogin, err := pgEnsureRoles(ctx, exec, "app", "app", []string{"owner1"}, script)
	if err != nil || len(noLogin) != 0 {
		t.Fatalf("pgEnsureRoles = %v, %v; want owner1 copied", noLogin, err)
	}
	if got := run(`select rolcanlogin || '|' || (rolpassword is not null) || '|' || rolsuper from pg_authid where rolname = 'owner1'`); got != "true|true|false" {
		t.Fatalf("owner1 = %q, want a login and a password and no superuser", got)
	}
	if got := run(`select count(*) from pg_roles where rolname = 'sneaky'`); got != "0" {
		t.Fatalf("a role named only inside the comment was made")
	}
}

// The roles made without a login are made all or none: a batch that fails
// on its last role leaves none of the others behind.
func TestNoLoginRolesAreAllOrNone(t *testing.T) {
	exec, run := realRoles(t)
	// pg_ names are reserved: making one fails.
	_, err := pgEnsureRoles(context.Background(), exec, "app", "app", []string{"aaa_first", "pg_stackstead_reserved"}, "")
	if err == nil {
		t.Fatal("a reserved role name was made")
	}
	if got := run(`select count(*) from pg_roles where rolname = 'aaa_first'`); got != "0" {
		t.Fatalf("the failed batch left aaa_first behind")
	}
}

// Going back to a snapshot that fails removes the roles it made for the
// owners: nothing changed, and nothing is left over.
func TestFailedGoingBackDropsTheRolesItMade(t *testing.T) {
	exec, run := realRoles(t)
	ctx := context.Background()
	run(`create role gone nologin`)
	run(`create table items (id int); insert into items values (1); alter table items owner to gone`)
	s := &Snapshots{Root: t.TempDir(), Exec: exec}
	snap, err := s.Take(ctx, "db1", "dep1", "", 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Since then: the role went, and a view now needs the table, so the
	// snapshot's --clean can't drop it and going back fails.
	run(`alter table items owner to app; drop role gone; create view v as select * from items`)
	// It fails loading, after the role was made: a failure before that
	// would leave nothing to drop.
	if _, err := s.Restore(ctx, "db1", snap.Path, snap.SHA256); err == nil || !strings.Contains(err.Error(), "The restore failed") || !strings.Contains(err.Error(), "depend") {
		t.Fatalf("going back = %v; want it to fail loading, on the view", err)
	}
	if got := run(`select count(*) from pg_roles where rolname = 'gone'`); got != "0" {
		t.Fatalf("the failed going-back left the role it made behind")
	}
	if got := run(`select tableowner from pg_tables where tablename = 'items'`); got != "app" {
		t.Fatalf("items owner = %q, want it unchanged", got)
	}
}
