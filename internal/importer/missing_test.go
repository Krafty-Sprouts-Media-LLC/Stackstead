// Tests for a move into an app naming what Dokploy has that the app does
// not (#440): the variables, by name only, and the schedules, which stop at
// the switch.
package importer

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	dbq "github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// fakeValue is a made-up secret, built at run time so no scanner takes it
// for a real one.
var fakeValue = strings.Join([]string{"sk", "live", "x7Qp2"}, "_")

func reportWithVariables() Report {
	return Report{Items: []Item{
		{Key: "application:a1", Kind: "application", Name: "telema-web", Grade: Comes, Becomes: Becomes{Kind: "app", Vars: []Var{
			{Name: "APP_KEY", Value: "kept"}, {Name: "STRIPE_KEY", Value: fakeValue, Secret: true},
			{Name: "OLD_FLAG", Value: "1"}, {Name: "DATABASE_URL", Value: "postgresql://telema@telema-db/telema"},
		}}},
		{Key: "compose:c1", Kind: "compose", Name: "tools", Grade: Comes, Becomes: Becomes{Kind: "compose", Vars: []Var{
			{Name: "SHARED_URL", Value: "https://x.example"}, {Name: "SMTP_PASSWORD", Value: fakeValue, Secret: true}, {Name: "STRIPE_KEY", Value: fakeValue},
		}}},
		{Key: "variable:a1:VAULT_TOKEN", Kind: "variable", Name: "VAULT_TOKEN", Grade: Stays, Note: "VAULT_TOKEN comes from Dokploy's vault."},
		{Key: "schedule:s1", Kind: "schedule", Name: "Nightly digest", Grade: Note,
			Note:    "A scheduled service on telema-web's image, running php artisan digest at 0 2 * * * UTC.",
			Becomes: Becomes{Kind: "scheduled", Command: "php artisan digest", Schedule: "0 2 * * *"}},
		{Key: "schedule:s2", Kind: "schedule", Name: "Host cleanup", Grade: Stays, Note: "It runs on the Dokploy server itself: docker system prune"},
	}}
}

// setVar sets a variable on the app's production copy: on a part, or for
// the whole environment with part nil. A deleted one (next null) waits for
// the next deploy to go.
func (w *aworld) setVar(t *testing.T, part *uuid.UUID, name string, deleted bool) {
	t.Helper()
	ctx := context.Background()
	var env uuid.UUID
	if err := w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, webID).Scan(&env); err != nil {
		t.Fatal(err)
	}
	var next any = `{"version": 1}`
	if deleted {
		next = nil
	}
	if _, err := w.pool.Exec(ctx, `insert into variables (id, workspace_id, environment_id, service_id, name, next) values ($1, $2, $3, $4, $5, $6::jsonb)`,
		uuid.New(), w.ws, env, part, name, next); err != nil {
		t.Fatal(err)
	}
}

func TestMissingVariables_NamesWhatOnlyDokployHas(t *testing.T) {
	w := newAWorld(t)
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `update projects p set production_env_id = s.environment_id from services s where s.id = $1 and p.id = $2`, webID, w.project); err != nil {
		t.Fatal(err)
	}
	web := webID
	w.setVar(t, &web, "APP_KEY", false)
	w.setVar(t, nil, "SHARED_URL", false)
	w.setVar(t, &web, "OLD_FLAG", true)
	// Stackstead fills DATABASE_URL in for web; the worker's fill fails and
	// is passed over rather than holding the pairing up.
	auto := func(_ context.Context, _ dbq.Querier, s services.Service) (map[string]variables.Automatic, error) {
		switch s.ID {
		case webID:
			return map[string]variables.Automatic{"DATABASE_URL": {Value: "x"}}, nil
		case workerID:
			return nil, errors.New("password unreadable")
		}
		return nil, nil
	}
	got, err := MissingVariables(ctx, w.pool, auto, w.ws, w.project, reportWithVariables())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"STRIPE_KEY", "OLD_FLAG", "SMTP_PASSWORD", "VAULT_TOKEN"}
	if !slices.Equal(got, want) {
		t.Fatalf("missing = %v, want %v", got, want)
	}
	// Without the automatic fill, DATABASE_URL is named too.
	got, _ = MissingVariables(ctx, w.pool, nil, w.ws, w.project, reportWithVariables())
	if !slices.Contains(got, "DATABASE_URL") {
		t.Fatalf("without automatic = %v", got)
	}
	// A Dokploy project with no variables names none.
	if got, _ := MissingVariables(ctx, w.pool, nil, w.ws, w.project, Report{}); got == nil || len(got) != 0 {
		t.Fatalf("no variables = %#v", got)
	}
}

func TestAttach_ReportNamesMissingVariablesAndSchedules(t *testing.T) {
	w := newAWorld(t)
	ctx := context.Background()
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := attachTo(ctx, tx, w.box, w.move, reportWithVariables(), map[string]string{"application:a1": webID.String()}, []string{"STRIPE_KEY", "SMTP_PASSWORD"}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	notes := map[string]string{}
	rows, err := w.pool.Query(ctx, `select key, state, note, becomes::text from import_items where move_id = $1`, w.move.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var key, state, note, becomes string
		if err := rows.Scan(&key, &state, &note, &becomes); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(note, fakeValue) || strings.Contains(becomes, fakeValue) {
			t.Fatalf("%s holds a variable's value: %s %s", key, note, becomes)
		}
		if key == missingKey && state != "stays" {
			t.Fatalf("the missing variables line is %s", state)
		}
		notes[key] = note
	}
	if n := notes[missingKey]; !strings.Contains(n, "Dokploy has STRIPE_KEY, SMTP_PASSWORD, which the app does not.") || !strings.Contains(n, "Their values are not copied") {
		t.Fatalf("missing line = %q", n)
	}
	stops := "It stops at the switch: add it in Stackstead, as a scheduled part or in the app's own scheduler with a check-in."
	if n := notes["schedule:s1"]; n != "It runs php artisan digest at 0 2 * * * UTC on Dokploy. "+stops {
		t.Fatalf("schedule line = %q", n)
	}
	if n := notes["schedule:s2"]; !strings.HasPrefix(n, "It runs on the Dokploy server itself") || !strings.HasSuffix(n, stops) {
		t.Fatalf("host schedule line = %q", n)
	}
	if n := notes["variable:a1:VAULT_TOKEN"]; n != "VAULT_TOKEN comes from Dokploy's vault. The move does not bring it: set it in the app's Variables if it needs it." {
		t.Fatalf("vault line = %q", n)
	}
	if n := notes["compose:c1"]; !strings.HasSuffix(n, "Left behind: the app has its own.") {
		t.Fatalf("stack line = %q", n)
	}
	// Nothing missing: no line.
	m := w.newMove(t)
	if _, err := w.pool.Exec(ctx, `update import_moves set state = 'cancelled' where id = $1`, w.move.ID); err != nil {
		t.Fatal(err)
	}
	tx2, _ := w.pool.Begin(ctx)
	defer func() { _ = tx2.Rollback(ctx) }()
	if err := attachTo(ctx, tx2, w.box, m, reportWithVariables(), nil, nil); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = tx2.QueryRow(ctx, `select count(*) from import_items where move_id = $1 and key = $2`, m.ID, missingKey).Scan(&n)
	if n != 0 {
		t.Fatalf("a missing line with nothing missing")
	}
}
