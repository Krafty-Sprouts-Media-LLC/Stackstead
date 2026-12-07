// A move's quiet time against a real PostgreSQL and a real Valkey (#546):
// the part's user reads but cannot write, a SECURITY DEFINER function of
// the data role cannot be called, stackstead_changer cannot write, new
// sessions start read-only, Valkey holds writes and keeps reads; and every
// way out gives back exactly what was there.
package agent

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
	"github.com/testcontainers/testcontainers-go/wait"
)

// oneContainer is real Docker with one service id standing for a
// container testcontainers started.
type oneContainer struct {
	*docker.Driver
	ids map[string]string // service id -> container name
}

func (o oneContainer) List(_ context.Context, id string) ([]proto.ContainerState, error) {
	if n, ok := o.ids[id]; ok {
		return []proto.ContainerState{{Name: n, ServiceID: id, State: "running"}}, nil
	}
	return nil, nil
}

// grantsNow is what the quiet time must give back exactly: memberships,
// the read-only default, and the effective privileges on the data role's
// schemas, relations and functions.
const grantsNow = `select 'member ' || g.rolname || ' ' || u.rolname from pg_auth_members m join pg_roles g on g.oid = m.roleid join pg_roles u on u.oid = m.member
  where u.rolname in ('shop_web', 'stackstead_changer')
union all select 'setting ' || coalesce((select setting from pg_file_settings where name = 'default_transaction_read_only'), 'none')
union all select 'schema ' || nspname || ' ' || coalesce(nspacl, acldefault('n', nspowner))::text from pg_namespace where nspname in ('public', 'shop')
union all select 'rel ' || c.oid::regclass::text || ' ' || coalesce(relacl, acldefault(case relkind when 'S' then 's' else 'r' end::"char", relowner))::text from pg_class c join pg_namespace n on n.oid = c.relnamespace
  where n.nspname in ('public', 'shop') and c.relkind in ('r', 'S', 'v')
union all select 'fn ' || p.oid::regprocedure::text || ' ' || (select string_agg(a::text, ',' order by a::text) from unnest(coalesce(proacl, acldefault('f', proowner))) a)
  from pg_proc p join pg_namespace n on n.oid = p.pronamespace where n.nspname in ('public', 'shop')
order by 1`

