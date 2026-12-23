package apps

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// #1294: an app whose CI builds its images names an image for every part
// and builds none; Add an app adds no part built here.
func TestImageOnlyComposeAddsNoBuiltPart(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    image: ghcr.io/acme/shop-web:${TAG:-latest}\n    ports: ['3000:3000']\n    depends_on: [db]\n" +
			"  worker:\n    image: ghcr.io/acme/shop-worker:${TAG:-latest}\n    command: node worker.js\n  db:\n    image: postgres:18\n",
		"Dockerfile": "FROM node:22\nEXPOSE 3000\n",
	}))
	for _, x := range p.Parts {
		if x.Kind == KindBuild {
			t.Fatalf("a part built here: %+v", x)
		}
	}
	if len(p.Parts) != 3 {
		t.Fatalf("parts = %+v", p.Parts)
	}
	if !strings.Contains(strings.Join(p.Found, "\n"), "Every part runs an image your CI builds; nothing is built here.") {
		t.Fatalf("found = %q", p.Found)
	}
}

// Added, it has the parts the file names and none built here.
func TestImageOnlyComposeIsAdded(t *testing.T) {
	files := map[string]string{
		"compose.yaml": "services:\n  web:\n    image: ghcr.io/iamkingsleyf/happy-web:1.0\n    ports: ['3000:3000']\n    depends_on: [db]\n  db:\n    image: postgres:18\n",
		"Dockerfile":   "FROM node:22\nEXPOSE 3000\n",
	}
	// The repository Add an app reads when it adds it.
	p, err := Read(context.Background(), repoOf(t, files), Repo{FullName: "iamkingsleyf/happy", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	w := newCWorld(t, repoOf(t, files))
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: p.Parts}); err != nil {
		t.Fatal(err)
	}
	var names string
	if err := w.pool.QueryRow(context.Background(), `select string_agg(name || ':' || kind, ',' order by name) from services`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	if names != "db:database,web:app" {
		t.Fatalf("services %s", names)
	}
}

// A file with databases and test tools only (adminer, mailpit) is for local
// work: the app itself is still built from the repository.
func TestComposeWithToolsOnlyStillAddsTheApp(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  db:\n    image: postgres:18\n  adminer:\n    image: adminer\n  mail:\n    image: axllent/mailpit\n",
		"Dockerfile":   "FROM node:22\nEXPOSE 3000\n",
	}))
	if !hasBuild(p.Parts) {
		t.Fatalf("no app part: %+v", p.Parts)
	}
	if strings.Contains(strings.Join(p.Found, "\n"), "nothing is built here") {
		t.Fatalf("found = %q", p.Found)
	}
}

// #1302 review: services the app uses (object storage, queues, search, a
// proxy) are not the app's own images: beside a Dockerfile, the app is
// still built from the repository.
func TestBackingServicesStillAddTheApp(t *testing.T) {
	for name, services := range map[string]string{
		"postgres, redis and minio": "  db:\n    image: postgres:18\n  cache:\n    image: redis:8\n  files:\n    image: minio/minio:latest\n",
		"chainguard minio":          "  files:\n    image: cgr.dev/chainguard/minio:latest\n",
		"queues and search":         "  mq:\n    image: rabbitmq:4-management\n  kafka:\n    image: bitnami/kafka:3.9\n  search:\n    image: getmeili/meilisearch:v1.12\n  es:\n    image: docker.elastic.co/elasticsearch/elasticsearch:8.17.0\n",
		"a proxy":                   "  proxy:\n    image: nginx:1.27\n",
		"an image of the library":   "  app:\n    image: node:22\n",
		"namespaced databases":      "  db:\n    image: mysql/mysql-server:8.0\n  sql:\n    image: mcr.microsoft.com/mssql/server:2022-latest\n",
		"namespaced services":       "  kafka:\n    image: confluentinc/cp-kafka:7.8\n  zk:\n    image: confluentinc/cp-zookeeper:7.8\n  mc:\n    image: minio/mc\n  blobs:\n    image: mcr.microsoft.com/azure-storage/azurite\n",
		"namespaced proxies":        "  proxy:\n    image: nginxproxy/nginx-proxy:1.6\n  web:\n    image: nginxinc/nginx-unprivileged:1.27\n",
		"temporal":                  "  temporal:\n    image: temporalio/auto-setup:1.25\n  ui:\n    image: temporalio/ui:2.31\n",
	} {
		t.Run(name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, map[string]string{
				"compose.yaml": "services:\n" + services,
				"Dockerfile":   "FROM node:22\nEXPOSE 3000\n",
			}))
			if !hasBuild(p.Parts) {
				t.Fatalf("no app part: %+v", p.Parts)
			}
			if strings.Contains(strings.Join(p.Found, "\n"), "nothing is built here") {
				t.Fatalf("found = %q", p.Found)
			}
		})
	}
}

