package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// newSourceWorld is a workspace with a server and no GitHub at all, and
// app.create able to read images through images.
func newSourceWorld(t *testing.T, images ImageReader) *cworld {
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
	RegisterActions(w.reg, box, nil, images)
	if _, err := pool.Exec(ctx, fmt.Sprintf(`insert into servers (id, workspace_id, name, cpu_count, mem_total_bytes, last_seen_at) values ('%s', '%s', 'apps-01', 4, %d, now())`, w.server, w.ws, int64(8)<<30)); err != nil {
		t.Fatal(err)
	}
	return w
}

func kumaImages(asked *[]string) ImageReader {
	return func(_ context.Context, ws uuid.UUID, image string) (registry.ImageConfig, error) {
		if asked != nil {
			*asked = append(*asked, ws.String()+" "+image)
		}
		return kumaConfig, nil
	}
}

func (w *cworld) one(t *testing.T, q string, args ...any) string {
	t.Helper()
	var s string
	if err := w.pool.QueryRow(context.Background(), q, args...).Scan(&s); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return s
}

func kumaInput(w *cworld) CreateInput {
	return CreateInput{Source: &Source{Kind: "image", Image: "louislam/uptime-kuma:1"}, ServerID: w.server,
		Parts: []Part{{Name: "uptime-kuma", Kind: KindImage, Public: true, Port: 3001, MemoryMB: 256}}}
}

// An image is made as one image part with its volume, no repository behind
// it, and its tag's line watched; no GitHub is needed.
func TestCreateFromImage(t *testing.T) {
	var asked []string
	w := newSourceWorld(t, kumaImages(&asked))
	if _, err := w.create(kumaInput(w)); err != nil {
		t.Fatal(err)
	}
	if len(asked) != 1 || asked[0] != w.ws.String()+" louislam/uptime-kuma:1" {
		t.Fatalf("asked %v", asked)
	}
	if got := w.one(t, `select string_agg(name || ':' || kind || ':' || image || ':' || tag || ':' || (source->>'active'), ',') from services`); got != "uptime-kuma:app:louislam/uptime-kuma:1:registry" {
		t.Fatalf("services %s", got)
	}
	if got := w.one(t, `select settings->'volumes'->0->>'path' || ' ' || (settings->>'port') from services`); got != "/app/data 3001" {
		t.Fatalf("settings %s", got)
	}
	if got := w.one(t, `select image_repo || ' ' || watch_pattern || ' ' || extract(epoch from watch_every)::int from deploy_groups`); got != "louislam/uptime-kuma 1.* 3600" {
		t.Fatalf("group %s", got)
	}
	if got := w.one(t, `select summary from activity where action = 'app.create'`); got != "Added the app Uptime Kuma from the image louislam/uptime-kuma:1 on apps-01: uptime-kuma" {
		t.Fatalf("activity %q", got)
	}
	if got := w.one(t, `select p.name from projects p`); got != "Uptime Kuma" {
		t.Fatalf("project %q", got)
	}
}

// An image with no version is not watched: :latest changes under it.
func TestCreateFromImageNoTagIsNotWatched(t *testing.T) {
	w := newSourceWorld(t, kumaImages(nil))
	in := kumaInput(w)
	in.Source.Image = "louislam/uptime-kuma"
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select coalesce(watch_pattern, '-') || ' ' || coalesce(nullif(image_repo, ''), '-') from deploy_groups`); got != "- -" {
		t.Fatalf("group %s", got)
	}
	if got := w.one(t, `select tag from services`); got != "latest" {
		t.Fatalf("tag %s", got)
	}
}

// An image whose registry cannot be read is not made until the person says
// the port; then it is made with theirs. A port is never guessed.
func TestCreateFromImageNeedsAPort(t *testing.T) {
	w := newSourceWorld(t, func(context.Context, uuid.UUID, string) (registry.ImageConfig, error) {
		return registry.ImageConfig{}, registry.ErrRateLimited
	})
	in := kumaInput(w)
	in.Parts[0].Port = 0
	_, err := w.create(in)
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "Say which port uptime-kuma answers on.") {
		t.Fatalf("err = %v", err)
	}
	if got := w.one(t, `select count(*)::text from projects`); got != "0" {
		t.Fatalf("made %s projects", got)
	}
	in.Parts[0].Port = 3001
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select settings->>'port' from services`); got != "3001" {
		t.Fatalf("port %s", got)
	}
}

