package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// readFor bounds reading a whole repository.
const readFor = 10 * time.Second

var (
	composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}
	// prodCompose matches the Compose files that describe production, which a
	// repository keeps beside a development one (#1094).
	prodCompose = regexp.MustCompile(`^(docker-)?compose\.(prod|production)\.ya?ml$`)
	// overrideCompose matches the file `docker compose` merges into the
	// base on its own, which Stackstead does not (#1270).
	overrideCompose = regexp.MustCompile(`^(docker-)?compose\.override\.ya?ml$`)
	envNames        = []string{".env.example", ".env.sample", ".env.template"}
	nameClean       = regexp.MustCompile(`[^a-z0-9-]+`)
	// maxVolumeBase is the longest a volume name made from a folder may be
	// before its "-2": a volume name is at most 63 long (#1926).
	maxVolumeBase = 60
	limitName     = regexp.MustCompile(`_(CPU|CPUS|MEM|MEMORY)_LIMIT$`)
)

// madeSecrets are variables Stackstead fills with a random secret when the
// example leaves them empty, whatever their name says.
var madeSecrets = map[string]bool{"BETTER_AUTH_SECRET": true, "NEXTAUTH_SECRET": true, "AUTH_SECRET": true, "SESSION_SECRET": true,
	"JWT_SECRET": true, "APP_KEY": true, "SECRET_KEY_BASE": true, "SECRET_KEY": true}

// otherServices are words in a name that say its value comes from another
// service: a key or password only that service can give (#1973).
var otherServices = []string{"API_KEY", "ACCESS_KEY", "CLIENT_SECRET", "CLIENT_ID", "WEBHOOK", "TOKEN",
	"STRIPE", "OPENAI", "ANTHROPIC", "AWS", "S3_", "R2_", "GITHUB", "GITLAB", "GOOGLE", "MICROSOFT", "AZURE", "SMTP", "MAIL",
	"SENDGRID", "RESEND", "POSTMARK", "TWILIO", "SLACK", "DISCORD", "CLOUDFLARE", "SENTRY", "PAYPAL", "PADDLE", "FIREBASE",
	"SUPABASE", "PUSHER", "ALGOLIA", "MEILI", "TYPESENSE", "ELEVENLABS", "REPLICATE", "FAL_", "HUGGINGFACE", "GROQ", "GEMINI",
	"DATABASE", "POSTGRES", "PG_", "MYSQL", "MARIADB", "MONGO", "REDIS", "VALKEY", "RABBIT", "AMQP", "LDAP", "OAUTH", "SAML"}

// ownSecret says whether Stackstead makes name's value when the example
// leaves it empty (#1973): one of madeSecrets, or the app's own secret, a
// SECRET, an ENCRYPTION_KEY or a SIGNING_KEY, or the password of the owner
// or admin the app makes itself. A name that belongs to another service
// (otherServices) never is: a random value there would only fail later.
func ownSecret(name string) bool {
	if madeSecrets[name] {
		return true
	}
	for _, w := range otherServices {
		if strings.Contains(name, w) {
			return false
		}
	}
	switch {
	case strings.Contains(name, "SECRET"), strings.Contains(name, "ENCRYPTION_KEY"), strings.Contains(name, "SIGNING_KEY"):
		return true
	case strings.Contains(name, "PASSWORD"):
		for _, who := range []string{"OWNER_", "ADMIN_", "ROOT_", "SUPERUSER_", "INITIAL_"} {
			if strings.HasPrefix(name, who) {
				return true
			}
		}
	}
	return false
}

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
	compose []string // top-level Compose files named for development or nothing in particular
	prod    []string // top-level Compose files named for production (#1094)
	// nested are Compose files one or two folders down: offered to choose,
	// never read unless chosen (#1622).
	nested []string
	// yamls are other YAML files at most two folders down, read for a
	// top-level services block when no Compose file is named so (#1686).
	yamls       []string
	code        bool   // a file Railpack builds from sits at the top (#1686)
	override    string // docker-compose.override.yml, merged by docker compose on its own (#1270)
	composeUsed string
	dockerfiles []string
	env         string
	all         map[string]bool
	// label reads a file the tree holds for what is only said, never
	// made: one that fails is nil and fails nothing (#1005 review).
	label func(string) []byte
}

