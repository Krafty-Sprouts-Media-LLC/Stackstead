// Package importer moves a Dokploy project into Stackstead (Phase 6 design).
// This file is the mapping: from what Dokploy has to what Stackstead makes,
// each item with a grade and a plain note (design sections 5a and 6). It is
// pure: it reads what was fetched and decides; nothing here talks to Dokploy
// or changes anything.
package importer

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
)

// Grade says how an item comes over.
type Grade string

// The four grades, in the words on screen.
const (
	Comes Grade = "comes" // Comes over
	Note  Grade = "note"  // With a note
	Step  Grade = "step"  // Data needs a step
	Stays Grade = "stays" // Stays behind
)

// Stackstead's offered versions (internal/databases).
const (
	oldestPostgres = 16
	newestPostgres = 18
	redisVersion   = "8"
)

// DB is a Dokploy database with its engine.
type DB struct {
	Engine string // postgres, mysql, mariadb, mongo, redis, libsql
	dokploy.Database
}

// Details is everything fetched for one Dokploy project, by Dokploy id.
type Details struct {
	Apps         map[string]dokploy.Application
	Composes     map[string]dokploy.Compose
	ComposeFiles map[string]string // compose id -> the file Dokploy deploys
	DBs          map[string]DB
	Schedules    map[string][]dokploy.Schedule // service id -> its schedules
	HostVolumes  map[string]int64              // volume name -> bytes, from the survey (Task 7); nil before it
}

// Item is one thing found in Dokploy and what it becomes.
type Item struct {
	Key             string // unique in the report: "<kind>:<dokploy id or name>"
	Kind            string // application, compose, postgres, redis, mysql, mariadb, mongo, libsql, volume, bind, file, domain-extras, variable, schedule, backups
	Name            string
	DokployID       string
	DokployEnvID    string
	DokployServerID string // "" for Dokploy's main server
	Grade           Grade
	Note            string
	Becomes         Becomes
	SizeBytes       int64
}

// Becomes is what an item turns into in Stackstead.
type Becomes struct {
	Kind          string // app, database, compose, scheduled, volume, file, none
	Name          string
	Alias         string // the Dokploy name it keeps answering to on the network
	Image, Tag    string
	FromLastBuild bool   // runs the image Dokploy last built, copied across
	Repo          string // owner/name on GitHub, when it builds from there
	Builder       string // dockerfile or railpack
	Dockerfile    string
	Branch        string
	Engine        string // database engine, for a managed database
	Version       string
	Extensions    []string
	User, DBName  string
	Password      string // carried sealed; never shown
	Port          int
	Domains       []DomainPlan
	Volumes       []VolumePlan
	Files         []FilePlan
	Vars          []Var
	Replicas      int
	MemoryBytes   int64
	CPU           float64
	WatchPaths    []string
	Command       string
	Schedule      string // UTC cron, for a scheduled service
	Of            string // for a schedule: the Dokploy id of the service it runs in
	Part          string // and, in a Compose stack, the stack's service it runs in
	Off           bool   // a schedule turned off on Dokploy
	ComposeFile   string
	ComposeType   string // docker-compose or stack
}

// DomainPlan is one address of a service.
type DomainPlan struct {
	Host  string
	Path  string
	HTTPS bool
}

// VolumePlan is a volume of the new service and where its data comes from.
type VolumePlan struct {
	Name      string // the new volume's name
	MountPath string
	FromName  string // a Dokploy volume, or
	FromHost  string // a folder on the Dokploy server (a bind mount)
}

// FilePlan is a file mount, from its content.
type FilePlan struct {
	Path    string
	Content string
}

// EnvPlan is a Dokploy environment and the Stackstead environment it becomes.
type EnvPlan struct {
	DokployEnvID string
	Name         string
	Branch       string
	// Default is Dokploy's default environment, which becomes the app's
	// production copy (#1306).
	Default bool
}

// Report is the whole mapping of one project.
type Report struct {
	Items        []Item
	Environments []EnvPlan
}

