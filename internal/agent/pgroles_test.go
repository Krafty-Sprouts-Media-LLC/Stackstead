package agent

import (
	"errors"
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
GRANT "owner1" TO "app" WITH INHERIT TRUE;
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

// A role name or line that would carry more SQL than pg_dumpall writes is
// left out: the script runs as the database's main user (#808 review).
func TestPGRolesScriptKeepsOnlyWhatPGDumpallWrites(t *testing.T) {
	// A name with a line break could put a whole line of its own choosing
	// in: that statement is left out, line by line inside it (#1268), and
	// the rest is kept.
	evil := "CREATE ROLE \"z\nALTER ROLE helper WITH SUPERUSER LOGIN PASSWORD 'x';\n--\";\n" +
		"ALTER ROLE helper WITH LOGIN PASSWORD 'SCRAM-SHA-256$4096:a+b/c=$d:e';\n"
	if got := PGRolesScript(evil, []string{"helper", "z"}, []string{"app"}); got != "ALTER ROLE helper WITH LOGIN PASSWORD 'SCRAM-SHA-256$4096:a+b/c=$d:e';\n" {
		t.Fatalf("script with a line break inside a name =\n%s\nwant only the line after it", got)
	}
	all := "ALTER ROLE helper WITH SUPERUSER LOGIN PASSWORD 'x'; ALTER ROLE app PASSWORD 'y';\n" +
		"ALTER ROLE helper WITH LOGIN PASSWORD 'SCRAM-SHA-256$4096:a+b/c=$d:e';\n" +
		"ALTER ROLE helper SET search_path TO 'a''b'; DROP TABLE x;\n" +
		"ALTER ROLE helper SET search_path TO 'a''b', public;\n" +
		"ALTER ROLE helper WITH VALID UNTIL '2027-01-01 00:00:00+00' CONNECTION LIMIT 5;\n" +
		"GRANT helper TO app WITH ADMIN OPTION; ALTER ROLE app SUPERUSER;\n" +
		"GRANT helper TO app WITH ADMIN TRUE, INHERIT FALSE GRANTED BY app;\n" +
		"ALTER ROLE helper SET search_path TO 'a\\', ';DROP ROLE y;--';\n" +
		"ALTER ROLE helper SET x TO $q$, 'a$q$;DROP ROLE y;--';\n" +
		"GRANT app TO helper WITH ADMIN OPTION, INHERIT TRUE GRANTED BY app;\n"
	got := PGRolesScript(all, []string{"helper"}, []string{"app"})
	want := "ALTER ROLE helper WITH LOGIN PASSWORD 'SCRAM-SHA-256$4096:a+b/c=$d:e';\n" +
		"ALTER ROLE helper SET search_path TO 'a''b', public;\n" +
		"ALTER ROLE helper WITH VALID UNTIL '2027-01-01 00:00:00+00' CONNECTION LIMIT 5;\n" +
		"GRANT \"helper\" TO \"app\" WITH ADMIN TRUE, INHERIT FALSE;\n" +
		"GRANT \"app\" TO \"helper\" WITH ADMIN OPTION, INHERIT TRUE;\n"
	if got != want {
		t.Fatalf("script =\n%s\nwant\n%s", got, want)
	}
	if names := PGRoleNames(strings.NewReader("ALTER TABLE t OWNER TO \"a\nb\";\nALTER TABLE u OWNER TO ok;\n")); strings.Join(names, ",") != "ok" {
		t.Fatalf("names = %q, want only ok (a name with a line break is left out)", names)
	}
}

// A load is tried again without owners only when it failed over one.
func TestOwnersError(t *testing.T) {
	err := errors.New("exit status 1")
	for stderr, want := range map[string]bool{
		`ERROR:  role "owner1" does not exist`:                   true,
		`ERROR:  must be able to SET ROLE "owner1"`:              true,
		`ERROR:  permission denied for schema public`:            true,
		`ERROR:  could not extend file: No space left on device`: false,
		`ERROR:  relation "items" already exists`:                false,
	} {
		if got := ownersError(stderr, err); got != want {
			t.Errorf("%q: %v, want %v", stderr, got, want)
		}
	}
	if ownersError(`role "x" does not exist`, nil) {
		t.Error("no error is no owners error")
	}
}

// A role only a row security policy names is made too.
func TestPGRoleNamesReadsPolicies(t *testing.T) {
	got := PGRoleNames(strings.NewReader("CREATE POLICY own_rows ON public.items FOR SELECT TO reader, \"Mixed Case\" USING ((owner = CURRENT_USER));\n"))
	if strings.Join(got, ",") != "Mixed Case,reader" {
		t.Fatalf("names = %q", got)
	}
}

// A role comment with a line break (#1268) leaves the other roles' lines as
// they are; nothing inside a value spanning lines is ever read as a line of
// its own, in a plain or an E” string.
func TestPGRolesScriptKeepsRolesBesideMultiLineValues(t *testing.T) {
	all := "CREATE ROLE helper;\n" +
		"ALTER ROLE helper WITH NOSUPERUSER INHERIT LOGIN PASSWORD 'SCRAM-SHA-256$4096:a+b/c=$d:e';\n" +
		"COMMENT ON ROLE helper IS 'line one\nALTER ROLE helper WITH SUPERUSER;\nline two';\n" +
		"COMMENT ON ROLE helper IS E'it\\'s\nALTER ROLE helper WITH SUPERUSER;\n';\n" +
		"CREATE ROLE reader;\n" +
		"GRANT reader TO helper;\n"
	got := PGRolesScript(all, []string{"helper", "reader"}, []string{"app"})
	want := "CREATE ROLE helper;\n" +
		"ALTER ROLE helper WITH NOSUPERUSER INHERIT LOGIN PASSWORD 'SCRAM-SHA-256$4096:a+b/c=$d:e';\n" +
		"CREATE ROLE reader;\n" +
		"GRANT \"reader\" TO \"helper\";\n"
	if got != want {
		t.Fatalf("script =\n%s\nwant\n%s", got, want)
	}
	// A quote never closed: nothing is copied.
	if got := PGRolesScript("CREATE ROLE helper;\nCOMMENT ON ROLE helper IS 'open\n", []string{"helper"}, nil); got != "" {
		t.Fatalf("script with an open quote = %q, want none", got)
	}
}
