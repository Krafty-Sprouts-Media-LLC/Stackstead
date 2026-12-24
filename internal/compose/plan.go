// Package compose imports a Compose file once, as ordinary services: images,
// commands, variables, volumes, ports, health checks, copies and graceful
// stop periods. Phase 2 takes ready images only. Anything it cannot carry
// over is listed in plain words, never dropped silently, and the report never
// contains a variable's value.
package compose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/compose-spec/compose-go/v2/loader"
	"github.com/compose-spec/compose-go/v2/types"
	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Report levels.
const (
	Info        = "info"
	Warn        = "warn"
	Unsupported = "unsupported"
)

// ReportLine says what happened to part of the file.
type ReportLine struct {
	Level string `json:"level"`
	Text  string `json:"text"`
}

// PlannedVar is a variable a service gets. Value is never shown in reports.
type PlannedVar struct {
	Name   string `json:"name"`
	Value  string `json:"-"`
	Secret bool   `json:"secret"`
	AsFile string `json:"asFile,omitempty"`
	// Expand marks a value with ${NAME} references, filled in at deploy from
	// the variables set in Stackstead.
	Expand bool `json:"expand,omitempty"`
}

// PlannedService is one app the import makes.
type PlannedService struct {
	Name      string            `json:"name"`
	Image     string            `json:"image"`
	Tag       string            `json:"tag"`
	Settings  services.Settings `json:"settings"`
	Vars      []PlannedVar      `json:"variables"`
	DependsOn []string          `json:"dependsOn,omitempty"`
	// Build is set when the service is built from the repository the file
	// came from (Options.FromRepo); Image and Tag are then empty.
	Build *PlannedBuild `json:"build,omitempty"`
	// Group is the deploy group the service deploys with (x-stackstead).
	Group string `json:"group,omitempty"`
	// Profiles are set on a service only in profiles that are not started
	// (Options.KeepProfiled): `docker compose up` does not start it.
	Profiles []string `json:"profiles,omitempty"`
	// Needs are the services a profiled one needs to run, kept with it.
	Needs []string `json:"needs,omitempty"`
	// WaitsForDatabases are the databases Stackstead runs it waits to be
	// healthy for: dropped from WaitFor, since those are healthy first, and
	// waited for again if one is made a plain part (#881 review).
	WaitsForDatabases []string `json:"waitsForDatabases,omitempty"`
	// AddressIfKept are the names it refers to that are the address of
	// another part, by that part: Stackstead sets one only if the part is
	// kept, and it is to set otherwise. A part only in a profile (#1698), or
	// any part, since Add app lets one be left out by hand (#1713).
	AddressIfKept map[string]string `json:"addressIfKept,omitempty"`
}

// PlannedBuild is how a service is built from its repository: paths inside it.
type PlannedBuild struct {
	Dockerfile string `json:"dockerfile"`
	Context    string `json:"context"`
	// Target is the Dockerfile stage it builds (build: target:), lowercased
	// as BuildKit compares it; "" builds the last stage (#1296).
	Target string            `json:"target,omitempty"`
	Args   map[string]string `json:"args,omitempty"`
}

// PlannedDatabase is a database image that can become a managed database.
type PlannedDatabase struct {
	Name    string `json:"name"`
	Engine  string `json:"engine"`
	Version string `json:"version"`
	// MariaDB and MySQL (decision 0020 section 7): Moving says the tag
	// names no version (latest, lts, 11), so the version any data on the
	// server last ran on decides; DataVolume is the volume the file mounts
	// at the data folder, the one an earlier run of the stack on the
	// server may have filled; Database is the one the image makes
	// (MARIADB_DATABASE, MYSQL_DATABASE).
	Moving     bool   `json:"moving,omitempty"`
	DataVolume string `json:"dataVolume,omitempty"`
	Database   string `json:"database,omitempty"`
}

// ImportPlan is what an import would make.
type ImportPlan struct {
	// unread are each service's fields written with a variable whose
	// default cannot be read, while it is planned (#1238).
	unread    map[string][]string
	refLines  []refLine                    // report lines settleRefs finishes (#1688)
	lines     map[string]map[string]string // a command or entrypoint written as one line, by service (#1427)
	Services  []PlannedService             `json:"services"`
	Databases []PlannedDatabase            `json:"databases"` // offered; also listed as services until chosen
	Report    []ReportLine                 `json:"report"`
	// BindSources maps a volume made from a folder on the old server to
	// that folder, as the file wrote it (Options.BindToVolume), so its files
	// can be copied in.
	BindSources map[string]string `json:"bindSources,omitempty"`
	// Project is the stack's name, when the file gives it (name:): Compose
	// names its volumes after it, so an earlier run's are found by it.
	Project string `json:"project,omitempty"`
	// Secrets are the required secrets the file asks for, made on import
	// (MakeSecret); none has its value in the plan.
	Secrets []PlannedSecret `json:"secrets,omitempty"`
	// Groups are the deploy groups the file names (x-stackstead).
	Groups []PlannedGroup `json:"groups,omitempty"`
	// Builds are the services left out because they build from source, which
	// a pasted file has no repository for (Options.Pasted).
	Builds []string `json:"builds,omitempty"`
	// NeedFiles are the files a pasted file mounts from beside it that were
	// not pasted with it (Options.Pasted): each must be pasted before the
	// app can start.
	NeedFiles []NeedFile `json:"needFiles,omitempty"`
	// pasted is Options.Pasted, for the services' own planning.
	pasted bool
}

// NeedFile is a file a Compose file mounts from beside it: Path is where the
// file wrote it, relative to the Compose file, Target where the service sees
// it.
type NeedFile struct {
	Service string `json:"service"`
	Path    string `json:"path"`
	Target  string `json:"target"`
}

// Options change how a file is planned when it comes from another platform
// (the Dokploy importer) rather than from a person pasting it.
type Options struct {
	// BuiltImages are images the importer copies, by Compose service: a
	// service with build: runs on its image instead of being refused.
	BuiltImages map[string]string
	// BindToVolume makes each folder mounted from the server's disk a named
	// volume <service>-<n> at the same path, recorded in BindSources.
	BindToVolume bool
	// FromRepo plans a file read from its repository (Add an app): a
	// service with build: is built from that repository.
	FromRepo bool
	// RepoDir is the folder of the repository the file sits in ("" for the
	// top): a build's paths are relative to the file, and are given back
	// relative to the repository (#1622).
	RepoDir string
	// StripDokploy removes Dokploy's own network (dokploy-network) and its
	// proxy labels (traefik.*) before planning.
	StripDokploy bool
	// Profiles are the profiles started, as COMPOSE_PROFILES says ("*"
	// starts every one); a service only in another profile is left out.
	Profiles []string
	// KeepProfiled plans a service only in a profile that is not started
	// as well, with its Profiles set, so it can be chosen (Add an app).
	KeepProfiled bool
	// Rename gives the name a part is made with, when it differs from its
	// Compose name (the Dokploy importer's <stack>-<part>): the addresses
	// Stackstead sets are named for it (#1698).
	Rename func(string) string
	// Pasted plans a file a person pasted into Add an app, with no
	// repository beside it (#192): an env_file is dropped and said, as for a
	// repository; a service with build: is left out and named in
	// ImportPlan.Builds, as there is no repository to build it from; and a
	// file it mounts from beside it, not pasted, is named in
	// ImportPlan.NeedFiles rather than refused. Everything else, every
	// refusal included, is as for any other file.
	Pasted bool
}

