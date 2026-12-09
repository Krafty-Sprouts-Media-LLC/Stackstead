package agent

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1559, against the real images: the PostgreSQL dump script writes a dump
// that a fresh server loads, with the row that was written. It needs
// Docker and pulls images, so it runs only when asked:
//
//	STACKSTEAD_PGDUMP_IMAGES=postgres:16,postgres:18,bitnami/postgresql:17 go test ./internal/agent -run TestPGDumpScriptRestores -v
func TestPGDumpScriptRestores(t *testing.T) {
	images := os.Getenv("STACKSTEAD_PGDUMP_IMAGES")
	if images == "" {
		t.Skip("set STACKSTEAD_PGDUMP_IMAGES to run against real images")
	}
	for _, image := range strings.Split(images, ",") {
		modes := []string{"super", "file", "scram"}
		if strings.Contains(image, "bitnami") {
			modes = []string{"super", "user"}
		}
		for _, mode := range modes {
			t.Run(image+"/"+mode, func(t *testing.T) { pgDumpRoundTrip(t, image, mode) })
		}
	}
}

func pgDumpRoundTrip(t *testing.T, image, mode string) {
	name := fmt.Sprintf("ss-pgdump-%d", time.Now().UnixNano())
	fresh := name + "-fresh"
	bitnami := strings.Contains(image, "bitnami")
	user, pw, db := "shopper", "sh0p-pw", "shop"
	data := "/var/lib/postgresql/data"
	var env []string
	switch {
	case bitnami && mode == "user":
		// Not a superuser: only its own database is dumped.
		env = []string{"-e", "POSTGRESQL_USERNAME=" + user, "-e", "POSTGRESQL_PASSWORD=" + pw, "-e", "POSTGRESQL_DATABASE=" + db}
		data = "/bitnami/postgresql"
	case bitnami:
		user = "postgres"
		env = []string{"-e", "POSTGRESQL_POSTGRES_PASSWORD=" + pw, "-e", "POSTGRESQL_PASSWORD=" + pw, "-e", "POSTGRESQL_DATABASE=" + db}
		data = "/bitnami/postgresql"
	case mode == "file":
		// Every sign-in needs the password, so the one read from the file is used.
		env = []string{"-e", "POSTGRES_USER=" + user, "-e", "POSTGRES_PASSWORD_FILE=/pw", "-e", "POSTGRES_DB=" + db, "-e", "POSTGRES_INITDB_ARGS=--auth=scram-sha-256"}
	case mode == "scram":
		// The usual setup, POSTGRES_USER unset, with a password needed even
		// on the socket and 127.0.0.1 (#1559 review: the password was dropped).
		user = "postgres"
		env = []string{"-e", "POSTGRES_PASSWORD=" + pw, "-e", "POSTGRES_DB=" + db, "-e", "POSTGRES_INITDB_ARGS=--auth=scram-sha-256"}
	default:
		env = []string{"-e", "POSTGRES_USER=" + user, "-e", "POSTGRES_PASSWORD=" + pw, "-e", "POSTGRES_DB=" + db}
	}
	if !bitnami && strings.Contains(image, ":18") {
		data = "/var/lib/postgresql"
	}
	start := func(n string) {
		if out, err := dockerCLI(t, nil, append(append([]string{"create", "--name", n}, env...), image)...); err != nil {
			t.Fatalf("create %s: %v: %s", n, err, out)
		}
		if mode == "file" {
			pwFile := filepath.Join(t.TempDir(), "pw")
			if err := os.WriteFile(pwFile, []byte(pw), 0o644); err != nil {
				t.Fatal(err)
			}
			if out, err := dockerCLI(t, nil, "cp", pwFile, n+":/pw"); err != nil {
				t.Fatalf("copy the password file: %v: %s", err, out)
			}
		}
		if out, err := dockerCLI(t, nil, "start", n); err != nil {
			t.Fatalf("start %s: %v: %s", n, err, out)
		}
		t.Cleanup(func() { _, _ = dockerCLI(t, nil, "rm", "-f", "-v", n) })
		// Ready when it answers three times running, 2 s apart: the images
		// run a server for their first setup and restart it after.
		for i, ok := 0, 0; ; i++ {
			if _, err := dockerCLI(t, nil, "exec", "-e", "PGPASSWORD="+pw, n, "psql", "-h", "127.0.0.1", "-U", user, "-d", db, "-c", "select 1"); err == nil {
				if ok++; ok == 3 {
					return
				}
				time.Sleep(2 * time.Second)
				continue
			}
			ok = 0
			if i > 90 {
				logs, _ := dockerCLI(t, nil, "logs", "--tail", "20", n)
				t.Fatalf("%s never took a connection: %s", n, logs)
			}
			time.Sleep(time.Second)
		}
	}
	sql := func(n, q string) string {
		out, err := dockerCLI(t, nil, "exec", "-e", "PGPASSWORD="+pw, n, "psql", "-h", "127.0.0.1", "-U", user, "-d", db, "-X", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-c", q)
		if err != nil {
			t.Fatalf("%s: %q: %v: %s", n, q, err, out)
		}
		return strings.TrimSpace(out)
	}
	start(name)
	sql(name, "create table orders (id int primary key, note text); insert into orders values (1, 'kept by the dump')")

	// A dump that dies halfway (here a pg_dumpall that writes a line and
	// fails, as a full disk would) fails, and leaves no half-written file.
	if mode == "super" {
		fake := `mkdir -p /tmp/fake && printf '#!/bin/sh\necho partial\nexit 1\n' > /tmp/fake/pg_dumpall && chmod +x /tmp/fake/pg_dumpall`
		if out, err := dockerCLI(t, nil, "exec", "-u", "0", name, "sh", "-c", fake); err != nil {
			t.Fatalf("fake pg_dumpall: %v: %s", err, out)
		}
		path, _ := dockerCLI(t, nil, "exec", name, "sh", "-c", `printf %s "$PATH"`)
		if out, err := dockerCLI(t, nil, "exec", "-e", "PATH=/tmp/fake:"+path, name, "sh", "-c", pgDumpScript, "sh", data); err == nil {
			t.Fatalf("a dump that died passed: %s", out)
		}
		if out, _ := dockerCLI(t, nil, "exec", name, "ls", "-a", data); strings.Contains(out, ".part") {
			t.Fatalf("a failed dump left its half-written file: %s", out)
		}
	}

	// The script, exactly as the helper runs it in the part's container.
	out, err := dockerCLI(t, nil, "exec", name, "sh", "-c", pgDumpScript, "sh", data)
	if err != nil {
		t.Fatalf("the dump script failed: %v: %s", err, out)
	}
	// #1561 item 3: a user that is no superuser dumps only its own database,
	// and says so, so the backup is not recorded as a whole dump.
	if one := strings.Contains(out, "dumped-one"); one != (bitnami && mode == "user") {
		t.Fatalf("%s/%s: says it dumped one database = %v: %s", image, mode, one, out)
	}
	dump, err := dockerCLI(t, nil, "exec", name, "cat", data+"/"+proto.DumpFile)
	if err != nil || !strings.Contains(dump, "dump complete") || !strings.Contains(dump, "kept by the dump") {
		t.Fatalf("the dump is not whole (%v): %d bytes", err, len(dump))
	}
	if strings.Contains(dump, pw) {
		t.Fatal("the dump holds the password in plain text")
	}
	if out, _ := dockerCLI(t, nil, "exec", name, "ls", "-a", data); strings.Contains(out, ".part") {
		t.Fatalf("the half-written name was left behind: %s", out)
	}
	// The server goes on with the file in its data folder, and restarts.
	if out, err := dockerCLI(t, nil, "restart", name); err != nil {
		t.Fatalf("restart: %v: %s", err, out)
	}
	for i := 0; ; i++ {
		out, err := dockerCLI(t, nil, "exec", "-e", "PGPASSWORD="+pw, name, "psql", "-h", "127.0.0.1", "-U", user, "-d", db, "-X", "-A", "-t", "-c", "select count(*) from orders")
		if err == nil && strings.TrimSpace(out) == "1" {
			break
		}
		if i > 60 {
			t.Fatal("the server did not come back with the dump in its data folder")
		}
		time.Sleep(time.Second)
	}

	// A fresh server loads it, and the row is there. A whole-cluster dump
	// re-creates roles and databases that already exist on the fresh one;
	// those lines fail harmlessly, so it is loaded without ON_ERROR_STOP.
	start(fresh)
	target := db
	if !bitnami || mode != "user" {
		sql(fresh, "drop table if exists orders")
		if !bitnami {
			target = "postgres"
		}
	}
	if out, err := dockerCLI(t, []byte(dump), "exec", "-i", "-e", "PGPASSWORD="+pw, fresh, "psql", "-h", "127.0.0.1", "-U", user, "-d", target, "-q"); err != nil {
		t.Fatalf("the fresh server did not load the dump: %v: %s", err, out)
	}
	if got := sql(fresh, "select note from orders where id = 1"); got != "kept by the dump" {
		t.Fatalf("after loading the dump: %q", got)
	}
}
