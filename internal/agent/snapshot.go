// Snapshots of PostgreSQL databases before a release step (design 9): a
// pg_dump in its own compressed format, streamed out of the database's
// container to /var/lib/stackstead/snapshots/<database>/<deployment>.dump,
// written as a .partial file and renamed when whole, with a record of its
// size, checksum, PostgreSQL version and commit beside it. The last three are
// kept. A restore runs in one transaction, so one that fails changes nothing.
package agent

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// SnapshotRoot is where snapshots live on a server.
const SnapshotRoot = "/var/lib/stackstead/snapshots"

// DBExec runs cmd in a database's running container, with stdin and stdout,
// and gives what it wrote to stderr. A command that fails is an error.
type DBExec func(ctx context.Context, cmd []string, stdin io.Reader, stdout io.Writer) (stderr string, err error)

// Snapshots takes and restores one server's database snapshots.
type Snapshots struct {
	Root string
	Exec DBExec
	// Create opens a new file for writing; nil makes it 0600, never over
	// another.
	Create func(name string) (io.WriteCloser, error)
	Now    func() time.Time
	// User and DB are the Postgres user and database; empty means app.
	User, DB string
	// Also are the part's other databases (#733): each is dumped beside
	// the main one, into <deployment>.<name>.dump, and put back with it.
	Also []string
	// Disk gives the free and total bytes of the disk path is on; nil
	// measures it (#598).
	Disk func(path string) (free, total uint64, err error)
}

func (s *Snapshots) who() []string {
	return []string{"-U", cmp.Or(s.User, "app"), "-d", cmp.Or(s.DB, "app")}
}

// SnapshotRecord is the record kept beside a snapshot.
type SnapshotRecord struct {
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	PGVersion string    `json:"pgVersion"`
	Commit    string    `json:"commit"`
	TakenAt   time.Time `json:"takenAt"`
	// Others are the part's other databases' dumps, by name, with their
	// checksums (#733).
	Others map[string]string `json:"others,omitempty"`
}

// TooBigError is a database over the size a snapshot is taken for.
type TooBigError struct{ Size int64 }

func (e *TooBigError) Error() string {
	return fmt.Sprintf("The database is %s, over the %s a snapshot is taken for.", sizeWords(e.Size), sizeWords(snapshotMax))
}

// snapshotMax is the largest database a snapshot is taken of by default.
const snapshotMax = 10 << 30

// snapshotError is a sentence for people about a snapshot or a restore.
type snapshotError string

func (e snapshotError) Error() string { return string(e) }

var safeName = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

func (s *Snapshots) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Snapshots) create(name string) (io.WriteCloser, error) {
	if s.Create != nil {
		return s.Create(name)
	}
	return os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
}

// query runs one SQL statement as the app's user and gives its one value.
func (s *Snapshots) query(ctx context.Context, q string) (string, error) {
	var out strings.Builder
	stderr, err := s.Exec(ctx, append(append([]string{"psql"}, s.who()...), "-v", "ON_ERROR_STOP=1", "-Atc", q), nil, &out)
	if err != nil {
		return "", fmt.Errorf("%v: %s", err, strings.TrimSpace(stderr))
	}
	return strings.TrimSpace(out.String()), nil
}

