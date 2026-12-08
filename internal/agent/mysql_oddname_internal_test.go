package agent

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1463 item 1 (owner 2026-12-08): an odd database name is not allowed:
// the backup is refused, naming it, saying every database waits, and how
// to rename it. Leaving it out would make a restore delete it.
func TestMySQLOddDatabaseNameRefusesWithTheWayOut(t *testing.T) {
	run := DBExec(func(_ context.Context, _ []string, _ io.Reader, stdout io.Writer) (string, error) {
		_, err := io.WriteString(stdout, "shop\nmy shop\n")
		return "", err
	})
	_, err := mysqlUserDatabases(context.Background(), run, proto.EngineMariaDB)
	var odd errOddDatabase
	if !errors.As(err, &odd) || odd.name != "my shop" {
		t.Fatalf("err = %v", err)
	}
	for _, want := range []string{`"my shop"`, "No database of this part is backed up until it is renamed or removed", "--routines --triggers --events", "only then drop the old one"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("message lacks %q: %s", want, err)
		}
	}
}
