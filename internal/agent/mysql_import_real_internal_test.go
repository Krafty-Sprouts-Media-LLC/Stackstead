package agent

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// oldMySQL is an existing MariaDB or MySQL that is not managed: a Compose
// stack's service, or an app part, with root's password in its
// environment and its data on a named volume.
type oldMySQL struct {
	d      *docker.Driver
	id     string // its service, as the helper finds a part
	name   string
	image  string
	engine string
	volume string
	rootPW string
	net    string
}

func startOldMySQL(t *testing.T, image, net string) *oldMySQL {
	t.Helper()
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	engine, _, _ := strings.Cut(image, ":")
	stamp := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	o := &oldMySQL{d: d, id: "old-" + stamp, name: "ss-old-" + stamp, image: image, engine: engine, volume: "ss-oldvol-" + stamp,
		rootPW: "0ld" + databases.Password(), net: net}
	if err := d.EnsureVolume(ctx, o.volume, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rm", "-f", o.name).Run()
		_ = exec.Command("docker", "volume", "rm", "-f", o.volume).Run()
	})
	prefix := "MARIADB_"
	if engine == proto.EngineMySQL {
		prefix = "MYSQL_"
	}
	s := proto.DesiredService{ID: o.id, Name: o.name, Image: image, Network: net, MemoryBytes: 1 << 30,
		Env:     map[string]string{prefix + "ROOT_PASSWORD": o.rootPW},
		Volumes: []proto.Mount{{Volume: o.volume, Path: "/var/lib/mysql"}}}
	if _, err := d.Start(ctx, s, o.name); err != nil {
		t.Fatal(err)
	}
	o.waitReady(t)
	return o
}

func (o *oldMySQL) waitReady(t *testing.T) {
	t.Helper()
	deadline := time.Now().Add(4 * time.Minute)
	for {
		if _, err := o.sql("SELECT 1"); err == nil {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never took connections", o.image)
		}
		time.Sleep(time.Second)
	}
}

// sql runs sql as root over TCP inside the old container.
func (o *oldMySQL) sql(sql string) (string, error) {
	var out bytes.Buffer
	se, err := o.d.ExecIn(context.Background(), o.name, []string{"sh", "-c",
		`C=$(command -v mariadb || command -v mysql); "$C" -uroot -p"$1" -h127.0.0.1 -N -B -e "$2"`, "sh", o.rootPW, sql}, nil, &out)
	if err != nil {
		return "", &execErr{se, err}
	}
	return strings.TrimSpace(out.String()), nil
}

type execErr struct {
	se  string
	err error
}

func (e *execErr) Error() string { return e.err.Error() + ": " + e.se }

func (o *oldMySQL) must(t *testing.T, sql string) string {
	t.Helper()
	out, err := o.sql(sql)
	if err != nil {
		t.Fatalf("%q: %v", sql, err)
	}
	return out
}

// fill gives the old database two databases with tables, rows, a large
// value, views, routines, a trigger and an event, defined by a user the
// new part will not have, and row data that looks like a definer.
func (o *oldMySQL) fill(t *testing.T) {
	t.Helper()
	o.must(t, "CREATE USER 'olduser'@'%' IDENTIFIED BY 'Old-Passw0rd-1'; GRANT ALL ON *.* TO 'olduser'@'%'")
	o.must(t, `CREATE DATABASE shop; CREATE DATABASE blog;
CREATE TABLE shop.items (id INT AUTO_INCREMENT PRIMARY KEY, name VARCHAR(200), note TEXT, data LONGBLOB) ENGINE=InnoDB;
CREATE TABLE shop.audit (id INT AUTO_INCREMENT PRIMARY KEY, item INT) ENGINE=InnoDB;
CREATE TABLE shop.ticks (id INT AUTO_INCREMENT PRIMARY KEY, at DATETIME(6) NOT NULL DEFAULT NOW(6)) ENGINE=InnoDB;
CREATE TABLE blog.posts (id INT PRIMARY KEY, title VARCHAR(100)) ENGINE=InnoDB;
INSERT INTO shop.items (name, note) VALUES ('tea', 'DEFINER=`+"`x`@`y`"+` in a value'), ('cup', CONCAT('line', CHAR(10), 'CREATE DEFINER=`+"`a`@`b`"+` VIEW'));
INSERT INTO shop.items (name, data) VALUES ('big', REPEAT('z', 3000000));
INSERT INTO blog.posts VALUES (1, 'hello'), (2, 'world')`)
	o.must(t, "CREATE DEFINER=`olduser`@`%` VIEW shop.names AS SELECT name FROM shop.items")
	o.must(t, "CREATE DEFINER=`olduser`@`%` TRIGGER shop.items_audit AFTER INSERT ON shop.items FOR EACH ROW INSERT INTO shop.audit (item) VALUES (NEW.id)")
	o.must(t, "CREATE DEFINER=`olduser`@`%` FUNCTION shop.twice(x INT) RETURNS INT DETERMINISTIC RETURN x * 2")
	o.must(t, "DELIMITER //\nCREATE DEFINER=`root`@`localhost` PROCEDURE blog.count_posts() BEGIN\nSELECT COUNT(*) FROM blog.posts;\nCREATE TEMPORARY TABLE x (DEFINER INT);\nEND//")
	o.must(t, "CREATE DEFINER=`olduser`@`%` EVENT blog.tidy ON SCHEDULE EVERY 1 DAY DISABLE DO DELETE FROM blog.posts WHERE id < 0")
}

