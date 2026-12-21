package agent

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// #2061, against the real image: the ClickHouse backup script writes a
// backup a fresh server restores, with every row. It needs Docker and pulls
// the image, so it runs only when asked:
//
//	STACKSTEAD_CHDUMP_IMAGE=clickhouse/clickhouse-server:26.8 go test ./internal/agent -run TestCHDumpScriptRestores -v
func TestCHDumpScriptRestores(t *testing.T) {
	image := os.Getenv("STACKSTEAD_CHDUMP_IMAGE")
	if image == "" {
		t.Skip("set STACKSTEAD_CHDUMP_IMAGE to run against the real image")
	}
	name := fmt.Sprintf("ss-chdump-%d", time.Now().UnixNano())
	fresh := name + "-fresh"
	env := []string{"-e", "CLICKHOUSE_USER=countly", "-e", "CLICKHOUSE_PASSWORD=c0unt-pw", "-e", "CLICKHOUSE_DB=countly"}
	start := func(n string) {
		if out, err := dockerCLI(t, nil, append(append([]string{"run", "-d", "-m", "1g", "--name", n}, env...), image)...); err != nil {
			t.Fatalf("run %s: %v: %s", n, err, out)
		}
		t.Cleanup(func() { _, _ = dockerCLI(t, nil, "rm", "-f", "-v", n) })
		// Ready when it answers three times running, 2 s apart: the image
		// runs a server for its first setup and restarts it after.
		for i, ok := 0, 0; ; i++ {
			if _, err := dockerCLI(t, nil, "exec", "-e", "CLICKHOUSE_USER=countly", "-e", "CLICKHOUSE_PASSWORD=c0unt-pw", n, "clickhouse-client", "-q", "select 1"); err == nil {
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
	q := func(n, query string) string {
		out, err := dockerCLI(t, nil, "exec", "-e", "CLICKHOUSE_USER=countly", "-e", "CLICKHOUSE_PASSWORD=c0unt-pw", n, "clickhouse-client", "-q", query)
		if err != nil {
			t.Fatalf("%s: %q: %v: %s", n, query, err, out)
		}
		return strings.TrimSpace(out)
	}
	start(name)
	q(name, "create table countly.visits (d Date, n UInt32) engine = MergeTree order by d")
	q(name, "insert into countly.visits select today() - number % 30, number from numbers(100000)")

	// The script, as the helper runs it: sh -c script sh <data folder>.
	if out, err := dockerCLI(t, nil, append(append([]string{"exec"}, env...), name, "sh", "-c", chDumpScript, "sh", "/var/lib/clickhouse")...); err != nil {
		t.Fatalf("the backup failed: %v: %s", err, out)
	}
	// A wrong password fails, and keeps the whole backup it made before.
	if out, err := dockerCLI(t, nil, "exec", "-e", "CLICKHOUSE_USER=countly", "-e", "CLICKHOUSE_PASSWORD=wrong", name, "sh", "-c", chDumpScript, "sh", "/var/lib/clickhouse"); err == nil {
		t.Fatalf("a backup with a wrong password passed: %s", out)
	}
	if out, err := dockerCLI(t, nil, "exec", name, "ls", "-a", "/var/lib/clickhouse/backups"); err != nil || !strings.Contains(out, "stackstead-dump.zip") || strings.Contains(out, ".stackstead-dump.part.zip") {
		t.Fatalf("backups folder: %v: %s", err, out)
	}

	// A fresh server restores it, with every row.
	start(fresh)
	zip := t.TempDir() + "/stackstead-dump.zip"
	if out, err := dockerCLI(t, nil, "cp", name+":/var/lib/clickhouse/backups/stackstead-dump.zip", zip); err != nil {
		t.Fatalf("copy out: %v: %s", err, out)
	}
	if out, err := dockerCLI(t, nil, "exec", "-u", "0", fresh, "mkdir", "-p", "/var/lib/clickhouse/backups"); err != nil {
		t.Fatalf("mkdir: %v: %s", err, out)
	}
	if out, err := dockerCLI(t, nil, "cp", zip, fresh+":/var/lib/clickhouse/backups/stackstead-dump.zip"); err != nil {
		t.Fatalf("copy in: %v: %s", err, out)
	}
	if out, err := dockerCLI(t, nil, "exec", "-u", "0", fresh, "chown", "-R", "clickhouse:clickhouse", "/var/lib/clickhouse/backups"); err != nil {
		t.Fatalf("chown: %v: %s", err, out)
	}
	q(fresh, "RESTORE ALL FROM File('stackstead-dump.zip')")
	if got := q(fresh, "select count() from countly.visits"); got != "100000" {
		t.Fatalf("restored %s rows, want 100000", got)
	}
}
