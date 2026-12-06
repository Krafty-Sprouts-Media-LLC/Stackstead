package deploys

// The folders each image keeps (#227, design 0018, part 1): at every
// deploy, once the images are on the server and before anything starts,
// each folder no part volume covers gets a volume of its own (Keep, the
// default), found where the part's data already is or made new, or starts
// empty in each copy (Don't keep). When the part ran here before and its
// data may be in a volume nothing records, the deploy stops and asks.

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// folderFacts is what a deploy knows of one part's image folders.
type folderFacts struct {
	part    string
	found   proto.ImageFolders
	seen    map[string][]string // folder -> anonymous volumes recorded for this part here
	ranHere bool
	since   time.Time       // when the part first ran here
	others  map[string]bool // volumes held back as maybe another part's data, or another's on record
	own     map[string]bool // volumes held back as maybe this part's data
}

// folderPlan is what a deploy does about one part's image folders.
type folderPlan struct {
	st      services.Settings
	changed bool
	notes   []string // said in the deploy's log
	ask     string   // the question, when the deploy must stop
}

// planFolders decides each folder the image keeps, in order: one already
// decided keeps its choice; one a part volume covers needs nothing (inside:
// its anonymous volume goes with each old copy); a new one is kept, in the
// volume of a copy of the part (case 1), in a volume recorded for the part
// (case 2), by the person's answer when the part ran here before and
// unrecorded volumes exist (case 3), or in a new volume (case 4).
func planFolders(st services.Settings, f folderFacts) folderPlan {
	p := folderPlan{st: st}
	p.st.Volumes = slices.Clone(st.Volumes)
	exists := map[string]bool{}
	for _, c := range f.found.Copies {
		exists[c.Volume] = true
	}
	for _, v := range f.found.Unmounted {
		exists[v.Name] = true
	}
	var folders []services.ImageFolder
	var asks []string
	for _, path := range f.found.Folders {
		prev := slices.IndexFunc(st.ImageFolders, func(x services.ImageFolder) bool { return x.Path == path })
		// The folder's own volume, made or adopted for it, never counts as
		// a part volume that covers it.
		others := slices.DeleteFunc(slices.Clone(p.st.Volumes), func(v services.Volume) bool { return v.Image && v.Path == path })
		switch coveredBy(path, others) {
		case "same":
			continue
		case "inside":
			folders = append(folders, services.ImageFolder{Path: path, Inside: true})
			continue
		}
		if prev >= 0 && !st.ImageFolders[prev].Inside {
			x := st.ImageFolders[prev]
			has := slices.ContainsFunc(p.st.Volumes, func(v services.Volume) bool { return v.Image && v.Path == path })
			switch {
			case !x.Keep:
				// Don't keep: the folder starts empty in each new copy. A volume
				// made or adopted for it before is no longer mounted. It is not
				// removed: an adopted one stays on record as the part's, and an
				// old copy that holds it keeps it (Was, KeepVolumes).
				was := x.Was
				p.st.Volumes = slices.DeleteFunc(p.st.Volumes, func(v services.Volume) bool {
					if v.Image && v.Path == path && v.Adopted {
						was = v.Name // an old copy may still hold it as its own
					}
					return v.Image && v.Path == path
				})
				folders = append(folders, services.ImageFolder{Path: path, Was: was})
				continue
			case has:
				folders = append(folders, services.ImageFolder{Path: path, Keep: true})
				continue
			case x.Use == "empty":
				p.newVolume(f.part, path)
				folders = append(folders, services.ImageFolder{Path: path, Keep: true})
				continue
			case x.Use != "" && exists[x.Use]:
				p.adopt(x.Use, path, "the volume you chose")
				folders = append(folders, services.ImageFolder{Path: path, Keep: true})
				continue
			}
			// No answer yet, or the volume chosen is gone: ask (again).
		}
		if i := slices.IndexFunc(f.found.Copies, func(c proto.AnonMount) bool { return c.Folder == path }); i >= 0 {
			p.adopt(f.found.Copies[i].Volume, path, "the volume its copy used")
			folders = append(folders, services.ImageFolder{Path: path, Keep: true})
			continue
		}
		if i := slices.IndexFunc(f.seen[path], func(v string) bool { return exists[v] }); i >= 0 {
			p.adopt(f.seen[path][i], path, "the volume recorded as its own")
			folders = append(folders, services.ImageFolder{Path: path, Keep: true})
			continue
		}
		if cands := f.candidates(path); f.ranHere && len(cands) > 0 {
			folders = append(folders, services.ImageFolder{Path: path, Keep: true, Ask: cands})
			asks = append(asks, askWords(f.part, path, cands))
			continue
		}
		p.newVolume(f.part, path)
		folders = append(folders, services.ImageFolder{Path: path, Keep: true})
	}
	if !slices.EqualFunc(folders, st.ImageFolders, sameFolder) || len(p.st.Volumes) != len(st.Volumes) {
		p.changed = true
	}
	p.st.ImageFolders = folders
	if len(asks) > 0 {
		p.ask = strings.Join(asks, " ") + " Answer in its Settings, Storage, then deploy again."
	}
	return p
}

