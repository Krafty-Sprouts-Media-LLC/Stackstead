// Copying an image to another server (design 8, promote and rollback): the
// sending helper saves the image as Docker does, leaves out the layers the
// receiver already has, and streams the rest compressed through the control
// server; the receiving helper checks every blob and the image's ID before
// it loads and tags it. No registry is involved and nothing is exposed.
package agent

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path"
	"strings"
	"sync"

	"github.com/klauspost/compress/zstd"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ImageStore is what copying an image needs from Docker.
type ImageStore interface {
	// SaveImage writes an image as a docker save archive.
	SaveImage(ctx context.Context, ref string) (io.ReadCloser, error)
	LoadImage(ctx context.Context, archive io.Reader) error
	ImageID(ctx context.Context, ref string) (string, error)
	// TagImage names the image id as tag.
	TagImage(ctx context.Context, id, tag string) error
	// LayerChains lists the chain IDs of every layer of every image there.
	LayerChains(ctx context.Context) ([]string, error)
}

// copyError is a sentence for people about a copy that failed.
type copyError string

func (e copyError) Error() string { return string(e) }

func mismatch(digest string) error {
	return copyError("The copied image did not match (expected " + digest + ").")
}

// ChainIDs gives the chain ID of each layer from the layers' diff IDs: what
// Docker looks a layer up by, the layer together with every layer under it.
func ChainIDs(diffIDs []string) []string {
	out := make([]string, 0, len(diffIDs))
	for i, d := range diffIDs {
		if i == 0 {
			out = append(out, d)
			continue
		}
		h := sha256.Sum256([]byte(out[i-1] + " " + d))
		out = append(out, "sha256:"+hex.EncodeToString(h[:]))
	}
	return out
}

// archiveManifest is one image of a docker save archive's manifest.json.
type archiveManifest struct {
	Config string
	Layers []string
}

// ExportImage writes the image digest to w as a zstd-compressed docker save
// archive, without the layers whose chain IDs are in have, and returns the
// bytes written. dir holds the saved archive while it is read.
func ExportImage(ctx context.Context, d ImageStore, digest string, have []string, dir string, w io.Writer) (int64, error) {
	rc, err := d.SaveImage(ctx, digest)
	if err != nil {
		return 0, err
	}
	f, err := os.CreateTemp(dir, "export-*.tar")
	if err != nil {
		_ = rc.Close()
		return 0, err
	}
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()
	_, err = io.Copy(f, rc)
	_ = rc.Close()
	if err != nil {
		return 0, err
	}

	// The manifest comes last in Docker's archives, so it is read first.
	var man []archiveManifest
	if err := readEntry(f, "manifest.json", func(r io.Reader) error { return json.NewDecoder(r).Decode(&man) }); err != nil {
		return 0, err
	}
	if len(man) != 1 {
		return 0, errors.New("the saved archive does not hold exactly one image")
	}
	var cfg struct {
		RootFS struct {
			DiffIDs []string `json:"diff_ids"`
		} `json:"rootfs"`
	}
	if err := readEntry(f, man[0].Config, func(r io.Reader) error { return json.NewDecoder(r).Decode(&cfg) }); err != nil {
		return 0, err
	}
	has := map[string]bool{}
	for _, c := range have {
		has[c] = true
	}
	skip := map[string]bool{}
	for i, c := range ChainIDs(cfg.RootFS.DiffIDs) {
		if has[c] && i < len(man[0].Layers) {
			skip[path.Clean(man[0].Layers[i])] = true
		}
	}

	cw := &countWriter{w: w}
	zw, err := zstd.NewWriter(cw)
	if err != nil {
		return 0, err
	}
	tw := tar.NewWriter(zw)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return 0, err
	}
	tr := tar.NewReader(f)
	for {
		if err := ctx.Err(); err != nil {
			return cw.n, err
		}
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return cw.n, err
		}
		if skip[path.Clean(h.Name)] {
			continue
		}
		if err := tw.WriteHeader(h); err != nil {
			return cw.n, err
		}
		if _, err := io.Copy(tw, tr); err != nil {
			return cw.n, err
		}
	}
	if err := tw.Close(); err != nil {
		return cw.n, err
	}
	if err := zw.Close(); err != nil {
		return cw.n, err
	}
	return cw.n, nil
}

// ImportImage reads a copy written by ExportImage, checks that every blob is
// what its name says and that the archive is the image digest, then loads it
// into Docker and names it tag. Nothing is loaded when a check fails.
func ImportImage(ctx context.Context, d ImageStore, digest, tag, dir string, r io.Reader) error {
	zr, err := zstd.NewReader(r)
	if err != nil {
		return err
	}
	defer zr.Close()
	f, err := os.CreateTemp(dir, "import-*.tar")
	if err != nil {
		return err
	}
	defer func() { _ = f.Close(); _ = os.Remove(f.Name()) }()
	if _, err := io.Copy(f, zr); err != nil {
		return copyError("The image did not arrive whole: " + err.Error())
	}

	// Every blob is checked against its name, the archive must hold exactly
	// the image asked for, and Docker gets a copy of it rebuilt from the
	// checked blobs alone: no names a sending server could slip in (tags,
	// a repositories file, other images) ever reach it.
	a, err := checkArchive(f)
	if err != nil {
		return err
	}
	clean, err := a.rebuild(f, digest, dir)
	if err != nil {
		return err
	}
	defer func() { _ = clean.Close(); _ = os.Remove(clean.Name()) }()
	if err := d.LoadImage(ctx, clean); err != nil {
		return copyError("Docker could not load the copied image: " + err.Error())
	}
	if got, err := d.ImageID(ctx, digest); err != nil || got != digest {
		return mismatch(digest)
	}
	return d.TagImage(ctx, digest, tag)
}