// refLine is a report line on a value with references, written while its
// part is planned and finished by settleRefs once every part is.
type refLine struct {
	part     string
	at       int      // the line's place in Report
	required []string // ${NAME}, ${NAME:?message}: needed
	optional []string // in a default or other value
}

// refMark stands in a report line for who sets the names of refLines[i],
// until settleRefs writes it.
func refMark(i int) string { return fmt.Sprintf("\x00ref%d\x00", i) }

// mayBeOurs says whether name may be an address Stackstead sets, so whether
// it is one to set waits for the whole plan.
func mayBeOurs(name string) bool { return variables.IsAddress(name) || name == variables.PanelURL }

// ownerOf is the one addressed part without which name is no address
// for part, "" when there is no such one.
func ownerOf(name, part string, addressed []string) string {
	for i, q := range addressed {
		if q == part {
			continue
		}
		if _, ok := variables.AddressOf(name, part, slices.Delete(slices.Clone(addressed), i, i+1)); !ok {
			return q
		}
	}
	return ""
}

// settleRefs finishes what planService left open for values with references,
// now that the plan knows which parts have an address of their own (an app
// part with a port that is not scheduled, as Part.Addressed): a
// STACKSTEAD_URL_<PART> of one is Stackstead's, of any other part it is one
// to set, as before. Each line then says who sets each name.
func settleRefs(p *ImportPlan, rename func(string) string) {
	if rename == nil {
		rename = func(n string) string { return n }
	}
	offered := map[string]bool{}
	for _, d := range p.Databases {
		offered[d.Name] = true
	}
	// The parts with an address, by the names they are made with; one only
	// in a profile has it only if it is kept (#1698).
	var addressed, profiled []string
	for _, s := range p.Services {
		if s.Settings.Port > 0 && s.Settings.Schedule == "" && !offered[s.Name] {
			if len(s.Profiles) > 0 {
				profiled = append(profiled, rename(s.Name))
			} else {
				addressed = append(addressed, rename(s.Name))
			}
		}
	}
	// ifKept is the profiled part whose address name is for part, "" when
	// none is.
	ifKept := func(name, part string) (owner, whose string) {
		for _, q := range profiled {
			if w, ok := variables.AddressOf(name, part, append(slices.Clone(addressed), q)); ok {
				return q, w
			}
		}
		return "", ""
	}
	for i, l := range p.refLines {
		part := rename(l.part)
		var planned *PlannedService
		for j := range p.Services {
			if p.Services[j].Name == l.part {
				planned = &p.Services[j]
			}
		}
		var yours, ours, whose, kept []string
		for _, r := range l.required {
			if !mayBeOurs(r) || planned == nil {
				continue
			}
			if _, ok := variables.AddressOf(r, part, addressed); ok {
				// The part whose address it is: left out by hand, the name is
				// to set (#1713). A name any addressed part answers (this
				// part's own address) has no one owner.
				if owner := ownerOf(r, part, addressed); owner != "" {
					if planned.AddressIfKept == nil {
						planned.AddressIfKept = map[string]string{}
					}
					planned.AddressIfKept[r] = owner
				}
				continue
			}
			if owner, _ := ifKept(r, part); owner != "" {
				if planned.AddressIfKept == nil {
					planned.AddressIfKept = map[string]string{}
				}
				planned.AddressIfKept[r] = owner
				continue
			}
			s := &planned.Settings
			s.RequiredVars = append(s.RequiredVars, r)
			slices.Sort(s.RequiredVars)
			s.RequiredVars = slices.Compact(s.RequiredVars)
		}
		named := append(slices.Clone(l.required), l.optional...)
		slices.Sort(named)
		for _, n := range slices.Compact(named) {
			if w, ok := variables.AddressOf(n, part, addressed); ok {
				ours, whose = append(ours, n), append(whose, w)
			} else if owner, w := ifKept(n, part); owner != "" {
				kept = append(kept, n+", which Stackstead sets if "+owner+" is kept: "+w)
			} else {
				yours = append(yours, n)
			}
		}
		slices.Sort(yours)
		yours = slices.Compact(yours)
		var said []string
		if len(yours) > 0 {
			said = append(said, strings.Join(yours, ", ")+", which you set in Stackstead")
		}
		if len(ours) > 0 {
			said = append(said, strings.Join(ours, ", ")+", which Stackstead sets: "+strings.Join(whose, ", "))
		}
		said = append(said, kept...)
		if l.at < len(p.Report) {
			p.Report[l.at].Text = strings.Replace(p.Report[l.at].Text, refMark(i), strings.Join(said, ", and "), 1)
		}
	}
	p.refLines = nil
}

func (p *ImportPlan) note(level, format string, args ...any) {
	p.Report = append(p.Report, ReportLine{Level: level, Text: fmt.Sprintf(format, args...)})
}

// splitImage splits "ghcr.io/org/app:v2" into image and tag (latest when none).
func splitImage(ref string) (string, string) {
	// A digest pins the exact image (#744): name:tag@sha256:… or name@sha256:…
	// keeps it on the tag, as Stackstead writes a pinned tag ("1.7.0@sha256:…").
	ref, digest, pinned := strings.Cut(ref, "@")
	image, tag := ref, "latest"
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		image, tag = ref[:i], ref[i+1:]
	}
	if pinned {
		tag += "@" + digest
	}
	return image, tag
}

// healthWindow is how long a new copy has to become healthy. Compose's
// timeout is one try's limit; the file allows its start period plus each
// try (its interval and timeout) for every retry. Never less than the
// usual window, never more than the most allowed.
func healthWindow(hc *types.HealthCheckConfig) time.Duration {
	d := func(p *types.Duration, def time.Duration) time.Duration {
		if p == nil {
			return def
		}
		return time.Duration(*p)
	}
	retries := uint64(3)
	if hc.Retries != nil {
		retries = *hc.Retries
	}
	return services.HealthWindow(d(hc.StartPeriod, 0), d(hc.Interval, 30*time.Second), d(hc.Timeout, 30*time.Second), retries)
}

// repoBuild is a build: as paths inside the repository the file came from;
// false when its context is elsewhere (an address, or outside the folder).
func repoBuild(dir, repoDir string, b *types.BuildConfig) (*PlannedBuild, bool) {
	c := b.Context
	if c == "" {
		c = "."
	}
	if strings.Contains(c, "://") || strings.HasPrefix(c, "git@") {
		return nil, false
	}
	if filepath.IsAbs(c) {
		rel, err := filepath.Rel(dir, c)
		if err != nil {
			return nil, false
		}
		c = rel
	}
	c = filepath.ToSlash(filepath.Clean(c))
	if repoDir != "" && repoDir != "." && !strings.HasPrefix(c, "/") {
		c = path.Join(repoDir, c)
	}
	if c == ".." || strings.HasPrefix(c, "../") {
		return nil, false
	}
	df := b.Dockerfile
	if df == "" {
		df = "Dockerfile"
	}
	df = filepath.ToSlash(df)
	if !strings.HasPrefix(df, "/") {
		df = path.Join(c, df)
	} else if rel, err := filepath.Rel(dir, filepath.FromSlash(df)); err == nil {
		df = filepath.ToSlash(rel)
	}
	args := map[string]string{}
	for k, v := range b.Args {
		if v != nil {
			args[k] = *v
		}
	}
	if len(args) == 0 {
		args = nil
	}
	return &PlannedBuild{Dockerfile: df, Context: c, Target: strings.ToLower(strings.TrimSpace(b.Target)), Args: args}, true
}

