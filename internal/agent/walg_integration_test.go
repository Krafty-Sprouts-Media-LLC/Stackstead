// A real database sending its changes through the spool: PostgreSQL 18
// copies each WAL file into its spool folder, and the helper, outside the
// container, sends it with WAL-G at its pinned checksum to an S3 bucket
// (rclone serve s3, as the backup tests use). The file is sent under the
// timeline's prefix, encrypted: it reads back with the database's key and
// not without it, and it leaves the spool only once sent. Nothing of the
// key or the storage is in the container. It needs Docker on Linux
// (make test-docker PKGS=./internal/agent/).
package agent_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestWALSegmentSentEncrypted(t *testing.T) {
	ctx := context.Background()
	walg := &agent.WALG{Dir: t.TempDir()}
	if err := walg.Ensure(ctx); err != nil {
		t.Fatal(err)
	}
	w := newRealWorld(t)
	spool := filepath.Join(t.TempDir(), "walspool")
	w.d.WALSpoolRoot = spool
	w.r.WALSpoolRoot = spool
	pushed := 0
	w.r.WALPush = func(ctx context.Context, env []string, file string) error {
		// The helper runs as root and so reads postgres's files; a test run
		// as another user takes them over with sudo first.
		if os.Geteuid() != 0 {
			if out, err := exec.Command("sudo", "-n", "chown", strings.TrimSpace(idU(t)), file).CombinedOutput(); err != nil {
				t.Skipf("not root, and sudo cannot hand over postgres's file: %v %s", err, out)
			}
		}
		pushed++
		return walg.Push(ctx, env, file)
	}

	id := uuid.NewString()
	tl := "0a1"
	ds := proto.DesiredService{ID: id, Name: "orders-db", Image: "postgres:18", Replicas: 1, OneCopyAtATime: true,
		Command: append([]string{"postgres"}, proto.ArchiveFlags(tl)...), StopGrace: 10 * time.Second,
		Env: map[string]string{"POSTGRES_USER": "app", "POSTGRES_PASSWORD": "pw", "POSTGRES_DB": "app"}}
	prefix := "stackstead/wal/" + id + "/" + tl
	if err := w.r.Apply(ctx, proto.Desired{Revision: 1, Services: []proto.DesiredService{ds},
		Archives: []proto.Archive{{ServiceID: id, Timeline: tl, Repo: w.repo, Prefix: prefix, Wrapped: w.wrapped}}}); err != nil {
		t.Fatal(err)
	}
	if os.Geteuid() != 0 {
		// Not root: the folders could not be given to postgres (uid 999), so
		// they are opened to it instead, for the test only.
		for _, d := range []string{filepath.Join(spool, id), filepath.Join(spool, id, tl)} {
			if err := os.Chmod(d, 0o777); err != nil {
				t.Fatal(err)
			}
		}
	}
	name := proto.ContainerName(ds, 1)
	t.Cleanup(func() { _ = w.d.RemoveWithVolumes(context.Background(), name) })
	run := func(argv ...string) string {
		t.Helper()
		var out bytes.Buffer
		if msg, err := w.d.ExecIn(ctx, name, argv, nil, &out); err != nil {
			t.Fatalf("%v: %v %s", argv, err, msg)
		}
		return strings.TrimSpace(out.String())
	}
	psql := func(sql string) string { t.Helper(); return run("psql", "-U", "app", "-d", "app", "-tAc", sql) }
	deadline := time.Now().Add(2 * time.Minute)
	for {
		// Over TCP: the image's first-start server, which answers on its
		// socket before it has made the database, listens on no address.
		if _, err := w.d.ExecIn(ctx, name, []string{"pg_isready", "-h", "127.0.0.1", "-U", "app", "-d", "app"}, nil, &bytes.Buffer{}); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the database did not start")
		}
		time.Sleep(time.Second)
	}
	if got := psql(`select setting from pg_settings where name = 'archive_mode'`); got != "on" {
		t.Fatalf("archive_mode = %s", got)
	}
	marker := "row-" + uuid.NewString()
	psql(`create table orders (note text)`)
	psql(`insert into orders values ('` + marker + `')`)
	// The WAL file the row is in; earlier ones may be spooled first.
	seg := psql(`select pg_walfile_name(pg_current_wal_lsn())`)
	psql(`select pg_switch_wal()`)
	for deadline = time.Now().Add(2 * time.Minute); ; {
		got := psql(`select coalesce(last_archived_wal, '') || '|' || failed_count || '|' || coalesce(last_failed_wal, '') from pg_stat_archiver`)
		if parts := strings.Split(got, "|"); parts[0] != "" && parts[0] >= seg {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("nothing spooled: %s", got)
		}
		time.Sleep(2 * time.Second)
	}
	// Nothing of the key or the storage inside the container: not in its
	// environment, not in any file it can see.
	env := run("env")
	for _, leak := range []string{w.repo.SecretKey, "WALG_", "AWS_"} {
		if strings.Contains(env, leak) {
			t.Fatalf("the container's environment holds %q", leak)
		}
	}
	// Only WAL files (and copies of them being made) are in the spool (they are postgres's own, so a test
	// run as another user cannot read them before they are handed over).
	_ = filepath.WalkDir(spool, func(path string, d os.DirEntry, err error) error {
		name := strings.TrimSuffix(strings.TrimPrefix(d.Name(), "."), ".part") // a copy being made
		if err == nil && !d.IsDir() && !walName.MatchString(name) {
			t.Errorf("the spool holds %s", path)
		}
		return nil
	})
	file := filepath.Join(spool, id, tl, seg)
	if _, err := os.Stat(file); err != nil {
		t.Fatalf("the WAL file is not in the spool: %v", err)
	}
	if errs := w.r.SendSpooled(ctx); len(errs) != 0 {
		t.Fatal(errs)
	}
	if _, err := os.Stat(file); !os.IsNotExist(err) || pushed == 0 {
		t.Fatalf("the sent file stayed in the spool: %v (pushed %d)", err, pushed)
	}
	// What PostgreSQL says about copying, read in its own container: its
	// pg_wal, nothing failing; the sent second is the WAL file's own time.
	w.r.GuardSpools(ctx)
	var reported bool
	for _, st := range w.r.WALStates() {
		if st.ServiceID == id && st.Timeline == tl {
			reported = true
			if st.PGWALBytes <= 0 || st.ArchiveFailing || st.LastSentAt.IsZero() || st.LastSentAt.After(time.Now()) {
				t.Fatalf("state = %+v", st)
			}
		}
	}
	if !reported {
		t.Fatal("no state for the database")
	}
	// What is left in the spool holds nothing of the storage's secret.
	if out, err := exec.Command("grep", "-rls", w.repo.SecretKey, spool).CombinedOutput(); err == nil || len(bytes.TrimSpace(out)) > 0 {
		t.Fatalf("the spool holds the storage's secret: %s", out)
	}
	key, err := agent.WALGKey(w.key, id)
	if err != nil {
		t.Fatal(err)
	}
	fetch := func(k []byte) (string, error) {
		env, err := agent.WALGEnv(k, w.repo, prefix, walg.Dir)
		if err != nil {
			return "", err
		}
		out := filepath.Join(t.TempDir(), "seg")
		cmd := exec.Command(walg.Bin(), "wal-fetch", seg, out)
		cmd.Env = env
		if msg, err := cmd.CombinedOutput(); err != nil {
			return "", &execErr{err, string(msg)}
		}
		b, err := os.ReadFile(out)
		return string(b), err
	}
	// With the database's key it reads back, the row in it.
	got, err := fetch(key)
	if err != nil || !strings.Contains(got, marker) {
		t.Fatalf("fetch with the key: %v (marker found %v)", err, strings.Contains(got, marker))
	}
	// Without it, not.
	if got, err := fetch(make([]byte, agent.WALGKeySize)); err == nil && strings.Contains(got, marker) {
		t.Fatal("the sent file read back without the key")
	}

	// A base backup (task 2): WAL-G in a one-off beside the database, never
	// in it, sees the data folder at PostgreSQL's own path and reaches it on
	// its 127.0.0.1.
	w.r.WALG = walg
	db := &proto.DBRef{ServiceID: id, Engine: "postgres", User: "app", Name: "app"}
	res := w.r.RunJobWith(ctx, proto.Job{ID: "b1", Kind: proto.JobPITRBase, Timeout: 5 * time.Minute, Backup: &proto.BackupJob{
		Repo: w.repo, Wrapped: w.wrapped, Database: db,
		PITR: &proto.PITRJob{ServiceID: id, Prefix: prefix, KeepFrom: time.Now().Add(-7 * 24 * time.Hour)}}}, nil)
	if !res.OK || res.Backup == nil || res.Backup.Base == nil || !strings.HasPrefix(res.Backup.Base.Name, "base_") || res.Backup.Base.Bytes <= 0 {
		t.Fatalf("base backup = %+v %+v", res, res.Backup)
	}
	list := func() string {
		env, err := agent.WALGEnv(key, w.repo, prefix, walg.Dir)
		if err != nil {
			t.Fatal(err)
		}
		out, err := walg.Run(ctx, env, "backup-list", "--json")
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	if got := list(); !strings.Contains(got, res.Backup.Base.Name) {
		t.Fatalf("the storage does not list the base backup: %s", got)
	}
	// Still nothing of the key or the storage in the database's container.
	if env := run("env"); strings.Contains(env, w.repo.SecretKey) || strings.Contains(env, "WALG_") {
		t.Fatal("the base backup left a secret in the database's environment")
	}
	// A named moment (task 4): a restore point in a real database, its WAL
	// file switched, spooled and sent, so the control server can see it was.
	mpoint := "stackstead-" + uuid.NewString()
	mres := w.r.RunJob(ctx, proto.Job{ID: "m1", Kind: proto.JobDBQuery, Timeout: time.Minute, DBQuery: &proto.DBQueryJob{Database: *db,
		Mode: proto.DBQueryMoment, Point: mpoint}})
	if !mres.OK || mres.DBQuery == nil || mres.DBQuery.Moment == nil || len(mres.DBQuery.Moment.WALFile) != 24 {
		t.Fatalf("moment = %+v", mres)
	}
	mfile := mres.DBQuery.Moment.WALFile
	for deadline = time.Now().Add(2 * time.Minute); ; {
		if got := psql(`select coalesce(last_archived_wal, '') from pg_stat_archiver`); got >= mfile {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("the moment's WAL file %s was not spooled", mfile)
		}
		time.Sleep(time.Second)
	}
	if errs := w.r.SendSpooled(ctx); len(errs) != 0 {
		t.Fatal(errs)
	}
	if st := w.r.WALStates(); len(st) != 1 || st[0].LastSentFile < mfile {
		t.Fatalf("the moment's WAL file was not confirmed sent: %+v", st)
	}

	// Restore to a second (task 5): rows written before and after it; the
	// copy built beside, on new volumes, has the first and not the second.
	baseName := res.Backup.Base.Name
	psql(`create table steps (n int)`)
	psql(`insert into steps values (1)`)
	cut := psql(`select to_char(clock_timestamp() at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`)
	time.Sleep(1500 * time.Millisecond)
	psql(`insert into steps values (2)`)
	idle := psql(`select to_char(clock_timestamp() at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS.US"Z"')`)
	end := psql(`select pg_walfile_name(pg_current_wal_lsn())`)
	psql(`select pg_switch_wal()`)
	for deadline = time.Now().Add(2 * time.Minute); ; {
		if got := psql(`select coalesce(last_archived_wal, '') from pg_stat_archiver`); got >= end {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s was not spooled", end)
		}
		time.Sleep(time.Second)
	}
	if errs := w.r.SendSpooled(ctx); len(errs) != 0 {
		t.Fatal(errs)
	}
	info, err := w.d.Beside(ctx, name)
	if err != nil {
		t.Fatal(err)
	}
	const stepsSQL = `select coalesce(string_agg(n::text, ',' order by n), '') || '|' || pg_is_in_recovery() from steps`
	build := func(suffix string, target proto.PITRJob) (proto.JobResult, map[string]string) {
		t.Helper()
		into := map[string]string{}
		for _, m := range info.Volumes {
			into[m.Volume] = m.Volume + "-r" + suffix
			t.Cleanup(func() { _ = w.d.RemoveVolume(context.Background(), m.Volume+"-r"+suffix) })
		}
		target.ServiceID, target.Prefix, target.Base, target.Into = id, prefix, baseName, into
		if target.LastFile == "" {
			target.LastFile = end
		}
		return w.r.RunJobWith(ctx, proto.Job{ID: "r-" + suffix, Kind: proto.JobPITRRestore, Timeout: 10 * time.Minute, Backup: &proto.BackupJob{
			Repo: w.repo, Wrapped: w.wrapped, Database: db, PITR: &target}}, nil), into
	}
	restoreTo := func(suffix string, target proto.PITRJob, query string) (*proto.PITRRestored, string) {
		t.Helper()
		res, into := build(suffix, target)
		if !res.OK || res.Backup == nil || res.Backup.Restored == nil {
			t.Fatalf("restore to %+v = %s", target, res.Message)
		}
		// Start PostgreSQL on the copy's volumes alone and read the rows.
		var mounts []docker.Mount
		for _, m := range info.Volumes {
			m.Volume = into[m.Volume]
			mounts = append(mounts, m)
		}
		var out bytes.Buffer
		if msg, err := w.d.RunOnce(ctx, docker.OneShot{Image: info.Image, Mounts: mounts, Env: []string{"Q=" + query}, Entrypoint: []string{"sh", "-c", `
			D="${PGDATA:-/var/lib/postgresql/data}"
			grep -q stackstead "$D/postgresql.auto.conf" && { echo "recovery settings left behind" >&2; exit 2; }
			[ ! -e "$D/recovery.signal" ] || { echo "still in recovery" >&2; exit 2; }
			gosu postgres postgres -D "$D" -c listen_addresses= -c unix_socket_directories=/tmp >/tmp/pg.log 2>&1 &
			for i in $(seq 1 60); do
				if r=$(gosu postgres psql -X -h /tmp -U app -d app -tAc "$Q" 2>/dev/null); then echo "$r"; exit 0; fi
				sleep 1
			done
			cat /tmp/pg.log >&2; exit 1`}}, nil, &out); err != nil {
			t.Fatalf("reading the copy: %v %s", err, msg)
		}
		return res.Backup.Restored, strings.TrimSpace(out.String())
	}
	at, _ := time.Parse(time.RFC3339Nano, cut)
	done, rows := restoreTo("pitrone", proto.PITRJob{TargetTime: at}, stepsSQL)
	if rows != "1|false" || done.ReachedEnd {
		t.Fatalf("restored to %s: rows %q, %+v", cut, rows, done)
	}
	// Nothing changed between the last change and the second asked for:
	// it replays to the end of what was sent, and says what it last
	// replayed.
	at, _ = time.Parse(time.RFC3339Nano, idle)
	done, rows = restoreTo("pitrtwo", proto.PITRJob{TargetTime: at}, stepsSQL)
	if rows != "1,2|false" || !done.ReachedEnd || done.LastChange.IsZero() || done.LastChange.After(at) {
		t.Fatalf("restored to an idle %s: rows %q, %+v", idle, rows, done)
	}
	// The named moment, made before the table: the marker row, no table yet.
	// A moment whose place is not in the files fetched fails; it never
	// goes to the end instead.
	n, _ := strconv.ParseUint(mfile[8:], 16, 64)
	before := fmt.Sprintf("%s%08X%08X", mfile[:8], (n-1)>>32, (n-1)&0xFF)
	if (n & 0xFF) == 0 {
		t.Fatalf("the moment's file %s begins a log number", mfile)
	}
	if res, _ := build("pitrfour", proto.PITRJob{TargetName: mpoint, LastFile: before}); res.OK ||
		!strings.Contains(res.Message, "The moment's place is not in its changes") {
		t.Fatalf("a moment past the files fetched = %+v", res)
	}
	done, rows = restoreTo("pitrthree", proto.PITRJob{TargetName: mpoint, LastFile: mfile},
		`select count(*) || '|' || (to_regclass('steps') is null) || '|' || pg_is_in_recovery() from orders where note = '`+marker+`'`)
	if rows != "1|true|false" || done.ReachedEnd {
		t.Fatalf("restored to the moment: rows %q, %+v", rows, done)
	}

	// The generation removed whole.
	res = w.r.RunJobWith(ctx, proto.Job{ID: "d1", Kind: proto.JobPITRDrop, Timeout: 5 * time.Minute, Backup: &proto.BackupJob{
		Repo: w.repo, Wrapped: w.wrapped, PITR: &proto.PITRJob{ServiceID: id, Prefix: prefix}}}, nil)
	if !res.OK {
		t.Fatalf("drop = %s", res.Message)
	}
	if got := strings.TrimSpace(list()); got != "[]" && got != "" {
		t.Fatalf("after the removal: %s", got)
	}
	if _, err := fetch(key); err == nil {
		t.Fatal("a sent change outlived its generation's removal")
	}
}

// walName is a WAL segment, history or backup label file's name.
var walName = regexp.MustCompile(`^[0-9A-F]{8}([0-9A-F]{16}(\.[0-9A-F]{8}\.backup|\.partial)?|\.history)$`)

func idU(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("id", "-u").Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

type execErr struct {
	err error
	msg string
}

func (e *execErr) Error() string { return e.err.Error() + ": " + e.msg }
