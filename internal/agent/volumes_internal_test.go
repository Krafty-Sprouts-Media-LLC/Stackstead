package agent

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type volFake struct {
	Driver
	facts   docker.VolumeFacts
	swarm   string
	manager bool
	svcVols map[string]bool
	removed []string
}

func (f *volFake) VolumeFacts(context.Context) (docker.VolumeFacts, error) { return f.facts, nil }
func (f *volFake) SwarmState(context.Context) (string, bool, error) {
	return f.swarm, f.manager, nil
}
func (f *volFake) ServiceVolumes(context.Context) (map[string]bool, map[string]bool, error) {
	return f.svcVols, map[string]bool{}, nil
}
func (f *volFake) ImageVolumes(context.Context, string) ([]string, bool, error) {
	return nil, false, nil
}
func (f *volFake) VolumeMountpoint(context.Context, string) (string, map[string]string, error) {
	return "", nil, nil
}
func (f *volFake) RemoveUnusedVolume(_ context.Context, name string) error {
	f.removed = append(f.removed, name)
	return nil
}

func anon(c string) string { return strings.Repeat(c, 64) }

// volDir makes a volume folder holding n bytes.
func volDir(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "PG_VERSION"), make([]byte, n), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestVolumeRemoveUnusedChecksEachAgain(t *testing.T) {
	f := &volFake{swarm: "inactive", facts: docker.VolumeFacts{Volumes: []docker.VolumeFact{
		{Name: anon("a"), Mountpoint: volDir(t, 100)},
		{Name: anon("b"), Mountpoint: volDir(t, 100), MountedBy: []string{"web-1"}},
		{Name: anon("c"), Mountpoint: volDir(t, 100), Labels: map[string]string{docker.LabelManaged: "true"}},
		{Name: anon("d"), Mountpoint: volDir(t, 500)},
		{Name: resticCache, Mountpoint: volDir(t, 1)},
		{Name: anon("e"), Mountpoint: volDir(t, 1)},
	}}}
	r := &Reconciler{Driver: f}
	r.desired = proto.Desired{Services: []proto.DesiredService{{ID: "s", Volumes: []proto.Mount{{Volume: anon("e"), Path: "/data"}}}}}
	got := r.VolumeRemoveUnused(context.Background(), []proto.VolumeSeen{
		{Name: anon("a"), Size: 100}, {Name: anon("b"), Size: 100}, {Name: anon("c"), Size: 100},
		{Name: anon("d"), Size: 100}, {Name: resticCache, Size: 10}, {Name: anon("e"), Size: 10}, {Name: anon("f"), Size: 10},
	})
	want := []string{"", "a container mounts it: web-1", "it is Stackstead's", "it grew since the list was made",
		"Stackstead uses it", "a part, backup, restore or move names it", "it is already gone"}
	for i, g := range got {
		if g.Why != want[i] || g.Removed != (want[i] == "") {
			t.Errorf("%d: %+v, want why %q", i, g, want[i])
		}
	}
	if len(f.removed) != 1 || f.removed[0] != anon("a") {
		t.Fatalf("removed %v", f.removed)
	}
}

// #2225: one a deleted app left goes when the control server says so, but
// never Stackstead's own, one the server is still asked to have, or one in use.
func TestVolumeRemoveLeftByAnApp(t *testing.T) {
	app := map[string]string{docker.LabelManaged: "true", "stackstead.environment": "e"}
	f := &volFake{swarm: "inactive", facts: docker.VolumeFacts{Volumes: []docker.VolumeFact{
		{Name: "gone", Mountpoint: volDir(t, 100), Labels: app},
		{Name: "used", Mountpoint: volDir(t, 100), Labels: app, MountedBy: []string{"web-1"}},
		{Name: "asked", Mountpoint: volDir(t, 100), Labels: app},
		{Name: "own", Mountpoint: volDir(t, 100), Labels: map[string]string{docker.LabelManaged: "true"}},
	}}}
	r := &Reconciler{Driver: f}
	r.desired = proto.Desired{Volumes: []proto.Volume{{Name: "asked"}}}
	var seen []proto.VolumeSeen
	for _, n := range []string{"gone", "used", "asked", "own"} {
		seen = append(seen, proto.VolumeSeen{Name: n, Size: 100, Left: true})
	}
	got := r.VolumeRemoveUnused(context.Background(), seen)
	want := []string{"", "a container mounts it: web-1", "a part, backup, restore or move names it", "it is Stackstead's"}
	for i, g := range got {
		if g.Why != want[i] || g.Removed != (want[i] == "") {
			t.Errorf("%s: %+v, want why %q", g.Name, g, want[i])
		}
	}
	if len(f.removed) != 1 || f.removed[0] != "gone" {
		t.Fatalf("removed %v", f.removed)
	}
}

