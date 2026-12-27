package deploys

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func anonName(c string) string { return strings.Repeat(c, 64) }

var t0 = time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)

func TestPlanFoldersCases(t *testing.T) {
	folder := "/var/lib/postgresql/data"
	base := folderFacts{part: "postgres", seen: map[string][]string{}, others: map[string]bool{}, own: map[string]bool{}, since: t0}
	unmounted := []proto.VolumeInfo{{Name: anonName("a"), CreatedAt: t0.Add(time.Hour), Size: 2 << 30, Guess: "PostgreSQL data", Changed: t0.Add(48 * time.Hour)},
		{Name: anonName("b"), CreatedAt: t0.Add(2 * time.Hour), Guess: "Empty"}}

	// Case 1: a copy mounts an anonymous volume there: adopted.
	f := base
	f.found = proto.ImageFolders{Folders: []string{folder}, Copies: []proto.AnonMount{{Folder: folder, Volume: anonName("c")}}}
	p := planFolders(services.Settings{Replicas: 1}, f)
	if !p.changed || p.ask != "" || len(p.st.Volumes) != 1 || !p.st.Volumes[0].Adopted || p.st.Volumes[0].Name != anonName("c") || p.st.KeptImageFolders()[0] != folder {
		t.Fatalf("case 1: %+v", p)
	}
	// Case 2: recorded as its own and still there: adopted.
	f = base
	f.found = proto.ImageFolders{Folders: []string{folder}, Unmounted: unmounted}
	f.seen = map[string][]string{folder: {anonName("z"), anonName("a")}}
	if p := planFolders(services.Settings{Replicas: 1}, f); len(p.st.Volumes) != 1 || p.st.Volumes[0].Name != anonName("a") || p.ask != "" {
		t.Fatalf("case 2: %+v", p)
	}
	// Case 3: ran here before, nothing recorded: the deploy asks, the
	// fitting guess first, another part's held volume left out.
	f = base
	f.ranHere = true
	f.found = proto.ImageFolders{Folders: []string{folder}, Unmounted: append(unmounted, proto.VolumeInfo{Name: anonName("d"), CreatedAt: t0.Add(time.Hour), Guess: "Files"})}
	f.others = map[string]bool{anonName("d"): true}
	p = planFolders(services.Settings{Replicas: 1}, f)
	if len(p.st.Volumes) != 0 || len(p.st.ImageFolders) != 1 || len(p.st.ImageFolders[0].Ask) != 2 || p.st.ImageFolders[0].Ask[0].Name != anonName("a") {
		t.Fatalf("case 3: %+v", p)
	}
	if !strings.HasPrefix(p.ask, "postgres keeps /var/lib/postgresql/data. This server has 2 unused volumes made since postgres first ran here: aaaa… (PostgreSQL data, 2.0 GB, last changed 3 Oct), bbbb… (Empty). Use one, or start empty?") {
		t.Fatalf("question: %s", p.ask)
	}
	// The answer: the next deploy adopts the volume chosen.
	st := p.st
	st.ImageFolders[0].Use = anonName("a")
	f.ranHere = true
	if p := planFolders(st, f); p.ask != "" || len(p.st.Volumes) != 1 || p.st.Volumes[0].Name != anonName("a") || p.st.ImageFolders[0].Ask != nil {
		t.Fatalf("answered: %+v", p)
	}
	st.ImageFolders[0].Use = "empty"
	if p := planFolders(st, f); p.ask != "" || len(p.st.Volumes) != 1 || p.st.Volumes[0].Adopted || p.st.Volumes[0].Name != "postgres-var-lib-postgresql-data" {
		t.Fatalf("start empty: %+v", p)
	}
	// Case 4: never ran here: a new volume.
	f = base
	f.found = proto.ImageFolders{Folders: []string{folder}, Unmounted: unmounted}
	if p := planFolders(services.Settings{Replicas: 1}, f); len(p.st.Volumes) != 1 || p.st.Volumes[0].Adopted || !p.st.Volumes[0].Image || p.ask != "" {
		t.Fatalf("case 4: %+v", p)
	}
	// Covered: a part volume at the folder needs nothing; one inside it
	// drops the folder's anonymous volume with each old copy.
	f = base
	f.found = proto.ImageFolders{Folders: []string{"/var/lib/postgresql"}}
	p = planFolders(services.Settings{Replicas: 1, Volumes: []services.Volume{{Name: "data", Path: "/var/lib/postgresql/18/docker"}}}, f)
	if len(p.st.ImageFolders) != 1 || !p.st.ImageFolders[0].Inside || p.st.DropFolders()[0] != "/var/lib/postgresql" || len(p.st.KeptImageFolders()) != 0 {
		t.Fatalf("inside: %+v", p.st.ImageFolders)
	}
	if p := planFolders(services.Settings{Replicas: 1, Volumes: []services.Volume{{Name: "data", Path: "/var/lib/postgresql"}}}, f); len(p.st.ImageFolders) != 0 || p.changed {
		t.Fatalf("same: %+v", p.st.ImageFolders)
	}
	// Don't keep stays as chosen, and the next deploy changes nothing.
	dont := services.Settings{Replicas: 3, ImageFolders: []services.ImageFolder{{Path: "/data"}}}
	f = base
	f.found = proto.ImageFolders{Folders: []string{"/data"}}
	if p := planFolders(dont, f); p.changed || p.st.DropFolders()[0] != "/data" {
		t.Fatalf("don't keep: %+v", p)
	}
}

