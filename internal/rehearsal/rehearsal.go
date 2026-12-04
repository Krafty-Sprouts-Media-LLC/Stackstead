// Package rehearsal checks a rehearsed rebuild of the control server
// (#1307, docs/decisions/0014-rehearse-a-rebuild.md): on a spare machine,
// Stackstead's own backup is restored into a database that no control
// server serves, and these checks say whether the rebuild would work. They
// only read the restored database and list the backup buckets; nothing here
// writes outside the spare machine.
package rehearsal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/controlsecrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// MarkerName is the file in the data folder that says this machine holds a
// rehearsal: serve refuses to start while it is there.
const MarkerName = "rehearsal.json"

// Mark writes the marker into dataDir (made if missing). It is written before
// anything is restored.
func Mark(dataDir string, at time.Time) error {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return err
	}
	b, _ := json.Marshal(map[string]any{"rehearsal": true, "startedAt": at.UTC()})
	return os.WriteFile(filepath.Join(dataDir, MarkerName), append(b, '\n'), 0o600)
}

// Marked reports whether dataDir holds a rehearsal. A marker that cannot be
// looked at counts as there: serve then refuses rather than guess.
func Marked(dataDir string) bool {
	_, err := os.Lstat(filepath.Join(dataDir, MarkerName))
	return !errors.Is(err, fs.ErrNotExist)
}

// Line is one check of the report: passed or failed, with its numbers, and
// notes under it (what did not open, which points are missing).
type Line struct {
	Name  string
	OK    bool
	Text  string
	Notes []string
}

// Step is how long one part of the rehearsal took.
type Step struct {
	Name string
	Took time.Duration
}

// Report is what the owner keeps.
type Report struct {
	Made    time.Time
	Host    string
	Version string // the version that rehearsed
	Lines   []Line
	Steps   []Step
}

// Add puts checks on the report.
func (r *Report) Add(l ...Line) { r.Lines = append(r.Lines, l...) }

// Timed records how long a step took.
func (r *Report) Timed(name string, took time.Duration) {
	r.Steps = append(r.Steps, Step{Name: name, Took: took})
}

// Failed is how many checks failed.
func (r *Report) Failed() int {
	n := 0
	for _, l := range r.Lines {
		if !l.OK {
			n++
		}
	}
	return n
}

// Text is the report as kept and printed. It ends with "Passed" or
// "Failed: N checks".
func (r *Report) Text() string {
	var b strings.Builder
	b.WriteString("Stackstead: rehearsal of a control-server rebuild\n")
	fmt.Fprintf(&b, "Made %s with %s", r.Made.UTC().Format("2006-01-02 15:04 UTC"), r.Version)
	if r.Host != "" {
		fmt.Fprintf(&b, " on %s", r.Host)
	}
	b.WriteString(". Nothing outside this machine was changed.\n\n")
	for _, l := range r.Lines {
		mark := "passed"
		if !l.OK {
			mark = "FAILED"
		}
		fmt.Fprintf(&b, "[%s] %s: %s\n", mark, l.Name, l.Text)
		for _, n := range l.Notes {
			fmt.Fprintf(&b, "         %s\n", n)
		}
	}
	if len(r.Steps) > 0 {
		var total time.Duration
		parts := make([]string, 0, len(r.Steps))
		for _, s := range r.Steps {
			total += s.Took
			parts = append(parts, fmt.Sprintf("%s %s", s.Name, round(s.Took)))
		}
		fmt.Fprintf(&b, "\nHow long it took: %s (%s)\n", round(total), strings.Join(parts, ", "))
	}
	b.WriteString("\n")
	switch n := r.Failed(); n {
	case 0:
		b.WriteString("Passed\n")
	case 1:
		b.WriteString("Failed: 1 check\n")
	default:
		fmt.Fprintf(&b, "Failed: %d checks\n", n)
	}
	return b.String()
}

func round(d time.Duration) time.Duration {
	if d < time.Second {
		return d.Round(time.Millisecond)
	}
	return d.Round(time.Second)
}

// count says n things, in words: "1 workspace", "1,204 restore points".
func count(n int64, one, many string) string {
	word := many
	if n == 1 {
		word = one
	}
	return grouped(n) + " " + word
}

