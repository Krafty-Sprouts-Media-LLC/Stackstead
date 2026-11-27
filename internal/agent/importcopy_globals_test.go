// #573: the copy's roles never include the new database's own user.
package agent_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
)

func TestKeepGlobalsLeavesTheMainUser(t *testing.T) {
	globals := `--
-- Roles
--

CREATE ROLE app;
ALTER ROLE app WITH SUPERUSER INHERIT CREATEROLE CREATEDB LOGIN REPLICATION BYPASSRLS PASSWORD 'SCRAM-SHA-256$4096:abc';
CREATE ROLE "app";
ALTER ROLE "app" SET search_path TO public;
CREATE ROLE app_reader;
ALTER ROLE app_reader WITH NOSUPERUSER LOGIN PASSWORD 'SCRAM-SHA-256$4096:def';
GRANT app TO app_reader;
`
	got := strings.Join(agent.KeepGlobals(globals, "app"), "\n")
	for _, gone := range []string{"CREATE ROLE app;", "ALTER ROLE app WITH", `CREATE ROLE "app";`, `ALTER ROLE "app" SET`} {
		if strings.Contains(got, gone) {
			t.Fatalf("kept %q:\n%s", gone, got)
		}
	}
	for _, kept := range []string{"CREATE ROLE app_reader;", "ALTER ROLE app_reader WITH", "GRANT app TO app_reader;"} {
		if !strings.Contains(got, kept) {
			t.Fatalf("lost %q:\n%s", kept, got)
		}
	}
}