// Plan reads a Compose file (and the small files it mounts, by name) and
// works out what importing it would make.
func Plan(ctx context.Context, file []byte, files map[string][]byte) (ImportPlan, error) {
	return PlanWith(ctx, file, files, Options{})
}

// PlanWith is Plan with options for a file from another platform.
func PlanWith(ctx context.Context, file []byte, files map[string][]byte, opt Options) (ImportPlan, error) {
	var envFiles []string
	if opt.FromRepo || opt.Pasted {
		// A file read from its repository names an env_file for local
		// work; its variables come from .env.example instead. A pasted
		// one has no file beside it to read: the variables are set in
		// Stackstead.
		var err error
		if file, envFiles, err = stripEnvFiles(file); err != nil {
			return ImportPlan{}, err
		}
	}
	if err := refuseOutsideFiles(file); err != nil {
		return ImportPlan{}, err
	}
	var typedNotes []ReportLine
	var typedVars map[string]map[string]string
	var unreadTyped map[string][]string // fields whose default cannot be read, by service (#1238)
	var tErr error
	written := file
	if file, typedNotes, typedVars, tErr = settleTyped(file); tErr != nil {
		return ImportPlan{}, tErr
	}
	if opt.StripDokploy {
		var err error
		if file, err = stripDokploy(file); err != nil {
			return ImportPlan{}, err
		}
	}
	var binds map[string]map[string]string
	if opt.BindToVolume {
		binds = bindSources(file)
	}
	dir, err := os.MkdirTemp("", "stackstead-compose-")
	if err != nil {
		return ImportPlan{}, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	main := filepath.Join(dir, "compose.yaml")
	for name, b := range files {
		clean := filepath.Clean(name)
		if filepath.IsAbs(clean) || strings.HasPrefix(clean, "..") {
			return ImportPlan{}, fmt.Errorf("%s: give files by their name next to the Compose file", name)
		}
		p := filepath.Join(dir, clean)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			return ImportPlan{}, err
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			return ImportPlan{}, err
		}
	}
	// ${VAR} references are left as written, so they can be found below.
	// A field compose-go still cannot read is left out with a note, never
	// the whole file (#1229). Each try leaves out at least one more field,
	// so the tries end; a field that is not a number, size, duration or
	// switch is never left out, and refuses the file (#1236).
	var proj *types.Project
	for {
		if err := os.WriteFile(main, file, 0o600); err != nil {
			return ImportPlan{}, err
		}
		proj, err = loader.LoadWithContext(ctx, types.ConfigDetails{WorkingDir: dir, ConfigFiles: []types.ConfigFile{{Filename: main}}, Environment: types.Mapping{}},
			func(o *loader.Options) {
				o.SkipInterpolation = true
				o.SkipInclude, o.SkipResolveEnvironment, o.SkipResolveLabels = true, true, true // never read other files (#107)
				o.Profiles = []string{"*"}
				o.SetProjectName("import", true)
			})
		if err == nil {
			break
		}
		less, notes, left, unread, ok := leaveOut(file, written, err, typedVars)
		if !ok {
			return ImportPlan{}, fmt.Errorf("this Compose file could not be read: %w", err)
		}
		file, typedNotes = less, append(typedNotes, notes...)
		for _, u := range unread {
			if unreadTyped == nil {
				unreadTyped = map[string][]string{}
			}
			unreadTyped[u[0]] = append(unreadTyped[u[0]], u[1])
		}
		for _, l := range left {
			delete(typedVars[l[0]], l[1])
		}
	}
	var p ImportPlan
	p.pasted = opt.Pasted
	p.unread = unreadTyped
	p.Project = stackName(file)
	p.lines = commandLines(written)
	p.Report = append(p.Report, typedNotes...)
	for _, n := range envFiles {
		p.note(Info, "%s: its env_file is not read; its variables are set in Stackstead.", n)
	}
	names := make([]string, 0, len(proj.Services))
	for n := range proj.Services {
		names = append(names, n)
	}
	sort.Strings(names)
	for name, nw := range proj.Networks {
		if name == "default" {
			continue
		}
		p.note(Info, "%s: dropped. Every environment has its own private network, where services reach each other by name.", nw.Name)
	}
	// `docker compose up` starts the services with no profile; a service
	// only in a profile (tests, tools) is left out, and said (#1270). One
	// that a started service depends on is kept, so the file still works.
	active := map[string]bool{}
	// What a service needs: depends_on, links and network_mode or
	// volumes_from a service (#1278).
	needsOf := func(n string) []string {
		sc := proj.Services[n]
		needs := make([]string, 0, len(sc.DependsOn)+len(sc.Links)+2)
		for dep := range sc.DependsOn {
			needs = append(needs, dep)
		}
		for _, l := range sc.Links {
			dep, _, _ := strings.Cut(l, ":")
			needs = append(needs, dep)
		}
		if dep, ok := strings.CutPrefix(sc.NetworkMode, "service:"); ok {
			needs = append(needs, dep)
		}
		for _, v := range sc.VolumesFrom {
			if !strings.HasPrefix(v, "container:") {
				dep, _, _ := strings.Cut(strings.TrimPrefix(v, "service:"), ":")
				needs = append(needs, dep)
			}
		}
		out := needs[:0]
		for _, dep := range needs {
			if _, ok := proj.Services[dep]; ok && !slices.Contains(out, dep) {
				out = append(out, dep)
			}
		}
		slices.Sort(out)
		return out
	}
	var activate func(n string)
	activate = func(n string) {
		if active[n] {
			return
		}
		active[n] = true
		for _, dep := range needsOf(n) {
			activate(dep)
		}
	}
	started := func(prs []string) bool {
		if len(prs) == 0 {
			return true
		}
		for _, pr := range prs {
			if slices.Contains(opt.Profiles, pr) || slices.Contains(opt.Profiles, "*") {
				return true
			}
		}
		return false
	}
	for _, n := range names {
		if started(proj.Services[n].Profiles) {
			activate(n)
		}
	}
	var profiled []string
	// What the plan says of a profiled service holds only if it is kept
	// (#1278): its lines are said so once its turn is over.
	ifKept, from := "", 0
	sayIfKept := func() {
		if ifKept == "" {
			return
		}
		for i := from; i < len(p.Report); i++ {
			p.Report[i].Text = "If " + ifKept + " is kept: " + p.Report[i].Text
		}
		ifKept = ""
	}
	for _, n := range names {
		sayIfKept()
		sc := proj.Services[n]
		said := n + " (" + strings.Join(sc.Profiles, ", ") + ")"
		if !active[n] && !opt.KeepProfiled {
			profiled = append(profiled, said)
			continue
		}
		if !active[n] {
			ifKept, from = n, len(p.Report)
		}
		var build *PlannedBuild
		if opt.FromRepo && sc.Build != nil {
			b, ok := repoBuild(dir, opt.RepoDir, sc.Build)
			if !ok {
				p.note(Unsupported, "%s: builds from another repository (%s). Add that repository as its own app.", n, sc.Build.Context)
				continue
			}
			build, sc.Image = b, n
		} else if img := opt.BuiltImages[n]; sc.Build != nil && img != "" {
			sc.Image = img
			p.note(Warn, "%s: builds from source on the old server; it runs the image last built there (%s), copied across. Connect its repository to build it here.", n, img)
		} else if sc.Build != nil && opt.Pasted {
			// Said by the caller, in its own words, with the rest of the read.
			p.Builds = append(p.Builds, n)
			continue
		} else if sc.Build != nil {
			p.note(Unsupported, "%s: builds its image from source. Add it with Add an app, or set its repository in Source & build.", n)
			continue
		}
		if sc.Image == "" {
			p.note(Unsupported, "%s: has no image.", n)
			continue
		}
		ps, db := planService(&p, dir, files, n, sc, binds, typedVars[n])
		if build != nil {
			ps.Image, ps.Tag, ps.Build, db = "", "", build, nil
		}
		if !active[n] {
			// Offered left out, to keep: what it needs is named, and what
			// the plan says of it holds only if it is kept (#1278).
			ps.Profiles, ps.Needs = sc.Profiles, needsOf(n)
			profiled = append(profiled, said)
		}
		if db != nil {
			p.Databases = append(p.Databases, *db)
		}
		p.Services = append(p.Services, ps)
	}
	sayIfKept()
	waitsFor(&p)
	applyBlocks(&p, file)
	settleRefs(&p, opt.Rename)
	if len(profiled) > 0 {
		todo := "Add one as its own service if you need it."
		if opt.KeepProfiled {
			todo = "Keep one below to add it."
		}
		p.note(Warn, "Left out %s: only in a profile, which `docker compose up` does not start. %s", strings.Join(profiled, ", "), todo)
	}
	return p, nil
}