func TestVolumeRemoveUnusedHoldsBackInASwarm(t *testing.T) {
	for _, c := range []struct {
		state   string
		manager bool
		removes bool
	}{
		{"active", true, true},
		{"active", false, false}, // a worker cannot read the services
		{"locked", true, false},
		{"pending", false, false},
		{"error", true, false},
	} {
		f := &volFake{swarm: c.state, manager: c.manager, svcVols: map[string]bool{},
			facts: docker.VolumeFacts{Volumes: []docker.VolumeFact{{Name: anon("a"), Mountpoint: volDir(t, 1)}}}}
		got := (&Reconciler{Driver: f}).VolumeRemoveUnused(context.Background(), []proto.VolumeSeen{{Name: anon("a"), Size: 1}})
		if got[0].Removed != c.removes {
			t.Errorf("%s manager=%v: %+v", c.state, c.manager, got[0])
		}
	}
	f := &volFake{swarm: "active", manager: true, svcVols: map[string]bool{anon("a"): true},
		facts: docker.VolumeFacts{Volumes: []docker.VolumeFact{{Name: anon("a"), Mountpoint: volDir(t, 1)}}}}
	if got := (&Reconciler{Driver: f}).VolumeRemoveUnused(context.Background(), []proto.VolumeSeen{{Name: anon("a"), Size: 1}}); got[0].Why != "a Swarm service names it" {
		t.Fatalf("a service's volume: %+v", got[0])
	}
}

func TestGuessFromMarkers(t *testing.T) {
	for files, want := range map[string]string{"": "Empty", "PG_VERSION": "PostgreSQL data", "ibdata1": "MySQL or MariaDB data",
		"appendonly.aof": "Redis or Valkey data", "WiredTiger": "MongoDB data", "index.html": "Files"} {
		dir := t.TempDir()
		if files != "" {
			_ = os.WriteFile(filepath.Join(dir, files), nil, 0o600)
		}
		entries, _ := os.ReadDir(dir)
		if got := guess(entries); got != want {
			t.Errorf("%q: %s, want %s", files, got, want)
		}
	}
}

func TestReplacedCopyDropsOnlyItsDroppedFolders(t *testing.T) {
	s := proto.DesiredService{ID: "s", DropFolders: []string{"/tmp/cache"}, Volumes: []proto.Mount{{Volume: anon("k"), Path: "/data"}}, KeepVolumes: []string{anon("w")}}
	r := &Reconciler{}
	for _, c := range []struct {
		vols []proto.AnonMount
		want bool
	}{
		{nil, false},
		{[]proto.AnonMount{{Folder: "/tmp/cache", Volume: anon("a")}}, true},
		{[]proto.AnonMount{{Folder: "/tmp/cache", Volume: anon("a")}, {Folder: "/data", Volume: anon("b")}}, false},
		{[]proto.AnonMount{{Folder: "/tmp/cache", Volume: anon("k")}}, false}, // adopted
		{[]proto.AnonMount{{Folder: "/tmp/cache", Volume: anon("w")}}, false}, // adopted before Don't keep
	} {
		if got := r.dropsVolumes(s, proto.ContainerState{AnonVolumes: c.vols}); got != c.want {
			t.Errorf("%v: %v", c.vols, got)
		}
	}
}
