// Review of #1267 (the release step Add an app proposes): development-only
// migrations are never proposed, the step runs in the image of the part
// whose folder proposed it, and a migration inside a shell script keeps
// what it needs to run.
package apps

import (
	"context"
	"strings"
	"testing"
)

func TestReleaseStepNeverDevelopmentOnly(t *testing.T) {
	web := func(cmd string) map[string]string {
		return map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    command: sh -c \"" + cmd + " && node server.js\"\n",
			"Dockerfile":   dockerfile,
		}
	}
	script := func(name, s string) map[string]string {
		return map[string]string{"Dockerfile": dockerfile, "package.json": `{"scripts":{"` + name + `":"` + s + `"}}`}
	}
	for name, files := range map[string]map[string]string{
		"npm run migrate:dev":                      web("npm run migrate:dev"),
		"npm run migrate:seed":                     web("npm run migrate:seed"),
		"pnpm db:migrate:dev":                      web("pnpm db:migrate:dev"),
		"artisan migrate:fresh":                    web("php artisan migrate:fresh"),
		"rails db:drop":                            web("bin/rails db:drop"),
		"prisma migrate reset":                     web("npx prisma migrate reset --force"),
		"a script that calls prisma migrate dev":   script("migrate", "prisma migrate dev"),
		"a script that pushes with drizzle-kit":    script("db:migrate", "drizzle-kit push"),
		"a script that runs another dev migration": script("migrate", "npm run migrate:dev"),
	} {
		t.Run(name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, files))
			if step(p) != "" {
				t.Fatalf("release step = %q (why %q), want none", step(p), p.ReleaseWhy)
			}
		})
	}
}

// The step runs in the image of the part whose folder holds the migrations,
// saved on the deploy group, and the page says which part that is.
func TestReleaseStepRunsInThePartWithTheMigrations(t *testing.T) {
	files := map[string]string{
		"compose.yaml":                          "services:\n  admin:\n    build: ./admin\n    ports: ['8080:80']\n  api:\n    build: ./api\n    ports: ['3000:3000']\n",
		"admin/Dockerfile":                      "FROM nginx\nEXPOSE 80\n",
		"api/Dockerfile":                        dockerfile,
		"api/prisma/migrations/1/migration.sql": "",
	}
	p := readRepo(t, repoOf(t, files))
	if step(p) != "npx prisma migrate deploy" || p.ReleaseIn != "api" {
		t.Fatalf("release step = %q in %q, want npx prisma migrate deploy in api", step(p), p.ReleaseIn)
	}
	w := newCWorld(t, repoOf(t, files))
	accepted := p.ReleaseStep
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, ReleaseStep: &accepted}); err != nil {
		t.Fatal(err)
	}
	var in string
	if err := w.pool.QueryRow(context.Background(), `select coalesce(release_part, '') from deploy_groups`).Scan(&in); err != nil {
		t.Fatal(err)
	}
	if in != "api" {
		t.Fatalf("release part saved = %q, want api", in)
	}
}

// A service left out because it only migrates runs in a kept part built the
// same way.
func TestReleaseStepOfAMigrateServiceRunsInItsImage(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml":     "services:\n  admin:\n    build: ./admin\n    ports: ['8080:80']\n  api:\n    build: ./api\n    ports: ['3000:3000']\n  migrate:\n    build: ./api\n    command: npx prisma migrate deploy\n",
		"admin/Dockerfile": "FROM nginx\nEXPOSE 80\n",
		"api/Dockerfile":   dockerfile,
	}))
	if p.ReleaseIn != "api" {
		t.Fatalf("release step runs in %q, want api", p.ReleaseIn)
	}
}

