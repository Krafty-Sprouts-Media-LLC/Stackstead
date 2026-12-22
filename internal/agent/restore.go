package agent

// Restoring a restore point (design, section 8), always into something new:
// new volumes, or a database copy. The live service's volumes are never
// mounted. Before anything is written, the server must have the point's size
// plus 20% free.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// countRows counts every table's rows exactly, in every schema the backup
// counted (countUserTables), so a database with tables outside public passes
// its restore test (#603). Tables outside public are named schema.table.
const countRows = `select case when table_schema = 'public' then table_name else table_schema || '.' || table_name end, (xpath('/row/c/text()', query_to_xml(format('select count(*) as c from %I.%I', table_schema, table_name), false, true, '')))[1]::text::bigint
from information_schema.tables where table_schema not in ('pg_catalog','information_schema') and table_type = 'BASE TABLE' order by table_schema, table_name`

// redisAuth runs a command with the Redis or Valkey password read inside the
// container (#864: each client reads its own variable).
var redisAuth = proto.RedisAuth(redisConfigFile)

func gbWords(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/(1<<30)) }

// restoreJob restores b.SnapshotID into b.Into, or reads a settings part.
func (r *Reconciler) restoreJob(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte, say func(string)) proto.JobResult {
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	if !snapshotName.MatchString(b.SnapshotID) {
		return fail("The job did not say which restore point to restore.")
	}
	if len(b.Reopen) > 0 {
		return r.reopenLive(ctx, res, b)
	}
	if b.Into == nil {
		if !slices.Contains(b.Parts, "settings") {
			return fail("The job did not say where to restore.")
		}
		var out bytes.Buffer
		if _, err := r.Restic.Run(ctx, b.Repo, pw, []string{"dump", b.SnapshotID, "settings.json"}, nil, nil, &out); err != nil {
			return fail("Could not read the settings: %s", resticMessage(err))
		}
		res.Backup.Settings = out.Bytes()
		return res
	}
	db := b.Into.Database
	redisCount := db != nil && proto.RedisLike(db.Engine) && len(b.Into.Volumes) == 0
	if !redisCount {
		if msg := r.checkRoom(ctx, b, pw); msg != "" {
			return fail("%s", msg)
		}
	}
	switch {
	case db != nil && db.Engine == "postgres":
		say("Loading the database dump…")
		return r.restorePostgres(ctx, res, b, pw)
	case db != nil && proto.MySQLLike(db.Engine):
		say("Loading the database dump…")
		return r.restoreMySQL(ctx, res, b, pw)
	case db != nil && db.Engine == proto.EngineClickHouse:
		say("Loading the ClickHouse backup…")
		return r.restoreClickHouse(ctx, res, b, pw)
	case redisCount:
		n, err := r.redisKeys(ctx, db.ServiceID)
		if err != nil {
			return fail("The Redis copy did not answer: %v", err)
		}
		res.Backup.Tables = []proto.Count{{Name: "keys", N: n}}
		res.Backup.Saved = &proto.BackupSaved{Keys: n}
		return res
	case db != nil && proto.RedisLike(db.Engine):
		// Before the copy starts: Redis loads dump.rdb from its data folder.
		say("Putting the Redis data in place…")
		var target string
		for _, v := range b.Into.Volumes {
			target = v
		}
		if err := r.Driver.EnsureVolume(ctx, target, map[string]string{"stackstead.restore": "true"}); err != nil {
			return fail("Could not make the volume %s: %v", target, err)
		}
		// The same data also goes in as the base of an append-only file, so a
		// Redis that keeps every write (appendonly yes) loads it too: such a
		// Redis ignores dump.rdb and would start empty (#596). One that keeps
		// snapshots ignores appendonlydir.
		script := "restic dump --retry-lock " + lockWait + " " + b.SnapshotID + " database.rdb > /out/dump.rdb" + redisAOFBase
		if _, err := r.Restic.RunShell(ctx, b.Repo, pw, script, []docker.Mount{{Volume: target, Target: "/out"}}); err != nil {
			return fail("Could not restore the Redis data: %s", resticMessage(err))
		}
		return res
	case len(b.Into.Volumes) > 0:
		say("Restoring the files into new volumes…")
		stored := make([]string, 0, len(b.Into.Volumes))
		for s := range b.Into.Volumes {
			stored = append(stored, s)
		}
		slices.Sort(stored)
		if b.Into.Over {
			return r.restoreOver(ctx, res, b, pw, stored, fail)
		}
		args := []string{"restore", b.SnapshotID, "--target", "/"}
		var mounts []docker.Mount
		for _, s := range stored {
			to := b.Into.Volumes[s]
			if err := r.Driver.EnsureVolume(ctx, to, map[string]string{"stackstead.restore": "true"}); err != nil {
				return fail("Could not make the volume %s: %v", to, err)
			}
			mounts = append(mounts, docker.Mount{Volume: to, Target: "/data/" + s})
			args = append(args, "--include", "/data/"+s)
		}
		if _, err := r.Restic.Run(ctx, b.Repo, pw, args, mounts, nil, io.Discard); err != nil {
			return fail("Could not restore the files: %s", resticMessage(err))
		}
		res.Backup.Saved = &proto.BackupSaved{Files: r.countSnapshotFiles(ctx, b.Repo, pw, b.SnapshotID)}
		return res
	}
	return fail("The job did not say where to restore.")
}