// Take dumps the database into Root/<databaseID>/<deploymentID>.dump and
// keeps the last keep snapshots. A database over maxBytes is not dumped
// (TooBigError). A full disk, a failed dump or a dump under 1% of the
// median of the kept ones fails, and leaves the kept ones as they were.
func (s *Snapshots) Take(ctx context.Context, databaseID, deploymentID, commit string, keep int, maxBytes int64) (proto.Snapshot, error) {
	if !safeName.MatchString(databaseID) || !safeName.MatchString(deploymentID) {
		return proto.Snapshot{}, errors.New("a snapshot is named by its database and deployment ids")
	}
	for _, n := range s.Also {
		if !userNameRe.MatchString(n) {
			return proto.Snapshot{}, fmt.Errorf("%q is not a database Stackstead makes", n)
		}
	}
	sizeQ := "select pg_database_size(current_database())"
	if len(s.Also) > 0 {
		sizeQ = "select pg_database_size(current_database()) + coalesce(sum(pg_database_size(datname)), 0) from pg_database where datname in ('" + strings.Join(s.Also, "', '") + "')"
	}
	size, err := s.query(ctx, sizeQ)
	if err != nil {
		return proto.Snapshot{}, snapshotError("The database could not be asked its size: " + err.Error())
	}
	if n, err := strconv.ParseInt(size, 10, 64); err == nil && maxBytes > 0 && n > maxBytes {
		return proto.Snapshot{}, &TooBigError{Size: n}
	}
	version, _ := s.query(ctx, "show server_version")

	dir := filepath.Join(s.Root, databaseID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return proto.Snapshot{}, err
	}
	// A snapshot shares its disk with the live database: it is never taken
	// when it could fill that disk (#598). Where the disk can't be measured,
	// the full-disk handling below still applies.
	disk := s.Disk
	if disk == nil {
		disk = diskFree
	}
	if n, err := strconv.ParseInt(size, 10, 64); err == nil {
		if free, total, derr := disk(dir); derr == nil {
			spare := restoreSpare(total)
			if need := uint64(n) + spare; free < need {
				return proto.Snapshot{}, snapshotError(fmt.Sprintf("Not enough room for a snapshot: it needs %s free (the database, and %s kept free so it keeps working), the disk has %s.",
					gbWords(int64(need)), gbWords(int64(spare)), gbWords(int64(free))))
			}
		}
	}
	final := filepath.Join(dir, deploymentID+".dump")
	partial := final + ".partial"
	_ = os.Remove(partial) // a partial file left by an earlier attempt
	w, err := s.create(partial)
	if err != nil {
		return proto.Snapshot{}, diskError(err)
	}
	h := sha256.New()
	cw := &countWriter{w: io.MultiWriter(w, h)}
	stderr, dumpErr := s.Exec(ctx, append(append([]string{"pg_dump"}, s.who()...), "--format=custom"), nil, cw)
	closeErr := w.Close()
	fail := func(err error) (proto.Snapshot, error) {
		_ = os.Remove(partial)
		return proto.Snapshot{}, err
	}
	switch {
	case isDiskFull(dumpErr) || isDiskFull(closeErr):
		return fail(snapshotError("The disk on this server is full, so the snapshot could not be written. The earlier snapshots are kept."))
	case dumpErr != nil:
		return fail(snapshotError("pg_dump failed: " + strings.TrimSpace(lastLines(stderr, 5)+" "+dumpErr.Error())))
	case closeErr != nil:
		return fail(closeErr)
	}

	// The part's other databases, each beside it.
	var others map[string]string
	var otherFiles []string
	failMain := fail
	failOthers := func(err error) (proto.Snapshot, error) {
		for _, f := range otherFiles {
			_ = os.Remove(f)
		}
		return failMain(err)
	}
	for _, n := range s.Also {
		file := filepath.Join(dir, deploymentID+"."+n+".dump.partial")
		_ = os.Remove(file)
		ow, err := s.create(file)
		if err != nil {
			return failOthers(diskError(err))
		}
		otherFiles = append(otherFiles, file)
		oh := sha256.New()
		se, derr := s.Exec(ctx, []string{"pg_dump", "-U", cmp.Or(s.User, "app"), "-d", n, "--format=custom"}, nil, io.MultiWriter(ow, oh))
		cerr := ow.Close()
		switch {
		case isDiskFull(derr) || isDiskFull(cerr):
			return failOthers(snapshotError("The disk on this server is full, so the snapshot could not be written. The earlier snapshots are kept."))
		case derr != nil:
			return failOthers(snapshotError("pg_dump of " + n + " failed: " + strings.TrimSpace(lastLines(se, 5)+" "+derr.Error())))
		case cerr != nil:
			return failOthers(cerr)
		}
		if others == nil {
			others = map[string]string{}
		}
		others[n] = hex.EncodeToString(oh.Sum(nil))
	}
	fail = failOthers

	kept := s.records(dir)
	if len(kept) > 0 {
		sizes := make([]int64, 0, len(kept))
		for _, r := range kept {
			sizes = append(sizes, r.Size)
		}
		slices.Sort(sizes)
		if median := sizes[len(sizes)/2]; cw.n*100 < median {
			return fail(snapshotError(fmt.Sprintf("The snapshot is far smaller than the earlier ones (%s against %s), so it counts as failed.", dumpSize(cw.n), dumpSize(median))))
		}
	}
	rec := SnapshotRecord{Size: cw.n, SHA256: hex.EncodeToString(h.Sum(nil)), PGVersion: version, Commit: commit, TakenAt: s.now().UTC(), Others: others}
	raw, _ := json.Marshal(rec)
	if err := os.WriteFile(filepath.Join(dir, deploymentID+".json"), raw, 0o600); err != nil {
		return fail(diskError(err))
	}
	for _, f := range otherFiles {
		if err := os.Rename(f, strings.TrimSuffix(f, ".partial")); err != nil {
			_ = os.Remove(filepath.Join(dir, deploymentID+".json"))
			return fail(err)
		}
	}
	if err := os.Rename(partial, final); err != nil {
		_ = os.Remove(filepath.Join(dir, deploymentID+".json"))
		return fail(err)
	}

	// Only after a snapshot is whole do older ones go.
	var removed []string
	all := s.records(dir)
	for i := keep; i < len(all) && keep > 0; i++ {
		_ = os.Remove(filepath.Join(dir, all[i].id+".dump"))
		for n := range all[i].Others {
			_ = os.Remove(filepath.Join(dir, all[i].id+"."+n+".dump"))
		}
		_ = os.Remove(filepath.Join(dir, all[i].id+".json"))
		removed = append(removed, filepath.Join(dir, all[i].id+".dump"))
	}
	return proto.Snapshot{Path: final, Size: rec.Size, SHA256: rec.SHA256, PGVersion: rec.PGVersion, TakenAt: rec.TakenAt, Removed: removed}, nil
}