// Map works out what every item of a Dokploy project becomes.
func Map(p dokploy.Project, d Details) (Report, error) {
	var r Report
	mounted := map[string]bool{}
	appNames := map[string]bool{}
	dbHosts := databaseHosts(p, d)
	for _, env := range p.Environments {
		branch := majorityBranch(env, d.Apps)
		r.Environments = append(r.Environments, EnvPlan{DokployEnvID: env.EnvironmentID, Name: env.Name, Branch: branch, Default: env.IsDefault})
		for _, ref := range env.Applications {
			a, ok := d.Apps[ref.ID]
			if !ok {
				continue
			}
			appNames[a.AppName] = true
			items := mapApp(p, env, a, branch)
			var texts []string
			for _, v := range items[0].Becomes.Vars {
				texts = append(texts, v.Value)
			}
			noteOtherEnvDatabases(&items[0], dbHosts, env.EnvironmentID, texts)
			r.Items = append(r.Items, items...)
			for _, m := range a.Mounts {
				mounted[m.VolumeName] = true
			}
			r.Items = append(r.Items, mapSchedules(env, a.ApplicationID, a.Name, d.Schedules[a.ApplicationID])...)
		}
		for _, ref := range env.Compose {
			c, ok := d.Composes[ref.ID]
			if !ok {
				continue
			}
			appNames[c.AppName] = true
			ci := mapCompose(p, env, c, d.ComposeFiles[c.ComposeID])
			noteOtherEnvDatabases(&ci, dbHosts, env.EnvironmentID, []string{c.Env, d.ComposeFiles[c.ComposeID]})
			r.Items = append(r.Items, ci)
			for _, m := range c.Mounts {
				mounted[m.VolumeName] = true
			}
			r.Items = append(r.Items, mapSchedules(env, c.ComposeID, c.Name, d.Schedules[c.ComposeID])...)
		}
		for _, refs := range [][]dokploy.ServiceRef{env.Postgres, env.Redis, env.Mysql, env.Mariadb, env.Mongo, env.Libsql} {
			for _, ref := range refs {
				db, ok := d.DBs[ref.ID]
				if !ok {
					continue
				}
				appNames[db.AppName] = true
				r.Items = append(r.Items, mapDB(env, db))
				for _, m := range db.Mounts {
					mounted[m.VolumeName] = true
				}
			}
		}
	}
	r.Items = append(r.Items, unusedVolumes(d.HostVolumes, mounted, appNames)...)
	// A volume two services share is one item.
	seen := map[string]bool{}
	r.Items = slices.DeleteFunc(r.Items, func(it Item) bool {
		dup := seen[it.Key]
		seen[it.Key] = true
		return dup
	})
	if len(d.DBs) > 0 || len(d.Apps) > 0 || len(d.Composes) > 0 {
		r.Items = append(r.Items, Item{Key: "dokploy-backups", Kind: "backups", Name: "Dokploy's backups and volume backups", Grade: Stays,
			Note: "Dokploy's own backup schedules are not copied. Choose the Stackstead backup policy each service should follow."})
	}
	return r, nil
}

// dbHost is a Dokploy database seen from other environments.
type dbHost struct{ envID, name string }

// databaseHosts lists every database of the project by the name its
// neighbours reach it by on Dokploy (its appName).
func databaseHosts(p dokploy.Project, d Details) map[string]dbHost {
	out := map[string]dbHost{}
	for _, env := range p.Environments {
		for _, refs := range [][]dokploy.ServiceRef{env.Postgres, env.Redis, env.Mysql, env.Mariadb, env.Mongo, env.Libsql} {
			for _, ref := range refs {
				if db, ok := d.DBs[ref.ID]; ok && db.AppName != "" {
					out[db.AppName] = dbHost{envID: env.EnvironmentID, name: db.Name}
				}
			}
		}
	}
	return out
}

// noteOtherEnvDatabases grades an item "With a note" when its variables (or
// file) reach a database of another environment by name. On Dokploy every
// service shares one network, so that works there; here each environment has
// its own network and the name stops answering (#330). Only the database's
// and the variables' names are said, never a value.
func noteOtherEnvDatabases(it *Item, hosts map[string]dbHost, envID string, texts []string) {
	var found []string
	for host, db := range hosts {
		if db.envID == envID || !slices.ContainsFunc(texts, func(t string) bool { return mentionsHost(t, host) }) {
			continue
		}
		found = append(found, db.name)
	}
	if len(found) == 0 {
		return
	}
	slices.Sort(found)
	note := "It uses the database " + strings.Join(found, ", ") + ", which is in another Dokploy environment. Dokploy puts every service on one network, but Stackstead gives each environment its own, so after the move it cannot reach that database by name. Move the database into this environment, or point the app at it by address."
	if it.Grade == Comes {
		it.Grade = Note
	}
	it.Note = strings.TrimSpace(it.Note + " " + note)
}