func sameFolder(a, b services.ImageFolder) bool {
	return a.Path == b.Path && a.Inside == b.Inside && a.Keep == b.Keep && a.Use == b.Use && a.Was == b.Was && len(a.Ask) == len(b.Ask)
}

// adopt takes an existing anonymous volume as the folder's own.
func (p *folderPlan) adopt(volume, path, what string) {
	p.st.Volumes = append(p.st.Volumes, services.Volume{Name: volume, Path: path, Image: true, Adopted: true})
	p.notes = append(p.notes, fmt.Sprintf("The image keeps %s: it keeps %s, %s, from now on", path, volShort(volume), what))
}

// newVolume gives the folder a new named volume, made the usual way.
func (p *folderPlan) newVolume(part, path string) {
	name := folderVolumeName(part, path, p.st.Volumes)
	p.st.Volumes = append(p.st.Volumes, services.Volume{Name: name, Path: path, Image: true})
	p.notes = append(p.notes, fmt.Sprintf("The image keeps %s: it gets the volume %s, reused by every deploy", path, name))
}

var notVolumeChar = regexp.MustCompile(`[^a-z0-9]+`)

// folderVolumeName is <part>-<folder>, made to a volume name and unique
// among the part's volumes.
func folderVolumeName(part, path string, vols []services.Volume) string {
	base := strings.Trim(notVolumeChar.ReplaceAllString(strings.ToLower(part+"-"+path), "-"), "-")
	if len(base) > 48 {
		base = strings.TrimRight(base[:48], "-")
	}
	name := base
	for n := 2; slices.ContainsFunc(vols, func(v services.Volume) bool { return v.Name == name }); n++ {
		name = fmt.Sprintf("%s-%d", base, n)
	}
	return name
}

// volShort is the start of an anonymous volume's name, as the question shows it.
func volShort(name string) string {
	if proto.IsAnonVolume(name) {
		return name[:4] + "…"
	}
	return name
}

// candidates are the unmounted anonymous volumes the question offers: made
// since the part first ran here, none held back as maybe another part's
// data; one held back for this part first, then those whose guess fits the
// folder, then the rest, newest change first.
func (f folderFacts) candidates(path string) []services.AskVolume {
	var out []services.AskVolume
	for _, v := range f.found.Unmounted {
		// A preview's volume holds a pull request's data: never offered as
		// a part's (#1400, 7).
		if f.others[v.Name] || v.CreatedAt.Before(f.since) || v.Labels[proto.LabelPreview] == "true" {
			continue
		}
		out = append(out, services.AskVolume{Name: v.Name, Size: v.Size, Guess: v.Guess, Changed: v.Changed, Own: f.own[v.Name]})
	}
	rank := func(a services.AskVolume) int {
		switch {
		case a.Own:
			return 0
		case guessFits(a.Guess, path):
			return 1
		}
		return 2
	}
	slices.SortStableFunc(out, func(a, b services.AskVolume) int {
		if d := rank(a) - rank(b); d != 0 {
			return d
		}
		return b.Changed.Compare(a.Changed)
	})
	return out
}

