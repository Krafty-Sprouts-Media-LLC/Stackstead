// A ClickHouse part's backup and restore (#715, decision 0015 section 4).
// ClickHouse's own BACKUP takes each table as one consistent set of parts,
// written into a folder in the part's data volume (the stock settings allow
// BACKUP there); the folder goes to restic as one tar file and is removed.
// A restore unpacks it into a fresh copy and restores in two steps, the
// tables first and their data with merges stopped, so no merge folds a row
// away before the rows are counted.
package agent

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// chBackupFile is a ClickHouse backup's file in its restore point.
const chBackupFile = "clickhouse.tar"

// chBackupsDir is the folder ClickHouse's stock settings allow BACKUP in.
const chBackupsDir = proto.ClickHouseDataPath + "/backups"

// chAllExcept is what a backup and a restore take: every database but
// ClickHouse's own.
const chAllExcept = "ALL EXCEPT DATABASES system, INFORMATION_SCHEMA, information_schema"

// chBackupPrep is run in the part before a backup: it removes what an
// interrupted backup left, and says whether the data folder has room for a
// copy of the data. $1 is the KB the data takes.
const chBackupPrep = `set -eu
rm -rf ` + chBackupsDir + `/stackstead-*
free=$(df -Pk ` + proto.ClickHouseDataPath + ` 2>/dev/null | tail -n 1 | tr -s ' ' | cut -d' ' -f4)
need="$1"
case "$need$free" in ''|*[!0-9]*) exit 0 ;; esac
if [ "$free" -lt $(( need + need / 4 + 65536 )) ]; then
  echo "not enough free disk for the backup: it may need up to $(( (need + need / 4 + 65536) / 1024 )) MB and $(( free / 1024 )) MB is free in the data folder. The last good backup is kept." >&2
  exit 5
fi
`

