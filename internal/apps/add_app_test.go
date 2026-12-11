// Tests for the Add an app page's server side (#803): a data store comes in
// private and with the memory it needs, a version Stackstead does not run is
// a choice shown amber, and each thing a left-out proxy did is one row.
package apps

import (
	"strings"
	"testing"
)

// ClickHouse is not a web page. Its image publishes a port for local work;
// it must not come in public, and 256 MB would have it killed.
func TestClickHouseComesInPrivateWithMemory(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  clickhouse:\n    image: clickhouse/clickhouse-server:25.3\n    ports: ['8123:8123']\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	ch := part(t, p, "clickhouse")
	if ch.Public {
		t.Fatalf("clickhouse is public: %+v", ch)
	}
	if ch.Kind != KindImage || ch.MemoryMB < 1024 {
		t.Fatalf("clickhouse = %+v, want a private image part with at least 1024 MB", ch)
	}
	if w := part(t, p, "web"); !w.Public {
		t.Fatalf("web = %+v, want it public", w)
	}
}

// A memory limit the file sets itself is kept.
func TestClickHouseKeepsTheFilesOwnMemory(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  clickhouse:\n    image: clickhouse/clickhouse-server\n    deploy:\n      resources:\n        limits:\n          memory: 2g\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	if ch := part(t, p, "clickhouse"); ch.MemoryMB != 2048 {
		t.Fatalf("clickhouse memory = %d, want the file's 2048", ch.MemoryMB)
	}
}

// A database version Stackstead does not run is a choice, so it is an amber
// warning and not a "found" tick; a tag with no number names no version.
func TestUnofferedVersionIsAWarningNotATick(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  cache:\n    image: redis:alpine\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	if strings.Contains(found(p), "not one Stackstead runs") {
		t.Fatalf("shown as found: %q", found(p))
	}
	if len(p.Warnings) != 1 || !strings.Contains(p.Warnings[0], "it runs Redis 8") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
	if strings.Contains(p.Warnings[0], "Redis alpine") {
		t.Fatalf("names a version called alpine: %q", p.Warnings[0])
	}
}

// Each thing a left-out proxy did is one row; one that leaves a To do ends in
// that To do, and the To do is not listed again by itself.
func TestProxyDidEndsInItsToDo(t *testing.T) {
	did, todo := proxyDid("gzip on;\nlocation ~ /\\. { deny all; }\nexpires 30d;\n")
	if len(todo) != 2 {
		t.Fatalf("todo = %q", todo)
	}
	for _, item := range todo {
		n := 0
		for _, d := range did {
			if strings.HasSuffix(d, ": To do: "+item) {
				n++
			}
		}
		if n != 1 {
			t.Errorf("To do %q is on %d did rows, want one: %q", item, n, did)
		}
	}
	for _, d := range did {
		if !strings.Contains(d, ": ") {
			t.Errorf("did row %q has no answer", d)
		}
	}
}

// A proxy that lists a data store among its upstreams must not make the
// store public again: backing stores are never web pages (#1014).
func TestProxyUpstreamNeverMakesAStorePublic(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  clickhouse:\n    image: clickhouse/clickhouse-server:25.3\n    ports: ['8123:8123']\n  nginx:\n    image: nginx:1.27\n    ports: ['80:80']\n    depends_on: [web, clickhouse]\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	if ch := part(t, p, "clickhouse"); ch.Public {
		t.Fatalf("clickhouse is public behind the proxy: %+v", ch)
	}
	if w := part(t, p, "web"); !w.Public {
		t.Fatalf("web = %+v, want it public", w)
	}
}

// A memory size the file sets above 2 GB, written as a variable with a
// default as biobele's worker-video does, is kept, not replaced (#1720).
func TestTheFilesLargeMemoryIsKept(t *testing.T) {
	for _, line := range []string{"mem_limit: 3g", "mem_limit: ${VIDEO_WORKER_MEMORY:-3g}", "deploy:\n      resources:\n        limits:\n          memory: ${M:-3g}"} {
		p := readRepo(t, repoOf(t, map[string]string{
			"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker-video:\n    build: .\n    command: node worker.js\n    " + line + "\n",
			"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		}))
		if w := part(t, p, "worker-video"); w.MemoryMB != 3072 {
			t.Errorf("%s: worker-video memory = %d, want the file's 3072", line, w.MemoryMB)
		}
	}
}

// #1733: a Postgres-family image books by how it is made, as the server
// counts it: 170 MB as a Stackstead database; run as a plain part, by its
// image alone (postgres measured, pgvector not: half its 1 GB ceiling).
// The page is told both, read from the Compose file as Read makes them.
func TestEstimateFollowsHowThePartIsMade(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n" +
			"  db:\n    image: postgres:18\n    mem_limit: 1g\n" +
			"  vec:\n    image: pgvector/pgvector:pg17\n    mem_limit: 1g\n",
		"Dockerfile": "FROM node:20\nEXPOSE 3000\n",
	}))
	p.FillBooking()
	for _, c := range []struct {
		name                   string
		database, plain, books int
	}{{"db", 170, 170, 170}, {"vec", 170, 0, 170}} {
		x := part(t, p, c.name)
		if x.Kind != KindDatabase || x.EstimateDatabaseMB != c.database || x.EstimatePlainMB != c.plain || x.BookMB() != c.books {
			t.Errorf("%s: kind %s, as a database %d, plain %d, books %d", c.name, x.Kind, x.EstimateDatabaseMB, x.EstimatePlainMB, x.BookMB())
		}
		// Made plain, as create makes it.
		x.Kind, x.Image = KindImage, x.Planned.Image
		if want := map[string]int{"db": 170, "vec": 512}[c.name]; x.BookMB() != want {
			t.Errorf("%s made plain books %d, want %d", c.name, x.BookMB(), want)
		}
	}
}
