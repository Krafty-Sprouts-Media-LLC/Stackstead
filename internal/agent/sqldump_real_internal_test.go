package agent

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1428, against the real images: the dump script writes a dump that a
// fresh server loads, with the row that was written. It needs Docker and
// pulls images, so it runs only when asked:
//
//	STACKSTEAD_SQLDUMP_IMAGES=mariadb:11.4,mysql:8.4 go test ./internal/agent -run TestSQLDumpScriptRestores -v
func TestSQLDumpScriptRestores(t *testing.T) {
	images := os.Getenv("STACKSTEAD_SQLDUMP_IMAGES")
	if images == "" {
		t.Skip("set STACKSTEAD_SQLDUMP_IMAGES to run against real images")
	}
	for _, image := range strings.Split(images, ",") {
		for _, auth := range []string{"root", "user", "file"} {
			t.Run(image+"/"+auth, func(t *testing.T) { sqlDumpRoundTrip(t, image, auth) })
		}
	}
}

func dockerCLI(t *testing.T, stdin []byte, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("docker", args...)
	if stdin != nil {
		cmd.Stdin = bytes.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// sqlClient is the shell that picks the image's client program.
const sqlClient = `c=$(command -v mariadb || command -v mysql); MYSQL_PWD="$PW" "$c" -u "$U" `

func sqlDumpRoundTrip(t *testing.T, image, auth string) {
	name := fmt.Sprintf("ss-sqldump-%d", time.Now().UnixNano())
	fresh := name + "-fresh"
	env := []string{"-e", "MARIADB_DATABASE=shop", "-e", "MYSQL_DATABASE=shop"}
	user, pw := "root", "r00t-pw"
	switch auth {
	case "root":
		env = append(env, "-e", "MARIADB_ROOT_PASSWORD="+pw, "-e", "MYSQL_ROOT_PASSWORD="+pw)
	case "file":
		// The root password is in a file, as with Docker secrets (#1441).
		env = append(env, "-e", "MARIADB_ROOT_PASSWORD_FILE=/pw", "-e", "MYSQL_ROOT_PASSWORD_FILE=/pw")
	default:
		// No root password the script can read: it signs in as the image's own user.
		user, pw = "shopper", "sh0p-pw"
		env = append(env, "-e", "MARIADB_RANDOM_ROOT_PASSWORD=1", "-e", "MYSQL_RANDOM_ROOT_PASSWORD=1",
			"-e", "MARIADB_USER="+user, "-e", "MYSQL_USER="+user, "-e", "MARIADB_PASSWORD="+pw, "-e", "MYSQL_PASSWORD="+pw)
	}
	start := func(n string) {
		if out, err := dockerCLI(t, nil, append(append([]string{"create", "--name", n}, env...), image)...); err != nil {
			t.Fatalf("create %s: %v: %s", n, err, out)
		}
		if auth == "file" {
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
		for i := 0; ; i++ {
			if _, err := dockerCLI(t, nil, "exec", "-e", "PW="+pw, "-e", "U="+user, n, "sh", "-c", sqlClient+`shop -e "select 1"`); err == nil {
				return
			}
			if i > 90 {
				logs, _ := dockerCLI(t, nil, "logs", "--tail", "20", n)
				t.Fatalf("%s never took a connection: %s", n, logs)
			}
			time.Sleep(time.Second)
		}
	}
	sql := func(n, q string) string {
		out, err := dockerCLI(t, nil, "exec", "-e", "PW="+pw, "-e", "U="+user, n, "sh", "-c", sqlClient+`-N shop -e "`+q+`"`)
		if err != nil {
			t.Fatalf("%s: %q: %v: %s", n, q, err, out)
		}
		return strings.TrimSpace(out)
	}
	start(name)
	sql(name, "create table orders (id int primary key, note varchar(40)); insert into orders values (1, 'kept by the dump')")

	// The script, exactly as the helper runs it in the part's container.
	if out, err := dockerCLI(t, nil, "exec", name, "sh", "-c", sqlDumpScript, "sh", "/var/lib/mysql"); err != nil {
		t.Fatalf("the dump script failed: %v: %s", err, out)
	}
	dump, err := dockerCLI(t, nil, "exec", name, "cat", "/var/lib/mysql/"+proto.DumpFile)
	if err != nil || !strings.Contains(dump, "Dump completed") || !strings.Contains(dump, "kept by the dump") {
		t.Fatalf("the dump is not whole (%v): %d bytes", err, len(dump))
	}
	if strings.Contains(dump, pw) {
		t.Fatal("the dump holds the password in plain text")
	}
	if out, _ := dockerCLI(t, nil, "exec", name, "ls", "-a", "/var/lib/mysql"); strings.Contains(out, ".part") {
		t.Fatalf("the half-written name was left behind: %s", out)
	}
	// The server ignores the file: it still answers, and lists no extra database.
	if dbs := sql(name, "show databases"); strings.Contains(dbs, "stackstead") {
		t.Fatalf("the dump shows up as a database: %s", dbs)
	}

	// A fresh server loads it, and the row is there.
	start(fresh)
	if out, err := dockerCLI(t, []byte(dump), "exec", "-i", "-e", "PW="+pw, "-e", "U="+user, fresh, "sh", "-c", sqlClient+"shop"); err != nil {
		t.Fatalf("the fresh server did not load the dump: %v: %s", err, out)
	}
	if got := sql(fresh, "select note from orders where id = 1"); got != "kept by the dump" {
		t.Fatalf("after loading the dump: %q", got)
	}
}
