// The upgrade check against real PostgreSQL: a database dumped from 17 and
// restored into 18 checks the same as the one it came from, and a changed
// row, a missing row or a sequence moved on shows. It needs Docker on Linux.
package agent

import (
	"bytes"
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func checkOf(t *testing.T, d *docker.Driver, name string) *proto.DBCheck {
	t.Helper()
	if err := prepareReader(context.Background(), d, name, "shop", "orders"); err != nil {
		t.Fatal(err)
	}
	c, err := checkDatabase(context.Background(), d, name, "orders", "t")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCheckSameAfterDumpAndRestore(t *testing.T) {
	env := map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"}
	ready := wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(3 * time.Minute)
	d, old := realDatabase(t, "postgres:17", env, nil, ready)
	_, fresh := realDatabase(t, "postgres:18", env, nil, ready)
	ctx := context.Background()
	if _, err := d.ExecIn(ctx, old, []string{"psql", "-v", "ON_ERROR_STOP=1", "-U", "shop", "-d", "orders", "-c",
		`create table tasks (id serial primary key, status text, note text, due timestamptz, tags jsonb);
		 insert into tasks (status, note, due, tags) select case when g % 3 = 0 then 'done' else 'open' end, null,
		   '2026-01-01'::timestamptz + g * interval '1 hour', jsonb_build_object('n', g) from generate_series(1, 3000) g;
		 create index on tasks (status);
		 create schema billing; create table billing.prices (sku text primary key, amount real);
		 insert into billing.prices values ('a', 1.1), ('b', 2.25);
		 create view open_tasks as select * from tasks where status = 'open';
		 create sequence spare;`}, nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	var dump bytes.Buffer
	if se, err := d.ExecIn(ctx, old, []string{"pg_dump", "-U", "shop", "-d", "orders", "--format=custom"}, nil, &dump); err != nil {
		t.Fatal(se, err)
	}
	if se, err := d.ExecIn(ctx, fresh, []string{"pg_restore", "-U", "shop", "-d", "orders", "--no-owner", "--no-acl", "--exit-on-error"},
		bytes.NewReader(dump.Bytes()), &bytes.Buffer{}); err != nil {
		t.Fatal(se, err)
	}

	before, after := checkOf(t, d, old), checkOf(t, d, fresh)
	if !reflect.DeepEqual(before, after) {
		t.Fatalf("17 = %+v\n18 = %+v", before, after)
	}
	if len(before.Tables) != 2 || before.Tables[0].Name != "billing.prices" || before.Tables[0].Hash != "" ||
		before.Tables[1].Name != "tasks" || before.Tables[1].Rows != 3000 || before.Tables[1].Hash == "" || before.Tables[1].Indexes != 2 {
		t.Fatalf("tables = %+v", before.Tables)
	}
	if before.Views != 1 || len(before.Sequences) != 2 || before.Sequences[0].Name != "spare" || before.Sequences[0].Last != nil ||
		before.Sequences[1].Last == nil || *before.Sequences[1].Last != 3000 {
		t.Fatalf("views %d, sequences %+v", before.Views, before.Sequences)
	}

	// A changed row, a missing row and a sequence moved on all show.
	if _, err := d.ExecIn(ctx, fresh, []string{"psql", "-v", "ON_ERROR_STOP=1", "-U", "shop", "-d", "orders", "-c",
		`update tasks set note = 'x' where id = 7; delete from tasks where id = 8; select nextval('spare');`}, nil, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	changed := checkOf(t, d, fresh)
	if changed.Tables[1].Rows != 2999 || changed.Tables[1].Hash == before.Tables[1].Hash || changed.Sequences[0].Last == nil {
		t.Fatalf("after changes = %+v", changed)
	}
}