// descriptor is one manifest of an OCI index.
type descriptor struct {
	MediaType string `json:"mediaType"`
	Digest    string `json:"digest"`
	Size      int64  `json:"size"`
}

// checkedArchive is what a copy holds, every blob checked against its name.
type checkedArchive struct {
	blobs map[string]bool // hex digests of the blobs it holds
	man   []archiveManifest
	index []descriptor
}

// checkArchive hashes every blob of an archive and reads its manifest and index.
func checkArchive(f *os.File) (checkedArchive, error) {
	a := checkedArchive{blobs: map[string]bool{}}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return a, err
	}
	var index struct {
		Manifests []descriptor `json:"manifests"`
	}
	tr := tar.NewReader(f)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return a, copyError("The image did not arrive whole: " + err.Error())
		}
		name := path.Clean(h.Name)
		switch {
		case strings.HasPrefix(name, "blobs/sha256/"):
			hs := sha256.New()
			if _, err := io.Copy(hs, tr); err != nil {
				return a, err
			}
			want := strings.TrimPrefix(name, "blobs/sha256/")
			if hex.EncodeToString(hs.Sum(nil)) != want {
				return a, copyError("The copied image did not match: " + name + " changed on the way.")
			}
			a.blobs[want] = true
		case name == "manifest.json":
			if err := json.NewDecoder(tr).Decode(&a.man); err != nil {
				return a, err
			}
		case name == "index.json":
			if err := json.NewDecoder(tr).Decode(&index); err != nil {
				return a, err
			}
		}
	}
	a.index = index.Manifests
	return a, nil
}

// blobHex is the digest a blob path names, or "".
func blobHex(p string) string {
	if h, ok := strings.CutPrefix(path.Clean(p), "blobs/sha256/"); ok && len(h) == 64 {
		return h
	}
	return ""
}

// rebuild writes the archive Docker loads: the checked blobs, a manifest
// of the one image without names, and, when the image is known by its
// manifest (Docker's containerd store), an index of that manifest alone.
func (a checkedArchive) rebuild(f *os.File, digest, dir string) (*os.File, error) {
	if len(a.man) != 1 {
		return nil, copyError("The copy held more than one image, so it was refused.")
	}
	m := a.man[0]
	cfg := blobHex(m.Config)
	if cfg == "" || !a.blobs[cfg] {
		return nil, mismatch(digest)
	}
	for _, l := range m.Layers {
		if blobHex(l) == "" {
			return nil, copyError("The copy named a layer outside its blobs, so it was refused.")
		}
	}
	var index []descriptor
	switch {
	case digest == "sha256:"+cfg:
	case len(a.index) == 1 && a.index[0].Digest == digest && a.blobs[strings.TrimPrefix(digest, "sha256:")]:
		index = []descriptor{{MediaType: a.index[0].MediaType, Digest: a.index[0].Digest, Size: a.index[0].Size}}
	default:
		return nil, mismatch(digest)
	}

	out, err := os.CreateTemp(dir, "load-*.tar")
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*os.File, error) {
		_ = out.Close()
		_ = os.Remove(out.Name())
		return nil, err
	}
	tw := tar.NewWriter(out)
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return fail(err)
	}
	tr := tar.NewReader(f)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fail(err)
		}
		if hx := blobHex(h.Name); hx == "" || !a.blobs[hx] || h.Typeflag != tar.TypeReg {
			continue
		}
		if err := tw.WriteHeader(&tar.Header{Name: "blobs/sha256/" + blobHex(h.Name), Mode: 0o644, Size: h.Size, Typeflag: tar.TypeReg}); err != nil {
			return fail(err)
		}
		if _, err := io.Copy(tw, tr); err != nil {
			return fail(err)
		}
	}
	type named struct {
		Config   string
		RepoTags []string
		Layers   []string
	}
	files := []struct {
		name string
		v    any
	}{{"manifest.json", []named{{Config: "blobs/sha256/" + cfg, Layers: m.Layers}}}}
	if index != nil {
		files = append(files,
			struct {
				name string
				v    any
			}{"index.json", map[string]any{"schemaVersion": 2, "mediaType": "application/vnd.oci.image.index.v1+json", "manifests": index}},
			struct {
				name string
				v    any
			}{"oci-layout", map[string]string{"imageLayoutVersion": "1.0.0"}})
	}
	for _, file := range files {
		b, err := json.Marshal(file.v)
		if err != nil {
			return fail(err)
		}
		if err := tw.WriteHeader(&tar.Header{Name: file.name, Mode: 0o644, Size: int64(len(b)), Typeflag: tar.TypeReg}); err != nil {
			return fail(err)
		}
		if _, err := tw.Write(b); err != nil {
			return fail(err)
		}
	}
	if err := tw.Close(); err != nil {
		return fail(err)
	}
	if _, err := out.Seek(0, io.SeekStart); err != nil {
		return fail(err)
	}
	return out, nil
}

