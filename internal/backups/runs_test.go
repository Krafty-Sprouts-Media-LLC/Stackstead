// Tests for what a backup run recorded it saved (Phase 8 rest, task 1).
package backups_test

import (
	"context"
	"reflect"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRunStoresSaved(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	st := w.storage(t, "b2")
	r := backups.Run{WorkspaceID: w.ws, ServiceID: w.app, StorageID: st.ID, ServerID: w.server, Part: "database", Trigger: "manual"}
	if _, err := backups.QueueRun(ctx, w.pool, &r); err != nil {
		t.Fatal(err)
	}
	if err := backups.FinishRun(ctx, w.pool, r.ID, backups.RunSucceeded, "", "abcd1234", 100); err != nil {
		t.Fatal(err)
	}
	if err := backups.SetSaved(ctx, w.pool, r.ID, "tables", 4); err != nil {
		t.Fatal(err)
	}
	got, known, err := backups.SavedOf(ctx, w.pool, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !known || got.Tables != 4 || got.Keys != 0 || got.Files != 0 {
		t.Fatalf("SavedOf = %+v known=%v; want Tables 4, known", got, known)
	}
}

func TestOldRunHasNoSaved(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	st := w.storage(t, "b2")
	r := backups.Run{WorkspaceID: w.ws, ServiceID: w.app, StorageID: st.ID, ServerID: w.server, Part: "database", Trigger: "schedule"}
	if _, err := backups.QueueRun(ctx, w.pool, &r); err != nil {
		t.Fatal(err)
	}
	if err := backups.FinishRun(ctx, w.pool, r.ID, backups.RunSucceeded, "", "abcd1234", 100); err != nil {
		t.Fatal(err)
	}
	got, known, err := backups.SavedOf(ctx, w.pool, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if known || !reflect.DeepEqual(got, proto.BackupSaved{}) {
		t.Fatalf("SavedOf = %+v known=%v; want empty, known=false", got, known)
	}
}