// mentionsHost reports whether text names host as a whole name, not as part
// of a longer one.
func mentionsHost(text, host string) bool {
	for i := 0; ; {
		j := strings.Index(text[i:], host)
		if j < 0 {
			return false
		}
		start, end := i+j, i+j+len(host)
		if (start == 0 || !nameChar(text[start-1])) && (end == len(text) || !nameChar(text[end])) {
			return true
		}
		i = end
	}
}

func nameChar(c byte) bool {
	return c == '-' || c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// majorityBranch is the branch most of an environment's GitHub apps build
// from (ties: the alphabetically first), or "" when none builds from GitHub.
func majorityBranch(env dokploy.Environment, apps map[string]dokploy.Application) string {
	count := map[string]int{}
	for _, ref := range env.Applications {
		if a, ok := apps[ref.ID]; ok && buildsHere(a) {
			count[a.Branch]++
		}
	}
	best, n := "", 0
	for b, c := range count {
		if c > n || (c == n && b < best) {
			best, n = b, c
		}
	}
	return best
}

// buildsHere reports whether Stackstead can build the app from its source
// the way Dokploy does: GitHub with a Dockerfile or Railpack.
func buildsHere(a dokploy.Application) bool {
	return a.SourceType == "github" && (a.BuildType == "dockerfile" || a.BuildType == "railpack")
}

func appBase(env dokploy.Environment, kind, id, name string) Item {
	return Item{Key: kind + ":" + id, Kind: kind, Name: name, DokployID: id, DokployEnvID: env.EnvironmentID}
}

func serverOf(id *string) string {
	if id == nil {
		return ""
	}
	return *id
}

// mapApp maps an application, its domains, mounts and variables.
func mapApp(p dokploy.Project, env dokploy.Environment, a dokploy.Application, branch string) []Item {
	it := appBase(env, "application", a.ApplicationID, a.Name)
	it.DokployServerID = serverOf(a.ServerID)
	it.Grade = Comes
	b := Becomes{Kind: "app", Name: a.Name, Alias: a.AppName, Replicas: max(a.Replicas, 1), WatchPaths: a.WatchPaths}
	if a.Command != nil {
		b.Command = *a.Command
	}
	b.MemoryBytes, _ = strconv.ParseInt(deref(a.MemoryLimit), 10, 64)
	if nano, err := strconv.ParseFloat(deref(a.CPULimit), 64); err == nil {
		b.CPU = nano / 1e9
	}
	var notes []string
	switch {
	case buildsHere(a) && a.Branch == branch:
		b.Repo, b.Branch, b.Dockerfile = a.Owner+"/"+a.Repository, a.Branch, a.Dockerfile
		b.Builder = cmp.Or(map[string]string{"railpack": "railpack"}[a.BuildType], "dockerfile")
		// It starts on the image Dokploy last built, copied across, until
		// its repository is connected here.
		b.Image, b.Tag = a.AppName, "latest"
		notes = append(notes, "Runs the image Dokploy last built, then builds again from "+a.Branch+", the environment's branch, once its repository is connected.")
	case buildsHere(a):
		b.Image, b.Tag, b.FromLastBuild = a.AppName, "latest", true
		it.Grade = Note
		notes = append(notes, "Builds from "+a.Branch+" while this environment builds from "+branch+": it runs the image Dokploy last built. Move it to an environment of its own to build it here.")
	case a.SourceType == "github":
		b.Image, b.Tag, b.FromLastBuild = a.AppName, "latest", true
		b.Repo = a.Owner + "/" + a.Repository
		it.Grade = Note
		notes = append(notes, "Dokploy builds it with "+a.BuildType+"; Stackstead builds with Railpack or a Dockerfile, so it runs the image Dokploy last built. Switch it to Railpack when you are ready to test a new build.")
	case a.SourceType == "docker":
		b.Image, b.Tag = splitImage(a.DockerImage)
		if a.Username != "" {
			// The image it runs is copied from Dokploy's server, so the move
			// needs no login; later deploys pull with one (#736).
			notes = append(notes, "It pulls from a private registry: the image it runs now is copied from Dokploy's server, so the move needs no login. Add the registry's login in Settings, General before its next deploy.")
		}
	default:
		b.Image, b.Tag, b.FromLastBuild = a.AppName, "latest", true
		it.Grade = Note
		notes = append(notes, "It comes from "+a.SourceType+": it runs the image Dokploy last built; builds on push come back once a GitHub repository is connected.")
	}
	vars, stays := ResolveVariables(p.Env, env.Env, a.Env)
	b.Vars = vars
	items := []Item{}
	b, extras := mapDomains(b, a.Domains)
	vols, files, mountItems := mapMounts(env, a.Name, it.DokployServerID, a.Mounts)
	b.Volumes, b.Files = vols, files
	if len(vars) > 0 {
		secret := 0
		for _, v := range vars {
			if v.Secret {
				secret++
			}
		}
		notes = append(notes, fmt.Sprintf("%d variables, %d of them secret.", len(vars), secret))
	}
	// Lines dotenv would not read (a PEM or JSON pasted without quotes) are
	// left out and only counted: their text may be a secret.
	if n := UnreadLines(a.Env); n > 0 {
		notes = append(notes, fmt.Sprintf("%d lines of its environment are not variables (no NAME=value) and were left out.", n))
	}
	it.Note = strings.Join(notes, " ")
	it.Becomes = b
	items = append(items, it)
	if len(extras) > 0 {
		items = append(items, Item{Key: "domain-extras:" + a.ApplicationID, Kind: "domain-extras", Name: a.Name + "'s domain extras",
			DokployID: a.ApplicationID, DokployEnvID: env.EnvironmentID, Grade: Stays,
			Note: "Stackstead does not have: " + strings.Join(extras, ", ") + "."})
	}
	for _, v := range stays {
		items = append(items, Item{Key: "variable:" + a.ApplicationID + ":" + v, Kind: "variable", Name: v, DokployID: a.ApplicationID,
			DokployEnvID: env.EnvironmentID, Grade: Stays, Note: v + " comes from Dokploy's vault, which the API does not give: set it on " + a.Name + "."})
	}
	return append(items, mountItems...)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// mapDomains keeps what Stackstead's domains have and names the rest.
func mapDomains(b Becomes, ds []dokploy.Domain) (Becomes, []string) {
	var extras []string
	seen := map[string]bool{}
	add := func(s string) {
		if !seen[s] {
			seen[s] = true
			extras = append(extras, s)
		}
	}
	for _, d := range ds {
		path := strings.TrimRight(d.Path, "/")
		b.Domains = append(b.Domains, DomainPlan{Host: d.Host, Path: path, HTTPS: d.HTTPS})
		if d.Port > 0 && b.Port == 0 {
			b.Port = d.Port
		}
		if ip := deref(d.InternalPath); ip != "" && ip != "/" {
			add("internal path " + ip)
		}
		if d.StripPath {
			add("strip path")
		}
		if d.CertificateType == "custom" || deref(d.CustomCertResolver) != "" {
			add("custom certificate")
		}
		if deref(d.Middlewares) != "" {
			add("middlewares")
		}
	}
	return b, extras
}

// bindVolumeName is the volume a server folder becomes: "folder-" and the
// folder's path in volume-name characters, with a short hash so two long
// paths never meet.
func bindVolumeName(hostPath string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.Trim(hostPath, "/")) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
			b.WriteByte('-')
		}
	}
	slug := strings.Trim(b.String(), "-")
	if len(slug) > 40 {
		slug = slug[len(slug)-40:]
	}
	sum := sha256.Sum256([]byte(hostPath))
	return "folder-" + strings.Trim(slug, "-") + "-" + hex.EncodeToString(sum[:3])
}