// waitsFor keeps, of the services each one waits to be healthy for, those
// planned as parts: a database Stackstead runs is healthy before any part
// starts anyway, and a service left out is not there to wait for (#881).
func waitsFor(p *ImportPlan) {
	// By name in any letters: parts are named in lowercase.
	parts := map[string]bool{}
	for _, s := range p.Services {
		parts[strings.ToLower(s.Name)] = true
	}
	for _, d := range p.Databases {
		parts[strings.ToLower(d.Name)] = false
	}
	for i := range p.Services {
		s := &p.Services[i]
		var keep []string
		for _, n := range s.Settings.WaitFor {
			n = strings.ToLower(n)
			isPart, known := parts[n]
			switch {
			case isPart:
				keep = append(keep, n)
			case known:
				s.WaitsForDatabases = append(s.WaitsForDatabases, n)
				p.note(Info, "%s: waits for %s, a database Stackstead runs, which is healthy before any part starts.", s.Name, n)
			default:
				p.note(Warn, "%s: waits for %s to be healthy, which is not made as a part, so it does not wait for it.", s.Name, n)
			}
		}
		s.Settings.WaitFor = keep
		if len(keep) > 0 {
			p.note(Info, "%s: starts once %s %s healthy, when they deploy together.", s.Name, strings.Join(keep, " and "), map[bool]string{true: "is", false: "are"}[len(keep) == 1])
		}
	}
}

// notApplied says each Compose setting Stackstead accepts but does not apply,
// so nothing is dropped without a word (#589).
func notApplied(p *ImportPlan, n string, sc types.ServiceConfig) {
	say := func(what, why string) { p.note(Warn, "%s: %s is not applied; %s", n, what, why) }
	if sc.User != "" && !services.ValidUser(sc.User) {
		say("user: "+sc.User, "it is not a user name or number Stackstead can run as; set one in its Settings.")
	}
	if sc.WorkingDir != "" {
		say("working_dir: "+sc.WorkingDir, "the image's WORKDIR is used.")
	}
	if len(sc.CapAdd) > 0 {
		say("cap_add: "+strings.Join(sc.CapAdd, ", "), "apps run without extra capabilities.")
	}
	if sc.Privileged {
		say("privileged", "apps never run privileged.")
	}
	if sc.NetworkMode != "" {
		say("network_mode: "+sc.NetworkMode, "parts share their environment's network.")
	}
	if len(sc.Devices) > 0 {
		say("devices", "apps don't reach the server's devices.")
	}
	if len(sc.ExtraHosts) > 0 {
		say("extra_hosts", "add the names it needs as variables, or use the parts' own names.")
	}
	if int64(sc.ShmSize) > services.MaxShmBytes {
		say("shm_size", "the most a part may have is 16 GB; it was set to 16 GB.")
	}
	if len(sc.Tmpfs) > 0 {
		say("tmpfs", "use a volume, or the container's own /tmp.")
	}
	if len(sc.Sysctls) > 0 {
		say("sysctls", "the server's settings apply.")
	}
	if len(sc.Ulimits) > 0 {
		say("ulimits", "Docker's defaults apply.")
	}
	if sc.ReadOnly {
		say("read_only", "the container's files can be written.")
	}
}

// commandLines are the commands and entrypoints a file writes as one line
// (command: redis-server --maxmemory ${M:-512mb}), by service, as written.
// A service that extends another in the file takes that one's line, unless
// it writes its own (#1451).
func commandLines(file []byte) map[string]map[string]string {
	var doc struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	if yaml.Unmarshal(file, &doc) != nil {
		return nil
	}
	out := map[string]map[string]string{}
	for n := range doc.Services {
		for _, k := range []string{"command", "entrypoint"} {
			seen := map[string]bool{}
			for at := n; at != "" && !seen[at]; at = extended(doc.Services[at]) {
				seen[at] = true
				v, own := doc.Services[at][k]
				if !own || v == nil {
					continue
				}
				if l, ok := v.(string); ok && strings.Contains(l, "$") {
					if out[n] == nil {
						out[n] = map[string]string{}
					}
					out[n][k] = l
				}
				break
			}
		}
	}
	return out
}

// extended is the service of the same file that svc extends, "" when none.
func extended(svc map[string]any) string {
	switch x := svc["extends"].(type) {
	case string:
		return x
	case map[string]any:
		s, _ := x["service"].(string)
		return s
	}
	return ""
}

// fillsIn says whether a command's words hold a reference or $$ for
// Compose to fill in.
func fillsIn(words []string) bool {
	return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(w, "$") })
}

