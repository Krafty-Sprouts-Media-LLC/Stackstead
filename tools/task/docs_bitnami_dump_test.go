// Tests that the backups guide names the data folders a database part's
// dump is written in, the same ones the backup looks for (#1441 item 7,
// #1607 item 2). The folders come from internal/backups, so the guide and
// the code cannot drift apart: a folder added to the code must be named in
// its section, and a folder the section names must be one the code uses.
package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
)

// dataFolders are the data folders a guide section names in backticks.
func dataFolders(sec string) []string {
	var out []string
	for _, m := range regexp.MustCompile("`(/(?:var/lib|bitnami|home/postgres)[^`]*)`").FindAllStringSubmatch(sec, -1) {
		if !slices.Contains(out, m[1]) {
			out = append(out, m[1])
		}
	}
	return out
}

func TestBackupsGuideNamesTheDumpDataFolders(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "site", "src", "content", "docs", "backups.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "**MySQL and MariaDB run as an app part**")
	if !ok {
		t.Fatal("backups.md lost its MySQL app part paragraph")
	}
	mysqlSec, rest, ok := strings.Cut(rest, "**PostgreSQL run as an app part**")
	if !ok {
		t.Fatal("backups.md lost its PostgreSQL app part paragraph")
	}
	pgSec, rest, ok := strings.Cut(rest, "**ClickHouse run as an app part**")
	if !ok {
		t.Fatal("backups.md lost its ClickHouse app part paragraph")
	}
	chSec, _, _ := strings.Cut(rest, "**MariaDB and MySQL databases Stackstead runs**")
	mysql, pg, ch := backups.DumpDataPaths()
	for name, c := range map[string]struct {
		sec  string
		want []string
	}{"MySQL and MariaDB": {mysqlSec, mysql}, "PostgreSQL": {pgSec, pg}, "ClickHouse": {chSec, ch}} {
		got := dataFolders(c.sec)
		for _, p := range c.want {
			if !slices.Contains(got, p) {
				t.Errorf("the %s section does not name %s, which the backup dumps from", name, p)
			}
		}
		for _, p := range got {
			if !slices.Contains(c.want, p) && !strings.HasSuffix(p, "/data") {
				t.Errorf("the %s section names %s, which the backup does not look in", name, p)
			}
		}
	}
	// Bitnami keeps its databases in a data folder one level down, and the
	// dump is written beside it.
	if !strings.Contains(mysqlSec, "beside `data`") {
		t.Error("the MySQL section does not say a Bitnami dump is beside `data`")
	}
}