// Telema's own layout keeps its web part.
func TestTelemaLocalKeepsItsWebPart(t *testing.T) {
	p, err := Read(context.Background(), reader("telema-local"), Repo{FullName: "acme/telema", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if x := part(t, p, "web"); x.Kind != KindBuild {
		t.Fatalf("web = %+v", x)
	}
}

// #1303 review: only the owner's own images skip the part built here. Any
// other image beside a Dockerfile, on a list or not, keeps it, as before
// #1302: the person can remove it.
func TestOnlyTheOwnersImagesSkipTheBuiltPart(t *testing.T) {
	for name, c := range map[string]struct {
		services string
		built    bool
	}{
		"phpmyadmin beside postgres": {"  db:\n    image: postgres:18\n  pma:\n    image: phpmyadmin/phpmyadmin:5\n", true},
		"portainer":                  {"  ui:\n    image: portainer/portainer-ce:2.21\n", true},
		"an exporter":                {"  metrics:\n    image: prometheuscommunity/postgres-exporter:v0.16\n", true},
		"another owner's app":        {"  web:\n    image: ghcr.io/someone-else/shop-web:1.0\n    ports: ['3000:3000']\n", true},
		"a library image on a host":  {"  app:\n    image: index.docker.io/library/node:22\n", true},
		"the owner's app":            {"  web:\n    image: ghcr.io/acme/shop-web:1.0\n    ports: ['3000:3000']\n  db:\n    image: postgres:18\n", false},
		"the owner's app on Hub":     {"  web:\n    image: acme/shop-web:1.0\n    ports: ['3000:3000']\n", false},
		"the owner's registry":       {"  web:\n    image: acme.azurecr.io/shop-web:1.0\n    ports: ['3000:3000']\n", false},
		"the owner's and another's":  {"  web:\n    image: ghcr.io/acme/shop-web:1.0\n    ports: ['3000:3000']\n  pma:\n    image: phpmyadmin/phpmyadmin:5\n", true},
	} {
		t.Run(name, func(t *testing.T) {
			p := readRepo(t, repoOf(t, map[string]string{
				"compose.yaml": "services:\n" + c.services,
				"Dockerfile":   "FROM node:22\nEXPOSE 3000\n",
			}))
			if hasBuild(p.Parts) != c.built {
				t.Fatalf("built here %v, want %v: %+v", hasBuild(p.Parts), c.built, p.Parts)
			}
			said := strings.Contains(strings.Join(p.Found, "\n"), "Every part runs an image your CI builds; nothing is built here")
			if said == c.built {
				t.Fatalf("found = %q", p.Found)
			}
		})
	}
}

// A part built here only in a profile, beside the app's images: nothing is
// built unless it is kept, and that is said.
func TestImageOnlyComposeWithAProfiledBuild(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    image: ghcr.io/acme/shop-web:1.0\n    ports: ['3000:3000']\n" +
			"  trial:\n    build: .\n    profiles: [trial]\n",
		"Dockerfile": "FROM node:22\nEXPOSE 3000\n",
	}))
	if hasBuild(p.Parts) || len(p.Parts) != 2 {
		t.Fatalf("parts: %+v", p.Parts)
	}
	if x := part(t, p, "trial"); x.Kind != KindLeftOut || x.KeepAs != KindBuild {
		t.Fatalf("trial = %+v", x)
	}
	found := strings.Join(p.Found, "\n")
	if !strings.Contains(found, "Every part runs an image your CI builds; nothing is built here unless you keep trial, built from the repository in a profile.") {
		t.Fatalf("found = %q", found)
	}
}

// #1302 review: an image is the owner's by its namespace, not by its name
// or a registry that starts like the owner.
func TestOwnImage(t *testing.T) {
	for _, c := range []struct {
		image, repo string
		own         bool
	}{
		{"ghcr.io/acme/web", "acme/shop", true},
		{"acme/web", "acme/shop", true},
		{"ghcr.io/someone/web", "acme/shop", false},
		{"bitnami/plausible", "plausible/analytics", false},
		{"docker.io/someone/x", "docker/shop", false},
		{"quay.io/someone/x", "quay/shop", false},
		{"acme.azurecr.io/web", "acme/shop", true},
		{"index.docker.io/acme/web", "acme/shop", true},
		{"docker.io/library/x", "docker/shop", false},
		{"acme.jfrog.io/web", "acme/shop", true},
		{"codeberg.org/someone/x", "codeberg/shop", false},
		{"docker.pkg.github.com/other/r/x", "docker/shop", false},
		{"us.gcr.io/p/x", "us/shop", false},
		{"registry.redhat.io/ubi9/x", "registry/shop", false},
		// Shared registries: the owner is the first namespace, never a
		// later one (#1294 low items).
		{"ghcr.io/someone/acme/web", "acme/shop", false},
		{"someone/acme", "acme/shop", false},
		{"registry.gitlab.com/acme/shop/web", "acme/shop", true},
		{"docker.pkg.github.com/acme/shop/web", "acme/shop", true},
		{"${REGISTRY:-ghcr.io}/acme/web", "acme/shop", true},
		{"${REGISTRY}/someone/acme", "acme/shop", false},
		{"ACME/Web", "Acme/shop", true},
	} {
		if got := services.OwnImage(c.image, c.repo); got != c.own {
			t.Errorf("OwnImage(%q, %q) = %v, want %v", c.image, c.repo, got, c.own)
		}
	}
}

// A database beside a part built from the top Dockerfile only in a profile:
// the app is still built from the repository, and the page says the left
// out part builds the same, so keeping both builds it twice.
func TestProfiledBuildOfTheSameDockerfileIsSaid(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  db:\n    image: postgres:18\n  trial:\n    build: .\n    profiles: [trial]\n",
		"Dockerfile":   "FROM node:22\nEXPOSE 3000\n",
	}))
	if x := part(t, p, "shop"); x.Kind != KindBuild {
		t.Fatalf("shop = %+v", x)
	}
	if !strings.Contains(strings.Join(p.Found, "\n"), "shop is built from `Dockerfile`, as trial is in a profile: keep trial only if it runs something else.") {
		t.Fatalf("found = %q", p.Found)
	}
}
