// Migration numbers: goose refuses to start when two files share a version,
// which happens when two branches each take the next free number and both
// merge. This test catches it without a database.
package db

import (
	"io/fs"
	"strconv"
	"strings"
	"testing"
)

func TestMigrationVersionsAreUnique(t *testing.T) {
	files, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) == 0 {
		t.Fatal("no migrations embedded")
	}
	seen := map[int]string{}
	for _, f := range files {
		base := strings.TrimPrefix(f, "migrations/")
		num, _, ok := strings.Cut(base, "_")
		if !ok {
			t.Errorf("%s: name has no version prefix", base)
			continue
		}
		v, err := strconv.Atoi(num)
		if err != nil {
			t.Errorf("%s: version %q is not a number", base, num)
			continue
		}
		if other, dup := seen[v]; dup {
			t.Errorf("migration version %d is used twice: %s and %s; renumber the newer one to the next free number", v, other, base)
		}
		seen[v] = base
	}
}
