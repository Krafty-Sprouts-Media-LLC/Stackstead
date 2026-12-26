package backups

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
)

// #2328: an upgrade that cannot read every app to stop does not go on.
func TestAppsToStopAreAllOrAnError(t *testing.T) {
	q := &dbtest.Cut{Querier: dbtest.New(t), Of: "database_links"}
	if _, _, err := runningApps(context.Background(), q, uuid.New()); !q.Hit || !errors.Is(err, dbtest.ErrCut) {
		t.Fatalf("asked %v: %v", q.Hit, err)
	}
}