// planService maps one Compose service. typed is its typed values written
// with a variable, by path, as written (settleTyped).
func planService(p *ImportPlan, dir string, files map[string][]byte, n string, sc types.ServiceConfig, binds map[string]map[string]string, typed map[string]string) (PlannedService, *PlannedDatabase) {
	image, tag := splitImage(sc.Image)
	ps := PlannedService{Name: n, Image: image, Tag: tag, Settings: services.Defaults()}
	st := &ps.Settings
	switch {
	case sc.Entrypoint != nil && (len(sc.Entrypoint) == 0 || (len(sc.Entrypoint) == 1 && sc.Entrypoint[0] == "")):
		st.NoEntrypoint = true // entrypoint: "" clears the image's
	case len(sc.Entrypoint) > 0:
		st.Entrypoint = slices.Clone([]string(sc.Entrypoint))
	}
	if len(sc.Command) > 0 {
		st.Command = slices.Clone([]string(sc.Command))
	}
	// A command or entrypoint written with ${NAME} or $$ is filled in at
	// each deploy, as Compose does (#1427).
	st.FillEntrypoint, st.FillCommand = fillsIn(st.Entrypoint), fillsIn(st.Command)
	// Written as one line, Compose fills it in and then splits it into
	// words: a reference holding spaces stays whole (#1427).
	if l := p.lines[n]["entrypoint"]; st.FillEntrypoint && l != "" {
		st.EntrypointLine = l
	}
	if l := p.lines[n]["command"]; st.FillCommand && l != "" {
		st.CommandLine = l
	}
	for _, c := range []struct {
		what  string
		on    bool
		words []string
	}{{"entrypoint", st.FillEntrypoint, st.EntrypointWords()}, {"command", st.FillCommand, st.CommandWords()}} {
		if !c.on {
			continue
		}
		var uses []string
		for _, w := range c.words {
			uses = append(uses, services.Interpolate(w, unset).Uses...)
		}
		slices.Sort(uses)
		if uses = slices.Compact(uses); len(uses) > 0 {
			p.note(Info, "%s: its %s reads %s, filled in at each deploy as Compose does.", n, c.what, strings.Join(uses, ", "))
		}
	}
	// user and shm_size apply (#731, #761).
	if services.ValidUser(sc.User) {
		st.User = sc.User
	}
	if sc.ShmSize > 0 {
		st.ShmBytes = min(int64(sc.ShmSize), services.MaxShmBytes)
	}
	notApplied(p, n, sc)
	// Variables: references become required; literal values are kept.
	keys := make([]string, 0, len(sc.Environment))
	for k := range sc.Environment {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := sc.Environment[k]
		if v == nil {
			st.RequiredVars = append(st.RequiredVars, k)
			continue
		}
		// A bare $NAME and $$ are read as Compose reads them, by writing
		// them in the form a deploy reads (#1691). Typed values never are.
		if out, refs, ok := variables.ComposeToDeploy(*v); ok {
			v = &out
			if !refs {
				// Nothing to fill in: the text Compose gives, even if it
				// reads like a reference ($${NAME} is the text ${NAME}).
				ps.Vars = append(ps.Vars, PlannedVar{Name: k, Value: out, Secret: variables.LooksSecret(k)})
				continue
			}
		} else {
			p.note(Warn, "%s: %s has a $ right before a reference, which Compose reads in a way Stackstead cannot; check the value after the import.", n, k)
		}
		// ${NAME:-default} is optional, ${NAME} and ${NAME:?message} are
		// required (#745): the same reading a deploy uses.
		// A value that refers only to itself (X: ${X:-default}) has nothing
		// to fill in: it becomes the default, a plain value to see and change
		// (#1086).
		if plain, ok := variables.SelfDefault(k, *v); ok {
			// An empty default (X: ${X:-}) only says "from outside, or
			// nothing": saved as the part's own empty value, it would win
			// over the shared value set later for every part, and the part
			// would run with it empty (#2016: plantnimals' release step saw
			// BOOTSTRAP_OWNER_EMAIL unset). It stays a reference to itself
			// instead, which a deploy reads from the value set for every
			// part, or as empty.
			if plain == "" {
				ps.Vars = append(ps.Vars, PlannedVar{Name: k, Value: *v, Expand: true, Secret: variables.LooksSecret(k)})
				continue
			}
			ps.Vars = append(ps.Vars, PlannedVar{Name: k, Value: plain, Secret: variables.LooksSecret(k)})
			if strings.Contains(plain, "localhost") || strings.Contains(plain, "127.0.0.1") {
				p.note(Warn, "%s: %s defaults to an address on the same machine; set it to the app's public address.", n, k)
			}
			continue
		}
		required, optional := variables.References(*v)
		if len(required)+len(optional) > 0 {
			// An address Stackstead may set (PUBLIC_URL, STACKSTEAD_URL_<PART>,
			// the panel's) waits for the whole plan: settleRefs decides then,
			// knowing which parts have an address, whether it is one to set,
			// and says who sets each name (#1688, #1689).
			for _, r := range required {
				if !mayBeOurs(r) {
					st.RequiredVars = append(st.RequiredVars, r)
				}
			}
			// Kept as a reference: the value is filled in at deploy, so the
			// app gets the variable under the name it reads.
			ps.Vars = append(ps.Vars, PlannedVar{Name: k, Value: *v, Expand: true, Secret: variables.LooksSecret(k)})
			p.refLines = append(p.refLines, refLine{part: n, at: len(p.Report), required: required, optional: optional})
			p.note(Info, "%s: %s gets its value from %s.", n, k, refMark(len(p.refLines)-1))
			continue
		}
		ps.Vars = append(ps.Vars, PlannedVar{Name: k, Value: *v, Secret: variables.LooksSecret(k)})
	}
	if len(sc.EnvFiles) > 0 {
		p.note(Warn, "%s: reads an env file; set those variables in Stackstead instead.", n)
	}
	// A typed value whose variable it cannot do without (mem_limit: ${X})
	// makes X required, as Compose refuses to start without it (#1236).
	for _, e := range typed {
		st.RequiredVars = append(st.RequiredVars, services.Interpolate(e, unset).Needs...)
	}
	slices.Sort(st.RequiredVars)
	st.RequiredVars = slices.Compact(st.RequiredVars)
	for _, name := range st.RequiredVars {
		kind := secretKind(name)
		if kind == "" || slices.ContainsFunc(p.Secrets, func(s PlannedSecret) bool { return s.Name == name }) {
			continue
		}
		p.Secrets = append(p.Secrets, PlannedSecret{Name: name, Kind: kind})
		p.note(Info, "%s: %s is a secret the file asks for; Stackstead makes it on import, so you don't have to.", n, name)
	}
	// Volumes: named volumes are kept (shared by name in the environment);
	// a pasted file becomes a file variable.
	folders := 0
	for _, v := range sc.Volumes {
		switch v.Type {
		case types.VolumeTypeVolume:
			if v.Source == "" {
				p.note(Warn, "%s: %s is an unnamed volume; it was given the name %s-data so its data is kept.", n, v.Target, n)
				v.Source = n + "-data"
			}
			st.Volumes = append(st.Volumes, services.Volume{Name: strings.ToLower(v.Source), Path: v.Target, ReadOnly: v.ReadOnly})
		case types.VolumeTypeBind:
			rel, err := filepath.Rel(dir, v.Source)
			if b, ok := files[filepath.ToSlash(rel)]; err == nil && ok {
				ps.Vars = append(ps.Vars, PlannedVar{Name: fileVarName(v.Target), Value: string(b), AsFile: v.Target})
				continue
			}
			if binds != nil {
				folders++
				name := fmt.Sprintf("%s-%d", strings.ToLower(n), folders)
				src := binds[n][v.Target]
				if src == "" {
					src = filepath.ToSlash(rel)
				}
				st.Volumes = append(st.Volumes, services.Volume{Name: name, Path: v.Target, ReadOnly: v.ReadOnly})
				if p.BindSources == nil {
					p.BindSources = map[string]string{}
				}
				p.BindSources[name] = src
				p.note(Info, "%s: the folder %s becomes the volume %s, its files copied; the path inside stays %s.", n, src, name, v.Target)
				continue
			}
			// A file beside a pasted Compose file is asked for, never read from
			// the server's disk: only what is beside it, and named like a file.
			// Anything outside it (the Docker socket, /srv/data) is refused
			// below, as for every import.
			if p.pasted && err == nil && beside(rel) {
				if !slices.ContainsFunc(p.NeedFiles, func(f NeedFile) bool { return f.Service == n && f.Path == filepath.ToSlash(rel) }) {
					p.NeedFiles = append(p.NeedFiles, NeedFile{Service: n, Path: filepath.ToSlash(rel), Target: v.Target})
				}
				continue
			}
			p.note(Unsupported, "%s: mounts %s from the server's disk at %s. Paste the file with the import, or use a named volume.", n, filepath.ToSlash(rel), v.Target)
		default:
			p.note(Unsupported, "%s: a %s mount at %s is not supported.", n, v.Type, v.Target)
		}
	}
	// Ports: the first TCP one is the app's own port, served through the web
	// proxy. A file that only exposes its port (Dokploy's, Traefik's) gives
	// it with expose (#590).
	if len(sc.Ports) == 0 && len(sc.Expose) > 0 {
		var n0 int
		if _, err := fmt.Sscan(strings.SplitN(sc.Expose[0], "/", 2)[0], &n0); err == nil && n0 > 0 {
			st.Port = n0
		}
	}
	webSet := false
	for _, port := range sc.Ports {
		if !webSet && port.Protocol != "udp" {
			webSet = true
			st.Port = int(port.Target)
			if port.Published != "" {
				p.note(Info, "%s: port %d is served at its web address (HTTPS) instead of a raw port %s.", n, port.Target, port.Published)
			}
			continue
		}
		if port.Published == "" {
			continue
		}
		var host int
		_, _ = fmt.Sscan(port.Published, &host)
		st.Ports = append(st.Ports, services.Port{Host: host, Container: int(port.Target), Proto: port.Protocol})
		p.note(Warn, "%s: port %s is published on the server and open to the internet.", n, port.Published)
	}
	if hc := sc.HealthCheck; hc != nil {
		switch {
		case hc.Disable:
			st.Health = services.Health{Kind: "stays-up"}
		case len(hc.Test) > 1 && (hc.Test[0] == "CMD" || hc.Test[0] == "CMD-SHELL"):
			cmd := slices.Clone([]string(hc.Test[1:]))
			if hc.Test[0] == "CMD-SHELL" {
				cmd = []string{"sh", "-c", strings.Join(hc.Test[1:], " ")}
			}
			st.Health = services.Health{Kind: "exec", Command: cmd, Timeout: services.Duration{Duration: healthWindow(hc)}}
		}
	}
	if sc.StopGracePeriod != nil {
		st.StopGrace = services.Duration{Duration: time.Duration(*sc.StopGracePeriod)}
	}
	if d := sc.Deploy; d != nil {
		if d.Replicas != nil {
			st.Replicas = *d.Replicas
		}
		if lim := d.Resources.Limits; lim != nil {
			st.CPU = cores(float32(lim.NanoCPUs))
			st.MemoryBytes = int64(lim.MemoryBytes)
		}
	}
	// mem_limit and cpus are the same limits, written the older way: they
	// apply when deploy: does not set them (#1236).
	limits := sc.Deploy != nil && sc.Deploy.Resources.Limits != nil
	if st.MemoryBytes == 0 && sc.MemLimit > 0 && (!limits || sc.Deploy.Resources.Limits.MemoryBytes == 0) && typed["deploy.resources.limits.memory"] == "" {
		st.MemoryBytes = int64(sc.MemLimit)
	}
	if st.CPU == 0 && sc.CPUS > 0 && (!limits || sc.Deploy.Resources.Limits.NanoCPUs == 0) && typed["deploy.resources.limits.cpus"] == "" {
		st.CPU = cores(sc.CPUS)
	}
	fromVars(p, n, sc, st, typed)
	var unordered []string
	for dep, c := range sc.DependsOn {
		ps.DependsOn = append(ps.DependsOn, dep)
		// condition: service_healthy starts it once dep is healthy (#881).
		if c.Condition == types.ServiceConditionHealthy {
			st.WaitFor = append(st.WaitFor, strings.ToLower(dep)) // part names are lowercase
		} else {
			unordered = append(unordered, dep)
		}
	}
	sort.Strings(ps.DependsOn)
	sort.Strings(st.WaitFor)
	sort.Strings(unordered)
	if len(unordered) > 0 {
		p.note(Info, "%s: depends_on (%s) does not order starts here; all services start together and apps should retry their connections.", n, strings.Join(unordered, ", "))
	}
	if len(sc.Labels) > 0 {
		kinds := "labels"
		for k := range sc.Labels {
			if strings.HasPrefix(k, "traefik.") {
				kinds = "traefik labels"
			}
		}
		p.note(Info, "%s: %s were dropped; set its web address in Domains.", n, kinds)
	}
	if len(sc.Secrets) > 0 || len(sc.Configs) > 0 {
		p.note(Unsupported, "%s: Compose secrets and configs are not carried over; set them as variables (mounted as files if needed).", n)
	}
	if sc.Restart == "no" {
		p.note(Info, "%s: restart: no is ignored; Stackstead restarts services that stop.", n)
	}
	var db *PlannedDatabase
	switch image {
	case "postgres", "pgvector/pgvector":
		v := strings.TrimPrefix(strings.SplitN(tag, ".", 2)[0], "pg")
		db = &PlannedDatabase{Name: n, Engine: "postgres", Version: strings.SplitN(v, "-", 2)[0]}
	case "redis":
		db = &PlannedDatabase{Name: n, Engine: "redis", Version: strings.SplitN(strings.SplitN(tag, ".", 2)[0], "-", 2)[0]}
	case "valkey/valkey": // Valkey, Redis's open fork (#864)
		// The Valkey Stackstead runs that reads this image's data, so a
		// managed choice never fails on a version it does not run.
		db = &PlannedDatabase{Name: n, Engine: "valkey", Version: proto.ValkeyVersion(tag)}
		if was := strings.SplitN(strings.SplitN(tag, ".", 2)[0], "-", 2)[0]; was != db.Version {
			p.note(Info, "%s: valkey/valkey:%s becomes Valkey %s if Stackstead runs it.", n, tag, db.Version)
		}
	case "mariadb", "mysql":
		db = plannedMySQL(p, n, image, tag, ps)
	case "clickhouse/clickhouse-server", "yandex/clickhouse-server": // #715
		// The line Stackstead runs that reads this image's data: a newer
		// server reads an older one's, never the other way.
		db = &PlannedDatabase{Name: n, Engine: proto.EngineClickHouse, Version: proto.ClickHouseVersion(tag)}
		if !strings.HasPrefix(tag, db.Version) {
			p.note(Info, "%s: %s:%s becomes ClickHouse %s if Stackstead runs it.", n, image, tag, db.Version)
		}
	}
	if err := st.Check(); err != nil {
		p.note(Warn, "%s: %s", n, err.Error())
	}
	return ps, db
}

