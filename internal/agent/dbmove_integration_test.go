// Moving a database to a new major version against real PostgreSQL: 17
// into 18 gives the same check; a move that fails part way leaves the new
// database empty and the old one as it was; no room means nothing moves.
// It needs Docker on Linux.
package agent

import (
	"bytes"
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestMoveToANewVersion(t *testing.T) {
	env := map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"}
	ready := wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(3 * time.Minute)
	d, old := realDatabase(t, "postgres:17", env, nil, ready)
	_, fresh := realDatabase(t, "postgres:18", env, nil, ready)
	ctx := context.Background()
	if _, err := d.ExecIn(ctx, old, []string{"psql", "-v", "ON_ERROR_STOP=1", "-U", "shop", "-d", "orders", "-c",
		`create table tasks (id serial primary key, note text); insert into tasks (note) select 'n' || g from generate_series(1, 500) g;`}, nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	ref := proto.DBRef{Engine: "postgres", User: "shop", Name: "orders"}
	m := &proto.DBMoveJob{From: ref, Into: ref}

	small := &Reconciler{DiskFree: func() (int64, error) { return 1000, nil }}
	if msg := small.move(ctx, d, old, fresh, m, new(ownersNote)); !strings.Contains(msg, "Not enough room") {
		t.Fatalf("no room = %q", msg)
	}
	// A move that fails part way: the new database already has a table by
	// that name, so the restore stops, and in one transaction nothing stays.
	if _, err := d.ExecIn(ctx, fresh, []string{"psql", "-U", "shop", "-d", "orders", "-c", "create table tasks (x int)"}, nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	r := &Reconciler{DiskFree: func() (int64, error) { return 1 << 40, nil }}
	if msg := r.move(ctx, d, old, fresh, m, new(ownersNote)); !strings.Contains(msg, "did not take the dump") {
		t.Fatalf("failed move = %q", msg)
	}
	if n := count(t, d, fresh, "true"); n != "0" {
		t.Fatalf("after a failed move the new database has %s rows", n)
	}
	if n := count(t, d, old, "true"); n != "500" {
		t.Fatalf("after a failed move the old database has %s rows", n)
	}
	if _, err := d.ExecIn(ctx, fresh, []string{"psql", "-U", "shop", "-d", "orders", "-c", "drop table tasks"}, nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	if msg := r.move(ctx, d, old, fresh, m, new(ownersNote)); msg != "" {
		t.Fatal(msg)
	}
	if a, b := checkOf(t, d, old), checkOf(t, d, fresh); !reflect.DeepEqual(a, b) || a.Tables[0].Rows != 500 {
		t.Fatalf("17 = %+v\n18 = %+v", a, b)
	}
}

// #808: a major upgrade keeps the app's own roles, with their passwords,
// and the owners of their tables.
func TestMoveKeepsTheAppsOwnRoles(t *testing.T) {
	env := map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"}
	ready := wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(3 * time.Minute)
	d, old := realDatabase(t, "postgres:17", env, nil, ready)
	_, fresh := realDatabase(t, "postgres:18", env, nil, ready)
	ctx := context.Background()
	if _, err := d.ExecIn(ctx, old, []string{"psql", "-v", "ON_ERROR_STOP=1", "-U", "shop", "-d", "orders", "-c",
		`create role migrator login password 'pw2'; create table tasks (id int); alter table tasks owner to migrator;`}, nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	ref := proto.DBRef{Engine: "postgres", User: "shop", Name: "orders"}
	r := &Reconciler{DiskFree: func() (int64, error) { return 1 << 40, nil }}
	if msg := r.move(ctx, d, old, fresh, &proto.DBMoveJob{From: ref, Into: ref}, new(ownersNote)); msg != "" {
		t.Fatal(msg)
	}
	var out bytes.Buffer
	if _, err := d.ExecIn(ctx, fresh, []string{"psql", "-U", "shop", "-d", "orders", "-tAc",
		`select tableowner || '|' || (select rolcanlogin || '|' || (rolpassword is not null) from pg_authid where rolname = 'migrator') from pg_tables where tablename = 'tasks'`}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "migrator|true|true" {
		t.Fatalf("after the move: %q, want migrator owning tasks and logging in with its password", got)
	}
}
