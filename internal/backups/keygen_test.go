// Backup key generations (#251): every wrap belongs to one generation;
// backups and restic jobs use the workspace's current one; a server that
// joins gets every generation still in use, the earlier one only while
// point-in-time archives need it; and a WAL prefix is read with the key of
// the generation it names.
package backups_test

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
)

// secondGeneration gives the workspace a generation 2 key, wrapped to its
// first server, and makes it current, with generation 1 kept as the
// earlier one until until.
func secondGeneration(t *testing.T, w *world, f *fleet, until time.Time) []byte {
	t.Helper()
	plain := bytes.Repeat([]byte{0x52}, 32)
	wrapped, err := keywrap.Wrap(f.keys[w.server].PublicKey(), plain)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `insert into backup_key_wraps (workspace_id, server_id, generation, wrapped) values ($1, $2, 2, $3)`, w.ws, w.server, wrapped); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `update workspaces set backup_key_generation = 2, backup_key_earlier = 1, backup_key_earlier_until = $2 where id = $1`, w.ws, until); err != nil {
		t.Fatal(err)
	}
	return plain
}

func TestJoiningServerGetsEveryGenerationInUse(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": w.addStorage(t)}); err != nil {
		t.Fatal(err)
	}
	first := f.plain[0]
	second := secondGeneration(t, w, f, time.Now().Add(24*time.Hour))

	if gen, err := backups.KeyGeneration(ctx, w.pool, w.ws); err != nil || gen != 2 {
		t.Fatalf("current generation = %d, %v", gen, err)
	}
	cur, err := d.CurrentWrap(ctx, w.ws, w.server)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := keywrap.Unwrap(f.keys[w.server], cur); !bytes.Equal(got, second) {
		t.Fatal("the current wrap is not generation 2's")
	}

	edge := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, edge, w.ws); err != nil {
		t.Fatal(err)
	}
	f.join(t, w, edge)
	if err := d.ShareKey(ctx); err != nil {
		t.Fatal(err)
	}
	for gen, want := range map[int][]byte{1: first, 2: second} {
		wrapped, err := d.WrappedFor(ctx, w.ws, edge, gen)
		if err != nil {
			t.Fatalf("generation %d: %v", gen, err)
		}
		if got, err := keywrap.Unwrap(f.keys[edge], wrapped); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("generation %d opens to the wrong key", gen)
		}
	}
}

func TestEarlierGenerationNotSharedOnceNoArchiveNeedsIt(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": w.addStorage(t)}); err != nil {
		t.Fatal(err)
	}
	secondGeneration(t, w, f, time.Now().Add(-time.Hour))
	edge := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, edge, w.ws); err != nil {
		t.Fatal(err)
	}
	f.join(t, w, edge)
	if err := d.ShareKey(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := d.WrappedFor(ctx, w.ws, edge, 2); err != nil {
		t.Fatalf("current generation: %v", err)
	}
	if _, err := d.WrappedFor(ctx, w.ws, edge, 1); !errors.Is(err, backups.ErrNoWrap) {
		t.Fatalf("an earlier generation past its date was shared: %v", err)
	}
}

// A storage added after a key change is checked (and set up with restic
// init) with the current key, never the retired one.
func TestStorageCheckUsesTheCurrentGeneration(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": w.addStorage(t)}); err != nil {
		t.Fatal(err)
	}
	second := secondGeneration(t, w, f, time.Now().Add(24*time.Hour))
	before := len(f.sent)
	if _, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": w.addStorage(t)}); err != nil {
		t.Fatal(err)
	}
	for _, j := range f.sent[before:] {
		if j.Backup == nil || len(j.Backup.Wrapped) == 0 {
			continue
		}
		got, err := keywrap.Unwrap(f.keys[w.server], j.Backup.Wrapped)
		if err != nil || !bytes.Equal(got, second) {
			t.Fatalf("%s was sent a key other than the current generation's", j.Kind)
		}
	}
}
