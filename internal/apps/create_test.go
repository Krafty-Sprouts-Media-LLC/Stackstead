// Tests for making an app from its proposal (Add an app, plan Task 4).
package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// goneReader is GitHub no longer letting the app read anything.
type goneReader struct{}

func (goneReader) Tree(context.Context, int64, string, string) ([]string, bool, error) {
	return nil, false, github.ErrAccessRemoved
}
func (goneReader) File(context.Context, int64, string, string, string) ([]byte, error) {
	return nil, github.ErrAccessRemoved
}

type cworld struct {
	pool   *pgxpool.Pool
	reg    *actions.Registry
	ws     uuid.UUID
	server uuid.UUID
	box    *secrets.Box
}

func newCWorld(t *testing.T, r Reader) *cworld {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &cworld{pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID, server: uuid.New()}
	box, err := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k"))
	if err != nil {
		t.Fatal(err)
	}
	w.box = box
	RegisterActions(w.reg, box, r)
	for _, q := range []string{
		fmt.Sprintf(`insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, last_seen_at) values ('%s', '%s', 'test-01', 1, %d, now())`, w.server, w.ws, int64(1)<<30),
		fmt.Sprintf(`insert into github_installations (id, workspace_id, installation_id, account_login, account_type) values ('%s', '%s', 1, 'iamkingsleyf', 'User')`, uuid.New(), w.ws),
		`insert into github_repositories (installation_id, repo_id, full_name, default_branch, private) values (1, 2, 'iamkingsleyf/happy', 'main', false), (1, 3, 'iamkingsleyf/telema', 'main', true)`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	return w
}

func (w *cworld) create(in CreateInput) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), "app.create", actions.Call{
		Actor:       actions.Actor{Kind: actions.ActorPerson, Label: "Kingsley", Role: tenancy.RoleOwner, UserID: uuid.New()},
		WorkspaceID: w.ws, Input: raw})
	if err != nil {
		return nil, err
	}
	m, _ := out.(map[string]any)
	return m, nil
}

func happyInput(w *cworld) CreateInput {
	return CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Values: map[string]string{"FAL_KEY": "fal-123"},
		Parts: []Part{{Name: "app", Kind: KindBuild, Public: true, Port: 3000, MemoryMB: 256}}}
}

// happyReader serves testdata/happy whatever the repository is called.
func reader(dir string) Reader { return dirReader{root: filepath.Join("testdata", dir)} }

func TestCreateHappy(t *testing.T) {
	w := newCWorld(t, reader("happy"))
	ctx := context.Background()
	if _, err := w.create(happyInput(w)); err != nil {
		t.Fatal(err)
	}
	var project, env, branch string
	if err := w.pool.QueryRow(ctx, `select p.name, e.name, e.git_branch from projects p join environments e on e.project_id = p.id`).Scan(&project, &env, &branch); err != nil {
		t.Fatal(err)
	}
	if project != "happy" || env != "production" || branch != "main" {
		t.Fatalf("project %q env %q branch %q", project, env, branch)
	}
	var names []string
	rows, _ := w.pool.Query(ctx, `select name from services order by name`)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		names = append(names, n)
	}
	if strings.Join(names, ",") != "app" {
		t.Fatalf("services %v, want only app (nginx left out)", names)
	}
	var source, settings []byte
	var group *uuid.UUID
	_ = w.pool.QueryRow(ctx, `select source, settings, group_id from services where name = 'app'`).Scan(&source, &settings, &group)
	var src struct {
		Active string
		Git    struct{ Dockerfile, Context, FullName string }
	}
	_ = json.Unmarshal(source, &src)
	if src.Active != "git" || src.Git.Dockerfile != "app/Dockerfile" || src.Git.Context != "app" || src.Git.FullName != "iamkingsleyf/happy" || group == nil {
		t.Fatalf("source %s group %v", source, group)
	}
	var s struct {
		Port        int
		MemoryBytes int64
	}
	_ = json.Unmarshal(settings, &s)
	if s.Port != 3000 || s.MemoryBytes != 256<<20 {
		t.Fatalf("settings %s", settings)
	}
	var vars []string
	rows, _ = w.pool.Query(ctx, `select name from variables order by name`)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		vars = append(vars, n)
	}
	// PORT twice: the Compose file's own value on the part, which wins, and
	// the environment's from the Dockerfile. The limits the file writes
	// with a variable are offered with their defaults (#1238).
	if strings.Join(vars, ",") != "APP_CPU_LIMIT,APP_MEMORY_LIMIT,FAL_KEY,PORT,PORT" {
		t.Fatalf("variables %v", vars)
	}
}