// guessFits reports whether a volume's guess fits the folder's name.
func guessFits(guess, path string) bool {
	p := strings.ToLower(path)
	switch guess {
	case "PostgreSQL data":
		return strings.Contains(p, "postgres") || strings.Contains(p, "pgdata")
	case "MySQL or MariaDB data":
		return strings.Contains(p, "mysql") || strings.Contains(p, "mariadb")
	case "Redis or Valkey data":
		return strings.Contains(p, "redis") || strings.Contains(p, "valkey") || p == "/data"
	case "MongoDB data":
		return strings.Contains(p, "mongo") || strings.Contains(p, "/data/db")
	}
	return false
}

// askWords is the question: "postgres keeps /var/lib/postgresql/data. This
// server has 3 unused volumes made since postgres first ran here: 3f9c…
// (PostgreSQL data, 1.8 GB, last changed 3 Oct), … Use one, or start empty?"
func askWords(part, path string, cands []services.AskVolume) string {
	var each []string
	for _, c := range cands {
		bits := []string{c.Guess}
		if c.Own {
			bits = append([]string{"held back as maybe " + part + "'s own data"}, bits...)
		}
		if c.Guess != "Empty" && c.Size >= 0 {
			bits = append(bits, diskSize(c.Size))
		}
		if !c.Changed.IsZero() && c.Guess != "Empty" {
			bits = append(bits, "last changed "+c.Changed.Format("2 Jan"))
		}
		each = append(each, fmt.Sprintf("%s (%s)", volShort(c.Name), strings.Join(bits, ", ")))
	}
	n := "1 unused volume"
	if len(cands) != 1 {
		n = fmt.Sprintf("%d unused volumes", len(cands))
	}
	return fmt.Sprintf("%s keeps %s. This server has %s made since %s first ran here: %s. Use one, or start empty?",
		part, path, n, part, strings.Join(each, ", "))
}

// imageFolders runs part 1 for each plan: after the images are on the
// server, before anything starts. A part whose folders changed runs with
// them, and its settings say so; when a question is needed the deploy
// stops before anything is made.
func (r *deployRun) imageFolders(ctx context.Context, plans []Plan, server uuid.UUID, snaps map[uuid.UUID]ServiceSnapshot) error {
	bg := context.WithoutCancel(ctx)
	var o *volumeOwners
	var held map[string][]holder
	var asks []string
	for i := range plans {
		p := &plans[i]
		res, err := r.e.job(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobImageFolders, Service: p.Desired, Timeout: 2 * time.Minute})
		if err != nil || !res.OK || res.ImageFolders == nil {
			why := res.Message
			if err != nil {
				why = err.Error()
			}
			r.log("Warning: could not read the folders %s's image keeps (%s); it deploys as before", p.Service.Name, why)
			continue
		}
		if len(res.ImageFolders.Folders) == 0 && len(p.Snapshot.Settings.ImageFolders) == 0 {
			continue
		}
		if o == nil {
			lo, err := loadOwners(bg, r.e.d.Pool, server)
			if err != nil {
				return err
			}
			o = &lo
			// What the stopped parts' images keep, for the held-back rule;
			// unknown when the helper cannot say, which holds back more.
			images := map[string]proto.ImageKeeps{}
			if imgs := o.stoppedImages(); len(imgs) > 0 && len(res.ImageFolders.Unmounted) > 0 {
				lr, err := r.e.job(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobVolumeList, VolumeImages: imgs, Timeout: proto.DiskJobTimeout})
				if err == nil && lr.OK && lr.VolumeList != nil {
					for _, k := range lr.VolumeList.Images {
						images[k.Image] = k
					}
				}
			}
			held = map[string][]holder{}
			for _, v := range res.ImageFolders.Unmounted {
				held[v.Name] = o.heldBy(v, images)
			}
		}
		f := folderFacts{part: p.Service.Name, found: *res.ImageFolders, seen: map[string][]string{}, others: map[string]bool{}, own: map[string]bool{},
			ranHere: p.Service.LiveSettings != nil}
		if at, ok := o.firstRun[p.Service.ID]; ok {
			f.since = at
		} else {
			f.since = p.Service.CreatedAt
		}
		rows, err := r.e.d.Pool.Query(bg, `select folder, volume from part_volumes_seen where service_id = $1 and server_id = $2 order by last_seen desc`,
			p.Service.ID, server)
		if err != nil {
			return err
		}
		for rows.Next() {
			var folder, volume string
			if err := rows.Scan(&folder, &volume); err != nil {
				rows.Close()
				return err
			}
			f.seen[folder] = append(f.seen[folder], volume)
		}
		rows.Close()
		for v, owner := range o.recorded {
			if owner != p.Service.ID {
				f.others[v] = true
			}
		}
		for v, hs := range held {
			for _, h := range hs {
				if h.id == p.Service.ID {
					f.own[v] = true
				} else {
					f.others[v] = true
				}
			}
		}
		plan := planFolders(p.Snapshot.Settings, f)
		// Checked on every deploy, before anything is saved: settings that
		// cannot run (2 or more copies on a kept folder) are never stored,
		// and a part saved that way earlier is refused here too.
		// Copies read from a variable (#1236) count too.
		check := plan.st
		check.Replicas = max(check.Replicas, p.Desired.Replicas)
		if err := check.Check(); err != nil {
			return stepError{"folders", p.Service.Name + ": " + err.Error()}
		}
		for _, n := range plan.notes {
			r.log("%s: %s", p.Service.Name, n)
		}
		if plan.changed {
			if err := saveFolders(bg, r.e.d.Pool, p.Service, plan.st); err != nil {
				return err
			}
		}
		if plan.ask != "" {
			asks = append(asks, plan.ask)
			continue
		}
		if !plan.changed {
			continue
		}
		p.Snapshot.Settings = plan.st
		if sn, ok := snaps[p.Service.ID]; ok {
			sn.Settings = plan.st
			snaps[p.Service.ID] = sn
		}
		applyFolders(&p.Desired, p.Service, plan.st)
	}
	if len(asks) > 0 {
		return r.failStep(ctx, "folders", strings.Join(asks, " "))
	}
	return nil
}

