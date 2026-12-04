// A PostgreSQL part that holds more than one database (#733) is backed up
// as one file, databases.tar, in one restore point, so each database is
// copied, kept, restored and removed with the part as one. A part with one
// database keeps database.dump as before, byte for byte.
//
// databases.tar is a plain tar: README.txt first, then each database's
// pg_dump (its own compressed format) in parts of at most 16 MB, named
// <database>/<number>.part, in order. A dump's size is not known until it
// ends, and a tar entry must say its size first; parts let the dump stream
// through without being written to disk. By hand:
//
//	restic dump <point> databases.tar | tar x
//	cat app/*.part > app.dump     # then pg_restore -d app app.dump
package agent

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// pgBundleFile is the file a PostgreSQL part with more than one database
// is backed up as.
const pgBundleFile = "databases.tar"

// pgBundlePart is the most of a dump one tar entry holds.
var pgBundlePart = 16 << 20

// pgBundleReadme says what the file holds, for a person who finds it.
func pgBundleReadme(names []string) string {
	return "Stackstead backup of a PostgreSQL part with " + strconv.Itoa(len(names)) + " databases: " + strings.Join(names, ", ") + ".\n" +
		"Each database is its pg_dump (custom format) in parts, in order. To get one back:\n" +
		"  tar xf databases.tar\n" +
		"  cat <database>/*.part > <database>.dump\n" +
		"  pg_restore -d <database> <database>.dump\n"
}

// writePGBundle writes each of names' dumps, as dump writes them, into a
// tar on out. A dump that fails fails the whole file, so a backup never
// keeps a database part way.
func writePGBundle(ctx context.Context, names []string, dump func(ctx context.Context, name string, w io.Writer) error, out io.Writer) error {
	for _, n := range names {
		if !pgIdentRe.MatchString(n) || n == "." || n == ".." {
			return fmt.Errorf("%q is not a database name Stackstead writes into a backup", n)
		}
	}
	tw := tar.NewWriter(out)
	at := time.Unix(0, 0)
	readme := pgBundleReadme(names)
	if err := tw.WriteHeader(&tar.Header{Name: "README.txt", Mode: 0o600, Size: int64(len(readme)), ModTime: at}); err != nil {
		return err
	}
	if _, err := io.WriteString(tw, readme); err != nil {
		return err
	}
	buf := make([]byte, pgBundlePart)
	for _, name := range names {
		pr, pw := io.Pipe()
		var dumpErr error
		done := make(chan struct{})
		go func() {
			dumpErr = dump(ctx, name, pw)
			_ = pw.CloseWithError(dumpErr)
			close(done)
		}()
		for i := 0; ; i++ {
			n, rerr := io.ReadFull(pr, buf)
			// Every database has at least one part, even an empty dump.
			if n > 0 || i == 0 {
				if err := tw.WriteHeader(&tar.Header{Name: fmt.Sprintf("%s/%06d.part", name, i), Mode: 0o600, Size: int64(n), ModTime: at}); err != nil {
					_ = pr.CloseWithError(err)
					<-done
					return err
				}
				if _, err := tw.Write(buf[:n]); err != nil {
					_ = pr.CloseWithError(err)
					<-done
					return err
				}
			}
			if errors.Is(rerr, io.EOF) || errors.Is(rerr, io.ErrUnexpectedEOF) {
				break
			}
			if rerr != nil {
				<-done
				return fmt.Errorf("the dump of %s failed: %w", name, rerr)
			}
		}
		<-done
		if dumpErr != nil {
			return fmt.Errorf("the dump of %s failed: %w", name, dumpErr)
		}
	}
	return tw.Close()
}

