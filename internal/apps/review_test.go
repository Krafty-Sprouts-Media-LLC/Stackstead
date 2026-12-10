// Tests for the final review's findings (Add an app, 2026-11-21): each
// reproduces one finding before its fix.
package apps

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// repoOf writes files into a folder and serves it as a repository.
func repoOf(t *testing.T, files map[string]string) dirReader {
	t.Helper()
	dir := t.TempDir()
	for p, body := range files {
		full := filepath.Join(dir, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(full), 0o700)
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dirReader{root: dir}
}

func readRepo(t *testing.T, r Reader) Proposal {
	t.Helper()
	p, err := Read(context.Background(), r, Repo{FullName: "acme/shop", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

const webAndDB = "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    depends_on: [db]\n  db:\n    image: postgres:18\n"

// Finding 2: a version Stackstead does not run becomes the one it does, and says so.
func TestUnofferedDatabaseVersions(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  cache:\n    image: redis:7-alpine\n  db:\n    image: postgres:15\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	if c := part(t, p, "cache"); c.Version != "8" {
		t.Fatalf("redis version %q, want 8", c.Version)
	}
	if d := part(t, p, "db"); d.Version != "18" {
		t.Fatalf("postgres version %q, want 18", d.Version)
	}
	if len(p.Warnings) == 0 || !strings.Contains(strings.Join(p.Warnings, "\n"), "Redis 7 is not one Stackstead runs: it runs Redis 8") {
		t.Fatalf("warnings %q", p.Warnings)
	}
}

// Finding 12: a Compose file with only databases still gets the app itself.
func TestComposeWithoutTheAppAddsIt(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.yml": "services:\n  db:\n    image: postgres:18\n",
		"Dockerfile":         "FROM node:20\nEXPOSE 3000\n",
	}))
	if x := part(t, p, "shop"); x.Kind != KindBuild || x.Port != 3000 || !x.Public {
		t.Fatalf("app part %+v", x)
	}
}

// Finding 13: env_file does not throw the Compose file away.
func TestEnvFileIsIgnored(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    env_file: .env\n    ports: ['3000:3000']\n  db:\n    image: postgres:18\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	if d := part(t, p, "db"); d.Kind != KindDatabase {
		t.Fatalf("db %+v", d)
	}
}

// errReader fails every file read but the tree.
type errReader struct{ dirReader }

func (e errReader) File(context.Context, int64, string, string, string) ([]byte, error) {
	return nil, errors.New("GitHub answered 502")
}

// Finding 5: a failed read is an error, not a missing file.
func TestFailedReadIsAnError(t *testing.T) {
	r := errReader{repoOf(t, map[string]string{"compose.yaml": "services: {}\n", "Dockerfile": "FROM x\n"})}
	if _, err := Read(context.Background(), r, Repo{FullName: "acme/shop"}); err == nil || !strings.Contains(err.Error(), "502") {
		t.Fatalf("err = %v", err)
	}
}

// Finding 7: a changed port moves the health check with it.
func TestChangedPortMovesHealth(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{"Dockerfile": "FROM node:20\nEXPOSE 3000\n"}))
	if err := apply(&p, []Part{{Name: "shop", Kind: KindBuild, Port: 8080, Public: true}}); err != nil {
		t.Fatal(err)
	}
	if h := p.Parts[0].Health; h == nil || h.Port != 8080 {
		t.Fatalf("health %+v", h)
	}
	q := readRepo(t, repoOf(t, map[string]string{"index.js": "x", "package.json": "{}"}))
	if err := apply(&q, []Part{{Name: "shop", Kind: KindBuild, Port: 5000, Public: true}}); err != nil {
		t.Fatal(err)
	}
	if h := q.Parts[0].Health; h == nil || h.Kind != "http" || h.Port != 5000 || !q.Parts[0].Public {
		t.Fatalf("railpack part %+v health %+v", q.Parts[0], h)
	}
}

// Finding 14: a part on the web needs a port before the app is made.
func TestPublicPartNeedsAPort(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{"index.js": "x", "package.json": "{}"}))
	if err := apply(&p, []Part{{Name: "shop", Kind: KindBuild, Public: true}}); err == nil || err.Error() != "Say which port shop answers on." {
		t.Fatalf("err = %v", err)
	}
}