func TestKeptFolderRefusesCopies(t *testing.T) {
	st := services.Settings{Replicas: 3, ImageFolders: []services.ImageFolder{{Path: "/data", Keep: true}}}
	if err := st.Check(); err == nil || !strings.Contains(err.Error(), "It runs 3 copies, and the image keeps /data: every copy would write the same folder.") {
		t.Fatalf("3 copies: %v", err)
	}
	d := toDesired(services.Service{}, "img", st, variables.Resolved{}, nil)
	if !d.OneCopyAtATime || d.Replicas != 1 {
		t.Fatalf("a kept folder runs one copy at a time: %+v", d)
	}
}

func TestSortVolumes(t *testing.T) {
	stoppedPart := services.Service{ID: uuid.New(), Name: "shop-db", Status: "stopped", LiveImage: "postgres", LiveTag: "16", CreatedAt: t0,
		LiveSettings: &services.Settings{}}
	o := volumeOwners{parts: []services.Service{stoppedPart}, recorded: map[string]uuid.UUID{}, folders: map[uuid.UUID]map[string]bool{},
		firstRun: map[uuid.UUID]time.Time{stoppedPart.ID: t0}, serverFirst: t0, stoppedSince: map[uuid.UUID]time.Time{stoppedPart.ID: t0.Add(24 * time.Hour)}}
	l := proto.VolumeList{Swarm: proto.SwarmInactive, Images: []proto.ImageKeeps{{Image: "postgres:16", Folders: []string{"/var/lib/postgresql/data"}}},
		Projects: []string{"live"}, Volumes: []proto.VolumeInfo{
			{Name: anonName("a"), Size: 10, CreatedAt: t0.Add(time.Hour), Guess: "PostgreSQL data"},                           // held: shop-db
			{Name: anonName("b"), Size: 20, CreatedAt: t0.Add(-time.Hour), Guess: "Files"},                                    // before Stackstead: unused
			{Name: anonName("c"), Size: 30, CreatedAt: t0.Add(-time.Hour), Guess: "Files", MountedBy: []string{"x"}},          // mounted
			{Name: "shop_db-data", Size: 40, Labels: map[string]string{"com.docker.compose.project": "shop"}, Guess: "Files"}, // stopped app
			{Name: "live_data", Size: 5, Labels: map[string]string{"com.docker.compose.project": "live"}, Guess: "Files"},
			{Name: "ss-vol-x", Size: 50, Labels: map[string]string{"stackstead.managed": "true"}},
			{Name: "stackstead-restic-cache", Size: 60},
			{Name: "named", Size: 70},
			{Name: "kept", Size: 80, Guess: "Unknown"},
		}}
	v := sortVolumes("edge-01", l, o, map[string]string{"named": "a backup"}, map[string]bool{"kept": true}, nil)
	names := func(us []servers.UnusedVolume) (out []string) {
		for _, u := range us {
			out = append(out, u.Name)
		}
		return out
	}
	if got := strings.Join(names(v.Unused), ","); got != "shop_db-data,"+anonName("b")+",live_data" {
		t.Fatalf("unused: %s", got)
	}
	if !v.Unused[0].Stopped || v.Unused[0].App != "shop" || v.Unused[2].Stopped {
		t.Fatalf("apps: %+v", v.Unused)
	}
	if len(v.Held) != 1 || v.Held[0].Held != "may be shop-db's data, stopped since 2 Oct" || v.Held[0].Removable {
		t.Fatalf("held: %+v", v.Held)
	}
	if len(v.Kept) != 1 || v.Kept[0].Removable {
		t.Fatalf("kept: %+v", v.Kept)
	}
	// A Swarm worker offers nothing, and says why.
	l.Swarm, l.Worker = "active", true
	if v := sortVolumes("edge-01", l, o, nil, nil, nil); len(v.Unused) != 0 || v.Blocked != "edge-01 is a Swarm worker, so Stackstead cannot see which volumes its services use. Nothing is offered for removal here." || v.NothingMounts != 10+20+40+5+60+70+80 {
		t.Fatalf("worker: %+v", v)
	}
	l.Worker, l.Swarm = false, "locked"
	if v := sortVolumes("edge-01", l, o, nil, nil, nil); !strings.HasPrefix(v.Blocked, "edge-01 is in a Swarm that is locked") {
		t.Fatalf("locked: %s", v.Blocked)
	}
}

