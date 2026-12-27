// #2496: updates from Stackstead's public GitHub releases, with no key.
package update_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// fakeGitHub serves releases as GitHub does: files by tag, "latest" for the
// newest that is not a pre-release, and the list the API gives.
type fakeGitHub struct {
	files  map[string][]byte // "v1.0.0/manifest.json"
	latest string
	list   []map[string]any
	down   bool
}

func (g *fakeGitHub) source(t *testing.T) update.Source {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if g.down {
			http.Error(w, "later", http.StatusBadGateway)
			return
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("a key was sent to GitHub")
		}
		if r.URL.Path == "/api/repos/o/r/releases" {
			_ = json.NewEncoder(w).Encode(g.list)
			return
		}
		p := strings.TrimPrefix(r.URL.Path, "/o/r/releases/")
		if rest, ok := strings.CutPrefix(p, "latest/download/"); ok {
			http.Redirect(w, r, "/o/r/releases/download/"+g.latest+"/"+rest, http.StatusFound)
			return
		}
		b, ok := g.files[strings.TrimPrefix(p, "download/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return update.NewGitHubSourceAt(srv.Client(), srv.URL, srv.URL+"/api", "o/r")
}

// release adds a version with its signed manifest and the lists it carries.
func (g *fakeGitHub) release(t *testing.T, priv ed25519.PrivateKey, version string, lists map[string][]string) {
	t.Helper()
	if g.files == nil {
		g.files = map[string][]byte{}
	}
	put := func(name string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		g.files[version+"/"+name+".json"] = b
		g.files[version+"/"+name+".sig"] = ed25519.Sign(priv, b)
	}
	put("manifest", update.Manifest{Version: version, Channel: "final", Date: "2026-12-27", Changelog: "Fixed one thing.", Files: []update.File{}})
	for ch, versions := range lists {
		idx := update.Index{}
		for _, v := range versions {
			idx.Versions = append(idx.Versions, update.Entry{Version: v})
		}
		put("channel-"+ch, idx)
	}
	pre := strings.Contains(version, "-")
	if !pre {
		g.latest = version
	}
	g.list = append([]map[string]any{{"tag_name": version, "prerelease": pre}}, g.list...)
}

func TestUpdatesFromGitHubWithNothingSet(t *testing.T) {
	ctx := context.Background()
	w := newCheckWorld(t, "v3.3.3")
	g := &fakeGitHub{}
	g.release(t, w.priv, "v3.3.3", map[string][]string{"final": {"v3.3.3"}, "rc": {"v3.3.3"}})
	g.release(t, w.priv, "v3.3.4", map[string][]string{"final": {"v3.3.3", "v3.3.4"}, "rc": {"v3.3.3", "v3.3.4"}})
	g.release(t, w.priv, "v3.4.0-rc.1", map[string][]string{"rc": {"v3.3.3", "v3.3.4", "v3.4.0-rc.1"}})
	g.list = append(g.list, map[string]any{"tag_name": "v9.0.0", "draft": true}, map[string]any{"tag_name": "notes"})
	src := g.source(t)
	w.c.NewGitHub = func() update.Source { return src }

	st, err := w.c.Check(ctx)
	if err != nil || st.CheckError != "" || st.OwnStorage || st.Offer == nil || st.Offer.Version != "v3.3.4" || st.Offer.Changelog != "Fixed one thing." {
		t.Fatalf("releases only: %+v, %v", st, err)
	}
	if w.b.got.bucket != "" {
		t.Fatal("a storage was opened though none is set")
	}
	if err := w.exec(t, admin, "platform.set_updates", map[string]any{"channel": "rc", "auto": false, "hour": 3, "days": []int{1}}); err != nil {
		t.Fatal(err)
	}
	if st, _ = w.c.Check(ctx); st.Offer == nil || st.Offer.Version != "v3.4.0-rc.1" {
		t.Fatalf("pre-releases too: %+v", st)
	}

	// Anything our key did not sign is refused, from GitHub as from anywhere.
	g.files["v3.4.0-rc.1/manifest.json"] = []byte(`{"version":"v3.4.0-rc.1"}`)
	if st, _ = w.c.Check(ctx); st.Offer != nil || st.CheckError != "The last check could not be trusted." {
		t.Fatalf("a changed manifest: %+v", st)
	}
	g.down = true
	if st, _ = w.c.Check(ctx); st.Offer != nil || !strings.Contains(st.CheckError, "GitHub answered 502") {
		t.Fatalf("GitHub down: %+v", st)
	}
}

func TestGitHubSourceReadsOnlyReleaseFiles(t *testing.T) {
	src := (&fakeGitHub{}).source(t)
	for _, p := range []string{"releases/v1.0.0/../../x", "channels/other.json", "releases/latest/x", "https://example.com/x", ""} {
		if _, err := src.Get(context.Background(), p); err == nil || !strings.Contains(err.Error(), "not a release file") {
			t.Errorf("Get(%q) = %v", p, err)
		}
	}
}

// An installation with a storage of its own keeps it until it is told to use
// GitHub; then its address and key are gone.
func TestSwitchFromStorageToGitHub(t *testing.T) {
	ctx := context.Background()
	w := newCheckWorld(t, "v3.3.3")
	w.setSource(t)
	g := &fakeGitHub{}
	g.release(t, w.priv, "v3.3.4", map[string][]string{"final": {"v3.3.4"}})
	src := g.source(t)
	w.c.NewGitHub = func() update.Source { return src }
	w.publish(t, "final", "v3.3.5")
	if st, _ := w.c.Check(ctx); !st.OwnStorage || st.Offer == nil || st.Offer.Version != "v3.3.5" {
		t.Fatalf("with its storage: %+v", st)
	}
	member := admin
	member.InstanceAdmin = false
	if err := w.exec(t, member, "platform.use_github_releases", map[string]any{}); err == nil {
		t.Fatal("a member changed where updates come from")
	}
	if err := w.exec(t, admin, "platform.use_github_releases", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	st, _ := w.c.Check(ctx)
	if st.OwnStorage || st.Bucket != "" || st.KeyID != "" || st.Offer == nil || st.Offer.Version != "v3.3.4" {
		t.Fatalf("after the switch: %+v", st)
	}
	var sealed []byte
	if err := w.pool.QueryRow(ctx, `select release_key_sealed from instance where id = 1`).Scan(&sealed); err != nil || sealed != nil {
		t.Fatalf("the key is still kept (%d bytes, %v)", len(sealed), err)
	}
}
