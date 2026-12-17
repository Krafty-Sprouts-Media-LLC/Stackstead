package apps

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

// plausibleFile is the Compose file the drawing pastes (redesign/v7).
func plausibleFile(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/plausible/compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var plausibleMounts = map[string]string{
	"clickhouse/logs.xml":          "<clickhouse><logger/></clickhouse>",
	"clickhouse/ipv4-only.xml":     "<clickhouse><listen_host>0.0.0.0</listen_host></clickhouse>",
	"clickhouse/low-resources.xml": "<clickhouse><mark_cache_size>524288000</mark_cache_size></clickhouse>",
}

// readPasted reads a pasted Compose file the way Add an app does.
func readPasted(t *testing.T, file string, files map[string]string) (Proposal, error) {
	t.Helper()
	return ReadSource(context.Background(), Source{Kind: "compose", File: file, Files: files}, nil)
}

func mustPasted(t *testing.T, file string, files map[string]string) Proposal {
	t.Helper()
	p, err := readPasted(t, file, files)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A pasted Plausible: its app, a PostgreSQL Stackstead runs and a plain
// ClickHouse, with the three files it mounts asked for.
func TestReadPastedPlausible(t *testing.T) {
	p := mustPasted(t, plausibleFile(t), nil)
	if len(p.Parts) != 3 {
		t.Fatalf("parts = %+v", p.Parts)
	}
	web := part(t, p, "plausible")
	if web.Kind != KindImage || !web.Public || web.Port != 8000 {
		t.Fatalf("plausible = %+v", web)
	}
	db := part(t, p, "plausible-db")
	if db.Kind != KindDatabase || db.Engine != "postgres" || db.Version != "16" {
		t.Fatalf("plausible-db = %+v", db)
	}
	ch := part(t, p, "plausible-events-db")
	if ch.Kind != KindImage || ch.Public || ch.Planned == nil || len(ch.Planned.Settings.Volumes) != 2 {
		t.Fatalf("plausible-events-db = %+v", ch)
	}
	want := []compose.NeedFile{
		{Service: "plausible-events-db", Path: "clickhouse/ipv4-only.xml", Target: "/etc/clickhouse-server/config.d/ipv4-only.xml"},
		{Service: "plausible-events-db", Path: "clickhouse/logs.xml", Target: "/etc/clickhouse-server/config.d/logs.xml"},
		{Service: "plausible-events-db", Path: "clickhouse/low-resources.xml", Target: "/etc/clickhouse-server/config.d/low-resources.xml"},
	}
	got := slices.Clone(p.NeedFiles)
	slices.SortFunc(got, func(a, b compose.NeedFile) int { return strings.Compare(a.Path, b.Path) })
	if !slices.Equal(got, want) {
		t.Fatalf("need files = %+v", p.NeedFiles)
	}
	notes := ""
	for _, n := range p.Notes {
		notes += n.Text + "\n"
	}
	if !strings.Contains(notes, "plausible: its env_file is not read") {
		t.Fatalf("notes = %q", notes)
	}
	// Compose allows plausible_db; a service here does not: said, and followed.
	if !strings.Contains(notes, "plausible_db is called plausible-db here") || !slices.Equal(web.DependsOn, []string{"plausible-db", "plausible-events-db"}) {
		t.Fatalf("renamed: notes = %q, depends on %v", notes, web.DependsOn)
	}
	if p.Source == nil || p.Source.Kind != "compose" {
		t.Fatalf("source = %+v", p.Source)
	}
	if p.Name != "Plausible" {
		t.Fatalf("name = %q", p.Name)
	}
	// The slices the page reads are lists, never null.
	b, _ := json.Marshal(p)
	for _, k := range []string{`"found":null`, `"parts":null`, `"variables":null`, `"warnings":null`, `"todo":null`, `"shared":null`, `"notes":null`} {
		if strings.Contains(string(b), k) {
			t.Fatalf("%s in %s", k, b)
		}
	}
}

// Each mounted file pasted: nothing is asked for, and each is a variable
// mounted as a file on the part that reads it.
func TestReadPastedWithFilesNeedsNone(t *testing.T) {
	p := mustPasted(t, plausibleFile(t), plausibleMounts)
	if len(p.NeedFiles) != 0 {
		t.Fatalf("need files = %+v", p.NeedFiles)
	}
	ch := part(t, p, "plausible-events-db")
	asFile := map[string]string{}
	for _, v := range ch.Planned.Vars {
		if v.AsFile != "" {
			asFile[v.AsFile] = v.Value
		}
	}
	if len(asFile) != 3 || asFile["/etc/clickhouse-server/config.d/logs.xml"] != plausibleMounts["clickhouse/logs.xml"] {
		t.Fatalf("files mounted = %v", asFile)
	}
}

// A file that builds from source has no repository here: it is left out
// with the sentence, and the rest is read.
func TestReadPastedBuildIsLeftOut(t *testing.T) {
	p := mustPasted(t, "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  db:\n    image: postgres:17\n", nil)
	web := part(t, p, "web")
	want := "web builds from source, which needs its repository: use GitHub for it."
	if web.Kind != KindLeftOut || web.What != want {
		t.Fatalf("web = %+v", web)
	}
	if web.Planned != nil || web.KeepAs != "" {
		t.Fatalf("a part built from source cannot be kept: %+v", web)
	}
	if db := part(t, p, "db"); db.Kind != KindDatabase {
		t.Fatalf("db = %+v", db)
	}
	_, err := readPasted(t, "services:\n  web:\n    build: .\n", nil)
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v", err)
	}
}

// The Docker socket and folders of the server's disk are never mounted,
// said in the import's words; a pasted file cannot name them either.
func TestReadPastedRefusesSocketAndFolders(t *testing.T) {
	file := "services:\n  web:\n    image: nginx:1\n    ports: ['8080:80']\n    volumes:\n      - /var/run/docker.sock:/var/run/docker.sock\n      - /srv/data:/data\n      - ./data:/more\n"
	p := mustPasted(t, file, nil)
	x := part(t, p, "web")
	if len(x.Planned.Settings.Volumes) != 0 {
		t.Fatalf("mounted: %+v", x.Planned.Settings.Volumes)
	}
	for _, v := range x.Planned.Vars {
		if v.AsFile != "" {
			t.Fatalf("a file was made of %+v", v)
		}
	}
	if len(p.NeedFiles) != 0 {
		t.Fatalf("asked for %+v", p.NeedFiles)
	}
	said := ""
	for _, n := range p.Notes {
		said += n.Text + "\n"
	}
	if strings.Count(said, "from the server's disk") != 3 {
		t.Fatalf("notes = %q", said)
	}
	// Pasted under the socket's own path, or climbing out, a file is refused.
	for _, name := range []string{"/var/run/docker.sock", "../../../var/run/docker.sock", "a/../../b"} {
		if _, err := readPasted(t, file, map[string]string{name: "x"}); err == nil {
			t.Fatalf("a file pasted as %q was taken", name)
		}
	}
}

// Review Focus 2: not YAML, empty, no services.
func TestReadPastedBadFile(t *testing.T) {
	for name, file := range map[string]string{"empty": "", "spaces": "  \n", "not yaml": "not: [yaml", "no services": "version: '3'\n", "empty services": "services: {}\n"} {
		_, err := readPasted(t, file, nil)
		var inv *actions.InvalidError
		if !errors.As(err, &inv) || strings.TrimSpace(err.Error()) == "" {
			t.Fatalf("%s: err = %v", name, err)
		}
	}
	_, err := readPasted(t, "", nil)
	if !strings.Contains(err.Error(), "Paste the Compose file") {
		t.Fatalf("empty: %v", err)
	}
}

// Review Focus 3: nothing the file names is read from the control server's
// disk: extends and include are refused; an env_file is dropped and said.
func TestReadPastedNoOutsideFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/secret.env", []byte("LEAKED_NAME=leaked-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, file := range map[string]string{
		"extends": "services:\n  web:\n    extends:\n      file: ../x.yml\n      service: web\n    image: nginx\n",
		"include": "include:\n  - " + dir + "/other.yml\nservices:\n  web:\n    image: nginx\n",
	} {
		if _, err := readPasted(t, file, nil); err == nil {
			t.Fatalf("%s was read", name)
		}
	}
	for _, path := range []string{dir + "/secret.env", "/etc/passwd", "../../etc/passwd"} {
		p := mustPasted(t, "services:\n  web:\n    image: nginx:1\n    env_file: "+path+"\n", nil)
		b, _ := json.Marshal(p)
		if strings.Contains(string(b), "LEAKED_NAME") || strings.Contains(string(b), "root:") {
			t.Fatalf("read %s: %s", path, b)
		}
		var said string
		for _, n := range p.Notes {
			said += n.Text
		}
		if !strings.Contains(said, "env_file is not read") {
			t.Fatalf("notes = %q", said)
		}
	}
}

