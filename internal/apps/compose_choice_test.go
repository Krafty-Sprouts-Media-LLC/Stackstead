// Tests for which Compose file Add an app reads (#1144): a file that could
// not be read is said with the file that was read instead, an override file
// is not read as if it were the whole app, and a production file holding
// only databases gives way to one that builds the app.
package apps

import (
	"strings"
	"testing"
)

const devStack = "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    depends_on: [db]\n  db:\n    image: postgres:18\n"

// A production file that cannot be read, beside a development one that can:
// the warning names both, and never says the Dockerfile was used.
func TestUnreadableCandidateSaysWhichFileWasRead(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.prod.yml": "services: [this is: not valid",
		"docker-compose.yml":      devStack,
		"Dockerfile":              dockerfileApp,
	}))
	if p.ComposeFile != "docker-compose.yml" {
		t.Fatalf("read %q", p.ComposeFile)
	}
	w := strings.Join(p.Warnings, "\n")
	if strings.Contains(w, "Dockerfile was used instead") {
		t.Fatalf("warnings = %q, but the development Compose file was used", p.Warnings)
	}
	if !strings.Contains(w, "`docker-compose.prod.yml` could not be read, so `docker-compose.yml` was read instead") {
		t.Fatalf("warnings = %q, want the file that failed and the one read", p.Warnings)
	}
	part(t, p, "db")
}

// An override (used with -f docker-compose.yml -f docker-compose.prod.yml)
// changes only some of the base file's services; read alone it would drop
// the database. The base file is read, and the override is named.
func TestOverrideFileIsNotReadAlone(t *testing.T) {
	for name, override := range map[string]string{
		"with images":                      "services:\n  web:\n    image: ghcr.io/acme/web:1\n    restart: always\n",
		"changes only":                     "services:\n  web:\n    restart: always\n    environment:\n      NODE_ENV: production\n",
		"every service, no image or build": "services:\n  web:\n    restart: always\n  db:\n    restart: always\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, map[string]string{
				"docker-compose.prod.yml": override,
				"docker-compose.yml":      devStack,
				"Dockerfile":              dockerfileApp,
			}))
			if p.ComposeFile != "docker-compose.yml" {
				t.Fatalf("read %q, want the base file", p.ComposeFile)
			}
			part(t, p, "db")
			w := strings.Join(p.Warnings, "\n")
			if !strings.Contains(w, "`docker-compose.prod.yml`") || !strings.Contains(w, "override") {
				t.Fatalf("warnings = %q, want the override named", p.Warnings)
			}
		})
	}
}

// A production file that is a whole app is still read, even when it shares
// service names with the development file.
func TestWholeProductionFileStillRead(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.prod.yml": devStack + "  worker:\n    build: .\n    command: node worker.js\n",
		"docker-compose.yml":      devStack,
		"Dockerfile":              dockerfileApp,
	}))
	if p.ComposeFile != "docker-compose.prod.yml" {
		t.Fatalf("read %q", p.ComposeFile)
	}
	if len(p.Warnings) != 0 {
		t.Fatalf("warnings = %q", p.Warnings)
	}
}

// A production file with only databases: the development file, which builds
// the app, is read instead, and the page is told why.
func TestDatabaseOnlyProductionFileGivesWay(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.prod.yml": "services:\n  db:\n    image: postgres:18\n",
		"docker-compose.yml":      devStack + "  worker:\n    build: .\n    command: node worker.js\n",
		"Dockerfile":              dockerfileApp,
	}))
	if p.ComposeFile != "docker-compose.yml" {
		t.Fatalf("read %q, want the development file that builds the app", p.ComposeFile)
	}
	part(t, p, "worker")
	if got := found(p); !strings.Contains(got, "`docker-compose.prod.yml` holds only") {
		t.Fatalf("found = %s", got)
	}
}

// With no file that builds the app, the production one is still read.
func TestDatabaseOnlyFilesKeepTheProductionOne(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.prod.yml": "services:\n  db:\n    image: postgres:18\n",
		"docker-compose.yml":      "services:\n  db:\n    image: postgres:18\n    ports: ['5432:5432']\n",
		"Dockerfile":              dockerfileApp,
	}))
	if p.ComposeFile != "docker-compose.prod.yml" {
		t.Fatalf("read %q", p.ComposeFile)
	}
}

const dockerfileApp = "FROM node:22\nEXPOSE 3000\n"
