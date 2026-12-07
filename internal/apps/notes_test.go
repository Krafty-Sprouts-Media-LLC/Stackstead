// Tests for the Stackstead way after an app was added (#738): a To do or an
// exception added by a developer, never by a viewer or for another
// workspace's app; an exception moved to the Stackstead way becomes a To do;
// Activity says each.
package apps_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (w *oworld) said(t *testing.T, like string) int {
	t.Helper()
	var n int
	if err := w.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and summary like $2`, w.ws, like).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestNotesAddKeepAndMove(t *testing.T) {
	w := newOWorld(t)
	viewer := actions.Actor{Kind: actions.ActorPerson, Label: "v", Role: tenancy.RoleViewer}
	if _, err := w.try(viewer, "app.note_add", map[string]any{"projectId": w.project, "kind": "todo", "text": "x"}); err == nil {
		t.Fatal("a viewer added a To do")
	}
	w.do(t, dev, "app.note_add", map[string]any{"projectId": w.project, "kind": "todo", "text": "  Read  REDIS_URL\n instead of its own host "})
	w.do(t, dev, "app.note_add", map[string]any{"projectId": w.project, "kind": "exception", "text": "Backs up its own files in the app (spatie/laravel-backup)"})
	if _, err := w.try(dev, "app.note_add", map[string]any{"projectId": w.project, "kind": "exception", "text": "Backs up its own files in the app (spatie/laravel-backup)"}); err == nil ||
		!strings.Contains(err.Error(), "already has") {
		t.Fatalf("the same exception twice = %v", err)
	}
	for _, bad := range []map[string]any{
		{"projectId": w.project, "kind": "todo", "text": "  "},
		{"projectId": w.project, "kind": "note", "text": "x"},
		{"projectId": w.project, "kind": "todo", "text": strings.Repeat("a", 301)},
		{"projectId": uuid.New(), "kind": "todo", "text": "x"},
	} {
		if _, err := w.try(dev, "app.note_add", bad); err == nil {
			t.Fatalf("added %v", bad)
		}
	}
	notes, _ := apps.Notes(context.Background(), w.pool, w.ws, w.project)
	if len(notes) != 2 || notes[0].Kind != "todo" || notes[0].Text != "Read REDIS_URL instead of its own host" || notes[1].Kind != "exception" {
		t.Fatalf("notes = %+v", notes)
	}
	if w.said(t, "Added a To do to Telema: Read REDIS_URL%") != 1 || w.said(t, "Kept an exception on Telema: Backs up its own files%") != 1 {
		t.Fatal("Activity does not say what was added")
	}
	// Moved to the Stackstead way: it is a To do, not done, and no longer an exception.
	if _, err := w.try(viewer, "app.note_move", map[string]any{"id": notes[1].ID}); err == nil {
		t.Fatal("a viewer moved it")
	}
	w.do(t, dev, "app.note_move", map[string]any{"id": notes[1].ID})
	notes, _ = apps.Notes(context.Background(), w.pool, w.ws, w.project)
	if notes[1].Kind != "todo" || notes[1].DoneAt != nil {
		t.Fatalf("after Move = %+v", notes[1])
	}
	if w.said(t, "Moved Telema's exception to the Stackstead way, now a To do: Backs up%") != 1 {
		t.Fatal("Activity does not say it moved")
	}
	// A To do is not an exception to move, and a second move finds nothing.
	if _, err := w.try(dev, "app.note_move", map[string]any{"id": notes[1].ID}); err == nil {
		t.Fatal("moved a To do")
	}
	// The new To do ticks like one made with the app.
	w.do(t, dev, "app.note_done", map[string]any{"id": notes[0].ID, "done": true})
}
