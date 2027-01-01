// Tests for copying a Dokploy service's data to this server: Postgres one
// database at a time from pg_dump into pg_restore, Redis after a fresh save,
// files with rsync (or tar when the Dokploy host has no rsync), images with
// docker save into docker load, progress as job log lines, and no command
// built from an unsafe name.
package agent_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// importDocker is the fake local Docker of the target server.
type importDocker struct {
	*dbDocker
	mu2     sync.Mutex
	shots   []docker.OneShot
	shotIn  [][]byte
	shotOut string
	loaded  []byte
	// execFail makes a program end at once with these words, reading nothing.
	execFail map[string]string
}

func (d *importDocker) ExecIn(ctx context.Context, name string, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
	if why, ok := d.execFail[cmd[0]]; ok {
		return why, errors.New("exit status 1")
	}
	return d.dbDocker.ExecIn(ctx, name, cmd, stdin, stdout)
}

func (d *importDocker) RunOnce(_ context.Context, o docker.OneShot, stdin io.Reader, stdout io.Writer) (string, error) {
	var in []byte
	if stdin != nil {
		in, _ = io.ReadAll(stdin)
	}
	d.mu2.Lock()
	d.shots = append(d.shots, o)
	d.shotIn = append(d.shotIn, in)
	d.mu2.Unlock()
	_, _ = io.WriteString(stdout, d.shotOut)
	return "", nil
}

func (d *importDocker) HasImage(context.Context, string) bool                   { return true }
func (d *importDocker) Pull(context.Context, string, *proto.RegistryAuth) error { return nil }
func (d *importDocker) LoadImage(_ context.Context, archive io.Reader) error {
	d.loaded, _ = io.ReadAll(archive)
	return nil
}

func newImportWorld(t *testing.T, answer func(string) (string, int)) (*agent.Reconciler, *importDocker, *sshWorld) {
	t.Helper()
	h := newHelperWorld(t)
	d := &importDocker{dbDocker: h.d}
	r, err := agent.NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return r, d, newSSHWorld(t, answer)
}

func copyJob(r *agent.Reconciler, w *sshWorld, items ...proto.ImportItem) (proto.JobResult, []string) {
	var lines []string
	var mu sync.Mutex
	res := r.RunJobWith(context.Background(), proto.Job{ID: "j1", Kind: proto.JobImportCopy, Timeout: time.Minute,
		Import: &proto.ImportJob{Address: w.addr, MoveID: moveID, PrivateKey: w.private, Fingerprint: w.fingerprint, Items: items}},
		func(l proto.JobLog) error { mu.Lock(); lines = append(lines, l.Lines...); mu.Unlock(); return nil })
	return res, lines
}

func TestPostgresCopyStreamsEachDatabase(t *testing.T) {
	r, d, w := newImportWorld(t, func(cmd string) (string, int) {
		switch {
		case strings.Contains(cmd, "pg_dumpall"):
			return "CREATE ROLE shop;\nALTER ROLE shop WITH SUPERUSER PASSWORD 'x';\nCREATE ROLE reader;\n", 0
		case strings.Contains(cmd, "datname"):
			return "shop\nanalytics\n", 0
		case strings.Contains(cmd, "pg_dump") && strings.Contains(cmd, "'analytics'"):
			return "DUMP-analytics", 0
		case strings.Contains(cmd, "pg_dump") && strings.Contains(cmd, "'shop'"):
			return "DUMP-shop", 0
		}
		return "", 1
	})
	d.execOut = func(cmd []string) (string, bool) { return "", cmd[0] == "psql" }
	res, _ := copyJob(r, w, proto.ImportItem{ID: "pg", Kind: "postgres", Container: "db-z9.1.abc", User: "shop", DBName: "shop", Into: "db1"})
	if !res.OK {
		t.Fatalf("copy failed: %s", res.Message)
	}
	restored := map[string]string{}
	var globals, created string
	for i, c := range d.execs {
		line := strings.Join(c, " ")
		switch {
		case c[0] == "pg_restore":
			if !strings.Contains(line, "--clean --if-exists --exit-on-error -U shop") || strings.Contains(line, "--no-owner") {
				t.Fatalf("restore = %q", line)
			}
			restored[c[len(c)-1]] = string(d.stdins[i])
		case strings.Contains(line, "-f -"):
			globals = string(d.stdins[i])
		case strings.Contains(line, "create database"):
			created += line
		}
	}
	if restored["shop"] != "DUMP-shop" || restored["analytics"] != "DUMP-analytics" {
		t.Fatalf("restored = %v", restored)
	}
	if strings.Contains(globals, "CREATE ROLE shop;") || !strings.Contains(globals, "CREATE ROLE reader;") {
		t.Fatalf("globals applied = %q", globals)
	}
	if !strings.Contains(created, `"analytics"`) || strings.Contains(created, `"shop"`) {
		t.Fatalf("databases created: %q", created)
	}
}

