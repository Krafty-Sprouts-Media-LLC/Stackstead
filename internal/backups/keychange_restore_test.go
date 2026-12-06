// Going back to a second across a backup key change (#251): before the
// switch, the earlier key's place alone; between the switch and the new
// place's first base backup, the old base and changes, then the new
// place's changes with the new key; after that base, the new place alone.
package backups_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// keySwitched ends notes-db's generation at 12:00 for a key change: it sent
// up to 11:59; the next, written with generation 2, sent up to 14:00 and
// took its first base backup at 13:00.
func (p *pitrWorld) keySwitched(t *testing.T) (uuid.UUID, string, []byte) {
	t.Helper()
	ctx := context.Background()
	var timeline, prefix string
	if err := p.pool.QueryRow(ctx, `update pitr_generations set ended_at = $2, end_reason = 'key', last_sent_at = $3, last_sent_file = '000000010000000000000009'
		where id = $1 returning timeline, prefix`, p.gen, at(12, 0), at(11, 59)).Scan(&timeline, &prefix); err != nil {
		t.Fatal(err)
	}
	g2 := uuid.Must(uuid.NewV7())
	newPrefix := proto.WALPrefixKey(p.db.String(), g2.String(), 2)
	if _, err := p.pool.Exec(ctx, `insert into pitr_generations (id, workspace_id, service_id, storage_id, timeline, prefix,
			start_reason, started_at, last_sent_at, last_ok_at, reported_at, last_sent_file)
		values ($1, $2, $3, $4, $5, $6, 'key', $7, $8, $8, $8, '00000001000000000000000F')`,
		g2, p.ws, p.db, p.st, timeline, newPrefix, at(12, 0), at(14, 0)); err != nil {
		t.Fatal(err)
	}
	p.baseAt(t, g2, at(13, 0), "base_00000001000000000000000C")
	second := bytes.Repeat([]byte{0x52}, 32)
	w, _ := keywrap.Wrap(p.f.keys[p.server].PublicKey(), second)
	if _, err := p.pool.Exec(ctx, `insert into backup_key_wraps (workspace_id, server_id, generation, wrapped) values ($1, $2, 2, $3)`, p.ws, p.server, w); err != nil {
		t.Fatal(err)
	}
	if _, err := p.pool.Exec(ctx, `update workspaces set backup_key_generation = 2, backup_key_earlier = 1 where id = $1`, p.ws); err != nil {
		t.Fatal(err)
	}
	return g2, newPrefix, second
}

func (p *pitrWorld) restoreJobAt(t *testing.T, second time.Time) *proto.BackupJob {
	t.Helper()
	before := len(p.pitrJobs())
	if _, err := p.startPITR(t, map[string]any{"point": "second", "at": second}); err != nil {
		t.Fatal(err)
	}
	jobs := p.pitrJobs()
	if len(jobs) != before+1 {
		t.Fatalf("restore jobs = %d", len(jobs)-before)
	}
	return jobs[len(jobs)-1].Backup
}

func TestRestoreAcrossAKeyChange(t *testing.T) {
	p := newPITRWorld(t)
	oldPrefix := "stackstead/wal/" + p.db.String() + "/" + p.gen.String()
	_, newPrefix, second := p.keySwitched(t)
	first := p.f.plain[0]
	opens := func(w []byte) []byte { k, _ := keywrap.Unwrap(p.f.keys[p.server], w); return k }

	w, err := backups.WindowOf(context.Background(), p.pool, p.ws, p.db, at(15, 0))
	if err != nil || w.From == nil || !w.From.Equal(at(1, 30)) || w.To == nil || !w.To.Equal(at(14, 0)) {
		t.Fatalf("window = %+v, %v", w, err)
	}

	// Before the switch: the earlier key's place alone.
	j := p.restoreJobAt(t, at(10, 0))
	if j.PITR.Prefix != oldPrefix || len(j.PITR.Parts) != 1 || !bytes.Equal(opens(j.PITR.Parts[0].Wrapped), first) {
		t.Fatalf("before the switch: %+v", j.PITR)
	}

	// Between the switch and the new base: the old base, then both places,
	// each with its own key.
	j = p.restoreJobAt(t, at(12, 30))
	if j.PITR.Prefix != oldPrefix || j.PITR.Base != "base_000000010000000000000002" || len(j.PITR.Parts) != 2 ||
		j.PITR.Parts[0].Prefix != oldPrefix || j.PITR.Parts[1].Prefix != newPrefix ||
		!bytes.Equal(opens(j.PITR.Parts[0].Wrapped), first) || !bytes.Equal(opens(j.PITR.Parts[1].Wrapped), second) {
		t.Fatalf("between: %+v", j.PITR)
	}
	if j.PITR.LastFile != "00000001000000000000000C" {
		t.Fatalf("between: last file %q", j.PITR.LastFile)
	}

	// After the new base: the new place alone, with the new key.
	j = p.restoreJobAt(t, at(13, 30))
	if j.PITR.Prefix != newPrefix || j.PITR.Base != "base_00000001000000000000000C" || len(j.PITR.Parts) != 1 ||
		!bytes.Equal(opens(j.PITR.Parts[0].Wrapped), second) || j.PITR.LastFile != "00000001000000000000000F" {
		t.Fatalf("after: %+v", j.PITR)
	}
}

// The place a key change ended is removed only once the window has passed
// the next place's first base backup, never just 7 days after the switch.
func TestKeyEndedGenerationKeptUntilWindowPassesNewBase(t *testing.T) {
	p := newPITRWorld(t)
	g2, _, _ := p.keySwitched(t)
	ctx := context.Background()
	// The new place's base came late: move it to day 20.
	if _, err := p.pool.Exec(ctx, `update pitr_base_backups set finished_at = $2 where generation_id = $1`, g2, time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC)); err != nil {
		t.Fatal(err)
	}
	removed := func() bool {
		var r *time.Time
		_ = p.pool.QueryRow(ctx, `select removed_at from pitr_generations where id = $1`, p.gen).Scan(&r)
		return r != nil
	}
	p.tick(t, time.Date(2026, 11, 25, 0, 0, 0, 0, time.UTC))
	if removed() {
		t.Fatal("removed 8 days after the switch, though the new place's base is only 5 days old")
	}
	p.tick(t, time.Date(2026, 11, 27, 1, 0, 0, 0, time.UTC))
	if !removed() {
		t.Fatal("not removed once the window passed the new base")
	}
}
