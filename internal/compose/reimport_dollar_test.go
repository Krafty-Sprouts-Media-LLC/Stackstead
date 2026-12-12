// Tests that importing a Compose file again does not call a value "different"
// only because an import before 1.14.1 wrote its $ signs as the file typed
// them (#1832).
package compose_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func notesOf(out map[string]any) string {
	n, _ := out["notes"].([]string)
	return strings.Join(n, "\n")
}

func TestReimport_OldDollarFormIsNotCalledDifferent(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": dollarFile})
	var web uuid.UUID
	if err := f.pool.QueryRow(ctx, `select id from services where environment_id = $1 and name = 'web'`, f.env).Scan(&web); err != nil {
		t.Fatal(err)
	}
	// What an import before 1.14.1 stored: the file's text as typed.
	for k, v := range map[string]string{"PASS": "pa$$word", "BARE": "$SITE_URL", "PLAIN": "other"} {
		if err := variables.ReplaceNext(ctx, f.pool, f.box, f.ws, web, k, v); err != nil {
			t.Fatal(err)
		}
	}
	out := f.must(t, dev, "compose.reimport", map[string]any{"environmentId": f.env, "file": dollarFile})
	notes := notesOf(out)
	for _, k := range []string{"PASS", "BARE"} {
		if strings.Contains(notes, k+" differs in the file") {
			t.Errorf("%s is called different, only because an older import stored its $ signs as typed:\n%s", k, notes)
		}
		if strings.Contains(notes, "means what the file says") {
			t.Errorf("the note says %s means what the file says, but the app gets it as typed:\n%s", k, notes)
		}
		if !strings.Contains(notes, k+" was stored by an import before 1.14.1") || !strings.Contains(notes, "not as Compose reads them") || !strings.Contains(notes, "database") {
			t.Errorf("no note on %s that warns about a database password:\n%s", k, notes)
		}
	}
	// A value that really differs still says so.
	if !strings.Contains(notes, "web: PLAIN differs in the file") {
		t.Errorf("a real difference is not told:\n%s", notes)
	}
}
