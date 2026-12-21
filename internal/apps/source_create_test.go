package apps

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	return func(_ context.Context, ws uuid.UUID, image string, _ string) (registry.ImageConfig, error) {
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

// The registry answered, but the image names no port (no EXPOSE): it is not
// made until the person says the port; then it is made with theirs, and the
// folders the registry said it keeps. A port is never guessed.
func TestCreateFromImageNeedsAPort(t *testing.T) {
	w := newSourceWorld(t, func(context.Context, uuid.UUID, string, string) (registry.ImageConfig, error) {
		return registry.ImageConfig{Volumes: []string{"/app/data"}}, nil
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
	if got := w.one(t, `select settings->>'port' || ' ' || (settings->'volumes'->0->>'path') from services`); got != "3001 /app/data" {
		t.Fatalf("settings %s", got)
	}
}

// The registry answered when the page was shown but fails when the app is
// made: nothing is made, even though the page sent the port. Without the
// registry the image's data folders are unknown, and an app made without
// them would lose its data on the next deploy.
func TestCreateFromImageRegistryFailsAtCreate(t *testing.T) {
	calls := 0
	reader := func(_ context.Context, _ uuid.UUID, _ string, _ string) (registry.ImageConfig, error) {
		calls++
		if calls == 1 {
			return kumaConfig, nil
		}
		return registry.ImageConfig{}, registry.ErrRateLimited
	}
	w := newSourceWorld(t, reader)
	// The page's read: it works, and shows the port and the folder.
	if _, err := ReadSource(context.Background(), Source{Kind: "image", Image: "louislam/uptime-kuma:1"}, func(ctx context.Context, image string) (registry.ImageConfig, error) {
		return reader(ctx, w.ws, image, "")
	}); err != nil {
		t.Fatal(err)
	}
	in := kumaInput(w)
	in.Parts[0].Port = 3001
	_, err := w.create(in)
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || err.Error() != "Docker Hub is limiting how often Stackstead may read it right now. Wait a few minutes, or save a login for it in Settings, Integrations, which lifts the limit. Nothing was made." {
		t.Fatalf("err = %v", err)
	}
	if got := w.one(t, `select count(*)::text from projects`); got != "0" {
		t.Fatalf("made %s projects", got)
	}
	if got := w.one(t, `select count(*)::text from services`); got != "0" {
		t.Fatalf("made %s services", got)
	}
}

// A data folder the page shows is the folder the part gets: /app/data/ is
// tidied to /app/data in both, never promised and then dropped.
func TestCreateFromImageTidiesFolder(t *testing.T) {
	cfg := registry.ImageConfig{Ports: []int{3001}, Volumes: []string{"/app/data/"}}
	w := newSourceWorld(t, func(context.Context, uuid.UUID, string, string) (registry.ImageConfig, error) { return cfg, nil })
	p, err := ReadSource(context.Background(), Source{Kind: "image", Image: "louislam/uptime-kuma:1"}, func(context.Context, string) (registry.ImageConfig, error) { return cfg, nil })
	if err != nil {
		t.Fatal(err)
	}
	if f := found(p); !strings.Contains(f, "keeps its data in `/app/data`") {
		t.Fatalf("found = %q", f)
	}
	if _, err := w.create(kumaInput(w)); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select coalesce(string_agg(v->>'path', ','), '') from services, jsonb_array_elements(settings->'volumes') v`); got != "/app/data" {
		t.Fatalf("volumes %s", got)
	}
}

// A folder Stackstead cannot keep is said on the page, and the app is not
// made without it.
func TestCreateFromImageRefusesFolderItCannotKeep(t *testing.T) {
	for _, folder := range []string{"/app/my data", "/app/a:b"} {
		cfg := registry.ImageConfig{Ports: []int{3001}, Volumes: []string{"/app/data", folder}}
		reader := func(context.Context, uuid.UUID, string, string) (registry.ImageConfig, error) { return cfg, nil }
		w := newSourceWorld(t, reader)
		p, err := ReadSource(context.Background(), Source{Kind: "image", Image: "louislam/uptime-kuma:1"}, func(context.Context, string) (registry.ImageConfig, error) { return cfg, nil })
		if err != nil {
			t.Fatal(err)
		}
		if f := found(p); strings.Contains(f, folder) {
			t.Fatalf("%s: found promises it: %q", folder, f)
		}
		if w := strings.Join(p.Warnings, "\n"); !strings.Contains(w, "cannot keep") || !strings.Contains(w, folder) {
			t.Fatalf("%s: warnings = %q", folder, w)
		}
		_, err = w.create(kumaInput(w))
		var inv *actions.InvalidError
		if !errors.As(err, &inv) || !strings.Contains(err.Error(), "cannot keep the folder `"+folder+"`") || !strings.Contains(err.Error(), "nothing was made") {
			t.Fatalf("%s: err = %v", folder, err)
		}
		if got := w.one(t, `select count(*)::text from projects`); got != "0" {
			t.Fatalf("%s: made %s projects", folder, got)
		}
	}
}

// Waiting does not help when the registry asks for a login, or has no such
// image: the real reason is said, and "try again" only for what may pass.
func TestCreateFromImageSaysTheRealReason(t *testing.T) {
	for name, c := range map[string]struct {
		err   error
		says  string
		retry bool
	}{
		"login":     {registry.ErrAuth, "asked for a login", false},
		"not found": {registry.ErrNotFound, "cannot be found on Docker Hub", false},
		"down":      {errors.New("500"), "just now", true},
		// #1927: a refusal waiting will not change, and Docker Hub's login
		// answer for a name that does not exist, are not "try again".
		"refused":   {&registry.Problem{Kind: registry.ErrRefused, Message: "docker.io refused to show it (it answered 400). Check the image's name."}, "answered 400", false},
		"hub login": {registry.ErrAuth, "check its name", false},
		// A limit keeps its advice: a saved login lifts it.
		"limited": {registry.ErrRateLimited, "save a login", false},
	} {
		w := newSourceWorld(t, func(context.Context, uuid.UUID, string, string) (registry.ImageConfig, error) {
			return registry.ImageConfig{}, c.err
		})
		in := kumaInput(w)
		_, err := w.create(in)
		var inv *actions.InvalidError
		if !errors.As(err, &inv) || !strings.Contains(err.Error(), c.says) || !strings.Contains(strings.ToLower(err.Error()), "nothing was made") {
			t.Fatalf("%s: err = %v", name, err)
		}
		if strings.Contains(err.Error(), "Try again in a few minutes") != c.retry {
			t.Fatalf("%s: retry advice wrong: %v", name, err)
		}
	}
}

// Following an image's tag line is on unless the page says watch: false.
func TestCreateFromImageWatchOff(t *testing.T) {
	w := newSourceWorld(t, kumaImages(nil))
	in := kumaInput(w)
	off := false
	in.Watch = &off
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select coalesce(watch_pattern, '-') || ' ' || coalesce(nullif(image_repo, ''), '-') from deploy_groups`); got != "- -" {
		t.Fatalf("group %s", got)
	}
	if got := w.one(t, `select tag from services`); got != "1" {
		t.Fatalf("tag %s", got)
	}
	var raw CreateInput
	if err := json.Unmarshal([]byte(`{"source":{"kind":"image","image":"a/b:1"},"watch":false}`), &raw); err != nil || raw.Watch == nil || *raw.Watch {
		t.Fatalf("watch: %v %+v", err, raw.Watch)
	}
}

// What a pasted Compose file asks for that Stackstead never grants never
// reaches a part, whatever the file says: posted straight to app.create.
func TestCreateFromComposeNeverGrants(t *testing.T) {
	cases := map[string]string{
		"privileged":   "    privileged: true\n",
		"cap_add":      "    cap_add: [SYS_ADMIN]\n",
		"devices":      "    devices: ['/dev/sdmarker:/dev/sdmarker']\n",
		"network_mode": "    network_mode: host\n",
		"pid":          "    pid: host\n",
		"ipc":          "    ipc: host\n",
		"security_opt": "    security_opt: ['seccomp:unconfined']\n",
		"userns_mode":  "    userns_mode: host\n",
		"home volume":  "    volumes: ['~/hostmarker:/data']\n",
		"long bind":    "    volumes:\n      - type: bind\n        source: /srv/hostmarker\n        target: /data\n",
		"volumes_from": "    volumes_from: ['container:hostmarker']\n",
		"configs file": "    configs: [cfg]\nconfigs:\n  cfg:\n    file: /etc/hostmarker\n",
		"secrets file": "    secrets: [sec]\nsecrets:\n  sec:\n    file: /etc/hostmarker\n",
	}
	for name, extra := range cases {
		t.Run(name, func(t *testing.T) {
			w := newSourceWorld(t, nil)
			file := "services:\n  web:\n    image: nginx:1\n    expose: ['80']\n" + extra
			_, err := w.create(CreateInput{Source: &Source{Kind: "compose", File: file}, ServerID: w.server,
				Parts: []Part{{Name: "web", Kind: KindImage, Public: true, Port: 80, MemoryMB: 128}}})
			if err != nil {
				var inv *actions.InvalidError
				if !errors.As(err, &inv) {
					t.Fatalf("err = %v", err)
				}
				return // refused outright is as safe
			}
			got := w.one(t, `select coalesce(string_agg(settings::text || ' ' || coalesce(source::text, ''), ' '), '') from services`)
			// Host-level settings are named by the fields themselves, not
			// by a marker: "host" is no marker, so each field is read.
			for _, field := range []string{"privileged", "capAdd", "cap_add", "devices", "networkMode", "network_mode", "pid", "pidMode", "ipc", "ipcMode", "usernsMode", "userns_mode", "securityOpt", "security_opt"} {
				if n := w.one(t, `select count(*)::text from services where coalesce(settings->'`+field+`', 'null'::jsonb) not in ('null'::jsonb, 'false'::jsonb, '[]'::jsonb, '""'::jsonb)`); n != "0" {
					t.Fatalf("settings field %s was set: %s", field, got)
				}
			}
			if vars := w.one(t, `select coalesce(string_agg(name || '=' || coalesce(next::text, ''), ' '), '') from variables`); strings.Contains(vars, "host") || strings.Contains(vars, "hostmarker") {
				t.Fatalf("a host setting reached the variables: %s", vars)
			}
			for _, bad := range []string{"hostmarker", "sdmarker", "SYS_ADMIN", "privileged", "unconfined"} {
				if strings.Contains(got, bad) {
					t.Fatalf("%q reached a part: %s", bad, got)
				}
			}
		})
	}
}

func plausibleSource(files map[string]string) *Source {
	b, err := os.ReadFile("testdata/plausible/compose.yml")
	if err != nil {
		panic(err)
	}
	return &Source{Kind: "compose", File: string(b), Files: files}
}

// Plausible, pasted with its three files: a PostgreSQL and a ClickHouse
// Stackstead runs, both linked to the app (#715), no repository. The
// ClickHouse sets itself up: its settings, users and client files are its
// own, and the pasted ones are not mounted.
func TestCreateFromCompose(t *testing.T) {
	w := newSourceWorld(t, nil)
	in := CreateInput{Source: plausibleSource(plausibleMounts), ServerID: w.server, Parts: []Part{{Name: "plausible", Kind: KindImage, Public: true, Port: 8000, MemoryMB: 512}}}
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select string_agg(name || ':' || kind, ',' order by name) from services`); got != "plausible:app,plausible-db:database,plausible-events-db:database" {
		t.Fatalf("services %s", got)
	}
	if got := w.one(t, `select count(*)::text from database_links`); got != "2" {
		t.Fatalf("links %s", got)
	}
	if got := w.one(t, `select string_agg(v.next->>'asFile', ',' order by v.next->>'asFile') from variables v join services s on s.id = v.service_id where s.name = 'plausible-events-db' and v.next->>'asFile' is not null`); got != "/etc/clickhouse-client/config.d/stackstead.xml,/etc/clickhouse-server/config.d/stackstead.xml,/etc/clickhouse-server/users.d/stackstead.xml" {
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

// #1919: a renamed service keeps its old name on the network, an app part and
// a database Stackstead makes alike, so Plausible's own addresses still work.
func TestCreateFromComposeKeepsOldNamesAsAliases(t *testing.T) {
	w := newSourceWorld(t, nil)
	in := CreateInput{Source: plausibleSource(plausibleMounts), ServerID: w.server, Parts: []Part{{Name: "plausible", Kind: KindImage, Public: true, Port: 8000, MemoryMB: 512}}}
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"plausible-db": `["plausible_db"]`, "plausible-events-db": `["plausible_events_db"]`, "plausible": ""} {
		if got := w.one(t, `select coalesce(settings->'aliases', 'null'::jsonb)::text from services where name = $1`, name); want == "" && got != "null" || want != "" && got != want {
			t.Errorf("%s aliases = %s, want %s", name, got, want)
		}
	}
}

// A file mounted from beside the Compose file that was not pasted stops the
// deploy and names the file, when the part that mounts it runs as a plain
// container. A database Stackstead runs needs none of them (#715).
func TestCreateFromComposeMissingFile(t *testing.T) {
	w := newSourceWorld(t, nil)
	files := map[string]string{}
	for k, v := range plausibleMounts {
		if k != "clickhouse/logs.xml" {
			files[k] = v
		}
	}
	plain := []Part{{Name: "plausible-events-db", Kind: KindImage}}
	_, err := w.create(CreateInput{Source: plausibleSource(files), ServerID: w.server, Parts: plain})
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "logs.xml") {
		t.Fatalf("err = %v", err)
	}
	if got := w.one(t, `select count(*)::text from projects`); got != "0" {
		t.Fatalf("made %s projects", got)
	}
	if _, err := w.create(CreateInput{Source: plausibleSource(nil), ServerID: w.server}); err != nil {
		t.Fatalf("a ClickHouse Stackstead runs, no file pasted: %v", err)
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

// The proposal says whether anything can be made (#1925), from the same
// state app.create refuses on: they cannot disagree.
func TestProposalCanMakeMatchesCreate(t *testing.T) {
	good := registry.ImageConfig{Ports: []int{3001}, Volumes: []string{"/app/data"}}
	for name, c := range map[string]struct {
		cfg     registry.ImageConfig
		err     error
		canMake bool
		says    string
	}{
		"readable":   {cfg: good, canMake: true},
		"no port":    {cfg: registry.ImageConfig{}, canMake: true},
		"login":      {err: registry.ErrAuth, says: "asked for a login"},
		"not found":  {err: registry.ErrNotFound, says: "cannot be found on Docker Hub"},
		"down":       {err: errors.New("500"), says: "just now"},
		"cannotKeep": {cfg: registry.ImageConfig{Ports: []int{3001}, Volumes: []string{"/app/my data"}}, says: "cannot keep the folder `/app/my data`"},
	} {
		c := c
		reader := func(context.Context, uuid.UUID, string, string) (registry.ImageConfig, error) { return c.cfg, c.err }
		w := newSourceWorld(t, reader)
		p, err := ReadSource(context.Background(), Source{Kind: "image", Image: "louislam/uptime-kuma:1"}, func(context.Context, string) (registry.ImageConfig, error) { return c.cfg, c.err })
		if err != nil {
			t.Fatal(err)
		}
		if p.CanMake != c.canMake {
			t.Fatalf("%s: canMake = %v", name, p.CanMake)
		}
		raw, _ := json.Marshal(p)
		var got map[string]any
		if err := json.Unmarshal(raw, &got); err != nil {
			t.Fatal(err)
		}
		if v, ok := got["canMake"].(bool); !ok || v != c.canMake {
			t.Fatalf("%s: json canMake = %v", name, got["canMake"])
		}
		if c.canMake {
			if p.CantMakeWhy != "" || got["cantMakeWhy"] != nil {
				t.Fatalf("%s: a reason with canMake true: %q", name, p.CantMakeWhy)
			}
		} else if !strings.Contains(p.CantMakeWhy, c.says) {
			t.Fatalf("%s: cantMakeWhy = %q", name, p.CantMakeWhy)
		}
		in := kumaInput(w)
		in.Parts[0].Port = 3001
		_, err = w.create(in)
		var inv *actions.InvalidError
		refused := errors.As(err, &inv) && strings.Contains(strings.ToLower(err.Error()), "nothing was made")
		if refused == p.CanMake {
			t.Fatalf("%s: canMake = %v but create err = %v", name, p.CanMake, err)
		}
		if refused && err.Error() != p.CantMakeWhy {
			t.Fatalf("%s: create says %q, proposal says %q", name, err.Error(), p.CantMakeWhy)
		}
	}
	// A pasted Compose file is made whatever the registry says.
	p, err := ReadSource(context.Background(), Source{Kind: "compose", File: "services:\n  web:\n    image: nginx:1\n    expose: ['80']\n"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !p.CanMake || p.CantMakeWhy != "" {
		t.Fatalf("compose: %v %q", p.CanMake, p.CantMakeWhy)
	}
}

// The image is read for the processor of the server the app is given, and
// refused plainly when it has no build for it (#1924).
func TestCreateFromImageIsReadForTheServersPlatform(t *testing.T) {
	var platforms []string
	w := newSourceWorld(t, func(_ context.Context, _ uuid.UUID, _ string, platform string) (registry.ImageConfig, error) {
		platforms = append(platforms, platform)
		if platform == "linux/amd64" {
			return registry.ImageConfig{}, errors.New("placeholder")
		}
		return kumaConfig, nil
	})
	if _, err := w.pool.Exec(context.Background(), `update servers set arch = 'arm64' where id = $1`, w.server); err != nil {
		t.Fatal(err)
	}
	if _, err := w.create(kumaInput(w)); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(platforms, []string{"linux/arm64"}) {
		t.Fatalf("read for %v, want the arm64 server's platform", platforms)
	}
}

func TestCreateFromImageWithNoBuildForTheServerSaysSo(t *testing.T) {
	w := newSourceWorld(t, func(_ context.Context, _ uuid.UUID, image, platform string) (registry.ImageConfig, error) {
		if platform == "linux/amd64" {
			return registry.ImageConfig{}, &registry.Problem{Kind: registry.ErrPlatform, Message: "The image " + image + " is built for arm64 only; this server is amd64."}
		}
		return kumaConfig, nil
	})
	if _, err := w.pool.Exec(context.Background(), `update servers set arch = 'amd64' where id = $1`, w.server); err != nil {
		t.Fatal(err)
	}
	_, err := w.create(kumaInput(w))
	if err == nil || !strings.Contains(err.Error(), "arm64 only") || !strings.Contains(err.Error(), "this server is amd64") {
		t.Fatalf("err = %v", err)
	}
	if got := w.one(t, `select count(*)::text from projects`); got != "0" {
		t.Fatalf("made %s projects", got)
	}
}

// A data folder with a long last name still makes a volume name Docker takes
// (#1926): the name is shortened, and two such folders still differ.
func TestCreateFromImageShortensALongFolderName(t *testing.T) {
	long := strings.Repeat("a", 60)
	cfg := registry.ImageConfig{Ports: []int{3001}, Volumes: []string{"/" + long, "/srv/" + long}}
	w := newSourceWorld(t, func(context.Context, uuid.UUID, string, string) (registry.ImageConfig, error) { return cfg, nil })
	if _, err := w.create(kumaInput(w)); err != nil {
		t.Fatal(err)
	}
	got := w.one(t, `select coalesce(string_agg(v->>'name', ',' order by v->>'path'), '') from services, jsonb_array_elements(settings->'volumes') v`)
	names := strings.Split(got, ",")
	if len(names) != 2 || names[0] == names[1] {
		t.Fatalf("volumes %q", got)
	}
	for _, n := range names {
		if len(n) > 63 || n == "" {
			t.Fatalf("volume name %q is %d long", n, len(n))
		}
	}
}

// #1987: a pasted Compose file's Redis that Stackstead runs keeps the file's
// memory limit, its eviction and its saving off.
func TestCreateFromComposeKeepsRedisMemoryAndSaving(t *testing.T) {
	w := newSourceWorld(t, nil)
	file := "services:\n  web:\n    image: nginx:1\n    ports: ['8080:80']\n    depends_on: [redis]\n" +
		"  redis:\n    image: redis:8-alpine\n    command: [\"redis-server\", \"--maxmemory\", \"96mb\", \"--maxmemory-policy\", \"allkeys-lru\", \"--save\", \"\", \"--appendonly\", \"no\"]\n"
	if _, err := w.create(CreateInput{Source: &Source{Kind: "compose", File: file}, ServerID: w.server}); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := w.pool.QueryRow(context.Background(), `select settings->>'database' from services where name = 'redis'`).Scan(&raw); err != nil {
		t.Fatalf("no redis database: %v", err)
	}
	var d struct {
		Redis struct {
			MaxmemoryBytes int64  `json:"maxmemoryBytes"`
			Policy         string `json:"policy"`
			Persistence    string `json:"persistence"`
		} `json:"redis"`
	}
	if err := json.Unmarshal([]byte(raw), &d); err != nil {
		t.Fatal(err)
	}
	if d.Redis.MaxmemoryBytes != 96<<20 || d.Redis.Policy != "allkeys-lru" || d.Redis.Persistence != "none" {
		t.Fatalf("redis settings %+v; want 96 MB, allkeys-lru, none", d.Redis)
	}
}

// Countlytics (#715): a web part and a jobs part share one ClickHouse
// database the file names. Stackstead runs the ClickHouse, links both parts
// to the database named countlytics, and drops the file's CLICKHOUSE_*
// values, as the link gives each part its own sign-in.
func TestCreateFromComposeClickHouseShared(t *testing.T) {
	w := newSourceWorld(t, nil)
	file := `services:
  clickhouse:
    image: clickhouse/clickhouse-server:26.8.36.3
    environment:
      CLICKHOUSE_DB: countlytics
      CLICKHOUSE_USER: countlytics
      CLICKHOUSE_PASSWORD: ${CLICKHOUSE_PASSWORD}
    mem_limit: 2g
    volumes:
      - chdata:/var/lib/clickhouse
  jobs:
    image: ghcr.io/example/countlytics-jobs:1.0.0
    environment:
      CLICKHOUSE_URL: http://clickhouse:8123
      CLICKHOUSE_USER: countlytics
      CLICKHOUSE_PASSWORD: ${CLICKHOUSE_PASSWORD}
      CLICKHOUSE_DATABASE: countlytics
    depends_on: [clickhouse]
  web:
    image: ghcr.io/example/countlytics-web:1.0.0
    ports: ["3000:3000"]
    environment:
      CLICKHOUSE_URL: http://clickhouse:8123
      CLICKHOUSE_USER: countlytics
      CLICKHOUSE_PASSWORD: ${CLICKHOUSE_PASSWORD}
      CLICKHOUSE_DATABASE: countlytics
    depends_on: [clickhouse]
volumes:
  chdata:
`
	in := CreateInput{Source: &Source{Kind: "compose", File: file}, ServerID: w.server, Parts: []Part{{Name: "web", Kind: KindImage, Public: true, Port: 3000, MemoryMB: 512}}}
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
	if got := w.one(t, `select string_agg(name || ':' || kind, ',' order by name) from services`); got != "clickhouse:database,jobs:app,web:app" {
		t.Fatalf("services %s", got)
	}
	if got := w.one(t, `select (settings->>'memoryBytes') || ' ' || (settings->'database'->>'engine') || ' ' || tag from services where name = 'clickhouse'`); got != "2147483648 clickhouse 26.8" {
		t.Fatalf("clickhouse %s", got)
	}
	if got := w.one(t, `select string_agg(s.name || '=' || l.databases::text, ',' order by s.name) from database_links l join services s on s.id = l.service_id`); got != "jobs={countlytics},web={countlytics}" {
		t.Fatalf("links %s", got)
	}
	if got := w.one(t, `select count(*)::text from variables v join services s on s.id = v.service_id where s.name in ('web', 'jobs') and v.name like 'CLICKHOUSE%'`); got != "0" {
		t.Fatalf("the file's CLICKHOUSE_* stayed on the parts: %s", got)
	}
}