// backupClickHousePart backs the part up into restic and says what it holds:
// each table's rows, read from the backup itself.
func (r *Reconciler) backupClickHousePart(ctx context.Context, b *proto.BackupJob, pw []byte, base []string, out io.Writer) (*proto.BackupSaved, []string, error) {
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return nil, nil, errors.New("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, b.Database.ServiceID)
	if err != nil {
		return nil, nil, errors.New("the database is not running, so it can't be backed up")
	}
	if !waitClickHouse(ctx, ex, name) {
		return nil, nil, errors.New("the database did not take connections, so it can't be backed up")
	}
	run := execIn(ex, name)
	rows, err := chQuery(ctx, run, "SELECT intDiv(sum(bytes_on_disk), 1024) FROM system.parts WHERE active AND database NOT IN ('system', 'INFORMATION_SCHEMA', 'information_schema')")
	need := ""
	if err == nil && len(rows) == 1 && len(rows[0]) == 1 {
		need = rows[0][0]
	}
	if se, err := run(ctx, []string{"sh", "-c", chBackupPrep, "sh", need}, nil, io.Discard); err != nil {
		return nil, nil, errors.New(cmpOr(lastLines(strings.TrimSpace(se), 1), err.Error()))
	}
	id := randomHex(6)
	dir := "stackstead-" + id
	// Removed whatever happens next: a copy of a half-written backup is worth
	// nothing, and the next backup would remove it anyway.
	defer func() {
		_, _ = run(context.WithoutCancel(ctx), []string{"rm", "-rf", chBackupsDir + "/" + dir}, nil, io.Discard)
	}()
	var said strings.Builder
	if se, err := run(ctx, chClient("-q", "BACKUP "+chAllExcept+" TO File('"+dir+"')"), nil, &said); err != nil {
		return nil, nil, fmt.Errorf("ClickHouse could not back it up: %s", chError(se, err))
	}
	if !strings.Contains(said.String(), "BACKUP_CREATED") {
		return nil, nil, fmt.Errorf("ClickHouse did not finish the backup: %s", strings.TrimSpace(said.String()))
	}
	saved, dbs, err := chBackupCounts(ctx, run, chBackupsDir+"/"+dir)
	if err != nil {
		return nil, nil, fmt.Errorf("the backup could not be counted: %w", err)
	}
	pr, pwr := io.Pipe()
	go func() {
		se, err := run(ctx, []string{"tar", "-C", chBackupsDir + "/" + dir, "-cf", "-", "."}, nil, pwr)
		if err != nil {
			_ = pwr.CloseWithError(fmt.Errorf("the backup could not be read: %s", cmpOr(strings.TrimSpace(se), err.Error())))
			return
		}
		_ = pwr.Close()
	}()
	_, err = r.Restic.Run(ctx, b.Repo, pw, append(base, "--stdin", "--stdin-filename", chBackupFile), nil, pr, out)
	_ = pr.CloseWithError(io.ErrClosedPipe)
	if err != nil {
		return nil, nil, err
	}
	return saved, dbs, nil
}

// chBackupCounts reads a backup's tables and their rows from its .backup
// index: each part's count.txt holds its rows, and BACKUP keeps a file's
// bytes once when two parts hold the same, naming the file that has them
// (data_file), so the index is read, not the files on disk (decision 0015,
// checked on the real image). A table with no count.txt (not MergeTree) is
// listed with its rows unknown.
func chBackupCounts(ctx context.Context, run DBExec, dir string) (*proto.BackupSaved, []string, error) {
	var idx bytes.Buffer
	if se, err := run(ctx, []string{"cat", dir + "/.backup"}, nil, &idx); err != nil {
		return nil, nil, errors.New(cmpOr(strings.TrimSpace(se), err.Error()))
	}
	entries, err := chIndex(&idx)
	if err != nil {
		return nil, nil, err
	}
	tables := map[[2]string]*proto.TableRows{}
	dbSet := map[string]bool{}
	var counts []string // data files holding a count.txt's bytes, one per part
	partOf := map[string][]int{}
	var parts [][2]string
	hasData := map[[2]string]bool{}
	for _, e := range entries {
		f := strings.Split(e.name, "/")
		// The backup's file names are escaped as ClickHouse escapes them
		// (a view's inner table .inner_id.… is %2Einner_id%2E…); the
		// restored copy's tables are counted by their real names.
		for i := 1; i < len(f) && i < 3; i++ {
			f[i] = chUnescape(f[i])
		}
		switch {
		case len(f) == 2 && f[0] == "metadata" && strings.HasSuffix(f[1], ".sql"):
			dbSet[strings.TrimSuffix(f[1], ".sql")] = true
		case len(f) == 3 && f[0] == "metadata" && strings.HasSuffix(f[2], ".sql"):
			db, t := f[1], strings.TrimSuffix(f[2], ".sql")
			dbSet[db] = true
			if tables[[2]string{db, t}] == nil {
				tables[[2]string{db, t}] = &proto.TableRows{Database: db, Table: t}
			}
		case len(f) >= 4 && f[0] == "data":
			hasData[[2]string{f[1], f[2]}] = true
			if len(f) == 5 && f[4] == "count.txt" {
				src := cmpOr(e.dataFile, e.name)
				if _, seen := partOf[src]; !seen {
					counts = append(counts, src)
				}
				partOf[src] = append(partOf[src], len(parts))
				parts = append(parts, [2]string{f[1], f[2]})
			}
		}
	}
	// Each count file's bytes, in one go: its path, a tab, its number.
	rows := map[string]int64{}
	if len(counts) > 0 {
		var script strings.Builder
		script.WriteString("cd \"$1\" && for f in")
		for _, c := range counts {
			if strings.ContainsAny(c, "'\n") || path.Clean(c) != c || strings.HasPrefix(c, "/") || strings.Contains(c, "..") {
				return nil, nil, fmt.Errorf("the backup names an odd file %q", c)
			}
			script.WriteString(" '" + c + "'")
		}
		script.WriteString("; do printf '%s\\t' \"$f\"; tr -d '\\n' < \"$f\"; echo; done")
		var out bytes.Buffer
		if se, err := run(ctx, []string{"sh", "-c", script.String(), "sh", dir}, nil, &out); err != nil {
			return nil, nil, errors.New(cmpOr(strings.TrimSpace(se), err.Error()))
		}
		for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
			p, v, ok := strings.Cut(l, "\t")
			if !ok {
				continue
			}
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return nil, nil, fmt.Errorf("the count in %s is not a number", p)
			}
			rows[p] = n
		}
	}
	for src, idxs := range partOf {
		n, ok := rows[src]
		if !ok {
			return nil, nil, fmt.Errorf("the count in %s could not be read", src)
		}
		for _, i := range idxs {
			db, t := parts[i][0], parts[i][1]
			tr := tables[[2]string{db, t}]
			if tr == nil {
				tr = &proto.TableRows{Database: db, Table: t}
				tables[[2]string{db, t}] = tr
			}
			tr.Rows += n
			tr.Counted = true
		}
	}
	saved := &proto.BackupSaved{Rows: []proto.TableRows{}}
	for k, tr := range tables {
		// No data at all: an empty table or a view holds no rows. Data
		// without counts (a Memory or Log table) cannot be counted here.
		if !tr.Counted && !hasData[k] {
			tr.Counted = true
		}
		saved.Rows = append(saved.Rows, *tr)
	}
	sort.Slice(saved.Rows, func(i, j int) bool {
		a, b := saved.Rows[i], saved.Rows[j]
		return a.Database < b.Database || a.Database == b.Database && a.Table < b.Table
	})
	saved.Tables = int64(len(saved.Rows))
	var dbs []string
	for d := range dbSet {
		dbs = append(dbs, d)
	}
	sort.Strings(dbs)
	return saved, dbs, nil
}