// readPGBundle reads a databases.tar from in and gives each database's dump,
// whole, to each, one database at a time, in the file's order. each may
// stop reading early (pg_restore --schema-only reads only what it needs):
// the rest of that database is skipped. An error from each ends the read.
func readPGBundle(in io.Reader, each func(name string, dump io.Reader) error) error {
	tr := tar.NewReader(in)
	var (
		cur     string
		pw      *io.PipeWriter
		done    chan struct{}
		eachErr error
	)
	// finish ends the database being read with cause (nil: it ended whole)
	// and gives each's answer.
	finish := func(cause error) error {
		if pw == nil {
			return nil
		}
		_ = pw.CloseWithError(cause)
		<-done
		pw = nil
		return eachErr
	}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			_ = finish(err)
			return fmt.Errorf("the backup file could not be read: %w", err)
		}
		name, _, ok := strings.Cut(h.Name, "/")
		if !ok || !strings.HasSuffix(h.Name, ".part") {
			continue // README.txt
		}
		// The main database keeps its own name (an imported one may have
		// capitals, - or .); the others are Stackstead's.
		if !pgIdentRe.MatchString(name) || name == "." || name == ".." {
			_ = finish(io.ErrUnexpectedEOF)
			return fmt.Errorf("the backup file names a database Stackstead does not make: %q", name)
		}
		if name != cur {
			if err := finish(nil); err != nil {
				return err
			}
			cur = name
			var pr *io.PipeReader
			pr, pw = io.Pipe()
			done = make(chan struct{})
			go func(name string) {
				eachErr = each(name, pr)
				// What each did not read is skipped, not an error.
				_ = pr.CloseWithError(io.ErrClosedPipe)
				close(done)
			}(name)
		}
		if _, err := io.Copy(pw, tr); err != nil && !errors.Is(err, io.ErrClosedPipe) {
			_ = finish(err)
			return err
		}
	}
	return finish(nil)
}

// pgReserved are names a part's other database may not have.
var pgReserved = map[string]bool{"postgres": true, "template0": true, "template1": true}