// volumeSum is a sum of every file of the old volume and what it holds.
func (o *oldMySQL) volumeSum(t *testing.T) string {
	t.Helper()
	var out bytes.Buffer
	if se, err := o.d.RunOnce(context.Background(), docker.OneShot{Image: o.image, User: "0", Network: "none",
		Entrypoint: []string{"sh", "-c", "cd /v && find . -type f -exec sha256sum {} + | sort | sha256sum"},
		Mounts:     []docker.Mount{{Volume: o.volume, Target: "/v", ReadOnly: true}}}, nil, &out); err != nil {
		t.Fatalf("summing the volume: %v %s", err, se)
	}
	return strings.TrimSpace(out.String())
}

func importJob(p *mysqlPart, m proto.MySQLImportJob) proto.JobResult {
	m.Into = proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}
	return p.r.mysqlImport(context.Background(), proto.Job{ID: "j", Kind: proto.JobMySQLImport, MySQLImport: &m})
}

// checkMoved checks what came over into p.
func checkMoved(t *testing.T, p *mysqlPart, shopPW string) {
	t.Helper()
	if got := p.root(t, "SELECT note FROM shop.items WHERE name = 'tea'"); got != "DEFINER=`x`@`y` in a value" {
		t.Fatalf("row data changed: %q", got)
	}
	if got := p.root(t, "SELECT HEX(note) FROM shop.items WHERE name = 'cup'"); got != strings.ToUpper(hexOf("line\nCREATE DEFINER=`a`@`b` VIEW")) {
		t.Fatalf("row data changed: %q", got)
	}
	if got := p.root(t, "SELECT LENGTH(data) FROM shop.items WHERE name = 'big'"); got != "3000000" {
		t.Fatalf("the large value = %q", got)
	}
	defs := p.root(t, `SELECT DEFINER FROM information_schema.VIEWS WHERE TABLE_SCHEMA = 'shop'
UNION ALL SELECT DEFINER FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA = 'shop'
UNION ALL SELECT DEFINER FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA = 'shop'`)
	for _, d := range strings.Fields(defs) {
		if d != "shop_owner@%" {
			t.Fatalf("a definer in shop is %q", d)
		}
	}
	if got := p.root(t, "SHOW CREATE USER 'shop_owner'@'%'"); !strings.Contains(got, "ACCOUNT LOCK") {
		t.Fatalf("shop_owner is not locked: %q", got)
	}
	if got := p.root(t, "SELECT COUNT(*) FROM mysql.user WHERE User = 'olduser'"); got != "0" {
		t.Fatalf("the old installation's user came over: %q", got)
	}
	// The trigger runs as its owner when the app writes.
	if out, code := p.from(t, "shop_app", shopPW, "shop", "INSERT INTO shop.items (name) VALUES ('new'); SELECT COUNT(*) FROM shop.audit; SELECT shop.twice(21); SELECT COUNT(*) FROM shop.names"); code != 0 ||
		!strings.HasPrefix(out, "1\n42\n") {
		t.Fatalf("the app's write through its trigger: %q (%d)", out, code)
	}
	if out, code := p.from(t, "shop_app", shopPW, "", "SELECT COUNT(*) FROM blog.posts"); code == 0 {
		t.Fatalf("shop_app read blog: %q", out)
	}
}

func hexOf(s string) string {
	const digits = "0123456789abcdef"
	b := make([]byte, 0, 2*len(s))
	for i := range len(s) {
		b = append(b, digits[s[i]>>4], digits[s[i]&15])
	}
	return string(b)
}