// beside says whether rel, a path relative to a Compose file's folder, names
// a file inside that folder: it does not climb out of it, and its last part
// has an extension (a folder such as ./data is not a file to paste).
func beside(rel string) bool {
	rel = filepath.ToSlash(rel)
	if rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || path.IsAbs(rel) {
		return false
	}
	return path.Ext(rel) != ""
}

// stackName is the file's top-level name:, read loosely, or "".
func stackName(file []byte) string {
	var doc struct {
		Name string `yaml:"name"`
	}
	if yaml.Unmarshal(file, &doc) != nil || strings.Contains(doc.Name, "$") {
		return ""
	}
	return strings.ToLower(strings.TrimSpace(doc.Name))
}

// plannedMySQL offers a MariaDB or MySQL service as a database Stackstead
// runs, on the line it is on or the oldest above it: never down a version
// (decision 0020 section 7). One newer than every line stays an app.
func plannedMySQL(p *ImportPlan, n, image, tag string, ps PlannedService) *PlannedDatabase {
	engine := proto.EngineMariaDB
	if image == "mysql" {
		engine = proto.EngineMySQL
	}
	name := databases.EngineName(engine)
	db := &PlannedDatabase{Name: n, Engine: engine}
	for _, v := range ps.Settings.Volumes {
		if v.Path == "/var/lib/mysql" {
			db.DataVolume = v.Name
		}
	}
	for _, v := range ps.Vars {
		if v.Name == "MARIADB_DATABASE" || v.Name == "MYSQL_DATABASE" {
			db.Database = v.Value
		}
	}
	version := strings.SplitN(tag, "-", 2)[0]
	line, ok := databases.MySQLLine(engine, version)
	switch {
	case ok:
		db.Version = line
		if !strings.HasPrefix(version+".", line+".") {
			p.note(Info, "%s: %s:%s becomes %s %s if Stackstead runs it: its data, if it has any, moves by a dump into the line at or above its own, never down.", n, image, tag, name, line)
		}
	case databases.MySQLVersionKnown(version):
		newest := proto.MySQLVersionsOf(engine)[0]
		p.note(Info, "%s: runs %s %s, newer than Stackstead offers (%s). It stays an app.", n, name, version, newest)
		return nil
	default:
		db.Moving = true
		db.Version = databases.MySQLNewest(engine)
		p.note(Info, "%s: %s:%s names no version. Run by Stackstead it gets %s %s if it has no data on the server yet; if it has, the version its data last ran on decides, and one newer than Stackstead offers stays where it is.", n, image, tag, name, db.Version)
	}
	return db
}

