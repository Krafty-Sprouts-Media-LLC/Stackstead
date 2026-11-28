// Which containers get a spool folder: a database that sends its changes,
// never a test copy of it (archiving off). The spool is the only thing of
// the helper's a database gets: no key, no storage secret, no WAL-G.
package docker_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestArchiveMounts(t *testing.T) {
	live := proto.DesiredService{ID: "db1", Command: append([]string{"postgres"}, proto.ArchiveFlags("0a1")...)}
	m := docker.ArchiveMounts(live, "/var/lib/stackstead/walspool")
	if len(m) != 1 || m[0].Source != "/var/lib/stackstead/walspool/db1" || m[0].Target != proto.WALSpoolDir || m[0].ReadOnly {
		t.Fatalf("mounts %+v", m)
	}
	cp := live
	cp.ID = "copy1"
	cp.Command = proto.ArchiveOff(live.Command)
	if got := docker.ArchiveMounts(cp, "/var/lib/stackstead/walspool"); len(got) != 0 {
		t.Fatalf("a copy got %+v", got)
	}
	if !proto.Archives(live.Command) || proto.Archives(cp.Command) {
		t.Fatal("Archives is wrong")
	}
	for _, id := range []string{"", "../x", "a/b"} {
		bad := live
		bad.ID = id
		if got := docker.ArchiveMounts(bad, "/spool"); len(got) != 0 {
			t.Fatalf("id %q got %+v", id, got)
		}
	}
}

func TestSpoolDirIsPrivate(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "root", "db1")
	if err := docker.MakeSpoolDir(dir); err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{dir, filepath.Dir(dir)} {
		if fi, err := os.Stat(d); err != nil || fi.Mode().Perm() != 0o700 {
			t.Fatalf("%s: %v %v", d, fi, err)
		}
	}
}

// A new database's first start finds the timeline's folder, not only its
// own: archive_command writes there, and a missing folder made PostgreSQL
// keep every WAL file (#903).
func TestMakeSpoolFoldersMakesTheTimelineFolder(t *testing.T) {
	src := filepath.Join(t.TempDir(), "root", "db1")
	s := proto.DesiredService{ID: "db1", Command: append([]string{"postgres"}, proto.ArchiveFlags("0a1-b2")...)}
	if err := docker.MakeSpoolFolders(s, src); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(src, "0a1-b2"))
	if err != nil || !fi.IsDir() || fi.Mode().Perm() != 0o700 {
		t.Fatalf("timeline folder: %v %v", fi, err)
	}
	if got := proto.ArchiveTimeline(s.Command); got != "0a1-b2" {
		t.Fatalf("timeline %q", got)
	}
	if got := proto.ArchiveTimeline(proto.ArchiveOff(s.Command)); got != "" {
		t.Fatalf("a copy has timeline %q", got)
	}
}