// mapMounts turns mounts into the new service's volumes and files, with an
// item for each volume and folder whose data is copied.
func mapMounts(env dokploy.Environment, service, server string, ms []dokploy.Mount) ([]VolumePlan, []FilePlan, []Item) {
	var vols []VolumePlan
	var files []FilePlan
	var items []Item
	for i, m := range ms {
		switch m.Type {
		case "volume":
			vols = append(vols, VolumePlan{Name: m.VolumeName, MountPath: m.MountPath, FromName: m.VolumeName})
			items = append(items, Item{Key: "volume:" + m.VolumeName, Kind: "volume", Name: m.VolumeName, DokployEnvID: env.EnvironmentID,
				DokployServerID: server, Grade: Comes, Note: "A volume of " + service + ", copied."})
		case "bind":
			// Named after the folder, not the service: two apps that mount
			// the same folder share one volume, copied once, so their data
			// never drifts apart after the switch (#607).
			_ = i
			name := bindVolumeName(m.HostPath)
			vols = append(vols, VolumePlan{Name: name, MountPath: m.MountPath, FromHost: m.HostPath})
			items = append(items, Item{Key: "bind:" + m.HostPath, Kind: "bind", Name: m.HostPath, DokployEnvID: env.EnvironmentID,
				DokployServerID: server, Grade: Note, Note: "The folder " + m.HostPath + " becomes the volume " + name + "; the path inside the container stays " + m.MountPath + "."})
		case "file":
			files = append(files, FilePlan{Path: m.MountPath, Content: m.Content})
		}
	}
	return vols, files, items
}