// pgMakeDatabase makes name in the part whose main database is db, run as
// owner, and gives it to the data role as the main one is, so each part's
// own user works in it (#740). A database that is there already is only
// given to the data role again.
func pgMakeDatabase(ctx context.Context, exec DBExec, owner, db, name string) error {
	switch {
	case !pgIdentRe.MatchString(owner) || !pgIdentRe.MatchString(db):
		return errors.New("the part's owner user or main database has characters Stackstead does not write into commands")
	case !userNameRe.MatchString(name) || pgReserved[name] || name == db:
		return fmt.Errorf("%q is not a name Stackstead makes a database with", name)
	}
	var out strings.Builder
	if se, err := exec(ctx, []string{"psql", "-X", "-tA", "-U", owner, "-d", db, "-c",
		"/* stackstead */ select 1 from pg_database where datname = '" + name + "'"}, nil, &out); err != nil {
		return errors.New(pgError(se, err))
	}
	if strings.TrimSpace(out.String()) == "" {
		// create database runs alone, outside any transaction.
		if se, err := exec(ctx, []string{"psql", "-X", "-q", "-U", owner, "-d", db, "-v", "ON_ERROR_STOP=1", "-c",
			`/* stackstead */ create database "` + name + `"`}, nil, io.Discard); err != nil && !strings.Contains(se, "already exists") {
			return errors.New(pgError(se, err))
		}
	}
	if se, err := exec(ctx, []string{"psql", "-X", "-q", "-U", owner, "-d", name, "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(dataRoleSQL(owner, name)), io.Discard); err != nil {
		return errors.New(pgError(se, err))
	}
	return nil
}

// pgUserExtras does a user job's work in a part's other databases: on a
// make or ensure, each is made if it is missing (a name recorded whose
// making was cut short, #733) and what the owner made there goes to the
// data role, as in the main one; on a drop, what the user owns there goes
// to the owner, so the user can then be removed (a role that owns anything
// in any database cannot be).
func pgUserExtras(ctx context.Context, exec DBExec, op, user, owner, db string, also []string) error {
	for _, name := range also {
		if op != "drop" {
			if err := pgMakeDatabase(ctx, exec, owner, db, name); err != nil {
				return fmt.Errorf("in %s: %w", name, err)
			}
			continue
		}
		if !userNameRe.MatchString(name) {
			return fmt.Errorf("%q is not a database Stackstead makes", name)
		}
		script := `/* stackstead */ do $ss$ begin
  if exists (select 1 from pg_roles where rolname = '` + user + `') then
    execute 'reassign owned by "` + user + `" to "` + owner + `"';
    execute 'drop owned by "` + user + `"';
  end if;
end $ss$;
`
		if se, err := exec(ctx, []string{"psql", "-X", "-q", "-U", owner, "-d", name, "-v", "ON_ERROR_STOP=1", "-f", "-"},
			strings.NewReader(script), io.Discard); err != nil {
			if strings.Contains(se, "does not exist") {
				continue // never made: the user owns nothing there
			}
			return fmt.Errorf("in %s: %s", name, pgError(se, err))
		}
	}
	return nil
}

// pgEnsureAlso makes each of the part's other databases that is missing
// before it is read whole (a backup, an upgrade): a name recorded whose
// making was cut short is then an empty database, not a backup that fails
// every night.
func pgEnsureAlso(ctx context.Context, exec DBExec, owner, db string, also []string) error {
	if len(also) == 0 {
		return nil
	}
	for _, n := range also {
		if !userNameRe.MatchString(n) {
			return fmt.Errorf("%q is not a database Stackstead makes", n)
		}
	}
	var out strings.Builder
	if se, err := exec(ctx, []string{"psql", "-X", "-tA", "-U", owner, "-d", db, "-c",
		"/* stackstead */ select datname from pg_database where datname in ('" + strings.Join(also, "', '") + "')"}, nil, &out); err != nil {
		return errors.New(pgError(se, err))
	}
	have := strings.Fields(out.String())
	for _, n := range also {
		if slices.Contains(have, n) {
			continue
		}
		if err := pgMakeDatabase(ctx, exec, owner, db, n); err != nil {
			return fmt.Errorf("the database %s could not be made: %w", n, err)
		}
	}
	return nil
}

// pgDumpBundle writes every one of names' dumps, run as user, as one
// databases.tar on out.
func pgDumpBundle(ctx context.Context, exec DBExec, user string, names []string, out io.Writer) error {
	return writePGBundle(ctx, names, func(ctx context.Context, name string, w io.Writer) error {
		se, err := exec(ctx, []string{"pg_dump", "-U", user, "-d", name, "--format=custom"}, nil, w)
		if err != nil {
			if s := strings.TrimSpace(lastLines(se, 3)); s != "" {
				return fmt.Errorf("%s (%w)", s, err)
			}
		}
		return err
	}, out)
}

// pgLoadBundle loads a databases.tar, read by open (as often as it needs),
// into the database copy whose main database is db: each database into its
// own, made first when missing. Each of also the file does not hold (added
// since the backup) is given its live data by keep, so a restore never
// empties it (#733 review); with no keep the load fails rather than leave
// it empty. keep reports false when it made one empty, as there was no
// live part to keep (a restore test): that one is not counted. kept names
// those given live data. The
// tables keep their owners as a single dump's do (#808): the roles every
// database's schema names are made first, and a database that will not
// load with them loads again without. It gives each table's rows, those of
// the other databases named database/table.
func pgLoadBundle(ctx context.Context, into DBExec, user, db string, also []string, open func(io.Writer) error, source DBExec, sourceUser string,
	keep func(name string) (bool, error)) (owners ownersNote, counts []proto.Count, kept []string, err error) {
	for _, name := range also {
		if err := pgMakeDatabase(ctx, into, user, db, name); err != nil {
			return ownersNote{}, nil, nil, fmt.Errorf("could not make the database %s in the copy: %w", name, err)
		}
	}
	// read runs each over the file once; the file's own error, when each
	// stopped reading it, is no cause.
	read := func(each func(name string, dump io.Reader) error) error {
		pr, pw := io.Pipe()
		opened := make(chan error, 1)
		go func() {
			err := open(pw)
			_ = pw.CloseWithError(err)
			opened <- err
		}()
		err := readPGBundle(pr, each)
		_ = pr.CloseWithError(io.ErrClosedPipe)
		oerr := <-opened
		if err != nil {
			return err
		}
		if oerr != nil && !pipeClosed(oerr.Error()) {
			return fmt.Errorf("could not read the backup file: %w", oerr)
		}
		return nil
	}
	var names []string
	var schema bytes.Buffer
	var schemaErr error
	if err := read(func(name string, dump io.Reader) error {
		names = append(names, name)
		if name != db {
			if err := pgMakeDatabase(ctx, into, user, db, name); err != nil {
				return fmt.Errorf("could not make the database %s in the copy: %w", name, err)
			}
		}
		if se, err := into(ctx, []string{"pg_restore", "--schema-only", "-f", "-"}, dump, &schema); err != nil && schemaErr == nil {
			schemaErr = errors.New(strings.TrimSpace(lastLines(se, 3) + " " + err.Error()))
		}
		return nil
	}); err != nil {
		return ownersNote{}, nil, nil, err
	}
	flags, owners := pgKeepOwners(ctx, into, user, db, schema.Bytes(), schemaErr, source, sourceUser)
	load := func(name string, dump io.Reader, flags []string) (string, error) {
		return into(ctx, append([]string{"pg_restore", "-U", user, "-d", name, "--clean", "--if-exists", "--exit-on-error", "--single-transaction"}, flags...), dump, io.Discard)
	}
	again := map[string]bool{}
	if err := read(func(name string, dump io.Reader) error {
		se, err := load(name, dump, flags)
		if err == nil {
			return nil
		}
		if flags == nil && ownersError(se, err) {
			// As with one dump: a role the schema names was missed. --clean
			// drops what this try loaded.
			again[name] = true
			if owners.none == "" {
				owners = ownersNote{none: ownersFailed(se, err)}
			}
			return nil
		}
		return fmt.Errorf("the dump of %s did not load: %s", name, strings.TrimSpace(se+" "+err.Error()))
	}); err != nil {
		return owners, nil, nil, err
	}
	if len(again) > 0 {
		if err := read(func(name string, dump io.Reader) error {
			if !again[name] {
				return nil
			}
			if se, err := load(name, dump, noOwnerFlags); err != nil {
				return fmt.Errorf("the dump of %s did not load: %s", name, strings.TrimSpace(se+" "+err.Error()))
			}
			return nil
		}); err != nil {
			return owners, nil, nil, err
		}
	}
	all := slices.Clone(names)
	for _, name := range also {
		if slices.Contains(all, name) {
			continue
		}
		if keep == nil {
			return owners, nil, nil, fmt.Errorf("%s is not in this backup, and its live data could not be read to keep it, so nothing was restored", name)
		}
		ok, err := keep(name)
		if err != nil {
			return owners, nil, nil, fmt.Errorf("%s is not in this backup, and its live data could not be kept: %w", name, err)
		}
		if ok {
			all, kept = append(all, name), append(kept, name)
		}
	}
	for _, name := range all {
		var out bytes.Buffer
		if se, err := into(ctx, []string{"psql", "-X", "-U", user, "-d", name, "-tA", "-F", "|", "-c", countRows}, nil, &out); err != nil {
			return owners, nil, nil, fmt.Errorf("the database %s loaded, but its tables could not be counted: %s", name, strings.TrimSpace(se+" "+err.Error()))
		}
		for _, line := range strings.Split(out.String(), "\n") {
			t, n, ok := strings.Cut(line, "|")
			if !ok {
				continue
			}
			if name != db {
				t = name + "/" + t
			}
			v, _ := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
			counts = append(counts, proto.Count{Name: t, N: v})
		}
	}
	return owners, counts, kept, nil
}

// pgCarry copies the database name, as it is now in the live part (from),
// into the copy (into), whose main database is db: a restore point that
// does not hold a database the part has now keeps its live data instead
// of emptying it (#733 review). It loads in one transaction, with the
// tables' owners when they can be made, else as the copy's own user, and
// hands what it loaded to the data role as every database of the part.
func pgCarry(ctx context.Context, from DBExec, fromUser string, into DBExec, user, db, name string) error {
	return pgCarryFrom(ctx, from, fromUser, name, into, user, db, name)
}

// pgCarryFrom is pgCarry reading the live database fromDB.
func pgCarryFrom(ctx context.Context, from DBExec, fromUser, fromDB string, into DBExec, user, db, name string) error {
	if err := pgMakeDatabase(ctx, into, user, db, name); err != nil {
		return fmt.Errorf("could not make it in the copy: %w", err)
	}
	var schema bytes.Buffer
	var schemaErr error
	if se, err := from(ctx, []string{"pg_dump", "-U", fromUser, "-d", fromDB, "--schema-only"}, nil, &schema); err != nil {
		schemaErr = errors.New(strings.TrimSpace(lastLines(se, 3) + " " + err.Error()))
	}
	flags, _ := pgKeepOwners(ctx, into, user, db, schema.Bytes(), schemaErr, from, fromUser)
	load := func(flags []string) (stderr string, dumpErr, err error) {
		pr, pw := io.Pipe()
		done := make(chan struct{})
		go func() {
			defer close(done)
			var se string
			se, dumpErr = from(ctx, []string{"pg_dump", "-U", fromUser, "-d", fromDB, "--format=custom"}, nil, pw)
			if dumpErr != nil {
				dumpErr = errors.New(strings.TrimSpace(lastLines(se, 3) + " " + dumpErr.Error()))
			}
			_ = pw.CloseWithError(dumpErr)
		}()
		stderr, err = into(ctx, append([]string{"pg_restore", "-U", user, "-d", name, "--clean", "--if-exists", "--exit-on-error", "--single-transaction"}, flags...), pr, io.Discard)
		_ = pr.CloseWithError(io.ErrClosedPipe)
		<-done
		return stderr, dumpErr, err
	}
	se, dumpErr, err := load(flags)
	if flags == nil && ownersError(se, err) {
		se, dumpErr, err = load(noOwnerFlags)
	}
	switch {
	case dumpErr != nil && (err == nil || !pipeClosed(dumpErr.Error())):
		return fmt.Errorf("could not read it from the live database: %w", dumpErr)
	case err != nil:
		return fmt.Errorf("it did not load: %s", strings.TrimSpace(lastLines(se, 3)+" "+err.Error()))
	}
	// What loaded as the copy's own user goes to the data role.
	return pgMakeDatabase(ctx, into, user, db, name)
}

// carryFrozen is the database a frozen carry reads: a copy of the live one
// made while nobody can connect to it.
const carryFrozen = "stackstead_carry"

// pgCarryFrozen is pgCarry just before Apply switches the copy in (#733
// review): the live database is closed first (no one can connect, those
// connected are ended), so a write after this is refused rather than lost,
// then copied whole inside PostgreSQL (create database ... template) and
// the copy carried. It stays closed: the switch replaces it, and a failed
// Apply opens it again (pgReopen). Any error here opens it again at once.
func pgCarryFrozen(ctx context.Context, from DBExec, fromUser string, into DBExec, user, db, name string) (err error) {
	if !userNameRe.MatchString(name) || !pgIdentRe.MatchString(fromUser) {
		return fmt.Errorf("%q is not a database Stackstead carries", name)
	}
	maint := func(ctx context.Context, sql string) error {
		se, err := from(ctx, []string{"psql", "-X", "-q", "-U", fromUser, "-d", "postgres", "-v", "ON_ERROR_STOP=1", "-c", "/* stackstead */ " + sql}, nil, io.Discard)
		if err != nil {
			return errors.New(pgError(se, err))
		}
		return nil
	}
	_ = maint(ctx, `drop database if exists "`+carryFrozen+`" with (force)`)
	defer func() {
		_ = maint(context.WithoutCancel(ctx), `drop database if exists "`+carryFrozen+`" with (force)`)
		if err != nil {
			_ = pgReopen(context.WithoutCancel(ctx), from, fromUser, []string{name})
		}
	}()
	// The copy made while closed is a second full copy of the database on
	// the live part's disk: look first, before anything is closed (#733
	// review 4).
	if err := carryRoom(ctx, from, fromUser, name); err != nil {
		return err
	}
	if err := maint(ctx, `alter database "`+name+`" allow_connections false`); err != nil {
		return fmt.Errorf("could not close it for the last copy: %w", err)
	}
	for try := 0; ; try++ {
		_ = maint(ctx, `select count(pg_terminate_backend(pid)) from pg_stat_activity where datname = '`+name+`' and pid <> pg_backend_pid()`)
		// FILE_COPY copies the files without writing each page to WAL as
		// well (the WAL_LOG default since PostgreSQL 15), so the room looked
		// at above is enough (#733 review 5).
		err := maint(ctx, `create database "`+carryFrozen+`" template "`+name+`" strategy file_copy`)
		if err == nil {
			break
		}
		if try >= 20 || ctx.Err() != nil {
			return fmt.Errorf("could not copy it while closed (the copy needs free disk as large as the database): %w", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(250 * time.Millisecond):
		}
	}
	return pgCarryFrom(ctx, from, fromUser, carryFrozen, into, user, db, name)
}

// carryRoom says when the live part's disk cannot hold a second copy of
// name, with a tenth to spare. When the sizes cannot be read it lets the
// copy try: its failure then says what it needs.
func carryRoom(ctx context.Context, from DBExec, user, name string) error {
	var size bytes.Buffer
	if _, err := from(ctx, []string{"psql", "-X", "-q", "-U", user, "-d", "postgres", "-tA", "-c",
		"/* stackstead */ select pg_database_size('" + name + "')"}, nil, &size); err != nil {
		return nil
	}
	need, err := strconv.ParseInt(strings.TrimSpace(size.String()), 10, 64)
	if err != nil {
		return nil
	}
	var df bytes.Buffer
	if _, err := from(ctx, []string{"sh", "-c", `df -Pk "${PGDATA:-/var/lib/postgresql/data}"`}, nil, &df); err != nil {
		return nil
	}
	free, ok := dfFree(df.String())
	if !ok {
		return nil
	}
	if want := need + need/10; free < want {
		return fmt.Errorf("its last copy needs about %s free on the live part's disk for a second copy while it is closed, and %s is free; free some space, then apply again",
			sizeWords(want), sizeWords(free))
	}
	return nil
}

// dfFree reads the free bytes from `df -Pk`'s second line.
func dfFree(out string) (int64, bool) {
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) < 2 {
		return 0, false
	}
	f := strings.Fields(lines[len(lines)-1])
	if len(f) < 4 {
		return 0, false
	}
	kb, err := strconv.ParseInt(f[3], 10, 64)
	if err != nil {
		return 0, false
	}
	return kb << 10, true
}

// pgReopen lets connections into each of names again: a failed Apply, or
// an Undo, after pgCarryFrozen closed them.
func pgReopen(ctx context.Context, exec DBExec, user string, names []string) error {
	var errs []error
	for _, n := range names {
		if !userNameRe.MatchString(n) {
			errs = append(errs, fmt.Errorf("%q is not a database Stackstead opens", n))
			continue
		}
		if se, err := exec(ctx, []string{"psql", "-X", "-q", "-U", user, "-d", "postgres", "-v", "ON_ERROR_STOP=1", "-c",
			`/* stackstead */ alter database "` + n + `" allow_connections true`}, nil, io.Discard); err != nil && !strings.Contains(se, "does not exist") {
			errs = append(errs, errors.New(pgError(se, err)))
		}
	}
	return errors.Join(errs...)
}