// Finding 8: a variable the Compose file needs but .env.example does not
// list is asked for.
func TestComposeVariablesAreAskedFor(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      STRIPE_KEY: ${STRIPE_KEY}\n      DATABASE_URL: ${DATABASE_URL}\n  db:\n    image: postgres:18\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	v := vars(p)
	if v["STRIPE_KEY"].State != VarNeed || v["DATABASE_URL"].State != VarSet {
		t.Fatalf("vars %+v", p.Vars)
	}
}

// Findings 8 and 9: a part keeps its own literal values; only copies that
// point at their own name are dropped. A name the Compose file requires stays
// required even when its prefix group has a value (#1189 replaced "names left
// empty are not required").
func TestPartVariablesKept(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      NODE_ENV: production\n      DATABASE_URL: ${DATABASE_URL}\n      MAIL_HOST: ${MAIL_HOST}\n  db:\n    image: postgres:18\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		".env.example": "NODE_ENV=development\nMAIL_PORT=587\nMAIL_HOST=\n",
	}))
	ps := partService(part(t, p, "web"), p)
	got := map[string]string{}
	for _, v := range ps.Vars {
		got[v.Name] = v.Value
	}
	if got["NODE_ENV"] != "production" {
		t.Fatalf("NODE_ENV dropped: %+v", ps.Vars)
	}
	if _, ok := got["DATABASE_URL"]; ok {
		t.Fatalf("self-reference kept: %+v", ps.Vars)
	}
	mail := false
	for _, n := range ps.Settings.RequiredVars {
		if n == "DATABASE_URL" {
			t.Fatalf("required %v", ps.Settings.RequiredVars)
		}
		mail = mail || n == "MAIL_HOST"
	}
	if !mail {
		t.Fatalf("MAIL_HOST not required: %v", ps.Settings.RequiredVars)
	}
}