// mapCompose maps a compose stack, graded from what the Compose import says.
func mapCompose(p dokploy.Project, env dokploy.Environment, c dokploy.Compose, file string) Item {
	it := appBase(env, "compose", c.ComposeID, c.Name)
	it.DokployServerID = serverOf(c.ServerID)
	it.Becomes = Becomes{Kind: "compose", Name: c.Name, Alias: c.AppName, ComposeFile: file, ComposeType: c.ComposeType, Volumes: composeVolumes(file)}
	it.Becomes.Vars, _ = ResolveVariables(p.Env, env.Env, c.Env)
	it.Grade = Comes
	plan, err := compose.PlanWith(context.Background(), []byte(file), nil, compose.Options{
		BuiltImages: builtImages(c.AppName, file), BindToVolume: true, StripDokploy: true})
	if err != nil {
		it.Grade, it.Note = Stays, "Its compose file could not be read: "+err.Error()
		return it
	}
	var notes []string
	for _, l := range plan.Report {
		if l.Level != compose.Info {
			notes = append(notes, l.Text)
		}
		if l.Level == compose.Unsupported {
			it.Grade = Note
		}
	}
	names := make([]string, 0, len(plan.Services))
	for _, s := range plan.Services {
		names = append(names, s.Name)
	}
	it.Note = strings.TrimSpace(fmt.Sprintf("%d services from its file: %s. %s", len(names), strings.Join(names, ", "), strings.Join(notes, " ")))
	return it
}

// builtImages names the image Docker Compose built for each service of a
// Dokploy stack: Dokploy runs it with the stack's appName as the project, so
// a service that builds is tagged <appName>-<service>.
func builtImages(appName, file string) map[string]string {
	var doc struct {
		Services map[string]any `yaml:"services"`
	}
	out := map[string]string{}
	if yaml.Unmarshal([]byte(file), &doc) != nil {
		return out
	}
	for n := range doc.Services {
		out[n] = appName + "-" + n + ":latest"
	}
	return out
}

var postgresImage = regexp.MustCompile(`^(?:docker\.io/)?(?:library/)?postgres:(\d+)(?:[.\-].*)?$`)
var pgvectorImage = regexp.MustCompile(`^pgvector/pgvector:pg(\d+)$`)
var redisImage = regexp.MustCompile(`^(?:docker\.io/)?(?:library/)?redis:(\d+)(?:[.\-].*)?$`)

// dataPath is where each engine keeps its data, in Dokploy's images.
var dataPath = map[string]string{"postgres": "/var/lib/postgresql/data", "mysql": "/var/lib/mysql", "mariadb": "/var/lib/mysql",
	"mongo": "/data/db", "libsql": "/var/lib/sqld", "redis": "/data"}

