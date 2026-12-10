// Tests for the release step Add an app proposes (#1195): the one the
// Compose file declares, or one suggested from the migrations it finds, and
// what is saved on the app's deploy group.
package apps

import (
	"context"
	"slices"
	"strings"
	"testing"
)

const dockerfile = "FROM node:22\nEXPOSE 3000\n"

func step(p Proposal) string { return strings.Join(p.ReleaseStep, " ") }

func TestReleaseStepProposed(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
		why   string // a word ReleaseWhy must hold
	}{
		{"declared in x-stackstead", map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    x-stackstead:\n      deploy-group: shop\n      release-step: npx prisma migrate deploy\n",
			"Dockerfile":   dockerfile, "prisma/migrations/1_init/migration.sql": "create table x();",
		}, "npx prisma migrate deploy", "compose.yaml"},
		{"Prisma", map[string]string{"Dockerfile": dockerfile, "prisma/schema.prisma": "", "prisma/migrations/1_init/migration.sql": "create table x();"},
			"npx prisma migrate deploy", "prisma/migrations"},
		{"Rails", map[string]string{"Dockerfile": dockerfile, "Gemfile": "gem 'rails'", "bin/rails": "", "db/migrate/1_init.rb": ""},
			"bin/rails db:migrate", "db/migrate"},
		{"Django", map[string]string{"Dockerfile": dockerfile, "manage.py": "", "shop/migrations/0001_initial.py": "", "shop/migrations/__init__.py": ""},
			"python manage.py migrate --noinput", "migrations"},
		{"Laravel", map[string]string{"Dockerfile": dockerfile, "artisan": "", "database/migrations/2024_01_01_000000_init.php": ""},
			"php artisan migrate --force", "database/migrations"},
		{"a migrate script", map[string]string{"Dockerfile": dockerfile, "pnpm-lock.yaml": "", "package.json": `{"scripts":{"start":"node .","migrate":"knex migrate:latest"}}`},
			"pnpm run migrate", "package.json"},
		{"a Compose service that only migrates", map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  migrate:\n    build: .\n    command: npx prisma migrate deploy\n",
			"Dockerfile":   dockerfile,
		}, "npx prisma migrate deploy", "migrate"},
		{"a Compose command that migrates first", map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    command: sh -c \"npx prisma migrate deploy && node server.js\"\n",
			"Dockerfile":   dockerfile,
		}, "npx prisma migrate deploy", "web"},
		{"nothing to migrate", map[string]string{"Dockerfile": dockerfile, "package.json": `{"scripts":{"start":"node ."}}`}, "", ""},
		{"a development-only Prisma command is not proposed", map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    command: sh -c \"npx prisma migrate dev && node server.js\"\n",
			"Dockerfile":   dockerfile,
		}, "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, c.files))
			if got := step(p); got != c.want {
				t.Fatalf("release step = %q, want %q (why %q)", got, c.want, p.ReleaseWhy)
			}
			if !strings.Contains(p.ReleaseWhy, c.why) {
				t.Fatalf("why = %q, want it to name %q", p.ReleaseWhy, c.why)
			}
		})
	}
}

// A service that only migrates is not a part that runs: its command is the
// release step, so it is left out, and says where its job went.
func TestMigrateOnlyServiceIsLeftOut(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  migrate:\n    build: .\n    command: npx prisma migrate deploy\n",
		"Dockerfile":   dockerfile,
	}))
	m := part(t, p, "migrate")
	if m.Kind != KindLeftOut || !strings.Contains(m.What, "release step") {
		t.Fatalf("migrate = %+v, want it left out for the release step", m)
	}
}