// mysqlImportCases are the old and new images: each line into itself,
// and, with all, an older line into the oldest offered line at or above
// it.
func mysqlImportCases(t *testing.T) [][2]string {
	var out [][2]string
	all := false
	for _, image := range mysqlImages(t) {
		out = append(out, [2]string{image, image})
		all = all || image == "mysql:8.4"
	}
	if all {
		out = append(out, [2]string{"mariadb:10.6", "mariadb:10.11"}, [2]string{"mysql:8.0", "mysql:8.4"})
	}
	return out
}

// TestMySQLImportReal: Make it a managed database, and an import from a
// stack's volume, on every line (#96, decision 0020 section 7).
//   - From a running part: it is read-only for the copy and stops, still
//     read-only, when the copy passed, held stopped (no write is lost:
//     every row the old part took is in the new part), dumped as root,
//     and streamed in; definers become each database's locked owner and
//     only at a statement's start; the apps' users read their own
//     databases; counts match; an undo lets it run again, writable as the
//     look found it. A move that fails leaves the old part writable and
//     the new one unused.
//   - From a stopped stack's volume: the exact image is found, the volume
//     is read from a copy and is byte for byte the same after; a running
//     holder is refused; with its container gone, the image is not known.
func TestMySQLImportReal(t *testing.T) {
	for _, c := range mysqlImportCases(t) {
		t.Run(c[0]+"_into_"+c[1], func(t *testing.T) { mysqlImportReal(t, c[0], c[1]) })
	}
}

