// Tests for the danger list: what is stopped, what is not, and the words.
package danger

import (
	"strings"
	"testing"
)

var appCtx = Context{
	AppDir:  "/app",
	Volumes: []Path{{Name: "data", Path: "/app/storage", Size: 2_300_000_000}},
}

func TestStopped(t *testing.T) {
	psql := Context{Client: ClientPsql}
	redis := Context{Client: ClientRedis}
	cases := []struct {
		line string
		ctx  Context
		want string // part of the words
	}{
		{"rm -rf /", appCtx, "every file"},
		{"rm -rf /*", appCtx, "every file"},
		{"sudo rm -rf --no-preserve-root /", appCtx, "every file"},
		{"rm -rf /app/storage", appCtx, "the volume data (/app/storage, 2.3 GB)"},
		{"rm -rf /app/storage/", appCtx, "the volume data"},
		{"rm -rf /app/storage/*", appCtx, "the volume data"},
		{"rm -r /app", appCtx, "the app's folder (/app)"},
		{"cd /tmp && rm -R /app", appCtx, "the app's folder"},
		{"rm --recursive --force /app", appCtx, "the app's folder"},
		{"/bin/rm -fr /app", appCtx, "the app's folder"},
		{"FOO=1 rm -rf '/app'", appCtx, "the app's folder"},
		{"find /app/storage -delete", appCtx, "the volume data"},
		{"find /app -name '*.log' -exec rm {} +", appCtx, "the app's folder"},
		{"mkfs.ext4 /dev/sda1", appCtx, "formats a disk"},
		{"dd if=x of=/dev/sda", appCtx, "/dev/sda"},
		{"reboot", appCtx, "restarts"},
		{"shutdown -h now", appCtx, "shuts down"},
		{"sudo systemctl poweroff", appCtx, "shuts down"},
		{"docker rm -f web-1", appCtx, "from Docker"},
		{"docker container rm web-1", appCtx, "from Docker"},
		{"docker volume rm x", appCtx, "volumes"},
		{"docker volume prune -f", appCtx, "volumes"},
		{"docker system prune -a", appCtx, "Docker is not using"},
		{"docker compose down -v", appCtx, "their volumes"},
		{"docker-compose down --volumes", appCtx, "their volumes"},
		{"DROP DATABASE app;", psql, "the database app"},
		{"drop table users", psql, "the table users"},
		{"DROP TABLE IF EXISTS orders;", psql, "the table orders"},
		{"drop schema billing cascade;", psql, "the schema billing"},
		{"TRUNCATE orders", psql, "empties the table orders"},
		{"DELETE FROM users;", psql, "every row in users"},
		{"delete\nfrom users\n;", psql, "every row in users"},
		{"UPDATE users SET a=1;", psql, "every row in users"},
		{"SELECT 1; DROP TABLE users;", psql, "the table users"},
		{`\! rm -rf /`, psql, "every file"},
		{"FLUSHALL", redis, "every key"},
		{"flushdb", redis, "every key"},
		{"CONFIG SET dir /tmp", redis, "Redis saves"},
		{`psql -c "DROP TABLE users"`, appCtx, "the table users"},
		{"psql app -c 'truncate orders'", appCtx, "empties the table orders"},
		{"redis-cli -h cache -a x FLUSHALL", appCtx, "every key"},
		{"valkey-cli -h cache FLUSHALL", appCtx, "every key"}, // #864
	}
	for _, c := range cases {
		words, ok := Check(c.line, c.ctx)
		if !ok {
			t.Errorf("%q was not stopped", c.line)
			continue
		}
		if !strings.Contains(words, c.want) {
			t.Errorf("%q: words %q do not say %q", c.line, words, c.want)
		}
		if strings.Contains(words, "—") || strings.Contains(strings.ToLower(words), "container") {
			t.Errorf("%q: words %q break the copy rules", c.line, words)
		}
	}
}

func TestNotStopped(t *testing.T) {
	psql := Context{Client: ClientPsql}
	redis := Context{Client: ClientRedis}
	cases := []struct {
		line string
		ctx  Context
	}{
		{"rm file.txt", appCtx},
		{"rm -rf /tmp/x", appCtx},
		{"rm -rf /app/storage/cache", appCtx},
		{"rm /app", appCtx}, // not recursive: rm refuses a folder
		{"rm -rf node_modules", appCtx},
		{"find /app -name '*.log'", appCtx},
		{"echo rm -rf /", appCtx},
		{"grep -r reboot /app", appCtx},
		{"docker ps", appCtx},
		{"docker compose down", appCtx},
		{"docker volume ls", appCtx},
		{"ls -la", appCtx},
		{"", appCtx},
		{"DELETE FROM users WHERE id=1;", psql},
		{"UPDATE users SET a=1 WHERE id=2;", psql},
		{"SELECT 1;", psql},
		{"select * from t where note = 'drop table users';", psql},
		{"drop table users", appCtx}, // a shell has no drop command
		{"GET key", redis},
		{"CONFIG GET dir", redis},
		{"redis-cli GET x", appCtx},
	}
	for _, c := range cases {
		if words, ok := Check(c.line, c.ctx); ok {
			t.Errorf("%q was stopped: %s", c.line, words)
		}
	}
}