func plausibleSource(files map[string]string) *Source {
	b, err := os.ReadFile("testdata/plausible/compose.yml")
	if err != nil {
		panic(err)
	}
	return &Source{Kind: "compose", File: string(b), Files: files}
}

// Plausible, pasted with its three files: a PostgreSQL Stackstead runs
// linked to the app, ClickHouse with the files mounted, no repository.
func TestCreateFromCompose(t *testing.T) {
	w := newSourceWorld(t, nil)
	in := CreateInput{Source: plausibleSource(plausibleMounts), ServerID: w.server, Parts: []Part{{Name: "plausible", Kind: KindImage, Public: true, Port: 8000, MemoryMB: 512}}}
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select string_agg(name || ':' || kind, ',' order by name) from services`); got != "plausible:app,plausible-db:database,plausible-events-db:app" {
		t.Fatalf("services %s", got)
	}
	if got := w.one(t, `select count(*)::text from database_links`); got != "1" {
		t.Fatalf("links %s", got)
	}
	if got := w.one(t, `select count(*)::text from variables v join services s on s.id = v.service_id where s.name = 'plausible-events-db' and v.next->>'asFile' is not null`); got != "3" {
		t.Fatalf("files mounted %s", got)
	}
	if got := w.one(t, `select summary from activity where action = 'app.create'`); got != "Added the app Plausible from a pasted Compose file on apps-01: plausible, plausible-db, plausible-events-db" {
		t.Fatalf("activity %q", got)
	}
	// Nothing deploys by itself because a new version came out: a file's
	// images are not watched here.
	if got := w.one(t, `select count(*)::text from deploy_groups where watch_pattern is not null`); got != "0" {
		t.Fatalf("watched %s", got)
	}
	if got := w.one(t, `select count(*)::text from services where source->>'active' <> 'registry'`); got != "0" {
		t.Fatalf("a git source was made: %s", got)
	}
}

// A file mounted from beside the Compose file that was not pasted stops the
// deploy and names the file.
func TestCreateFromComposeMissingFile(t *testing.T) {
	w := newSourceWorld(t, nil)
	files := map[string]string{}
	for k, v := range plausibleMounts {
		if k != "clickhouse/logs.xml" {
			files[k] = v
		}
	}
	_, err := w.create(CreateInput{Source: plausibleSource(files), ServerID: w.server})
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "logs.xml") {
		t.Fatalf("err = %v", err)
	}
	if got := w.one(t, `select count(*)::text from projects`); got != "0" {
		t.Fatalf("made %s projects", got)
	}
}

// Review Focus 4: what the page sends is checked against a new read. A part
// the source no longer has, or a different tag, is not made as it was shown.
func TestCreateFromSourceRereads(t *testing.T) {
	w := newSourceWorld(t, kumaImages(nil))
	in := CreateInput{Source: plausibleSource(plausibleMounts), ServerID: w.server, Parts: []Part{{Name: "ghost", Kind: KindImage, MemoryMB: 256}}}
	_, err := w.create(in)
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || err.Error() != "The file changed since it was read. Read it again, then deploy." {
		t.Fatalf("file: %v", err)
	}
	in = kumaInput(w)
	in.Parts = append(in.Parts, Part{Name: "kuma-old", Kind: KindImage, MemoryMB: 256})
	if _, err = w.create(in); !errors.As(err, &inv) || err.Error() != "The image changed since it was read. Read it again, then deploy." {
		t.Fatalf("image: %v", err)
	}
	// The image sent now is the one made, whatever it was when read.
	in = kumaInput(w)
	in.Source.Image = "louislam/uptime-kuma:2"
	if _, err = w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select tag from services`); got != "2" {
		t.Fatalf("tag %s", got)
	}
}

// Only the person's choices are taken from the page: the image, tag, files,
// volumes and settings the browser sends for a part are ignored.
func TestCreateFromSourceIgnoresTheBrowsersParts(t *testing.T) {
	w := newSourceWorld(t, kumaImages(nil))
	in := kumaInput(w)
	in.Parts[0].Image, in.Parts[0].Tag, in.Parts[0].Command = "evil/image", "9", []string{"sh", "-c", "id"}
	in.Parts[0].Dockerfile, in.Parts[0].Context = "evil/Dockerfile", "evil"
	in.Parts[0].DependsOn = []string{"x"}
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select image || ':' || tag || ' ' || coalesce(settings->>'command', '-') from services`); got != "louislam/uptime-kuma:1 -" {
		t.Fatalf("service %s", got)
	}
	// A part sent as built from a repository is not built from one: there is none.
	w = newSourceWorld(t, kumaImages(nil))
	in = kumaInput(w)
	in.Parts[0].Kind = KindBuild
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select image || ' ' || (source->>'active') from services`); got != "louislam/uptime-kuma registry" {
		t.Fatalf("service %s", got)
	}
}

