package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mysqlRepo is an S3 bucket (rclone serve s3) for restic, and the key the
// backups of one reconciler are sealed with.
type mysqlRepo struct {
	repo    proto.Repo
	wrapped []byte
	pw      []byte
}

func newMySQLRepo(t *testing.T, r *Reconciler) *mysqlRepo {
	t.Helper()
	ctx := context.Background()
	s3, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "rclone/rclone:1.75.2",
			Entrypoint:   []string{"sh", "-c", "mkdir -p /data/backups && exec rclone serve s3 --addr :9000 --auth-key stackstead,stackstead-secret /data"},
			WaitingFor:   wait.ForListeningPort("9000/tcp").WithStartupTimeout(time.Minute),
			ExposedPorts: []string{"9000/tcp"},
		},
		Started: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s3.Terminate(context.Background()) })
	ip, err := s3.ContainerIP(ctx)
	if err != nil {
		t.Fatal(err)
	}
	r.Restic = &Restic{Driver: r.Driver.(ResticDriver)}
	priv, err := LoadOrCreateBackupKey(r.StateDir)
	if err != nil {
		t.Fatal(err)
	}
	key := bytes.Repeat([]byte{0x44}, 32)
	w, _ := keywrap.Wrap(priv.PublicKey(), key)
	return &mysqlRepo{wrapped: w, pw: []byte(fmt.Sprintf("%x", key)),
		repo: proto.Repo{URL: "s3:http://" + ip + ":9000/backups/stackstead/my", Region: "us-east-1", AccessKeyID: "stackstead", SecretKey: "stackstead-secret"}}
}

func roomEnough() (int64, error) { return 100 << 30, nil }

func (m *mysqlRepo) job(r *Reconciler, kind proto.JobKind, b proto.BackupJob) proto.JobResult {
	b.Repo, b.Wrapped = m.repo, m.wrapped
	return r.RunJobWith(context.Background(), proto.Job{ID: "it-" + string(kind), Kind: kind, Backup: &b, Timeout: 10 * time.Minute}, nil)
}

func (m *mysqlRepo) snapshots(t *testing.T, r *Reconciler) int {
	t.Helper()
	var out bytes.Buffer
	if _, err := r.Restic.Run(context.Background(), m.repo, m.pw, []string{"snapshots", "--json"}, nil, nil, &out); err != nil {
		t.Fatal(err)
	}
	var snaps []json.RawMessage
	if err := json.Unmarshal(out.Bytes(), &snaps); err != nil {
		t.Fatalf("snapshots = %s: %v", out.String(), err)
	}
	return len(snaps)
}

// TestMySQLBackupRestoreReal, on each line: a backup counts what the dump
// holds (tables, views, routines, triggers, events, and the tables that
// are not InnoDB); a restore into a fresh copy makes the app's user again,
// reads every table, and has the same counts; a trigger the app's user
// defined works after the restore; a definer that is not a user of the
// copy fails the restore's check, unless it is made locked (a deleted
// app's restore); and a dump that breaks halfway leaves no restore point.
func TestMySQLBackupRestoreReal(t *testing.T) {
	for _, image := range mysqlImages(t) {
		t.Run(image, func(t *testing.T) { mysqlBackupRestoreReal(t, image) })
	}
}

