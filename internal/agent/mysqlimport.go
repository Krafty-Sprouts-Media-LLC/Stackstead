// Bringing an existing MariaDB or MySQL's data into a managed part (#96,
// decision 0020 section 7). Two sources, one way in:
//
//   - a Compose stack's data volume that already holds data: copied into a
//     throwaway volume, and read there by a server of the exact image the
//     data last ran on, started with --skip-grant-tables --skip-networking
//     (and --upgrade=NONE on MySQL 8.0.16 and later), so crash recovery and
//     anything else it writes lands on the copy. The volume is mounted
//     read-only for the copy and nothing else, and never adopted;
//   - a running MariaDB/MySQL app part (Make it a managed database): its
//     other sessions are ended and it is made read-only for the copy (a
//     global read lock held in a session of its own on MariaDB, whose
//     read_only does not stop root; super_read_only on MySQL), and dumped
//     as root, with the password in a file only root reads inside it.
//
// Either way the source prints what it holds (its version, each database's
// size and objects, every table's rows), then section 2's dump, which
// streams into the new part. Each database gets a locked owner user first,
// and every definer in the dump becomes its database's owner as it passes,
// rewritten only at the start of a statement, never in row data. Then the
// apps' users are made on the databases they are given, and the new part
// must match: every object and every table's rows, every definer an owner,
// every view read, and each app's user signs in and reads its tables.
package agent

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mysqlImportDriver is what an import needs from this server's Docker.
type mysqlImportDriver interface {
	ContainerExec
	Stop(ctx context.Context, id string, grace time.Duration) error
	RunOnce(ctx context.Context, o docker.OneShot, stdin io.Reader, stdout io.Writer) (string, error)
	HasImage(ctx context.Context, ref string) bool
	VolumeHolders(ctx context.Context, name string) ([]docker.VolumeHolder, error)
	EnsureVolume(ctx context.Context, name string, labels map[string]string) error
	RemoveVolume(ctx context.Context, name string) error
	VolumeDir(ctx context.Context, name string) (string, error)
}

// mysqlDumpMark is the line between what a source holds and its dump.
const mysqlDumpMark = "-- stackstead: the dump starts here"

// mysqlImport runs a JobMySQLImport.
func (r *Reconciler) mysqlImport(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	out := &proto.MySQLImportResult{}
	res.MySQLImport = out
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	m := j.MySQLImport
	if m == nil || (m.Volume == "") == (m.Part == "") {
		return fail("An import needs either a volume or a part to read.")
	}
	d, ok := r.Driver.(mysqlImportDriver)
	if !ok {
		return fail("This helper cannot run an import.")
	}
	if !m.Look && !m.Writable {
		if !proto.MySQLLike(m.Into.Engine) {
			return fail("Only a MariaDB or MySQL part can take the data.")
		}
		for _, u := range m.Users {
			if !mysqlUserRe.MatchString(u.Name) || !passwordRe.MatchString(u.Password) {
				return fail("The user %s is not one Stackstead makes.", u.Name)
			}
			for _, db := range u.Databases {
				if !mysqlDBRe.MatchString(db) || proto.MySQLSystemDatabase(db) {
					return fail("The database name %s is not one Stackstead writes into commands.", db)
				}
			}
		}
	}
	var msg string
	if m.Volume != "" {
		msg = r.importVolume(ctx, d, m, out)
	} else {
		msg = r.importPart(ctx, d, m, out)
	}
	if msg != "" {
		return fail("%s", msg)
	}
	return res
}

// mysqlSource is the source's own programs and how they sign in, for the
// script that prints what it holds and dumps it.
type mysqlSource struct {
	engine  string // the source's engine: its dump's flags
	connect string // shell: sets CONN to the client's sign-in options
}

// mysqlSourceSQL prints the source's version, each database's size and
// objects, as V, S and O lines.
func mysqlSourceSQL() string {
	sys := mysqlSystemSQL()
	return `SELECT 'V', VERSION();
SELECT 'S', s.SCHEMA_NAME, COALESCE(SUM(t.DATA_LENGTH + t.INDEX_LENGTH), 0) FROM information_schema.SCHEMATA s
  LEFT JOIN information_schema.TABLES t ON t.TABLE_SCHEMA = s.SCHEMA_NAME WHERE s.SCHEMA_NAME NOT IN ` + sys + ` GROUP BY s.SCHEMA_NAME ORDER BY s.SCHEMA_NAME;
SELECT 'O', x.* FROM (` + mysqlObjectsSQL() + `) x;`
}

// mysqlRowsSQL writes, for each table, the statement that prints its rows
// as a T line.
func mysqlRowsSQL() string {
	// A name inside '…': ' and \ doubled. A name inside ¬…¬ (a backquote,
	// put in last): ¬ doubled.
	quoted := func(col string) string { return `REPLACE(REPLACE(` + col + `, '\\', '\\\\'), '''', '''''')` }
	named := func(col string) string { return `REPLACE(` + col + `, '¬', '¬¬')` }
	return strings.ReplaceAll(`SELECT CONCAT('SELECT ''T'', ''', `+quoted("TABLE_SCHEMA")+`, '/', `+quoted("TABLE_NAME")+`, ''', COUNT(*) FROM ¬', `+
		named("TABLE_SCHEMA")+`, '¬.¬', `+named("TABLE_NAME")+`, '¬;') FROM information_schema.TABLES
  WHERE TABLE_SCHEMA NOT IN `+mysqlSystemSQL()+` AND TABLE_TYPE IN ('BASE TABLE', 'SYSTEM VERSIONED') ORDER BY TABLE_SCHEMA, TABLE_NAME`, "¬", "`")
}

// mysqlSourceScript prints what the source holds and, unless look, its
// dump after mysqlDumpMark. $1 is "look" or "move", $2 the V/S/O
// statements, $3 the T statements' writer, $4 the dump's flags, $5 what a
// part with no databases of its own dumps as.
func (s mysqlSource) script() string {
	return `set -e
C=$(command -v mariadb || command -v mysql)
D=$(command -v mariadb-dump || command -v mysqldump)
` + s.connect + `
"$C" $CONN -N -B -e "$2"
[ "$1" = look ] && exit 0
R=$(mktemp)
"$C" $CONN -N -B -r -e "$3" > "$R"
"$C" $CONN -N -B < "$R"
rm -f "$R"
DBS=$("$C" $CONN -N -B -e "SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME NOT IN ` + mysqlSystemSQL() + `")
echo '` + mysqlDumpMark + `'
if [ -z "$DBS" ]; then printf '%s' "$5"; exit 0; fi
"$D" $CONN $4 --databases $DBS
`
}