func TestReleaseStepFromAShellScript(t *testing.T) {
	cases := []struct {
		name, cmd string
		want      []string
	}{
		{"a cd before it is kept", "cd /app/api && npx prisma migrate deploy",
			[]string{"sh", "-c", "cd /app/api && npx prisma migrate deploy"}},
		{"a leading variable is not the program", "NODE_ENV=production npx prisma migrate deploy",
			[]string{"env", "NODE_ENV=production", "npx", "prisma", "migrate", "deploy"}},
		{"a ; inside quotes does not split it", "npx prisma migrate deploy --schema='db;main.prisma'",
			[]string{"npx", "prisma", "migrate", "deploy", "--schema=db;main.prisma"}},
		{"&& inside quotes does not split it", `echo 'npm run migrate; done' && npx prisma migrate deploy`,
			[]string{"npx", "prisma", "migrate", "deploy"}},
		{"a cd further back is kept", "cd api && npm ci && npx prisma migrate deploy",
			[]string{"sh", "-c", "cd api && npx prisma migrate deploy"}},
		{"every cd before it is kept", "cd /app && npm ci && cd api && npx prisma migrate deploy",
			[]string{"sh", "-c", "cd /app && cd api && npx prisma migrate deploy"}},
		{"a line continued with a backslash is one step", "npx prisma migrate deploy \\\\\\n  --schema db.prisma",
			[]string{"npx", "prisma", "migrate", "deploy", "--schema", "db.prisma"}},
		// #2287: a word of the shell is not the program.
		{"inside an if", "if [ -n x ]; then npx prisma migrate deploy; fi", []string{"npx", "prisma", "migrate", "deploy"}},
		{"behind exec", "exec npx prisma migrate deploy", []string{"npx", "prisma", "migrate", "deploy"}},
		{"a cd inside an if", "if [ -d api ]; then cd api; npx prisma migrate deploy; fi",
			[]string{"sh", "-c", "cd api && npx prisma migrate deploy"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, map[string]string{
				"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    command: [\"sh\", \"-c\", \"" + strings.ReplaceAll(c.cmd, `"`, `\"`) + " && node server.js\"]\n",
				"Dockerfile":   dockerfile,
			}))
			if strings.Join(p.ReleaseStep, "|") != strings.Join(c.want, "|") {
				t.Fatalf("release step = %q, want %q", p.ReleaseStep, c.want)
			}
		})
	}
}

// A workspace keeps its lockfile at the repository's top.
func TestReleaseStepFindsTheWorkspaceLockfile(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml":     "services:\n  api:\n    build:\n      context: .\n      dockerfile: api/Dockerfile\n    ports: ['3000:3000']\n  web:\n    build: ./web\n    ports: ['8080:80']\n",
		"api/Dockerfile":   dockerfile,
		"web/Dockerfile":   dockerfile,
		"pnpm-lock.yaml":   "",
		"web/package.json": `{"scripts":{"migrate":"knex migrate:latest"}}`,
	}))
	if step(p) != "pnpm run migrate" {
		t.Fatalf("release step = %q, want pnpm run migrate", step(p))
	}
}

// Migrations in two folders: one step runs, and the page says so.
func TestReleaseStepSaysWhenTwoFoldersMigrate(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml":     "services:\n  admin:\n    build: ./admin\n    ports: ['8080:80']\n  api:\n    build: ./api\n    ports: ['3000:3000']\n",
		"admin/Dockerfile": dockerfile,
		"admin/prisma/migrations/1/migration.sql": "",
		"api/Dockerfile":                        dockerfile,
		"api/prisma/migrations/1/migration.sql": "",
	}))
	w := strings.Join(p.Warnings, "\n")
	if step(p) == "" || !strings.Contains(w, "admin/prisma/migrations") || !strings.Contains(w, "api/prisma/migrations") {
		t.Fatalf("release step = %q, warnings = %q, want both folders named", step(p), p.Warnings)
	}
}

// Review of #1276: the part that proposed the step, left out on the page,
// stays named on the deploy group, so every deploy says it runs elsewhere.
func TestReleaseStepPartLeftOutStaysNamed(t *testing.T) {
	files := map[string]string{
		"compose.yaml":                          "services:\n  admin:\n    build: ./admin\n    ports: ['8080:80']\n  api:\n    build: ./api\n    ports: ['3000:3000']\n",
		"admin/Dockerfile":                      "FROM nginx\nEXPOSE 80\n",
		"api/Dockerfile":                        dockerfile,
		"api/prisma/migrations/1/migration.sql": "",
	}
	p := readRepo(t, repoOf(t, files))
	w := newCWorld(t, repoOf(t, files))
	accepted := p.ReleaseStep
	api := part(t, p, "api")
	api.Kind = KindLeftOut
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, ReleaseStep: &accepted, Parts: []Part{api}}); err != nil {
		t.Fatal(err)
	}
	var in string
	if err := w.pool.QueryRow(context.Background(), `select coalesce(release_part, '') from deploy_groups`).Scan(&in); err != nil {
		t.Fatal(err)
	}
	if in != "api" {
		t.Fatalf("release part saved = %q, want api", in)
	}
}

