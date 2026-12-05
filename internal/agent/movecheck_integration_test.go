// The look inside before a move (#546) against a real PostgreSQL: a table a
// part's user made under SET ROLE NONE is found as its own, and so is a
// large object; a SECURITY DEFINER function of the data role is listed;
// "Give them to the data role" leaves the user owning nothing.
package agent

import (
	"bytes"
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestMoveCheckFindsWhatAPartUserOwns(t *testing.T) {
	d, name, _ := insideDB(t)
	ctx := context.Background()
	asOwner := func(sql string) [][]string {
		t.Helper()
		var out bytes.Buffer
		se, err := d.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-tA", "-F", "\t", "-U", "shop", "-d", "orders", "-v", "ON_ERROR_STOP=1", "-f", "-"},
			strings.NewReader(sql), &out)
		if err != nil {
			t.Fatalf("%v %s", err, se)
		}
		return tsvRows(out.String())
	}
	v, err := scramVerifier("Ab3dEf6hJk9mNp2qRs5tUv8wXy4zAb7c")
	if err != nil {
		t.Fatal(err)
	}
	asOwner(userSQL(proto.DBUserMake, "shop_web", "shop", "orders", v))
	// As the part's user itself, its role set back to its own.
	asOwner(`set session authorization shop_web; set role none;
create table own_orders (id int); select lo_create(4242);
reset session authorization;
create function shop_data_add() returns int language sql security definer as 'select 1';
alter function shop_data_add() owner to shop_data;`)

	owned := asOwner(moveOwnedSQL(pgList([]string{"shop_web"}), " or d.dbid = 0"))
	var got []string
	for _, row := range owned {
		got = append(got, row[0]+" "+row[1])
	}
	if !slices.Contains(got, "shop_web table own_orders") || !slices.Contains(got, "shop_web large object 4242") {
		t.Fatalf("owned = %q", got)
	}
	defs := asOwner(moveDefinersSQL("shop"))
	if len(defs) != 1 || defs[0][0] != "shop_data_add()" {
		t.Fatalf("definers = %q", defs)
	}
	if err := giveToDataRole(ctx, execIn(d, name), "shop_web", "shop", []string{"orders"}); err != nil {
		t.Fatal(err)
	}
	if owned := asOwner(moveOwnedSQL(pgList([]string{"shop_web"}), " or d.dbid = 0")); len(owned) != 0 {
		t.Fatalf("after giving, owned = %q", owned)
	}
	if rows := asOwner(`select tableowner from pg_tables where tablename = 'own_orders'`); rows[0][0] != "shop_data" {
		t.Fatalf("own_orders belongs to %q", rows[0][0])
	}
}

func TestRedisCanPause(t *testing.T) {
	for info, want := range map[string]bool{
		"# Server\r\nredis_version:7.2.4\r\n": true,
		"redis_version:6.2.0\r\n":             true,
		"redis_version:6.0.16\r\n":            false,
		"redis_version:5.0.7\r\n":             false,
		"redis_version:7.2.4\r\nserver_name:valkey\r\nvalkey_version:8.0.1\r\n": true,
	} {
		if _, ok := redisCanPause(info); ok != want {
			t.Errorf("%q can pause = %v, want %v", info, ok, want)
		}
	}
}