func mysqlImportReal(t *testing.T, from, into string) {
	p := startMySQLPart(t, into)
	p.r.DiskFree = roomEnough
	o := startOldMySQL(t, from, p.net)
	o.fill(t)
	shop := proto.MySQLUser{Name: "shop_app", Password: databases.Password(), Databases: []string{"shop"}}
	blog := proto.MySQLUser{Name: "blog_app", Password: databases.Password(), Databases: []string{"blog"}}

	// Look.
	look := importJob(p, proto.MySQLImportJob{Part: o.id, RootPassword: o.rootPW, Look: true})
	if !look.OK || look.MySQLImport.Engine != o.engine || len(look.MySQLImport.Databases) != 2 || look.MySQLImport.Room != "" {
		t.Fatalf("look: %+v %+v", look, look.MySQLImport)
	}
	if bad := importJob(p, proto.MySQLImportJob{Part: o.id, RootPassword: "wrong" + o.rootPW, Look: true}); bad.OK || !strings.Contains(bad.Message, "Root did not sign in") {
		t.Fatalf("a wrong root password: %+v", bad)
	}

	// A move that fails (a user given a database the old one lacks)
	// changes nothing and leaves the old part writable.
	failed := importJob(p, proto.MySQLImportJob{Part: o.id, RootPassword: o.rootPW,
		Users: []proto.MySQLUser{{Name: "shop_app", Password: shop.Password, Databases: []string{"nope"}}}})
	if failed.OK || !strings.Contains(failed.Message, "nope") {
		t.Fatalf("a failing move: %+v", failed)
	}
	if strings.Contains(failed.Message, o.rootPW) {
		t.Fatal("root's password is in the message")
	}
	o.must(t, "INSERT INTO shop.ticks () VALUES ()")
	resetInto(t, p)

	// The move, with a writer running all through it.
	// A writer runs all through the move and notes when each write it
	// made returned.
	var stop atomic.Bool
	var wg sync.WaitGroup
	var mu sync.Mutex
	took := map[string]time.Time{}
	wg.Add(1)
	go func() {
		defer wg.Done()
		for !stop.Load() {
			if id, err := o.sql("INSERT INTO shop.ticks () VALUES (); SELECT LAST_INSERT_ID()"); err == nil {
				mu.Lock()
				took[id] = time.Now()
				mu.Unlock()
			}
			time.Sleep(20 * time.Millisecond)
		}
	}()
	time.Sleep(300 * time.Millisecond)
	res := importJob(p, proto.MySQLImportJob{Part: o.id, RootPassword: o.rootPW, Users: []proto.MySQLUser{shop, blog}})
	ended := time.Now()
	time.Sleep(500 * time.Millisecond)
	stop.Store(true)
	wg.Wait()
	if !res.OK {
		t.Fatalf("the move: %+v", res)
	}
	got := res.MySQLImport
	if got.Saved == nil || got.Saved.Tables != 4 || len(got.Owners) != 2 {
		t.Fatalf("what moved: %+v saved %+v", got, got.Saved)
	}
	checkMoved(t, p, shop.Password)
	if out, code := p.from(t, "blog_app", blog.Password, "blog", "SELECT COUNT(*) FROM blog.posts"); code != 0 || out != "2" {
		t.Fatalf("blog_app reads its posts: %q (%d)", out, code)
	}
	// No write lost: every write the old part took is in the new one. The
	// old part stopped while still read-only, so a writer the apps' stop
	// missed was refused, never told it wrote (review of #1485, blocker 1).
	moved := map[string]bool{}
	for _, id := range strings.Fields(p.root(t, "SELECT id FROM shop.ticks")) {
		moved[id] = true
	}
	for id, at := range took {
		if !moved[id] {
			t.Fatalf("the write %s returned %s before the move ended but is not in the new part", id, ended.Sub(at))
		}
	}
	if len(took) == 0 {
		t.Fatal("the writer wrote nothing")
	}
	t.Logf("%d writes, every one moved", len(took))
	if state, _ := exec.Command("docker", "inspect", "-f", "{{.State.Running}}", o.name).Output(); strings.TrimSpace(string(state)) != "false" {
		t.Fatalf("the old part still runs after the copy: %s", state)
	}
	if !p.r.importHeldStopped(o.id) {
		t.Fatal("the old part is not held stopped")
	}
	// An undo (the switch failed): the hold ends, the part runs again (the
	// test starts it, as a heal would), and MySQL is as the look found it.
	if err := exec.Command("docker", "start", o.name).Run(); err != nil {
		t.Fatal(err)
	}
	o.waitReady(t)
	back := importJob(p, proto.MySQLImportJob{Part: o.id, RootPassword: o.rootPW, Writable: true,
		ReadOnly: look.MySQLImport.ReadOnly, SuperReadOnly: look.MySQLImport.SuperReadOnly})
	if !back.OK || p.r.importHeldStopped(o.id) {
		t.Fatalf("writable again: %+v, held %v", back, p.r.importHeldStopped(o.id))
	}
	o.must(t, "INSERT INTO shop.ticks () VALUES ()")
	if o.engine == proto.EngineMySQL {
		if look.MySQLImport.ReadOnly != "0" || look.MySQLImport.SuperReadOnly != "0" {
			t.Fatalf("look read read_only %q super_read_only %q", look.MySQLImport.ReadOnly, look.MySQLImport.SuperReadOnly)
		}
		// What the look found is what comes back, not simply off.
		if r := importJob(p, proto.MySQLImportJob{Part: o.id, RootPassword: o.rootPW, Writable: true, ReadOnly: "1", SuperReadOnly: "0"}); !r.OK {
			t.Fatalf("set back read_only: %+v", r)
		}
		if got := o.must(t, "SELECT @@GLOBAL.read_only, @@GLOBAL.super_read_only"); strings.Join(strings.Fields(got), " ") != "1 0" {
			t.Fatalf("read_only, super_read_only = %q, want 1 0", got)
		}
		o.must(t, "SET GLOBAL read_only = 0")
	}

	// From the stack's volume, stopped: a second new part.
	p2 := startMySQLPart(t, into)
	p2.r.DiskFree = roomEnough
	if bad := importJob(p2, proto.MySQLImportJob{Volume: o.volume, Look: true}); bad.OK || !strings.Contains(bad.Message, "in use by") {
		t.Fatalf("a running stack's volume: %+v", bad)
	}
	if err := exec.Command("docker", "stop", "-t", "30", o.name).Run(); err != nil {
		t.Fatal(err)
	}
	before := o.volumeSum(t)
	vlook := importJob(p2, proto.MySQLImportJob{Volume: o.volume, Look: true})
	if !vlook.OK || vlook.MySQLImport.Image == "" || vlook.MySQLImport.Engine != o.engine || vlook.MySQLImport.Empty {
		t.Fatalf("look at the volume: %+v %+v", vlook, vlook.MySQLImport)
	}
	vres := importJob(p2, proto.MySQLImportJob{Volume: o.volume, Image: vlook.MySQLImport.Image, Users: []proto.MySQLUser{shop, blog}})
	if !vres.OK {
		t.Fatalf("the move from the volume: %+v", vres)
	}
	checkMoved(t, p2, shop.Password)
	if after := o.volumeSum(t); after != before {
		t.Fatalf("the old volume changed: %s, then %s", before, after)
	}
	if out, _ := exec.Command("docker", "volume", "ls", "-q", "--filter", "name=ss-import-").Output(); strings.TrimSpace(string(out)) != "" {
		t.Fatalf("the copy was left: %s", out)
	}
	// Its container gone (docker compose down), the version is not known.
	if err := exec.Command("docker", "rm", o.name).Run(); err != nil {
		t.Fatal(err)
	}
	gone := importJob(p2, proto.MySQLImportJob{Volume: o.volume, Look: true})
	if !gone.OK || gone.MySQLImport.Image != "" || !strings.Contains(gone.MySQLImport.ImageWords, "No container") {
		t.Fatalf("with its container gone: %+v %+v", gone, gone.MySQLImport)
	}
	if moved := importJob(p2, proto.MySQLImportJob{Volume: o.volume, Image: vlook.MySQLImport.Image}); moved.OK {
		t.Fatal("a volume whose image is not known was moved")
	}
	if empty := importJob(p2, proto.MySQLImportJob{Volume: "ss-no-such-volume", Look: true}); !empty.OK || !empty.MySQLImport.Empty {
		t.Fatalf("a volume that does not exist: %+v", empty)
	}
}

