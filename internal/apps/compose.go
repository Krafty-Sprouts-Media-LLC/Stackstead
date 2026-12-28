package apps

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// proxies are images whose job Stackstead's own proxy does.
var proxies = map[string]bool{"nginx": true, "traefik": true, "caddy": true, "haproxy": true}

// backing are images that hold data or queue work for the app and are never
// a web page: they stay private, and each has the memory it needs to be
// useful (ClickHouse killed at 256 MB is the usual first failure, #803).
// 0 keeps the usual default.
var backing = map[string]int{
	"clickhouse-server": 1024, "clickhouse": 1024, "elasticsearch": 1024, "opensearch": 1024,
	"memcached": 0, "rabbitmq": 0, "mysql": 512, "mariadb": 512, "mongo": 512,
}

// imageName is an image's last path part without its registry: "nginx".
func imageName(image string) string {
	return path.Base(image)
}

// fromCompose proposes the parts a Compose file holds; false when the file
// cannot be used and the Dockerfiles decide instead.
// fromCompose plans the proposal from a Compose file. When it cannot be
// read, it says why (every line, and the services left out) and changes
// nothing; the caller says which file was used instead (#894, #1144).
func fromCompose(ctx context.Context, p *Proposal, f files, name string, file []byte, readFile func(string) []byte) (bool, string) {
	if file == nil {
		return false, ""
	}
	// COMPOSE_PROFILES in the .env beside the Compose file starts those
	// profiles, as docker compose does; the others' services are offered
	// left out (#1270 review).
	var profiles []string
	if env := path.Join(path.Dir(name), ".env"); f.all[env] {
		for _, e := range parseEnvExample(readFile(env)) {
			if e.Name == "COMPOSE_PROFILES" {
				for pr := range strings.SplitSeq(e.Value, ",") {
					if pr = strings.TrimSpace(pr); pr != "" {
						profiles = append(profiles, pr)
					}
				}
			}
		}
	}
	plan, err := compose.PlanWith(ctx, file, nil, compose.Options{FromRepo: true, RepoDir: path.Dir(name), StripDokploy: true, Profiles: profiles, KeepProfiled: true})
	if err != nil || len(plan.Services) == 0 {
		why := "it holds no service."
		if err != nil {
			why = strings.TrimPrefix(err.Error(), "this Compose file could not be read: ")
		}
		why = strings.TrimSpace(why)
		if names := composeServiceNames(file); len(names) > 0 {
			why += "\nLeft out because of this: " + strings.Join(names, ", ") + "."
		}
		return false, why
	}
	p.Notes = plan.Report
	p.groups = plan.Groups
	// Run from a clone, docker compose names the stack after the folder
	// that holds the file.
	folder := path.Base(path.Dir(name))
	if folder == "." || folder == "/" {
		folder = path.Base(p.Repo.FullName)
	}
	p.project = cmp.Or(plan.Project, composeProject(folder))
	p.Found = append(p.Found, fmt.Sprintf("Found a Compose file with %d service%s", len(plan.Services), plural(len(plan.Services))))
	if len(profiles) > 0 {
		p.Found = append(p.Found, "Started the profiles `.env` names in COMPOSE_PROFILES: "+quoteAll(profiles))
	}
	fromPlan(p, f, plan, readFile)
	return true, ""
}