// Add an app makes one deploy group: groups the file names, and steps that
// differ, are said, never dropped silently.
func TestReleaseStepGroupsReported(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    x-stackstead:\n      deploy-group: front\n      release-step: npm run migrate\n" +
			"  worker:\n    build: .\n    command: node worker.js\n    x-stackstead:\n      deploy-group: back\n      release-step: npm run migrate:jobs\n",
		"Dockerfile": dockerfile,
	}))
	if step(p) != "" {
		t.Fatalf("release step = %q, want none while the file names two", step(p))
	}
	w := strings.Join(p.Warnings, "\n")
	if !strings.Contains(w, "front") || !strings.Contains(w, "back") || !strings.Contains(w, "npm run migrate:jobs") {
		t.Fatalf("warnings = %q, want the two groups and both steps named", p.Warnings)
	}
}

func TestReleaseStepSavedOnTheGroup(t *testing.T) {
	declared := map[string]string{
		"compose.yaml": "services:\n  app:\n    build: .\n    ports: ['3000:3000']\n    x-stackstead:\n      deploy-group: app\n      release-step: npx prisma migrate deploy\n",
		"Dockerfile":   dockerfile,
	}
	guessed := map[string]string{"Dockerfile": dockerfile, "prisma/migrations/1_init/migration.sql": ""}
	accepted := []string{"npx", "prisma", "migrate", "deploy"}
	none := []string{}
	cases := []struct {
		name  string
		files map[string]string
		sent  *[]string
		want  string
	}{
		{"declared, the page sends nothing", declared, nil, "npx prisma migrate deploy"},
		{"guessed, the page sends nothing: not run", guessed, nil, ""},
		{"guessed and accepted", guessed, &accepted, "npx prisma migrate deploy"},
		{"declared and cleared", declared, &none, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newCWorld(t, repoOf(t, c.files))
			in := CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, ReleaseStep: c.sent}
			if _, err := w.create(in); err != nil {
				t.Fatal(err)
			}
			var cmd []string
			if err := w.pool.QueryRow(context.Background(), `select coalesce(release_command, '{}') from deploy_groups`).Scan(&cmd); err != nil {
				t.Fatal(err)
			}
			if strings.Join(cmd, " ") != c.want {
				t.Fatalf("release step saved = %q, want %q", cmd, c.want)
			}
		})
	}
}

// A step with an empty word or nothing but spaces is no step.
func TestReleaseStepSentBlankRunsNone(t *testing.T) {
	w := newCWorld(t, repoOf(t, map[string]string{"Dockerfile": dockerfile}))
	blank := []string{" ", ""}
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, ReleaseStep: &blank}); err != nil {
		t.Fatal(err)
	}
	var cmd []string
	_ = w.pool.QueryRow(context.Background(), `select coalesce(release_command, '{}') from deploy_groups`).Scan(&cmd)
	if slices.ContainsFunc(cmd, func(s string) bool { return strings.TrimSpace(s) == "" }) || len(cmd) != 0 {
		t.Fatalf("release step saved = %q, want none", cmd)
	}
}

// Review of #1195: what must not be proposed, or must not be dropped.
func TestReleaseStepReviewCases(t *testing.T) {
	cases := []struct {
		name  string
		files map[string]string
		want  string
		kept  string // a part that must still be made
	}{
		{"a worker that migrates then runs keeps running", map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  jobs:\n    build: .\n    command: bash -lc \"bin/rails db:migrate && bundle exec sidekiq\"\n",
			"Dockerfile":   dockerfile,
		}, "bin/rails db:migrate", "jobs"},
		{"a worker named for migrations is not a migration", map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  mover:\n    build: .\n    command: node dist/migration-worker.js\n",
			"Dockerfile":   dockerfile,
		}, "", "mover"},
		{"a rollback script is never proposed", map[string]string{"Dockerfile": dockerfile, "package.json": `{"scripts":{"migrate":"knex migrate:rollback --all"}}`}, "", ""},
		{"a db push script is never proposed", map[string]string{"Dockerfile": dockerfile, "package.json": `{"scripts":{"migrate":"prisma db push --accept-data-loss"}}`}, "", ""},
		{"two steps for one group: no guess instead", map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    x-stackstead:\n      deploy-group: shop\n      release-step: npm run migrate\n" +
				"  worker:\n    build: .\n    command: node worker.js\n    x-stackstead:\n      deploy-group: shop\n      release-step: npm run migrate:all\n",
			"Dockerfile": dockerfile, "prisma/migrations/1/migration.sql": "",
		}, "", ""},
		{"migrations in a second part's folder", map[string]string{
			"compose.yaml":                          "services:\n  admin:\n    build: ./admin\n    ports: ['8080:80']\n  api:\n    build: ./api\n    ports: ['3000:3000']\n",
			"admin/Dockerfile":                      "FROM nginx\nEXPOSE 80\n",
			"api/Dockerfile":                        dockerfile,
			"api/prisma/migrations/1/migration.sql": "",
		}, "npx prisma migrate deploy", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, c.files))
			if got := step(p); got != c.want {
				t.Fatalf("release step = %q, want %q (why %q)", got, c.want, p.ReleaseWhy)
			}
			if c.kept != "" {
				if x := part(t, p, c.kept); x.Kind == KindLeftOut {
					t.Fatalf("%s left out: %+v", c.kept, x)
				}
			}
		})
	}
}

