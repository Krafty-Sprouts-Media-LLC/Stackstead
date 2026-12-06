// #546, a move's step 6: the copy proof's SQL against a real PostgreSQL. A
// part user signs in with its password, writes as the data role in a
// transaction that is rolled back, and nothing is left.
package agent

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestCopyProofOnARealDatabase(t *testing.T) {
	d, pg := realDatabase(t, "postgres:18", map[string]string{"POSTGRES_USER": "shop", "POSTGRES_DB": "orders", "POSTGRES_PASSWORD": "pw"}, nil,
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(2*time.Minute))
	ctx := context.Background()
	pw := strings.Repeat("Ab3d", 8)
	v, err := scramVerifier(pw)
	if err != nil {
		t.Fatal(err)
	}
	run := func(user, sql string, env []string) (string, error) {
		var out bytes.Buffer
		cmd := []string{"psql", "-X", "-w", "-q", "-tA", "-v", "ON_ERROR_STOP=1", "-h", "127.0.0.1", "-U", user, "-d", "orders", "-c", sql}
		if env != nil {
			cmd = append([]string{"env"}, append(env, cmd...)...)
		}
		se, err := d.ExecIn(ctx, pg, cmd, nil, &out)
		return strings.TrimSpace(out.String() + se), err
	}
	owner := []string{"PGPASSWORD=pw"}
	if out, err := run("shop", userSQL(proto.DBUserMake, "shop_web", "shop", "orders", v), owner); err != nil {
		t.Fatalf("make: %s", out)
	}
	out, err := run("shop_web", copyProofSQL("shop"), []string{"PGPASSWORD=" + pw})
	if err != nil || lastLines(out, 1) != "shop_web" {
		t.Fatalf("the proof = %q, %v", out, err)
	}
	if out, _ := run("shop", "select count(*) from pg_class where relname = 'stackstead_proof'", owner); out != "0" {
		t.Fatalf("the proof left a table: %s", out)
	}
	// A user without the data role's writes fails it (the image trusts
	// connections from inside its container, so the password itself is
	// tried only from the copy's network, as proveUser's is).
	if out, err := run("shop", "revoke shop_data from shop_web", owner); err != nil {
		t.Fatal(out)
	}
	if out, err := run("shop_web", copyProofSQL("shop"), []string{"PGPASSWORD=" + pw}); err == nil {
		t.Fatalf("the proof passed without the data role: %s", out)
	}
}
