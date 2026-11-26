// Which containers get the memory-only key folder and WAL-G: a database
// that sends its changes, never a test copy of it (archiving off).
package docker_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestArchiveMounts(t *testing.T) {
	live := proto.DesiredService{ID: "db1", Command: append([]string{"postgres"}, proto.ArchiveFlags("0a1")...)}
	m := docker.ArchiveMounts(live, "/run/stackstead/walg", "/var/lib/stackstead-agent/walg")
	if len(m) != 2 || m[0].Source != "/run/stackstead/walg/db1" || m[0].Target != proto.WALGEnvDir || !m[0].ReadOnly ||
		m[1].Source != "/var/lib/stackstead-agent/walg" || m[1].Target != proto.WALGBinDir || !m[1].ReadOnly {
		t.Fatalf("mounts %+v", m)
	}
	cp := live
	cp.ID = "copy1"
	cp.Command = proto.ArchiveOff(live.Command)
	if got := docker.ArchiveMounts(cp, "/run/stackstead/walg", "/x"); len(got) != 0 {
		t.Fatalf("a copy got %+v", got)
	}
	if !proto.Archives(live.Command) || proto.Archives(cp.Command) {
		t.Fatal("Archives is wrong")
	}
	for _, id := range []string{"", "../x", "a/b"} {
		bad := live
		bad.ID = id
		if got := docker.ArchiveMounts(bad, "/run", "/x"); len(got) != 0 {
			t.Fatalf("id %q got %+v", id, got)
		}
	}
}
