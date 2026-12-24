// Tests for reading a repository into a proposal (design
// 2026-11-21-add-an-app, sections 4 and 5): what Stackstead finds, the parts
// it proposes, and the variables sorted by who fills them.
package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dirReader serves a folder under testdata as a repository.
type dirReader struct {
	root  string
	extra []string // paths listed but not readable, for a long tree
}

func (d dirReader) Tree(_ context.Context, _ int64, _, _ string) ([]string, bool, error) {
	var out []string
	err := filepath.WalkDir(d.root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(d.root, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	return append(out, d.extra...), false, err
}

func (d dirReader) File(_ context.Context, _ int64, _, _, path string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(d.root, filepath.FromSlash(path)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoFile
	}
	return b, err
}

func read(t *testing.T, dir string, extra ...string) Proposal {
	t.Helper()
	p, err := Read(context.Background(), dirReader{root: filepath.Join("testdata", dir), extra: extra},
		Repo{InstallationID: 1, ID: 2, FullName: "iamkingsleyf/" + dir, DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func found(p Proposal) string { return strings.Join(p.Found, "\n") }

func part(t *testing.T, p Proposal, name string) Part {
	t.Helper()
	for _, x := range p.Parts {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no part %s in %+v", name, p.Parts)
	return Part{}
}

func TestReadDockerfileOnly(t *testing.T) {
	p := read(t, "plain")
	if len(p.Parts) != 1 {
		t.Fatalf("parts = %+v, want one", p.Parts)
	}
	x := p.Parts[0]
	if x.Kind != KindBuild || x.Dockerfile != "Dockerfile" || x.Context != "." || x.Port != 8080 || !x.Public || x.MemoryMB != 256 {
		t.Fatalf("part = %+v", x)
	}
	if x.Health == nil || x.Health.Kind != "http" || x.Health.Path != "/health" || x.Health.Port != 8080 {
		t.Fatalf("health = %+v", x.Health)
	}
	if !strings.Contains(found(p), "answering on port 8080") {
		t.Fatalf("found %q", found(p))
	}
}

func TestProposalWithoutDockerfile(t *testing.T) {
	p := read(t, "bare")
	if len(p.Parts) != 1 || p.Parts[0].Builder != "railpack" || p.Parts[0].Port != 0 {
		t.Fatalf("parts = %+v", p.Parts)
	}
	if !strings.Contains(found(p), "No Dockerfile: Stackstead builds it with Railpack. Say which port it answers on.") {
		t.Fatalf("found %q", found(p))
	}
}

func TestParseDockerfile(t *testing.T) {
	for _, c := range []struct {
		file string
		port int
	}{
		{"FROM a AS b\nEXPOSE 9999\nFROM c\nEXPOSE 3000/tcp\n", 3000},
		{"FROM node:20\nEXPOSE 5000 5001\n", 5000},
		{"FROM node:20\nCMD node x\n", 0},
		{"from node:20\nexpose 4000\n", 4000},
	} {
		if port, _, _ := parseDockerfile([]byte(c.file)); port != c.port {
			t.Errorf("parseDockerfile(%q) port = %d, want %d", c.file, port, c.port)
		}
	}
	_, h, base := parseDockerfile([]byte("FROM node:20 AS deps\nFROM node:24-slim\nHEALTHCHECK CMD wget -qO- http://127.0.0.1:3000/api/health\n"))
	if h == nil || h.Kind != "http" || h.Path != "/api/health" || h.Port != 3000 || base != "node:24-slim" {
		t.Fatalf("health %+v base %q", h, base)
	}
	if _, h, _ := parseDockerfile([]byte("FROM x\nHEALTHCHECK CMD pg_isready\n")); h == nil || h.Kind != "exec" || strings.Join(h.Command, " ") != "pg_isready" {
		t.Fatalf("exec health %+v", h)
	}
}

func TestParseEnvExample(t *testing.T) {
	got := parseEnvExample([]byte("# comment\nexport A=1\nB=\n\nC = \"x\"\nnot a line\nB=again\n"))
	if strings.Join(names(got), ",") != "A,B,C" || got[0].Value != "1" || got[1].Value != "" || got[2].Value != "x" {
		t.Fatalf("got %+v", got)
	}
}

func names(vs []envLine) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Name)
	}
	return out
}

// #2011: a big repository is read from its own files, wherever they stand in
// GitHub's list: Bingegy's Compose file was number 3,223 of 5,268.
func TestABigRepositoryKeepsItsComposeFile(t *testing.T) {
	files := map[string]string{
		"docker-compose.yml": "services:\n  web:\n    build: ./web\n    ports: ['3000:3000']\n  db:\n    image: postgres:18\n",
		"web/Dockerfile":     "FROM node:22\nEXPOSE 3000\n",
		".env.example":       "API_TOKEN=\n",
	}
	for i := range 5000 {
		files[fmt.Sprintf("apps/x%04d.go", i)] = ""
	}
	p := readRepo(t, repoOf(t, files))
	if len(p.Parts) != 2 || part(t, p, "web").Dockerfile != "web/Dockerfile" || vars(p)["API_TOKEN"].Name == "" {
		t.Fatalf("parts %+v, vars %+v", p.Parts, p.Vars)
	}
	if strings.Contains(found(p)+strings.Join(p.Warnings, " "), "more files than") {
		t.Fatal("warned of a list GitHub gave whole")
	}
}

func vars(p Proposal) map[string]Var {
	m := map[string]Var{}
	for _, v := range p.Vars {
		m[v.Name] = v
	}
	return m
}

func TestReadHappy(t *testing.T) {
	p := read(t, "happy")
	if !strings.Contains(found(p), "Found the Dockerfile in `app/`, not at the top") || !strings.Contains(found(p), "answering on port 3000") {
		t.Fatalf("found %q", found(p))
	}
	app := part(t, p, "app")
	if app.Kind != KindBuild || app.Dockerfile != "app/Dockerfile" || app.Context != "app" || app.Port != 3000 || app.MemoryMB != 512 || !app.Public {
		t.Fatalf("app = %+v", app) // 512 MB: the Compose file's own limit wins
	}
	if ng := part(t, p, "nginx"); ng.Kind != KindLeftOut || !strings.Contains(ng.What, "Stackstead's own proxy") {
		t.Fatalf("nginx = %+v", ng)
	}
	v := vars(p)
	if v["FAL_KEY"].State != VarNeed || v["PORT"].State != VarSet || v["NGINX_CPU_LIMIT"].State != VarOut || v["STACK_SLUG"].State != VarOut {
		t.Fatalf("vars = %+v", p.Vars)
	}
}

func TestReadTelema(t *testing.T) {
	p := read(t, "telema")
	web, worker := part(t, p, "web"), part(t, p, "worker")
	if web.Kind != KindBuild || web.Dockerfile != "Dockerfile" || web.Port != 3000 || !web.Public || web.MemoryMB != 512 {
		t.Fatalf("web = %+v", web)
	}
	if worker.Kind != KindBuild || worker.Public || strings.Join(worker.Command, " ") != "node worker.js" {
		t.Fatalf("worker = %+v", worker)
	}
	if pg := part(t, p, "postgres"); pg.Kind != KindDatabase || pg.Engine != "postgres" || pg.Version != "18" || pg.MemoryMB != 512 {
		t.Fatalf("postgres = %+v", pg)
	}
	if r := part(t, p, "redis"); r.Kind != KindDatabase || r.MemoryMB != 128 {
		t.Fatalf("redis = %+v", r)
	}
	if m := part(t, p, "minio"); m.Kind != KindImage || m.Public {
		t.Fatalf("minio = %+v", m)
	}
	v := vars(p)
	for name, want := range map[string]string{"DATABASE_URL": VarSet, "REDIS_URL": VarSet, "BETTER_AUTH_SECRET": VarSet, "BETTER_AUTH_URL": VarSet,
		"GOOGLE_CLIENT_ID": VarNeed, "ZEPTOMAIL_SMTP_HOST": VarEmpty, "ZEPTOMAIL_SMTP_PORT": VarDefault, "S3_REGION": VarDefault} {
		if v[name].State != want {
			t.Errorf("%s = %s, want %s", name, v[name].State, want)
		}
	}
	if v["DATABASE_URL"].Note != "Points at the PostgreSQL above" {
		t.Fatalf("DATABASE_URL note %q", v["DATABASE_URL"].Note)
	}
}

func TestBrokenComposeFallsBack(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services: [this is: not valid"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM nginx\nEXPOSE 80\n"), 0o600)
	p, err := Read(context.Background(), dirReader{root: dir}, Repo{FullName: "acme/site", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Parts) != 1 || p.Parts[0].Port != 80 || len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "The Compose file could not be read") ||
		!strings.Contains(p.Warnings[0], "Dockerfile was used instead") || strings.Contains(found(p), "Compose file could not") {
		t.Fatalf("proposal = %+v", p)
	}
}

// The app standard: a proxy built from the repository (FROM nginx) in front
// of the app is left out like a ready-made one, and what its config did is
// said, with what only the app can do on its To do list.
func TestReadHappyAppliesTheStandard(t *testing.T) {
	p := read(t, "happy")
	ng := part(t, p, "nginx")
	if ng.Kind != KindLeftOut {
		t.Fatalf("nginx = %+v, want left out", ng)
	}
	did := strings.Join(ng.Did, "\n")
	for _, want := range []string{"compressed", "security headers", "uploads up to 40 MB", "cache headers", "hidden files"} {
		if !strings.Contains(did, want) {
			t.Errorf("did %q is missing %q", did, want)
		}
	}
	if app := part(t, p, "app"); !app.Public || app.Port != 3000 {
		t.Fatalf("app = %+v, want the address", app)
	}
	todo := strings.Join(p.Todo, "\n")
	if !strings.Contains(todo, "cache headers") || !strings.Contains(todo, "hidden files") {
		t.Fatalf("to do %q", todo)
	}
}

// #897: a repository with no example file sends every list as [], never null,
// so the dashboard can read it. Teme's installer keeps its Compose file in a
// folder and has no .env.example and no Dockerfile at the top.
func TestReadSendsEveryListAsAList(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "compose"), 0o700)
	_ = os.WriteFile(filepath.Join(dir, "compose", "teme.yml"), []byte("services:\n  teme:\n    image: nginx\n"), 0o600)
	p, err := Read(context.Background(), dirReader{root: dir}, Repo{FullName: "acme/teme", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(p)
	var m map[string]json.RawMessage
	_ = json.Unmarshal(b, &m)
	for _, k := range []string{"found", "parts", "variables", "notes", "todo", "warnings"} {
		if string(m[k]) == "null" || m[k] == nil {
			t.Errorf("%s = %s, want a list", k, m[k])
		}
	}
}

// #899: an example value that points at the author's own computer, or is a
// placeholder, is never kept as a default. A database address is left for
// Stackstead's link; anything else needs a real value.
func TestExampleLocalhostAndPlaceholdersAreNotDefaults(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env.example"), []byte(
		"DATABASE_URL=postgresql://telema:telema@localhost:5432/telema\n"+
			"REDIS_URL=redis://127.0.0.1:6379\n"+
			"S3_ENDPOINT=http://localhost:9000\n"+
			"GOOGLE_CLIENT_ID=local-dev-placeholder\n"+
			"APP_NAME=Telema\n"+
			"HOSTNAME=0.0.0.0\n"+
			"HOST=0.0.0.0\n"+
			"BIND_ADDR=0.0.0.0:8080\n"+
			"API_URL=http://0.0.0.0:3000\n"+
			"AUTH_URL=https://user:pw@0.0.0.0/x\n"+
			"MAIL_FROM=\"Telema <hello@telema.com>\"\n"+
			"QUEUE=exchange_messages\n"+
			"SESSION_SALT=my_change_me\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM node\nEXPOSE 3000\n"), 0o600)
	p, err := Read(context.Background(), dirReader{root: dir}, Repo{FullName: "acme/telema", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	v := map[string]Var{}
	for _, x := range p.Vars {
		v[x.Name] = x
	}
	for name, want := range map[string]string{"DATABASE_URL": VarSet, "REDIS_URL": VarSet, "S3_ENDPOINT": VarNeed, "GOOGLE_CLIENT_ID": VarNeed, "APP_NAME": VarDefault, "HOSTNAME": VarDefault, "HOST": VarDefault, "BIND_ADDR": VarDefault, "API_URL": VarNeed, "AUTH_URL": VarNeed, "MAIL_FROM": VarDefault, "QUEUE": VarDefault, "SESSION_SALT": VarNeed} {
		if v[name].State != want {
			t.Errorf("%s = %q, want %q", name, v[name].State, want)
		}
		if v[name].State == VarNeed || v[name].State == VarSet {
			if v[name].Value != "" {
				t.Errorf("%s kept its example value", name)
			}
		}
	}
}

// #894: a Compose file the planner refuses is shown as a warning with its
// whole reason (every line) and the services it holds, never as a "found" tick.
func TestComposeRefusedWarnsWithEveryLineAndTheServices(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  app:\n    image: nginx\n    ports: [\"80:80\"]\n    deploy:\n      resources: nope\n  redis:\n    image: redis:7\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM nginx\nEXPOSE 80\n"), 0o600)
	p, err := Read(context.Background(), dirReader{root: dir}, Repo{FullName: "acme/site", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Warnings) != 1 {
		t.Fatalf("warnings = %q", p.Warnings)
	}
	w := p.Warnings[0]
	if !strings.Contains(w, "Left out because of this: app, redis.") || !strings.Contains(w, "\n") || strings.Count(w, "\n") < 2 {
		t.Fatalf("warning = %q, want the whole reason and the services left out", w)
	}
}

// #1094: a repository that keeps its production shape in
// docker-compose.prod.yml is read from that file, not from the development
// stack beside it, and the page is told which file was used.
func TestReadPrefersProductionCompose(t *testing.T) {
	p := read(t, "bingegy")
	if p.ComposeFile != "docker-compose.prod.yml" {
		t.Fatalf("read %q, want docker-compose.prod.yml", p.ComposeFile)
	}
	if len(p.ComposeFiles) != 2 || p.ComposeFiles[1] != "docker-compose.yml" {
		t.Fatalf("files = %v", p.ComposeFiles)
	}
	for _, name := range []string{"web", "worker", "postgres", "redis"} {
		part(t, p, name)
	}
	if got := found(p); !strings.Contains(got, "Read `docker-compose.prod.yml`, which describes production; `docker-compose.yml` looks like local development.") {
		t.Fatalf("found = %s", got)
	}
}

// Choosing the development file reads it instead.
func TestReadHonoursChosenComposeFile(t *testing.T) {
	p, err := Read(context.Background(), dirReader{root: filepath.Join("testdata", "bingegy")},
		Repo{InstallationID: 1, ID: 2, FullName: "iamkingsleyf/bingegy", DefaultBranch: "main", ComposeFile: "docker-compose.yml"})
	if err != nil {
		t.Fatal(err)
	}
	if p.ComposeFile != "docker-compose.yml" || p.ComposeFiles[0] != "docker-compose.yml" {
		t.Fatalf("read %q of %v", p.ComposeFile, p.ComposeFiles)
	}
}

// A Compose Valkey becomes a Valkey Stackstead runs, small like a Redis,
// and REDIS_URL points at it (#864).
func TestReadValkeyFillsRedisURL(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env.example"), []byte("REDIS_URL=redis://127.0.0.1:6379\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  cache:\n    image: valkey/valkey:7.2\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM node\nEXPOSE 3000\n"), 0o600)
	p, err := Read(context.Background(), dirReader{root: dir}, Repo{FullName: "acme/site", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	c := part(t, p, "cache")
	if c.Kind != KindDatabase || c.Engine != "valkey" || c.Version != "8" || c.MemoryMB != 128 || !strings.Contains(c.What, "A Valkey Stackstead runs") {
		t.Fatalf("cache = %+v", c)
	}
	for _, v := range p.Vars {
		if v.Name == "REDIS_URL" && (v.State != VarSet || v.Note != "Points at the Valkey above") {
			t.Fatalf("REDIS_URL = %+v", v)
		}
	}
}

// #1682: when Stackstead runs the MariaDB, the Compose file's DB_PASSWORD
// and DB_ROOT_PASSWORD are used only by the database's own settings and by
// the app's WORDPRESS_DB_PASSWORD, which the link replaces. None of them is
// asked of the person: Add app would block Create on a value that goes
// unused.
func TestManagedMariaDBAsksForNoPassword(t *testing.T) {
	p := read(t, "wordpress-mariadb")
	if k := part(t, p, "mariadb").Kind; k != KindDatabase {
		t.Fatalf("mariadb is a %s part, want a database Stackstead runs", k)
	}
	for _, v := range p.Vars {
		if (v.Name == "DB_PASSWORD" || v.Name == "DB_ROOT_PASSWORD") && (v.State == VarNeed || v.Required) {
			t.Errorf("%s is asked of the person (%s, required %v), but the database Stackstead runs and its link replace it", v.Name, v.State, v.Required)
		}
	}
}

// #1973: Stackstead makes the app's own secrets (a SECRET, an ENCRYPTION_KEY,
// a SIGNING_KEY, the password of the owner or admin the app creates itself),
// even when the Compose file calls them required. Keys and passwords another
// service gives (Stripe, OpenAI, AWS, a client secret, a database's) still ask.
func TestTheAppsOwnSecretsAreMadeOthersAsk(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, ".env.example"), []byte(
		"ENCRYPTION_KEY=\nJWT_SIGNING_KEY=\nCOOKIE_SECRET=\nOWNER_PASSWORD=\nADMIN_PASSWORD=\n"+
			"STRIPE_SECRET_KEY=\nOPENAI_API_KEY=\nAWS_SECRET_ACCESS_KEY=\nGITHUB_CLIENT_SECRET=\nSMTP_PASSWORD=\nPOSTGRES_PASSWORD=\nSTRIPE_WEBHOOK_SECRET=\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM node\nEXPOSE 3000\n"), 0o600)
	_ = os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  web:\n    build: .\n    environment:\n      ENCRYPTION_KEY: ${ENCRYPTION_KEY:?a secret of 32 characters or more}\n      OWNER_PASSWORD: ${OWNER_PASSWORD:?the owner's password}\n"), 0o600)
	p, err := Read(context.Background(), dirReader{root: dir}, Repo{FullName: "acme/biobele", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	v := map[string]Var{}
	for _, x := range p.Vars {
		v[x.Name] = x
	}
	for _, name := range []string{"ENCRYPTION_KEY", "JWT_SIGNING_KEY", "COOKIE_SECRET", "OWNER_PASSWORD", "ADMIN_PASSWORD"} {
		if v[name].State != VarSet || !strings.HasPrefix(v[name].Note, "Made by Stackstead") {
			t.Errorf("%s = %+v, want made by Stackstead", name, v[name])
		}
	}
	if !strings.Contains(v["OWNER_PASSWORD"].Note, "Variables") {
		t.Errorf("a made sign-in password does not say where to read it: %q", v["OWNER_PASSWORD"].Note)
	}
	for _, name := range []string{"STRIPE_SECRET_KEY", "OPENAI_API_KEY", "AWS_SECRET_ACCESS_KEY", "GITHUB_CLIENT_SECRET", "SMTP_PASSWORD", "POSTGRES_PASSWORD", "STRIPE_WEBHOOK_SECRET"} {
		if v[name].State == VarSet {
			t.Errorf("%s is made, but only its own service can give it", name)
		}
	}
}

// #1991: a service the stack runs itself (Meilisearch here) has its master key
// made like the app's own; one only a hosted service gives still asks, and a
// key that service derives from its master (MEILI_API_KEY) is never made.
func TestASelfRunServicesMasterKeyIsMade(t *testing.T) {
	read := func(compose string) map[string]Var {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, ".env.example"), []byte("MEILI_MASTER_KEY=\nMEILI_API_KEY=\n"), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM node\nEXPOSE 3000\n"), 0o600)
		_ = os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(compose), 0o600)
		p, err := Read(context.Background(), dirReader{root: dir}, Repo{FullName: "acme/plantnimals", DefaultBranch: "main"})
		if err != nil {
			t.Fatal(err)
		}
		v := map[string]Var{}
		for _, x := range p.Vars {
			v[x.Name] = x
		}
		return v
	}
	self := read("services:\n  web:\n    build: .\n    environment:\n      MEILI_MASTER_KEY: ${MEILI_MASTER_KEY:?made for you}\n" +
		"  meilisearch:\n    image: getmeili/meilisearch:v1.12\n    environment:\n      MEILI_MASTER_KEY: ${MEILI_MASTER_KEY:?made for you}\n")
	if v := self["MEILI_MASTER_KEY"]; v.State != VarSet || !strings.HasPrefix(v.Note, "Made by Stackstead") {
		t.Errorf("MEILI_MASTER_KEY with Meilisearch in the stack = %+v, want made", v)
	}
	if self["MEILI_API_KEY"].State == VarSet {
		t.Error("MEILI_API_KEY is made, but Meilisearch derives it from the master key")
	}
	hosted := read("services:\n  web:\n    build: .\n")
	if hosted["MEILI_MASTER_KEY"].State == VarSet {
		t.Error("MEILI_MASTER_KEY is made with no Meilisearch in the stack: only the hosted service can give it")
	}
}

// #1975: a Dockerfile that copies the whole repository before it installs
// packages reinstalls them on every change; the proposal says how to keep
// them, and says nothing of one that copies the manifest first.
func TestDockerfileInstallingAfterCopyingEverythingGetsAHint(t *testing.T) {
	for _, c := range []struct {
		file string
		hint bool
	}{
		{"FROM node:22\nWORKDIR /app\nCOPY . .\nRUN npm ci\nEXPOSE 3000\n", true},
		{"FROM python:3.13\nCOPY . /app\nRUN pip install -r /app/requirements.txt\nEXPOSE 8000\n", true},
		{"FROM node:22\nWORKDIR /app\nCOPY package.json package-lock.json ./\nRUN npm ci\nCOPY . .\nEXPOSE 3000\n", false},
		{"FROM node:22\nCOPY . .\nRUN --mount=type=cache,target=/root/.npm npm ci\nEXPOSE 3000\n", false},
		// A later stage that copies everything after the install stage is fine.
		{"FROM node:22 AS deps\nCOPY package.json ./\nRUN npm install\nFROM node:22\nCOPY . .\nEXPOSE 3000\n", false},
	} {
		dir := t.TempDir()
		_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte(c.file), 0o600)
		p, err := Read(context.Background(), dirReader{root: dir}, Repo{FullName: "acme/app", DefaultBranch: "main"})
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Contains(strings.Join(p.Found, "\n"), "installs its packages again")
		if got != c.hint {
			t.Errorf("%q: hint %v, want %v; found %q", c.file, got, c.hint, p.Found)
		}
	}
}

// #2081: the address of a part is Stackstead's to set, by name: never asked for.
func TestAPartsOwnAddressIsNotAskedFor(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n" +
			"  jobs:\n    build: .\n    command: node jobs.js\n    environment:\n      DASHBOARD_URL: ${STACKSTEAD_URL_WEB:?the address of web}\n      OTHER: ${STACKSTEAD_URL_GONE:?no such part}\n",
		"Dockerfile": "FROM node:22\nEXPOSE 3000\n",
	}))
	got := vars(p)
	if v := got["STACKSTEAD_URL_WEB"]; v.State != VarSet || !strings.Contains(v.Note, "web's address") {
		t.Fatalf("STACKSTEAD_URL_WEB = %+v", v)
	}
	if v := got["STACKSTEAD_URL_GONE"]; v.State != VarNeed || !v.Required {
		t.Fatalf("STACKSTEAD_URL_GONE = %+v", v)
	}
}