// Review of #1276: the common monorepo shape, built from the top with the
// Dockerfile in web/, finds web/package.json's migrate script. A Dockerfile
// that copies the whole repository runs it in web/; one that copies web/
// alone, or works in web/, runs it where it is.
func TestReleaseStepMonorepoDockerfileFolder(t *testing.T) {
	compose := "services:\n  web:\n    build:\n      context: .\n      dockerfile: web/Dockerfile\n    ports: ['3000:3000']\n"
	for name, c := range map[string]struct{ dockerfile, want string }{
		"copies the whole repository":                 {"FROM node:22\nWORKDIR /app\nCOPY . .\nRUN npm ci\nEXPOSE 3000\nCMD [\"node\", \"web/server.js\"]\n", "sh -c cd web && npm run migrate"},
		"copies web alone":                            {"FROM node:22\nWORKDIR /app\nCOPY web/ .\nRUN npm ci\nEXPOSE 3000\nCMD [\"node\", \"server.js\"]\n", "npm run migrate"},
		"copies web's package files, then everything": {"FROM node:22\nWORKDIR /app\nCOPY web/package.json web/\nRUN cd web && npm ci\nCOPY . .\nEXPOSE 3000\nCMD [\"node\", \"web/server.js\"]\n", "sh -c cd web && npm run migrate"},
		"works in web":                                {"FROM node:22\nWORKDIR /app\nCOPY . .\nWORKDIR /app/web\nRUN npm ci\nEXPOSE 3000\nCMD [\"node\", \"server.js\"]\n", "npm run migrate"},
		// Opus review: web copied into a folder of its own, and a final
		// stage built from another one's copy of the repository.
		"copies web into a folder web":       {"FROM node:22\nWORKDIR /app\nCOPY web ./web\nRUN cd web && npm ci\nEXPOSE 3000\nCMD [\"node\", \"web/server.js\"]\n", "sh -c cd web && npm run migrate"},
		"copies web into the workdir":        {"FROM node:22\nWORKDIR /app\nCOPY web /app\nRUN npm ci\nEXPOSE 3000\nCMD [\"node\", \"server.js\"]\n", "npm run migrate"},
		"final stage copies the built web":   {"FROM node:22 AS build\nWORKDIR /app\nCOPY . .\nRUN cd web && npm ci\nFROM node:22\nWORKDIR /app\nCOPY --from=build /app/web ./\nEXPOSE 3000\nCMD [\"node\", \"server.js\"]\n", "npm run migrate"},
		"final stage copies the whole build": {"FROM node:22 AS build\nWORKDIR /app\nCOPY web/ .\nRUN npm ci\nFROM node:22\nWORKDIR /srv\nCOPY --from=build /app /srv\nCOPY . .\nEXPOSE 3000\nCMD [\"node\", \"web/server.js\"]\n", "sh -c cd web && npm run migrate"},
	} {
		t.Run(name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, map[string]string{
				"compose.yaml":     compose,
				"web/Dockerfile":   c.dockerfile,
				"web/package.json": `{"scripts":{"migrate":"knex migrate:latest"}}`,
			}))
			if step(p) != c.want || p.ReleaseIn != "web" {
				t.Fatalf("release step = %q in %q, want %q in web", step(p), p.ReleaseIn, c.want)
			}
		})
	}
}

// Review of #881: a part that waits for a database to be healthy (Compose's
// service_healthy) waits for it again when the database is made a plain part.
func TestWaitForDatabaseMadeAPlainPart(t *testing.T) {
	files := map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    depends_on:\n      db: {condition: service_healthy}\n  db:\n    image: postgres:17\n",
		"Dockerfile":   dockerfile,
	}
	p := readRepo(t, repoOf(t, files))
	w := newCWorld(t, repoOf(t, files))
	db := part(t, p, "db")
	db.Kind = KindImage
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: []Part{db}}); err != nil {
		t.Fatal(err)
	}
	var waits string
	if err := w.pool.QueryRow(context.Background(), `select coalesce(settings->>'waitFor', '') from services where name = 'web'`).Scan(&waits); err != nil {
		t.Fatal(err)
	}
	if waits != `["db"]` {
		t.Fatalf("web waits for %s, want db", waits)
	}
}