func TestQuietTimeOnRealDatabases(t *testing.T) {
	d, pg := realDatabase(t, "postgres:18", map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"}, nil,
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute))
	_, vk := realDatabase(t, "valkey/valkey:9", nil, nil, wait.ForLog("Ready to accept connections").WithStartupTimeout(time.Minute))
	ctx := context.Background()
	sh := func(name, script string) (string, error) {
		var out bytes.Buffer
		se, err := d.ExecIn(ctx, name, []string{"sh", "-c", script}, nil, &out)
		return strings.TrimSpace(out.String() + se), err
	}
	asOwner := func(sql string) string {
		t.Helper()
		var out bytes.Buffer
		se, err := d.ExecIn(ctx, pg, []string{"psql", "-X", "-q", "-tA", "-U", "shop", "-d", "orders", "-v", "ON_ERROR_STOP=1", "-f", "-"}, strings.NewReader(sql), &out)
		if err != nil {
			t.Fatalf("%v %s", err, se)
		}
		return strings.TrimSpace(out.String())
	}
	// As the part's user signs in: over the socket, its role setting applied.
	as := func(user, sql string) (string, error) {
		var out bytes.Buffer
		se, err := d.ExecIn(ctx, pg, []string{"psql", "-X", "-q", "-tA", "-U", user, "-d", "orders", "-v", "ON_ERROR_STOP=1", "-c", sql}, nil, &out)
		return strings.TrimSpace(out.String() + se), err
	}
	v, err := scramVerifier(strings.Repeat("Ab3d", 8))
	if err != nil {
		t.Fatal(err)
	}
	asOwner(`create schema shop; create table shop.orders (id serial primary key, note text); insert into shop.orders (note) values ('a');
create function shop.add_order() returns int language sql security definer as 'insert into shop.orders (note) values (''f'') returning id';`)
	asOwner(userSQL(proto.DBUserMake, "shop_web", "shop", "orders", v))
	if err := prepareChanger(ctx, d, pg, "shop", "orders"); err != nil {
		t.Fatal(err)
	}
	if out, err := as("shop_web", "insert into shop.orders (note) values ('before'); select shop.add_order()"); err != nil {
		t.Fatalf("before the quiet time shop_web cannot write: %s", out)
	}
	before := asOwner(grantsNow)

	r, err := NewReconciler(oneContainer{Driver: d, ids: map[string]string{"db": pg, "cache": vk}}, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	move := "m1"
	job := func(op string) proto.JobResult {
		return r.RunJob(ctx, proto.Job{ID: "j", Kind: proto.JobMoveQuiet, MoveQuiet: &proto.MoveQuietJob{MoveID: move, Op: op, App: "Shop", To: "B",
			ForMs:    (5 * time.Minute).Milliseconds(),
			Postgres: []proto.MoveCheckPG{{Database: proto.DBRef{ServiceID: "db", Engine: "postgres", User: "shop", Name: "orders"}, Users: []string{"shop_web"}}},
			Redis:    []proto.DBRef{{ServiceID: "cache", Engine: "valkey"}}}})
	}
	res := job(proto.MoveQuietArm)
	if !res.OK || !res.MoveQuiet.Quiet {
		t.Fatalf("arm: %s %+v", res.Message, res.MoveQuiet)
	}

	// PostgreSQL: reads go on, writes do not, whatever the session sets.
	if out, err := as("shop_web", "select count(*) from shop.orders"); err != nil || out == "" {
		t.Fatalf("shop_web cannot read during the quiet time: %s %v", out, err)
	}
	for _, w := range []string{
		"insert into shop.orders (note) values ('x')",
		"set default_transaction_read_only = off; insert into shop.orders (note) values ('x')",
		"set role shop_data",
		"select shop.add_order()",
	} {
		if out, err := as("shop_web", w); err == nil {
			t.Errorf("shop_web could %q during the quiet time: %s", w, out)
		}
	}
	if out, err := as("stackstead_changer", "set default_transaction_read_only = off; insert into shop.orders (note) values ('x')"); err == nil {
		t.Errorf("the changer could write during the quiet time: %s", out)
	}
	if out := asOwner("show default_transaction_read_only"); out != "on" {
		t.Errorf("a new session's default is %q", out)
	}

	// Valkey: reads go on, a write waits.
	if out, err := sh(vk, "valkey-cli GET k"); err != nil {
		t.Fatalf("a read during the pause: %s %v", out, err)
	}
	if out, _ := sh(vk, "timeout 2 valkey-cli SET k v; echo rc=$?"); !strings.Contains(out, "rc=124") {
		t.Errorf("a write during the pause: %s", out)
	}

	// The control server puts back: everything as it was.
	res = job(proto.MoveQuietUndo)
	if !res.OK || !res.MoveQuiet.Undone {
		t.Fatalf("undo: %s %+v", res.Message, res.MoveQuiet)
	}
	if after := asOwner(grantsNow); after != before {
		t.Fatalf("not given back exactly:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if out, err := as("shop_web", "insert into shop.orders (note) values ('after'); select shop.add_order()"); err != nil {
		t.Fatalf("after the quiet time shop_web cannot write: %s", out)
	}
	if out, err := sh(vk, "timeout 2 valkey-cli SET k v"); err != nil || out != "OK" {
		t.Fatalf("a write after the pause: %s %v", out, err)
	}

	// A table the part's user owns stops the arm, which gives everything back.
	asOwner(`set session authorization shop_web; set role none; create table shop.mine (id int); reset session authorization;`)
	before = asOwner(grantsNow)
	move = "m2" // a move that ended here is never armed again
	res = job(proto.MoveQuietArm)
	if res.OK || len(res.MoveQuiet.Owned) == 0 || !strings.HasSuffix(res.MoveQuiet.Owned[0].Object, "mine") {
		t.Fatalf("arm with an owned table: %s %+v", res.Message, res.MoveQuiet)
	}
	if after := asOwner(grantsNow); after != before {
		t.Fatalf("a failed arm did not give back exactly:\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if s := r.LeaseState(); s == nil || !s.Ended || !strings.Contains(s.Why, "could not begin") {
		t.Fatalf("a failed arm left its lease, or did not say how it ended: %+v", s)
	}
}