// args are the script's arguments after "sh -c script sh".
func (s mysqlSource) args(look bool) []string {
	mode := "move"
	if look {
		mode = "look"
	}
	flags := []string{proto.MySQLMaxPacket, "--single-transaction", "--routines", "--events", "--triggers", "--hex-blob", "--default-character-set=utf8mb4"}
	if s.engine == proto.EngineMySQL {
		flags = append(flags, "--set-gtid-purged=OFF")
	}
	return []string{mode, mysqlSourceSQL(), mysqlRowsSQL(), strings.Join(flags, " "), mysqlNoDatabases}
}

// mysqlHeld is what a source printed before its dump.
type mysqlHeld struct {
	version string
	sizes   []proto.MySQLFound
	objects map[string]proto.DBObjects
	rows    map[string]int64
}

// readHeld reads the source's lines up to the dump's mark (or the end).
func readHeld(br *bufio.Reader) (mysqlHeld, bool, error) {
	h := mysqlHeld{objects: map[string]proto.DBObjects{}, rows: map[string]int64{}}
	for {
		line, err := br.ReadString('\n')
		l := strings.TrimRight(line, "\n")
		if l == mysqlDumpMark {
			return h, true, nil
		}
		if l != "" {
			f := strings.Split(l, "\t")
			switch {
			case f[0] == "V" && len(f) == 2:
				h.version = f[1]
			case f[0] == "S" && len(f) == 3:
				n, _ := strconv.ParseInt(f[2], 10, 64)
				h.sizes = append(h.sizes, proto.MySQLFound{Name: f[1], Bytes: n})
			case f[0] == "O" && len(f) == 8:
				n := make([]int64, 6)
				for i := range n {
					n[i], _ = strconv.ParseInt(f[i+2], 10, 64)
				}
				h.objects[f[1]] = proto.DBObjects{Database: f[1], Tables: n[0], Views: n[1], Procedures: n[2], Functions: n[3], Triggers: n[4], Events: n[5]}
			case f[0] == "T" && len(f) == 3:
				n, _ := strconv.ParseInt(f[2], 10, 64)
				h.rows[f[1]] = n
			default:
				return h, false, fmt.Errorf("the source printed a line Stackstead does not read: %.80q", l)
			}
		}
		if err == io.EOF {
			return h, false, nil
		}
		if err != nil {
			return h, false, err
		}
	}
}

// databases are the held databases' names, checked.
func (h mysqlHeld) databases() ([]string, error) {
	out := make([]string, 0, len(h.sizes))
	for _, s := range h.sizes {
		if !mysqlDBRe.MatchString(s.Name) {
			return nil, fmt.Errorf("the database %q has characters Stackstead does not write into commands", s.Name)
		}
		if len(proto.MySQLOwner(s.Name)) > 32 {
			return nil, fmt.Errorf("the database %q has a name too long for its owner", s.Name)
		}
		out = append(out, s.Name)
	}
	return out, nil
}

var (
	mysqlVersionRe = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)
)

// sourceEngine is the engine a version string is of.
func sourceEngine(version string) string {
	if strings.Contains(strings.ToLower(version), "mariadb") {
		return proto.EngineMariaDB
	}
	return proto.EngineMySQL
}

// versionParts are a version's numbers, or nil.
func versionParts(version string) []int {
	m := mysqlVersionRe.FindStringSubmatch(version)
	if m == nil {
		return nil
	}
	out := make([]int, 3)
	for i := range out {
		out[i], _ = strconv.Atoi(m[i+1])
	}
	return out
}

// lineAbove says whether version's line (its first two numbers) is above
// line's: a move from it into line would move the data down.
func lineAbove(version, line string) bool {
	v, l := versionParts(version), versionParts(line+".0")
	if v == nil || l == nil {
		return true
	}
	if v[0] != l[0] {
		return v[0] > l[0]
	}
	return v[1] > l[1]
}

// importRoom is why the server has no room for need bytes, or "". It keeps
// a tenth of the disk free, or 2 GB if that is more, so the other parts on
// the server keep working (decision 0020 section 7).
func (r *Reconciler) importRoom(ctx context.Context, volume string, need int64) string {
	free, total, err := r.restoreDisk(ctx, volume)
	if err != nil {
		return "Could not measure the free space on this server: " + err.Error()
	}
	spare := max(int64(total/10), 2<<30)
	if r.DiskFree != nil {
		f, err := r.DiskFree()
		if err != nil {
			return "Could not measure the free space on this server: " + err.Error()
		}
		free = uint64(f)
	}
	if want := need + spare; int64(free) < want {
		name := r.desiredServerName()
		if name == "" {
			name = "this server"
		}
		return fmt.Sprintf("Not enough room: %s needs %s free (the copy and the new database, and %s kept free so the other parts keep working), has %s. Free some space, then try again.",
			name, gbWords(want), gbWords(spare), gbWords(int64(free)))
	}
	return ""
}

