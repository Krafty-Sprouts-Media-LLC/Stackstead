// Tests for copying an image between servers: only the layers the other
// server lacks travel, compressed, and the receiver checks the image is the
// one asked for before it tags it.
package agent_test

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
)

func sha(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// copyStore is an image store: archives it saves and loads, tags, and the
// layer chains it has.
type copyStore struct {
	mu       sync.Mutex
	archives map[string][]byte // image ID -> docker save archive
	images   map[string]bool   // image IDs it has
	chains   []string
	tags     map[string]string
	loaded   [][]string // names in each archive loaded
}

func newCopyStore() *copyStore {
	return &copyStore{archives: map[string][]byte{}, images: map[string]bool{}, tags: map[string]string{}}
}

// add makes an image of layers and returns its ID and its layers' blob names.
func (s *copyStore) add(t *testing.T, layers ...string) (string, []string) {
	t.Helper()
	var diffs, names []string
	files := map[string][]byte{}
	for _, l := range layers {
		h := sha([]byte(l))
		diffs = append(diffs, "sha256:"+h)
		names = append(names, "blobs/sha256/"+h)
		files["blobs/sha256/"+h] = []byte(l)
	}
	cfg, _ := json.Marshal(map[string]any{"rootfs": map[string]any{"type": "layers", "diff_ids": diffs}})
	files["blobs/sha256/"+sha(cfg)] = cfg
	man, _ := json.Marshal([]map[string]any{{"Config": "blobs/sha256/" + sha(cfg), "RepoTags": nil, "Layers": names}})
	files["manifest.json"] = man
	files["oci-layout"] = []byte(`{"imageLayoutVersion":"1.0.0"}`)
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	order := append(slices.Clone(names), "blobs/sha256/"+sha(cfg), "oci-layout", "manifest.json")
	for _, n := range order {
		_ = tw.WriteHeader(&tar.Header{Name: n, Mode: 0o644, Size: int64(len(files[n]))})
		_, _ = tw.Write(files[n])
	}
	_ = tw.Close()
	id := "sha256:" + sha(cfg)
	s.mu.Lock()
	s.archives[id], s.images[id] = buf.Bytes(), true
	s.mu.Unlock()
	return id, names
}

func (s *copyStore) SaveImage(_ context.Context, ref string) (io.ReadCloser, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a, ok := s.archives[ref]
	if !ok {
		return nil, errors.New("no such image: " + ref)
	}
	return io.NopCloser(bytes.NewReader(a)), nil
}

func (s *copyStore) LoadImage(_ context.Context, r io.Reader) error {
	var names []string
	var cfg []byte
	var man []struct{ Config string }
	tr := tar.NewReader(r)
	contents := map[string][]byte{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		b, _ := io.ReadAll(tr)
		names = append(names, h.Name)
		contents[h.Name] = b
	}
	_ = json.Unmarshal(contents["manifest.json"], &man)
	if len(man) == 1 {
		cfg = contents[man[0].Config]
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loaded = append(s.loaded, names)
	s.images["sha256:"+sha(cfg)] = true
	return nil
}

func (s *copyStore) ImageID(_ context.Context, ref string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.images[ref] {
		return ref, nil
	}
	if id, ok := s.tags[ref]; ok {
		return id, nil
	}
	return "", errors.New("no such image: " + ref)
}

func (s *copyStore) TagImage(_ context.Context, id, tag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tags[tag] = id
	return nil
}

func (s *copyStore) LayerChains(context.Context) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.chains), nil
}

// names lists the files in a compressed archive as it travels.
func names(t *testing.T, wire []byte) []string {
	t.Helper()
	zr, err := zstd.NewReader(bytes.NewReader(wire))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	var out []string
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatalf("the copy is not a compressed archive: %v", err)
		}
		out = append(out, h.Name)
	}
}

func TestImageCopy_OnlyMissingBlobsSent(t *testing.T) {
	ctx := context.Background()
	src, dst := newCopyStore(), newCopyStore()
	id, layers := src.add(t, strings.Repeat("base layer ", 4000), strings.Repeat("dependencies ", 4000), "the app's own files")
	// The receiver has the first two layers already (another image built on them).
	chains := agent.ChainIDs([]string{"sha256:" + sha([]byte(strings.Repeat("base layer ", 4000))), "sha256:" + sha([]byte(strings.Repeat("dependencies ", 4000)))})
	dst.chains = chains

	var all, some bytes.Buffer
	full, err := agent.ExportImage(ctx, src, id, nil, t.TempDir(), &all)
	if err != nil {
		t.Fatal(err)
	}
	sent, err := agent.ExportImage(ctx, src, id, chains, t.TempDir(), &some)
	if err != nil {
		t.Fatal(err)
	}
	got := names(t, some.Bytes())
	if slices.Contains(got, layers[0]) || slices.Contains(got, layers[1]) || !slices.Contains(got, layers[2]) || !slices.Contains(got, "manifest.json") {
		t.Fatalf("sent %v; want only the third layer with the manifest and config", got)
	}
	if sent >= full || sent != int64(some.Len()) {
		t.Fatalf("sent %d bytes, all of it is %d", sent, full)
	}
	if full >= int64(len(src.archives[id])) {
		t.Fatalf("the whole image travels uncompressed: %d bytes for a %d byte archive", full, len(src.archives[id]))
	}

	if err := agent.ImportImage(ctx, dst, id, "stackstead/ad3c1518:4f677ce0-aaaaaaa-d6bac6f96", t.TempDir(), &some); err != nil {
		t.Fatal(err)
	}
	if dst.tags["stackstead/ad3c1518:4f677ce0-aaaaaaa-d6bac6f96"] != id || len(dst.loaded) != 1 {
		t.Fatalf("tags %v, loaded %d archives", dst.tags, len(dst.loaded))
	}
}

func TestImageCopy_DigestMismatchRefused(t *testing.T) {
	ctx := context.Background()
	src, dst := newCopyStore(), newCopyStore()
	id, _ := src.add(t, "one layer")
	var wire bytes.Buffer
	if _, err := agent.ExportImage(ctx, src, id, nil, t.TempDir(), &wire); err != nil {
		t.Fatal(err)
	}
	want := "sha256:" + strings.Repeat("0", 64)
	err := agent.ImportImage(ctx, dst, want, "stackstead/a:b", t.TempDir(), &wire)
	if err == nil || err.Error() != "The copied image did not match (expected "+want+")." {
		t.Fatalf("a copy of another image: %v", err)
	}
	if len(dst.loaded) != 0 || len(dst.tags) != 0 {
		t.Fatalf("loaded %d, tagged %v", len(dst.loaded), dst.tags)
	}

	// A blob changed on the way is refused too.
	var bad bytes.Buffer
	zw, _ := zstd.NewWriter(&bad)
	tw := tar.NewWriter(zw)
	_ = tw.WriteHeader(&tar.Header{Name: "blobs/sha256/" + sha([]byte("one layer")), Mode: 0o644, Size: 9})
	_, _ = tw.Write([]byte("two layer"))
	_ = tw.Close()
	_ = zw.Close()
	if err := agent.ImportImage(ctx, dst, id, "stackstead/a:b", t.TempDir(), &bad); err == nil || !strings.Contains(err.Error(), "did not match") {
		t.Fatalf("a changed blob: %v", err)
	}
}
