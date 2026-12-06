// pgvector against its real image (#1453): an app's own user may not make
// the extension, the helper makes it as the main user and the stats read
// sees it; a vector column is made, filled and indexed by the app's user,
// backed up, restored into a new copy that never had the extension, and
// queried there by nearness. It needs Docker on Linux.
package agent

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go/wait"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
)

// vectorImage is the image Stackstead runs a new PostgreSQL 18 database with
// pgvector on (databases.PGVectorBase).
const vectorImage = "pgvector/pgvector:pg18-" + databases.PGVectorBase

func realVector(t *testing.T) (DBExec, ContainerExec, string) {
	t.Helper()
	d, name := realDatabase(t, vectorImage, map[string]string{"POSTGRES_USER": "app", "POSTGRES_DB": "app", "POSTGRES_PASSWORD": "pw"}, nil,
		wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(3*time.Minute))
	exec := func(ctx context.Context, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
		return d.ExecIn(ctx, name, cmd, stdin, stdout)
	}
	return exec, d, name
}

func vectorSQL(t *testing.T, exec DBExec, user, sql string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	se, err := exec(context.Background(), []string{"psql", "-X", "-q", "-tA", "-v", "ON_ERROR_STOP=1", "-U", user, "-d", "app", "-c", sql}, nil, &out)
	if err != nil {
		return se, err
	}
	return strings.TrimSpace(out.String()), nil
}

func TestPGVectorMadeBackedUpRestoredAndQueried(t *testing.T) {
	src, ex, name := realVector(t)
	ctx := context.Background()

	// The server says which Debian release it runs on, so turning pgvector
	// on later picks pgvector's image on the same one.
	v, err := aboutServer(ctx, ex, name, "app", "app")
	if err != nil {
		t.Fatal(err)
	}
	if base, err := databases.BaseOf(v); err != nil || base != databases.PGVectorBase {
		t.Fatalf("version() = %q: base %q %v", v, base, err)
	}

	// The app's own user, as Stackstead makes it (#740), may not make the
	// extension: it is not trusted.
	if se, err := src(ctx, []string{"psql", "-X", "-q", "-U", "app", "-d", "app", "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(userSQL("make", "app_web", "app", "app", "SCRAM-SHA-256$4096:c2FsdA==$a2V5:a2V5")), io.Discard); err != nil {
		t.Fatal(se, err)
	}
	if _, err := vectorSQL(t, src, "app_web", "create extension vector"); err == nil {
		t.Fatal("the app's own user made the extension")
	}
	_, before, err := readPostgres(ctx, ex, name, "app", "app", time.Now(), dbMark{})
	if err != nil || before.vector {
		t.Fatalf("before: vector %v, %v", before.vector, err)
	}
	// The helper makes it as the main user; again is nothing.
	for range 2 {
		if err := makeVector(ctx, ex, name, "app", "app"); err != nil {
			t.Fatal(err)
		}
	}
	if _, after, err := readPostgres(ctx, ex, name, "app", "app", time.Now(), dbMark{}); err != nil || !after.vector {
		t.Fatalf("after: vector %v, %v", after.vector, err)
	}

	// The app's user makes a vector column, fills it and indexes it.
	if se, err := vectorSQL(t, src, "app_web", `create table docs (id int primary key, embedding vector(3));
		insert into docs values (1, '[1,0,0]'), (2, '[0,1,0]'), (3, '[0,0,1]'), (4, '[0.9,0.1,0]');
		create index on docs using hnsw (embedding vector_l2_ops)`); err != nil {
		t.Fatal(se, err)
	}

	// Backed up, and restored into a new copy that never had the extension.
	var file bytes.Buffer
	if err := pgDumpBundle(ctx, src, "app", []string{"app"}, &file); err != nil {
		t.Fatal(err)
	}
	into, _, _ := realVector(t)
	if got, err := vectorSQL(t, into, "app", "select count(*) from pg_extension where extname = 'vector'"); err != nil || got != "0" {
		t.Fatalf("the copy has the extension before the restore: %q %v", got, err)
	}
	open := func(w io.Writer) error {
		_, err := io.Copy(w, bytes.NewReader(file.Bytes()))
		return err
	}
	owners, counts, _, err := pgLoadBundle(ctx, into, "app", "app", nil, open, src, "app", nil)
	if err != nil {
		t.Fatal(err)
	}
	if owners.none != "" || len(counts) != 1 || counts[0].Name != "docs" || counts[0].N != 4 {
		t.Fatalf("owners %q counts %+v", owners.none, counts)
	}
	// Queried by nearness there, through its index.
	near, err := vectorSQL(t, into, "app", "set enable_seqscan = off; select string_agg(id::text, ',') from (select id from docs order by embedding <-> '[1,0.05,0]' limit 2) n")
	if err != nil || near != "1,4" {
		t.Fatalf("nearest = %q %v, want 1,4", near, err)
	}
	plan, err := vectorSQL(t, into, "app", "set enable_seqscan = off; explain select id from docs order by embedding <-> '[1,0,0]' limit 1")
	if err != nil || !strings.Contains(plan, "docs_embedding_idx") {
		t.Fatalf("plan = %q %v, want the index", plan, err)
	}
}