// importVolume looks at, or moves, a stack's data volume.
func (r *Reconciler) importVolume(ctx context.Context, d mysqlImportDriver, m *proto.MySQLImportJob, out *proto.MySQLImportResult) string {
	if err := SafeName(m.Volume); err != nil {
		return "The volume " + err.Error() + "."
	}
	// Only a volume that is not there is empty: any other error, on a
	// volume the control server just found, fails and holds the import,
	// so a site's data is never left behind for an empty database (review
	// of #1485, blocker 5a).
	dir, err := d.VolumeDir(ctx, m.Volume)
	switch {
	case err != nil && docker.IsNotFound(err):
		out.Empty = true
		return ""
	case err != nil:
		return "Could not read the volume " + m.Volume + ": " + err.Error()
	}
	holders, err := d.VolumeHolders(ctx, m.Volume)
	if err != nil {
		return "Could not see what holds the volume " + m.Volume + ": " + err.Error()
	}
	var running []string
	var last *docker.VolumeHolder
	for i, h := range holders {
		if h.Running {
			running = append(running, h.Name)
		}
		if last == nil && !h.OneOff {
			last = &holders[i]
		}
	}
	if len(running) > 0 {
		return fmt.Sprintf("The volume %s is in use by %s. Stop the old stack first, then import again.", m.Volume, strings.Join(running, ", "))
	}
	size, measured := volumeSize(dir)
	if !measured {
		var b bytes.Buffer
		if _, err := d.RunOnce(ctx, docker.OneShot{Image: m.Image, Entrypoint: []string{"sh", "-c", "du -sk /from | cut -f1"},
			Mounts: []docker.Mount{{Volume: m.Volume, Target: "/from", ReadOnly: true}}}, nil, &b); err == nil {
			kb, _ := strconv.ParseInt(strings.TrimSpace(b.String()), 10, 64)
			size, measured = kb<<10, true
		}
	}
	if measured && size == 0 {
		out.Empty = true
		return ""
	}
	out.Bytes = size
	switch {
	case last == nil:
		out.ImageWords = "No container that held it is left (docker compose down removes them), so the version its data last ran on is not known."
	case !d.HasImage(ctx, last.ImageID):
		out.ImageWords = "The image its data last ran on is no longer on this server."
	default:
		out.Image = last.ImageID
	}
	if out.Image == "" {
		if m.Look {
			return ""
		}
		return "The volume's data cannot be read safely: " + out.ImageWords + " Nothing was changed."
	}
	if !m.Look && m.Image != out.Image {
		return "The volume's data last ran on another image than the import was planned with. Nothing was changed; import again."
	}
	ver, err := imageServerVersion(ctx, d, out.Image)
	if err != nil {
		return "Could not read the version of the image the data last ran on: " + err.Error()
	}
	out.Engine, out.Version = sourceEngine(ver), versionString(ver)
	out.Room = r.importRoom(ctx, m.Volume, 2*size)
	if m.Look {
		return ""
	}
	if out.Room != "" {
		return out.Room
	}
	// The copy.
	cp := "ss-import-" + randomHex(6)
	if err := d.EnsureVolume(ctx, cp, map[string]string{docker.LabelOneOff: "true"}); err != nil {
		return "Could not make the volume for the copy: " + err.Error()
	}
	defer func() { _ = d.RemoveVolume(context.WithoutCancel(ctx), cp) }()
	if se, err := d.RunOnce(ctx, docker.OneShot{Image: out.Image, User: "0", Entrypoint: []string{"sh", "-c", "cp -a /from/. /to/"},
		Mounts: []docker.Mount{{Volume: m.Volume, Target: "/from", ReadOnly: true}, {Volume: cp, Target: "/to"}}}, nil, io.Discard); err != nil {
		return "Could not copy the volume: " + strings.TrimSpace(lastLines(se, 3)+" "+err.Error())
	}
	server := "--skip-grant-tables --skip-networking"
	if p := versionParts(ver); out.Engine == proto.EngineMySQL && p != nil && (p[0] > 8 || p[0] == 8 && (p[1] > 0 || p[2] >= 16)) {
		server += " --upgrade=NONE"
	}
	src := mysqlSource{engine: out.Engine, connect: `B=$(command -v mariadbd || command -v mysqld)
"$B" --user=mysql --datadir=/var/lib/mysql ` + server + ` --socket=/tmp/stackstead.sock --pid-file=/tmp/stackstead.pid --log-error=/tmp/stackstead.err &
i=0; until "$C" --socket=/tmp/stackstead.sock -uroot -e 'SELECT 1' >/dev/null 2>&1; do
  i=$((i+1)); if [ $i -gt 1200 ] || ! kill -0 $! 2>/dev/null; then tail -n 5 /tmp/stackstead.err >&2; exit 1; fi; sleep 0.5; done
CONN="--socket=/tmp/stackstead.sock -uroot"`}
	run := func(ctx context.Context, stdout io.Writer) (string, error) {
		return d.RunOnce(ctx, docker.OneShot{Image: out.Image, User: "0", Network: "none",
			Entrypoint: append([]string{"sh", "-c", src.script(), "sh"}, src.args(false)...),
			Mounts:     []docker.Mount{{Volume: cp, Target: "/var/lib/mysql"}}}, nil, stdout)
	}
	return r.moveInto(ctx, d, m, out, run)
}

// imageServerVersion is the server's --version line in image.
func imageServerVersion(ctx context.Context, d mysqlImportDriver, image string) (string, error) {
	var b bytes.Buffer
	se, err := d.RunOnce(ctx, docker.OneShot{Image: image, User: "0", Network: "none",
		Entrypoint: []string{"sh", "-c", `B=$(command -v mariadbd || command -v mysqld) || exit 3; exec "$B" --version`}}, nil, &b)
	if err != nil {
		return "", errors.New(strings.TrimSpace(lastLines(se, 2) + " " + err.Error()))
	}
	v := strings.TrimSpace(b.String())
	if versionParts(v) == nil {
		return "", fmt.Errorf("it said %.80q", v)
	}
	return v, nil
}

// versionString is the version in a server's --version line or VERSION().
func versionString(v string) string {
	if m := regexp.MustCompile(`\d+\.\d+\.\d+(-MariaDB)?`).FindString(v); m != "" {
		return strings.TrimSuffix(m, "-MariaDB")
	}
	return v
}

// partConnect writes root's [client] file from the first bytes of stdin
// into a file only root reads, removed when the script ends, and signs in
// with it over the part's own socket.
func partConnect(n int) string {
	return `umask 077; F=$(mktemp); trap 'rm -f "$F"' EXIT
dd bs=1 count=` + strconv.Itoa(n) + ` of="$F" status=none
CONN="--defaults-extra-file=$F"`
}

// partSQL runs sql in the running part as root.
func partSQL(ctx context.Context, d mysqlImportDriver, name, cnf, sql string, stdout io.Writer) (string, error) {
	script := partConnect(len(cnf)) + `
C=$(command -v mariadb || command -v mysql)
"$C" $CONN -N -B`
	return d.ExecIn(ctx, name, []string{"sh", "-c", script}, io.MultiReader(strings.NewReader(cnf), strings.NewReader(sql+";\n")), stdout)
}

