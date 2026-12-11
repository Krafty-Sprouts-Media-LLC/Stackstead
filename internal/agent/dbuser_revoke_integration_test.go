// A new part's database user logs no warning when it is made (#1804): the
// revoke of the owner role (#740) runs only when a membership exists, and
// still takes away one an earlier helper gave.
package agent

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestMakeUserDoesNotWarnAboutARevokeItNeverNeeded(t *testing.T) {
	d, name, _ := insideDB(t)
	ctx := context.Background()
	v, err := scramVerifier("Ab3dEf6hJk9mNp2qRs5tUv8wXy4zAb7c")
	if err != nil {
		t.Fatal(err)
	}
	psql := func(sql string) string {
		se, err := d.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-U", "shop", "-d", "orders", "-v", "ON_ERROR_STOP=1", "-f", "-"},
			strings.NewReader(sql), &bytes.Buffer{})
		if err != nil {
			t.Fatalf("%v: %s", err, se)
		}
		return se
	}
	if se := psql(userSQL(proto.DBUserMake, "fresh_web", "shop", "orders", v)); strings.Contains(se, "WARNING") {
		t.Fatalf("making a new user warned: %s", se)
	}
	if se := psql(userSQL(proto.DBUserEnsure, "fresh_web", "shop", "orders", v)); strings.Contains(se, "WARNING") {
		t.Fatalf("ensuring a user with no membership warned: %s", se)
	}
	// A membership an earlier helper gave is still taken away.
	psql(`grant "shop" to "fresh_web"`)
	if se := psql(userSQL(proto.DBUserEnsure, "fresh_web", "shop", "orders", v)); strings.Contains(se, "WARNING") {
		t.Fatalf("ensure warned: %s", se)
	}
	var out bytes.Buffer
	if _, err := d.ExecIn(ctx, name, []string{"psql", "-X", "-tA", "-U", "shop", "-d", "orders", "-c",
		`select count(*) from pg_auth_members m join pg_roles r on r.oid = m.roleid join pg_roles u on u.oid = m.member where r.rolname = 'shop' and u.rolname = 'fresh_web'`}, nil, &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "0" {
		t.Fatalf("the owner membership was not revoked: %q", out.String())
	}
}