// readEntry calls fn with the archive entry named name.
func readEntry(f *os.File, name string, fn func(io.Reader) error) error {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	tr := tar.NewReader(f)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("the saved archive has no " + name)
		}
		if err != nil {
			return err
		}
		if path.Clean(h.Name) == path.Clean(name) {
			return fn(tr)
		}
	}
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// Streams carries image copies arriving as binary frames on the helper's
// connection, one pipe per stream id. An empty frame ends a stream.
type Streams struct {
	mu   sync.Mutex
	open map[uint32]*stream
}

type stream struct {
	r *io.PipeReader
	w *io.PipeWriter
}

// NewStreams returns no open streams.
func NewStreams() *Streams { return &Streams{open: map[uint32]*stream{}} }

// Prepare opens a stream before its first frame can arrive.
func (s *Streams) Prepare(id uint32) {
	r, w := io.Pipe()
	s.mu.Lock()
	s.open[id] = &stream{r: r, w: w}
	s.mu.Unlock()
}

// Take hands a prepared stream to its reader, or nil.
func (s *Streams) Take(id uint32) io.ReadCloser {
	s.mu.Lock()
	defer s.mu.Unlock()
	if st := s.open[id]; st != nil {
		return st.r
	}
	return nil
}

// Frame delivers bytes from the control server; it waits while the
// reader catches up.
func (s *Streams) Frame(id uint32, p []byte) {
	s.mu.Lock()
	st := s.open[id]
	if st != nil && len(p) == 0 {
		delete(s.open, id)
	}
	s.mu.Unlock()
	if st == nil {
		return
	}
	if len(p) == 0 {
		_ = st.w.Close()
		return
	}
	if _, err := st.w.Write(p); err != nil {
		s.mu.Lock()
		delete(s.open, id)
		s.mu.Unlock()
	}
}

// Close ends a stream early, for example when its job failed.
func (s *Streams) Close(id uint32) {
	s.mu.Lock()
	st := s.open[id]
	delete(s.open, id)
	s.mu.Unlock()
	if st != nil {
		_ = st.r.Close()
	}
}

// frameWriter sends what is written as binary frames on one stream, in
// pieces; Close sends the empty frame that ends it.
type frameWriter struct {
	id   uint32
	send func(id uint32, p []byte) error
}

const frameSize = 64 << 10

func (f *frameWriter) Write(p []byte) (int, error) {
	n := 0
	for len(p) > 0 {
		k := min(len(p), frameSize)
		if err := f.send(f.id, append([]byte(nil), p[:k]...)); err != nil {
			return n, err
		}
		n += k
		p = p[k:]
	}
	return n, nil
}

func (f *frameWriter) Close() error { return f.send(f.id, nil) }

// copyImages answers the image copy jobs.
func (r *Reconciler) exportImage(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	if r.Builder == nil || r.SendFrame == nil || j.Copy == nil {
		return proto.JobResult{ID: j.ID, Step: string(j.Kind), Message: "This server is not set up for builds, so it holds no images to copy."}
	}
	w := &frameWriter{id: j.Stream, send: r.SendFrame}
	n, err := ExportImage(ctx, r.Builder.Driver, j.Copy.Digest, j.Copy.Have, r.Builder.WorkDir, w)
	_ = w.Close()
	if err != nil {
		return proto.JobResult{ID: j.ID, Step: string(j.Kind), Message: "The image could not be read on this server: " + err.Error()}
	}
	res.Sent = n
	return res
}

func (r *Reconciler) importImage(ctx context.Context, j proto.Job) proto.JobResult {
	fail := func(msg string) proto.JobResult {
		if r.Streams != nil {
			r.Streams.Close(j.Stream)
		}
		return proto.JobResult{ID: j.ID, Step: string(j.Kind), Message: msg}
	}
	if r.Builder == nil || r.Streams == nil || j.Copy == nil {
		return fail("This server is not set up for builds, so it cannot take a copied image.")
	}
	rd := r.Streams.Take(j.Stream)
	if rd == nil {
		return fail("The copy did not start on this server.")
	}
	defer func() { _ = rd.Close() }()
	if err := ImportImage(ctx, r.Builder.Driver, j.Copy.Digest, j.Copy.Tag, r.Builder.WorkDir, rd); err != nil {
		var ce copyError
		if errors.As(err, &ce) {
			return fail(err.Error())
		}
		return fail("The copied image could not be loaded: " + err.Error())
	}
	r.MadeImage(j.Copy.Tag)
	return proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true, Digest: j.Copy.Digest}
}