// countSnapshotFiles counts file nodes in a volumes snapshot (restore tests).
func (r *Reconciler) countSnapshotFiles(ctx context.Context, repo proto.Repo, pw []byte, snapshot string) int64 {
	w := &fileCountWriter{}
	if _, err := r.Restic.Run(ctx, repo, pw, []string{"ls", "--json", snapshot}, nil, nil, w); err != nil {
		return 0
	}
	return w.n
}

// fileCountWriter counts file nodes in restic's ls --json output.
type fileCountWriter struct {
	buf []byte
	n   int64
}

func (w *fileCountWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		var n struct {
			Type string `json:"struct_type"`
			Kind string `json:"type"`
		}
		if json.Unmarshal(w.buf[:i], &n) == nil && n.Type == "node" && n.Kind == "file" {
			w.n++
		}
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

// restoreNeed is the room a restore takes beside its stored size: a
// PostgreSQL dump is compressed and holds no indexes, so the loaded database
// is often several times larger (#597); files and Redis data come out at
// about their stored size.
func restoreNeed(stored int64, engine string) int64 {
	switch {
	case engine == "postgres":
		return stored * 4
	case proto.MySQLLike(engine):
		// A MariaDB or MySQL dump is plain SQL with no indexes: the tables
		// and their indexes, and the server's own files, take about three
		// times its size (#96, section 2).
		return stored * 3
	case engine == proto.EngineClickHouse:
		// The backup's folder and the restored tables, both about its size.
		return stored * 2
	}
	return stored + stored/5
}

// restoreVolume is a volume on the disk the restore writes to: one it fills,
// or the database copy's own.
func (r *Reconciler) restoreVolume(b *proto.BackupJob) string {
	if b.Into == nil {
		return ""
	}
	for _, v := range b.Into.Volumes {
		return v
	}
	if b.Into.Database == nil {
		return ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, s := range r.desired.Services {
		if s.ID == b.Into.Database.ServiceID && len(s.Volumes) > 0 {
			return s.Volumes[0].Volume
		}
	}
	return ""
}

// checkRoom is the reason a restore can't fit, or "". It measures the disk
// the restore writes to (where Docker keeps volumes, not /), and keeps a
// reserve free so the live databases beside it keep working (#597).
func (r *Reconciler) checkRoom(ctx context.Context, b *proto.BackupJob, pw []byte) string {
	var out bytes.Buffer
	if _, err := r.Restic.Run(ctx, b.Repo, pw, []string{"stats", b.SnapshotID, "--json"}, nil, nil, &out); err != nil {
		return "Could not measure the restore point: " + resticMessage(err)
	}
	var st struct {
		TotalSize int64 `json:"total_size"`
	}
	_ = json.Unmarshal(out.Bytes(), &st)
	var have, spare int64
	if r.DiskFree != nil {
		f, err := r.DiskFree()
		if err != nil {
			return "Could not measure the free space on this server: " + err.Error()
		}
		have, spare = f, 1<<30
	} else {
		f, total, err := r.restoreDisk(ctx, r.restoreVolume(b))
		if err != nil {
			return "Could not measure the free space on this server: " + err.Error()
		}
		have, spare = int64(f), int64(restoreSpare(total))
	}
	engine := ""
	if b.Into != nil && b.Into.Database != nil {
		engine = b.Into.Database.Engine
	}
	need := restoreNeed(st.TotalSize, engine) + spare
	if have < need {
		name := r.desiredServerName()
		if name == "" {
			name = "this server"
		}
		return fmt.Sprintf("Not enough room: %s needs %s free (the restored data, and %s kept free so the live databases keep working), has %s. Free some space, then try again.",
			name, gbWords(need), gbWords(spare), gbWords(have))
	}
	return ""
}

func (r *Reconciler) desiredServerName() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.desired.ServerName
}

// redisAOFBase puts dump.rdb in /out/appendonlydir as the base of Redis's
// multi-part append-only file (Redis 7 and later, default names), with an
// empty change file and the manifest that lists both.
const redisAOFBase = ` && mkdir -p /out/appendonlydir` +
	` && cp /out/dump.rdb /out/appendonlydir/appendonly.aof.1.base.rdb` +
	` && : > /out/appendonlydir/appendonly.aof.1.incr.aof` +
	` && printf 'file appendonly.aof.1.base.rdb seq 1 type b
file appendonly.aof.1.incr.aof seq 1 type i
' > /out/appendonlydir/appendonly.aof.manifest`

// errLiveStopped is why a database a restore point lacks cannot keep its
// live data: the live part is not running. The result names those
// databases in Backup.Stopped (#733 review 4).
var errLiveStopped = errors.New("the live database is not running; start it first")

// restorePostgres streams the dump into the database copy and counts its
// tables' rows.
func (r *Reconciler) restorePostgres(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte) proto.JobResult {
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
	user, db := b.Into.Database.PGUser(), b.Into.Database.PGName()
	// The live part, which databases a restore point lacks are copied
	// from, and whose roles the dump's owners are read from (#808).
	var source DBExec
	sourceUser := ""
	if live := b.Database; live != nil && live.Engine == "postgres" && live.ServiceID != "" {
		if n, err := r.runningContainer(ctx, live.ServiceID); err == nil {
			source, sourceUser = execIn(ex, n), live.PGUser()
		}
	}
	into := execIn(ex, name)
	// keep gives a database the restore point lacks its live data. With no
	// live part (a restore test, or a deleted app's restore) there is no
	// data to keep: it is made empty, so the parts linked to it work.
	keep := func(dbName string) (bool, error) {
		switch {
		case b.Database == nil:
			return false, pgMakeDatabase(ctx, into, user, db, dbName)
		case source == nil:
			res.Backup.Stopped = append(res.Backup.Stopped, dbName)
			return false, errLiveStopped
		}
		return true, pgCarry(ctx, source, sourceUser, into, user, db, dbName)
	}
	if len(b.Carry) > 0 {
		// Just before Apply: the newest live data of the databases the
		// restore point lacks, nothing else.
		for _, n := range b.Carry {
			if !slices.Contains(b.Into.Database.Also, n) {
				return fail("%s is not a database of this part.", n)
			}
			var err error
			switch {
			case !b.Freeze:
				_, err = keep(n)
			case source == nil:
				res.Backup.Stopped = append(res.Backup.Stopped, n)
				err = errLiveStopped
			default:
				// The last copy before the switch: the live database is
				// closed first, so a later write is refused, not lost.
				err = pgCarryFrozen(ctx, source, sourceUser, into, user, db, n)
			}
			if err != nil {
				return fail("%s is not in this backup, and its live data could not be kept: %v", n, err)
			}
		}
		res.Backup.Kept = b.Carry
		return res
	}
	// A part with more than one database is backed up as one file of them
	// all (#733): the restore point says which it holds, whatever the part
	// has now.
	bundle, err := r.snapshotHolds(ctx, b.Repo, pw, b.SnapshotID, pgBundleFile)
	if err != nil {
		return fail("Could not list what the restore point holds: %s", resticMessage(err))
	}
	if bundle {
		return r.restorePGBundle(ctx, res, b, pw, into, source, sourceUser, keep)
	}
	// The roles the dump's schema names are made first, so its tables keep
	// their owners (#808). pg_restore reads only the dump's table of
	// contents for this, so restic is stopped early, and its error then is
	// not one.
	var schema bytes.Buffer
	var schemaErr error
	{
		pr, pwr := io.Pipe()
		read := make(chan struct{})
		go func() {
			defer close(read)
			_, err := r.Restic.Run(ctx, b.Repo, pw, []string{"dump", b.SnapshotID, "database.dump"}, nil, nil, pwr)
			_ = pwr.CloseWithError(err)
		}()
		if stderr, err := ex.ExecIn(ctx, name, []string{"pg_restore", "--schema-only", "-f", "-"}, pr, &schema); err != nil {
			schemaErr = errors.New(strings.TrimSpace(lastLines(stderr, 3) + " " + err.Error()))
		}
		_ = pr.CloseWithError(io.ErrClosedPipe)
		<-read // restic has ended before the next run reads the repository (#1268)
	}
	flags, owners := pgKeepOwners(ctx, execIn(ex, name), user, db, schema.Bytes(), schemaErr, source, sourceUser)
	load := func(flags []string) (stderr string, dumpErr, err error) {
		pr, pwr := io.Pipe()
		done := make(chan error, 1)
		go func() {
			_, err := r.Restic.Run(ctx, b.Repo, pw, []string{"dump", b.SnapshotID, "database.dump"}, nil, nil, pwr)
			_ = pwr.CloseWithError(err)
			done <- err
		}()
		stderr, err = ex.ExecIn(ctx, name, append([]string{"pg_restore", "-U", user, "-d", db, "--clean", "--if-exists", "--exit-on-error"}, flags...), pr, io.Discard)
		_ = pr.CloseWithError(io.ErrClosedPipe)
		return stderr, <-done, err
	}
	stderr, dumpErr, err := load(flags)
	// The dump's own error then is no cause: pg_restore stopped reading it.
	if flags == nil && ownersError(stderr, err) {
		// A role the schema names that was missed: as before #808, rather
		// than no restore at all. --clean drops what the first try loaded.
		owners = ownersNote{none: ownersFailed(stderr, err)}
		stderr, dumpErr, err = load(noOwnerFlags)
	}
	// Said on the restore's review screen and in Activity, before Apply.
	owners.result(res.Backup)
	res.Detail = owners.words()
	// A load that fails stops reading the dump, whose stream then breaks:
	// that is not the cause. Any other dump error is.
	if dumpErr != nil && (err == nil || !pipeClosed(dumpErr.Error())) {
		return fail("Could not read the dump: %s", resticMessage(dumpErr))
	}
	if err != nil {
		return fail("The dump did not load: %s", strings.TrimSpace(stderr+" "+err.Error()))
	}
	var out bytes.Buffer
	if _, err := ex.ExecIn(ctx, name, []string{"psql", "-U", user, "-d", db, "-tA", "-F", "|", "-c", countRows}, nil, &out); err != nil {
		return fail("The database loaded, but its tables could not be counted: %v", err)
	}
	sc := bufio.NewScanner(&out)
	for sc.Scan() {
		t, n, ok := strings.Cut(sc.Text(), "|")
		if !ok {
			continue
		}
		v, _ := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		res.Backup.Tables = append(res.Backup.Tables, proto.Count{Name: t, N: v})
	}
	// A backup from before the others were added holds only the main
	// database: the others keep their live data (#733 review), counted
	// as theirs.
	for _, n := range b.Into.Database.Also {
		kept, err := keep(n)
		if err != nil {
			return fail("%s is not in this backup, and its live data could not be kept, so nothing was restored: %v", n, err)
		}
		if !kept {
			continue
		}
		var out bytes.Buffer
		if _, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-U", user, "-d", n, "-tA", "-F", "|", "-c", countRows}, nil, &out); err != nil {
			return fail("%s was kept, but its tables could not be counted: %v", n, err)
		}
		for _, line := range strings.Split(out.String(), "\n") {
			if t, c, ok := strings.Cut(line, "|"); ok {
				v, _ := strconv.ParseInt(strings.TrimSpace(c), 10, 64)
				res.Backup.Tables = append(res.Backup.Tables, proto.Count{Name: n + "/" + t, N: v})
			}
		}
		res.Backup.Kept = append(res.Backup.Kept, n)
	}
	res.Backup.Saved = &proto.BackupSaved{Tables: int64(len(res.Backup.Tables))}
	return res
}