func scan(paths []string) files {
	f := files{all: map[string]bool{}}
	for _, p := range paths {
		f.all[p] = true
		depth := strings.Count(p, "/")
		base := path.Base(p)
		if depth == 0 && codeFile(base) {
			f.code = true
		}
		switch {
		case depth == 0 && contains(composeNames, base):
			f.compose = append(f.compose, p)
		case depth == 0 && prodCompose.MatchString(base):
			f.prod = append(f.prod, p)
		case depth == 0 && f.override == "" && overrideCompose.MatchString(base):
			f.override = p
		case depth == 0 && f.env == "" && contains(envNames, base):
			f.env = p
		case (depth == 1 || depth == 2) && (contains(composeNames, base) || prodCompose.MatchString(base)) && !skippedFolder(p):
			f.nested = append(f.nested, p)
		case depth <= 2 && (strings.HasSuffix(base, ".yml") || strings.HasSuffix(base, ".yaml")) && !strings.HasPrefix(base, ".") &&
			!skippedFolder(p) && !overrideCompose.MatchString(base):
			f.yamls = append(f.yamls, p)
		case depth < maxDepth && (base == "Dockerfile" || strings.HasPrefix(base, "Dockerfile.") || strings.HasSuffix(base, ".Dockerfile")):
			if !strings.HasPrefix(p, "node_modules/") && !strings.Contains(p, "/node_modules/") {
				f.dockerfiles = append(f.dockerfiles, p)
			}
		}
	}
	sortShallow(f.nested)
	sortShallow(f.yamls)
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

// codeFiles are the files at a repository's top from which Railpack works
// out how to build it: without one, and without a Dockerfile, there is no
// app here to build (#1686).
var codeFiles = map[string]bool{
	"package.json": true, "deno.json": true, "deno.jsonc": true, "bun.lockb": true, "bun.lock": true,
	"composer.json": true, "index.php": true,
	"go.mod": true, "go.work": true, "main.go": true, "gleam.toml": true, "CMakeLists.txt": true, "meson.build": true, "uv.lock": true,
	"requirements.txt": true, "pyproject.toml": true, "Pipfile": true, "setup.py": true, "main.py": true, "app.py": true,
	"Gemfile": true, "config.ru": true,
	"Cargo.toml": true, "pom.xml": true, "build.gradle": true, "build.gradle.kts": true, "mvnw": true, "gradlew": true,
	"mix.exs": true, "index.html": true, "Staticfile": true, "Caddyfile": true, "start.sh": true,
	"railpack.json": true, "nixpacks.toml": true, "Procfile": true,
}

func codeFile(base string) bool {
	return codeFiles[base] || strings.HasSuffix(base, ".csproj") || strings.HasSuffix(base, ".sln") || strings.HasSuffix(base, ".fsproj")
}

// maxSniffed bounds the YAML files read for a services block.
const maxSniffed = 12

// sniffCompose adds to the nested Compose files those YAML files, whatever
// their name, whose top level has services or an x-stackstead block (#1686),
// beside a top-level Compose file too (#1708). Files that are clearly not
// Compose files are not read, and those whose path names a deploy are read
// first, so the cap is spent where a Compose file is likely (#1713).
func sniffCompose(f *files) {
	if f.label == nil {
		return
	}
	var likely, rest []string
	for _, y := range f.yamls {
		switch {
		case notCompose(y):
		case composeLike(y):
			likely = append(likely, y)
		default:
			rest = append(rest, y)
		}
	}
	for i, y := range append(likely, rest...) {
		if i == maxSniffed {
			break
		}
		var top map[string]any
		if yaml.Unmarshal(f.label(y), &top) != nil {
			continue
		}
		_, svc := top["services"].(map[string]any)
		_, ours := top["x-stackstead"]
		if svc || ours {
			f.nested = append(f.nested, y)
		}
	}
	sortShallow(f.nested)
}

// notCompose says a YAML file is clearly something else: a lock file, or
// a translation (#1713).
func notCompose(p string) bool {
	base := path.Base(p)
	if strings.HasSuffix(base, "-lock.yaml") || strings.HasSuffix(base, "-lock.yml") || strings.HasSuffix(base, ".lock.yaml") {
		return true
	}
	for seg := range strings.SplitSeq(path.Dir(p), "/") {
		switch seg {
		case "locales", "locale", "i18n", "translations", "lang":
			return true
		}
	}
	return false
}

// composeLike says a YAML file's path names a deploy, where a Compose
// file usually sits: it is read first (#1713).
func composeLike(p string) bool {
	low := strings.ToLower(p)
	for _, w := range []string{"docker", "compose", "deploy", "stack", "swarm", "infra", "prod"} {
		if strings.Contains(low, w) {
			return true
		}
	}
	return false
}

// sortShallow puts the shallowest first, then by name.
func sortShallow(list []string) {
	sort.SliceStable(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if da, db := strings.Count(a, "/"), strings.Count(b, "/"); da != db {
			return da < db
		}
		return a < b
	})
}