// Names that collide once they are usable are refused, never merged.
func TestReadPastedNamesThatCollide(t *testing.T) {
	_, err := readPasted(t, "services:\n  a_b:\n    image: nginx\n  a-b:\n    image: nginx\n", nil)
	var inv *actions.InvalidError
	if !errors.As(err, &inv) || !strings.Contains(err.Error(), "would both be called a-b") {
		t.Fatalf("err = %v", err)
	}
	// The two names come in the same order every time (map order is random).
	for i := 0; i < 40; i++ {
		_, err := readPasted(t, "services:\n  a_b:\n    image: nginx\n  a-b:\n    image: nginx\n", nil)
		if err == nil || !strings.Contains(err.Error(), "The services a-b and a_b would both") {
			t.Fatalf("err = %v", err)
		}
	}
	// A file whose names are usable is read as it is written.
	p := mustPasted(t, "services:\n  web:\n    image: nginx\n    links: [db:database]\n  db:\n    image: nginx\n", nil)
	if len(p.Parts) != 2 {
		t.Fatalf("parts = %+v", p.Parts)
	}
}

// Names echoed in a collision message are cut, as a pasted file's names are.
func TestReadPastedCollisionMessageIsBounded(t *testing.T) {
	long := strings.Repeat("a", 300)
	_, err := readPasted(t, "services:\n  "+long+"_b:\n    image: nginx\n  "+long+"-b:\n    image: nginx\n", nil)
	if err == nil || !strings.Contains(err.Error(), "would both be called") || len(err.Error()) > 400 {
		t.Fatalf("err = %v", err)
	}
	_, err = readPasted(t, "services:\n  web:\n    image: nginx\n", map[string]string{"a.xml": strings.Repeat("x", maxSourceFile+1)})
	if err == nil || len(err.Error()) > 200 {
		t.Fatalf("err = %v", err)
	}
}

