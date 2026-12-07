// Tests for a move into an app naming what Dokploy has that the app does
// not (#440): the variables, by name only, and what happens to each of its
// the switch.
package importer

import (
	"context"
	"errors"
	"maps"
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
		{Key: "application:a1", Kind: "application", Name: "telema-web", DokployID: "a1", Grade: Comes, Becomes: Becomes{Kind: "app", Vars: []Var{
			{Name: "APP_KEY", Value: "kept"}, {Name: "STRIPE_KEY", Value: fakeValue, Secret: true},
			{Name: "OLD_FLAG", Value: "1"}, {Name: "DATABASE_URL", Value: "postgresql://telema@telema-db/telema"},
		}}},
		{Key: "application:a2", Kind: "application", Name: "telema-admin", DokployID: "a2", Grade: Comes, Becomes: Becomes{Kind: "app"}},
		{Key: "compose:c1", Kind: "compose", Name: "tools", DokployID: "c1", Grade: Comes, Becomes: Becomes{Kind: "compose", Vars: []Var{
			{Name: "SHARED_URL", Value: "https://x.example"}, {Name: "SMTP_PASSWORD", Value: fakeValue, Secret: true}, {Name: "STRIPE_KEY", Value: fakeValue},
		}}},
		{Key: "variable:a1:VAULT_TOKEN", Kind: "variable", Name: "VAULT_TOKEN", Grade: Stays, Note: "VAULT_TOKEN comes from Dokploy's vault."},
		{Key: "schedule:s1", Kind: "schedule", Name: "Nightly digest", Grade: Note,
			Note:    "A scheduled service on telema-web's image, running php artisan digest at 0 2 * * * UTC.",
			Becomes: Becomes{Kind: "scheduled", Command: "php artisan digest", Schedule: "0 2 * * *", Of: "a1"}},
		{Key: "schedule:s2", Kind: "schedule", Name: "Host cleanup", Grade: Stays, Note: "It runs on the Dokploy server itself: docker system prune"},
		{Key: "schedule:s3", Kind: "schedule", Name: "Tools backup", Grade: Note,
			Becomes: Becomes{Kind: "scheduled", Command: "sh backup.sh", Schedule: "0 3 * * *", Of: "c1"}},
		{Key: "schedule:s4", Kind: "schedule", Name: "Admin report", Grade: Note,
			Becomes: Becomes{Kind: "scheduled", Command: "php artisan report", Schedule: "0 4 * * *", Of: "a2"}},
		{Key: "schedule:s5", Kind: "schedule", Name: "Odd time", Grade: Stays, Note: "Its schedule could not be read: bad cron.", Becomes: Becomes{Of: "a1"}},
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
	// web's schedule fails once web stops on Dokploy, even one whose time
	// could not be read; the server's, the stack's and the unpaired app's keep running.
	fails := "Its runs on Dokploy fail once telema-web stops there at the switch: remove it on Dokploy and add it here, as a scheduled part or in the app's own scheduler with a check-in."
	keeps := "It keeps running on Dokploy: the move does not stop it."
	for key, want := range map[string]string{
		"schedule:s1": "It runs php artisan digest at 0 2 * * * UTC on Dokploy. " + fails,
		"schedule:s2": "It runs on the Dokploy server itself: docker system prune " + keeps,
		"schedule:s3": "It runs sh backup.sh at 0 3 * * * UTC on Dokploy. " + keeps,
		"schedule:s4": "It runs php artisan report at 0 4 * * * UTC on Dokploy. " + keeps,
		"schedule:s5": "Its schedule could not be read: bad cron. " + fails,
	} {
		if notes[key] != want {
			t.Errorf("%s = %q, want %q", key, notes[key], want)
		}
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

// The pairing screen learns which app or stack each schedule runs in.
func TestMatch_SchedulesNameWhatTheyRunIn(t *testing.T) {
	of := map[string]string{}
	for _, p := range Match(reportWithVariables(), telemaParts) {
		if p.ItemKind == "schedule" {
			of[p.ItemKey] = p.Of
		}
	}
	want := map[string]string{"schedule:s1": "application:a1", "schedule:s2": "", "schedule:s3": "compose:c1", "schedule:s4": "application:a2", "schedule:s5": "application:a1"}
	if !maps.Equal(of, want) {
		t.Fatalf("of = %v, want %v", of, want)
	}
}

// A PEM or a JSON pasted without quotes gives no name: its lines are only
// counted, and none of their text reaches the report.
func TestParseEnv_PastedSecretsGiveNoName(t *testing.T) {
	body := strings.Repeat("MIIEvQIBADANBgkqhkiG9w0BAQEFAASC", 2)
	// The PEM's armour is built at run time, so no scanner takes it for a key.
	begin, end := "-----BEGIN "+"PRIVATE KEY-----", "-----END "+"PRIVATE KEY-----"
	pem := begin + `\n` + body + "=="
	text := strings.Join([]string{
		"APP_KEY=base64:abc=",
		"GOOGLE_CREDENTIALS={",
		`  "type": "service_account",`,
		`  "private_key": "` + pem + `",`,
		`  "client_email": "x@y.iam.example"`,
		"}",
		body + "==",
		end,
		"PORT=3000",
	}, "\n")
	names, values, skipped := parseEnv(text)
	if !slices.Equal(names, []string{"APP_KEY", "GOOGLE_CREDENTIALS", "PORT"}) {
		t.Fatalf("names = %q", names)
	}
	if values["APP_KEY"] != "base64:abc=" || skipped != 6 {
		t.Fatalf("APP_KEY = %q, skipped = %d", values["APP_KEY"], skipped)
	}
	rep := Report{Items: []Item{{Key: "application:a1", Kind: "application", Name: "telema-web", DokployID: "a1", Grade: Comes}}}
	rep.Items[0].Becomes.Vars, _ = ResolveVariables("", "", text)
	for _, n := range dokployNames(rep) {
		if strings.Contains(n, "MIIE") || strings.Contains(n, "private_key") || strings.Contains(n, "BEGIN") {
			t.Fatalf("a name holds the pasted secret: %q", n)
		}
	}
	// Stored: the missing line names only real names.
	w := newAWorld(t)
	ctx := context.Background()
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := attachTo(ctx, tx, w.box, w.move, rep, nil, dokployNames(rep)); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := tx.QueryRow(ctx, `select string_agg(note || ' ' || name || ' ' || becomes::text, ' ') from import_items where move_id = $1`, w.move.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "MIIE") || strings.Contains(stored, "BEGIN PRIVATE") || strings.Contains(stored, "private_key") {
		t.Fatalf("the report holds the pasted secret: %s", stored)
	}
	if !strings.Contains(stored, "Dokploy has APP_KEY, GOOGLE_CREDENTIALS, PORT") {
		t.Fatalf("the missing line = %s", stored)
	}
}

// A PEM's last body line ends in one "=", or is short ("Ulg="); either reads
// as NAME= with an empty value. Neither, nor a long line, is a name; real
// empty variables are (#1496 review).
// A PEM's short single-case last line (QUJ=, ab9=) was still read as a name
// (#1498): nothing between a PEM's BEGIN and END is ever a name, whether the
// key starts on its own line or after NAME=.
func TestParseEnv_PEMBlocksGiveNoName(t *testing.T) {
	begin, end := "-----BEGIN "+"CERTIFICATE-----", "-----END "+"CERTIFICATE-----"
	for _, tail := range []string{"QUJ=", "ab9=", "iko=", "Ulg="} {
		for _, first := range []string{"KEY=" + begin, begin} {
			text := strings.Join([]string{"A=1", first, "MIIBkTCB+wIJAKHBfpegPjMCMA0GCSqGSIb3DQEBCwUAMBExDzANBgNVBAMMBnVu", tail, end, "B=", "lower_case=x"}, "\n")
			names, _, _ := parseEnv(text)
			want := []string{"A", "B", "lower_case"}
			if strings.HasPrefix(first, "KEY=") {
				want = []string{"A", "KEY", "B", "lower_case"}
			}
			if !slices.Equal(names, want) {
				t.Fatalf("tail %q, first %q: names = %q, want %q", tail, first[:4], names, want)
			}
		}
	}
	// A whole key on one line, bare or quoted over several lines, hides
	// none of the names after it.
	for _, text := range []string{
		"A=1\n" + begin + "abc" + end + "\nB=2",
		"A=1\nK=\"" + begin + "\nQUJ=\n" + end + "\"\nB=2",
	} {
		names, _, _ := parseEnv(text)
		if names[0] != "A" || names[len(names)-1] != "B" || slices.Contains(names, "QUJ") {
			t.Fatalf("%q: names = %q", text, names)
		}
	}
}

func TestParseEnv_SingleEqualsLinesGiveNoName(t *testing.T) {
	chunk := "qgtzJ6GR3eqoYSW9b9UMvkBp" // mixed case, no + or /
	full := (chunk + chunk + chunk)[:63] + "="
	short := "Ulg="
	long := (chunk + chunk + chunk)[:64] // a whole body line: 64 letters and digits
	upper := strings.Repeat("A", 65)
	begin, end := "-----BEGIN "+"PRIVATE KEY-----", "-----END "+"PRIVATE KEY-----"
	text := strings.Join([]string{
		"APP_DEBUG=",
		"database_url=",
		"PRIV=" + begin,
		strings.Repeat(chunk, 2) + "AbCdEfGhIjKlMnOp",
		full,
		short,
		long + "=",
		upper + "=1",
		end,
		"PORT=3000",
	}, "\n")
	names, _, skipped := parseEnv(text)
	if !slices.Equal(names, []string{"APP_DEBUG", "database_url", "PRIV", "PORT"}) {
		t.Fatalf("names = %q", names)
	}
	if skipped != 6 {
		t.Fatalf("skipped = %d, want 6", skipped)
	}
	rep := Report{Items: []Item{{Key: "application:a1", Kind: "application", Name: "telema-web", DokployID: "a1", Grade: Comes}}}
	rep.Items[0].Becomes.Vars, _ = ResolveVariables("", "", text)
	w := newAWorld(t)
	ctx := context.Background()
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := attachTo(ctx, tx, w.box, w.move, rep, nil, dokployNames(rep)); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := tx.QueryRow(ctx, `select string_agg(note || ' ' || name || ' ' || becomes::text, ' ') from import_items where move_id = $1`, w.move.ID).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{chunk[:12], "Ulg", "AAAAAAAA"} {
		if strings.Contains(stored, part) {
			t.Fatalf("the report holds %q: %s", part, stored)
		}
	}
	if !strings.Contains(stored, "Dokploy has APP_DEBUG, database_url, PRIV, PORT") {
		t.Fatalf("the missing line = %s", stored)
	}
}