// mysqlStillReadOnly reads MySQL's super_read_only and how long the server
// has run: the copy relies on the first, and a restart (a smaller uptime)
// would have turned it off for a moment (#1463 item 43).
func mysqlStillReadOnly(ctx context.Context, d mysqlImportDriver, name, cnf string) (on bool, uptime int64, err error) {
	// SHOW STATUS works without performance_schema, which a small server
	// may have off.
	var out bytes.Buffer
	if se, err := partSQL(ctx, d, name, cnf, "SELECT @@GLOBAL.super_read_only; SHOW GLOBAL STATUS LIKE 'Uptime'", &out); err != nil {
		return false, 0, errors.New(mysqlError(se, err))
	}
	f := strings.Fields(out.String()) // "1", "Uptime", "12345"
	if len(f) != 3 || f[1] != "Uptime" {
		return false, 0, fmt.Errorf("unexpected answer %q", out.String())
	}
	up, err := strconv.ParseInt(f[2], 10, 64)
	if err != nil {
		return false, 0, err
	}
	return f[0] == "1", up, nil
}

// mysqlUptimeSlack is the seconds the uptime may lag the clock between two
// reads (rounding, a slow answer) before it counts as a restart.
const mysqlUptimeSlack = 5

// lastCheckWait bounds the check before the old copy stops, which runs
// under the heal lock.
const lastCheckWait = 30 * time.Second

// importPart looks at, or moves, a running MariaDB/MySQL app part.
func (r *Reconciler) importPart(ctx context.Context, d mysqlImportDriver, m *proto.MySQLImportJob, out *proto.MySQLImportResult) string {
	if m.Writable {
		// An undo: the part may be held stopped since a copy that ended
		// before the switch; it runs again, as it was.
		if err := r.releaseImportHold(m.Part); err != nil {
			return "Could not let the database start again: " + err.Error()
		}
		if r.importHeldWas(ctx, m.Part) {
			_ = r.Heal(ctx)
		}
		if m.ReleaseOnly {
			return "" // an owner made it writable by hand (#1574)
		}
	}
	name, err := r.runningContainer(ctx, m.Part)
	if err != nil && m.Writable {
		name, err = r.waitRunningContainer(ctx, m.Part, 2*time.Minute)
	}
	if err != nil {
		return "The database is not running, so it can't be read."
	}
	if m.RootPassword == "" {
		return "Root's password is not known, so the databases can't be listed or dumped."
	}
	cnf := proto.MySQLClientConfig("root", m.RootPassword)
	hide := func(s string) string { return strings.ReplaceAll(s, m.RootPassword, "…") }
	var b bytes.Buffer
	if se, err := partSQL(ctx, d, name, cnf, mysqlSourceSQL(), &b); err != nil {
		return hide("Root did not sign in to the database: " + mysqlError(se, err))
	}
	held, _, err := readHeld(bufio.NewReader(&b))
	if err != nil {
		return err.Error()
	}
	out.Engine, out.Version, out.Databases = sourceEngine(held.version), versionString(held.version), held.sizes
	if out.Engine == proto.EngineMySQL {
		var was bytes.Buffer
		if se, err := partSQL(ctx, d, name, cnf, "SELECT @@GLOBAL.read_only, @@GLOBAL.super_read_only", &was); err != nil {
			return hide("Could not read whether the database is read-only: " + mysqlError(se, err))
		}
		f := strings.Fields(was.String())
		if len(f) != 2 || !onOff(f[0]) || !onOff(f[1]) {
			return "Could not read whether the database is read-only."
		}
		out.ReadOnly, out.SuperReadOnly = f[0], f[1]
	}
	if m.Writable {
		if out.Engine == proto.EngineMySQL {
			// As it was before the copy (the look read it), never simply off.
			ro, sro := cmp.Or(m.ReadOnly, "0"), cmp.Or(m.SuperReadOnly, "0")
			if !onOff(ro) || !onOff(sro) {
				return "The read-only settings to put back are not 0 or 1."
			}
			if se, err := partSQL(ctx, d, name, cnf, "SET GLOBAL super_read_only = "+sro+"; SET GLOBAL read_only = "+ro, io.Discard); err != nil {
				return hide("Could not make the database writable again: " + mysqlError(se, err))
			}
		}
		return ""
	}
	for _, s := range held.sizes {
		out.Bytes += s.Bytes
	}
	out.Room = r.importRoom(ctx, "", out.Bytes)
	if m.Look {
		return ""
	}
	if out.Room != "" {
		return out.Room
	}
	// Read-only for the copy: the other sessions are ended, then MySQL's
	// super_read_only stops every writer, root too; MariaDB's read_only
	// does not stop root, so a session of the helper's own holds a global
	// read lock for the whole copy.
	end := `SELECT CONCAT('KILL ', ID, ';') FROM information_schema.PROCESSLIST WHERE ID <> CONNECTION_ID() AND COMMAND NOT IN ('Daemon', 'Binlog Dump') AND USER NOT IN ('system user', 'event_scheduler')`
	var kills bytes.Buffer
	if se, err := partSQL(ctx, d, name, cnf, end, &kills); err != nil {
		return hide("Could not end the database's open sessions: " + mysqlError(se, err))
	}
	for _, k := range strings.Split(strings.TrimSpace(kills.String()), "\n") {
		if k = strings.TrimSuffix(strings.TrimSpace(k), ";"); strings.HasPrefix(k, "KILL ") {
			_, _ = partSQL(ctx, d, name, cnf, k, io.Discard) // a session gone meanwhile is fine
		}
	}
	// On success the old database stops while still read-only, and stays
	// stopped (importhold.go): a writer the apps' stop missed (a cron, a
	// second site, a tunnel) is refused, never told it wrote what the new
	// part will not have. Only a failure makes it writable again.
	stopped := false
	var lock *readLock
	var upAtStart int64
	var readAt time.Time
	if out.Engine == proto.EngineMySQL {
		if se, err := partSQL(ctx, d, name, cnf, "SET GLOBAL super_read_only = ON", io.Discard); err != nil {
			return hide("Could not make the database read-only: " + mysqlError(se, err))
		}
		// Put back first, so any failure below leaves it writable again.
		defer func() {
			if !stopped {
				_, _ = partSQL(context.WithoutCancel(ctx), d, name, cnf, "SET GLOBAL super_read_only = "+out.SuperReadOnly+"; SET GLOBAL read_only = "+out.ReadOnly, io.Discard)
			}
		}()
		if _, upAtStart, err = mysqlStillReadOnly(ctx, d, name, cnf); err != nil {
			return hide("Could not read the database's state: " + err.Error())
		}
		readAt = time.Now()
	} else {
		if lock, err = holdReadLock(ctx, d, name, cnf); err != nil {
			return hide("Could not make the database read-only: " + err.Error())
		}
		defer lock.release()
	}
	src := mysqlSource{engine: out.Engine, connect: partConnect(len(cnf))}
	run := func(ctx context.Context, stdout io.Writer) (string, error) {
		se, err := d.ExecIn(ctx, name, append([]string{"sh", "-c", src.script(), "sh"}, src.args(false)...), strings.NewReader(cnf), stdout)
		if err == nil && lock != nil && lock.lost() {
			err = errors.New("the read lock was lost during the copy")
		}
		return hide(se), err
	}
	if msg := r.moveInto(ctx, d, m, out, run); msg != "" {
		return hide(msg)
	}
	// The last check runs inside the stop, after the hold and just before
	// the old copy stops: the wait for the heal lock can be long, and Docker
	// restarts a killed MySQL on its own, writable (review of PR 1523).
	last := func(ctx context.Context) string {
		if lock != nil {
			if err := lock.check(ctx); err != nil {
				return "The read lock on the old database was lost during the copy (" + err.Error() + "), so a write may have been missed. Nothing was changed."
			}
			return ""
		}
		// MySQL's last check, as MariaDB's lock.check: still read-only, and
		// not restarted since the copy began (#1463 item 43).
		on, up, err := mysqlStillReadOnly(ctx, d, name, cnf)
		switch {
		case err != nil:
			return hide("Could not check the old database after the copy (" + err.Error() + "), so a write may have been missed. Nothing was changed.")
		// Not restarted: its uptime has grown by the time since the first
		// read (a few seconds' slack). A smaller one means it started again,
		// however long the copy took (security review).
		case !on || up < upAtStart+int64(time.Since(readAt)/time.Second)-mysqlUptimeSlack:
			return "The old database restarted or stopped being read-only during the copy, so a write may have been missed. Nothing was changed."
		}
		return ""
	}
	if msg := r.stopHeldForImport(context.WithoutCancel(ctx), m.Part, name, last); msg != "" {
		return hide(msg)
	}
	stopped = true
	return ""
}

