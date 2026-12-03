// Tests for a local-development Compose file (#1270): it is recognised by
// what it holds and said plainly, a docker-compose.override.yml is said not
// applied, and a whole production file is never taken for an override.
package apps

import (
	"strings"
	"testing"
)

// The layout of a repository with only a development Compose file: a local
// PostgreSQL on 5432, the source mounted into the app, a database for
// tests in a profile, and a mail catcher.
var localDev = map[string]string{
	"docker-compose.yml": `services:
  web:
    build: .
    ports: ['3000:3000']
    volumes:
      - ./:/app
      - /app/node_modules
    environment:
      DATABASE_URL: postgres://postgres:postgres@db:5432/app
    depends_on: [db]
  db:
    image: postgres:16
    ports: ['5432:5432']
    environment:
      POSTGRES_PASSWORD: postgres
    volumes: [pgdata:/var/lib/postgresql/data]
  db-test:
    image: postgres:16
    profiles: [test]
    ports: ['5433:5432']
  mailhog:
    image: mailhog/mailhog
    ports: ['8025:8025']
volumes:
  pgdata:
`,
	"Dockerfile": dockerfileApp,
}

func TestLocalDevelopmentFileIsSaidPlainly(t *testing.T) {
	p := readRepo(t, repoOf(t, localDev))
	if p.ComposeFile != "docker-compose.yml" {
		t.Fatalf("read %q", p.ComposeFile)
	}
	w := strings.Join(p.Warnings, "\n")
	for _, seen := range []string{"looks like a local", "`db` publishes port 5432", "`web` mounts the source (`./:/app`)", "`db-test` is in the `test` profile", "`mailhog`"} {
		if !strings.Contains(w, seen) {
			t.Fatalf("warnings = %q, want %q named", p.Warnings, seen)
		}
	}
	// docker compose up does not start the test database: it is offered
	// left out, to keep on the page (#1278).
	for _, x := range p.Parts {
		if x.Name == "db-test" && x.Kind != KindLeftOut {
			t.Fatalf("db-test proposed as a part: %+v", x)
		}
	}
}

// A production Compose file is not said to be local, though it publishes
// the app's port.
func TestProductionFileIsNotLocal(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.yml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    depends_on: [db]\n  db:\n    image: postgres:18\n    volumes: ['./data:/var/lib/postgresql/data']\n",
		"Dockerfile":         dockerfileApp,
	}))
	if w := strings.Join(p.Warnings, "\n"); strings.Contains(w, "local") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
}

// docker compose merges docker-compose.override.yml on a developer's
// machine; Stackstead does not, and says so.
func TestOverrideFileIsSaidNotApplied(t *testing.T) {
	for _, name := range []string{"docker-compose.override.yml", "compose.override.yaml"} {
		t.Run(name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, map[string]string{
				"docker-compose.yml": devStack,
				name:                 "services:\n  web:\n    volumes: ['./:/app']\n",
				"Dockerfile":         dockerfileApp,
			}))
			w := strings.Join(p.Warnings, "\n")
			if !strings.Contains(w, "`"+name+"` is not applied") {
				t.Fatalf("warnings = %q, want %s said not applied", p.Warnings, name)
			}
		})
	}
}

// A whole production file (the app built here, a managed database outside)
// is read, never taken for an override of the development file.
func TestWholeProductionFileIsNeverAnOverride(t *testing.T) {
	for name, prod := range map[string]string{
		"built, no depends_on":   "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      DATABASE_URL: ${DATABASE_URL}\n",
		"two parts, no database": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker:\n    build: .\n    command: node worker.js\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, map[string]string{
				"docker-compose.prod.yml": prod,
				"docker-compose.yml":      devStack + "  worker:\n    build: .\n    command: node worker.js\n    depends_on: [db]\n",
				"Dockerfile":              dockerfileApp,
			}))
			if p.ComposeFile != "docker-compose.prod.yml" {
				t.Fatalf("read %q, warnings %q", p.ComposeFile, p.Warnings)
			}
			for _, x := range p.Parts {
				if x.Name == "db" {
					t.Fatalf("the development database was proposed: %+v", x)
				}
			}
		})
	}
}

// A production file whose app runs from an image it names runs on its own:
// it is no override, though it builds nothing here (#1270; before, it was
// taken for one when the development file's web needed its database).
func TestImageOnlyProductionFileIsNotAnOverride(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.prod.yml": "services:\n  web:\n    image: ghcr.io/acme/web:1\n    restart: always\n",
		"docker-compose.yml":      devStack,
		"Dockerfile":              dockerfileApp,
	}))
	if w := strings.Join(p.Warnings, "\n"); strings.Contains(w, "override") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
	// It builds nothing here, so the development file, which does, is
	// read, and the page says why.
	if p.ComposeFile != "docker-compose.yml" || !strings.Contains(found(p), "`docker-compose.prod.yml` holds only web") {
		t.Fatalf("read %q, found %s", p.ComposeFile, found(p))
	}
}

// An override that restates the build but reaches the base's database by
// name is still an override: read alone, the database would be lost.
func TestOverrideThatBuildsButReachesTheBaseDatabase(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.prod.yml": "services:\n  web:\n    build:\n      context: .\n      target: prod\n    environment:\n      DATABASE_URL: postgres://app:secret@db:5432/app\n",
		"docker-compose.yml":      devStack,
		"Dockerfile":              dockerfileApp,
	}))
	if p.ComposeFile != "docker-compose.yml" || !strings.Contains(strings.Join(p.Warnings, "\n"), "override") {
		t.Fatalf("read %q, warnings %q", p.ComposeFile, p.Warnings)
	}
	part(t, p, "db")
}

// What a development file does that a production one does not: the source
// mounted into a ready-made image, a folder of code, the working folder.
// Folders of data and single files are not the source.
func TestSourceMounts(t *testing.T) {
	for written, want := range map[string]bool{
		".:/app":                               true,
		"./src:/app/src":                       true,
		"${PWD}:/usr/src/app":                  true,
		"./web:/app":                           true,
		"./storage:/var/www/html/storage":      false,
		"./uploads:/app/uploads":               false,
		"./config/app.yml:/app/config/app.yml": false,
		"./nginx.conf:/etc/nginx/nginx.conf":   false,
		"./data:/var/lib/postgresql/data":      false,
	} {
		if got := sourceMount([]any{written}) != ""; got != want {
			t.Errorf("%s: source mount = %v, want %v", written, got, want)
		}
	}
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.yml": "services:\n  web:\n    image: node:20\n    command: npm run dev\n    working_dir: /app\n    volumes: ['.:/app']\n    ports: ['3000:3000']\n",
		"Dockerfile":         dockerfileApp,
	}))
	if !strings.Contains(strings.Join(p.Warnings, "\n"), "`web` mounts the source (`.:/app`)") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
}

// A production file read with a database port published is not called a
// development setup, only said to have what one has.
func TestProductionFileWithAPublishedDatabasePort(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.prod.yml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  db:\n    image: postgres:18\n    ports: ['5432:5432']\n",
		"docker-compose.yml":      devStack,
		"Dockerfile":              dockerfileApp,
	}))
	w := strings.Join(p.Warnings, "\n")
	if strings.Contains(w, "looks like a local") || !strings.Contains(w, "has what a local development setup has: `db` publishes port 5432") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
}
