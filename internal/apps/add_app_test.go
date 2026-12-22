// Tests for the Add an app page's server side (#803): a data store comes in
// private and with the memory it needs, a version Stackstead does not run is
// a choice shown amber, and each thing a left-out proxy did is one row.
package apps

import (
	"strings"
	"testing"
)

// ClickHouse is not a web page. Its image publishes a port for local work;
// it must not come in public, and 256 MB would have it killed. Stackstead
// runs it (#715): a database part on the newest line, which reads 25.3's data.
func TestClickHouseComesInPrivateWithMemory(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  clickhouse:\n    image: clickhouse/clickhouse-server:25.3\n    ports: ['8123:8123']\n",
		"Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
	}))
	ch := part(t, p, "clickhouse")
	if ch.Public {
		t.Fatalf("clickhouse is public: %+v", ch)
	}
	if ch.Kind != KindDatabase || ch.Engine != "clickhouse" || ch.Version != "26.8" || ch.MemoryMB < 1024 || strings.Contains(ch.What, "upgrades") {
		t.Fatalf("clickhouse = %+v, want a private ClickHouse part with at least 1024 MB", ch)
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

// #715: when Stackstead runs the ClickHouse, the file's CLICKHOUSE_PASSWORD
// is used only by the database's own settings and by the parts' values the
// link replaces: it is not asked of the person.
func TestManagedClickHouseAsksForNoPassword(t *testing.T) {
	file := "services:\n  clickhouse:\n    image: clickhouse/clickhouse-server:26.8\n    environment:\n      CLICKHOUSE_USER: countlytics\n      CLICKHOUSE_PASSWORD: ${CLICKHOUSE_PASSWORD:?set it}\n" +
		"  web:\n    image: ghcr.io/example/countlytics-web:1.0.0\n    ports: ['3000:3000']\n    environment:\n      CLICKHOUSE_URL: http://clickhouse:8123\n      CLICKHOUSE_PASSWORD: ${CLICKHOUSE_PASSWORD:?set it}\n"
	p := mustPasted(t, file, nil)
	if k := part(t, p, "clickhouse").Kind; k != KindDatabase {
		t.Fatalf("clickhouse is a %s part, want a database Stackstead runs", k)
	}
	for _, v := range p.Vars {
		if v.Name == "CLICKHOUSE_PASSWORD" && (v.State == VarNeed || v.Required) {
			t.Errorf("CLICKHOUSE_PASSWORD is asked of the person (%s, required %v)", v.State, v.Required)
		}
	}
}