type keptRecord struct {
	SnapshotRecord
	id string
}

// records lists a database's whole snapshots, newest first.
func (s *Snapshots) records(dir string) []keptRecord {
	entries, _ := os.ReadDir(dir)
	var out []keptRecord
	for _, e := range entries {
		id, ok := strings.CutSuffix(e.Name(), ".json")
		if !ok {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, id+".dump")); err != nil {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		var r keptRecord
		if err != nil || json.Unmarshal(raw, &r.SnapshotRecord) != nil {
			continue
		}
		r.id = id
		out = append(out, r)
	}
	sort.SliceStable(out, func(a, b int) bool { return out[a].TakenAt.After(out[b].TakenAt) })
	return out
}

// Restore puts the database back as the snapshot at path was, in one
// transaction: other connections are closed first, and a restore that fails
// changes nothing. Only a snapshot of that database whose file still has its
// checksum is restored. note says how the tables' owners came back, when
// there is something to say (#1268).
func (s *Snapshots) Restore(ctx context.Context, databaseID, path, sum string) (note string, err error) {
	dir := filepath.Join(s.Root, databaseID)
	if !safeName.MatchString(databaseID) || filepath.Dir(filepath.Clean(path)) != dir || !strings.HasSuffix(path, ".dump") {
		return "", snapshotError("That file is not a snapshot of this database.")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", snapshotError("The snapshot file is no longer on the server.")
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	if hex.EncodeToString(h.Sum(nil)) != sum {
		return "", snapshotError("The snapshot file changed since it was taken, so it is not restored.")
	}
	// The part's other databases' dumps, checked before anything changes.
	var others []string
	if raw, err := os.ReadFile(strings.TrimSuffix(path, ".dump") + ".json"); err == nil {
		var rec SnapshotRecord
		if json.Unmarshal(raw, &rec) == nil {
			for n, want := range rec.Others {
				if !userNameRe.MatchString(n) {
					return "", snapshotError("The snapshot names a database Stackstead does not make.")
				}
				of, err := os.Open(strings.TrimSuffix(path, ".dump") + "." + n + ".dump")
				if err != nil {
					return "", snapshotError("The snapshot of " + n + " is no longer on the server, so nothing is restored.")
				}
				oh := sha256.New()
				_, cerr := io.Copy(oh, of)
				_ = of.Close()
				if cerr != nil || hex.EncodeToString(oh.Sum(nil)) != want {
					return "", snapshotError("The snapshot of " + n + " changed since it was taken, so nothing is restored.")
				}
				others = append(others, n)
			}
			slices.Sort(others)
		}
	}
	if len(others) > 0 {
		// Every database comes back, or none (#733 review).
		return s.restoreTogether(ctx, path, others)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	if _, err := s.query(ctx, "select count(pg_terminate_backend(pid)) from pg_stat_activity where datname = current_database() and pid <> pg_backend_pid()"); err != nil {
		return "", snapshotError("The other connections to the database could not be closed, so nothing changed: " + err.Error())
	}
	// The roles the snapshot's tables were owned by (or granted to) are
	// made first, so the owners come back too (#808). Each pass reads the
	// file on its own (a pass that stops early may still be reading).
	info, err := f.Stat()
	if err != nil {
		return "", err
	}
	var schema bytes.Buffer
	var schemaErr error
	if stderr, err := s.Exec(ctx, []string{"pg_restore", "--schema-only", "-f", "-"}, io.NewSectionReader(f, 0, info.Size()), &schema); err != nil {
		schemaErr = errors.New(strings.TrimSpace(lastLines(stderr, 3) + " " + err.Error()))
	}
	who := s.who()
	flags, owners := pgKeepOwners(ctx, s.Exec, who[1], who[3], schema.Bytes(), schemaErr, nil, "")
	load := func(flags []string) (string, error) {
		return s.Exec(ctx, append(append(append([]string{"pg_restore"}, who...), "--single-transaction", "--clean", "--if-exists", "--exit-on-error"), flags...),
			io.NewSectionReader(f, 0, info.Size()), io.Discard)
	}
	stderr, err := load(flags)
	if flags == nil && ownersError(stderr, err) {
		// A role the schema names that was missed: the failed try changed
		// nothing, so going back runs as before #808, without owners.
		owners.none = ownersFailed(stderr, err)
		stderr, err = load(noOwnerFlags)
	}
	// The roles were made outside the restore's transaction: when nothing
	// uses them after all, they go too (#1268).
	if err != nil || owners.none != "" {
		pgDropRoles(context.WithoutCancel(ctx), s.Exec, who[1], who[3], owners.noLogin)
		owners.noLogin = nil
	}
	if err != nil {
		return "", snapshotError("The restore failed, so nothing changed: " + strings.TrimSpace(lastLines(stderr, 5)))
	}
	return owners.words(), nil
}

// restoreTogether puts a part's databases back from a snapshot all
// together (#733 review): each dump loads into a new database of its own
// first, and only when every one has loaded do they take the live ones'
// places, in one transaction of renames. A dump that does not load, or a
// switch that cannot happen, leaves every live database as it was.
func (s *Snapshots) restoreTogether(ctx context.Context, path string, others []string) (string, error) {
	who := s.who()
	user, main := who[1], who[3]
	if !pgIdentRe.MatchString(user) || !pgIdentRe.MatchString(main) {
		return "", snapshotError("The database's user or name has characters Stackstead does not write into commands, so nothing changed.")
	}
	live := append([]string{main}, others...)
	files := []string{path}
	for _, n := range others {
		files = append(files, strings.TrimSuffix(path, ".dump")+"."+n+".dump")
	}
	back := func(i int) string { return fmt.Sprintf("stackstead_back_%d", i) }
	old := func(i int) string { return fmt.Sprintf("stackstead_old_%d", i) }
	// Run in the maintenance database, so every one of the part's may be
	// renamed; several statements in one -c run as one transaction.
	maint := func(ctx context.Context, sql string) (string, error) {
		var out strings.Builder
		se, err := s.Exec(ctx, []string{"psql", "-X", "-U", user, "-d", "postgres", "-v", "ON_ERROR_STOP=1", "-Atc", sql}, nil, &out)
		if err != nil {
			return "", fmt.Errorf("%s", strings.TrimSpace(lastLines(se, 3)+" "+err.Error()))
		}
		return strings.TrimSpace(out.String()), nil
	}
	drop := func(names func(int) string) {
		for i := range live {
			_, _ = maint(context.WithoutCancel(ctx), `/* stackstead */ drop database if exists "`+names(i)+`" with (force)`)
		}
	}
	// What a run cut short left: its databases, and the live ones it had
	// closed for the switch (#733 review).
	drop(back)
	drop(old)
	for _, d := range live {
		_, _ = maint(ctx, `/* stackstead */ alter database "`+d+`" allow_connections true`)
	}
	// The roles every dump's tables were owned by are made first (#808).
	var schema bytes.Buffer
	var schemaErr error
	for _, file := range files {
		f, err := os.Open(file)
		if err != nil {
			return "", err
		}
		se, err := s.Exec(ctx, []string{"pg_restore", "--schema-only", "-f", "-"}, f, &schema)
		_ = f.Close()
		if err != nil && schemaErr == nil {
			schemaErr = errors.New(strings.TrimSpace(lastLines(se, 3) + " " + err.Error()))
		}
	}
	flags, owners := pgKeepOwners(ctx, s.Exec, user, main, schema.Bytes(), schemaErr, nil, "")
	giveUp := func(msg string) (string, error) {
		drop(back)
		pgDropRoles(context.WithoutCancel(ctx), s.Exec, user, main, owners.noLogin)
		return "", snapshotError(msg)
	}
	loadAll := func(flags []string) (missedRole bool, msg string) {
		for i, d := range live {
			if _, err := maint(ctx, `/* stackstead */ create database "`+back(i)+`"`); err != nil {
				return false, "Could not make a database to put " + d + " back into, so nothing changed: " + err.Error()
			}
			f, err := os.Open(files[i])
			if err != nil {
				return false, "The snapshot of " + d + " is no longer on the server, so nothing changed."
			}
			se, err := s.Exec(ctx, append([]string{"pg_restore", "-U", user, "-d", back(i), "--single-transaction", "--exit-on-error"}, flags...), f, io.Discard)
			_ = f.Close()
			if flags == nil && ownersError(se, err) {
				return true, ownersFailed(se, err)
			}
			if err != nil {
				return false, d + " did not load, so nothing changed: " + strings.TrimSpace(lastLines(se, 5))
			}
			if _, err := maint(ctx, dbPropsSQL(d, back(i))); err != nil {
				return false, "Could not give the restored " + d + " its owner and grants, so nothing changed: " + err.Error()
			}
		}
		return false, ""
	}
	again, msg := loadAll(flags)
	if again {
		// A role the schema names that was missed: as before #808, without
		// the owners, every database again.
		drop(back)
		owners.none = msg
		_, msg = loadAll(noOwnerFlags)
	}
	if msg != "" {
		return giveUp(msg)
	}
	// The switch: nobody can connect to the live databases, those
	// connected are closed, then every rename happens at once.
	list := "'" + strings.Join(live, "', '") + "'"
	var stmts, reopen []string
	for i, d := range live {
		stmts = append(stmts, `alter database "`+d+`" rename to "`+old(i)+`"`, `alter database "`+back(i)+`" rename to "`+d+`"`)
		reopen = append(reopen, `alter database "`+d+`" allow_connections true`)
	}
	var closeAll []string
	for _, d := range live {
		closeAll = append(closeAll, `alter database "`+d+`" allow_connections false`)
	}
	if _, err := maint(ctx, "/* stackstead */ "+strings.Join(closeAll, "; ")); err != nil {
		_, _ = maint(context.WithoutCancel(ctx), "/* stackstead */ "+strings.Join(reopen, "; "))
		return giveUp("Could not close the databases for the switch, so nothing changed: " + err.Error())
	}
	var err error
	for try := 0; try < 20; try++ {
		_, _ = maint(ctx, "/* stackstead */ select count(pg_terminate_backend(pid)) from pg_stat_activity where datname in ("+list+") and pid <> pg_backend_pid()")
		if _, err = maint(ctx, "/* stackstead */ "+strings.Join(stmts, "; ")); err == nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(250 * time.Millisecond):
		}
	}
	if err != nil {
		_, _ = maint(context.WithoutCancel(ctx), "/* stackstead */ "+strings.Join(reopen, "; "))
		return giveUp("Could not switch to the restored databases, so nothing changed: " + err.Error())
	}
	drop(old)
	return owners.words(), nil
}

// dbPropsSQL gives the database dst what src has beside its data: its
// owner, its grants and its settings, so the switch changes only the data.
func dbPropsSQL(src, dst string) string {
	return `/* stackstead */ do $ss$ declare r record; begin
  execute format('alter database %I owner to %I', '` + dst + `', (select pg_get_userbyid(datdba) from pg_database where datname = '` + src + `'));
  if (select datacl from pg_database where datname = '` + src + `') is not null then
    execute format('revoke all on database %I from public', '` + dst + `');
    for r in select a.grantee, a.privilege_type, a.is_grantable from pg_database d, aclexplode(d.datacl) a where d.datname = '` + src + `' loop
      execute format('grant %s on database %I to %s%s', r.privilege_type, '` + dst + `',
        case when r.grantee = 0 then 'public' else quote_ident(pg_get_userbyid(r.grantee)) end,
        case when r.is_grantable then ' with grant option' else '' end);
    end loop;
  end if;
  for r in select s.setrole, split_part(c, '=', 1) as k, substr(c, strpos(c, '=') + 1) as v
    from pg_db_role_setting s join pg_database d on d.oid = s.setdatabase, unnest(s.setconfig) c where d.datname = '` + src + `' loop
    if r.setrole = 0 then
      execute format('alter database %I set %I = %L', '` + dst + `', r.k, r.v);
    else
      execute format('alter role %I in database %I set %I = %L', pg_get_userbyid(r.setrole), '` + dst + `', r.k, r.v);
    end if;
  end loop;
end $ss$`
}

func isDiskFull(err error) bool { return errors.Is(err, syscall.ENOSPC) }

func diskError(err error) error {
	if isDiskFull(err) {
		return snapshotError("The disk on this server is full, so the snapshot could not be written. The earlier snapshots are kept.")
	}
	return err
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " ")
}