// An adopted volume passes Check (its name is Docker's 64 characters), and
// Don't keep stops mounting a folder's volume, so copies are allowed again.
func TestAdoptedFoldersCheckAndDontKeep(t *testing.T) {
	folder := "/var/lib/postgresql/data"
	f := folderFacts{part: "postgres", seen: map[string][]string{}, others: map[string]bool{}, own: map[string]bool{}, since: t0,
		found: proto.ImageFolders{Folders: []string{folder}, Copies: []proto.AnonMount{{Folder: folder, Volume: anonName("c")}}}}
	p := planFolders(services.Defaults(), f)
	if err := p.st.Check(); err != nil || !p.st.Volumes[0].Adopted {
		t.Fatalf("adopted: %v %+v", err, p.st.Volumes)
	}
	st := p.st
	st.ImageFolders[0].Keep = false
	d := planFolders(st, f)
	if len(d.st.Volumes) != 0 || !d.changed || len(d.st.KeptImageFolders()) != 0 || d.st.DropFolders()[0] != folder {
		t.Fatalf("don't keep: %+v", d.st)
	}
	// An old copy may still hold the adopted volume as its own: it is
	// never removed with that copy, on this deploy or the next.
	if ds := toDesired(services.Service{}, "img", d.st, variables.Resolved{}, nil); len(ds.KeepVolumes) != 1 || ds.KeepVolumes[0] != anonName("c") {
		t.Fatalf("keep volumes: %+v", ds.KeepVolumes)
	}
	if again := planFolders(d.st, f); again.changed || again.st.KeepVolumes()[0] != anonName("c") {
		t.Fatalf("next deploy: %+v", again.st)
	}
	// A named volume called adopted is refused: only Docker's own names.
	bad := services.Defaults()
	bad.Volumes = []services.Volume{{Name: "stackstead-proxy-data", Path: "/x", Image: true, Adopted: true}}
	if err := bad.Check(); err == nil {
		t.Fatal("a named volume passed as adopted")
	}
}

// A person's settings cannot say a volume was adopted, nor add a folder or
// a question; they keep only Keep and Use.
func TestKeepDeployFacts(t *testing.T) {
	before := services.Defaults()
	before.Volumes = []services.Volume{{Name: anonName("a"), Path: "/data", Image: true, Adopted: true}}
	before.ImageFolders = []services.ImageFolder{{Path: "/data", Keep: true, Ask: []services.AskVolume{{Name: anonName("b")}}}}
	in := before
	in.Volumes = []services.Volume{{Name: anonName("a"), Path: "/data", Image: true, Adopted: true}, {Name: "stackstead-proxy-data", Path: "/x", Image: true, Adopted: true}}
	in.ImageFolders = []services.ImageFolder{{Path: "/data", Keep: false, Use: "empty", Ask: []services.AskVolume{{Name: anonName("c")}}}, {Path: "/other", Keep: true}}
	in.KeepDeployFacts(before)
	if !in.Volumes[0].Adopted || in.Volumes[1].Adopted || in.Volumes[1].Image {
		t.Fatalf("volumes: %+v", in.Volumes)
	}
	if len(in.ImageFolders) != 1 || in.ImageFolders[0].Keep || in.ImageFolders[0].Use != "empty" || in.ImageFolders[0].Ask[0].Name != anonName("b") {
		t.Fatalf("folders: %+v", in.ImageFolders)
	}
}

