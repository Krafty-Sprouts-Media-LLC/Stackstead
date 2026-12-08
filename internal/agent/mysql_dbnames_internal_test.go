package agent

import (
	"context"
	"io"
	"slices"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1463 item 1: one database whose name Stackstead does not write into
// commands (made from the terminal) is left out and said, and the rest are
// backed up, rather than every backup of the part failing.
func TestMySQLOddDatabaseNamesAreLeftOut(t *testing.T) {
	run := DBExec(func(_ context.Context, _ []string, _ io.Reader, stdout io.Writer) (string, error) {
		_, err := io.WriteString(stdout, "shop\nmy shop\nstats\n-dash\n")
		return "", err
	})
	dbs, left, err := mysqlUserDatabases(context.Background(), run, proto.EngineMariaDB)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dbs, []string{"shop", "stats"}) || !slices.Equal(left, []string{"my shop", "-dash"}) {
		t.Fatalf("dbs %q, left %q", dbs, left)
	}
}