// A service left out because its command is the release step is made after
// all when that step is cleared, or not sent: its migrations must still run.
func TestMigrateServiceKeptWhenItsStepIsNotSaved(t *testing.T) {
	files := map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  migrate:\n    build: .\n    command: npx prisma migrate deploy\n",
		"Dockerfile":   dockerfile,
	}
	none := []string{}
	accepted := []string{"npx", "prisma", "migrate", "deploy"}
	for name, c := range map[string]struct {
		sent       *[]string
		made       bool
		keptOnCard bool
	}{"cleared": {&none, true, false}, "not sent": {nil, true, false}, "accepted": {&accepted, false, false}, "kept on its card": {&accepted, true, true}} {
		t.Run(name, func(t *testing.T) {
			w := newCWorld(t, repoOf(t, files))
			// Every part as the page sends it, migrate still marked left out,
			// or kept on its card.
			parts := readRepo(t, repoOf(t, files)).Parts
			if c.keptOnCard {
				for i := range parts {
					if parts[i].Name == "migrate" {
						parts[i].Kind = KindBuild
					}
				}
			}
			if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, ReleaseStep: c.sent, Parts: parts}); err != nil {
				t.Fatal(err)
			}
			var n int
			_ = w.pool.QueryRow(context.Background(), `select count(*) from services where name = 'migrate'`).Scan(&n)
			if (n == 1) != c.made {
				t.Fatalf("migrate made %d times, want made=%v", n, c.made)
			}
			var notes int
			_ = w.pool.QueryRow(context.Background(), `select count(*) from project_notes where kind = 'exception'`).Scan(&notes)
			if notes != 0 {
				t.Fatalf("%d exception notes, want none: migrate is not a proxy kept", notes)
			}
		})
	}
}

// #1710 review: Add app names the app's main part for the release step,
// not the first built part by name: Teme's installer has an entrypoint of
// its own and is first.
func TestReleaseInTheMainPart(t *testing.T) {
	compose := "services:\n" +
		"  installer:\n    build: .\n    entrypoint: [php, artisan, 'teme:installer']\n    x-stackstead:\n      deploy-group: teme\n      release-step: php artisan teme:deploy\n" +
		"  scheduler:\n    build: .\n    command: php artisan schedule:work\n    x-stackstead:\n      deploy-group: teme\n" +
		"  web:\n    build: .\n    ports: ['8080:8080']\n    x-stackstead:\n      deploy-group: teme\n" +
		"  worker:\n    build: .\n    command: php artisan queue:work\n    x-stackstead:\n      deploy-group: teme\n"
	p := readRepo(t, repoOf(t, map[string]string{"compose.yaml": compose, "Dockerfile": "FROM php:8.4\nEXPOSE 8080\n", "composer.json": "{}"}))
	if p.ReleaseIn != "web" {
		t.Fatalf("release step runs in %q, want web", p.ReleaseIn)
	}
}