// #2278: a pg_restore that ends early says why, at once, however much of the
// dump is left: the copy waited for its time limit, and named a closed pipe.
func TestPostgresCopySaysWhyTheRestoreStopped(t *testing.T) {
	for _, size := range []int{1000, 10 << 20} {
		r, d, w := newImportWorld(t, func(cmd string) (string, int) {
			switch {
			case strings.Contains(cmd, "pg_dumpall"):
				return "CREATE ROLE shop;\n", 0
			case strings.Contains(cmd, "datname"):
				return "shop\n", 0
			case strings.Contains(cmd, "pg_dump"):
				return strings.Repeat("x", size), 0
			}
			return "", 1
		})
		d.execOut = func(cmd []string) (string, bool) { return "", cmd[0] == "psql" }
		d.execFail = map[string]string{"pg_restore": "could not extend file: No space left on device"}
		began := time.Now()
		res, _ := copyJob(r, w, proto.ImportItem{ID: "pg", Kind: "postgres", Container: "db-z9.1.abc", User: "shop", DBName: "shop", Into: "db1"})
		if res.OK || !strings.Contains(res.Message, "loading the database shop: could not extend file") {
			t.Fatalf("%d bytes: %v %s", size, res.OK, res.Message)
		}
		if took := time.Since(began); took > 20*time.Second {
			t.Fatalf("%d bytes: took %s", size, took)
		}
	}
}

func TestRedisCopyWaitsForSave(t *testing.T) {
	var mu sync.Mutex
	saves := 0
	r, d, w := newImportWorld(t, func(cmd string) (string, int) {
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.Contains(cmd, "BGSAVE"):
			saves++
			return "Background saving started\n", 0
		case strings.Contains(cmd, "LASTSAVE"):
			if saves == 0 {
				return "100\n", 0
			}
			saves++
			if saves < 3 {
				return "100\n", 0
			}
			return "101\n", 0
		case strings.Contains(cmd, "command -v rsync"):
			return "/usr/bin/rsync\n", 0
		}
		return "", 0
	})
	res, _ := copyJob(r, w, proto.ImportItem{ID: "rd", Kind: "redis", Container: "cache-q1.1.x", Name: "cache-q1-data", Password: "redis-SECRET-pw", Into: "ss-vol-abc-db-cache"})
	if !res.OK {
		t.Fatalf("copy failed: %s", res.Message)
	}
	cmds := strings.Join(w.commands(), "\n")
	if !strings.Contains(cmds, "BGSAVE") || strings.Count(cmds, "LASTSAVE") < 3 || strings.Contains(cmds, "redis-SECRET-pw") {
		t.Fatalf("commands = %s", cmds)
	}
	if len(d.shots) != 1 || !strings.Contains(strings.Join(d.shots[0].Cmd, " "), "/var/lib/docker/volumes/cache-q1-data/_data/") {
		t.Fatalf("the save was not copied: %+v", d.shots)
	}
}

func TestFilesUseRsyncWithDelete(t *testing.T) {
	r, d, w := newImportWorld(t, func(cmd string) (string, int) {
		if strings.Contains(cmd, "command -v rsync") {
			return "/usr/bin/rsync\n", 0
		}
		return "", 1
	})
	d.shotOut = "Number of files: 12\nTotal file size: 4,096 bytes\n"
	res, _ := copyJob(r, w, proto.ImportItem{ID: "v", Kind: "volume", Name: "web-uploads", Into: "ss-vol-abc-uploads"})
	if !res.OK || len(d.shots) != 1 {
		t.Fatalf("result = %+v shots %d", res, len(d.shots))
	}
	o := d.shots[0]
	cmd := strings.Join(o.Cmd, " ")
	for _, want := range []string{"rsync", "-a", "--delete", "--numeric-ids", "--info=progress2", "--rsync-path=rsync", "/var/lib/docker/volumes/web-uploads/_data/", "/data/"} {
		if !strings.Contains(cmd, want) {
			t.Fatalf("rsync %q lacks %q", cmd, want)
		}
	}
	if o.Image != agent.RsyncImage || !strings.Contains(agent.RsyncImage, "@sha256:") || len(o.Mounts) != 1 || o.Mounts[0].Volume != "ss-vol-abc-uploads" || o.Mounts[0].Target != "/data" {
		t.Fatalf("one-shot = %+v", o)
	}
	if strings.Contains(cmd+strings.Join(o.Env, " "), "PRIVATE KEY") || len(o.Files) != 2 {
		t.Fatalf("the key is not passed as a file: %q files %d", cmd, len(o.Files))
	}
	if res.Import == nil || len(res.Import.Copied) != 1 || res.Import.Copied[0].Bytes != 4096 || res.Import.Copied[0].Files != 12 {
		t.Fatalf("copied = %+v", res.Import)
	}
}