func TestCreateTelema(t *testing.T) {
	w := newCWorld(t, reader("telema"))
	ctx := context.Background()
	_, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 3}, ServerID: w.server,
		Values: map[string]string{"GOOGLE_CLIENT_ID": "id", "GOOGLE_CLIENT_SECRET": "secret", "S3_ENDPOINT": "x", "S3_BUCKET": "b", "S3_ACCESS_KEY_ID": "k", "S3_SECRET_ACCESS_KEY": "s"}})
	if err != nil {
		t.Fatal(err)
	}
	var links int
	_ = w.pool.QueryRow(ctx, `select count(*) from database_links`).Scan(&links)
	if links != 4 { // web and worker each reach postgres and redis; minio depends on neither
		t.Fatalf("links = %d", links)
	}
	var kinds []string
	rows, _ := w.pool.Query(ctx, `select name || ':' || kind from services order by name`)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		kinds = append(kinds, n)
	}
	if strings.Join(kinds, ",") != "minio:app,postgres:database,redis:database,web:app,worker:app" {
		t.Fatalf("services %v", kinds)
	}
	var secret, expand bool
	_ = w.pool.QueryRow(ctx, `select (next ->> 'secret')::boolean from variables where name = 'BETTER_AUTH_SECRET'`).Scan(&secret)
	_ = w.pool.QueryRow(ctx, `select (next ->> 'expand')::boolean from variables where name = 'BETTER_AUTH_URL'`).Scan(&expand)
	if !secret || !expand {
		t.Fatalf("BETTER_AUTH_SECRET secret %v, BETTER_AUTH_URL expand %v", secret, expand)
	}
}

func TestNeedsEveryValue(t *testing.T) {
	w := newCWorld(t, reader("happy"))
	in := happyInput(w)
	in.Values = nil
	if _, err := w.create(in); err == nil || err.Error() != "FAL_KEY needs a value before happy can be deployed, or choose Leave it empty." {
		t.Fatalf("err = %v", err)
	}
}

// #810: a needed variable the person chose to leave empty does not stop the
// app; it is made without a value, to set later in Variables.
func TestNeededVariableLeftEmpty(t *testing.T) {
	w := newCWorld(t, reader("happy"))
	in := happyInput(w)
	in.Values = nil
	in.Empty = []string{"FAL_KEY"}
	if _, err := w.create(in); err != nil {
		t.Fatalf("left empty: %v", err)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from variables where name = 'FAL_KEY'`).Scan(&n)
	if n != 0 {
		t.Fatalf("FAL_KEY was set %d times; it was left empty", n)
	}
}

func TestNameTakenOffersAnother(t *testing.T) {
	w := newCWorld(t, reader("happy"))
	if _, err := w.create(happyInput(w)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.create(happyInput(w)); err == nil || err.Error() != "There is already an app called happy. Call this one happy 2, or open the one you have." {
		t.Fatalf("err = %v", err)
	}
}

func TestRepositoryNoLongerShared(t *testing.T) {
	w := newCWorld(t, goneReader{})
	if _, err := w.create(happyInput(w)); err == nil || !strings.Contains(err.Error(), "Stackstead can no longer read iamkingsleyf/happy") {
		t.Fatalf("err = %v", err)
	}
	w2 := newCWorld(t, reader("happy"))
	in := happyInput(w2)
	in.Repo.ID = 99
	if _, err := w2.create(in); err == nil || !strings.Contains(err.Error(), "GitHub does not share that repository") {
		t.Fatalf("unshared err = %v", err)
	}
}

// The app standard: what only the app can change is kept as its To do; a
// left-out proxy kept anyway is an exception on the app.
func TestCreateKeepsTodoAndExceptions(t *testing.T) {
	w := newCWorld(t, reader("happy"))
	ctx := context.Background()
	if _, err := w.create(happyInput(w)); err != nil {
		t.Fatal(err)
	}
	var todos int
	_ = w.pool.QueryRow(ctx, `select count(*) from project_notes where kind = 'todo'`).Scan(&todos)
	if todos < 2 {
		t.Fatalf("to do items = %d, want the cache headers and hidden files", todos)
	}
	w2 := newCWorld(t, reader("happy"))
	in := happyInput(w2)
	in.Parts = append(in.Parts, Part{Name: "nginx", Kind: KindBuild, Port: 80, MemoryMB: 128})
	in.Parts[0].Public = false
	if _, err := w2.create(in); err != nil {
		t.Fatal(err)
	}
	var made int
	_ = w2.pool.QueryRow(ctx, `select count(*) from services where name = 'nginx' and source ->> 'active' = 'git'`).Scan(&made)
	var exc, part string
	_ = w2.pool.QueryRow(ctx, `select text, part from project_notes where kind = 'exception'`).Scan(&exc, &part)
	if made != 1 || !strings.Contains(exc, "nginx") || part != "nginx" {
		t.Fatalf("kept nginx made %d, exception %q about part %q", made, exc, part)
	}
}

// The Compose file the person picked is the one the app is made from, not
// the one Stackstead would have read on its own (#1127).
func TestCreateReadsThePickedComposeFile(t *testing.T) {
	w := newCWorld(t, repoOf(t, map[string]string{
		"compose.prod.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n",
		"compose.yaml":      "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker:\n    build: .\n    command: node worker.js\n",
		"Dockerfile":        "FROM node:22\nEXPOSE 3000\n",
	}))
	in := CreateInput{Repo: Repo{InstallationID: 1, ID: 2, ComposeFile: "compose.yaml"}, ServerID: w.server,
		Parts: []Part{{Name: "web", Kind: KindBuild, Public: true, Port: 3000, MemoryMB: 256}, {Name: "worker", Kind: KindBuild, MemoryMB: 256}}}
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	var names []string
	rows, _ := w.pool.Query(context.Background(), `select name from services order by name`)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		names = append(names, n)
	}
	if strings.Join(names, ",") != "web,worker" {
		t.Fatalf("services %v, want web and worker from compose.yaml", names)
	}
}