// fileVarName names the variable that holds a mounted file.
func fileVarName(target string) string {
	base := strings.ToUpper(filepath.Base(target))
	base = regexp.MustCompile(`[^A-Z0-9]+`).ReplaceAllString(base, "_")
	return "FILE_" + strings.Trim(base, "_")
}

// Difference is what re-importing a file would change.
type Difference struct {
	Added   []PlannedService `json:"added"`
	Changed []PlannedService `json:"changed"`
	Removed []string         `json:"removed"` // only reported; nothing is deleted
}

// Diff compares an earlier plan with a new one, service by service.
func Diff(before, after ImportPlan) Difference {
	var d Difference
	old := map[string]PlannedService{}
	for _, s := range before.Services {
		old[s.Name] = s
	}
	for _, s := range after.Services {
		o, ok := old[s.Name]
		switch {
		case !ok:
			d.Added = append(d.Added, s)
		case !same(o, s):
			d.Changed = append(d.Changed, s)
		}
		delete(old, s.Name)
	}
	for n := range old {
		d.Removed = append(d.Removed, n)
	}
	sort.Strings(d.Removed)
	return d
}

func same(a, b PlannedService) bool {
	return fmt.Sprintf("%v|%v|%+v|%+v", a.Image, a.Tag, a.Settings, a.Vars) == fmt.Sprintf("%v|%v|%+v|%+v", b.Image, b.Tag, b.Settings, b.Vars)
}

// topKeys and serviceKeys are the Compose keys an import accepts. Anything
// else is refused, so a key that makes the loader read a file (env_file,
// label_file, include, extends from another file, and any added later) never
// reaches it (#107).
var topKeys = map[string]bool{"version": true, "name": true, "services": true, "networks": true, "volumes": true, "secrets": true, "configs": true}

var serviceKeys = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`annotations attach blkio_config build cap_add cap_drop cgroup cgroup_parent
		command configs container_name cpu_count cpu_percent cpu_period cpu_quota cpu_rt_period cpu_rt_runtime
		cpu_shares cpus cpuset depends_on deploy develop device_cgroup_rules devices dns dns_opt dns_search
		domainname entrypoint environment expose extends external_links extra_hosts gpus group_add healthcheck
		hostname image init ipc isolation labels links logging mac_address mem_limit mem_reservation
		mem_swappiness memswap_limit network_mode networks oom_kill_disable oom_score_adj pid pids_limit
		platform ports post_start pre_stop privileged profiles pull_policy read_only restart runtime scale
		security_opt shm_size stdin_open stop_grace_period stop_signal storage_opt sysctls tmpfs tty ulimits
		user userns_mode uts volumes volumes_from working_dir`) {
		serviceKeys[k] = true
	}
}

// refuseOutsideFiles reads the file as plain YAML, touching no file, and
// refuses anything that could make the Compose loader read other files:
// more than one document, keys it does not know, and env_file, label_file,
// include or extends from another file (#107). Pasted files are mounted as
// variables instead.
func refuseOutsideFiles(file []byte) error {
	dec := yaml.NewDecoder(bytes.NewReader(file))
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil {
		return fmt.Errorf("this is not a Compose file: %w", err)
	}
	var more any
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		return errors.New("several YAML documents in one file are not supported: paste one Compose file with all its services")
	}
	for _, k := range sortedKeys(doc) {
		switch {
		case k == "include":
			return errors.New("include is not supported: paste one Compose file with all its services")
		case strings.HasPrefix(k, "x-"), topKeys[k]:
		default:
			return fmt.Errorf("%s is not supported in an import", k)
		}
	}
	services, _ := doc["services"].(map[string]any)
	for _, n := range sortedKeys(services) {
		svc, _ := services[n].(map[string]any)
		for _, k := range sortedKeys(svc) {
			switch {
			case k == "env_file":
				return fmt.Errorf("%s: env_file is not supported; set those variables in Stackstead after the import", n)
			case k == "label_file":
				return fmt.Errorf("%s: label_file is not supported; set labels in the file itself", n)
			case k == "extends":
				if ext, ok := svc[k].(map[string]any); ok {
					if _, fromFile := ext["file"]; fromFile {
						return fmt.Errorf("%s: extends from another file is not supported; paste one Compose file with all its services", n)
					}
				}
			case strings.HasPrefix(k, "x-"), serviceKeys[k]:
			default:
				return fmt.Errorf("%s: %s is not supported in an import", n, k)
			}
		}
	}
	return nil
}

func sortedKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// dokployNetwork is the network Dokploy puts every service on.
const dokployNetwork = "dokploy-network"

// stripDokploy removes Dokploy's network and proxy labels from a file.
// stripEnvFiles removes env_file from every service, naming those that had one.
func stripEnvFiles(file []byte) ([]byte, []string, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(file, &doc); err != nil {
		return nil, nil, fmt.Errorf("this is not a Compose file: %w", err)
	}
	var had []string
	svcs, _ := doc["services"].(map[string]any)
	for _, n := range sortedKeys(svcs) {
		if svc, ok := svcs[n].(map[string]any); ok {
			if _, ok := svc["env_file"]; ok {
				delete(svc, "env_file")
				had = append(had, n)
			}
		}
	}
	if len(had) == 0 {
		return file, nil, nil
	}
	out, err := yaml.Marshal(doc)
	return out, had, err
}