// A kept deleted app holds back its anonymous volumes even when no part on
// the server ever deployed (its own parts and deploys went with it).
func TestDeletedAppHeldWithoutParts(t *testing.T) {
	o := volumeOwners{recorded: map[string]uuid.UUID{}, deletedKept: []deletedApp{{name: "shop", at: t0.Add(24 * time.Hour)}}}
	if hs := o.heldBy(proto.VolumeInfo{Name: anonName("a"), CreatedAt: t0}, nil); len(hs) != 1 || hs[0].words() != "may be the deleted app shop's data" {
		t.Fatalf("held: %+v", hs)
	}
	if hs := o.heldBy(proto.VolumeInfo{Name: anonName("a"), CreatedAt: t0.Add(48 * time.Hour)}, nil); len(hs) != 0 {
		t.Fatalf("made after it was deleted: %+v", hs)
	}
}

// A preview's volume holds a pull request's data: it is never offered as
// a part's (#1400, 7).
func TestPreviewVolumesNeverOffered(t *testing.T) {
	f := folderFacts{part: "postgres", seen: map[string][]string{}, others: map[string]bool{}, own: map[string]bool{}, since: t0}
	f.found = proto.ImageFolders{Unmounted: []proto.VolumeInfo{
		{Name: anonName("a"), CreatedAt: t0.Add(time.Hour), Labels: map[string]string{proto.LabelPreview: "true"}},
		{Name: anonName("b"), CreatedAt: t0.Add(time.Hour)},
	}}
	got := f.candidates("/var/lib/postgresql/data")
	if len(got) != 1 || got[0].Name != anonName("b") {
		t.Fatalf("offered %+v", got)
	}
}

// #2225: Stackstead's own volumes are offered only when a deleted or moved app
// left them, whatever backups name them, and never to a helper that would refuse.
func TestSortVolumesLeftByAnApp(t *testing.T) {
	own := map[string]string{"stackstead.managed": "true", "stackstead.environment": uuid.NewString()}
	l := proto.VolumeList{Swarm: proto.SwarmInactive, Leftovers: true, Volumes: []proto.VolumeInfo{
		{Name: "gone", Size: 27, Labels: own, Guess: "Files"},
		{Name: "backed-up", Size: 5, Labels: own, Guess: "Files"},
		{Name: "restoring", Size: 4, Labels: own, Guess: "Files"},
		{Name: "in-use", Size: 3, Labels: own, Guess: "Files", MountedBy: []string{"silly_name"}},
		{Name: "restored", Size: 1, Labels: own, Guess: "Files"},
		{Name: "a-part", Size: 1, Labels: map[string]string{"x": "y"}, Guess: "Files", MountedBy: []string{"web"}},
		{Name: "here", Size: 2, Labels: own, Guess: "Files"},
	}}
	left := map[string]string{"gone": "left by Blog", "backed-up": "left by Blog", "restoring": "left by Blog", "in-use": "left by Blog", "restored": "left by Blog"}
	named := map[string]string{"backed-up": namedByBackup, "restoring": "a restore", "restored": namedByPastRestore}
	v := sortVolumes("edge-01", l, volumeOwners{}, named, nil, left)
	if len(v.Unused) != 3 || v.Unused[2].Name != "restored" || v.Unused[0].Name != "gone" || v.Unused[1].Name != "backed-up" || v.Unused[0].Left != "left by Blog" || !v.Unused[0].Removable {
		t.Fatalf("unused: %+v", v.Unused)
	}
	// Nothing an app left is passed over in silence (#2491).
	if len(v.Held) != 2 || v.Held[0].Name != "restoring" || v.Held[0].Held != "a restore still uses it" ||
		v.Held[1].Name != "in-use" || v.Held[1].Held != "the container silly_name still uses it" || v.Held[1].Removable {
		t.Fatalf("held: %+v", v.Held)
	}
	l.Leftovers = false
	if v := sortVolumes("edge-01", l, volumeOwners{}, named, nil, left); len(v.Unused) != 0 {
		t.Fatalf("an older helper: %+v", v.Unused)
	}
}