// chEntry is one file in a backup's .backup index.
type chEntry struct{ name, dataFile string }

// chIndex reads a backup's .backup index: each file's name and, when its
// bytes are kept under another name, that name.
func chIndex(r io.Reader) ([]chEntry, error) {
	var idx struct {
		Files []struct {
			Name     string `xml:"name"`
			DataFile string `xml:"data_file"`
		} `xml:"contents>file"`
	}
	if err := xml.NewDecoder(r).Decode(&idx); err != nil {
		return nil, fmt.Errorf("its index could not be read: %w", err)
	}
	out := make([]chEntry, 0, len(idx.Files))
	for _, f := range idx.Files {
		out = append(out, chEntry{name: f.Name, dataFile: f.DataFile})
	}
	return out, nil
}

// restoreClickHouse loads a backup into a fresh copy of a ClickHouse part,
// makes the apps' users again, and counts every table's rows.
func (r *Reconciler) restoreClickHouse(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte) proto.JobResult {
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	name, err := r.runningContainer(ctx, b.Into.Database.ServiceID)
	if err != nil {
		return fail("The database copy is not running.")
	}
	if !waitClickHouse(ctx, ex, name) {
		return fail("The database copy did not take connections.")
	}
	for _, u := range b.Into.Users {
		if !chUserRe.MatchString(u.Name) || !passwordRe.MatchString(u.Password) || len(u.Databases) == 0 {
			return fail("The user %s is not one Stackstead makes.", u.Name)
		}
		for _, d := range u.Databases {
			if !chDBRe.MatchString(d) || proto.ClickHouseSystemDatabase(d) {
				return fail("The database name %s is not one Stackstead writes into commands.", d)
			}
		}
	}
	run := execIn(ex, name)
	const dir = "stackstead-restore"
	defer func() {
		_, _ = run(context.WithoutCancel(ctx), []string{"rm", "-rf", chBackupsDir + "/" + dir}, nil, io.Discard)
	}()
	// Unpacked as root, then given to ClickHouse's own user, which reads it.
	if se, err := run(ctx, []string{"sh", "-c", "rm -rf '" + chBackupsDir + "/" + dir + "' && mkdir -p '" + chBackupsDir + "/" + dir + "'"}, nil, io.Discard); err != nil {
		return fail("The copy could not be readied for the backup: %s", cmpOr(strings.TrimSpace(se), err.Error()))
	}
	{
		pr, pwr := io.Pipe()
		done := make(chan error, 1)
		go func() {
			_, err := r.Restic.Run(ctx, b.Repo, pw, []string{"dump", b.SnapshotID, chBackupFile}, nil, nil, pwr)
			_ = pwr.CloseWithError(err)
			done <- err
		}()
		se, err := run(ctx, []string{"tar", "-C", chBackupsDir + "/" + dir, "-xf", "-"}, pr, io.Discard)
		_ = pr.CloseWithError(io.ErrClosedPipe)
		dumpErr := <-done
		if dumpErr != nil && (err == nil || !pipeClosed(dumpErr.Error())) {
			return fail("Could not read the backup: %s", resticMessage(dumpErr))
		}
		if err != nil {
			return fail("The backup could not be unpacked: %s", cmpOr(strings.TrimSpace(se), err.Error()))
		}
	}
	if se, err := run(ctx, []string{"chown", "-R", "clickhouse:clickhouse", chBackupsDir}, nil, io.Discard); err != nil {
		return fail("The backup could not be given to ClickHouse: %s", cmpOr(strings.TrimSpace(se), err.Error()))
	}
	// Two steps, merges stopped between (checked on the real image): a stop
	// for the whole server does not cover tables RESTORE makes, and a merge
	// can fold rows away before they are counted.
	from := "RESTORE " + chAllExcept + " FROM File('" + dir + "')"
	steps := []string{
		from + " SETTINGS structure_only = true",
		"SYSTEM STOP MERGES",
		"SYSTEM STOP TTL MERGES",
		from + " SETTINGS allow_non_empty_tables = true",
	}
	// Merges run again once the rows are counted, whatever happened: a
	// ClickHouse that never merges gathers parts until it refuses inserts.
	defer func() {
		for _, q := range []string{"SYSTEM START MERGES", "SYSTEM START TTL MERGES"} {
			_, _ = run(context.WithoutCancel(ctx), chClient("-q", q), nil, io.Discard)
		}
	}()
	for _, q := range steps {
		if se, err := run(ctx, chClient("-q", q), nil, io.Discard); err != nil {
			return fail("The backup did not load: %s", chError(se, err))
		}
	}
	// The apps' users, as they were.
	for _, u := range b.Into.Users {
		if se, err := run(ctx, chClient(), strings.NewReader(chUserSQL(proto.DBUserEnsure, u.Name, u.Password, u.Databases, true)), io.Discard); err != nil {
			return fail("The database loaded, but its user %s could not be made again: %s", u.Name, strings.ReplaceAll(chError(se, err), u.Password, "…"))
		}
	}
	saved, err := chCount(ctx, run)
	if err != nil {
		return fail("The database loaded, but %v", err)
	}
	res.Backup.Saved = saved
	seen := map[string]bool{}
	for _, t := range saved.Rows {
		res.Backup.Tables = append(res.Backup.Tables, proto.Count{Name: t.Database + "." + t.Table, N: t.Rows})
		if !seen[t.Database] {
			seen[t.Database] = true
			res.Backup.Databases = append(res.Backup.Databases, t.Database)
		}
	}
	return res
}

