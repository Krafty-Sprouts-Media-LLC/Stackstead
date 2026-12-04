package backups_test

import (
	"errors"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
)

// Errors from pg_restore, PostgreSQL and the bucket can quote a row of the
// backed-up database: Quiet keeps what failed (tables, constraints) and
// hides every value (#1316). The inputs are what PostgreSQL 16 really says.
func TestQuietKeepsNoRowData(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"pg_restore: error: COPY failed for table \"people\": ERROR:  invalid input syntax for type integer: \"alice@example.com\"\nCONTEXT:  COPY people, line 3: \"3\talice@example.com\tsecret\"",
			`pg_restore: error: COPY failed for table "people": ERROR:  invalid input syntax for type integer: "…"`},
		// A value with quotes inside: PostgreSQL does not escape them.
		{`ERROR:  invalid input syntax for type integer: "x"alice@example.com"y"`, `ERROR:  invalid input syntax for type integer: "…"`},
		// A value with a newline: its quote is never closed on the first line.
		{"ERROR:  invalid input syntax for type integer: \"alice@example.com\nsecond\"", `ERROR:  invalid input syntax for type integer: "…"`},
		{"ERROR: duplicate key value violates unique constraint \"people_email_key\" (SQLSTATE 23505)\nDETAIL: Key (email)=(bob@example.com) already exists.",
			`ERROR: duplicate key value violates unique constraint "people_email_key" (SQLSTATE 23505)`},
		{"Key (email)=(bob@example.com) already exists", "Key (…)=(…) already exists"},
		{"Key (lower(email))=(alice@example.com) already exists", "Key (…)=(…) already exists"},
		{"Key (email)=(bob (work)@x) already exists", "Key (…)=(…) already exists"},
		{"new row violates check constraint \"c\": Failing row contains (3, alice@example.com, secret).", `new row violates check constraint "c": Failing row contains (…)`},
		{`invalid byte sequence for encoding "UTF8": 0xe9 0x6c`, `invalid byte sequence for encoding "UTF8": 0x…`},
		{`ERROR: relation "people" already exists`, `ERROR: relation "people" already exists`},
		{`bad JSON {"email":"a@b.c","n":4242}`, `bad JSON {"…"`},
		// An apostrophe is not a quote.
		{"could not list the backups (check the storage's access keys and the kit): Fatal: unable to open 'alice@example.com'",
			"could not list the backups (check the storage's access keys and the kit): Fatal: unable to open '…'"},
		{"The specified key 'stackstead/w/people.csv' does not exist", "The specified key '…'"},
		// Translated messages quote with other marks (the server's locale).
		{"ERROR:  ungültige Eingabesyntax für Typ integer: »alice@example.com«", "ERROR:  ungültige Eingabesyntax für Typ integer: «…»"},
		{"ERREUR:  syntaxe en entrée invalide pour le type integer : « alice@example.com »", "ERREUR:  syntaxe en entrée invalide pour le type integer : «…»"},
		{"ERROR: for type integer: “alice”", "ERROR: for type integer: «…»"},
		{"für Typ integer: ‚alice‘", "für Typ integer: «…»"},
		{"plain error", "plain error"},
	} {
		if got := backups.Quiet(errors.New(c.in)); got != c.want {
			t.Errorf("Quiet(%q)\n got %q\nwant %q", c.in, got, c.want)
		}
	}
	if backups.Quiet(nil) != "" {
		t.Error("nil")
	}
}

// pg_restore says where it was before what failed: the error comes first,
// so the first line Quiet keeps names the table (#1316).
func TestErrorFirstNamesTheTable(t *testing.T) {
	out := "pg_restore: while PROCESSING TOC:\npg_restore: from TOC entry 3401; 0 16390 TABLE DATA people stackstead\npg_restore: error: COPY failed for table \"people\": ERROR:  invalid input syntax for type integer: \"alice@example.com\"\nCONTEXT:  COPY people, line 1"
	got := backups.Quiet(errors.New(backups.ErrorFirst(out)))
	if want := `pg_restore: error: COPY failed for table "people": ERROR:  invalid input syntax for type integer: "…"`; got != want {
		t.Fatalf("got %q\nwant %q", got, want)
	}
	// A server's notice saying "error:" is not moved up.
	if got := backups.ErrorFirst("NOTICE:  error: alice@example.com\npg_restore: error: could not execute query"); got != "pg_restore: error: could not execute query\nNOTICE:  error: alice@example.com" {
		t.Fatalf("got %q", got)
	}
	if backups.ErrorFirst("no error line") != "no error line" {
		t.Fatal("changed a message with no error line")
	}
}