// reopenLive lets connections into the live databases a frozen carry
// closed again: Apply failed after it, or Undo put the old data back.
func (r *Reconciler) reopenLive(ctx context.Context, res proto.JobResult, b *proto.BackupJob) proto.JobResult {
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok || b.Database == nil || b.Database.Engine != "postgres" {
		return fail("The job did not say which database to open again.")
	}
	name, err := r.runningContainer(ctx, b.Database.ServiceID)
	if err != nil {
		return fail("The database is not running, so %s could not be opened again now.", strings.Join(b.Reopen, ", "))
	}
	if err := pgReopen(ctx, execIn(ex, name), b.Database.PGUser(), b.Reopen); err != nil {
		return fail("Could not open %s again: %v", strings.Join(b.Reopen, ", "), err)
	}
	return res
}

// snapshotHolds reports whether a restore point holds the file name.
func (r *Reconciler) snapshotHolds(ctx context.Context, repo proto.Repo, pw []byte, snapshot, name string) (bool, error) {
	var out bytes.Buffer
	if _, err := r.Restic.Run(ctx, repo, pw, []string{"ls", "--json", snapshot}, nil, nil, &out); err != nil {
		return false, err
	}
	for _, line := range bytes.Split(out.Bytes(), []byte("\n")) {
		var n struct {
			Type string `json:"struct_type"`
			Path string `json:"path"`
		}
		if json.Unmarshal(line, &n) == nil && n.Type == "node" && n.Path == "/"+name {
			return true, nil
		}
	}
	return false, nil
}

