// Tests that the backups guide says where a Bitnami MariaDB or MySQL part's
// dump is written (#1441 item 7). Bitnami keeps its databases in a data
// folder inside the mounted volume, and the dump goes beside that folder,
// one level up; a guide that names only /var/lib/mysql leaves a reader of a
// Bitnami restore looking in the wrong place.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBackupsGuideSaysWhereBitnamiDumpIs(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "docs", "site", "src", "content", "docs", "backups.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "**MySQL and MariaDB run as an app part**")
	if !ok {
		t.Fatal("backups.md lost its MySQL app part paragraph")
	}
	sec, _, _ := strings.Cut(rest, "**PostgreSQL run as an app part**")
	for _, want := range []string{"Bitnami", "/bitnami/mariadb", "beside `data`"} {
		if !strings.Contains(sec, want) {
			t.Errorf("the MySQL app part section does not mention %q", want)
		}
	}
}
