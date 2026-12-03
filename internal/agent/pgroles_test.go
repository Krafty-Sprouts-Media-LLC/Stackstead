package agent

import (
	"slices"
	"strings"
	"testing"
)

// The roles a database's schema names (#808), from pg_restore's own words
// (PostgreSQL 18): owners, grantees, default privileges, schema owners.
func TestPGRoleNames(t *testing.T) {
	schema := `--
-- Name: shop; Type: SCHEMA; Schema: -; Owner: owner1
--

CREATE SCHEMA shop;


ALTER SCHEMA shop OWNER TO owner1;
CREATE TABLE shop.items (
    id integer,
    note text DEFAULT 'GRANT x TO nobody'::text
);
ALTER TABLE shop.items OWNER TO owner1;
ALTER TABLE public.plain OWNER TO "Mixed Case";
ALTER TABLE public.other OWNER TO app;
GRANT SELECT ON TABLE shop.items TO reader;
GRANT ALL ON TABLE shop.items TO owner1 WITH GRANT OPTION;
GRANT SELECT,INSERT ON TABLE public.plain TO "x""y", writer;
GRANT USAGE ON SCHEMA public TO PUBLIC;
REVOKE ALL ON TABLE public.plain FROM gone;
ALTER DEFAULT PRIVILEGES FOR ROLE owner1 IN SCHEMA shop GRANT SELECT ON TABLES TO reader;
CREATE SCHEMA billing AUTHORIZATION payer;
`
	got := PGRoleNames(strings.NewReader(schema))
	want := []string{"Mixed Case", "app", "gone", "owner1", "payer", "reader", "writer", `x"y`}
	if !slices.Equal(got, want) {
		t.Fatalf("roles = %q, want %q", got, want)
	}
}

// From pg_dumpall --roles-only, only the statements about the roles wanted,
// never about the database's own users (their passwords are Stackstead's),
// and memberships only between roles that will exist.
func TestPGRolesScript(t *testing.T) {
	all := `--
-- Roles
--

CREATE ROLE "Mixed Case";
ALTER ROLE "Mixed Case" WITH NOSUPERUSER INHERIT NOCREATEROLE NOCREATEDB NOLOGIN NOREPLICATION NOBYPASSRLS;
CREATE ROLE app;
ALTER ROLE app WITH SUPERUSER INHERIT CREATEROLE CREATEDB LOGIN REPLICATION BYPASSRLS PASSWORD 'SCRAM-SHA-256$app';
CREATE ROLE owner1;
ALTER ROLE owner1 WITH NOSUPERUSER INHERIT NOCREATEROLE NOCREATEDB LOGIN NOREPLICATION NOBYPASSRLS PASSWORD 'SCRAM-SHA-256$4096:abc';
CREATE ROLE unrelated;
ALTER ROLE unrelated WITH LOGIN PASSWORD 'SCRAM-SHA-256$other';
ALTER ROLE owner1 SET search_path TO 'shop';

--
-- Role memberships
--

GRANT owner1 TO app WITH INHERIT TRUE GRANTED BY app;
GRANT owner1 TO unrelated WITH INHERIT TRUE GRANTED BY app;
GRANT reader TO "Mixed Case" WITH INHERIT TRUE GRANTED BY app;
`
	got := PGRolesScript(all, []string{"owner1", "Mixed Case", "app"}, []string{"app"})
	want := `CREATE ROLE "Mixed Case";
ALTER ROLE "Mixed Case" WITH NOSUPERUSER INHERIT NOCREATEROLE NOCREATEDB NOLOGIN NOREPLICATION NOBYPASSRLS;
CREATE ROLE owner1;
ALTER ROLE owner1 WITH NOSUPERUSER INHERIT NOCREATEROLE NOCREATEDB LOGIN NOREPLICATION NOBYPASSRLS PASSWORD 'SCRAM-SHA-256$4096:abc';
ALTER ROLE owner1 SET search_path TO 'shop';
GRANT owner1 TO app WITH INHERIT TRUE;
`
	if got != want {
		t.Fatalf("script =\n%s\nwant\n%s", got, want)
	}
}

func TestPGIdent(t *testing.T) {
	for in, want := range map[string]string{`owner1`: `"owner1"`, `Mixed Case`: `"Mixed Case"`, `x"y`: `"x""y"`, `Up`: `"Up"`, `1a`: `"1a"`} {
		if got := pgIdent(in); got != want {
			t.Errorf("pgIdent(%q) = %s, want %s", in, got, want)
		}
	}
}
