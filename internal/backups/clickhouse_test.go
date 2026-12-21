package backups_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #715: a restored ClickHouse copy has every table its backup had, with the
// same rows; a table the backup holds no count of (Memory) must be there,
// its rows not compared; tables only in the copy are not a difference.
func TestRowsDiffer(t *testing.T) {
	saved := &proto.BackupSaved{Rows: []proto.TableRows{
		{Database: "app", Table: "visits", Rows: 100, Counted: true},
		{Database: "app", Table: "empty", Rows: 0, Counted: true},
		{Database: "app", Table: "mem", Counted: false},
	}}
	same := []proto.TableRows{
		{Database: "app", Table: "visits", Rows: 100, Counted: true},
		{Database: "app", Table: "empty", Counted: true},
		{Database: "app", Table: "mem", Rows: 0},
		{Database: "app", Table: "new", Rows: 5, Counted: true},
	}
	if why := backups.RowsDiffer(same, saved); why != "" {
		t.Fatalf("same = %q", why)
	}
	if why := backups.RowsDiffer(same[:3], &proto.BackupSaved{}); why != "" {
		t.Fatalf("a backup with no counts = %q", why)
	}
	fewer := []proto.TableRows{{Database: "app", Table: "visits", Rows: 99, Counted: true}, same[1], same[2]}
	if why := backups.RowsDiffer(fewer, saved); !strings.Contains(why, "app.visits has 99 rows; its backup had 100") {
		t.Fatalf("fewer rows = %q", why)
	}
	if why := backups.RowsDiffer(same[:2], saved); !strings.Contains(why, "the table app.mem is missing") {
		t.Fatalf("a missing Memory table = %q", why)
	}
}