// skippedFolder says a file sits in a folder that holds other people's
// code or tooling, not the app's own: its Compose files are not offered.
func skippedFolder(p string) bool {
	for seg := range strings.SplitSeq(path.Dir(p), "/") {
		if seg == "node_modules" || seg == "vendor" || strings.HasPrefix(seg, ".") {
			return true
		}
	}
	return false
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
// Every list in the proposal is sent as a list, never null: a repository
// with no example file has no variables (#897).
func Read(ctx context.Context, r Reader, repo Repo) (Proposal, error) {
	p, err := readProposal(ctx, r, repo)
	if p.Found == nil {
		p.Found = []string{}
	}
	if p.Parts == nil {
		p.Parts = []Part{}
	}
	if p.Vars == nil {
		p.Vars = []Var{}
	}
	if p.ComposeFiles == nil {
		p.ComposeFiles = []string{}
	}
	if p.Notes == nil {
		p.Notes = []compose.ReportLine{}
	}
	if p.Warnings == nil {
		p.Warnings = []string{}
	}
	if p.Todo == nil {
		p.Todo = []string{}
	}
	if p.Shared, _ = sharedVars(p); p.Shared == nil {
		p.Shared = []SharedVar{}
	}
	p.CanMake = true // a repository is always made; only an image can be refused (#1925)
	p.FillBooking()
	return p, err
}

func readProposal(ctx context.Context, r Reader, repo Repo) (Proposal, error) {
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
	// A file that is not there is nil; any other failure (GitHub busy, the
	// time running out) fails the read, so a passing error never changes
	// what would be made.
	var readErr error
	readFile := func(path string) []byte {
		if path == "" || readErr != nil {
			return nil
		}
		b, err := r.File(ctx, repo.InstallationID, repo.FullName, repo.DefaultBranch, path)
		if err != nil && !errors.Is(err, ErrNoFile) && !github.IsNotFound(err) {
			readErr = err
		}
		if err != nil {
			return nil
		}
		return b
	}
	f.label = func(p string) []byte {
		if !f.all[p] || ctx.Err() != nil {
			return nil
		}
		b, err := r.File(ctx, repo.InstallationID, repo.FullName, repo.DefaultBranch, p)
		if err != nil {
			return nil
		}
		return b
	}
	sniffCompose(&f)
	env := parseEnvExample(readFile(f.env))
	if readErr != nil {
		return p, readErr
	}
	// A production file describes what runs, so it is read before a
	// development one; the first that can be used is the one (#1094).
	candidates := append(slices.Clone(f.prod), f.compose...)
	if i := slices.Index(candidates, repo.ComposeFile); i > 0 {
		candidates = append([]string{repo.ComposeFile}, slices.Delete(candidates, i, i+1)...)
	} else if slices.Contains(f.nested, repo.ComposeFile) {
		// One a folder down, chosen: read first (#1622).
		candidates = append([]string{repo.ComposeFile}, candidates...)
	}
	// Each candidate is tried on a copy, so one that fails or gives way
	// leaves nothing behind (#1144).
	var composeFile []byte
	usedCompose := false
	var failed [][2]string    // file, why
	var because []string      // why a file was passed over, said on the page
	var overrides [][2]string // override file, its base: said once a file is read
	var dbOnly *Proposal      // the first file that builds nothing, kept in case no other does
	var dbOnlyFile []byte
	var dbOnlyName string
	for _, c := range candidates {
		b := readFile(c)
		if readErr != nil {
			return p, readErr
		}
		if b == nil {
			continue
		}
		// A production file can be an override of a development one; a file
		// the person chose is read as chosen.
		if c != repo.ComposeFile && slices.Contains(f.prod, c) {
			if base := overrideOf(b, f.compose, readFile); base != "" {
				overrides = append(overrides, [2]string{c, base})
				continue
			}
		}
		q := p
		q.Found, q.Warnings, q.Todo, q.Parts = slices.Clone(p.Found), slices.Clone(p.Warnings), slices.Clone(p.Todo), nil
		ok, why := fromCompose(ctx, &q, f, c, b, readFile)
		if !ok {
			failed = append(failed, [2]string{c, why})
			continue
		}
		// A file that builds nothing (a production file with only
		// databases) gives way to a later one that builds the app.
		// A file the person chose is read as chosen.
		if !hasBuild(q.Parts) && c != repo.ComposeFile {
			if dbOnly == nil {
				dbOnly, dbOnlyFile, dbOnlyName = &q, b, c
			}
			continue
		}
		if dbOnly != nil {
			because = append(because, "`"+dbOnlyName+"` holds only "+strings.Join(partNames(dbOnly.Parts), ", ")+", so `"+c+"`, which builds the app, was read.")
		}
		p, composeFile, f.composeUsed, usedCompose = q, b, c, true
		break
	}
	if !usedCompose && dbOnly != nil {
		p, composeFile, f.composeUsed, usedCompose = *dbOnly, dbOnlyFile, dbOnlyName, true
	}
	for _, o := range overrides {
		w := "`" + o[0] + "` only changes services of `" + o[1] + "` (an override file, used with `-f " + o[1] + " -f " + o[0] + "`), so it is not read alone, which would leave out what `" + o[1] + "` holds."
		if f.composeUsed == o[1] {
			w += " `" + o[1] + "` was read; the override's changes are not applied: set them on the parts once the app is added."
		}
		p.Warnings = append(p.Warnings, w)
	}
	// Nothing Railpack could build and no Dockerfile: no app code here,
	// so nothing is offered to build (#1686).
	noCode := len(f.dockerfiles) == 0 && !f.code
	for _, x := range failed {
		// An amber warning with the whole reason and what was left out,
		// never a tick (#894), naming what was read instead (#1144).
		instead := "The Compose file could not be read, so the Dockerfile was used instead."
		switch {
		case usedCompose:
			instead = "`" + x[0] + "` could not be read, so `" + f.composeUsed + "` was read instead."
		case noCode:
			instead = "`" + x[0] + "` could not be read."
		case len(failed) > 1:
			instead = "`" + x[0] + "` could not be read, so the Dockerfile was used instead."
		}
		p.Warnings = append(p.Warnings, instead+"\n"+x[1])
	}
	p.ComposeFile = f.composeUsed
	p.ComposeFiles = slices.Clone(candidates)
	for _, n := range f.nested {
		if !slices.Contains(p.ComposeFiles, n) {
			p.ComposeFiles = append(p.ComposeFiles, n)
		}
	}
	// A Dockerfile used while a Compose file sits deeper down: say which,
	// and that it can be chosen (#1622).
	switch {
	case !usedCompose && noCode && len(f.nested) > 0:
		p.Warnings = append(p.Warnings, "No app code here. `"+f.nested[0]+"` looks like a Compose file: choose it above to read it, or use Import a Compose file."+
			alsoNested(f.nested[1:]))
	case !usedCompose && noCode:
		p.Warnings = append(p.Warnings, "No app code found: no Dockerfile, and none of the files Railpack usually builds from. "+
			"Keep "+partName(p.Repo.FullName)+" if Railpack can build this repository; otherwise add a Dockerfile, or use Import a Compose file.")
	case !usedCompose && len(f.nested) > 0:
		p.Warnings = append(p.Warnings, "`"+f.nested[0]+"` was found but not read: choose it above to read it instead of the Dockerfile."+
			alsoNested(f.nested[1:]))
	}
	if usedCompose {
		sayComposeChoice(&p, candidates, f.composeUsed)
		if f.override != "" && slices.Contains(f.compose, f.composeUsed) {
			p.Warnings = append(p.Warnings, "`"+f.override+"` is not applied: `docker compose` adds it to `"+f.composeUsed+
				"` on a developer's machine, where it usually holds local settings. Set what the app needs on the parts once it is added.")
		}
		if seen := localSigns(composeFile); len(seen) > 0 {
			w := "`" + f.composeUsed + "` looks like a local development setup: "
			if slices.Contains(f.prod, f.composeUsed) {
				w = "`" + f.composeUsed + "` has what a local development setup has: "
			}
			p.Warnings = append(p.Warnings, w+strings.Join(seen, "; ")+
				". Check the parts below: on a server, databases stay private and each part runs what its image holds.")
		}
		p.Found = append(p.Found, because...)
		// A Compose file with no part built here (databases for local
		// work, say) still has the app itself in the repository; one whose
		// parts all run images, built by its CI, has it there (#1294).
		if said := imagesOnly(p.Parts, p.Repo.FullName); said != "" {
			p.Found = append(p.Found, said)
		} else if !hasBuild(p.Parts) && noCode {
			p.Found = append(p.Found, "Every part runs an image; nothing is built here.")
		} else if !hasBuild(p.Parts) {
			x := fromDockerfile(&p, f, readFile)
			for taken(p.Parts, x.Name) {
				x.Name += "-app"
			}
			// A part left out in a profile that builds the same: keeping it
			// builds it twice (#1302 review).
			for _, y := range p.Parts {
				if y.Kind == KindLeftOut && y.KeepAs == KindBuild && builtFrom(y) == builtFrom(x) {
					p.Found = append(p.Found, x.Name+" is built from `"+x.Dockerfile+"`, as "+y.Name+" is in a profile: keep "+y.Name+" only if it runs something else.")
				}
			}
			p.Parts = append(p.Parts, x)
		}
		env = withComposeVars(env, p.Parts)
		p.Vars = classify(env, p.Parts, composeOnly(composeFile, p.Parts))
		markRequired(p.Vars, p.Parts)
	} else if !noCode {
		p.Parts = []Part{fromDockerfile(&p, f, readFile)}
		p.Vars = classify(env, p.Parts, nil)
	} else if len(f.nested) == 0 {
		// Railpack finds more than the list knows: offer its part left
		// out, to keep, rather than refuse the repository (#1707).
		p.Parts = []Part{railpackLeftOut(p.Repo.FullName)}
		p.Vars = classify(env, p.Parts, nil)
	} else {
		p.Vars = classify(env, nil, nil)
	}
	foundEnv(&p, f, env)
	proposeRelease(&p, f.all, readFile)
	return p, readErr
}

// alsoNested names the other Compose files a folder down, for the line
// that says the first was not read.
func alsoNested(rest []string) string {
	if len(rest) == 0 {
		return ""
	}
	q := make([]string, len(rest))
	for i, r := range rest {
		q[i] = "`" + r + "`"
	}
	return " Also found: " + strings.Join(q, ", ") + "."
}

// sayComposeChoice says which Compose file was read when the repository has
// more than one, and why the other was not (#1094).
func sayComposeChoice(p *Proposal, candidates []string, used string) {
	if len(candidates) < 2 {
		return
	}
	var others []string
	for _, c := range candidates {
		if c != used {
			others = append(others, "`"+c+"`")
		}
	}
	msg := "Read `" + used + "`; also found " + strings.Join(others, ", ") + "."
	if prodCompose.MatchString(path.Base(used)) {
		msg = "Read `" + used + "`, which describes production; " + strings.Join(others, ", ") + " looks like local development."
	}
	p.Found = append(p.Found, msg)
}

// usedServices are images of software an app uses, not the app: object
// storage, queues, search, mail and the like (#1302 review). With proxies,
// backing stores, databases and tools for local work, they never make a
// Compose file an app's own images.
var usedServices = map[string]bool{
	"minio": true, "rabbitmq": true, "kafka": true, "zookeeper": true, "nats": true, "meilisearch": true,
	"typesense": true, "elasticsearch": true, "opensearch": true, "solr": true, "kibana": true, "keycloak": true,
	"grafana": true, "prometheus": true, "loki": true, "jaeger": true, "otel-collector": true, "opentelemetry-collector": true,
	"opentelemetry-collector-contrib": true, "mosquitto": true, "eclipse-mosquitto": true, "centrifugo": true, "soketi": true,
	"gotenberg": true, "browserless": true, "chrome": true, "selenium": true, "unleash-server": true, "vault": true,
	"consul": true, "etcd": true, "cassandra": true, "neo4j": true, "influxdb": true, "qdrant": true, "weaviate": true,
	"chroma": true, "ollama": true, "postfix": true, "registry": true, "redpanda": true, "temporal": true, "seaweedfs": true,
}

// usedImage matches, by the name of the image, software an app uses: a
// database, a proxy or a service, also in a vendor's name for it
// (mysql/mysql-server, confluentinc/cp-kafka, nginxproxy/nginx-proxy).
var usedImage = regexp.MustCompile(`(?i)(^|/)(cp-)?(` + strings.Join(slices.Sorted(maps.Keys(usedServices)), "|") +
	`|postgres|postgresql|postgis|pgvector|timescaledb|mysql|mariadb|mongo|mongodb|redis|valkey|keydb|memcached|clickhouse|` +
	`nginx|traefik|caddy|haproxy|envoy|varnish|squid)(-[a-z0-9-]+)?$|(^|/)mssql/|(^|/)azurite$|(^|/)minio/mc$|(^|/)temporalio/`)

// appImage says an image could be the app's: it is not software the app
// uses, and not an official image of Docker Hub's library (node, python),
// which carries no app: it is on a registry of its own, or has a namespace
// once Docker Hub's host is taken off (index.docker.io/library/node is
// node).
func appImage(image string) bool {
	name := strings.ToLower(imageName(image))
	if usedImage.MatchString(image) || proxies[name] || dbImages.MatchString(image) || testImages.MatchString(image) {
		return false
	}
	if _, ok := backing[name]; ok {
		return false
	}
	host, rest := registryHost(image)
	if host != "" && !dockerHub[host] {
		return true // a registry of its own, not Docker Hub's library
	}
	return strings.Contains(strings.TrimPrefix(rest, "library/"), "/")
}

// registryHost splits an image into its registry host ("" for Docker Hub
// by default) and the rest: a first segment with a dot or a colon, or
// localhost, is a host.
func registryHost(image string) (string, string) {
	first, rest, ok := strings.Cut(strings.ToLower(image), "/")
	// A registry given by a variable (${REGISTRY:-ghcr.io}) is a host too.
	if ok && (strings.ContainsAny(first, ".:") || first == "localhost" || strings.HasPrefix(first, "${")) {
		return first, rest
	}
	return "", strings.ToLower(image)
}

// dockerHub are Docker Hub's hosts, where an image with no namespace is
// one of its library's.
var dockerHub = map[string]bool{"docker.io": true, "index.docker.io": true, "registry-1.docker.io": true}

// publicRegistries are hosts many owners share: their name says nothing of
// whose an image is.
var publicRegistries = map[string]bool{
	"docker.io": true, "index.docker.io": true, "registry-1.docker.io": true, "ghcr.io": true, "quay.io": true,
	"gcr.io": true, "mcr.microsoft.com": true, "public.ecr.aws": true, "cgr.dev": true, "registry.gitlab.com": true,
	"registry.k8s.io": true, "docker.elastic.co": true, "nvcr.io": true, "lscr.io": true,
}

// tenantRegistries are registry services that give each customer a host of
// its own, named first (acme.azurecr.io): only there does a host name say
// whose an image is.
var tenantRegistries = map[string]bool{"azurecr.io": true, "jfrog.io": true}

// ownImage says an image is the repository owner's: its namespace is the
// owner (ghcr.io/acme/web or acme/web for acme/shop), or its registry is
// the owner's own host at a registry service (acme.azurecr.io/web). Not its name, and not a registry many share
// (docker.io for the owner docker).
func ownImage(image, repo string) bool {
	owner, _, _ := strings.Cut(strings.ToLower(repo), "/")
	if owner == "" {
		return false
	}
	host, rest := registryHost(image)
	if label, rest, _ := strings.Cut(host, "."); label == owner && tenantRegistries[rest] && !publicRegistries[host] {
		return true
	}
	// The first namespace is whose it is; a later one (ghcr.io/someone/
	// acme/web) is the other owner's folder (#1294 low items).
	segs := strings.Split(rest, "/")
	return len(segs) > 1 && segs[0] == owner
}

// imagesOnly is what Add an app says when no part is built here and some
// part runs one of the app's own images (#1294): nothing is built, unless a
// part built here only in a profile is kept. "" otherwise: the app itself
// is still in the repository.
func imagesOnly(parts []Part, repo string) string {
	if hasBuild(parts) {
		return ""
	}
	found := false
	var profiled []string
	for _, x := range parts {
		switch {
		case x.Kind == KindImage && appImage(x.Image):
			// Only the owner's own images: any other (phpmyadmin, an
			// exporter) beside a Dockerfile keeps the part built here, so
			// no list can drop the app (#1303 review).
			if !ownImage(x.Image, repo) {
				return ""
			}
			found = true
		case x.Kind == KindLeftOut && x.KeepAs == KindBuild:
			profiled = append(profiled, x.Name)
		}
	}
	if !found {
		return ""
	}
	said := "Every part runs an image your CI builds; nothing is built here"
	if len(profiled) > 0 {
		return said + " unless you keep " + notify.Words(profiled) + ", built from the repository in a profile."
	}
	return said + "."
}

func hasBuild(parts []Part) bool {
	for _, x := range parts {
		if x.Kind == KindBuild {
			return true
		}
	}
	return false
}

func taken(parts []Part, name string) bool {
	for _, x := range parts {
		if x.Name == name {
			return true
		}
	}
	return false
}

// withComposeVars adds the variables kept parts read from ${NAME} in the
// Compose file that the example file does not list, so each is sorted too.
func withComposeVars(env []envLine, parts []Part) []envLine {
	have := map[string]bool{}
	for _, e := range env {
		have[e.Name] = true
	}
	// What each part's file says a typed setting's variable is without a
	// value, by variable, then by part (#1238).
	typedDefaults := map[string][][2]string{}
	unreadable := map[string]string{}
	for _, x := range parts {
		// A profiled part's variables are offered, for when it is kept.
		if x.Planned == nil || x.madeAs() == KindLeftOut || x.madeAs() == KindDatabase {
			continue
		}
		names := append([]string{}, x.Planned.Settings.RequiredVars...)
		for _, v := range x.Planned.Vars {
			names = append(names, mentioned(v)...)
		}
		// A setting the file writes with a variable (mem_limit:
		// ${VIDEO_WORKER_MEMORY:-3g}) is read from it at each deploy: the
		// variable is offered with the file's default (#1236).
		for _, k := range typedKeys(x) {
			e := x.Planned.Settings.FromVars[k]
			r := services.Interpolate(e, func(string) (string, bool) { return "", false })
			names = append(names, r.Uses...)
			if len(r.Uses) != 1 || len(r.Needs) > 0 {
				continue
			}
			n, d := r.Uses[0], strings.TrimSpace(r.Value)
			typedDefaults[n] = append(typedDefaults[n], [2]string{x.Name, d})
			if d != "" && !services.ReadableAlone(k, e) {
				unreadable[n] = d
			}
		}
		// A command or entrypoint written with ${NAME} is filled in at each
		// deploy (#1427): its variables are offered, with the file's default.
		for _, w := range commandWords(x) {
			r := services.Interpolate(w, func(string) (string, bool) { return "", false })
			names = append(names, r.Uses...)
			for n, d := range r.Defaults {
				typedDefaults[n] = append(typedDefaults[n], [2]string{x.Name, strings.TrimSpace(d)})
			}
		}
		for _, n := range names {
			if !have[n] {
				have[n] = true
				env = append(env, envLine{Name: n})
			}
		}
	}
	for i := range env {
		ds, ok := typedDefaults[env[i].Name]
		if !ok {
			continue
		}
		e := &env[i]
		e.typed = true
		if e.Value != "" {
			continue // the example's value is what the app is given
		}
		distinct := map[string]bool{}
		for _, d := range ds {
			distinct[d[1]] = true
		}
		switch {
		case unreadable[e.Name] != "":
			e.state, e.note = VarNeed, "The Compose file's default, "+unreadable[e.Name]+", cannot be used. Give a value such as 1g or 30s."
		case len(distinct) > 1:
			var each []string
			for _, d := range ds {
				v := d[1]
				if v == "" {
					v = "none"
				}
				each = append(each, d[0]+" "+v)
			}
			e.state, e.note = VarEmpty, "Left unset, so each part keeps its own default from the Compose file ("+strings.Join(each, ", ")+"). Set it to give them all one value."
		case ds[0][1] == "":
			e.state, e.note = VarEmpty, "Left unset: the Compose file does without it."
		default:
			e.state, e.note, e.Value = VarDefault, ds[0][1], ds[0][1]
		}
	}
	return env
}

// typedKeys are the settings a part's file writes with a variable, sorted.
func typedKeys(x Part) []string {
	if x.Planned == nil {
		return nil
	}
	keys := make([]string, 0, len(x.Planned.Settings.FromVars))
	for k := range x.Planned.Settings.FromVars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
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

// railpackLeftOut is the Railpack part of a repository with no code
// marker Stackstead knows: left out unless the person keeps it (#1707).
func railpackLeftOut(repo string) Part {
	what := "Built by Railpack, which works out how from its files"
	return Part{Name: partName(repo), Kind: KindLeftOut, KeepAs: KindBuild, KeepWhat: what, What: what,
		Builder: "railpack", Context: ".", Public: true, MemoryMB: 256}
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
	if installsAfterWholeCopy(readFile(df)) {
		p.Found = append(p.Found, installHint) // a hint only: nothing is changed (#1975)
	}
	if nextJS(base, readFile(path.Join(x.Context, "package.json"))) {
		x.MemoryMB = 512
	}
	fw := frameworkOf(base, x.Context, f.label)
	x.What = builtLine(fw, "`"+df+"`")
	if port > 0 {
		x.What += fmt.Sprintf(", answers on port %d", port)
		p.Found = append(p.Found, answering(fw, port))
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
	selfRun := selfRunPrefixes(parts)
	for _, x := range parts {
		if x.Kind == KindBuild && x.Public && port == 0 {
			port = x.Port
		}
		if x.Kind == KindDatabase {
			db[family(x.Engine)] = x.Engine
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
		case e.state != "":
			v.State, v.Note = e.state, e.note
			if e.state == VarDefault {
				v.Value = e.Value
			}
		case e.Name == "PORT" && port > 0:
			v.State, v.Note = VarSet, fmt.Sprintf("%d, from the Dockerfile", port)
		case limitName.MatchString(e.Name) && !e.typed:
			v.State, v.Note = VarOut, "Stackstead sets limits itself"
		case strings.Contains(e.Name, "DOKPLOY") || composeOnly[e.Name]:
			v.State, v.Note = VarOut, "Only the Compose file used it"
		case isDatabaseURL(e.Name, "postgres") && db["postgres"] != "":
			v.State, v.Note = VarSet, "Points at the PostgreSQL above"
		case isDatabaseURL(e.Name, "redis") && db["redis"] != "":
			v.State, v.Note = VarSet, "Points at the "+engineName(db["redis"])+" above"
		case e.Name == "APP_KEY" && e.Value == "":
			v.State, v.Note, v.made = VarSet, "Made by Stackstead as Laravel expects: base64: and 32 random bytes, sealed", true
		case ownSecret(e.Name) && e.Value == "" && strings.Contains(e.Name, "PASSWORD"):
			// The person signs in with it, so it is said where to read it (#1973).
			v.State, v.Note, v.made = VarSet, "Made by Stackstead: 48 random characters, sealed. Read it in the app's Variables to sign in, or type your own there", true
		case ownSecret(e.Name) && e.Value == "":
			v.State, v.Note, v.made = VarSet, "Made by Stackstead: 48 random characters, sealed", true
		case selfRunKey(e.Name, selfRun) && e.Value == "":
			// A service the stack runs itself takes any key it is started with (#1991).
			v.State, v.Note, v.made = VarSet, "Made by Stackstead for the service this app runs itself: 48 random characters, sealed. Keep it: the service needs the same key at every start", true
		case ownURLs[e.Name]:
			v.State, v.Note = VarSet, "This app's address: its Stackstead address, or the domain you give it"
		case isDatabaseAddress(e.Name) && !usable(e.Value):
			// The example's address is a developer's own; Stackstead fills it
			// when a database is linked (#899).
			v.State, v.Note = VarSet, "Set by Stackstead when you link a database"
		case e.Value != "" && !usable(e.Value):
			v.State, v.Note = VarNeed, "Its example value points at a developer's computer or is a placeholder. Give the real one."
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

var requiredMessage = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*):?\?([^}]*)\}`)

// markRequired marks each variable that needs a person's value and that a
// kept part's Compose file calls required, with the file's own message when
// it gave one (#895). A required name left empty only because of its prefix
// group is asked for after all (#1189).
func markRequired(vars []Var, parts []Part) {
	req, reason := map[string]bool{}, map[string]string{}
	// A profiled part's required names are required once it is kept (#1278).
	reqFor := map[string][]string{}
	for _, x := range parts {
		if x.Planned == nil || x.madeAs() == KindLeftOut || x.madeAs() == KindDatabase {
			continue
		}
		// A command's ${NAME:?message} is required too: Compose refuses to
		// start without it (#1427).
		required := slices.Clone(x.Planned.Settings.RequiredVars)
		for _, w := range commandWords(x) {
			for _, m := range requiredMessage.FindAllStringSubmatch(w, -1) {
				required = append(required, m[1])
				if msg := strings.TrimSpace(m[2]); msg != "" && reason[m[1]] == "" {
					reason[m[1]] = msg
				}
			}
		}
		for _, n := range slices.Compact(required) {
			if x.KeepAs != "" {
				reqFor[n] = append(reqFor[n], x.Name)
				continue
			}
			req[n] = true
		}
		for _, v := range x.Planned.Vars {
			for _, m := range requiredMessage.FindAllStringSubmatch(v.Value, -1) {
				if msg := strings.TrimSpace(m[2]); msg != "" && reason[m[1]] == "" {
					reason[m[1]] = msg
				}
			}
		}
	}
	for i := range vars {
		if !req[vars[i].Name] && len(reqFor[vars[i].Name]) > 0 {
			if vars[i].State == VarEmpty {
				vars[i].State, vars[i].Note, vars[i].emptyUnlessKept = VarNeed, "", true
			}
			if vars[i].State == VarNeed {
				vars[i].RequiredFor, vars[i].Reason = reqFor[vars[i].Name], reason[vars[i].Name]
			}
			continue
		}
		if !req[vars[i].Name] {
			continue
		}
		// A required name is matched whole: a value elsewhere in its prefix
		// group (S3_REGION=auto beside an empty S3_BUCKET) never makes it
		// optional (#1189).
		if vars[i].State == VarEmpty {
			vars[i].State, vars[i].Note = VarNeed, ""
		}
		if vars[i].State == VarNeed {
			vars[i].Required, vars[i].Reason = true, reason[vars[i].Name]
		}
	}
}

// isDatabaseAddress is a variable a link of PostgreSQL or Redis fills.
func isDatabaseAddress(name string) bool {
	return isDatabaseURL(name, "postgres") || isDatabaseURL(name, "redis")
}

var (
	// localValue is an address of the machine the file was written on.
	// 0.0.0.0 is left out on purpose: on a server it means "listen on every
	// address", which is what HOST=0.0.0.0 should keep saying (#928). Inside
	// a URL it is caught by zeroInURL below.
	localValue = regexp.MustCompile(`(?i)(^|[/@=\s])(localhost|127(\.\d{1,3}){3}|\[?::1\]?)([:/\s?]|$)`)
	// zeroInURL is 0.0.0.0 as the host of a URL: there it makes the container
	// connect to itself, so it is marked like localhost. The same 0.0.0.0 in
	// a host or bind variable (HOST=0.0.0.0, BIND_ADDR=0.0.0.0:8080) stays a
	// default (#957).
	zeroInURL = regexp.MustCompile(`(?i)://([^/@\s]*@)?0\.0\.0\.0([:/\s?]|$)`)
	// placeholderValue is a stand-in a developer meant to be replaced. A
	// <name> counts only when it is the whole value, so a sender such as
	// "Acme <hello@acme.com>" stays a default.
	placeholderValue = regexp.MustCompile(`(?i)placeholder|(^|[^a-z])change[-_ ]?me($|[^a-z])|(^|[^a-z])replace[-_ ]?me($|[^a-z])|your[-_]|^<[^>]+>$|^xxx+$`)
)

// usable reports whether an example value can be kept as a default on a
// server: it never points at the file's author's own computer, and is never
// a placeholder (#899).
func usable(value string) bool {
	return !localValue.MatchString(value) && !zeroInURL.MatchString(value) && !placeholderValue.MatchString(value)
}

func prefix(name string) string {
	p, _, _ := strings.Cut(name, "_")
	return p
}

func isDatabaseURL(name, engine string) bool {
	_, ok := dbAlias(name, engine)
	return ok
}

// dbAlias is the address a link fills that a variable means: DATABASE_URL
// for PostgreSQL and REDIS_URL for Redis are filled as they are; other
// names an app may read them by point at those. Valkey's link fills Redis's
// names (#864): its family is "redis".
func dbAlias(name, engine string) (string, bool) {
	switch engine {
	case "postgres":
		switch name {
		case "DATABASE_URL", "POSTGRES_URL", "POSTGRESQL_URL", "PG_URL":
			return "DATABASE_URL", true
		}
	case "redis":
		switch name {
		case "REDIS_URL", "REDIS_URI", "KV_URL":
			return "REDIS_URL", true
		}
	}
	return "", false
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

// commandWords are a part's entrypoint and command when its Compose file
// writes them to be filled in (#1427).
func commandWords(x Part) []string {
	if x.Planned == nil {
		return nil
	}
	var out []string
	if x.Planned.Settings.FillEntrypoint {
		out = append(out, x.Planned.Settings.EntrypointWords()...)
	}
	if x.Planned.Settings.FillCommand {
		out = append(out, x.Planned.Settings.CommandWords()...)
	}
	return out
}

// typedVars are the settings a part's Compose file writes with a variable,
// as written, in a steady order.
func typedVars(x Part) []string {
	if x.Planned == nil {
		return nil
	}
	keys := make([]string, 0, len(x.Planned.Settings.FromVars))
	for k := range x.Planned.Settings.FromVars {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, x.Planned.Settings.FromVars[k])
	}
	return out
}

// partNames are the parts' names.
func partNames(parts []Part) []string {
	out := make([]string, 0, len(parts))
	for _, x := range parts {
		out = append(out, x.Name)
	}
	return out
}

// overrideOf is the base Compose file that file only changes (an override,
// meant for -f base -f file), or "". Read alone, an override drops what the
// base holds, such as the database (#1144). It is one when every service it
// names is in the base and a service has no image and no build (it cannot
// run on its own, and does not extend another).
func overrideOf(file []byte, bases []string, readFile func(string) []byte) string {
	over := composeServices(file)
	if len(over) == 0 {
		return ""
	}
	for _, name := range bases {
		base := composeServices(readFile(name))
		if len(base) == 0 {
			continue
		}
		// A file whose every service has an image or a build runs on its
		// own: it is a whole production file, even when the development
		// file's services need a database it leaves out (a managed one,
		// say), never an override (#1270).
		// A service that reaches one only the base has (DATABASE_URL at
		// @db:5432) needs the base too, though it builds (#1270).
		inBase, partial := true, false
		for s, def := range over {
			if _, ok := base[s]; !ok {
				inBase = false
				break
			}
			if def["image"] == nil && def["build"] == nil && def["extends"] == nil {
				partial = true
			}
			for b := range base {
				if _, has := over[b]; !has && reaches(def["environment"], b) {
					partial = true
				}
			}
		}
		if inBase && partial {
			return name
		}
	}
	return ""
}

// reaches says whether a service's environment names host as an address:
// user@host:port, //host:port, host:port, or host alone.
func reaches(env any, host string) bool {
	var values []string
	switch e := env.(type) {
	case map[string]any:
		for _, v := range e {
			if s, ok := v.(string); ok {
				values = append(values, s)
			}
		}
	case []any:
		for _, v := range e {
			if s, ok := v.(string); ok {
				_, val, _ := strings.Cut(s, "=")
				values = append(values, val)
			}
		}
	}
	re := regexp.MustCompile(`(^|[@/])` + regexp.QuoteMeta(host) + `(:\d+|/|$)`)
	for _, v := range values {
		if re.MatchString(v) {
			return true
		}
	}
	return false
}

// composeServices are a Compose file's services as written.
func composeServices(file []byte) map[string]map[string]any {
	var doc struct {
		Services map[string]map[string]any `yaml:"services"`
	}
	if file == nil || yaml.Unmarshal(file, &doc) != nil {
		return nil
	}
	return doc.Services
}

// dbImages are the images of databases a development setup runs locally.
var dbImages = regexp.MustCompile(`(?i)(^|/)(postgres|postgresql|postgis|pgvector|timescaledb|mysql|mariadb|mongo|mongodb|mongodb-community-server|redis|redis-stack|redis-stack-server|valkey|keydb|memcached|clickhouse-server|clickhouse)([:@]|$)`)

// testImages are services only a developer's machine runs: mail catchers,
// cloud stand-ins, database browsers.
var testImages = regexp.MustCompile(`(?i)(^|/)(mailhog|mailpit|maildev|smtp4dev|localstack|adminer|pgadmin4|mockserver|wiremock)([:@]|$)`)

// devProfiles are profiles for tests and local tools.
var devProfiles = map[string]bool{"test": true, "tests": true, "testing": true, "dev": true, "development": true, "local": true, "debug": true, "tools": true}

// appDirs are where an image keeps the app, which a development file mounts
// the source over.
var codeDirs = map[string]bool{"src": true, "app": true, "lib": true, "server": true, "client": true}

var appDirs = []string{"/app", "/usr/src/app", "/usr/app", "/var/www", "/code", "/src", "/srv/app", "/opt/app", "/workspace", "/home/node/app"}

// localSigns says what in a Compose file shows a local development setup
// (#1270): a database's port published, the source mounted over the app,
// a test or dev profile, a mail catcher or other test service.
func localSigns(file []byte) []string {
	svcs := composeServices(file)
	names := make([]string, 0, len(svcs))
	for n := range svcs {
		names = append(names, n)
	}
	sort.Strings(names)
	var seen []string
	for _, n := range names {
		def := svcs[n]
		image, _ := def["image"].(string)
		if dbImages.MatchString(image) {
			if port, ok := publishedPort(def["ports"]); ok {
				if port == "" {
					seen = append(seen, "`"+n+"` publishes a port")
				} else {
					seen = append(seen, "`"+n+"` publishes port "+port)
				}
			}
		}
		if testImages.MatchString(image) {
			seen = append(seen, "`"+n+"` is a test service ("+image+")")
		}
		if m := sourceMount(def["volumes"]); m != "" {
			seen = append(seen, "`"+n+"` mounts the source (`"+m+"`)")
		}
		if prs, ok := def["profiles"].([]any); ok {
			for _, pr := range prs {
				if s, _ := pr.(string); devProfiles[strings.ToLower(s)] {
					seen = append(seen, "`"+n+"` is in the `"+s+"` profile")
					break
				}
			}
		}
	}
	return seen
}

// publishedPort is the first port a service publishes on the host; "" with
// true when an entry names no port of its own (long syntax with no target).
func publishedPort(v any) (string, bool) {
	list, _ := v.([]any)
	for _, x := range list {
		// Every entry of ports publishes, on a port of its own or any
		// free one; the port named is the database's own.
		switch p := x.(type) {
		case string:
			parts := strings.Split(p, ":")
			return strings.Split(parts[len(parts)-1], "/")[0], true
		case int:
			return strconv.Itoa(p), true
		case map[string]any:
			if t, ok := p["target"]; ok && t != nil {
				return fmt.Sprint(t), true
			}
			return "", true
		}
	}
	return "", false
}

// sourceMount is a bind mount of the repository over the app's folder, as
// written, or "".
func sourceMount(v any) string {
	list, _ := v.([]any)
	for _, x := range list {
		var src, dst, written string
		switch m := x.(type) {
		case string:
			parts := strings.Split(m, ":")
			if len(parts) < 2 {
				continue
			}
			src, dst, written = parts[0], parts[1], m
		case map[string]any:
			src, _ = m["source"].(string)
			dst, _ = m["target"].(string)
			written = src + ":" + dst
		}
		// The repository itself, or a folder of code, mounted over the
		// app: never a folder of data (./storage, ./uploads) or one file.
		for _, pwd := range []string{"${PWD}", "$PWD"} {
			if src == pwd || strings.HasPrefix(src, pwd+"/") {
				src = "." + strings.TrimPrefix(src, pwd)
			}
		}
		if !strings.HasPrefix(src, ".") {
			continue
		}
		clean := path.Clean(src)
		if clean == "." || clean == ".." || codeDirs[path.Base(clean)] || slices.Contains(appDirs, path.Clean(dst)) {
			return written
		}
	}
	return ""
}

// family is the engine whose addresses an engine's link fills: Valkey's are
// Redis's (#864).
func family(engine string) string {
	if proto.RedisLike(engine) {
		return proto.EngineRedis
	}
	return engine
}

// selfRunServices are images of services a stack may run itself, and the
// prefix of their variables (#1991).
var selfRunServices = []struct{ image, prefix string }{
	{"meilisearch", "MEILI_"}, {"typesense", "TYPESENSE_"}, {"minio", "MINIO_"},
}

// selfRunPrefixes are the variable prefixes of the services parts run.
func selfRunPrefixes(parts []Part) []string {
	var out []string
	for _, x := range parts {
		img := strings.ToLower(x.Image)
		for _, s := range selfRunServices {
			if strings.Contains(img, s.image) && !slices.Contains(out, s.prefix) {
				out = append(out, s.prefix)
			}
		}
	}
	return out
}

// selfRunKey says whether name is the key a self-run service is started with,
// which it takes whatever it is: a master key or a root password, and
// Typesense's API key. A key such a service derives from its master
// (MEILI_API_KEY) is never one (#1991).
func selfRunKey(name string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(name, p) && (strings.HasSuffix(name, "MASTER_KEY") || strings.HasSuffix(name, "ROOT_PASSWORD") || name == "TYPESENSE_API_KEY") {
			return true
		}
	}
	return false
}