// Findings 1, 3, 4, 10, 11: databases outside the group with their memory;
// aliases point at the link's address; PUBLIC_URL is left to Stackstead;
// pasted values are sealed.
func TestCreateReviewFixes(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yaml": webAndDB,
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		".env.example": "POSTGRES_URL=\nPUBLIC_URL=\nAPI_URL=\n",
	})
	w := newCWorld(t, r)
	ctx := context.Background()
	out, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Values: map[string]string{"API_URL": "https://u:p@api.example.com"}})
	if err != nil {
		t.Fatal(err)
	}
	var group *uuid.UUID
	var settings []byte
	_ = w.pool.QueryRow(ctx, `select group_id, settings from services where name = 'db'`).Scan(&group, &settings)
	var s struct{ MemoryBytes int64 }
	_ = json.Unmarshal(settings, &s)
	if group != nil || s.MemoryBytes != 512<<20 {
		t.Fatalf("db group %v memory %d", group, s.MemoryBytes)
	}
	raw, _ := json.Marshal(out)
	var o struct {
		DatabaseIDs []string          `json:"databaseIds"`
		Services    map[string]string `json:"services"`
	}
	_ = json.Unmarshal(raw, &o)
	// The database web reaches is started by the app's first deploy, which
	// takes it along; started alone as well, the app's deploy was refused as
	// overlapping (owner's test of Telema, 2026-11-30).
	if len(o.DatabaseIDs) != 0 || o.Services["web"] == "" || o.Services["db"] == "" {
		t.Fatalf("a linked database is still started on its own: output %s", raw)
	}
	var expand bool
	_ = w.pool.QueryRow(ctx, `select coalesce(next ->> 'expand', 'false') = 'true' from variables where name = 'POSTGRES_URL'`).Scan(&expand)
	if !expand {
		t.Fatal("POSTGRES_URL does not point at DATABASE_URL")
	}
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from variables where name = 'PUBLIC_URL'`).Scan(&n)
	if n != 0 {
		t.Fatal("PUBLIC_URL was set over Stackstead's own")
	}
	var secret bool
	_ = w.pool.QueryRow(ctx, `select (next ->> 'secret')::boolean from variables where name = 'API_URL'`).Scan(&secret)
	if !secret {
		t.Fatal("a pasted value was stored unsealed")
	}
}

// Finding 5: a repository changed between reading and making is refused.
func TestChangedRepositoryRefused(t *testing.T) {
	w := newCWorld(t, reader("happy"))
	in := happyInput(w)
	in.Parts = append(in.Parts, Part{Name: "gone", Kind: KindBuild})
	if _, err := w.create(in); err == nil || !strings.Contains(err.Error(), "changed since it was read") {
		t.Fatalf("err = %v", err)
	}
}

// #895: a variable the Compose file calls required is marked Required, with
// the file's own message; one with a default or only in .env.example is not.
func TestRequiredVariablesAreMarked(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?choose a database password}\n      LICENSE_CODE: ${LICENSE_CODE}\n      NICE: ${NICE:-yes}\n      STRIPE_KEY: ${STRIPE_KEY:-}\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		".env.example": "FAL_KEY=\n",
	}))
	v := vars(p)
	if !v["POSTGRES_PASSWORD"].Required || v["POSTGRES_PASSWORD"].Reason != "choose a database password" {
		t.Errorf("POSTGRES_PASSWORD = %+v, want required with the file's message", v["POSTGRES_PASSWORD"])
	}
	if !v["LICENSE_CODE"].Required {
		t.Errorf("LICENSE_CODE = %+v, want required", v["LICENSE_CODE"])
	}
	if v["FAL_KEY"].Required || v["FAL_KEY"].State != VarNeed {
		t.Errorf("FAL_KEY = %+v, want needed but not required", v["FAL_KEY"])
	}
	if v["NICE"].Required {
		t.Errorf("NICE has a default and must not be required")
	}
}

// #1189: a name the Compose file calls required is always needed, whatever
// its prefix group holds. Telema's .env.example had S3_REGION=auto beside
// four empty S3_ names its Compose file marks :?, and Add an app called them
// optional.
func TestRequiredIsNeededWhateverItsPrefixHolds(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      S3_BUCKET: ${S3_BUCKET:?S3_BUCKET is required}\n      S3_REGION: ${S3_REGION:-auto}\n      SMTP_PASS: ${SMTP_PASS:-}\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		".env.example": "S3_REGION=auto\nS3_BUCKET=\nSMTP_HOST=smtp.example.com\nSMTP_PASS=\n",
	}))
	v := vars(p)
	if got := v["S3_BUCKET"]; got.State != VarNeed || !got.Required || got.Reason != "S3_BUCKET is required" {
		t.Errorf("S3_BUCKET = %+v, want needed and required with the file's message", got)
	}
	// A name the file does not call required still follows its group.
	if got := v["SMTP_PASS"]; got.State != VarEmpty || got.Required {
		t.Errorf("SMTP_PASS = %+v, want left empty like its group", got)
	}
}

// A database no part reaches is not taken along by the app's deploy, so it
// is still started on its own (owner's test of Telema, 2026-11-30).
func TestUnlinkedDatabaseStartedAlone(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    depends_on: [db]\n  db:\n    image: postgres:18\n  cache:\n    image: redis:8\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	})
	w := newCWorld(t, r)
	out, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	var o struct {
		DatabaseIDs []string          `json:"databaseIds"`
		Services    map[string]string `json:"services"`
	}
	_ = json.Unmarshal(raw, &o)
	if len(o.DatabaseIDs) != 1 || o.DatabaseIDs[0] != o.Services["cache"] {
		t.Fatalf("want only the database web does not reach (cache) started alone: %s", raw)
	}
}

// A Compose file's own address of a database Stackstead runs is not kept:
// it would win over the link's, with a user the database never has
// (owner's Telema test, 2026-11-30: "password authentication failed for
// user telema").
func TestComposeDatabaseAddressGivesWayToTheLink(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    depends_on: [db, cache]\n    environment:\n      DATABASE_URL: postgresql://telema:telema@db:5432/telema\n      REDIS_URL: redis://cache:6379\n      LOG_LEVEL: info\n  db:\n    image: postgres:18\n  cache:\n    image: redis:8\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	})
	w := newCWorld(t, r)
	out, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	var o struct {
		Services map[string]string `json:"services"`
	}
	_ = json.Unmarshal(raw, &o)
	ctx := context.Background()
	for _, name := range []string{"DATABASE_URL", "REDIS_URL"} {
		var n int
		_ = w.pool.QueryRow(ctx, `select count(*) from variables where name = $1 and service_id = $2`, name, o.Services["web"]).Scan(&n)
		if n != 0 {
			t.Fatalf("web keeps the Compose file's own %s, which wins over the link's", name)
		}
	}
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from variables where name = 'LOG_LEVEL' and service_id = $1`, o.Services["web"]).Scan(&n)
	if n != 1 {
		t.Fatal("a plain Compose value was dropped too")
	}
}

