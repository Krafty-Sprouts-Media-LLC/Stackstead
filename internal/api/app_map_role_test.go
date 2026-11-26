// Tests for what each part of an app's map does (its role) and for finding
// file storage off the server from variable names alone.
package api

import (
	"testing"

	"github.com/google/uuid"
)

func TestPartRole(t *testing.T) {
	cases := []struct {
		kind, schedule, image, engine, name, want string
		port                                      int
	}{
		{"database", "", "postgres", "postgres", "pg", "database", 5432},
		{"database", "", "redis", "redis", "redis", "cache", 6379},
		{"app", "0 3 * * *", "ghcr.io/org/web", "", "nightly", "job", 0},
		{"app", "", "ghcr.io/org/web", "", "web", "web", 3000},
		{"app", "", "ghcr.io/org/web", "", "worker", "worker", 0},
		{"app", "", "docker.io/library/nginx:1.27", "", "front", "proxy", 80},
		{"app", "", "ghcr.io/org/app-nginx", "", "nginx", "proxy", 80}, // built from the repository, named nginx
		{"app", "", "getmeili/meilisearch:v1.12", "", "search", "search", 7700},
		{"app", "", "rustfs/rustfs@sha256:ab", "", "files", "files", 9000},
		{"app", "", "valkey/valkey:8", "", "cache", "cache", 6379},
		{"app", "", "clickhouse/clickhouse-server", "", "clickhouse", "database", 8123},
	}
	for _, c := range cases {
		if got := partRole(c.kind, c.port, c.schedule, c.image, c.engine, c.name); got != c.want {
			t.Errorf("partRole(%q, %d, %q, %q, %q, %q) = %q, want %q", c.kind, c.port, c.schedule, c.image, c.engine, c.name, got, c.want)
		}
	}
}

func TestStorageVar(t *testing.T) {
	cases := map[string]string{
		"R2_BUCKET_NAME":   "Cloudflare R2, off the server",
		"S3_BUCKET":        storageGeneric,
		"AWS_S3_BUCKET":    storageGeneric,
		"S3_ENDPOINT":      storageGeneric,
		"B2_BUCKET":        "Backblaze B2, off the server",
		"SPACES_ENDPOINT":  "DigitalOcean Spaces, off the server",
		"DATABASE_URL":     "",
		"ENDPOINT":         "",
		"BUCKETLIST_TOKEN": "",
	}
	for name, want := range cases {
		got, ok := storageVar(name)
		if got != want || ok != (want != "") {
			t.Errorf("storageVar(%q) = %q, %v; want %q", name, got, ok, want)
		}
	}
}

func TestOutsideParts(t *testing.T) {
	env := uuid.New()
	web := mapPart{ID: uuid.New(), Kind: "app", Role: "web"}
	worker := mapPart{ID: uuid.New(), Kind: "app", Role: "worker"}
	pg := mapPart{ID: uuid.New(), Kind: "database", Role: "database"}

	// A bucket set for the whole environment: every part that runs code reaches it.
	parts := []mapPart{web, worker, pg}
	out := outsideParts(env, parts, []mapVar{{name: "R2_BUCKET"}})
	if len(out) != 1 || !out[0].Outside || out[0].Where != "Cloudflare R2, off the server" || out[0].Kind != "outside" {
		t.Fatalf("outside = %+v", out)
	}
	if len(parts[0].Reaches) != 1 || len(parts[1].Reaches) != 1 || len(parts[2].Reaches) != 0 {
		t.Fatalf("reaches = %v %v %v", parts[0].Reaches, parts[1].Reaches, parts[2].Reaches)
	}
	// The same id every time, so the page keeps its selection.
	if again := outsideParts(env, []mapPart{web}, []mapVar{{name: "R2_BUCKET"}}); again[0].ID != out[0].ID {
		t.Fatal("the outside part's id changed")
	}
	// Set on one part only: only that part reaches it.
	parts = []mapPart{web, worker}
	outsideParts(env, parts, []mapVar{{service: &worker.ID, name: "S3_BUCKET"}})
	if len(parts[0].Reaches) != 0 || len(parts[1].Reaches) != 1 {
		t.Fatalf("one part's bucket: reaches = %v %v", parts[0].Reaches, parts[1].Reaches)
	}
	// The app keeps its files on the server: the variables point there.
	files := mapPart{ID: uuid.New(), Kind: "app", Role: "files"}
	if out := outsideParts(env, []mapPart{web, files}, []mapVar{{name: "S3_BUCKET"}}); out != nil {
		t.Fatalf("with its own file store = %+v", out)
	}
	// No storage variable, nothing outside.
	if out := outsideParts(env, []mapPart{web}, []mapVar{{name: "DATABASE_URL"}}); out != nil {
		t.Fatalf("no storage = %+v", out)
	}
}
