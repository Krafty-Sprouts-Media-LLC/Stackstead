package agent

import (
	"bytes"
	"cmp"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// startMariaDBOn starts a MariaDB part as Stackstead starts one, on the
// data volume vol, with root's password (new when empty) and env beside
// its own variables, and waits for it to be healthy.
func startMariaDBOn(t *testing.T, image, vol, rootPW string, env map[string]string) *mysqlPart {
	t.Helper()
	ctx := context.Background()
	d, err := docker.New()
	if err != nil || d.Ping(ctx) != nil {
		t.Skip("Docker is not available")
	}
	engine, version, _ := strings.Cut(image, ":")
	stamp := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	p := &mysqlPart{d: d, engine: engine, name: "ss-mv-" + stamp, host: "shopdb", net: "ss-mv-net-" + stamp,
		rootPW: cmp.Or(rootPW, "R00t"+databases.Password())}
	if err := d.EnsureNetwork(ctx, p.net, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveNetwork(context.Background(), p.net) })
	mem := int64(512 << 20)
	p.part = proto.DesiredService{ID: "db-" + stamp, Name: p.name, Image: image, Network: p.net, Aliases: []string{p.host},
		MemoryBytes: mem, Command: databases.MySQLCommand(engine, version, mem), Env: map[string]string{},
		Volumes: []proto.Mount{{Volume: vol, Path: "/var/lib/mysql"}}}
	for k, v := range env {
		p.part.Env[k] = v
	}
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
	t.Cleanup(func() { _ = d.Remove(context.Background(), id) })
	p.app = proto.DesiredService{ID: "app-" + stamp, Name: "shop-web", Network: p.net}
	if p.r, err = NewReconciler(d, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	p.r.desired.Services = []proto.DesiredService{p.part, p.app}
	hc := proto.HealthCheck{Kind: "exec", Command: databases.MySQLHealth(engine), Timeout: 5 * time.Second}
	if err := d.Health(ctx, id, hc, 6*time.Minute); err != nil {
		var logs bytes.Buffer
		ch, _ := d.LogsTail(ctx, id, 30)
		for l := range ch {
			logs.WriteString(l.Text + "\n")
		}
		t.Fatalf("%s never became healthy: %v\n%s", image, err, logs.String())
	}
	return p
}

// check is the move's check of p, as the control server asks for it.
func (p *mysqlPart) check(t *testing.T) *proto.DBCheck {
	t.Helper()
	res := p.r.dbQuery(context.Background(), proto.Job{ID: "c", Kind: proto.JobDBQuery,
		DBQuery: &proto.DBQueryJob{Database: proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}, Mode: proto.DBQueryCheck}})
	if !res.OK || res.DBQuery == nil || res.DBQuery.Check == nil {
		t.Fatalf("check: %s", res.Message)
	}
	return res.DBQuery.Check
}

// copyFiles is the move's copy, as the control server asks for it.
func (p *mysqlPart) copyFiles(from, to, image string, roomOnly bool) proto.JobResult {
	return p.r.dbMove(context.Background(), proto.Job{ID: "m", Kind: proto.JobDBMove, DBMove: &proto.DBMoveJob{
		From: proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}, RoomOnly: roomOnly,
		Volume: &proto.DBVolumeCopy{From: from, To: to, Image: image}}})
}