// #1188: a Compose file that writes NAME: ${NAME:?why}, as the guide
// recommends, keeps the value Stackstead or the person gives NAME: the made
// secret, the app's own address and a pasted value all reach the part.
func TestSelfReferencesKeepTheirValues(t *testing.T) {
	w := newCWorld(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n" +
			"      BETTER_AUTH_SECRET: ${BETTER_AUTH_SECRET:?needed to sign sessions}\n" +
			"      BETTER_AUTH_URL: ${BETTER_AUTH_URL:?the app's address}\n" +
			"      GOOGLE_CLIENT_ID: ${GOOGLE_CLIENT_ID:?Create OAuth credentials in Google Cloud}\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		".env.example": "BETTER_AUTH_SECRET=\nBETTER_AUTH_URL=http://localhost:3000\nGOOGLE_CLIENT_ID=\n",
	}))
	ctx := context.Background()
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Values: map[string]string{"GOOGLE_CLIENT_ID": "client-123"}}); err != nil {
		t.Fatal(err)
	}
	var web uuid.UUID
	if err := w.pool.QueryRow(ctx, `select id from services where name = 'web'`).Scan(&web); err != nil {
		t.Fatal(err)
	}
	r, err := variables.Resolve(ctx, w.pool, w.box, w.ws, web, map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://shop.example"}}, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Env["BETTER_AUTH_SECRET"]; len(got) < 32 || !r.Secret["BETTER_AUTH_SECRET"] {
		t.Errorf("BETTER_AUTH_SECRET = %d characters, secret %v; want the made secret", len(got), r.Secret["BETTER_AUTH_SECRET"])
	}
	if got := r.Env["BETTER_AUTH_URL"]; got != "https://shop.example" {
		t.Errorf("BETTER_AUTH_URL = %q, want the app's address", got)
	}
	if got := r.Env["GOOGLE_CLIENT_ID"]; got != "client-123" {
		t.Errorf("GOOGLE_CLIENT_ID = %q, want the pasted value", got)
	}
	if len(r.Unfilled) != 0 {
		t.Errorf("Unfilled = %v", r.Unfilled)
	}
}

// #1216: what a person pastes in Add an app is sealed as a secret, and a
// secret is kept exactly as pasted: never filled in, $${ included.
func TestPastedSecretIsKeptAsPasted(t *testing.T) {
	w := newCWorld(t, repoOf(t, map[string]string{
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		".env.example": "CALLBACK_URL=\nSIGNING_KEY=\n",
	}))
	ctx := context.Background()
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server,
		Values: map[string]string{"CALLBACK_URL": "${PUBLIC_URL}/auth", "SIGNING_KEY": "k$${PORT}k"}}); err != nil {
		t.Fatal(err)
	}
	var part uuid.UUID
	if err := w.pool.QueryRow(ctx, `select id from services limit 1`).Scan(&part); err != nil {
		t.Fatal(err)
	}
	r, err := variables.Resolve(ctx, w.pool, w.box, w.ws, part, map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://shop.example"}, "PORT": {Value: "3000"}}, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"CALLBACK_URL": "${PUBLIC_URL}/auth", "SIGNING_KEY": "k$${PORT}k"} {
		if got := r.Env[name]; got != want {
			t.Errorf("%s = %q, want it as pasted, %q", name, got, want)
		}
	}
}