func TestServerProtectsDockerData(t *testing.T) {
	ctx := Context{Server: true, Volumes: []Path{{Name: "Docker's data", Path: "/var/lib/docker"}}}
	words, ok := Check("rm -rf /var/lib/docker/volumes", ctx)
	if ok {
		t.Fatalf("a folder inside a protected one is ordinary work, got %q", words)
	}
	words, ok = Check("rm -rf /var/lib/docker", ctx)
	if !ok || !strings.Contains(words, "Docker's data") {
		t.Fatalf("got %q, %v", words, ok)
	}
	words, ok = Check("rm -rf /", ctx)
	if !ok || !strings.Contains(words, "the server") {
		t.Fatalf("got %q, %v", words, ok)
	}
}

// MariaDB's and MySQL's client (#96): what psql stops, with backquotes,
// and removing or changing a user, which every app signs in as.
func TestMySQLClient(t *testing.T) {
	my := Context{Client: ClientMySQL}
	for line, want := range map[string]string{
		"DROP DATABASE `shop`;":                       "the database shop",
		"drop table `orders`":                         "the table orders",
		"TRUNCATE TABLE `shop`.`orders`":              "empties the table shop.orders",
		"DELETE FROM `orders`;":                       "every row in orders",
		"DROP USER 'shop_web'@'%';":                   "removes a database user",
		"drop user if exists shop_web":                "removes a database user",
		"ALTER USER 'shop_web'@'%' IDENTIFIED BY 'x'": "changes a database user",
		"RENAME USER a TO b":                          "changes a database user",
		`\! rm -rf /`:                                 "every file",
	} {
		if got, ok := Check(line, my); !ok || !strings.Contains(got, want) {
			t.Errorf("%q = %q, %v; want %q", line, got, ok, want)
		}
	}
	for _, line := range []string{"SELECT * FROM `orders`", "DELETE FROM orders WHERE id = 1", "CREATE USER x", "SELECT 'DROP USER x'"} {
		if got, ok := Check(line, my); ok {
			t.Errorf("%q was stopped: %q", line, got)
		}
	}
	// psql's ALTER USER is not stopped: PostgreSQL's apps are not made so.
	if _, ok := Check("ALTER USER app WITH PASSWORD 'x'", Context{Client: ClientPsql}); ok {
		t.Error("psql's ALTER USER was stopped")
	}
	// From a shell, the client's -e and --execute.
	for _, line := range []string{`mariadb -e "DROP USER 'a'@'%'"`, `mysql --execute="DROP TABLE orders" shop`, "mysql -u root -e 'TRUNCATE `t`'"} {
		if _, ok := Check(line, appCtx); !ok {
			t.Errorf("%q was not stopped", line)
		}
	}
}

// #715: ClickHouse's own statements that delete data are caught; reads are not.
func TestClickHouseStatements(t *testing.T) {
	c := Context{Client: ClientClickHouse}
	for line, want := range map[string]string{
		"ALTER TABLE events DELETE WHERE d < today()":       "This deletes rows from the table events",
		"alter table app.events drop partition 202612":      "This deletes a partition of the table app.events",
		"ALTER TABLE events ON CLUSTER c DROP PART 'all_1'": "This deletes a partition of the table events",
		"DETACH TABLE events":                               "This takes events away from the apps",
		"SYSTEM DROP REPLICA 'r1'":                          "This drops ClickHouse's replica",
		"DROP TABLE events":                                 "This deletes the table events",
		"TRUNCATE TABLE events":                             "This empties the table events",
		"DROP USER countly_web":                             "This removes a database user",
	} {
		w, bad := Check(line, c)
		if !bad || !strings.HasPrefix(w, want) {
			t.Errorf("%q: %v %q, want %q", line, bad, w, want)
		}
	}
	for _, line := range []string{"SELECT count() FROM events", "SHOW TABLES", "INSERT INTO events VALUES (1)", "ALTER TABLE events ADD COLUMN x UInt8"} {
		if w, bad := Check(line, c); bad {
			t.Errorf("%q flagged: %q", line, w)
		}
	}
}