// stopHeldForImport holds part stopped and then stops its copy, while the
// lock or super_read_only still holds, all under the heal lock as
// stopForQuiet does (review of #1485, round 3). A heal that copied the held
// list before the hold would otherwise list the containers after the stop,
// find the copy stopped and start a fresh, writable one, which every later
// heal leaves running as held. The stop is marked as Stackstead's own, so
// it is not counted as a crash.
func (r *Reconciler) stopHeldForImport(ctx context.Context, part, name string, last func(context.Context) string) string {
	r.heal.Lock()
	defer r.heal.Unlock()
	if err := r.holdImportStopped(part); err != nil {
		return "Could not keep the old database stopped: " + err.Error()
	}
	// The copy is only good if nothing could write since it began: checked
	// here, with the hold on, so no heal restarts it in between.
	// Bounded: the heal lock is held, so a database that hangs must not
	// stop every heal. A check that runs out of time has failed.
	cctx, cancel := context.WithTimeout(ctx, lastCheckWait)
	msg := last(cctx)
	cancel()
	if msg != "" {
		_ = r.releaseImportHold(part)
		return msg
	}
	if err := r.stopOnPurpose(ctx, name, 2*time.Minute); err != nil {
		_ = r.releaseImportHold(part)
		return "Could not stop the old database after the copy: " + err.Error() + ". Nothing was changed."
	}
	return ""
}

// onOff says v is one of MySQL's 0 or 1.
func onOff(v string) bool { return v == "0" || v == "1" }

// importHeldWas says part has no running copy: held until now, or stopped.
func (r *Reconciler) importHeldWas(ctx context.Context, part string) bool {
	_, err := r.runningContainer(ctx, part)
	return err != nil
}

