package dbupdates_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/dbupdates"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestNewestWithinTheMajor(t *testing.T) {
	pg := []string{"latest", "18", "18.1", "18.2", "18.10", "18-alpine", "18.3-bookworm", "19rc1", "19.0", "17.7"}
	if got := dbupdates.Newest("postgres", "18", pg); got != "18.10" {
		t.Fatalf("PostgreSQL 18 newest = %q, want 18.10 (numbers, not letters)", got)
	}
	if got := dbupdates.Newest("postgres", "16", pg); got != "" {
		t.Fatalf("no 16.x tags, got %q", got)
	}
	redis := []string{"8", "8.2", "8.2.3", "8.2.10", "8.0.5", "9.0.0", "8.2.3-alpine"}
	if got := dbupdates.Newest("redis", "8", redis); got != "8.2.10" {
		t.Fatalf("Redis 8 newest = %q", got)
	}
	// MariaDB and MySQL run a line: its newest patch, never the next line.
	maria := []string{"12.3", "12.3.1", "12.3.10", "12.3.9", "12.3.2-ubi", "12.4.1", "11.8.5", "12", "lts", "12.3.3-noble"}
	if got := dbupdates.Newest("mariadb", "12.3", maria); got != "12.3.10" {
		t.Fatalf("MariaDB 12.3 newest = %q, want 12.3.10", got)
	}
	if got := dbupdates.Newest("mariadb", "11.8", maria); got != "11.8.5" {
		t.Fatalf("MariaDB 11.8 newest = %q, want 11.8.5", got)
	}
	if got := dbupdates.Newest("mariadb", "11.4", maria); got != "" {
		t.Fatalf("no 11.4.x tags, got %q", got)
	}
	mysql := []string{"8.4", "8.4.6", "8.4.13", "8.4.13.1", "8.4.13.1-oracle", "8.4.9", "9.5.0", "8.0.44"}
	if got := dbupdates.Newest("mysql", "8.4", mysql); got != "8.4.13.1" {
		t.Fatalf("MySQL 8.4 newest = %q, want 8.4.13.1 (its hotfix)", got)
	}
	if !dbupdates.Newer("18.2", "18.1") || dbupdates.Newer("18.1", "18.1") || !dbupdates.Newer("8.10.0", "8.9.9") {
		t.Fatal("Newer compares number by number")
	}
	if dbupdates.MovingTag("18@sha256:ab") != "18" || dbupdates.MovingTag("pg18") != "pg18" {
		t.Fatal("MovingTag")
	}
}

type fakeRegistry struct {
	listed  []string
	digests map[string]string
}

func (f *fakeRegistry) Tags(_ context.Context, repo string, _ *proto.RegistryAuth) ([]string, error) {
	f.listed = append(f.listed, repo)
	switch repo {
	case "redis":
		return []string{"8.2.3", "8.2.1"}, nil
	case "valkey/valkey":
		return []string{"9.0.0", "9.0.2", "9.1.0-alpine", "8.1.4"}, nil
	case "mariadb":
		return []string{"12.3.1", "12.3.2", "12.4.0", "11.8.5"}, nil
	case "mysql":
		return []string{"8.4.6", "8.4.7", "9.5.0"}, nil
	}
	return []string{"18.1", "18.2", "17.7"}, nil
}

func (f *fakeRegistry) Digest(_ context.Context, ref string, _ *proto.RegistryAuth) (string, error) {
	return f.digests[ref], nil
}

// The check keeps, for each database, the newest version of its major and
// its own tag pinned to the image it points at now, asking each engine's
// repository once.
func TestCheckKeepsTheNewestAndThePinnedImage(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	proj, env, srv := uuid.New(), uuid.New(), uuid.New()
	pg, pgv, rd, vk := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ma, my := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into servers (id, workspace_id, name) values ($1, $2, 's1')`, []any{srv, ws.ID}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'p')`, []any{proj, ws.ID}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{env, ws.ID, proj, srv}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'database', 'db', 'postgres', '18', '{"database":{"engine":"postgres","version":"18"}}')`, []any{pg, ws.ID, env}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'database', 'vec', 'pgvector/pgvector', 'pg18@sha256:old', '{"database":{"engine":"postgres","version":"18"}}')`, []any{pgv, ws.ID, env}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'database', 'cache', 'redis', '8', '{"database":{"engine":"redis","version":"8"}}')`, []any{rd, ws.ID, env}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'database', 'vcache', 'valkey/valkey', '9', '{"database":{"engine":"valkey","version":"9"}}')`, []any{vk, ws.ID, env}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'database', 'shopdb', 'mariadb', '12.3', '{"database":{"engine":"mariadb","version":"12.3"}}')`, []any{ma, ws.ID, env}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings) values ($1, $2, $3, 'database', 'oradb', 'mysql', '8.4@sha256:old', '{"database":{"engine":"mysql","version":"8.4"}}')`, []any{my, ws.ID, env}},
	} {
		if _, err := pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	reg := &fakeRegistry{digests: map[string]string{"postgres:18": "sha256:aa", "pgvector/pgvector:pg18": "sha256:bb", "redis:8": "sha256:cc", "valkey/valkey:9": "sha256:ee", "mariadb:12.3": "sha256:f1", "mysql:8.4": "sha256:f2"}}
	now := time.Date(2026, 11, 27, 6, 0, 0, 0, time.UTC)
	c := &dbupdates.Checker{Pool: pool, Registry: reg, Now: func() time.Time { return now }, Logf: t.Logf}
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID][2]string{pg: {"18.2", "18@sha256:aa"}, pgv: {"18.2", "pg18@sha256:bb"}, rd: {"8.2.3", "8@sha256:cc"}, vk: {"9.0.2", "9@sha256:ee"},
		ma: {"12.3.2", "12.3@sha256:f1"}, my: {"8.4.7", "8.4@sha256:f2"}}
	for id, w := range want {
		var newest, ref string
		if err := pool.QueryRow(ctx, `select newest, newest_ref from database_versions where service_id = $1`, id).Scan(&newest, &ref); err != nil {
			t.Fatal(err)
		}
		if newest != w[0] || ref != w[1] {
			t.Fatalf("%s: newest %q ref %q, want %v", id, newest, ref, w)
		}
	}
	if len(reg.listed) != 5 {
		t.Fatalf("repositories listed %v, want postgres, redis, valkey, mariadb and mysql once each", reg.listed)
	}
	// The next day, the same images: the long lists are not read again.
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if len(reg.listed) != 5 {
		t.Fatalf("lists read again with nothing new: %v", reg.listed)
	}
	// A new image behind postgres:18: PostgreSQL's list is read again.
	reg.digests["postgres:18"] = "sha256:dd"
	if err := c.Check(ctx); err != nil {
		t.Fatal(err)
	}
	if len(reg.listed) != 6 || reg.listed[5] != "postgres" {
		t.Fatalf("lists = %v, want postgres read again", reg.listed)
	}
}