func TestFilesFallBackToTar(t *testing.T) {
	r, d, w := newImportWorld(t, func(cmd string) (string, int) {
		switch {
		case strings.Contains(cmd, "command -v rsync"):
			return "", 1
		case strings.HasPrefix(cmd, "tar -C '/srv/shared' -cf - ."):
			return "TARDATA", 0
		}
		return "", 1
	})
	res, _ := copyJob(r, w, proto.ImportItem{ID: "b", Kind: "bind", Name: "/srv/shared", Into: "ss-vol-abc-web-1"})
	if !res.OK || len(d.shots) != 1 || string(d.shotIn[0]) != "TARDATA" {
		t.Fatalf("result = %+v shots %d", res, len(d.shots))
	}
	if cmd := strings.Join(d.shots[0].Cmd, " "); !strings.Contains(cmd, "find /data -mindepth 1 -delete") || !strings.Contains(cmd, "tar -xpf -") {
		t.Fatalf("unpack = %q", cmd)
	}
}

func TestImageSaveLoad(t *testing.T) {
	r, d, w := newImportWorld(t, func(cmd string) (string, int) {
		if cmd == "docker save 'shop-web-x1:latest'" {
			return "IMAGE-ARCHIVE", 0
		}
		return "", 1
	})
	res, _ := copyJob(r, w, proto.ImportItem{ID: "i", Kind: "image", Name: "shop-web-x1:latest"})
	if !res.OK || string(d.loaded) != "IMAGE-ARCHIVE" || res.Import.Copied[0].Bytes != int64(len("IMAGE-ARCHIVE")) {
		t.Fatalf("result = %+v loaded %q", res, d.loaded)
	}
}

func TestCopyProgressLines(t *testing.T) {
	r, d, w := newImportWorld(t, func(cmd string) (string, int) { return "/usr/bin/rsync\n", 0 })
	d.shotOut = "      1,024  25%    1.00MB/s    0:00:03\r      4,096 100%    2.00MB/s    0:00:00 (xfr#3, to-chk=0/3)\n"
	_, lines := copyJob(r, w, proto.ImportItem{ID: "v", Kind: "volume", Name: "web-uploads", Into: "ss-vol-abc-uploads"})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "25%") || !strings.Contains(joined, "100%") {
		t.Fatalf("progress lines = %q", lines)
	}
}

func TestCopyRefusesUnsafeNames(t *testing.T) {
	r, d, w := newImportWorld(t, func(string) (string, int) { return "/usr/bin/rsync\n", 0 })
	for _, it := range []proto.ImportItem{
		{ID: "v", Kind: "volume", Name: "x; rm -rf /", Into: "ss-vol-abc-x"},
		{ID: "b", Kind: "bind", Name: "/srv/../etc", Into: "ss-vol-abc-x"},
		{ID: "i", Kind: "image", Name: "a$(id)"},
		{ID: "p", Kind: "postgres", Container: "db`id`", User: "shop", DBName: "shop", Into: "db1"},
	} {
		if res, _ := copyJob(r, w, it); res.OK {
			t.Errorf("copied %+v", it)
		}
	}
	for _, c := range w.commands() {
		if strings.Contains(c, "rm -rf") || strings.Contains(c, "$(id)") || strings.Contains(c, "`id`") || strings.Contains(c, "/etc") {
			t.Fatalf("ran %q", c)
		}
	}
	if len(d.shots) != 0 {
		t.Fatalf("ran %d one-shot containers", len(d.shots))
	}
}