// ContainerExec runs a command in a running container (docker.Driver).
type ContainerExec interface {
	ExecIn(ctx context.Context, name string, cmd []string, stdin io.Reader, stdout io.Writer) (string, error)
}

// restoreHold keeps the reconciler from starting a database's apps again
// while a restore runs.
const restoreHold = 2 * time.Hour

// snapshotJob takes or restores a snapshot of the database j.Service, in its
// running container.
func (r *Reconciler) snapshotJob(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(msg string) proto.JobResult {
		res.OK, res.Message = false, msg
		return res
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot run commands in containers. Update the helper.")
	}
	name, err := r.runningContainer(ctx, j.Service.ID)
	if err != nil {
		return fail("The database is not running on this server, so " + map[proto.JobKind]string{proto.JobSnapshot: "no snapshot was taken.", proto.JobRestore: "it was not restored."}[j.Kind])
	}
	root := r.SnapshotRoot
	if root == "" {
		root = SnapshotRoot
	}
	s := &Snapshots{Root: root, Exec: func(ctx context.Context, cmd []string, in io.Reader, out io.Writer) (string, error) {
		return ex.ExecIn(ctx, name, cmd, in, out)
	}}
	var ref *proto.DBRef
	if j.Snapshot != nil {
		ref = j.Snapshot.Database
	} else if j.Restore != nil {
		ref = j.Restore.Database
	}
	s.User, s.DB = ref.PGUser(), ref.PGName()
	if ref != nil {
		s.Also = ref.Also
	}
	switch {
	case j.Kind == proto.JobSnapshot && j.Snapshot != nil:
		snap, err := s.Take(ctx, j.Service.ID, j.Snapshot.DeploymentID, j.Snapshot.Commit, j.Snapshot.Keep, j.Snapshot.MaxBytes)
		var big *TooBigError
		switch {
		case errors.As(err, &big):
			res = fail(err.Error())
			res.TooBig, res.SizeBytes = true, big.Size
		case err != nil:
			return fail(err.Error())
		default:
			res.Snapshot = &snap
		}
		return res
	case j.Kind == proto.JobRestore && j.Restore != nil:
		// The apps stop first and start again after, whatever happened.
		for _, app := range j.Restore.Apps {
			r.Hold(app, restoreHold)
			cs, _ := r.Driver.List(ctx, app.ID)
			for _, c := range cs {
				if c.State == "running" {
					_ = r.stopOnPurpose(ctx, c.Name, app.StopGrace)
				}
			}
		}
		defer func() {
			for _, app := range j.Restore.Apps {
				r.Release(app.ID)
			}
			_ = r.Heal(context.WithoutCancel(ctx))
		}()
		note, err := s.Restore(ctx, j.Service.ID, j.Restore.Path, j.Restore.SHA256)
		if err != nil {
			return fail(err.Error())
		}
		res.Detail = note
		return res
	}
	return fail("The job did not say which snapshot.")
}

// runningContainer names a service's running container.
func (r *Reconciler) runningContainer(ctx context.Context, serviceID string) (string, error) {
	cs, err := r.Driver.List(ctx, serviceID)
	if err != nil {
		return "", err
	}
	for _, c := range cs {
		if c.State == "running" {
			return c.Name, nil
		}
	}
	return "", errors.New("not running")
}

// dumpSize writes a snapshot's size for people: 61 MB, 412 KB, 150 bytes.
func dumpSize(n int64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}