// applyFolders sets what a part's copies mount from its settings' volumes
// and image folders, leaving the rest of what it runs as planned.
func applyFolders(d *proto.DesiredService, s services.Service, st services.Settings) {
	d.Volumes = nil
	for _, v := range st.Volumes {
		d.Volumes = append(d.Volumes, proto.Mount{Volume: PartVolume(s.EnvironmentID, v), Path: v.Path, ReadOnly: v.ReadOnly, Adopted: v.Adopted})
	}
	if len(st.KeptImageFolders()) > 0 {
		d.OneCopyAtATime, d.Replicas = true, min(d.Replicas, 1)
	}
	d.DropFolders, d.KeepVolumes = st.DropFolders(), st.KeepVolumes()
}

// saveFolders writes a deploy's image folders and their volumes into the
// part's settings (what the next deploy uses), keeping every other change
// made there since.
func saveFolders(ctx context.Context, pool interface {
	Begin(context.Context) (pgx.Tx, error)
}, s services.Service, st services.Settings) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var raw []byte
	if err := tx.QueryRow(ctx, `select settings from services where id = $1 for update`, s.ID).Scan(&raw); err != nil {
		return err
	}
	cur := services.Defaults()
	if err := json.Unmarshal(raw, &cur); err != nil {
		return err
	}
	cur.ImageFolders = st.ImageFolders
	// The image folders' own volumes follow the deploy; the person's own
	// volumes stay as they are now.
	cur.Volumes = slices.DeleteFunc(cur.Volumes, func(v services.Volume) bool { return v.Image })
	for _, v := range st.Volumes {
		if v.Image {
			cur.Volumes = append(cur.Volumes, v)
		}
	}
	out, err := json.Marshal(cur)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update services set settings = $2 where id = $1`, s.ID, out); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// diskSize is a volume's size as people read it: "1.8 GB", "40 MB".
func diskSize(b int64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.1f GB", float64(b)/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%d MB", b>>20)
	case b >= 1<<10:
		return fmt.Sprintf("%d KB", b>>10)
	}
	return fmt.Sprintf("%d bytes", b)
}
