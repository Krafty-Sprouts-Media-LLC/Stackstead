// A new PostgreSQL database sends its changes from its first start, with a
// timeline of its own (Phase 9 point-in-time, task 3, once the disk guard
// keeps it up); one made before that gets it with Turn on
// (internal/deploys/archive_test.go).
package databases_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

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
	if !d.Archive || !d.Statements || !proto.ValidTimeline(d.Timeline) || !databases.ArchiveOn(s) ||
		!slices.Equal(s.Settings.Command, databases.ArchiveCommand(d.Timeline)) || !databases.StatementsOn(s) {
		t.Fatalf("a new database does not send its changes: %+v %v", d, s.Settings.Command)
	}
	other := f.db(t, "orders-db-2", "postgres", "17", nil)
	o, _ := services.Get(ctx, f.pool, admin, f.ws, other)
	if od, _ := databases.Of(o); od.Timeline == d.Timeline {
		t.Fatal("two databases share a timeline")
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
	for _, want := range []string{"archive_mode=on", "archive_command=cp -p %p " + proto.WALSpoolPath(a) + "/.%f.part && sync " + proto.WALSpoolPath(a) + "/.%f.part && mv -f " + proto.WALSpoolPath(a) + "/.%f.part " + proto.WALSpoolPath(a) + "/%f && sync " + proto.WALSpoolPath(a), "archive_timeout=60s", "shared_preload_libraries=pg_stat_statements"} {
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

// New data gets a new timeline only where the database keeps every change,
// and nothing else in its settings moves.
func TestNewTimelineIn(t *testing.T) {
	old, next := databases.NewTimeline(), databases.NewTimeline()
	cmd, _ := json.Marshal(databases.ArchiveCommand(old))
	raw := []byte(`{"port":5432,"volumes":[{"name":"pgdata","path":"/var/lib/postgresql"}],"command":` + string(cmd) +
		`,"database":{"engine":"postgres","version":"18","archive":true,"statements":true,"timeline":"` + old + `","user":"notes"}}`)
	out, changed, err := databases.NewTimelineIn(raw, next)
	if err != nil || !changed {
		t.Fatalf("changed %v, %v", changed, err)
	}
	var st struct {
		Port     int               `json:"port"`
		Volumes  []json.RawMessage `json:"volumes"`
		Command  []string          `json:"command"`
		Database databases.Settings
	}
	if err := json.Unmarshal(out, &st); err != nil {
		t.Fatal(err)
	}
	if st.Port != 5432 || len(st.Volumes) != 1 || !slices.Equal(st.Command, databases.ArchiveCommand(next)) ||
		st.Database.Timeline != next || !st.Database.Archive || st.Database.User != "notes" || st.Database.Version != "18" {
		t.Fatalf("after = %s", out)
	}
	// The same timeline again is refused: it would share a spool folder.
	if _, _, err := databases.NewTimelineIn(raw, old); err == nil {
		t.Fatal("the same timeline was given again")
	}
	// A database that does not keep its changes, Redis, an app: unchanged.
	for _, in := range []string{
		`{"command":["postgres"],"database":{"engine":"postgres","version":"18"}}`,
		`{"database":{"engine":"redis","version":"8","archive":true,"timeline":"` + old + `"}}`,
		`{"port":3000}`,
		// Says it archives but does not run so: left alone.
		`{"command":["postgres"],"database":{"engine":"postgres","archive":true,"timeline":"` + old + `"}}`,
	} {
		out, changed, err := databases.NewTimelineIn([]byte(in), next)
		if err != nil || changed || string(out) != in {
			t.Fatalf("%s: %s %v %v", in, out, changed, err)
		}
	}
}