// fromPlan proposes the parts a Compose plan holds. A repository's file and a
// pasted one both come here, so a pasted file never passes a check a
// repository's would fail (#192). f and readFile are what the repository
// holds; a pasted file has none.
func fromPlan(p *Proposal, f files, plan compose.ImportPlan, readFile func(string) []byte) {
	databases := map[string]compose.PlannedDatabase{}
	for _, d := range plan.Databases {
		databases[d.Name] = d
	}
	built := map[string]bool{}
	for _, ps := range plan.Services {
		if ps.Build != nil {
			built[ps.Name] = true
		}
	}
	// A proxy in front of a part built here is left out; what it fronted
	// gets the address instead.
	fronted := map[string]bool{}
	saidDockerfile := map[string]bool{}
	for i := range plan.Services {
		ps := &plan.Services[i]
		x := Part{Name: ps.Name, Command: ps.Settings.Command, DependsOn: ps.DependsOn, Planned: ps, Port: ps.Settings.Port, MemoryMB: memoryMB(ps.Settings.MemoryBytes)}
		switch {
		case ps.Build != nil:
			x.Kind, x.Dockerfile, x.Context, x.Target = KindBuild, ps.Build.Dockerfile, ps.Build.Context, ps.Build.Target
			df := readFile(ps.Build.Dockerfile)
			port, health, base, ok, last := parseStage(df, x.Target)
			// The last stage is what a build without a target makes too, so it
			// is one image with a part that names none (builtFrom). The name
			// stays: a stage added after it must not change the build (#1974).
			x.last = last && x.Target != ""
			if !ok && len(df) > 0 {
				p.Warnings = append(p.Warnings, x.Name+" builds the "+x.Target+" stage, which its Dockerfile ("+ps.Build.Dockerfile+") does not have, so its build would fail. Name one of its stages in the Compose file, or change it in the part's Settings, Code, once it is added.")
			}
			if x.Port == 0 {
				x.Port = port
			}
			if ps.Settings.Health.Kind != "" && ps.Settings.Health.Kind != "stays-up" {
				h := ps.Settings.Health
				health = &h
			}
			x.Health = fillHealth(health, x.Port)
			if x.MemoryMB == 0 {
				x.MemoryMB = 256
				if nextJS(base, readFile(path.Join(x.Context, "package.json"))) {
					x.MemoryMB = 512
				}
			}
			fw := frameworkOf(base, ps.Build.Context, f.label)
			x.What = builtLine(fw, builtWhat(x))
			// A proxy built here (FROM nginx and the like) in front of a part
			// built here is left out like a ready-made one (the app standard).
			if isProxyBase(base) && frontsBuilt(ps.DependsOn, built) {
				x.Kind, x.Health = KindLeftOut, nil
				x.What = "Left out: Stackstead's own proxy does this job, with HTTPS. It was your own " + imageName(base) + ", built from `" + ps.Build.Dockerfile + "`."
				var conf strings.Builder
				for _, cf := range proxyFiles(f, ps.Build.Context) {
					conf.Write(readFile(cf))
					conf.WriteString("\n")
				}
				did, todo := proxyDid(conf.String())
				x.Did = did
				p.Todo = append(p.Todo, todo...)
				for _, d := range ps.DependsOn {
					fronted[d] = true
				}
				break
			}
			if !saidDockerfile[ps.Build.Dockerfile] {
				saidDockerfile[ps.Build.Dockerfile] = true
				if dir := path.Dir(ps.Build.Dockerfile); dir != "." {
					p.Found = append(p.Found, "Found the Dockerfile in `"+dir+"/`, not at the top")
				} else {
					p.Found = append(p.Found, "Found the Dockerfile at the top")
				}
				if installsAfterWholeCopy(df) {
					p.Found = append(p.Found, installHint) // a hint only: nothing is changed (#1975)
				}
				if x.Port > 0 {
					p.Found = append(p.Found, answering(fw, x.Port))
				}
			}
		case databases[ps.Name].Engine != "":
			d := databases[ps.Name]
			x.Kind, x.Engine, x.Version = KindDatabase, d.Engine, offered(d.Engine, d.Version)
			if proto.MySQLLike(d.Engine) {
				x.MySQL = &d
			}
			if x.Version != d.Version {
				// A choice to make, so amber, never a tick (#803); for a
				// database only in a profile, when it is kept (#1270 review).
				w := notOffered(d.Engine, d.Version, x.Version)
				if len(ps.Profiles) > 0 {
					w = "If " + ps.Name + " is kept: " + w
				}
				p.Warnings = append(p.Warnings, w)
			}
			x.What = "A " + engineName(d.Engine) + " Stackstead runs: backed up by the workspace's backup policy, with upgrades offered when they are safe"
			if d.Engine == proto.EngineClickHouse {
				// Its updates come later (#715): say only what is true now.
				x.What = "A ClickHouse Stackstead runs: backed up by the workspace's backup policy"
			}
			if x.MemoryMB == 0 {
				x.MemoryMB = 512
				if proto.RedisLike(d.Engine) {
					x.MemoryMB = 128
				}
				if d.Engine == proto.EngineClickHouse {
					x.MemoryMB = 1024 // its floor (decision 0015 section 2)
				}
			}
		case proxies[imageName(ps.Image)] && frontsBuilt(ps.DependsOn, built):
			x.Kind = KindLeftOut
			x.What = "Left out: Stackstead's own proxy does this job, with HTTPS."
			x.MemoryMB = max(x.MemoryMB, 64)
			for _, d := range ps.DependsOn {
				fronted[d] = true
			}
		default:
			x.Kind, x.Image, x.Tag = KindImage, ps.Image, ps.Tag
			x.What = "`" + ps.Image + ":" + ps.Tag + "` as it comes"
			if x.MemoryMB == 0 {
				x.MemoryMB = max(256, backing[imageName(ps.Image)])
			}
		}
		// Shared memory counts inside the memory limit, so a part is offered
		// more memory than its shared memory, never as much (#1719). A
		// database Stackstead runs never gets the file's shared memory.
		if ps.Settings.ShmBytes > 0 && x.Kind != KindDatabase {
			x.ShmMB, x.ShmVar = memoryMB(ps.Settings.ShmBytes), services.VarNameOf(ps.Settings.FromVars[services.FromShm])
			if x.MemoryMB <= x.ShmMB {
				x.MemoryMB = sizeAbove(x.ShmMB)
			}
		}
		// Only in a profile docker compose up does not start: offered left
		// out, to keep on the page (#1278).
		// What it is made as when kept is kept beside it (#1278 review).
		if len(ps.Profiles) > 0 && x.Kind != KindLeftOut {
			x.Profiles, x.KeepAs, x.KeepWhat, x.Needs = ps.Profiles, x.Kind, x.What, ps.Needs
			x.Kind = KindLeftOut
			x.What = "Left out: only in the " + quoteAll(ps.Profiles) + " profile, which `docker compose up` does not start. Keep it to add it."
		}
		// The planner makes a published port the web port: those answer on the web.
		_, store := backing[imageName(ps.Image)]
		k := x.madeAs()
		x.Public = ps.Settings.Port > 0 && k != KindDatabase && k != KindLeftOut && (k != KindImage || !store)
		p.Parts = append(p.Parts, x)
	}
	// What a proxy fronted is public; with none public yet, the first part
	// built here that answers on a port is.
	any := false
	for i := range p.Parts {
		// A backing store is never public, even when a proxy's upstream names
		// it (ClickHouse behind an nginx location): it holds data (#1014).
		_, store := backing[imageName(p.Parts[i].Image)]
		if fronted[p.Parts[i].Name] && p.Parts[i].Port > 0 && p.Parts[i].Kind != KindDatabase && (p.Parts[i].Kind != KindImage || !store) {
			p.Parts[i].Public = true
		}
		any = any || p.Parts[i].Public && p.Parts[i].KeepAs == ""
	}
	if !any {
		for i := range p.Parts {
			if p.Parts[i].Kind == KindBuild && p.Parts[i].Port > 0 {
				p.Parts[i].Public = true
				break
			}
		}
	}
	for i := range p.Parts {
		x := &p.Parts[i]
		// A profiled part is said as it would be made, kept (#1278 review).
		what := &x.What
		if x.KeepAs != "" {
			what = &x.KeepWhat
		}
		switch {
		case x.madeAs() == KindBuild && x.Public:
			*what += fmt.Sprintf(", answers on port %d", x.Port)
		case x.madeAs() == KindBuild && x.Planned.Settings.Port == 0:
			// Not on the web, and no port of its own in the file (a worker
			// started from the same build): it only has to keep running.
			x.Port, x.Health = 0, nil
			if len(x.Command) > 0 {
				*what += ", started as `" + strings.Join(x.Command, " ") + "`"
			}
			*what += ", with no address"
		}
		// A schedule its x-stackstead block gives it (#1426).
		// A database Stackstead runs ignores it, so it is not said (#1465).
		if x.Planned != nil && x.Planned.Settings.Schedule != "" && x.madeAs() != KindDatabase {
			*what += ", run on a schedule (`" + x.Planned.Settings.Schedule + "`, UTC), not kept running"
		}
	}
	// A schedule that could not be read is said, as the import says it.
	for _, n := range plan.Report {
		if n.Level == compose.Warn && strings.Contains(n.Text, ": x-stackstead: schedule") {
			p.Warnings = append(p.Warnings, n.Text)
		}
	}
}