// resetInto drops what a failed move left in the new part, as the
// control server removes the new part.
func resetInto(t *testing.T, p *mysqlPart) {
	t.Helper()
	p.root(t, "DROP DATABASE IF EXISTS shop; DROP DATABASE IF EXISTS blog; DROP USER IF EXISTS 'shop_owner'@'%', 'blog_owner'@'%', 'shop_app'@'%'")
}

// TestMySQLImportWordPressReal: an existing WordPress site's data moves
// from its MariaDB app part into a managed one, and WordPress, signed in
// as its own new user, reads the site, not an installer.
func TestMySQLImportWordPressReal(t *testing.T) {
	image := ""
	for _, i := range mysqlImages(t) {
		if strings.HasPrefix(i, "mariadb:") {
			image = i
			break
		}
	}
	if image == "" {
		t.Skip("no MariaDB line asked for")
	}
	ctx := context.Background()
	p := startMySQLPart(t, image)
	p.r.DiskFree = roomEnough
	o := startOldMySQL(t, image, p.net)
	o.must(t, "CREATE DATABASE wordpress; CREATE USER 'wp'@'%' IDENTIFIED BY 'Wp-Passw0rd-1'; GRANT ALL ON wordpress.* TO 'wp'@'%'")
	if _, err := exec.Command("docker", "image", "inspect", "wordpress:6").Output(); err != nil {
		if err := p.d.Pull(ctx, "wordpress:6", nil); err != nil {
			t.Fatalf("the wordpress image: %v", err)
		}
	}
	site := func(host, user, pw, php string) string {
		t.Helper()
		wp := proto.DesiredService{ID: p.app.ID, Name: o.name + "-wp-" + user, Image: "wordpress:6", Network: p.net, MemoryBytes: 256 << 20,
			Env: map[string]string{"WORDPRESS_DB_HOST": host + ":3306", "WORDPRESS_DB_USER": user, "WORDPRESS_DB_PASSWORD": pw, "WORDPRESS_DB_NAME": "wordpress"}}
		id, err := p.d.Start(ctx, wp, wp.Name)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = p.d.RemoveWithVolumes(context.Background(), id) }()
		deadline := time.Now().Add(2 * time.Minute)
		for {
			var out bytes.Buffer
			se, err := p.d.ExecIn(ctx, wp.Name, []string{"sh", "-c", "test -f /var/www/html/wp-config.php && cd /var/www/html && php -r \"$0\"", php}, nil, &out)
			if err == nil {
				return strings.TrimSpace(out.String())
			}
			if time.Now().After(deadline) {
				t.Fatalf("WordPress: %v %s %s", err, se, out.String())
			}
			time.Sleep(2 * time.Second)
		}
	}
	oldHost := o.name
	installed := site(oldHost, "wp", "Wp-Passw0rd-1", `define('WP_INSTALLING', true); $_SERVER['HTTP_HOST'] = 'shop.test';
require '/var/www/html/wp-load.php'; require_once '/var/www/html/wp-admin/includes/upgrade.php';
wp_install('Corner Shop', 'admin', 'admin@example.com', false, '', 'Adm1nPassw0rd');
wp_insert_post(['post_title' => 'Opening hours', 'post_status' => 'publish', 'post_content' => 'Nine to five.']);
echo 'ok';`)
	if installed != "ok" {
		t.Fatalf("WordPress did not install: %q", installed)
	}
	user := proto.MySQLUser{Name: "corner_shop_app", Password: databases.Password(), Databases: []string{"wordpress"}}
	res := importJob(p, proto.MySQLImportJob{Part: o.id, RootPassword: o.rootPW, Users: []proto.MySQLUser{user}})
	if !res.OK {
		t.Fatalf("the move: %+v", res)
	}
	read := site(p.host, user.Name, user.Password, `$_SERVER['HTTP_HOST'] = 'shop.test'; require '/var/www/html/wp-load.php';
global $wpdb; echo $wpdb->get_var('SELECT CURRENT_USER()'), '|', is_blog_installed() ? 'installed' : 'installer', '|', get_option('blogname'), '|';
$q = get_posts(['title' => 'Opening hours', 'post_type' => 'post']); echo count($q) ? $q[0]->post_content : 'missing';`)
	if want := user.Name + "@%|installed|Corner Shop|Nine to five."; read != want {
		t.Fatalf("WordPress on the managed database read %q, want %q", read, want)
	}
	if n := p.root(t, "SELECT COUNT(*) FROM wordpress.wp_posts"); n == "" || n == "0" {
		t.Fatalf("posts in the new part: %q", n)
	}
}