func grouped(n int64) string {
	s := fmt.Sprint(n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Counts is what the restored database holds.
func Counts(ctx context.Context, q db.Querier) Line {
	var ws, apps, parts, secret, vars, servers, storages, policies, points int64
	err := q.QueryRow(ctx, `select
		(select count(*) from workspaces),
		(select count(*) from projects),
		(select count(*) from services where restore_of is null),
		(select count(*) from variables where coalesce((coalesce(next, live)->>'secret')::boolean, false)),
		(select count(*) from variables),
		(select count(*) from servers),
		(select count(*) from backup_storages where workspace_id is not null),
		(select count(*) from backup_policies),
		(select count(*) from backup_runs where workspace_id is not null and status = 'succeeded' and snapshot_id <> '')
			+ (select count(*) from deleted_app_points where snapshot_id <> '')`).
		Scan(&ws, &apps, &parts, &secret, &vars, &servers, &storages, &policies, &points)
	if err != nil {
		return Line{Name: "Counts", Text: "could not be read from the restored database: " + Quiet(err)}
	}
	return Line{Name: "Counts", OK: true, Text: strings.Join([]string{
		count(ws, "workspace", "workspaces"), count(apps, "app", "apps"), count(parts, "part", "parts"),
		fmt.Sprintf("%s (%s secret, %s plain)", count(vars, "variable", "variables"), grouped(secret), grouped(vars-secret)),
		count(servers, "server", "servers"), count(storages, "backup storage", "backup storages"),
		count(policies, "backup policy", "backup policies"), count(points, "restore point", "restore points"),
	}, ", ")}
}

// Secrets opens every sealed value the control server keeps with box (the
// restored master key), and names any that did not open by table and row.
func Secrets(ctx context.Context, q db.Querier, box *secrets.Box) Line {
	const name = "The recovery key opens the secrets"
	t := &secrets.Tally{}
	tctx := secrets.WithTally(ctx, t)
	if _, err := variables.OpenAll(tctx, q, box); err != nil {
		return Line{Name: name, Text: "the variables could not be read: " + Quiet(err)}
	}
	if _, err := controlsecrets.All(tctx, q, box); err != nil {
		return Line{Name: name, Text: "the sealed values could not be read: " + Quiet(err)}
	}
	for _, open := range controlsecrets.Counted {
		if err := open(tctx, q, box); err != nil {
			return Line{Name: name, Text: "the sealed values could not be read: " + Quiet(err)}
		}
	}
	total := t.Opened + len(t.Failed)
	l := Line{Name: name, OK: len(t.Failed) == 0,
		Text: fmt.Sprintf("%s of %s sealed values opened (variables, storages' keys, registry and Git credentials, certificates, deleted apps' plans, two-step secrets, mail settings and the rest)",
			grouped(int64(t.Opened)), grouped(int64(total)))}
	for _, f := range limit(t.Failed, 50) {
		l.Notes = append(l.Notes, "did not open: "+f)
	}
	return l
}

// limit keeps the first n items, saying how many more there were.
func limit(items []string, n int) []string {
	if len(items) <= n {
		return items
	}
	return append(slices.Clone(items[:n]), fmt.Sprintf("and %d more", len(items)-n))
}

// point is a restore point the restored database records.
type point struct {
	id       uuid.UUID
	snapshot string
	at       time.Time
	must     bool // kept for good: keep rules never remove it
	early    bool // made before the storage last moved: it may be in the old place
}

// Storages checks each workspace storage: its secret key opens, its bucket
// answers a list of the workspace's restore points, and every point the
// database records is there. list only lists (bucketrules.SnapshotIDs).
func Storages(ctx context.Context, q db.Querier, box *secrets.Box, list func(context.Context, proto.Repo) ([]string, error)) []Line {
	rows, err := q.Query(ctx, `select s.id, s.workspace_id, w.name from backup_storages s join workspaces w on w.id = s.workspace_id order by w.name, s.name, s.id`)
	if err != nil {
		return []Line{{Name: "Backup storages", Text: "could not be read from the restored database: " + Quiet(err)}}
	}
	type ref struct {
		id, ws uuid.UUID
		wsName string
	}
	refs, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (ref, error) {
		var x ref
		return x, r.Scan(&x.id, &x.ws, &x.wsName)
	})
	if err != nil {
		return []Line{{Name: "Backup storages", Text: "could not be read from the restored database: " + Quiet(err)}}
	}
	if len(refs) == 0 {
		return []Line{{Name: "Backup storages", OK: true, Text: "no workspace has a backup storage"}}
	}
	out := make([]Line, 0, len(refs))
	for _, r := range refs {
		out = append(out, storage(ctx, q, box, list, r.id, r.ws, r.wsName))
	}
	return out
}

func storage(ctx context.Context, q db.Querier, box *secrets.Box, list func(context.Context, proto.Repo) ([]string, error), id, ws uuid.UUID, wsName string) Line {
	st, err := backups.GetStorage(ctx, q, ws, id)
	l := Line{Name: fmt.Sprintf("Backup storage %q of %s", st.Name, wsName)}
	if err != nil {
		l.Text = "could not be read from the restored database: " + Quiet(err)
		return l
	}
	secret, err := backups.StorageSecret(box, st)
	if err != nil {
		l.Text = "its secret key did not open with the restored key"
		return l
	}
	points, err := pointsOf(ctx, q, ws, id)
	if err != nil {
		l.Text = "its restore points could not be read from the restored database: " + Quiet(err)
		return l
	}
	ids, err := list(ctx, backups.RepoFor(st, ws, secret))
	if err != nil {
		l.Text = "the bucket did not answer: " + Quiet(err)
		return l
	}
	sort.Strings(ids)
	there := func(s string) bool {
		i := sort.SearchStrings(ids, s)
		return i < len(ids) && strings.HasPrefix(ids[i], s)
	}
	var found, judged int
	var missing, gone []string
	early := 0
	for _, p := range points {
		if p.early {
			early++
			continue
		}
		judged++
		if there(p.snapshot) {
			found++
			continue
		}
		what := fmt.Sprintf("%s (made %s, run %s)", short(p.snapshot), p.at.UTC().Format("2006-01-02 15:04 UTC"), p.id)
		if p.must {
			missing = append(missing, what)
		} else {
			gone = append(gone, what)
		}
	}
	// Keep rules remove points every day, even the newest one the backup
	// recorded once a newer one came; only a point kept for good, or every
	// point at once (another place, or all lost), fails.
	l.OK = len(missing) == 0 && (judged == 0 || found > 0)
	l.Text = fmt.Sprintf("its key opens and the bucket answers; %s of %s restore points found", grouped(int64(found)), grouped(int64(judged)))
	if judged > 0 && found == 0 {
		l.Text += ": none of them is there, so this may be another place, or the points are lost"
	}
	if judged == 0 {
		l.Text = "its key opens and the bucket answers; no restore points are recorded for it"
	}
	if len(gone) > 0 {
		l.Text += fmt.Sprintf("; %s are gone since the backup, as keep rules remove old points every day", grouped(int64(len(gone))))
	}
	if early > 0 {
		l.Text += fmt.Sprintf("; %s made before the storage last moved were not looked for", grouped(int64(early)))
	}
	for _, m := range limit(missing, 20) {
		l.Notes = append(l.Notes, "missing, though it is kept for good: "+m)
	}
	for _, g := range limit(gone, 20) {
		l.Notes = append(l.Notes, "gone since: "+g)
	}
	return l
}

func short(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	return s
}

// pointsOf is a storage's restore points: its runs' and its deleted apps'.
func pointsOf(ctx context.Context, q db.Querier, ws, storage uuid.UUID) ([]point, error) {
	rows, err := q.Query(ctx, `with st as (select located_at from backup_storages where id = $2),
		pts as (
			select r.id, r.snapshot_id, r.finished_at, r.queued_at, r.kept, r.service_id, r.part from backup_runs r
				where r.workspace_id = $1 and r.storage_id = $2 and r.service_id is not null and r.status = 'succeeded' and r.snapshot_id <> ''
			union all
			select p.id, p.snapshot_id, p.finished_at, coalesce(p.queued_at, p.finished_at), p.pinned, p.service_id, p.part from deleted_app_points p
				where p.workspace_id = $1 and p.storage_id = $2 and p.snapshot_id <> '')
		select id, snapshot_id, coalesce(finished_at, queued_at),
			kept,
			st.located_at is not null and queued_at <= st.located_at + interval '1 minute'
		from pts, st`, ws, storage)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (point, error) {
		var p point
		return p, r.Scan(&p.id, &p.snapshot, &p.at, &p.must, &p.early)
	})
}

var (
	quotedDouble = regexp.MustCompile(`"[^"\n]*"`)
	quotedSingle = regexp.MustCompile(`'[^'\n]*'`)
	keyValues    = regexp.MustCompile(`\([^()\n]*\)=\([^()\n]*\)`)
)

// Quiet is err as a rehearsal may say it (#1316): an error from pg_restore,
// PostgreSQL or the bucket can quote a row of the backed-up database (a
// CONTEXT or DETAIL line, a value that would not load, an object's key), so
// only its first line is kept and every quoted value is hidden. What failed
// is still named; the row never reaches the terminal, the journal or the
// report.
func Quiet(err error) string {
	if err == nil {
		return ""
	}
	s, _, _ := strings.Cut(err.Error(), "\n")
	s = keyValues.ReplaceAllString(s, "(…)=(…)")
	s = quotedDouble.ReplaceAllString(s, `"…"`)
	return strings.TrimSpace(quotedSingle.ReplaceAllString(s, "'…'"))
}