// notOffered says a database version is not one Stackstead runs, and which
// it runs instead. A tag with no number (alpine, latest) names no version.
func notOffered(engine, version, runs string) string {
	name := engineName(engine)
	if version == "" || version[0] < '0' || version[0] > '9' {
		return fmt.Sprintf("Its %s is not one Stackstead runs: it runs %s %s. Make it a plain part to keep its own.", name, name, runs)
	}
	return fmt.Sprintf("%s %s is not one Stackstead runs: it runs %s %s. Make it a plain part to keep %s.", name, version, name, runs, version)
}

// offered is the version Stackstead runs nearest a file's: the same when
// it is offered (PostgreSQL 16 to 18, Redis 8), else the newest.
func offered(engine, version string) string {
	switch engine {
	case "postgres":
		if version == "16" || version == "17" || version == "18" {
			return version
		}
		return "18"
	case "redis":
		return "8"
	case "valkey":
		// 9 and 8 are offered; latest is 9, older Valkey data (7.2) loads in 8.
		return proto.ValkeyVersion(version)
	case proto.EngineClickHouse:
		return proto.ClickHouseVersion(version)
	}
	return version
}

func engineName(e string) string {
	switch e {
	case "postgres":
		return "PostgreSQL"
	case "redis":
		return "Redis"
	case "valkey":
		return "Valkey"
	case proto.EngineMariaDB:
		return "MariaDB"
	case proto.EngineMySQL:
		return "MySQL"
	case proto.EngineClickHouse:
		return "ClickHouse"
	}
	return e
}