// restorePGBundle loads a databases.tar into the database copy (#733).
func (r *Reconciler) restorePGBundle(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte, into, source DBExec, sourceUser string,
	keep func(string) (bool, error)) proto.JobResult {
	open := func(w io.Writer) error {
		_, err := r.Restic.Run(ctx, b.Repo, pw, []string{"dump", b.SnapshotID, pgBundleFile}, nil, nil, w)
		return err
	}
	owners, counts, kept, err := pgLoadBundle(ctx, into, b.Into.Database.PGUser(), b.Into.Database.PGName(), b.Into.Database.Also, open, source, sourceUser, keep)
	owners.result(res.Backup)
	res.Detail = owners.words()
	if err != nil {
		res.OK, res.Message = false, "The restore failed: "+resticMessage(err)
		return res
	}
	res.Backup.Tables, res.Backup.Kept = counts, kept
	res.Backup.Saved = &proto.BackupSaved{Tables: int64(len(counts))}
	return res
}

// redisKeys counts a Redis database's keys in every numbered database
// (db0, db1…), from INFO keyspace. DBSIZE counted db0 alone, so an app that
// keeps its keys in another database looked empty before and after a
// restore, and a restore that lost them passed its test (#1100).
func (r *Reconciler) redisKeys(ctx context.Context, serviceID string) (int64, error) {
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return 0, fmt.Errorf("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, serviceID)
	if err != nil {
		return 0, err
	}
	var out bytes.Buffer
	if _, err := ex.ExecIn(ctx, name, []string{"sh", "-c", redisAuth + proto.RedisCLIShell + " INFO keyspace"}, nil, &out); err != nil {
		return 0, err
	}
	return keyspaceKeys(out.String())
}

// keyspaceKeys adds up the keys of INFO keyspace's lines
// ("db0:keys=12,expires=0,avg_ttl=0"). An empty Redis lists no database.
func keyspaceKeys(info string) (int64, error) {
	var n int64
	seen := false
	for line := range strings.Lines(info) {
		line = strings.TrimSpace(line)
		if line == "# Keyspace" {
			seen = true
			continue
		}
		k, v, ok := strings.Cut(line, ":")
		if !ok || !strings.HasPrefix(k, "db") {
			continue
		}
		for _, f := range strings.Split(v, ",") {
			if x, ok := strings.CutPrefix(f, "keys="); ok {
				c, err := strconv.ParseInt(x, 10, 64)
				if err != nil {
					return 0, fmt.Errorf("redis said %q", line)
				}
				n += c
			}
		}
	}
	if !seen {
		return 0, fmt.Errorf("redis did not list its keys: %q", strings.TrimSpace(info))
	}
	return n, nil
}

// restoreOver restores each volume's files over the volume it names, which
// holds an earlier copy (a move's last copy, #546): restic writes what
// changed and, with --delete, removes what the point lacks. Each volume is
// restored on its own, with the volume as the target, so --delete never
// reaches past it.
func (r *Reconciler) restoreOver(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte, stored []string,
	fail func(string, ...any) proto.JobResult) proto.JobResult {
	for _, s := range stored {
		to := b.Into.Volumes[s]
		if err := r.Driver.EnsureVolume(ctx, to, map[string]string{"stackstead.restore": "true"}); err != nil {
			return fail("Could not make the volume %s: %v", to, err)
		}
		args := []string{"restore", b.SnapshotID + ":/data/" + s, "--target", "/data/" + s, "--delete"}
		mounts := []docker.Mount{{Volume: to, Target: "/data/" + s}}
		if _, err := r.Restic.Run(ctx, b.Repo, pw, args, mounts, nil, io.Discard); err != nil {
			return fail("Could not restore the files over the copy: %s", resticMessage(err))
		}
	}
	res.Backup.Saved = &proto.BackupSaved{Files: r.countSnapshotFiles(ctx, b.Repo, pw, b.SnapshotID)}
	return res
}