// #1221 review: what Add an app saves for the whole environment is read only
// by the parts it made. A cron added beside them later (New service) does
// not read BETTER_AUTH_URL, so it is never held for an address it does not use.
func TestAddAnAppValuesAreForItsOwnParts(t *testing.T) {
	w := newCWorld(t, repoOf(t, map[string]string{
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		".env.example": "BETTER_AUTH_URL=\n",
	}))
	ctx := context.Background()
	out, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server})
	if err != nil {
		t.Fatal(err)
	}
	env := out["environmentId"].(uuid.UUID)
	var part uuid.UUID
	if err := w.pool.QueryRow(ctx, `select id from services where environment_id = $1 and kind = 'app'`, env).Scan(&part); err != nil {
		t.Fatal(err)
	}
	cron := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'app', 'cron', 'busybox', '1', '{}')`,
		cron, w.ws, env); err != nil {
		t.Fatal(err)
	}
	r, err := variables.Resolve(ctx, w.pool, w.box, w.ws, part, map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://shop.example"}}, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Env["BETTER_AUTH_URL"]; got != "https://shop.example" {
		t.Errorf("the app's BETTER_AUTH_URL = %q, want its address", got)
	}
	c, err := variables.Resolve(ctx, w.pool, w.box, w.ws, cron, nil, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := c.Env["BETTER_AUTH_URL"]; ok || len(c.NoAddress) > 0 {
		t.Errorf("the cron reads BETTER_AUTH_URL (%q, no address for %v), want it left to the app's parts", c.Env["BETTER_AUTH_URL"], c.NoAddress)
	}
}

// #1236: a setting the Compose file writes with a variable offers that
// variable with the file's default, so it can be changed; a memory chosen
// in the proposal is what runs, not the variable.
func TestTypedVariableIsOfferedWithItsDefault(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker-video:\n    build: .\n    command: [node, worker.js]\n    mem_limit: ${VIDEO_WORKER_MEMORY:-3g}\n    shm_size: ${CHROME_WORKER_SHM:-1gb}\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	v := vars(p)
	if got := v["VIDEO_WORKER_MEMORY"]; got.State != VarDefault || got.Value != "3g" {
		t.Errorf("VIDEO_WORKER_MEMORY = %+v, want offered with its default 3g", got)
	}
	if got := v["CHROME_WORKER_SHM"]; got.State != VarDefault || got.Value != "1gb" {
		t.Errorf("CHROME_WORKER_SHM = %+v, want offered with its default 1gb", got)
	}
	x := part(t, p, "worker-video")
	if ps := partService(x, p); ps.Settings.FromVars[services.FromMemory] != "${VIDEO_WORKER_MEMORY:-3g}" || ps.Settings.MemoryBytes != 3<<30 {
		t.Errorf("as proposed: memory %d from %v", ps.Settings.MemoryBytes, ps.Settings.FromVars)
	}
	x.MemoryMB = 4096
	ps := partService(x, p)
	if _, ok := ps.Settings.FromVars[services.FromMemory]; ok || ps.Settings.MemoryBytes != 4<<30 {
		t.Errorf("memory chosen as 4 GiB: memory %d, still from %v", ps.Settings.MemoryBytes, ps.Settings.FromVars)
	}
	if ps.Settings.FromVars[services.FromShm] != "${CHROME_WORKER_SHM:-1gb}" {
		t.Errorf("shared memory lost its variable: %v", ps.Settings.FromVars)
	}
}

// #1242: a part that joins the deploy group Add an app made is one of the
// app's parts: it reads the app's values from then on, and the answer names
// them. A part outside the group still does not.
func TestAddAPartReadsTheAppValues(t *testing.T) {
	w := newCWorld(t, repoOf(t, map[string]string{
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		".env.example": "BETTER_AUTH_URL=\nAPP_NAME=shop\n",
	}))
	services.RegisterActions(w.reg)
	variables.RegisterActions(w.reg, w.box)
	ctx := context.Background()
	out, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server})
	if err != nil {
		t.Fatal(err)
	}
	env := out["environmentId"].(uuid.UUID)
	var web, group uuid.UUID
	if err := w.pool.QueryRow(ctx, `select id, group_id from services where environment_id = $1 and kind = 'app'`, env).Scan(&web, &group); err != nil {
		t.Fatal(err)
	}
	run := func(name string, in map[string]any) map[string]any {
		t.Helper()
		raw, _ := json.Marshal(in)
		out, err := w.reg.Execute(ctx, name, actions.Call{Actor: actions.Actor{Kind: actions.ActorPerson, Label: "Kingsley", Role: tenancy.RoleOwner, UserID: uuid.New()},
			WorkspaceID: w.ws, Input: raw})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return out.(map[string]any)
	}
	resolve := func(svc uuid.UUID) map[string]string {
		t.Helper()
		r, err := variables.Resolve(ctx, w.pool, w.box, w.ws, svc, map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://shop.example"}}, variables.Next)
		if err != nil {
			t.Fatal(err)
		}
		return r.Env
	}
	names := func(v any) []string {
		got, _ := v.([]string)
		return got
	}
	// A secret the person limited to web by hand.
	run("variable.set", map[string]any{"environmentId": env, "name": "STRIPE_KEY", "value": "sk_live_abcdef", "secret": true, "limitedTo": []uuid.UUID{web}})

	// Add a part, as the dialog sends it: into the app's deploy group.
	added := run("service.create", map[string]any{"environmentId": env, "name": "mailer", "image": "ghcr.io/acme/mailer", "tag": "1", "groupId": group})
	mailer := added["id"].(uuid.UUID)
	var in *uuid.UUID
	if err := w.pool.QueryRow(ctx, `select group_id from services where id = $1`, mailer).Scan(&in); err != nil {
		t.Fatal(err)
	}
	if in == nil || *in != group {
		t.Fatalf("the added part's group = %v, want the app's %v", in, group)
	}
	if reads := names(added["reads"]); !slices.Contains(reads, "APP_NAME") || !slices.Contains(reads, "BETTER_AUTH_URL") {
		t.Errorf("Add a part says it reads %v, want the app's values named", reads)
	}
	if could := names(added["could"]); !slices.Equal(could, []string{"STRIPE_KEY"}) {
		t.Errorf("Add a part says it could also read %v, want STRIPE_KEY", could)
	}
	env1 := resolve(mailer)
	if env1["APP_NAME"] != "shop" || env1["BETTER_AUTH_URL"] != "https://shop.example" {
		t.Errorf("the added part reads APP_NAME=%q BETTER_AUTH_URL=%q, want the app's values", env1["APP_NAME"], env1["BETTER_AUTH_URL"])
	}
	if _, ok := env1["STRIPE_KEY"]; ok {
		t.Errorf("the added part reads STRIPE_KEY, limited by hand to web, without being asked")
	}

	// The person chooses to let it read the secret too.
	run("variable.share_with", map[string]any{"serviceId": mailer, "names": []string{"STRIPE_KEY"}})
	if resolve(mailer)["STRIPE_KEY"] != "sk_live_abcdef" {
		t.Errorf("the part does not read STRIPE_KEY after the person chose it")
	}

	// A form opened before the part was added saves APP_NAME with the parts it showed.
	run("variable.set", map[string]any{"environmentId": env, "name": "APP_NAME", "value": "shop2", "limitedTo": []uuid.UUID{web}, "limitedToWas": []uuid.UUID{web}})
	if got := resolve(mailer)["APP_NAME"]; got != "shop2" {
		t.Errorf("after a stale form saved APP_NAME the added part reads %q, want shop2", got)
	}

	// A part added with no group reads none of the app's values.
	cron := run("service.create", map[string]any{"environmentId": env, "name": "cron", "image": "busybox", "tag": "1"})["id"].(uuid.UUID)
	if _, ok := resolve(cron)["APP_NAME"]; ok {
		t.Errorf("a part outside the app's group reads APP_NAME")
	}

	// Leaving the group takes it off the app's values, and says which.
	left := run("service.set_group", map[string]any{"serviceId": mailer, "groupId": nil})
	if gone := names(left["noLonger"]); !slices.Contains(gone, "APP_NAME") || !slices.Contains(gone, "BETTER_AUTH_URL") {
		t.Errorf("leaving says it no longer reads %v, want the app's values named", gone)
	}
	if _, ok := resolve(mailer)["APP_NAME"]; ok {
		t.Errorf("the part that left the app's group still reads APP_NAME")
	}
	// A person narrows APP_NAME by hand to web and the cron: it is no longer
	// one the app hands out, so a part added later is only offered it.
	run("variable.set", map[string]any{"environmentId": env, "name": "APP_NAME", "value": "shop2", "limitedTo": []uuid.UUID{web, cron}, "limitedToWas": []uuid.UUID{web}})
	later := run("service.create", map[string]any{"environmentId": env, "name": "queue", "image": "ghcr.io/acme/queue", "tag": "1", "groupId": group})
	if slices.Contains(names(later["reads"]), "APP_NAME") || !slices.Contains(names(later["could"]), "APP_NAME") {
		t.Errorf("after APP_NAME was limited by hand, Add a part reads %v and could read %v; want APP_NAME only offered", later["reads"], later["could"])
	}
	if _, ok := resolve(later["id"].(uuid.UUID))["APP_NAME"]; ok {
		t.Errorf("a part added later reads APP_NAME, limited by hand")
	}
	// Joining again gives them back.
	back := run("service.set_group", map[string]any{"serviceId": mailer, "groupId": group})
	if reads := names(back["reads"]); !slices.Contains(reads, "BETTER_AUTH_URL") {
		t.Errorf("joining again says it reads %v, want BETTER_AUTH_URL", reads)
	}
	// #1249 item 5: the last part listed on an app's value keeps it when it
	// leaves (an empty list would give it to every part), and is told so.
	if err := variables.Insert(context.Background(), w.pool, w.box, w.ws, env, nil, "ONLY_MAILER", "m", variables.Meta{Version: 1, ForApp: true, LimitedTo: []uuid.UUID{mailer}}); err != nil {
		t.Fatal(err)
	}
	again := run("service.set_group", map[string]any{"serviceId": mailer, "groupId": nil})
	if still := names(again["stillReads"]); !slices.Equal(still, []string{"ONLY_MAILER"}) {
		t.Errorf("leaving says it still reads %v, want ONLY_MAILER (the only part listed)", still)
	}
	if slices.Contains(names(again["noLonger"]), "ONLY_MAILER") {
		t.Errorf("leaving says it no longer reads ONLY_MAILER, which it keeps")
	}
}

// #1704: a MariaDB that web links to is held while Stackstead looks on the
// server for data an earlier run left, though it is not started on its own
// (it is not in databaseIds). The answer names it under looking, so Add app
// waits for the look before the app's first deploy takes it along.
func TestLinkedMariaDBIsListedAsLooking(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    image: ghcr.io/example/press:1.1.2\n    ports: ['8080:8080']\n    environment:\n      WORDPRESS_DB_HOST: mariadb\n      WORDPRESS_DB_PASSWORD: ${DB_PASSWORD}\n    depends_on: [mariadb]\n  mariadb:\n    image: mariadb:11.8\n    environment:\n      MARIADB_PASSWORD: ${DB_PASSWORD}\n    volumes: ['dbdata:/var/lib/mysql']\nvolumes:\n  dbdata:\n",
	})
	w := newCWorld(t, r)
	out, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(out)
	var o struct {
		DatabaseIDs []string          `json:"databaseIds"`
		Looking     []string          `json:"looking"`
		Services    map[string]string `json:"services"`
	}
	_ = json.Unmarshal(raw, &o)
	db := o.Services["mariadb"]
	if db == "" || slices.Contains(o.DatabaseIDs, db) {
		t.Fatalf("want mariadb made and started by the app's deploy, not alone: %s", raw)
	}
	if !slices.Equal(o.Looking, []string{db}) {
		t.Fatalf("looking = %v, want mariadb, held for its look: %s", o.Looking, raw)
	}
}