// MariaDB's read lock lives in a session of its own (review of #1485,
// blocker 2): a server whose wait_timeout is shorter than the copy keeps
// the session, the lock holds, and the check sees the same session; a
// session the server ends fails the check.
func TestMySQLReadLockReal(t *testing.T) {
	for _, image := range mysqlImages(t) {
		if !strings.HasPrefix(image, "mariadb:") {
			continue
		}
		t.Run(image, func(t *testing.T) {
			ctx := context.Background()
			p := startMySQLPart(t, "mariadb:11.4")
			o := startOldMySQL(t, image, p.net)
			o.must(t, "CREATE DATABASE shop; CREATE TABLE shop.t (id INT PRIMARY KEY) ENGINE=InnoDB; SET GLOBAL wait_timeout = 1")
			cnf := proto.MySQLClientConfig("root", o.rootPW)
			lock, err := holdReadLock(ctx, o.d, o.name, cnf)
			if err != nil {
				t.Fatal(err)
			}
			defer lock.release()
			time.Sleep(3 * time.Second) // past the server's wait_timeout
			if err := lock.check(ctx); err != nil {
				t.Fatalf("the lock after the wait_timeout: %v", err)
			}
			if _, err := o.sql("SET SESSION lock_wait_timeout = 1; INSERT INTO shop.t VALUES (1)"); err == nil {
				t.Fatal("a write went through the read lock")
			}
			o.must(t, "KILL "+lock.id)
			time.Sleep(500 * time.Millisecond)
			if err := lock.check(ctx); err == nil {
				t.Fatal("the check passed with the lock's session ended")
			}
			o.must(t, "INSERT INTO shop.t VALUES (2)")
		})
	}
}

// #1463 item 43: MySQL's last check before the old database stops sees a
// restart during the copy, which turns super_read_only off for a moment.
func TestMySQLStillReadOnlyReal(t *testing.T) {
	for _, image := range mysqlImages(t) {
		if !strings.HasPrefix(image, "mysql:") {
			continue
		}
		t.Run(image, func(t *testing.T) {
			ctx := context.Background()
			p := startMySQLPart(t, "mariadb:11.4")
			o := startOldMySQL(t, image, p.net)
			cnf := proto.MySQLClientConfig("root", o.rootPW)
			o.must(t, "SET GLOBAL super_read_only = ON")
			on, up, err := mysqlStillReadOnly(ctx, o.d, o.name, cnf)
			if err != nil || !on || up <= 0 {
				t.Fatalf("read-only = %v, uptime %d, %v", on, up, err)
			}
			time.Sleep(2 * time.Second)
			if err := o.d.Restart(ctx, o.name, 30*time.Second); err != nil {
				t.Fatal(err)
			}
			o.waitReady(t)
			on2, up2, err := mysqlStillReadOnly(ctx, o.d, o.name, cnf)
			if err != nil {
				t.Fatal(err)
			}
			if on2 && up2 >= up {
				t.Fatalf("a restart is not seen: read-only %v, uptime %d then %d", on2, up, up2)
			}
		})
	}
}