// keepTraefikPort keeps the app's port from a Traefik label
// (traefik.http.services.<name>.loadbalancer.server.port) as expose, when the
// service names no port otherwise: the labels go, the port must not (#590).
func keepTraefikPort(svc map[string]any) {
	if svc["ports"] != nil || svc["expose"] != nil {
		return
	}
	port := ""
	match := func(k, v string) {
		if strings.HasPrefix(k, "traefik.http.services.") && strings.HasSuffix(k, ".loadbalancer.server.port") && port == "" {
			port = strings.TrimSpace(v)
		}
	}
	switch labels := svc["labels"].(type) {
	case []any:
		for _, x := range labels {
			if l, ok := x.(string); ok {
				k, v, _ := strings.Cut(l, "=")
				match(k, v)
			}
		}
	case map[string]any:
		for k, v := range labels {
			match(k, fmt.Sprint(v))
		}
	}
	if port != "" {
		svc["expose"] = []any{port}
	}
}

func stripDokploy(file []byte) ([]byte, error) {
	var doc map[string]any
	if err := yaml.Unmarshal(file, &doc); err != nil {
		return nil, fmt.Errorf("this is not a Compose file: %w", err)
	}
	if nets, ok := doc["networks"].(map[string]any); ok {
		delete(nets, dokployNetwork)
		if len(nets) == 0 {
			delete(doc, "networks")
		}
	}
	svcs, _ := doc["services"].(map[string]any)
	for _, raw := range svcs {
		svc, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		switch nets := svc["networks"].(type) {
		case []any:
			nets = slices.DeleteFunc(nets, func(x any) bool { return x == dokployNetwork })
			svc["networks"] = nets
			if len(nets) == 0 {
				delete(svc, "networks")
			}
		case map[string]any:
			delete(nets, dokployNetwork)
			if len(nets) == 0 {
				delete(svc, "networks")
			}
		}
		keepTraefikPort(svc)
		switch labels := svc["labels"].(type) {
		case []any:
			labels = slices.DeleteFunc(labels, func(x any) bool { l, _ := x.(string); return strings.HasPrefix(l, "traefik.") })
			svc["labels"] = labels
			if len(labels) == 0 {
				delete(svc, "labels")
			}
		case map[string]any:
			for k := range labels {
				if strings.HasPrefix(k, "traefik.") {
					delete(labels, k)
				}
			}
			if len(labels) == 0 {
				delete(svc, "labels")
			}
		}
	}
	return yaml.Marshal(doc)
}

// bindSources reads each service's folder mounts as the file writes them:
// service -> path inside the container -> folder on the server. The Compose
// loader would turn a relative folder into one under its own temporary
// directory.
func bindSources(file []byte) map[string]map[string]string {
	var doc struct {
		Services map[string]struct {
			Volumes []any `yaml:"volumes"`
		} `yaml:"services"`
	}
	out := map[string]map[string]string{}
	if yaml.Unmarshal(file, &doc) != nil {
		return out
	}
	for n, svc := range doc.Services {
		m := map[string]string{}
		for _, v := range svc.Volumes {
			switch v := v.(type) {
			case string:
				parts := strings.Split(v, ":")
				if len(parts) >= 2 && (strings.HasPrefix(parts[0], ".") || strings.HasPrefix(parts[0], "/") || strings.HasPrefix(parts[0], "~")) {
					m[parts[1]] = parts[0]
				}
			case map[string]any:
				if t, _ := v["type"].(string); t == "bind" {
					src, _ := v["source"].(string)
					target, _ := v["target"].(string)
					m[target] = src
				}
			}
		}
		out[n] = m
	}
	return out
}

// fromVars keeps each setting the file writes with a variable as written, so
// it is read from the variable at each deploy and changing the variable
// changes it (#1236); the setting holds its value with no variable set. A
// variable a typed value cannot do without is required, as Compose refuses
// to start without it.
func fromVars(p *ImportPlan, n string, sc types.ServiceConfig, st *services.Settings, typed map[string]string) {
	if len(typed) == 0 {
		return
	}
	paths := make([]string, 0, len(typed))
	for path := range typed {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	applied := map[string]bool{}
	set := func(key, path string) {
		if e, ok := typed[path]; ok {
			if st.FromVars == nil {
				st.FromVars = map[string]string{}
			}
			st.FromVars[key] = e
			applied[path] = true
		}
	}
	set(services.FromShm, "shm_size")
	set(services.FromStopGrace, "stop_grace_period")
	set(services.FromReplicas, "deploy.replicas")
	if _, ok := typed["deploy.resources.limits.memory"]; ok || (sc.Deploy != nil && sc.Deploy.Resources.Limits != nil && sc.Deploy.Resources.Limits.MemoryBytes > 0) {
		set(services.FromMemory, "deploy.resources.limits.memory")
	} else {
		set(services.FromMemory, "mem_limit")
	}
	if _, ok := typed["deploy.resources.limits.cpus"]; ok || (sc.Deploy != nil && sc.Deploy.Resources.Limits != nil && sc.Deploy.Resources.Limits.NanoCPUs > 0) {
		set(services.FromCPU, "deploy.resources.limits.cpus")
	} else {
		set(services.FromCPU, "cpus")
	}
	// The health check's window is worked out from its four timings, so
	// when one is written with a variable all four are kept, as written.
	if hc := sc.HealthCheck; hc != nil && st.Health.Kind == "exec" {
		health := map[string]string{"interval": services.FromInterval, "timeout": services.FromTimeout, "start_period": services.FromStartPeriod, "retries": services.FromRetries}
		withVar := false
		for f := range health {
			_, ok := typed["healthcheck."+f]
			withVar = withVar || ok
		}
		if withVar {
			literal := map[string]string{}
			if hc.Interval != nil {
				literal["interval"] = time.Duration(*hc.Interval).String()
			}
			if hc.Timeout != nil {
				literal["timeout"] = time.Duration(*hc.Timeout).String()
			}
			if hc.StartPeriod != nil {
				literal["start_period"] = time.Duration(*hc.StartPeriod).String()
			}
			if hc.Retries != nil {
				literal["retries"] = strconv.FormatUint(*hc.Retries, 10)
			}
			for f, key := range health {
				if _, ok := typed["healthcheck."+f]; ok {
					set(key, "healthcheck."+f)
				} else if v, ok := literal[f]; ok {
					if st.FromVars == nil {
						st.FromVars = map[string]string{}
					}
					st.FromVars[key] = v
				}
			}
		}
	}
	// A field whose default cannot be read is read from its variable at
	// each deploy when a setting takes it; otherwise it is left out.
	for _, path := range p.unread[n] {
		e := typed[path]
		if applied[path] {
			p.note(Warn, "%s: %s is written as %s, whose default cannot be used; it is read from %s at each deploy, which waits until that is a value it can use.",
				n, path, quoted(e), strings.Join(varNames(e), " or "))
		} else {
			p.note(Warn, "%s: %s is written as %s, which could not be read; it was left out.", n, path, quoted(e))
		}
	}
	// Say which variable each one reads, with its value until it is set.
	for _, path := range paths {
		r := services.Interpolate(typed[path], unset)
		if !applied[path] || len(r.Needs) > 0 || strings.TrimSpace(r.Value) == "" || len(r.Uses) == 0 || slices.Contains(p.unread[n], path) {
			continue
		}
		p.note(Info, "%s: %s takes its value from %s when you set it in Stackstead; until then it is %s.", n, path, strings.Join(r.Uses, " or "), strings.TrimSpace(r.Value))
	}
}