// niceName works on letters, not bytes: a name that starts with a letter
// that takes two bytes stays valid UTF-8.
func TestNiceNameKeepsUTF8(t *testing.T) {
	for in, want := range map[string]string{"élan": "Élan", "uptime-kuma": "Uptime Kuma", "über_app": "Über App"} {
		got := niceName(in)
		if got != want || !utf8.ValidString(got) {
			t.Errorf("niceName(%q) = %q, want %q", in, got, want)
		}
	}
	p := mustPasted(t, "name: élan\nservices:\n  web:\n    image: nginx\n", nil)
	if p.Name != "Élan" || !utf8.ValidString(p.Name) {
		t.Fatalf("name %q", p.Name)
	}
}

// A pasted file name the filesystem could not hold is refused with a plain
// message, never a server error, and the message is bounded.
func TestReadPastedLongFileName(t *testing.T) {
	file := "services:\n  web:\n    image: nginx:1\n"
	long := strings.Repeat("a", 300)
	for _, name := range []string{long, "dir/" + long + "/x.xml", strings.Repeat("d/", 600) + "x.xml"} {
		_, err := readPasted(t, file, map[string]string{name: "x"})
		var inv *actions.InvalidError
		if !errors.As(err, &inv) {
			t.Fatalf("%d bytes: err = %v", len(name), err)
		}
		if len(err.Error()) > 400 {
			t.Fatalf("message is %d bytes", len(err.Error()))
		}
	}
	// The same bound on a name that is refused for another reason.
	_, err := readPasted(t, file, map[string]string{"../" + long: "x"})
	if err == nil || len(err.Error()) > 400 {
		t.Fatalf("err = %v", err)
	}
	if _, err := readPasted(t, file, map[string]string{strings.Repeat("a", 255): "x"}); err != nil {
		t.Fatalf("a 255 byte name: %v", err)
	}
}

// A renamed service keeps answering to its old name inside the stack, so an
// address that still says it works (#1919), and the note says so.
func TestRenamedServiceKeepsItsOldNameOnTheNetwork(t *testing.T) {
	p := mustPasted(t, "services:\n  web:\n    image: nginx\n    depends_on: [a_b]\n  a_b:\n    image: nginx\n", nil)
	said := ""
	for _, n := range p.Notes {
		said += n.Text + "\n"
	}
	if !strings.Contains(said, "a_b is called a-b here") || !strings.Contains(said, "still answers to a_b inside the app") {
		t.Fatalf("notes = %q", said)
	}
	if len(p.Todo) != 0 {
		t.Fatalf("todo = %q, want none: the old name still works", p.Todo)
	}
	for _, x := range p.Parts {
		if x.Planned == nil {
			continue
		}
		want := []string(nil)
		if x.Name == "a-b" {
			want = []string{"a_b"}
		}
		if !slices.Equal(x.Planned.Settings.Aliases, want) {
			t.Fatalf("%s aliases = %v, want %v", x.Name, x.Planned.Settings.Aliases, want)
		}
	}
}

// An old name that cannot be a network name is still said: the address must change.
func TestRenameNoteSaysOldAddressMustChange(t *testing.T) {
	p := mustPasted(t, "services:\n  web:\n    image: nginx\n    depends_on: [a.b]\n  a.b:\n    image: nginx\n", nil)
	said := ""
	for _, n := range p.Notes {
		said += n.Text + "\n"
	}
	if !strings.Contains(said, "including a default built into the image, must use a-b: set the variable that holds the address") {
		t.Fatalf("notes = %q", said)
	}
	if len(p.Todo) != 1 || !strings.Contains(p.Todo[0], "reaches a-b by its old name, a.b") {
		t.Fatalf("todo = %q", p.Todo)
	}
}

// A rename that only changes capitals adds no alias and does not say the old
// name still answers: the network does not tell the two apart anyway.
func TestRenameOfCapitalsOnlyAddsNoAlias(t *testing.T) {
	p := mustPasted(t, "services:\n  web:\n    image: nginx\n    depends_on: [Cache]\n  Cache:\n    image: nginx\n", nil)
	for _, n := range p.Notes {
		if strings.Contains(n.Text, "still answers") {
			t.Fatalf("note %q", n.Text)
		}
	}
	for _, x := range p.Parts {
		if x.Planned != nil && len(x.Planned.Settings.Aliases) != 0 {
			t.Fatalf("%s aliases = %v", x.Name, x.Planned.Settings.Aliases)
		}
	}
}
