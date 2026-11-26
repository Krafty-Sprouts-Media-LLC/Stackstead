// Until the disk guard (Phase 9 point-in-time, task 3), a new PostgreSQL
// database does not send its changes; Turn on does that, with a timeline of
// its own (internal/deploys/archive_test.go).
package databases_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestNewDatabaseDoesNotArchiveYet(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	pg := f.db(t, "orders-db", "postgres", "17", nil)
	s, _ := services.Get(ctx, f.pool, admin, f.ws, pg)
	d, _ := databases.Of(s)
	if d.Archive || databases.ArchiveOn(s) || proto.Archives(s.Settings.Command) {
		t.Fatalf("a new database archives before the disk guard: %v", s.Settings.Command)
	}
	rd := f.db(t, "cache", "redis", "8", nil)
	r, _ := services.Get(ctx, f.pool, admin, f.ws, rd)
	if databases.ArchiveOn(r) || proto.Archives(r.Settings.Command) {
		t.Fatal("Redis says it archives")
	}
}

func TestArchiveCommandPerTimeline(t *testing.T) {
	a, b := databases.NewTimeline(), databases.NewTimeline()
	if a == b || !proto.ValidTimeline(a) {
		t.Fatalf("timelines %q %q", a, b)
	}
	cmd := databases.ArchiveCommand(a)
	for _, want := range []string{"archive_mode=on", "archive_command=cp %p " + proto.WALSpoolPath(a) + "/.%f.part && sync " + proto.WALSpoolPath(a) + "/.%f.part && mv -f " + proto.WALSpoolPath(a) + "/.%f.part " + proto.WALSpoolPath(a) + "/%f && sync " + proto.WALSpoolPath(a), "archive_timeout=60s", "shared_preload_libraries=pg_stat_statements"} {
		if !slices.Contains(cmd, want) {
			t.Errorf("command lacks %q", want)
		}
	}
	id := uuid.New()
	if p := databases.WALPrefix(id, a); !strings.HasPrefix(p, "stackstead/wal/"+id.String()+"/") {
		t.Fatalf("prefix %s", p)
	}
	for _, bad := range []string{"", "../x", "A1", strings.Repeat("a", 65), "a/b"} {
		if proto.ValidTimeline(bad) {
			t.Errorf("%q valid", bad)
		}
	}
}