// The Docker socket and a folder of the server's disk can't get through,
// even posted straight to app.create with no proposal first.
func TestCreateFromSourceRefusesSocketAndFolders(t *testing.T) {
	w := newSourceWorld(t, nil)
	file := "services:\n  web:\n    image: nginx:1\n    ports: ['8080:80']\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock\n      - /srv/data:/data\n      - /:/host\n      - ./local:/local\n      - data:/keep\nvolumes:\n  data:\n    driver_opts:\n      type: none\n      o: bind\n      device: /srv/data\n"
	if _, err := w.create(CreateInput{Source: &Source{Kind: "compose", File: file}, ServerID: w.server}); err != nil {
		t.Fatal(err)
	}
	var vols, vars string
	_ = w.pool.QueryRow(context.Background(), `select settings->'volumes' from services`).Scan(&vols)
	_ = w.pool.QueryRow(context.Background(), `select coalesce(string_agg(name, ','), '') from variables`).Scan(&vars)
	var list []struct{ Name, Path string }
	if err := json.Unmarshal([]byte(vols), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].Name != "data" || list[0].Path != "/keep" || strings.Contains(vols, "docker.sock") || strings.Contains(vols, "/srv") || vars != "" {
		t.Fatalf("volumes %s, variables %q", vols, vars)
	}
	// Pasted under their own paths, the files are refused outright.
	for _, name := range []string{"/var/run/docker.sock", "../../etc/passwd"} {
		_, err := w.create(CreateInput{Source: &Source{Kind: "compose", File: file, Files: map[string]string{name: "x"}}, ServerID: w.server})
		var inv *actions.InvalidError
		if !errors.As(err, &inv) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	// extends, include and an env_file from outside: nothing is read.
	for name, f := range map[string]string{
		"extends": "services:\n  web:\n    image: nginx\n    extends:\n      file: /etc/other.yml\n      service: x\n",
		"include": "include:\n  - /etc/other.yml\nservices:\n  web:\n    image: nginx\n",
	} {
		if _, err := w.create(CreateInput{Name: name, Source: &Source{Kind: "compose", File: f}, ServerID: w.server}); err == nil {
			t.Fatalf("%s was made", name)
		}
	}
	if got := w.one(t, `select count(*)::text from projects`); got != "1" {
		t.Fatalf("projects %s", got)
	}
}

// A file with only services that build from source makes nothing, and says why.
func TestCreateFromSourceNothingToMake(t *testing.T) {
	w := newSourceWorld(t, nil)
	_, err := w.create(CreateInput{Source: &Source{Kind: "compose", File: "services:\n  web:\n    build: .\n"}, ServerID: w.server})
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "web builds from source, which needs its repository: use GitHub for it.") {
		t.Fatalf("err = %v", err)
	}
	// Every part left out by hand: nothing to make.
	_, err = w.create(CreateInput{Source: plausibleSource(plausibleMounts), ServerID: w.server, Parts: []Part{
		{Name: "plausible", Kind: KindLeftOut}, {Name: "plausible-db", Kind: KindLeftOut}, {Name: "plausible-events-db", Kind: KindLeftOut}}})
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "There is nothing to make") {
		t.Fatalf("all left out: %v", err)
	}
}

// A repository and a source together are refused, and a source is only a
// source: GitHub is not asked.
func TestCreateRepoAndSource(t *testing.T) {
	w := newCWorld(t, goneReader{})
	in := kumaInput(&cworld{server: w.server})
	in.Repo = Repo{InstallationID: 1, ID: 2}
	_, err := w.create(in)
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "not both") {
		t.Fatalf("err = %v", err)
	}
	// With GitHub gone, an image is still made.
	w2 := newSourceWorld(t, kumaImages(nil))
	if _, err := w2.create(kumaInput(w2)); err != nil {
		t.Fatal(err)
	}
}