func mysqlBackupRestoreReal(t *testing.T, image string) {
	p := startMySQLPart(t, image)
	repo := newMySQLRepo(t, p.r)
	pw := databases.Password()
	if res := p.userJob(proto.DBUserMake, "shop_web", pw, "shop_web"); !res.OK {
		t.Fatalf("make: %s", res.Message)
	}
	// What an app makes, as the app's own user.
	if out, code := p.from(t, "shop_web", pw, "shop_web", `CREATE TABLE orders (id INT PRIMARY KEY, total INT) ENGINE=InnoDB;
CREATE TABLE audit (n INT) ENGINE=InnoDB;
CREATE TABLE hits (id INT) ENGINE=MyISAM;
INSERT INTO orders VALUES (1, 10), (2, 20), (3, 30);
INSERT INTO hits VALUES (1), (2);
CREATE VIEW big AS SELECT * FROM orders WHERE total > 15;
CREATE PROCEDURE tidy() DELETE FROM audit WHERE n < 0;
CREATE FUNCTION twice(x INT) RETURNS INT DETERMINISTIC RETURN x * 2;
CREATE TRIGGER counted AFTER INSERT ON orders FOR EACH ROW INSERT INTO audit VALUES (NEW.id);
CREATE EVENT nightly ON SCHEDULE EVERY 1 DAY DO DELETE FROM audit WHERE n < 0;`); code != 0 {
		t.Fatalf("the app's tables: %s", out)
	}
	p.root(t, "CREATE DATABASE extra; CREATE TABLE extra.notes (s TEXT); INSERT INTO extra.notes VALUES ('a\nb'), ('CREATE TABLE `x` (');")
	// A 21 MB binary value: one INSERT of 42 MB in the dump (--hex-blob),
	// past every default packet limit, so the dump, the load and the copy's
	// server must all take it.
	// Near the server's 16 MB limit: its dump's INSERT is twice that, and
	// loads only because a restore raises its copy's limit while it loads.
	// Past the limit, the database refuses the value itself.
	p.root(t, "CREATE TABLE extra.files (id INT PRIMARY KEY, b LONGBLOB) ENGINE=InnoDB; INSERT INTO extra.files VALUES (1, REPEAT(UNHEX('00FF27225C0A3B'), 2340000))")
	if got := p.root(t, "SELECT REPEAT('x', 17000000) IS NULL"); got != "1" {
		t.Fatalf("a value past the server's limit = %q", got)
	}
	blob := p.root(t, "SELECT MD5(b), LENGTH(b) FROM extra.files ORDER BY id")

	if res := repo.job(p.r, proto.JobStorageCheck, proto.BackupJob{}); !res.OK {
		t.Fatalf("storage check: %s", res.Message)
	}
	ref := proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}
	res := repo.job(p.r, proto.JobBackup, proto.BackupJob{Parts: []string{"database"}, Database: &ref, Tags: []string{"service:my"}})
	if !res.OK {
		t.Fatalf("backup: %s", res.Message)
	}
	saved := res.Backup.Saved
	want := []proto.DBObjects{
		{Database: "extra", Tables: 2},
		{Database: "shop_web", Tables: 3, Views: 1, Procedures: 1, Functions: 1, Triggers: 1, Events: 1, NotTransactional: []string{"hits"}},
	}
	if saved == nil || saved.Tables != 5 || fmt.Sprint(saved.Objects) != fmt.Sprint(want) {
		t.Fatalf("the backup counted %+v, want %+v", saved, want)
	}
	if fmt.Sprint(res.Backup.Databases) != "[extra shop_web]" {
		t.Fatalf("databases = %v", res.Backup.Databases)
	}
	snap := res.Backup.SnapshotIDs["database"]

	// Into a fresh copy, with the app's user made again.
	c := startMySQLPart(t, image)
	c.r.Restic, c.r.StateDir = p.r.Restic, p.r.StateDir
	c.r.DiskFree = roomEnough // this machine keeps less free than a server's guard asks
	users := []proto.MySQLUser{{Name: "shop_web", Password: pw, Databases: []string{"shop_web"}}}
	rr := repo.job(c.r, proto.JobBackupRestore, proto.BackupJob{SnapshotID: snap,
		Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: c.part.ID, Engine: c.engine}, Users: users}})
	if !rr.OK {
		t.Fatalf("restore: %s", rr.Message)
	}
	if fmt.Sprint(rr.Backup.Saved.Objects) != fmt.Sprint(saved.Objects) || rr.Backup.Saved.Tables != saved.Tables {
		t.Fatalf("restored %+v, backed up %+v", rr.Backup.Saved, saved)
	}
	if fmt.Sprint(rr.Backup.Tables) != "[{extra/files 1} {extra/notes 2} {shop_web/audit 0} {shop_web/hits 2} {shop_web/orders 3}]" {
		t.Fatalf("rows = %v", rr.Backup.Tables)
	}
	if got := c.root(t, "SELECT MD5(b), LENGTH(b) FROM extra.files ORDER BY id"); got != blob || !strings.HasSuffix(blob, "\t16380000") {
		t.Fatalf("the 16 MB value after the restore: %q, backed up %q", got, blob)
	}
	if got := c.root(t, "SELECT @@GLOBAL.max_allowed_packet"); got != strconv.Itoa(proto.MySQLServerMaxPacketBytes) {
		t.Fatalf("the copy's packet limit after the load = %s", got)
	}
	// The trigger the app's user defined fires after the restore.
	if out, code := c.from(t, "shop_web", pw, "shop_web", "INSERT INTO orders VALUES (4, 40); SELECT COUNT(*) FROM audit"); code != 0 || out != "1" {
		t.Fatalf("after the restore, the trigger: %q (%d)", out, code)
	}
	if out, code := c.from(t, "shop_web", pw, "shop_web", "SELECT twice(21), (SELECT COUNT(*) FROM big)"); code != 0 || out != "42\t3" {
		t.Fatalf("after the restore, the function and view: %q (%d)", out, code)
	}

	// No users: the trigger's definer is not a user of the copy, so it is
	// made locked (as one Stackstead locked is in no dump), the restore
	// passes, the trigger runs, and no one signs in as it.
	c2 := startMySQLPart(t, image)
	c2.r.Restic, c2.r.StateDir = p.r.Restic, p.r.StateDir
	c2.r.DiskFree = roomEnough
	into := &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: c2.part.ID, Engine: c2.engine}}
	if rr := repo.job(c2.r, proto.JobBackupRestore, proto.BackupJob{SnapshotID: snap, Into: into}); !rr.OK {
		t.Fatalf("a restore with its definer not a user: %s", rr.Message)
	}
	c2.root(t, "INSERT INTO shop_web.orders VALUES (9, 90)")
	if n := c2.root(t, "SELECT COUNT(*) FROM shop_web.audit"); n != "1" {
		t.Fatalf("the trigger under a locked definer: audit = %s", n)
	}
	if out, code := c2.from(t, "shop_web", pw, "shop_web", "SELECT 1"); code == 0 {
		t.Fatalf("someone signed in as the locked definer: %s", out)
	}
	// The app's user, made again (a deleted app's revive), takes it back.
	pw3 := "Zz" + strings.Repeat("c", 30)
	if res := c2.userJob(proto.DBUserMake, "shop_web", pw3, "shop_web"); res.OK || !res.DBUser.Taken {
		t.Fatalf("a new link took the locked definer: %+v", res)
	}
	if res := c2.userJobKept(proto.DBUserMake, "shop_web", pw3, "shop_web"); !res.OK {
		t.Fatalf("taking back the locked definer: %+v", res)
	}
	if out, code := c2.from(t, "shop_web", pw3, "shop_web", "SELECT COUNT(*) FROM audit"); code != 0 || out != "1" {
		t.Fatalf("the app's user after taking it back: %q (%d)", out, code)
	}

	// Removing a user that defines the trigger (an unlink, a password
	// changed) locks it instead: the trigger keeps running.
	if res := p.userJob(proto.DBUserDrop, "shop_web", ""); !res.OK {
		t.Fatalf("removing the definer: %+v", res)
	}
	if out, code := p.from(t, "shop_web", pw, "shop_web", "SELECT 1"); code == 0 {
		t.Fatalf("the removed definer still signs in: %s", out)
	}
	p.root(t, "INSERT INTO shop_web.orders VALUES (10, 100)")
	if n := p.root(t, "SELECT COUNT(*) FROM shop_web.audit WHERE n = 10"); n != "1" {
		t.Fatalf("the trigger after its definer was removed: %s", n)
	}
	// A locked user granted on more than the job's databases is not taken.
	p.root(t, "GRANT SELECT ON extra.* TO 'shop_web'@'%'")
	if res := p.userJobKept(proto.DBUserMake, "shop_web", pw3, "shop_web"); res.OK || !res.DBUser.Taken {
		t.Fatalf("a locked user with more grants was taken: %+v", res)
	}
	p.root(t, "REVOKE SELECT ON extra.* FROM 'shop_web'@'%'")
	if res := p.userJobKept(proto.DBUserMake, "shop_web", pw3, "shop_web"); !res.OK {
		t.Fatalf("taking back the locked definer: %+v", res)
	}

	// A dump that breaks halfway leaves no restore point. The last table it
	// reaches is held locked, so the dump waits there, past the others'
	// rows, and is killed for certain (#1463 item 7): the test cannot pass
	// without breaking it.
	p.root(t, "CREATE TABLE extra.zz_last (id INT PRIMARY KEY) ENGINE=InnoDB; INSERT INTO extra.zz_last VALUES (1)")
	before := repo.snapshots(t, p.r)
	locked := make(chan struct{})
	held := make(chan error, 1)
	go func() {
		var out bytes.Buffer
		_, err := p.d.ExecIn(context.Background(), p.name, mysqlRoot(p.engine, "--unbuffered"),
			strings.NewReader("LOCK TABLES extra.zz_last WRITE; SELECT 'locked'; SELECT SLEEP(120);"), lockedWriter{&out, locked})
		held <- err
	}()
	select {
	case <-locked:
	case err := <-held:
		t.Fatalf("the lock: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("the lock was never taken")
	}
	done := make(chan proto.JobResult, 1)
	go func() {
		done <- repo.job(p.r, proto.JobBackup, proto.BackupJob{Parts: []string{"database"}, Database: &ref, Tags: []string{"service:my"}})
	}()
	killed := ""
	for deadline := time.Now().Add(60 * time.Second); killed == "" && time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		killed = p.root(t, "SELECT ID FROM information_schema.PROCESSLIST WHERE INFO LIKE '%zz\\_last%' AND INFO NOT LIKE '%PROCESSLIST%' AND INFO NOT LIKE 'LOCK%' LIMIT 1")
	}
	if killed == "" {
		t.Fatal("the dump never reached the held table")
	}
	p.root(t, "KILL "+killed)
	got := <-done
	p.root(t, "UNLOCK TABLES; SELECT 1") // a new session: the holder's lock goes when its sleep is killed
	if ids := p.root(t, "SELECT ID FROM information_schema.PROCESSLIST WHERE INFO LIKE 'SELECT SLEEP(120)%'"); ids != "" {
		p.root(t, "KILL "+strings.Fields(ids)[0])
	}
	t.Logf("the holder ended: %v", <-held) // with an error once its sleep is killed
	if got.OK {
		t.Fatal("a broken dump made a backup")
	}
	if after := repo.snapshots(t, p.r); after != before {
		t.Fatalf("a broken dump left a restore point: %d before, %d after (%s)", before, after, got.Message)
	}
}

// lockedWriter closes locked once the holder's session says it holds its
// lock.
type lockedWriter struct {
	out    *bytes.Buffer
	locked chan struct{}
}

func (w lockedWriter) Write(b []byte) (int, error) {
	had := strings.Contains(w.out.String(), "locked")
	n, err := w.out.Write(b)
	if !had && strings.Contains(w.out.String(), "locked") {
		close(w.locked)
	}
	return n, err
}