// A MariaDB move to a newer line (#96, decision 0020 section 5, as the
// owner decided on 2026-12-07), one line at a time from 10.11 to 12.3, as
// the helper does it: the database is checked, stopped, its files copied
// to a new volume; the newer line starts on the copy with
// MARIADB_AUTO_UPGRADE, and its check matches the old one (rows, columns,
// indexes, checksums, views), with its views, routines, triggers, events
// and app user working. Going back starts the older line on the old
// volume, which the move never wrote to. A running database's files are
// not copied.
func TestMariaDBLineMoveReal(t *testing.T) {
	images := mysqlImages(t)
	for _, want := range []string{"mariadb:10.11", "mariadb:11.4", "mariadb:11.8", "mariadb:12.3"} {
		if !strings.Contains(strings.Join(images, " "), want) {
			t.Skipf("the move runs 10.11, 11.4, 11.8 and 12.3; %s is not in %v", want, images)
		}
	}
	ctx := context.Background()
	stamp := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	lines := []string{"10.11", "11.4", "11.8", "12.3"}
	vols := make([]string, len(lines))
	for i, l := range lines {
		vols[i] = "ss-mv-" + stamp + "-" + strings.ReplaceAll(l, ".", "-")
	}
	p := startMariaDBOn(t, "mariadb:"+lines[0], vols[0], "", nil)
	rootPW := p.rootPW
	t.Cleanup(func() {
		for _, v := range vols {
			_ = p.d.RemoveVolume(context.Background(), v)
		}
	})
	p.root(t, `CREATE DATABASE shop CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE TABLE shop.orders (id INT AUTO_INCREMENT PRIMARY KEY, item VARCHAR(200) NOT NULL, price DECIMAL(10,2), at DATETIME(6),
  note TEXT, data JSON, KEY by_item (item)) ENGINE=InnoDB;
INSERT INTO shop.orders (item, price, at, note, data) VALUES ('tea', 3.50, '2026-12-07 08:00:00.123456', 'größer ☕', '{"a":1}'),
  ('cups', 12.00, NULL, NULL, NULL), ('pot', 30.10, '2026-01-01 00:00:00', 'x', '[1,2]');
CREATE TABLE shop.lines (id INT PRIMARY KEY, order_id INT, n INT, FOREIGN KEY (order_id) REFERENCES shop.orders(id)) ENGINE=InnoDB;
INSERT INTO shop.lines VALUES (1, 1, 2), (2, 2, 6);
CREATE TABLE shop.legacy (k INT PRIMARY KEY, v VARCHAR(20)) ENGINE=MyISAM;
INSERT INTO shop.legacy VALUES (1, 'a'), (2, 'b');
CREATE VIEW shop.totals AS SELECT item, price FROM shop.orders;
CREATE TRIGGER shop.audit BEFORE INSERT ON shop.lines FOR EACH ROW SET NEW.n = GREATEST(NEW.n, 1);
CREATE PROCEDURE shop.how_many() SELECT COUNT(*) FROM shop.orders;
CREATE EVENT shop.tidy ON SCHEDULE EVERY 1 DAY DO DELETE FROM shop.lines WHERE n < 0;`)
	userPW := databases.Password()
	if r := p.userJob(proto.DBUserEnsure, "shop_web", userPW, "shop"); !r.OK {
		t.Fatalf("set the app's user's password: %s", r.Message)
	}

	// A running database's files are not copied.
	if r := p.copyFiles(vols[0], vols[1], p.part.Image, false); r.OK || !strings.Contains(r.Message, "still runs") {
		t.Fatalf("a copy while it runs = %+v", r)
	}
	for i := 1; i < len(lines); i++ {
		from, to := lines[i-1], lines[i]
		before := p.check(t)
		if len(before.Tables) != 3 || before.Views != 1 {
			t.Fatalf("on %s the check found %+v", from, before)
		}
		if r := p.copyFiles(vols[i-1], vols[i], p.part.Image, true); !r.OK {
			t.Fatalf("room for %s: %s", to, r.Message)
		}
		if err := p.d.Stop(ctx, p.name, 30*time.Second); err != nil {
			t.Fatal(err)
		}
		if r := p.copyFiles(vols[i-1], vols[i], p.part.Image, false); !r.OK {
			t.Fatalf("copy %s to %s: %s", from, to, r.Message)
		}
		if err := p.d.Remove(ctx, p.name); err != nil {
			t.Fatal(err)
		}
		next := startMariaDBOn(t, "mariadb:"+to, vols[i], rootPW, map[string]string{"MARIADB_AUTO_UPGRADE": "1"})
		after := next.check(t)
		rows, answers, diffs := databases.CompareChecks(before, after)
		if !rows || !answers {
			t.Fatalf("%s to %s: the copy does not match: %v", from, to, diffs)
		}
		if v := next.root(t, "SELECT VERSION();"); !strings.HasPrefix(v, to+".") {
			t.Fatalf("%s to %s: the copy runs %s", from, to, v)
		}
		if n := next.root(t, "CALL shop.how_many();"); n != "3" {
			t.Fatalf("%s to %s: the procedure says %q", from, to, n)
		}
		if n := next.root(t, "INSERT INTO shop.lines VALUES (9, 3, -4); SELECT n FROM shop.lines WHERE id = 9; DELETE FROM shop.lines WHERE id = 9;"); n != "1" {
			t.Fatalf("%s to %s: the trigger left n = %q", from, to, n)
		}
		if out, code := next.from(t, "shop_web", userPW, "shop", "SELECT COUNT(*) FROM totals"); code != 0 || out != "3" {
			t.Fatalf("%s to %s: the app's user reads %q (%d)", from, to, out, code)
		}
		t.Logf("%s to %s: %d tables, the same rows, columns, indexes and checksums; the app's user signs in", from, to, len(after.Tables))
		p = next
	}

	// Going back: 10.11 starts on its volume as it was, which no move wrote to.
	p.root(t, "INSERT INTO shop.orders (item) VALUES ('after the move');")
	back := startMariaDBOn(t, "mariadb:"+lines[0], vols[0], rootPW, nil)
	if v := back.root(t, "SELECT VERSION();"); !strings.HasPrefix(v, lines[0]+".") {
		t.Fatalf("going back runs %s", v)
	}
	if n := back.root(t, "SELECT COUNT(*) FROM shop.orders;"); n != "3" {
		t.Fatalf("going back: %s orders, want the 3 from before the move", n)
	}
	if out, code := back.from(t, "shop_web", userPW, "shop", "SELECT COUNT(*) FROM orders"); code != 0 || out != "3" {
		t.Fatalf("going back: the app's user reads %q (%d)", out, code)
	}
}

