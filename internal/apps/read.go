package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// readFor bounds reading a whole repository.
const readFor = 10 * time.Second

var (
	composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}
	envNames     = []string{".env.example", ".env.sample", ".env.template"}
	nameClean    = regexp.MustCompile(`[^a-z0-9-]+`)
	limitName    = regexp.MustCompile(`_(CPU|CPUS|MEM|MEMORY)_LIMIT$`)
)

// madeSecrets are variables Stackstead fills with a random secret when the
// example leaves them empty.
var madeSecrets = map[string]bool{"BETTER_AUTH_SECRET": true, "NEXTAUTH_SECRET": true, "AUTH_SECRET": true, "SESSION_SECRET": true,
	"JWT_SECRET": true, "APP_KEY": true, "SECRET_KEY_BASE": true, "SECRET_KEY": true}

// ownURLs are variables that hold the app's own address.
var ownURLs = map[string]bool{"BETTER_AUTH_URL": true, "NEXTAUTH_URL": true, "APP_URL": true, "PUBLIC_URL": true, "SITE_URL": true,
	"BASE_URL": true, "NEXT_PUBLIC_APP_URL": true, "NEXT_PUBLIC_SITE_URL": true}

// partName is a service name from a repository's name: "Happy" -> "happy".
func partName(repo string) string {
	_, n, _ := strings.Cut(repo, "/")
	n = strings.Trim(nameClean.ReplaceAllString(strings.ToLower(n), "-"), "-")
	if n == "" || n[0] < 'a' || n[0] > 'z' {
		n = "app-" + n
	}
	if len(n) > 40 {
		n = strings.TrimRight(n[:40], "-")
	}
	return n
}

// displayName is the app's name as people say it: the repository's name.
func displayName(repo string) string {
	_, n, _ := strings.Cut(repo, "/")
	return n
}

// files is what was found in the repository's tree.
type files struct {
	compose     string
	dockerfiles []string
	env         string
	all         map[string]bool
}

