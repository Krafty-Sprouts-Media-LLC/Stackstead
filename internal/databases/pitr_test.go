// New PostgreSQL databases send each change off the server from their first
// start, under a generation of their own; Redis and older databases do not.
package databases_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestNewDatabaseArchives(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	pg := f.db(t, "orders-db", "postgres", "17", nil)
	s, _ := services.Get(ctx, f.pool, admin, f.ws, pg)
	d, _ := databases.Of(s)
	if !d.Archive || !proto.ValidTimeline(d.Timeline) || !slices.Equal(s.Settings.Command, databases.ArchiveCommand(d.Timeline)) || !databases.ArchiveOn(s) {
		t.Fatalf("new PostgreSQL: archive %v, timeline %q, command %v", d.Archive, d.Timeline, s.Settings.Command)
	}
	for _, want := range []string{"archive_mode=on", "archive_command=. " + proto.WALGEnvFile(d.Timeline) + " && wal-g wal-push %p", "archive_timeout=60s"} {
		if !slices.Contains(s.Settings.Command, want) {
			t.Errorf("command lacks %q", want)
		}
	}
	if p := databases.WALPrefix(pg, d.Timeline); !strings.HasPrefix(p, "stackstead/wal/"+pg.String()+"/") {
		t.Fatalf("prefix %s", p)
	}
	// Each database has its own generation.
	other := f.db(t, "other-db", "postgres", "17", nil)
	o, _ := services.Get(ctx, f.pool, admin, f.ws, other)
	od, _ := databases.Of(o)
	if od.Timeline == d.Timeline {
		t.Fatal("two databases share a timeline")
	}
	rd := f.db(t, "cache", "redis", "8", nil)
	r, _ := services.Get(ctx, f.pool, admin, f.ws, rd)
	if databases.ArchiveOn(r) || proto.Archives(r.Settings.Command) {
		t.Fatal("Redis says it archives")
	}
	// A database made before this: off.
	_, _ = f.pool.Exec(ctx, `update services set settings = (settings - 'command') #- '{database,archive}' where id = $1`, pg)
	s, _ = services.Get(ctx, f.pool, admin, f.ws, pg)
	if databases.ArchiveOn(s) {
		t.Fatal("an older database says it archives")
	}
}
