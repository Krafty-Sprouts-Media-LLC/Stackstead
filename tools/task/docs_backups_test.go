// Tests that the backups guide tells the truth about loading a PostgreSQL
// app part's dump by hand (#1561 items 4 and 7). A plain dump of a
// TimescaleDB database needs timescaledb_pre_restore() and
// timescaledb_post_restore(), and a dump from a recent minor version starts
// with \restrict lines that an older psql cannot read; a guide that says
// only "load the dump" sends a reader into errors with the backup at risk.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// pgPartSection returns the guide's text about a PostgreSQL app part.
func pgPartSection(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "site", "src", "content", "docs", "backups.md"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	_, rest, ok := strings.Cut(s, "**PostgreSQL run as an app part**")
	if !ok {
		t.Fatal("backups.md lost its PostgreSQL app part paragraph")
	}
	sec, _, _ := strings.Cut(rest, "**MariaDB and MySQL databases Stackstead runs**")
	return sec
}

// Only the function names and key terms are pinned, not whole sentences.
// The order was tried on a real timescale/timescaledb image: the steps run in
// the app's own database, created first, as one session or separate ones.
func TestBackupsGuideSaysTimescaleNeedsRestoreSteps(t *testing.T) {
	sec := pgPartSection(t)
	for _, want := range []string{"TimescaleDB, a PostgreSQL add-on", "timescaledb_pre_restore()", "timescaledb_post_restore()", "CREATE DATABASE", `\connect`, "same version"} {
		if !strings.Contains(sec, want) {
			t.Errorf("the PostgreSQL app part section does not mention %q", want)
		}
	}
}

func TestBackupsGuideWarnsOfRestrictLines(t *testing.T) {
	sec := pgPartSection(t)
	if !strings.Contains(sec, `\restrict`) || !strings.Contains(sec, "older `psql`") {
		t.Error(`the PostgreSQL app part section does not warn that a recent dump begins with \restrict and an older psql prints errors`)
	}
}