func scan(paths []string) files {
	f := files{all: map[string]bool{}}
	for _, p := range paths {
		f.all[p] = true
		depth := strings.Count(p, "/")
		base := path.Base(p)
		switch {
		case depth == 0 && f.compose == "" && contains(composeNames, base):
			f.compose = p
		case depth == 0 && f.env == "" && contains(envNames, base):
			f.env = p
		case depth < maxDepth && (base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile")):
			if !strings.HasPrefix(p, "node_modules/") && !strings.Contains(p, "/node_modules/") {
				f.dockerfiles = append(f.dockerfiles, p)
			}
		}
	}
	// The plainest first: shallowest, and Dockerfile before its variants.
	sort.SliceStable(f.dockerfiles, func(i, j int) bool {
		a, b := f.dockerfiles[i], f.dockerfiles[j]
		if da, db := strings.Count(a, "/"), strings.Count(b, "/"); da != db {
			return da < db
		}
		return path.Base(a) == "Dockerfile" && path.Base(b) != "Dockerfile"
	})
	return f
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// folderOf is where a Dockerfile is said to be: "at the top" or "in `app/`".
func folderOf(p string) string {
	if d := path.Dir(p); d != "." {
		return "in `" + d + "/`"
	}
	return "at the top"
}

// Read reads a repository's default branch and proposes the app it holds.
func Read(ctx context.Context, r Reader, repo Repo) (Proposal, error) {
	ctx, cancel := context.WithTimeout(ctx, readFor)
	defer cancel()
	p := Proposal{Repo: repo, Name: displayName(repo.FullName), Found: []string{"Read the repository"}}
	paths, truncated, err := r.Tree(ctx, repo.InstallationID, repo.FullName, repo.DefaultBranch)
	if err != nil {
		return p, err
	}
	if len(paths) > maxPaths {
		paths, truncated = paths[:maxPaths], true
	}
	if truncated {
		p.Found = append(p.Found, "Read the first 2,000 files only")
	}
	f := scan(paths)
	readFile := func(path string) []byte {
		if path == "" {
			return nil
		}
		b, err := r.File(ctx, repo.InstallationID, repo.FullName, repo.DefaultBranch, path)
		if err != nil {
			return nil
		}
		return b
	}
	env := parseEnvExample(readFile(f.env))
	if f.compose != "" {
		if ok := fromCompose(ctx, &p, f, readFile(f.compose), readFile); ok {
			p.Vars = classify(env, p.Parts, composeOnly(readFile(f.compose), p.Parts))
			foundEnv(&p, f, env)
			return p, nil
		}
	}
	p.Parts = []Part{fromDockerfile(&p, f, readFile)}
	p.Vars = classify(env, p.Parts, nil)
	foundEnv(&p, f, env)
	return p, nil
}

func foundEnv(p *Proposal, f files, env []envLine) {
	if f.env != "" {
		p.Found = append(p.Found, fmt.Sprintf("Found `%s` with %d variable%s", f.env, len(env), plural(len(env))))
	}
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// fromDockerfile is the one part a repository without a usable Compose file
// makes: built from its plainest Dockerfile, or by Railpack without one.
func fromDockerfile(p *Proposal, f files, readFile func(string) []byte) Part {
	x := Part{Name: partName(p.Repo.FullName), Kind: KindBuild, Public: true, MemoryMB: 256}
	if len(f.dockerfiles) == 0 {
		x.Builder, x.Context = "railpack", "."
		x.What = "Built by Railpack, which works out how from its files"
		p.Found = append(p.Found, "No Dockerfile: Stackstead builds it with Railpack. Say which port it answers on.")
		return x
	}
	df := f.dockerfiles[0]
	x.Dockerfile, x.Context = df, path.Dir(df)
	if x.Context != "." {
		p.Found = append(p.Found, "Found the Dockerfile "+folderOf(df)+", not at the top")
	} else {
		p.Found = append(p.Found, "Found the Dockerfile at the top")
	}
	port, health, base := parseDockerfile(readFile(df))
	x.Port, x.Health = port, fillHealth(health, port)
	if nextJS(base, readFile(path.Join(x.Context, "package.json"))) {
		x.MemoryMB = 512
	}
	x.What = "Built from `" + df + "`"
	if port > 0 {
		x.What += fmt.Sprintf(", answers on port %d", port)
		p.Found = append(p.Found, fmt.Sprintf("Its Dockerfile has it answering on port %d", port))
	} else {
		p.Found = append(p.Found, "Its Dockerfile names no port. Say which port it answers on.")
	}
	return x
}

// fillHealth is the check a part starts with: the Dockerfile's own, given
// the port when it named none, else a plain HTTP check of / on the port.
func fillHealth(h *services.Health, port int) *services.Health {
	switch {
	case h != nil && h.Kind == "http" && h.Port == 0:
		h.Port = port
		return h
	case h != nil:
		return h
	case port > 0:
		return &services.Health{Kind: "http", Path: "/", Port: port}
	}
	return nil
}

// nextJS reports whether a part is a Next.js app, which needs more memory.
func nextJS(base string, pkg []byte) bool {
	if strings.Contains(strings.ToLower(base), "next") {
		return true
	}
	var m struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	_ = json.Unmarshal(pkg, &m)
	_, ok := m.Dependencies["next"]
	return ok
}

// classify sorts the example's variables by who fills them. composeOnly
// names those the Compose file uses only for itself (limits, names), never
// inside a part.
func classify(env []envLine, parts []Part, composeOnly map[string]bool) []Var {
	port, db := 0, map[string]string{}
	for _, x := range parts {
		if x.Kind == KindBuild && x.Public && port == 0 {
			port = x.Port
		}
		if x.Kind == KindDatabase {
			db[x.Engine] = x.Name
		}
	}
	// Groups that some values fill: their empty members stay empty.
	filled := map[string]bool{}
	for _, e := range env {
		if e.Value != "" {
			filled[prefix(e.Name)] = true
		}
	}
	var out []Var
	for _, e := range env {
		v := Var{Name: e.Name}
		switch {
		case e.Name == "PORT" && port > 0:
			v.State, v.Note = VarSet, fmt.Sprintf("%d, from the Dockerfile", port)
		case limitName.MatchString(e.Name):
			v.State, v.Note = VarOut, "Stackstead sets limits itself"
		case strings.Contains(e.Name, "DOKPLOY") || composeOnly[e.Name]:
			v.State, v.Note = VarOut, "Only the Compose file used it"
		case isDatabaseURL(e.Name, "postgres") && db["postgres"] != "":
			v.State, v.Note = VarSet, "Points at the PostgreSQL above"
		case isDatabaseURL(e.Name, "redis") && db["redis"] != "":
			v.State, v.Note = VarSet, "Points at the Redis above"
		case madeSecrets[e.Name] && e.Value == "":
			v.State, v.Note = VarSet, "Made by Stackstead: 48 random characters, sealed"
		case ownURLs[e.Name]:
			v.State, v.Note = VarSet, "The address below"
		case e.Value != "" && !secretName(e.Name):
			v.State, v.Note, v.Value = VarDefault, e.Value, e.Value
		case e.Value == "" && filled[prefix(e.Name)]:
			v.State, v.Note = VarEmpty, "Left empty, like the rest of "+prefix(e.Name)+"_ that has no value"
		default:
			v.State = VarNeed
		}
		out = append(out, v)
	}
	return out
}

func prefix(name string) string {
	p, _, _ := strings.Cut(name, "_")
	return p
}

func isDatabaseURL(name, engine string) bool {
	switch engine {
	case "postgres":
		return name == "DATABASE_URL" || name == "POSTGRES_URL" || name == "POSTGRESQL_URL" || name == "PG_URL"
	case "redis":
		return name == "REDIS_URL" || name == "REDIS_URI" || name == "KV_URL"
	}
	return false
}

// secretName reports whether a name looks like it holds a secret, so its
// example value is never kept as a default.
func secretName(name string) bool {
	for _, w := range []string{"SECRET", "PASSWORD", "PASS", "TOKEN", "KEY", "PRIVATE"} {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}