// chCount counts every table's rows in a loaded copy, as sum(rows) over its
// active parts (decision 0015 section 4), with tables that hold no parts.
func chCount(ctx context.Context, run DBExec) (*proto.BackupSaved, error) {
	rows, err := chQuery(ctx, run, `SELECT t.database, t.name, t.engine LIKE '%MergeTree', coalesce(p.rows, 0), t.engine, toString(t.uuid)
FROM system.tables t LEFT JOIN (SELECT database, table, sum(rows) AS rows FROM system.parts WHERE active GROUP BY database, table) p
ON p.database = t.database AND p.table = t.name
WHERE t.database NOT IN ('system', 'INFORMATION_SCHEMA', 'information_schema') AND NOT t.is_temporary
ORDER BY t.database, t.name`)
	if err != nil {
		return nil, fmt.Errorf("it could not be counted: %w", err)
	}
	// A materialized view keeps its rows in an inner table, .inner_id.<its
	// uuid> (or .inner.<its name>); a backup holds them under the view's own
	// name, so they are counted as the view's here too.
	type row struct {
		tr     proto.TableRows
		view   bool
		uuid   string
		folded bool
	}
	var all []*row
	for _, r := range rows {
		if len(r) != 6 {
			continue
		}
		n, _ := strconv.ParseInt(r[3], 10, 64)
		all = append(all, &row{tr: proto.TableRows{Database: r[0], Table: r[1], Rows: n, Counted: r[2] == "1"}, view: r[4] == "MaterializedView", uuid: r[5]})
	}
	for _, v := range all {
		if !v.view {
			continue
		}
		for _, in := range all {
			if in.tr.Database == v.tr.Database && (in.tr.Table == ".inner_id."+v.uuid || in.tr.Table == ".inner."+v.tr.Table) {
				v.tr.Rows, v.tr.Counted, in.folded = in.tr.Rows, in.tr.Counted, true
			}
		}
	}
	saved := &proto.BackupSaved{Rows: []proto.TableRows{}}
	for _, r := range all {
		if !r.folded {
			saved.Rows = append(saved.Rows, r.tr)
		}
	}
	saved.Tables = int64(len(saved.Rows))
	return saved, nil
}

// chUnescape reads a name as ClickHouse writes it into a file name: every
// byte but letters, digits and _ as %XX. A name it cannot read stays as it
// is.
func chUnescape(name string) string {
	if !strings.Contains(name, "%") {
		return name
	}
	if u, err := url.PathUnescape(name); err == nil {
		return u
	}
	return name
}