// composeProject is the name docker compose gives a stack run from a
// folder: lowercase, letters, digits, - and _ only, starting with a letter
// or digit.
func composeProject(folder string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(folder) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || (r == '-' || r == '_') && b.Len() > 0 {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// composeServiceNames lists the services a Compose file names, read loosely
// so it works on a file the planner refused.
func composeServiceNames(file []byte) []string {
	var doc struct {
		Services map[string]any `yaml:"services"`
	}
	if yaml.Unmarshal(file, &doc) != nil {
		return nil
	}
	names := make([]string, 0, len(doc.Services))
	for n := range doc.Services {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// memorySizes are the sizes Add an app offers (web/src/routes/apps/AddAppParts.tsx).
var memorySizes = []int{128, 256, 384, 512, 768, 1024, 2048, 3072, 4096, 6144, 8192, 12288, 16384}

// sizeAbove is the smallest offered size above mb, or mb's next GB past them.
func sizeAbove(mb int) int {
	for _, s := range memorySizes {
		if s > mb {
			return s
		}
	}
	return (mb/1024 + 1) * 1024
}

func memoryMB(b int64) int {
	return int(b >> 20)
}

func frontsBuilt(deps []string, built map[string]bool) bool {
	for _, d := range deps {
		if built[d] {
			return true
		}
	}
	return false
}

// mentioned are the variables a planned value fills in at each deploy: only
// one kept as a reference (Expand) reads any; any other is plain text, even
// when it looks like ${NAME} (the file's $${NAME}, #1833).
func mentioned(v compose.PlannedVar) []string {
	if !v.Expand {
		return nil
	}
	return variables.Mentioned(v.Value)
}

// composeOnly names the variables a Compose file uses only for itself:
// referenced in it, but never by a part that is made.
// A MariaDB or MySQL that Stackstead runs is not set up from the file: its own
// settings and the app's names its link fills are never read, so what they
// reference is not used either (#1682).
func composeOnly(file []byte, parts []Part) map[string]bool {
	dropped := droppedByManagedMySQL(parts)
	used, dropRefs := map[string]bool{}, map[string]bool{}
	for _, x := range parts {
		if x.madeAs() == KindLeftOut || x.Planned == nil || x.madeAs() == KindDatabase && (proto.MySQLLike(x.Engine) || x.Engine == proto.EngineClickHouse) {
			continue
		}
		for _, v := range x.Planned.Vars {
			if dropped[x.Name][v.Name] {
				for _, n := range mentioned(v) {
					dropRefs[n] = true
				}
				continue
			}
			used[v.Name] = true
			for _, n := range mentioned(v) {
				used[n] = true
			}
		}
		// A setting read from a variable at each deploy uses it too (#1236).
		for _, e := range typedVars(x) {
			for _, n := range services.Interpolate(e, func(string) (string, bool) { return "", false }).Uses {
				used[n] = true
			}
		}
		for _, w := range commandWords(x) {
			for _, n := range services.Interpolate(w, func(string) (string, bool) { return "", false }).Uses {
				used[n] = true
			}
		}
		for _, n := range x.Planned.Settings.RequiredVars {
			if !dropRefs[n] || used[n] {
				used[n] = true
			}
		}
	}
	out := map[string]bool{}
	for _, n := range variables.MentionedInCompose(string(file)) {
		if !used[n] {
			out[n] = true
		}
	}
	return out
}

// droppedByManagedMySQL names, per kept part, the variables a MariaDB or MySQL
// that Stackstead runs replaces through its link: the names of each family
// (WORDPRESS_DB_*, DB_*, MYSQL_*, DATABASE_URL) of which one names it.
func droppedByManagedMySQL(parts []Part) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, y := range parts {
		if y.madeAs() != KindDatabase || !proto.MySQLLike(y.Engine) && y.Engine != proto.EngineClickHouse {
			continue
		}
		for _, x := range parts {
			if x.madeAs() == KindLeftOut || x.madeAs() == KindDatabase || x.Planned == nil {
				continue
			}
			vars := map[string]string{}
			for _, v := range x.Planned.Vars {
				vars[v.Name] = v.Value
			}
			drop, _ := databases.MySQLAppVars(vars, y.Name)
			if y.Engine == proto.EngineClickHouse {
				drop, _ = databases.ClickHouseAppVars(vars, y.Name)
			}
			for _, n := range drop {
				if out[x.Name] == nil {
					out[x.Name] = map[string]bool{}
				}
				out[x.Name][n] = true
			}
		}
	}
	return out
}
