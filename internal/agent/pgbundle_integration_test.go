// A PostgreSQL part with a second database (#733) against real PostgreSQL:
// the database is made for the data role, each part's user works in it, and
// a backup of the part brings every database back, into a copy that also
// gets the databases added since. It needs Docker on Linux.
package agent

import (
	"bytes"
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// The second database is the data role's, like the main one, and making it
// again changes nothing.
func TestSecondDatabaseIsTheDataRoles(t *testing.T) {
	exec, run := realRoles(t)
	ctx := context.Background()
	if err := pgMakeDatabase(ctx, exec, "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	if err := pgMakeDatabase(ctx, exec, "app", "app", "shop"); err != nil {
		t.Fatalf("making it again = %v", err)
	}
	if got := run(`select pg_get_userbyid(datdba) from pg_database where datname = 'shop'`); got != "app_data" {
		t.Fatalf("shop is owned by %q, want app_data", got)
	}
	for _, bad := range []string{"app", "Shop", `x"y`, "template1", "postgres"} {
		if err := pgMakeDatabase(ctx, exec, "app", "app", bad); err == nil {
			t.Fatalf("%q was made", bad)
		}
	}
	// A part's own user, made as Stackstead makes it, makes tables in shop
	// that every part can use.
	var out bytes.Buffer
	if se, err := exec(ctx, []string{"psql", "-X", "-q", "-U", "app", "-d", "app", "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(userSQL("make", "app_web", "app", "app", "SCRAM-SHA-256$4096:c2FsdA==$a2V5:a2V5")), &out); err != nil {
		t.Fatal(se, err)
	}
	if err := pgUserExtras(ctx, exec, "make", "app_web", "app", "app", []string{"shop"}); err != nil {
		t.Fatal(err)
	}
	if se, err := exec(ctx, []string{"psql", "-X", "-U", "app_web", "-d", "shop", "-v", "ON_ERROR_STOP=1", "-c", "create table carts (id int)"}, nil, io.Discard); err != nil {
		t.Fatalf("the part's own user could not make a table in shop: %s %v", se, err)
	}
	if got := run(`select 1`); got != "1" {
		t.Fatal(got)
	}
	var owner bytes.Buffer
	if _, err := exec(ctx, []string{"psql", "-X", "-tA", "-U", "app", "-d", "shop", "-c", "select tableowner from pg_tables where tablename = 'carts'"}, nil, &owner); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(owner.String()); got != "app_data" {
		t.Fatalf("carts is owned by %q, want app_data", got)
	}
	// Dropping the user takes what it owns in shop too, so it can go.
	if err := pgUserExtras(ctx, exec, "drop", "app_web", "app", "app", []string{"shop"}); err != nil {
		t.Fatal(err)
	}
	if se, err := exec(ctx, []string{"psql", "-X", "-q", "-U", "app", "-d", "app", "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(userSQL("drop", "app_web", "app", "app", "")), io.Discard); err != nil {
		t.Fatalf("dropping the user = %s %v", se, err)
	}
}

// A backup of a part with two databases restores both, and a database
// added after the backup keeps its live rows: a restore never empties a
// database its point does not hold (#733 review).
func TestEveryDatabaseOfThePartRestores(t *testing.T) {
	src, runSrc := realRoles(t)
	into, _ := realRoles(t)
	ctx := context.Background()
	runSrc(`create table items (id int); insert into items values (1), (2)`)
	if err := pgMakeDatabase(ctx, src, "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	if se, err := src(ctx, []string{"psql", "-X", "-U", "app", "-d", "shop", "-v", "ON_ERROR_STOP=1", "-c",
		"create table carts (id int); insert into carts values (7), (8), (9)"}, nil, io.Discard); err != nil {
		t.Fatal(se, err)
	}
	var file bytes.Buffer
	if err := pgDumpBundle(ctx, src, "app", []string{"app", "shop"}, &file); err != nil {
		t.Fatal(err)
	}
	open := func(w io.Writer) error {
		_, err := io.Copy(w, bytes.NewReader(file.Bytes()))
		return err
	}
	// After the backup: "later" is added, and takes rows.
	if err := pgMakeDatabase(ctx, src, "app", "app", "later"); err != nil {
		t.Fatal(err)
	}
	if se, err := src(ctx, []string{"psql", "-X", "-U", "app", "-d", "later", "-v", "ON_ERROR_STOP=1", "-c",
		"create table orders (id int); insert into orders values (1), (2), (3), (4)"}, nil, io.Discard); err != nil {
		t.Fatal(se, err)
	}
	// With no way to read the live data, nothing is restored.
	if _, _, _, err := pgLoadBundle(ctx, into, "app", "app", []string{"shop", "later"}, open, src, "app", nil); err == nil || !strings.Contains(err.Error(), "later is not in this backup") {
		t.Fatalf("a load that would empty later = %v", err)
	}
	keep := func(name string) (bool, error) { return true, pgCarry(ctx, src, "app", into, "app", "app", name) }
	owners, counts, kept, err := pgLoadBundle(ctx, into, "app", "app", []string{"shop", "later"}, open, src, "app", keep)
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 1 || kept[0] != "later" {
		t.Fatalf("kept = %v, want later", kept)
	}
	if owners.none != "" {
		t.Fatalf("owners not kept: %s", owners.none)
	}
	got := map[string]int64{}
	for _, c := range counts {
		got[c.Name] = c.N
	}
	if got["items"] != 2 || got["shop/carts"] != 3 || got["later/orders"] != 4 || len(got) != 3 {
		t.Fatalf("counts = %v", counts)
	}
	var out bytes.Buffer
	if _, err := into(ctx, []string{"psql", "-X", "-tA", "-U", "app", "-d", "app", "-c", "select string_agg(datname, ',' order by datname) from pg_database where datname in ('shop', 'later')"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "later,shop" {
		t.Fatalf("databases in the copy = %q", out.String())
	}
}

// A major upgrade moves every database of the part, and checks them all.
func TestUpgradeMovesEveryDatabase(t *testing.T) {
	env := map[string]string{"POSTGRES_USER": "app", "POSTGRES_DB": "app", "POSTGRES_PASSWORD": "pw"}
	ready := wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(3 * time.Minute)
	d, old := realDatabase(t, "postgres:17", env, nil, ready)
	_, fresh := realDatabase(t, "postgres:18", env, nil, ready)
	ctx := context.Background()
	if err := pgMakeDatabase(ctx, execIn(d, old), "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ExecIn(ctx, old, []string{"psql", "-v", "ON_ERROR_STOP=1", "-U", "app", "-d", "shop", "-c",
		`create table carts (id int); insert into carts select g from generate_series(1, 40) g;`}, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	ref := proto.DBRef{Engine: "postgres", Also: []string{"shop"}}
	r := &Reconciler{DiskFree: func() (int64, error) { return 1 << 40, nil }}
	if msg := r.move(ctx, d, old, fresh, &proto.DBMoveJob{From: ref, Into: ref}, new(ownersNote)); msg != "" {
		t.Fatal(msg)
	}
	var out bytes.Buffer
	if _, err := d.ExecIn(ctx, fresh, []string{"psql", "-X", "-tA", "-U", "app", "-d", "shop", "-c", "select count(*) from carts"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "40" {
		t.Fatalf("shop on 18 has %q carts", out.String())
	}
}

// A snapshot before a deploy covers every database of the part, and going
// back puts each back.
func TestSnapshotCoversEveryDatabase(t *testing.T) {
	exec, run := realRoles(t)
	ctx := context.Background()
	if err := pgMakeDatabase(ctx, exec, "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	inShop := func(sql string) string {
		var out bytes.Buffer
		if se, err := exec(ctx, []string{"psql", "-X", "-tA", "-U", "app", "-d", "shop", "-v", "ON_ERROR_STOP=1", "-c", sql}, nil, &out); err != nil {
			t.Fatal(se, err)
		}
		return strings.TrimSpace(out.String())
	}
	run(`create table items (id int); insert into items values (1)`)
	inShop(`create table carts (id int); insert into carts values (1), (2)`)
	s := &Snapshots{Root: t.TempDir(), Exec: exec, Also: []string{"shop"}}
	snap, err := s.Take(ctx, "db1", "dep1", "", 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	run(`insert into items values (2)`)
	inShop(`drop table carts`)
	if _, err := s.Restore(ctx, "db1", snap.Path, snap.SHA256); err != nil {
		t.Fatal(err)
	}
	if got := run(`select count(*) from items`); got != "1" {
		t.Fatalf("items = %s", got)
	}
	if got := inShop(`select count(*) from carts`); got != "2" {
		t.Fatalf("carts = %s; shop was not put back", got)
	}
}

// A restore point from before a database was added (one database.dump)
// keeps that database's live rows, owned by the data role as before.
func TestCarryKeepsTheLiveRows(t *testing.T) {
	src, _ := realRoles(t)
	into, _ := realRoles(t)
	ctx := context.Background()
	if err := pgMakeDatabase(ctx, src, "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	if se, err := src(ctx, []string{"psql", "-X", "-U", "app", "-d", "shop", "-v", "ON_ERROR_STOP=1", "-c",
		"create table carts (id int); insert into carts values (7), (8)"}, nil, io.Discard); err != nil {
		t.Fatal(se, err)
	}
	// Twice: the second load replaces the first, as just before Apply.
	for range 2 {
		if err := pgCarry(ctx, src, "app", into, "app", "app", "shop"); err != nil {
			t.Fatal(err)
		}
	}
	var out bytes.Buffer
	if _, err := into(ctx, []string{"psql", "-X", "-tA", "-U", "app", "-d", "shop", "-c", "select count(*) || '|' || (select tableowner from pg_tables where tablename = 'carts') from carts"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "2|app_data" {
		t.Fatalf("carts in the copy = %q, want 2 rows owned by app_data", got)
	}
}

// Going back puts every database back or none (#733 review): when the
// second one does not load, the first is as it was too, and nothing of the
// attempt is left behind.
func TestSnapshotGoesBackAllOrNone(t *testing.T) {
	exec, run := realRoles(t)
	ctx := context.Background()
	if err := pgMakeDatabase(ctx, exec, "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	inShop := func(sql string) string {
		var out bytes.Buffer
		if se, err := exec(ctx, []string{"psql", "-X", "-tA", "-U", "app", "-d", "shop", "-v", "ON_ERROR_STOP=1", "-c", sql}, nil, &out); err != nil {
			t.Fatal(se, err)
		}
		return strings.TrimSpace(out.String())
	}
	run(`create table items (id int); insert into items values (1)`)
	inShop(`create table carts (id int); insert into carts values (1), (2)`)
	s := &Snapshots{Root: t.TempDir(), Exec: exec, Also: []string{"shop"}}
	snap, err := s.Take(ctx, "db1", "dep1", "", 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	run(`insert into items values (2)`)
	inShop(`insert into carts values (3)`)
	// The second database's load fails.
	s.Exec = func(ctx context.Context, cmd []string, in io.Reader, out io.Writer) (string, error) {
		if cmd[0] == "pg_restore" && slices.Contains(cmd, "stackstead_back_1") {
			return "pg_restore: error: disk full", errors.New("exit status 1")
		}
		return exec(ctx, cmd, in, out)
	}
	if _, err := s.Restore(ctx, "db1", snap.Path, snap.SHA256); err == nil || !strings.Contains(err.Error(), "nothing changed") {
		t.Fatalf("going back with shop failing = %v", err)
	}
	if got := run(`select count(*) from items`); got != "2" {
		t.Fatalf("items = %s, want 2: the main database changed though shop failed", got)
	}
	if got := inShop(`select count(*) from carts`); got != "3" {
		t.Fatalf("carts = %s, want 3", got)
	}
	if got := run(`select count(*) from pg_database where datname like 'stackstead\_%'`); got != "0" {
		t.Fatalf("%s databases of the attempt were left", got)
	}
	// Then it works, and the grants of each database come along.
	run(`create role reader nologin; grant connect on database shop to reader`)
	s.Exec = exec
	if _, err := s.Restore(ctx, "db1", snap.Path, snap.SHA256); err != nil {
		t.Fatal(err)
	}
	if got := run(`select count(*) from items`); got != "1" {
		t.Fatalf("items = %s, want 1", got)
	}
	if got := inShop(`select count(*) from carts`); got != "2" {
		t.Fatalf("carts = %s, want 2", got)
	}
	if got := run(`select has_database_privilege('reader', 'shop', 'connect') || '|' || pg_get_userbyid(datdba) from pg_database where datname = 'shop'`); got != "true|app_data" {
		t.Fatalf("shop after going back = %q, want reader's grant and app_data as owner", got)
	}
}

// A part's first start makes its other databases the data role's, so a
// part's own user works in them at once (#733 review).
func TestFirstStartMakesDatabasesTheDataRoles(t *testing.T) {
	exec, _ := realRoles(t)
	ctx := context.Background()
	if se, err := exec(ctx, []string{"psql", "-X", "-q", "-U", "app", "-d", "app", "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(databases.InitDBScript("app", []string{"shop"})), io.Discard); err != nil {
		t.Fatal(se, err)
	}
	if se, err := exec(ctx, []string{"psql", "-X", "-q", "-U", "app", "-d", "app", "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(userSQL("make", "app_web", "app", "app", "SCRAM-SHA-256$4096:c2FsdA==$a2V5:a2V5")), io.Discard); err != nil {
		t.Fatal(se, err)
	}
	if se, err := exec(ctx, []string{"psql", "-X", "-U", "app_web", "-d", "shop", "-v", "ON_ERROR_STOP=1", "-c", "create table carts (id int)"}, nil, io.Discard); err != nil {
		t.Fatalf("the part's own user could not make a table in shop after the first start: %s %v", se, err)
	}
}

// Apply's last copy closes the live database first (#733 review): a write
// after it is refused, not lost; opening it again lets writes in. A last
// copy that fails leaves the live database open.
func TestFrozenCarryRefusesLaterWrites(t *testing.T) {
	src, _ := realRoles(t)
	into, _ := realRoles(t)
	ctx := context.Background()
	if err := pgMakeDatabase(ctx, src, "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	write := func(sql string) error {
		se, err := src(ctx, []string{"psql", "-X", "-U", "app", "-d", "shop", "-v", "ON_ERROR_STOP=1", "-c", sql}, nil, io.Discard)
		if err != nil {
			return errors.New(se)
		}
		return nil
	}
	if err := write("create table carts (id int); insert into carts values (1), (2)"); err != nil {
		t.Fatal(err)
	}
	// A last copy that fails: shop stays open.
	failing := func(ctx context.Context, cmd []string, in io.Reader, out io.Writer) (string, error) {
		if cmd[0] == "pg_restore" && !slices.Contains(cmd, "--schema-only") {
			return "pg_restore: error: disk full", errors.New("exit status 1")
		}
		return into(ctx, cmd, in, out)
	}
	if err := pgCarryFrozen(ctx, src, "app", failing, "app", "app", "shop"); err == nil {
		t.Fatal("a failing last copy said it worked")
	}
	if err := write("insert into carts values (3)"); err != nil {
		t.Fatalf("shop is closed after a failed last copy: %v", err)
	}
	if err := pgCarryFrozen(ctx, src, "app", into, "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	if err := write("insert into carts values (4)"); err == nil || !strings.Contains(err.Error(), "not currently accepting connections") {
		t.Fatalf("a write after the last copy = %v, want refused", err)
	}
	var out bytes.Buffer
	if _, err := into(ctx, []string{"psql", "-X", "-tA", "-U", "app", "-d", "shop", "-c", "select count(*) from carts"}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(out.String()); got != "3" {
		t.Fatalf("carts in the copy = %s, want 3", got)
	}
	if err := pgReopen(ctx, src, "app", []string{"shop"}); err != nil {
		t.Fatal(err)
	}
	if err := write("insert into carts values (4)"); err != nil {
		t.Fatalf("shop after opening again: %v", err)
	}
}

// Going back after a run cut short between closing the live databases and
// switching (a helper that crashed) opens them again and goes on (#733
// review).
func TestSnapshotGoBackAfterACutShortRun(t *testing.T) {
	exec, run := realRoles(t)
	ctx := context.Background()
	if err := pgMakeDatabase(ctx, exec, "app", "app", "shop"); err != nil {
		t.Fatal(err)
	}
	run(`create table items (id int); insert into items values (1)`)
	s := &Snapshots{Root: t.TempDir(), Exec: exec, Also: []string{"shop"}}
	snap, err := s.Take(ctx, "db1", "dep1", "", 3, 0)
	if err != nil {
		t.Fatal(err)
	}
	run(`insert into items values (2)`)
	// What the cut-short run left: shop closed, and one of its databases.
	run(`alter database shop allow_connections false`)
	run(`create database stackstead_back_0`)
	// The next Go back fails on purpose after its clean-up: shop is open.
	s.Exec = func(ctx context.Context, cmd []string, in io.Reader, out io.Writer) (string, error) {
		if cmd[0] == "pg_restore" && slices.Contains(cmd, "stackstead_back_1") {
			return "pg_restore: error: disk full", errors.New("exit status 1")
		}
		return exec(ctx, cmd, in, out)
	}
	if _, err := s.Restore(ctx, "db1", snap.Path, snap.SHA256); err == nil {
		t.Fatal("the failing Go back said it worked")
	}
	if got := run(`select string_agg(datname || '=' || datallowconn, ',' order by datname) from pg_database where datname in ('app', 'shop') or datname like 'stackstead\_%'`); got != "app=true,shop=true" {
		t.Fatalf("databases after = %q, want both open and nothing left", got)
	}
	s.Exec = exec
	if _, err := s.Restore(ctx, "db1", snap.Path, snap.SHA256); err != nil {
		t.Fatal(err)
	}
	if got := run(`select count(*) from items`); got != "1" {
		t.Fatalf("items = %s", got)
	}
}