// waitRunningContainer waits for a running copy of service.
func (r *Reconciler) waitRunningContainer(ctx context.Context, service string, wait time.Duration) (string, error) {
	end := time.Now().Add(wait)
	for {
		name, err := r.runningContainer(ctx, service)
		if err == nil || time.Now().After(end) {
			return name, err
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// readLock is a global read lock held in a session of its own.
type readLock struct {
	in   *io.PipeWriter
	done chan struct{}
	said *lockSaid
	id   string // the session's CONNECTION_ID()
}

// lockSessionTimeout keeps the lock's idle session open for any copy: a
// server tuned with a short wait_timeout (WordPress hosts often use 60 to
// 600 seconds) would otherwise close it, and the lock with it, while the
// client still runs (review of #1485, blocker 2).
const lockSessionTimeout = "31536000"

// holdReadLock takes MariaDB's global read lock in a session that lasts
// until release, and returns once it is held, with the session's id.
func holdReadLock(ctx context.Context, d mysqlImportDriver, name, cnf string) (*readLock, error) {
	pr, pw := io.Pipe()
	said := &lockSaid{changed: make(chan struct{}, 1)}
	l := &readLock{in: pw, done: make(chan struct{}), said: said}
	failed := make(chan string, 1)
	// --skip-reconnect: a session the server closed must end the client,
	// never come back as a new session without the lock.
	script := partConnect(len(cnf)) + `
C=$(command -v mariadb || command -v mysql)
"$C" $CONN -N -B --unbuffered --skip-reconnect`
	go func() {
		defer close(l.done)
		se, err := d.ExecIn(context.WithoutCancel(ctx), name, []string{"sh", "-c", script}, pr, said)
		if err != nil {
			failed <- mysqlError(se, err)
		}
	}()
	first := cnf + "SET SESSION wait_timeout = " + lockSessionTimeout + ", net_read_timeout = " + lockSessionTimeout +
		", net_write_timeout = " + lockSessionTimeout + ";\nFLUSH TABLES WITH READ LOCK;\nSELECT CONCAT('locked:', CONNECTION_ID());\n"
	if _, err := io.WriteString(pw, first); err != nil {
		return nil, err
	}
	wait := time.After(5 * time.Minute)
	for {
		if id := said.value("locked:"); id != "" {
			l.id = id
			return l, nil
		}
		select {
		case <-said.changed:
		case msg := <-failed:
			_ = pw.Close()
			return nil, errors.New(msg)
		case <-l.done:
			return nil, errors.New("the session that held it ended")
		case <-wait:
			_ = pw.Close()
			return nil, errors.New("it was not granted within 5 minutes; a long query or a lock held elsewhere may be in the way")
		case <-ctx.Done():
			_ = pw.Close()
			return nil, ctx.Err()
		}
	}
}

// lost says the session holding the lock has ended.
func (l *readLock) lost() bool {
	select {
	case <-l.done:
		return true
	default:
		return false
	}
}

// check asks the lock's own session for its id again and waits for the
// answer: the same session, still open, still holds the lock. A session
// the server closed, or one that does not answer, fails it.
func (l *readLock) check(ctx context.Context) error {
	if l.lost() {
		return errors.New("its session ended")
	}
	n := l.said.count("still:")
	// The write is a pipe that can stall: it is waited on with the rest,
	// so the check never blocks past its 30 seconds (it runs under the
	// heal lock; review of PR 1523).
	wrote := make(chan error, 1)
	go func() {
		_, err := io.WriteString(l.in, "SELECT CONCAT('still:', CONNECTION_ID());\n")
		wrote <- err
	}()
	wait := time.After(30 * time.Second)
	for {
		if l.said.count("still:") > n {
			if id := l.said.last("still:"); id != l.id {
				return fmt.Errorf("its session changed from %s to %s", l.id, id)
			}
			return nil
		}
		select {
		case err := <-wrote:
			if err != nil {
				return errors.New("its session no longer takes commands")
			}
			wrote = nil // written: a nil channel is never ready again
		case <-l.said.changed:
		case <-l.done:
			return errors.New("its session ended")
		case <-wait:
			return errors.New("its session did not answer within 30 seconds")
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// release ends the session, and with it the lock.
func (l *readLock) release() {
	_ = l.in.Close()
	select {
	case <-l.done:
	case <-time.After(30 * time.Second):
	}
}

// lockSaid keeps what the lock's session printed, line by line, and says
// when it printed more.
type lockSaid struct {
	mu      sync.Mutex
	out     bytes.Buffer
	changed chan struct{}
}

func (w *lockSaid) Write(b []byte) (int, error) {
	w.mu.Lock()
	n, err := w.out.Write(b)
	w.mu.Unlock()
	select {
	case w.changed <- struct{}{}:
	default:
	}
	return n, err
}

// lines are the whole lines printed that start with prefix, without it.
func (w *lockSaid) lines(prefix string) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	var out []string
	text := w.out.String()
	if i := strings.LastIndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	} else {
		text = ""
	}
	for _, line := range strings.Split(text, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), prefix); ok {
			out = append(out, v)
		}
	}
	return out
}

func (w *lockSaid) value(prefix string) string { return w.last(prefix) }

func (w *lockSaid) last(prefix string) string {
	l := w.lines(prefix)
	if len(l) == 0 {
		return ""
	}
	return l[len(l)-1]
}

func (w *lockSaid) count(prefix string) int { return len(w.lines(prefix)) }

// moveInto runs the source's script, reads what it holds, makes each
// database's owner in the new part, streams the dump into it with each
// definer made its database's owner, makes the apps' users, and checks.
func (r *Reconciler) moveInto(ctx context.Context, d mysqlImportDriver, m *proto.MySQLImportJob, out *proto.MySQLImportResult, source func(context.Context, io.Writer) (string, error)) string {
	eng := m.Into.Engine
	into, err := r.runningContainer(ctx, m.Into.ServiceID)
	if err != nil {
		return "The new database is not running, so nothing could be moved into it."
	}
	if !waitMySQL(ctx, d, into, eng) {
		return "The new database did not take connections."
	}
	run := execIn(d, into)
	now, err := mysqlQuery(ctx, run, eng, "SELECT VERSION()")
	if err != nil || len(now) != 1 {
		return fmt.Sprintf("Could not read the new database's version: %v", err)
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	pr, pw := io.Pipe()
	sourced := make(chan string, 1)
	go func() {
		se, err := source(ctx, pw)
		if err != nil {
			msg := strings.TrimSpace(mysqlError(se, err))
			_ = pw.CloseWithError(errors.New(msg))
			sourced <- msg
			return
		}
		_ = pw.Close()
		sourced <- ""
	}()
	stop := func(msg string) string {
		cancel()
		_ = pr.CloseWithError(io.ErrClosedPipe)
		<-sourced
		return msg
	}
	br := bufio.NewReaderSize(pr, 64<<10)
	held, marked, err := readHeld(br)
	if err != nil || !marked {
		cancel()
		_ = pr.CloseWithError(io.ErrClosedPipe)
		if msg := <-sourced; msg != "" {
			return "The old database could not be read: " + msg
		}
		if err != nil {
			return "The old database could not be read: " + err.Error()
		}
		return "The old database could not be read: it ended before its dump."
	}
	if out.Version == "" {
		out.Engine, out.Version = sourceEngine(held.version), versionString(held.version)
	}
	if sourceEngine(held.version) != sourceEngine(now[0][0]) {
		return stop(fmt.Sprintf("The old database is %s and the new one %s: data moves only within one engine.", engineWords(sourceEngine(held.version)), engineWords(sourceEngine(now[0][0]))))
	}
	if lineAbove(held.version, strings.Join(strings.SplitN(versionString(now[0][0]), ".", 3)[:2], ".")) {
		return stop(fmt.Sprintf("The old database runs %s, newer than the new one's %s: Stackstead never moves a database down a version.", versionString(held.version), versionString(now[0][0])))
	}
	dbs, err := held.databases()
	if err != nil {
		return stop("Nothing was moved: " + err.Error())
	}
	out.Databases = held.sizes
	// Each database's owner, locked, before the dump names it.
	if len(dbs) > 0 {
		var b strings.Builder
		for _, db := range dbs {
			acct := "'" + proto.MySQLOwner(db) + "'@'%'"
			b.WriteString("CREATE USER IF NOT EXISTS " + acct + " ACCOUNT LOCK;\n")
			b.WriteString("GRANT ALL PRIVILEGES ON " + mysqlGrantName(db) + ".* TO " + acct + ";\n")
			out.Owners = append(out.Owners, proto.MySQLOwner(db))
		}
		if se, err := run(ctx, mysqlRoot(eng), strings.NewReader(b.String()), io.Discard); err != nil {
			return stop("Could not make the databases' owners: " + mysqlError(se, err))
		}
	}
	restorePacket, err := raisePacket(ctx, run, eng)
	if err != nil {
		return stop("The new database could not be readied for the dump: " + err.Error())
	}
	defer restorePacket()
	counter := newDumpCounter()
	lpr, lpw := io.Pipe()
	rw := newDefinerRewriter(lpw)
	go func() {
		_, err := io.Copy(io.MultiWriter(rw, counter), br)
		if err == nil {
			err = rw.Close()
		}
		_ = lpw.CloseWithError(err)
	}()
	se, loadErr := run(ctx, mysqlRoot(eng), lpr, io.Discard)
	_ = lpr.CloseWithError(io.ErrClosedPipe)
	_ = pr.CloseWithError(io.ErrClosedPipe)
	srcMsg := <-sourced
	switch {
	case srcMsg != "" && (loadErr == nil || !pipeClosed(srcMsg)):
		return "The dump of the old database failed, so the new one is not used: " + srcMsg
	case loadErr != nil:
		return "The new database did not take the dump: " + mysqlError(se, loadErr)
	case len(dbs) > 0 && !counter.complete:
		return "The dump of the old database ended before it was complete."
	}
	// The apps' users, on the databases they are given: every database
	// moved when none is named.
	for i := range m.Users {
		u := &m.Users[i]
		if len(u.Databases) == 0 {
			u.Databases = dbs
		}
		for _, db := range u.Databases {
			if !slices.Contains(dbs, db) {
				return fmt.Sprintf("The app's user %s is given the database %s, which the old database does not hold.", u.Name, db)
			}
		}
		se, err := run(ctx, mysqlRoot(eng), strings.NewReader(mysqlUserSQL(proto.DBUserEnsure, u.Name, u.Password, proto.MySQLCollation(eng), u.Databases, true)), io.Discard)
		if err != nil {
			return fmt.Sprintf("The data moved, but the user %s could not be made: %s", u.Name, strings.ReplaceAll(mysqlError(se, err), u.Password, "…"))
		}
	}
	saved, counts, err := mysqlCheck(ctx, run, eng)
	if err != nil {
		return "The data moved, but " + err.Error()
	}
	if msg := compareHeld(held, saved, counts); msg != "" {
		return "The data moved, but it does not match the old database: " + msg
	}
	if msg := checkOwners(ctx, run, eng); msg != "" {
		return "The data moved, but " + msg
	}
	for _, u := range m.Users {
		if err := mysqlUserReads(ctx, run, eng, u); err != nil {
			return fmt.Sprintf("The data moved, but %s could not read its tables: %v", u.Name, err)
		}
	}
	out.Saved, out.Tables = saved, counts
	return ""
}

// raisePacket gives the server the loader's packet limit while a dump
// loads, and returns how to put its own back.
func raisePacket(ctx context.Context, run DBExec, eng string) (func(), error) {
	set := func(n int) error {
		se, err := run(ctx, mysqlRoot(eng), strings.NewReader("SET GLOBAL max_allowed_packet = "+strconv.Itoa(n)+";\n"), io.Discard)
		if err != nil {
			return errors.New(mysqlError(se, err))
		}
		return nil
	}
	before, err := mysqlQuery(ctx, run, eng, "SELECT @@GLOBAL.max_allowed_packet")
	if err != nil || len(before) != 1 || len(before[0]) != 1 {
		return nil, fmt.Errorf("its packet limit could not be read: %v", err)
	}
	was, err := strconv.Atoi(before[0][0])
	if err != nil {
		return nil, err
	}
	if err := set(proto.MySQLMaxPacketBytes); err != nil {
		return nil, err
	}
	return func() { _ = set(was) }, nil
}

// compareHeld is how the new part differs from what the source held, or "".
func compareHeld(h mysqlHeld, saved *proto.BackupSaved, counts []proto.Count) string {
	var diffs []string
	got := map[string]proto.DBObjects{}
	for _, o := range saved.Objects {
		got[o.Database] = o
	}
	for name, want := range h.objects {
		g, ok := got[name]
		if !ok {
			diffs = append(diffs, "the database "+name+" is missing")
			continue
		}
		g.NotTransactional, want.NotTransactional = nil, nil
		if fmt.Sprint(g) != fmt.Sprint(want) {
			diffs = append(diffs, fmt.Sprintf("%s holds %d tables, %d views, %d procedures, %d functions, %d triggers and %d events, the old one %d, %d, %d, %d, %d and %d",
				name, g.Tables, g.Views, g.Procedures, g.Functions, g.Triggers, g.Events, want.Tables, want.Views, want.Procedures, want.Functions, want.Triggers, want.Events))
		}
	}
	for name := range got {
		if _, ok := h.objects[name]; !ok {
			diffs = append(diffs, "the database "+name+" was not in the old one")
		}
	}
	rows := map[string]int64{}
	for _, c := range counts {
		rows[c.Name] = c.N
	}
	for name, want := range h.rows {
		if g, ok := rows[name]; !ok {
			diffs = append(diffs, "the table "+name+" is missing")
		} else if g != want {
			diffs = append(diffs, fmt.Sprintf("the table %s has %d rows, the old one %d", name, g, want))
		}
	}
	if len(rows) != len(h.rows) {
		diffs = append(diffs, fmt.Sprintf("%d tables, the old one %d", len(rows), len(h.rows)))
	}
	slices.Sort(diffs)
	if len(diffs) > 5 {
		diffs = append(diffs[:5], fmt.Sprintf("and %d more", len(diffs)-5))
	}
	return strings.Join(diffs, "; ")
}

// checkOwners is the objects whose definer is not their database's owner,
// named, or "".
func checkOwners(ctx context.Context, run DBExec, eng string) string {
	sys := mysqlSystemSQL()
	rows, err := mysqlQuery(ctx, run, eng, `SELECT 'view', TABLE_SCHEMA, TABLE_NAME, DEFINER FROM information_schema.VIEWS WHERE TABLE_SCHEMA NOT IN `+sys+`
UNION ALL SELECT LOWER(ROUTINE_TYPE), ROUTINE_SCHEMA, ROUTINE_NAME, DEFINER FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA NOT IN `+sys+`
UNION ALL SELECT 'trigger', TRIGGER_SCHEMA, TRIGGER_NAME, DEFINER FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA NOT IN `+sys+`
UNION ALL SELECT 'event', EVENT_SCHEMA, EVENT_NAME, DEFINER FROM information_schema.EVENTS WHERE EVENT_SCHEMA NOT IN `+sys)
	if err != nil {
		return "its definers could not be read: " + err.Error()
	}
	var bad []string
	for _, r := range rows {
		if len(r) != 4 {
			continue
		}
		if r[3] != proto.MySQLOwner(r[1])+"@%" {
			bad = append(bad, fmt.Sprintf("the %s %s.%s runs as %s", r[0], r[1], r[2], r[3]))
		}
	}
	if len(bad) == 0 {
		return ""
	}
	slices.Sort(bad)
	return strings.Join(bad, "; ") + ", not its database's owner"
}

// definerRewriter makes every definer in a dump its database's owner as
// the dump passes. It reads only the start of each line (row data, on
// INSERT lines, is never changed), and only a statement's first line
// inside a "DELIMITER ;;" block, as a routine's body is not a statement of
// the dump. A definer it misses is found by the check after the load.
type definerRewriter struct {
	w       io.Writer
	head    []byte
	passing bool // the rest of a line whose head was written
	db      string
	delim   bool
	mid     bool // inside a ";;" statement, past its first line
	starts  bool // this line starts a ";;" statement
	tail    [2]byte
	err     error
}

const definerHead = 8 << 10

var (
	definerRe     = regexp.MustCompile("DEFINER=`(?:[^`]|``)*`@`(?:[^`]|``)*`")
	definerStarts = [][]byte{[]byte("CREATE "), []byte("/*!50003 "), []byte("/*!50013 "), []byte("/*!50017 "), []byte("/*!50106 ")}
)

func newDefinerRewriter(w io.Writer) *definerRewriter { return &definerRewriter{w: w} }

func (d *definerRewriter) Write(p []byte) (int, error) {
	if d.err != nil {
		return 0, d.err
	}
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		chunk := p
		if i >= 0 {
			chunk = p[:i+1]
		}
		for _, b := range bytes.TrimRight(bytes.TrimSuffix(chunk, []byte("\n")), " \t\r") {
			d.tail = [2]byte{d.tail[1], b}
		}
		if d.passing {
			if _, err := d.w.Write(chunk); err != nil {
				d.err = err
				return 0, err
			}
		} else {
			d.head = append(d.head, chunk...)
			if i >= 0 || len(d.head) >= definerHead {
				if err := d.flushHead(); err != nil {
					return 0, err
				}
				d.passing = true
			}
		}
		if i < 0 {
			break
		}
		d.endLine()
		p = p[i+1:]
	}
	return n, nil
}

// flushHead writes the head of a line, rewritten when it starts a
// statement that names a definer.
func (d *definerRewriter) flushHead() error {
	l := d.head
	d.head = nil
	line := bytes.TrimRight(l, " \t\r\n")
	blank := len(bytes.TrimSpace(line)) == 0
	first := true
	d.starts = false
	switch {
	case d.delim && d.mid:
		first = false
	case d.delim && string(line) == "DELIMITER ;":
		d.delim = false
	case !d.delim && string(line) == "DELIMITER ;;":
		d.delim, d.mid = true, false
	case d.delim && !blank:
		d.starts = true
	}
	if m := dumpUse.FindSubmatch(line); m != nil {
		d.db = string(m[1])
	}
	// MySQL 5.7 dumps name NO_AUTO_CREATE_USER in routines' sql_mode, which
	// MySQL 8 refuses (#1442 item 1). It only ever changed what GRANT
	// does, so the routines run the same without it. Only a line that
	// starts a SET sql_mode statement is touched, never row data.
	if first && sqlModeSet.Match(line) && bytes.Contains(line, noAutoCreateUser) {
		l = stripNoAutoCreateUser(l)
	}
	if first && d.db != "" {
		for _, s := range definerStarts {
			if bytes.HasPrefix(line, s) {
				l = definerRe.ReplaceAllLiteral(l, []byte("DEFINER=`"+proto.MySQLOwner(d.db)+"`@`%`"))
				break
			}
		}
	}
	_, err := d.w.Write(l)
	if err != nil {
		d.err = err
	}
	return err
}

// endLine notes the end of a line: inside a "DELIMITER ;;" block, a
// statement goes on until a line ends with ";;".
func (d *definerRewriter) endLine() {
	if d.delim && (d.mid || d.starts) {
		d.mid = d.tail != [2]byte{';', ';'}
	}
	d.passing, d.starts, d.tail = false, false, [2]byte{}
}

// Close writes what is left of a last line with no newline.
func (d *definerRewriter) Close() error {
	if len(d.head) > 0 {
		return d.flushHead()
	}
	return d.err
}

var (
	noAutoCreateUser = []byte("NO_AUTO_CREATE_USER")
	// sqlModeSet matches the start of a statement that sets sql_mode, as
	// mysqldump writes it before each routine, trigger and event.
	sqlModeSet = regexp.MustCompile(`(?i)^(/\*!\d+ +)?SET +(@@(SESSION\.)?)?sql_mode\s*=`)
)

// stripNoAutoCreateUser takes NO_AUTO_CREATE_USER out of the sql_mode
// lists on a dump line, keeping the commas right.
func stripNoAutoCreateUser(l []byte) []byte {
	l = bytes.ReplaceAll(l, []byte(",NO_AUTO_CREATE_USER"), nil)
	l = bytes.ReplaceAll(l, []byte("NO_AUTO_CREATE_USER,"), nil)
	return bytes.ReplaceAll(l, noAutoCreateUser, nil)
}
