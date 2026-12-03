package secrets

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

// A tally names a row that did not open by its table, read from the query,
// and counts the rest; without a tally nothing is counted.
func TestTallyCountsAndNamesByTable(t *testing.T) {
	note(context.Background(), "select id, x from things", uuid.New(), false) // no tally: nothing happens
	tally := &Tally{}
	ctx := WithTally(context.Background(), tally)
	bad := uuid.New()
	note(ctx, "select id, secret_sealed, false\n\tfrom backup_storages where x", uuid.New(), true)
	note(ctx, "select id, secret_sealed, false\n\tFROM backup_storages where x", bad, false)
	Note(ctx, "variables", uuid.New(), true)
	if tally.Opened != 2 || len(tally.Failed) != 1 || tally.Failed[0] != "backup_storages "+bad.String() {
		t.Fatalf("tally = %+v", tally)
	}
}