// mapDB maps a database: Postgres and Redis become managed databases when
// Stackstead offers their kind; everything else comes over as an app.
func mapDB(env dokploy.Environment, db DB) Item {
	it := appBase(env, db.Engine, db.ID, db.Name)
	it.DokployServerID = serverOf(db.ServerID)
	b := Becomes{Name: db.Name, Alias: db.AppName, User: db.DatabaseUser, DBName: db.DatabaseName, Password: db.DatabasePassword}
	asApp := func(note string) Item {
		b.Kind = "app"
		b.Image, b.Tag = splitImage(db.DockerImage)
		if path := dataPath[db.Engine]; path != "" {
			// Dokploy keeps a database's data in <appName>-data, which is
			// not among its mounts.
			b.Volumes = append(b.Volumes, VolumePlan{Name: db.AppName + "-data", MountPath: path, FromName: db.AppName + "-data"})
		}
		for _, m := range db.Mounts {
			if m.Type == "volume" {
				b.Volumes = append(b.Volumes, VolumePlan{Name: m.VolumeName, MountPath: m.MountPath, FromName: m.VolumeName})
			}
		}
		it.Grade, it.Note, it.Becomes = Step, note, b
		return it
	}
	files := "It comes over as an app on the same image, its files copied with the database stopped at the switch. Stackstead backs it up as files, not as a dump; consider moving to Postgres later."
	switch db.Engine {
	case "postgres":
		v, ext := 0, []string(nil)
		if m := postgresImage.FindStringSubmatch(db.DockerImage); m != nil {
			v, _ = strconv.Atoi(m[1])
		} else if m := pgvectorImage.FindStringSubmatch(db.DockerImage); m != nil {
			v, _ = strconv.Atoi(m[1])
			ext = []string{"vector"}
		}
		switch {
		case v == 0:
			return asApp("It runs " + db.DockerImage + ", which Stackstead does not offer as a managed database. " + files)
		case v > newestPostgres:
			return asApp(fmt.Sprintf("Postgres %d is newer than Stackstead offers (up to %d). %s", v, newestPostgres, files))
		}
		b.Kind, b.Engine, b.Extensions = "database", "postgres", ext
		b.Version = strconv.Itoa(max(v, oldestPostgres))
		it.Grade = Comes
		it.Note = "A managed Postgres " + b.Version + ", keeping its database name, user and password, and answering to its Dokploy name. Copied by a dump, then checked."
		if v < oldestPostgres {
			it.Note = fmt.Sprintf("Postgres %d becomes Postgres %d (the oldest Stackstead offers), keeping its database name, user and password. Copied by a dump, then checked.", v, oldestPostgres)
		}
	case "redis":
		m := redisImage.FindStringSubmatch(db.DockerImage)
		if m == nil {
			return asApp("It runs " + db.DockerImage + ", which Stackstead does not offer as a managed Redis. " + files)
		}
		b.Kind, b.Engine, b.Version, b.User, b.DBName = "database", "redis", redisVersion, "", ""
		it.Grade, it.Note = Comes, "A managed Redis 8, its data copied and its password kept."
		if m[1] != redisVersion {
			it.Note = "Redis " + m[1] + " becomes Redis 8, its data copied and its password kept."
		}
	default:
		return asApp(files)
	}
	it.Becomes = b
	return it
}

// unusedVolumes are volumes on the Dokploy server that belong to this
// project's services by name but no service mounts: left behind.
func unusedVolumes(host map[string]int64, mounted, appNames map[string]bool) []Item {
	var out []Item
	names := make([]string, 0, len(host))
	for n := range host {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		if mounted[n] {
			continue
		}
		for app := range appNames {
			if strings.HasPrefix(n, app) {
				out = append(out, Item{Key: "volume:" + n, Kind: "volume", Name: n, Grade: Stays, SizeBytes: host[n],
					Note: "No service uses it. It stays on the Dokploy server, untouched."})
				break
			}
		}
	}
	return out
}

// mapSchedules maps a service's Dokploy schedules.
func mapSchedules(env dokploy.Environment, serviceID, service string, ss []dokploy.Schedule) []Item {
	var out []Item
	for _, s := range ss {
		it := Item{Key: "schedule:" + s.ScheduleID, Kind: "schedule", Name: s.Name, DokployID: s.ScheduleID, DokployEnvID: env.EnvironmentID}
		if s.ScheduleType != "application" && s.ScheduleType != "compose" {
			it.Grade, it.Note = Stays, "It runs on the Dokploy server itself: "+s.Command
			out = append(out, it)
			continue
		}
		// The service it runs in, even when its time can't be read, so a
		// move into an app can say whether the switch stops that service.
		it.Becomes.Of = serviceID
		// Turned off there, it would start running here (#2297).
		if s.Enabled != nil && !*s.Enabled {
			it.Grade, it.Note, it.Becomes.Off = Stays, "It is turned off on Dokploy, so it is not made here: "+s.Command, true
			out = append(out, it)
			continue
		}
		utc, note, err := ConvertSchedule(s.CronExpression, s.Timezone)
		if err != nil {
			it.Grade, it.Note = Stays, "Its schedule could not be read: "+err.Error()
			out = append(out, it)
			continue
		}
		it.Grade = Note
		it.Note = strings.TrimSpace("A scheduled service on " + service + "'s image, with its variables and volumes, running " + s.Command + " at " + utc + " UTC. " + note)
		it.Becomes = Becomes{Kind: "scheduled", Name: service + "-" + slug(s.Name), Command: s.Command, Schedule: utc, Of: serviceID, Part: s.ServiceName}
		out = append(out, it)
	}
	return out
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

func slug(s string) string {
	return strings.Trim(notSlug.ReplaceAllString(strings.ToLower(s), "-"), "-")
}

// splitImage splits "ghcr.io/org/app:v2" into image and tag (latest when none).
func splitImage(ref string) (string, string) {
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		return ref[:i], ref[i+1:]
	}
	return ref, "latest"
}
