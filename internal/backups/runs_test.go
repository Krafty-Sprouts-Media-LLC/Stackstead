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

// The runs list says what a backup holds, not only what it added (#1947).
func TestRunsListSourceBytes(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	st := w.storage(t, "b2")
	mk := func(part string, source *int64) {
		r := backups.Run{WorkspaceID: w.ws, ServiceID: w.app, StorageID: st.ID, ServerID: w.server, Part: part, Trigger: "schedule"}
		if _, err := backups.QueueRun(ctx, w.pool, &r); err != nil {
			t.Fatal(err)
		}
		if err := backups.FinishRun(ctx, w.pool, r.ID, backups.RunSucceeded, "", "abcd1234", 2048); err != nil {
			t.Fatal(err)
		}
		if source != nil {
			if err := backups.SetSourceBytes(ctx, w.pool, r.ID, *source); err != nil {
				t.Fatal(err)
			}
		}
	}
	n := int64(412 << 20)
	mk("database", &n)
	mk("volumes", nil)
	runs, err := backups.Runs(ctx, w.pool, w.ws, backups.RunFilter{ServiceID: &w.app})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]*int64{}
	for _, r := range runs {
		got[r.Part] = r.SourceBytes
	}
	if got["database"] == nil || *got["database"] != n {
		t.Fatalf("database run SourceBytes = %v; want %d", got["database"], n)
	}
	if got["volumes"] != nil {
		t.Fatalf("a run that never recorded its size has SourceBytes %d; want null", *got["volumes"])
	}
}