// #1510 item 4: before a line move's copy, MariaDB is stopped with a full
// shutdown (innodb_fast_shutdown 0), held stopped, and its own log proves
// it shut down completely; Release lets it go.
func TestMariaDBCleanStopReal(t *testing.T) {
	images := mysqlImages(t)
	if !strings.Contains(strings.Join(images, " "), "mariadb:10.11") {
		t.Skipf("needs mariadb:10.11 in %v", images)
	}
	stamp := strings.ReplaceAll(time.Now().Format("150405.000"), ".", "")
	vol := "ss-cs-" + stamp
	p := startMariaDBOn(t, "mariadb:10.11", vol, "", nil)
	t.Cleanup(func() { _ = p.d.RemoveVolume(context.Background(), vol) })
	p.root(t, "CREATE DATABASE shop; CREATE TABLE shop.t (id INT PRIMARY KEY) ENGINE=InnoDB; INSERT INTO shop.t VALUES (1), (2);")
	res := p.r.dbMove(context.Background(), proto.Job{ID: "s", Kind: proto.JobDBMove, DBMove: &proto.DBMoveJob{
		From: proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}, CleanStop: true}})
	if !res.OK {
		t.Fatalf("clean stop: %s", res.Message)
	}
	if _, err := p.r.runningContainer(context.Background(), p.part.ID); err == nil {
		t.Fatal("the database still runs after its clean stop")
	}
	if !p.r.importHeldStopped(p.part.ID) {
		t.Fatal("the database is not held stopped after its clean stop")
	}
	if r := p.r.dbMove(context.Background(), proto.Job{ID: "r", Kind: proto.JobDBMove, DBMove: &proto.DBMoveJob{
		From: proto.DBRef{ServiceID: p.part.ID, Engine: p.engine}, Release: true}}); !r.OK && !strings.Contains(r.Message, "heal") {
		t.Fatalf("release: %s", r.Message)
	}
	if p.r.importHeldStopped(p.part.ID) {
		t.Fatal("the hold outlived its release")
	}
}
