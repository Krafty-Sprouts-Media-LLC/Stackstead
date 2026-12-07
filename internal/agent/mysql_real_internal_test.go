package agent

import (
	"bytes"
	"cmp"
	"context"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mysqlLines are the images of every line Stackstead offers (#96).
const mysqlLines = "mariadb:12.3,mariadb:11.8,mariadb:11.4,mariadb:10.11,mysql:8.4"

// mysqlImages are the images the real-image tests run against: they pull
// images and take minutes, so they run only when asked:
//
//	STACKSTEAD_MYSQL_IMAGES=all go test ./internal/agent -run 'TestMySQL.*Real' -v
func mysqlImages(t *testing.T) []string {
	t.Helper()
	images := os.Getenv("STACKSTEAD_MYSQL_IMAGES")
	switch {
	case images == "":
		t.Skip("set STACKSTEAD_MYSQL_IMAGES (all, or a list) to run against real images")
	case runtime.GOOS != "linux":
		t.Skip("real databases run on Linux")
	case images == "all":
		images = mysqlLines
	}
	return strings.Split(images, ",")
}

// mysqlPart is a MariaDB or MySQL part started as Stackstead starts one:
// its own server options, root's password as a file, root kept to
// 127.0.0.1, and the [client] file.
type mysqlPart struct {
	d      *docker.Driver
	r      *Reconciler
	engine string
	name   string // the container
	host   string // its name on the network
	net    string
	part   proto.DesiredService
	app    proto.DesiredService
	rootPW string
}

func startMySQLPart(t *testing.T, image string) *mysqlPart {
	t.Helper()
	return startMySQLPartOn(t, image, "", "")
}

// startMySQLPartOn starts a part with its data in the named volume vol (none:
// the image's own) and root's password rootPW (empty: a new one), so a test
// can start a second image on the first one's data, as an update does.
func startMySQLPartOn(t *testing.T, image, vol, rootPW string) *mysqlPart {
	t.Helper()
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	engine, version, _ := strings.Cut(image, ":")
	stamp := time.Now().Format("150405.000")
	stamp = strings.ReplaceAll(stamp, ".", "")
	p := &mysqlPart{d: d, engine: engine, name: "ss-my-" + stamp, host: "shopdb", net: "ss-my-net-" + stamp,
		rootPW: cmp.Or(rootPW, "R00t"+databases.Password())}
	if err := d.EnsureNetwork(ctx, p.net, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveNetwork(context.Background(), p.net) })
	mem := int64(512 << 20)
	if engine == proto.EngineMySQL {
		mem = 1 << 30
	}
	p.part = proto.DesiredService{ID: "db-" + stamp, Name: p.name, Image: image, Network: p.net, Aliases: []string{p.host},
		MemoryBytes: mem, Command: databases.MySQLCommand(engine, version, mem), Env: map[string]string{}}
	if vol != "" {
		p.part.Volumes = []proto.Mount{{Volume: vol, Path: "/var/lib/mysql"}}
	}
	// The part's own variables, placed as a deploy places them: a variable
	// with a file goes in the file only.
	if err := databases.MySQLVariables(engine, p.rootPW, func(n, v string, m variables.Meta) error {
		if m.AsFile != "" {
			p.part.Files = append(p.part.Files, proto.File{Path: m.AsFile, Content: []byte(v), Mode: 0o444})
		} else {
			p.part.Env[n] = v
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	id, err := d.Start(ctx, p.part, p.name)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveWithVolumes(context.Background(), id) })
	p.app = proto.DesiredService{ID: "app-" + stamp, Name: "shop-web", Network: p.net}
	if p.r, err = NewReconciler(d, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	p.r.desired.Services = []proto.DesiredService{p.part, p.app}
	// The health check, as the deploy runs it.
	hc := proto.HealthCheck{Kind: "exec", Command: databases.MySQLHealth(engine), Timeout: 5 * time.Second}
	if err := d.Health(ctx, id, hc, 4*time.Minute); err != nil {
		var logs bytes.Buffer
		ch, _ := d.LogsTail(ctx, id, 30)
		for l := range ch {
			logs.WriteString(l.Text + "\n")
		}
		t.Fatalf("%s never became healthy: %v\n%s", image, err, logs.String())
	}
	return p
}

// root runs SQL in the part as root, as Stackstead's own work does.
func (p *mysqlPart) root(t *testing.T, sql string) string {
	t.Helper()
	var out bytes.Buffer
	if se, err := p.d.ExecIn(context.Background(), p.name, mysqlRoot(p.engine), strings.NewReader(sql), &out); err != nil {
		t.Fatalf("as root %q: %v %s", sql, err, se)
	}
	return strings.TrimSpace(out.String())
}

// from signs in from a short-lived container on the part's network, as an
// app would, with user and password in a client file, and runs sql.
func (p *mysqlPart) from(t *testing.T, user, pw, db, sql string) (string, int) {
	t.Helper()
	const cnf = "/tmp/it.cnf"
	probe := proto.DesiredService{ID: p.app.ID, Name: "shop-web-it", Network: p.net, MemoryBytes: 64 << 20,
		Files: []proto.File{{Path: cnf, Content: []byte(proto.MySQLClientConfig(user, pw)), Mode: 0o600}}}
	cmd := []string{proto.MySQLClient(p.engine), "--defaults-extra-file=" + cnf, "--protocol=TCP", "-h", p.host, "-P", "3306",
		"--connect-timeout=10", "-N", "-B", "-e", sql}
	if db != "" {
		cmd = append(cmd, db)
	}
	out, code, err := p.d.Exec(context.Background(), p.part.Image, probe, cmd, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(out), code
}

func (p *mysqlPart) userJob(op, user, pw string, dbs ...string) proto.JobResult {
	return p.r.dbUser(context.Background(), proto.Job{ID: "j", Kind: proto.JobDBUser, DBUser: &proto.DBUserJob{
		Database: proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}, Op: op, User: user, Password: pw,
		AppID: p.app.ID, Host: p.host, Databases: dbs}})
}

// userJobKept is a user job on databases kept on purpose (a revive).
func (p *mysqlPart) userJobKept(op, user, pw string, dbs ...string) proto.JobResult {
	return p.r.dbUser(context.Background(), proto.Job{ID: "j", Kind: proto.JobDBUser, DBUser: &proto.DBUserJob{
		Database: proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}, Op: op, User: user, Password: pw,
		AppID: p.app.ID, Host: p.host, Databases: dbs, KeptDatabases: true}})
}

// TestMySQLPartReal: a part started as Stackstead starts it, on each line.
// Root cannot sign in from the network; the helper makes an app's user
// and database, a name used is said as taken, the proof signs in from the
// app's network, the user sees only its own databases ("_" is no
// wildcard), drop removes the user and keeps its data, ensure puts it
// back, and the wordpress image signs in as its own user and makes its
// tables (#1442.9).
func TestMySQLPartReal(t *testing.T) {
	for _, image := range mysqlImages(t) {
		t.Run(image, func(t *testing.T) { mysqlPartReal(t, image) })
	}
}

func mysqlPartReal(t *testing.T, image string) {
	p := startMySQLPart(t, image)
	ctx := context.Background()

	// The server runs with Stackstead's options.
	coll := p.root(t, "SELECT @@collation_server")
	if coll != proto.MySQLCollation(p.engine) {
		t.Errorf("collation_server = %q", coll)
	}
	if bp := p.root(t, "SELECT @@innodb_buffer_pool_size"); bp != strconv.FormatInt(p.part.MemoryBytes/2, 10) {
		t.Errorf("innodb_buffer_pool_size = %s, want half of %d", bp, p.part.MemoryBytes)
	}
	if lb := p.root(t, "SELECT @@log_bin"); lb != "0" {
		t.Errorf("log_bin = %q, want off", lb)
	}
	// Its numbers, read as the dashboard shows them (decision 0020 section 7).
	var sample *proto.DatabaseSample
	for _, x := range p.r.DatabaseStats(ctx) {
		if x.ServiceID == p.part.ID {
			sample = &x
		}
	}
	if sample == nil {
		t.Fatal("no numbers read")
	}
	if v := sample.Values; v["max_connections"] <= 0 || v["connections"] < 0 || v["size_bytes"] < 0 || v["cache_hit_pct"] < 0 || v["cache_hit_pct"] > 100 {
		t.Errorf("numbers = %v", v)
	}
	if want := strings.SplitN(strings.SplitN(image, ":", 2)[1], ".", 2)[0]; !strings.HasPrefix(sample.Version, want+".") {
		t.Errorf("version = %q", sample.Version)
	}
	// Root may not sign in from the network, with the right password.
	if out, code := p.from(t, "root", p.rootPW, "", "SELECT 1"); code == 0 {
		t.Fatalf("root signed in from the network: %s", out)
	}
	// Nor may anyone without a password.
	if out, code := p.from(t, "", "", "", "SELECT 1"); code == 0 {
		t.Fatalf("someone with no password signed in from the network: %s", out)
	}

	pw := databases.Password()
	if res := p.userJob(proto.DBUserMake, "shop_web", pw, "shop_web"); !res.OK {
		t.Fatalf("make: %s", res.Message)
	}
	if res := p.userJob(proto.DBUserMake, "shop_web", pw, "shop_web"); res.OK || !res.DBUser.Taken {
		t.Fatalf("make again = %+v", res)
	}
	if res := p.userJob(proto.DBUserProve, "shop_web", pw, "shop_web"); !res.OK {
		t.Fatalf("prove: %s", res.Message)
	}
	if res := p.userJob(proto.DBUserProve, "shop_web", "Wr0ngPassw0rdWr0ngPassw0rd", "shop_web"); res.OK || !strings.Contains(res.Message, "did not accept") {
		t.Fatalf("prove with a wrong password = %+v", res)
	}
	if out, code := p.from(t, "shop_web", pw, "shop_web", "CREATE TABLE orders (id INT PRIMARY KEY); INSERT INTO orders VALUES (1), (2)"); code != 0 {
		t.Fatalf("the app's user could not make its table: %s", out)
	}
	if c := p.root(t, "SELECT DEFAULT_COLLATION_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME = 'shop_web'"); c != proto.MySQLCollation(p.engine) {
		t.Errorf("the new database's collation = %q", c)
	}
	// A password change's second user is made on the app's own database,
	// which exists and holds its data: kept, so it is granted, not refused.
	pwB := databases.Password()
	if res := p.userJobKept(proto.DBUserMake, "shop_web_b", pwB, "shop_web"); !res.OK {
		t.Fatalf("the second user on the app's database: %s", res.Message)
	}
	if out, code := p.from(t, "shop_web_b", pwB, "shop_web", "SELECT COUNT(*) FROM orders"); code != 0 || out != "2" {
		t.Fatalf("the second user reads %q (%d)", out, code)
	}
	if res := p.userJob(proto.DBUserDrop, "shop_web_b", ""); !res.OK {
		t.Fatalf("drop the second user: %s", res.Message)
	}

	// Another app's database, and one "shop_web" would match if "_" were a
	// wildcard in the grant.
	other := databases.Password()
	if res := p.userJob(proto.DBUserMake, "other_app", other, "other_app"); !res.OK {
		t.Fatalf("make other: %s", res.Message)
	}
	p.root(t, "CREATE DATABASE shopXweb; CREATE TABLE shopXweb.secret (x INT); CREATE TABLE other_app.secret (x INT);")
	dbs, code := p.from(t, "shop_web", pw, "", "SHOW DATABASES")
	if code != 0 || !strings.Contains(dbs, "shop_web") || strings.Contains(dbs, "shopXweb") || strings.Contains(dbs, "other_app") || strings.Contains(dbs, "\nmysql") {
		t.Fatalf("the app's user sees %q", dbs)
	}
	for _, sql := range []string{"SELECT * FROM shopXweb.secret", "SELECT * FROM other_app.secret", "SELECT * FROM mysql.user", "CREATE DATABASE mine"} {
		if out, code := p.from(t, "shop_web", pw, "shop_web", sql); code == 0 {
			t.Errorf("the app's user could %q: %s", sql, out)
		}
	}

	// The password is in no file the server wrote.
	var found bytes.Buffer
	_, _ = p.d.ExecIn(ctx, p.name, []string{"sh", "-c", "grep -rl " + pw + " /var/lib/mysql 2>/dev/null | head -1"}, nil, &found)
	if found.Len() > 0 {
		t.Fatalf("the app's password is in %s", found.String())
	}

	// WordPress signs in as its own user and makes its tables.
	wordpressSignsIn(t, p, "shop_web", pw)

	// Drop: the user goes, its data stays.
	if res := p.userJob(proto.DBUserDrop, "shop_web", ""); !res.OK {
		t.Fatalf("drop: %s", res.Message)
	}
	if out, code := p.from(t, "shop_web", pw, "shop_web", "SELECT 1"); code == 0 {
		t.Fatalf("signed in after drop: %s", out)
	}
	if n := p.root(t, "SELECT COUNT(*) FROM shop_web.orders"); n != "2" {
		t.Fatalf("after drop the app's rows = %q", n)
	}
	if res := p.userJob(proto.DBUserDrop, "shop_web", ""); !res.OK {
		t.Fatalf("drop again: %s", res.Message)
	}
	// A new link of an app whose names work out the same (the old one
	// unlinked) is never given the old data: its database's name is taken,
	// nothing is made, and the next name gets an empty database. A
	// database made from the terminal is taken the same way.
	if res := p.userJob(proto.DBUserMake, "shop_web", pw, "shop_web"); res.OK || !res.DBUser.Taken || !strings.Contains(res.Message, "database named shop_web") {
		t.Fatalf("a new link onto the old database = %+v", res)
	}
	if out, code := p.from(t, "shop_web", pw, "shop_web", "SELECT 1"); code == 0 {
		t.Fatalf("the refused make made the user: %s", out)
	}
	p.root(t, "CREATE DATABASE byhand; CREATE TABLE byhand.mine (x INT)")
	if res := p.userJob(proto.DBUserMake, "byhand", pw, "byhand"); res.OK || !res.DBUser.Taken {
		t.Fatalf("a new link onto a database made by hand = %+v", res)
	}
	pw3 := databases.Password()
	if res := p.userJob(proto.DBUserMake, "shop_web_2", pw3, "shop_web_2"); !res.OK {
		t.Fatalf("make under the next name: %s", res.Message)
	}
	if out, code := p.from(t, "shop_web_2", pw3, "shop_web_2", "SHOW TABLES"); code != 0 || out != "" {
		t.Fatalf("the new link's database = %q (%d)", out, code)
	}
	if out, code := p.from(t, "shop_web_2", pw3, "shop_web_2", "SELECT * FROM shop_web.orders"); code == 0 {
		t.Fatalf("the new link reads the old data: %s", out)
	}
	if n := p.root(t, "SELECT COUNT(*) FROM shop_web.orders"); n != "2" {
		t.Fatalf("the old data after the new link = %q", n)
	}
	// Ensure puts it back, with a new password.
	pw2 := databases.Password()
	if res := p.userJob(proto.DBUserEnsure, "shop_web", pw2, "shop_web"); !res.OK {
		t.Fatalf("ensure: %s", res.Message)
	}
	if out, code := p.from(t, "shop_web", pw2, "shop_web", "SELECT COUNT(*) FROM orders"); code != 0 || out != "2" {
		t.Fatalf("after ensure = %q (%d)", out, code)
	}
	if res := p.userJob(proto.DBUserEnsure, "shop_web", pw2, "shop_web"); !res.OK {
		t.Fatalf("ensure again: %s", res.Message)
	}

	// The job refuses what it would not write as it is.
	for _, j := range []struct{ user, pw, db string }{
		{"x'@'%'; DROP USER root; --", pw, "shop"},
		{"root", pw, "shop"},
		{"shop_owner", pw, "shop"},
		{"ok_name", "short'pw", "shop"},
		{"ok_name", pw, "a`b"},
		{"ok_name", pw, "mysql"},
	} {
		if res := p.userJob(proto.DBUserMake, j.user, j.pw, j.db); res.OK {
			t.Errorf("%+v was accepted", j)
		}
	}
}

// wordpressSignsIn runs the wordpress image with the variables Stackstead
// fills for it and installs WordPress: it signs in as user and its tables
// are in the user's database.
func wordpressSignsIn(t *testing.T, p *mysqlPart, user, pw string) {
	t.Helper()
	ctx := context.Background()
	if _, err := exec.Command("docker", "image", "inspect", "wordpress:6").Output(); err != nil {
		if err := p.d.Pull(ctx, "wordpress:6", nil); err != nil {
			t.Fatalf("the wordpress image: %v", err)
		}
	}
	wp := proto.DesiredService{ID: p.app.ID, Name: p.name + "-wp", Image: "wordpress:6", Network: p.net, MemoryBytes: 256 << 20,
		Env: map[string]string{"WORDPRESS_DB_HOST": p.host + ":3306", "WORDPRESS_DB_USER": user, "WORDPRESS_DB_PASSWORD": pw, "WORDPRESS_DB_NAME": user}}
	id, err := p.d.Start(ctx, wp, wp.Name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.d.RemoveWithVolumes(context.Background(), id) }()
	install := `define('WP_INSTALLING', true); $_SERVER['HTTP_HOST'] = 'shop.test';
require '/var/www/html/wp-load.php'; require_once '/var/www/html/wp-admin/includes/upgrade.php';
$r = wp_install('Shop', 'admin', 'admin@example.com', false, '', 'Adm1nPassw0rd');
global $wpdb; echo $wpdb->get_var('SELECT CURRENT_USER()'), "\n";`
	deadline := time.Now().Add(2 * time.Minute)
	for {
		var out bytes.Buffer
		se, err := p.d.ExecIn(ctx, wp.Name, []string{"sh", "-c", "test -f /var/www/html/wp-config.php && cd /var/www/html && php -r \"$0\"", install}, nil, &out)
		if err == nil {
			if got := strings.TrimSpace(out.String()); !strings.HasSuffix(got, user+"@%") {
				t.Fatalf("WordPress signed in as %q", got)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("WordPress did not install: %v %s %s", err, se, out.String())
		}
		time.Sleep(2 * time.Second)
	}
	if n, code := p.from(t, user, pw, user, "SELECT COUNT(*) FROM wp_users"); code != 0 || n != "1" {
		t.Fatalf("WordPress's users table = %q (%d)", n, code)
	}
}

// mysqlOlderPatch is an older patch of each offered line, to update from.
var mysqlOlderPatch = map[string]string{
	"mariadb:12.3": "mariadb:12.3.3", "mariadb:11.8": "mariadb:11.8.8", "mariadb:11.4": "mariadb:11.4.12",
	"mariadb:10.11": "mariadb:10.11.18", "mysql:8.4": "mysql:8.4.11",
}

// An update within a line (decision 0020, section 5) starts the newer patch's
// image on the same data: every row is still there, root still signs in, and
// the server says the newer version. Going back to the older patch on the
// files the newer one wrote keeps every row too (review of #1489).
func TestMySQLPatchUpdateReal(t *testing.T) {
	for _, image := range mysqlImages(t) {
		t.Run(image, func(t *testing.T) {
			older, ok := mysqlOlderPatch[image]
			if !ok {
				t.Skipf("no older patch known for %s", image)
			}
			ctx := context.Background()
			vol := "ss-my-upd-" + strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
			p1 := startMySQLPartOn(t, older, vol, "")
			t.Cleanup(func() { _ = p1.d.RemoveVolume(context.Background(), vol) })
			p1.root(t, "create database shop; create table shop.orders (id int primary key, item text) engine=innodb; insert into shop.orders values (1, 'tea'), (2, 'cups');")
			was := p1.root(t, "select version();")
			if err := p1.d.Stop(ctx, p1.name, 30*time.Second); err != nil {
				t.Fatal(err)
			}
			if err := p1.d.Remove(ctx, p1.name); err != nil {
				t.Fatal(err)
			}
			p2 := startMySQLPartOn(t, image, vol, p1.rootPW)
			if n := p2.root(t, "select count(*) from shop.orders;"); n != "2" {
				t.Fatalf("rows after the update = %q, want 2", n)
			}
			now := p2.root(t, "select version();")
			if !databases.NewerVersion(strings.SplitN(now, "-", 2)[0], strings.SplitN(was, "-", 2)[0]) {
				t.Fatalf("version %q after the update, was %q", now, was)
			}
			// The way back (review of #1489): when the update fails, the
			// older patch starts again on the files the newer one opened,
			// wrote and shut down; nothing may be lost.
			p2.root(t, "insert into shop.orders values (3, 'pot');")
			if err := p2.d.Stop(ctx, p2.name, 30*time.Second); err != nil {
				t.Fatal(err)
			}
			if err := p2.d.Remove(ctx, p2.name); err != nil {
				t.Fatal(err)
			}
			p3 := startMySQLPartOn(t, older, vol, p1.rootPW)
			if n := p3.root(t, "select count(*) from shop.orders;"); n != "3" {
				t.Fatalf("rows after going back = %q, want 3", n)
			}
			if back := p3.root(t, "select version();"); back != was {
				t.Fatalf("version %q after going back, want %q", back, was)
			}
			if err := p3.d.Stop(ctx, p3.name, 30*time.Second); err != nil {
				t.Fatal(err)
			}
			t.Logf("%s: %s to %s and back, every row kept", image, was, now)
		})
	}
}
