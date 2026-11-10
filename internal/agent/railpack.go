// Building without a Dockerfile (design 6): Railpack works out how to build
// an app from its files and writes a build plan, which the builder container
// builds with Railpack's own BuildKit frontend, inside the same limits as
// any build. Railpack is pinned to one release, fetched once from GitHub
// and checked against the checksum that release publishes; nothing is
// installed by a script.
package agent

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// RailpackTools is where the helper keeps Railpack: its own folder, which
// only root can write to.
const RailpackTools = "/var/lib/stackstead/tools"

// RailpackVersion is the Railpack release builds use (renovate.json keeps it
// current, a week after each release).
const RailpackVersion = "0.43.0"

// RailpackFrontend is the BuildKit frontend that builds a Railpack plan, at
// the same version.
const RailpackFrontend = "ghcr.io/railwayapp/railpack-frontend:v" + RailpackVersion

// railpackSums are the SHA-256 checksums of the release's Linux archives, as
// published in its checksums.txt.
var railpackSums = map[string]string{
	"amd64": "248a8f60f36854aabed6124113631078a802de3461660855fc4de9c26065c1fb",
	"arm64": "732ece14eb4f4676a43ebba19431f954edf7b130acb76159ef0f2ff86ac42ac9",
}

// railpackArch is the release's name for a processor.
var railpackArch = map[string]string{"amd64": "x86_64", "arm64": "arm64"}

// Railpack fetches Railpack and makes build plans with it.
type Railpack struct {
	// Dir keeps the fetched release.
	Dir string
	// Run runs the binary with args and gives what it wrote; nil runs it.
	Run func(ctx context.Context, bin string, args []string) (string, error)
	// Fetch downloads a release archive; nil uses HTTPS.
	Fetch func(ctx context.Context, url string) (io.ReadCloser, error)
	// Sums are the published checksums by processor; nil uses the pinned ones.
	Sums map[string]string

	mu sync.Mutex
}

// railpackError is a sentence for people.
type railpackError string

func (e railpackError) Error() string { return string(e) }

// SHA256Hex is the hex SHA-256 of b.
func SHA256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Ensure gives the path of the pinned Railpack for arch (amd64 or arm64),
// fetching it the first time. A download whose checksum is not the
// published one is refused and not kept.
func (r *Railpack) Ensure(ctx context.Context, arch string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	name, ok := railpackArch[arch]
	if !ok {
		return "", railpackError("Railpack does not run on " + arch + " servers. Add a Dockerfile to build this app.")
	}
	dir := filepath.Join(r.Dir, "railpack-v"+RailpackVersion+"-"+arch)
	bin := filepath.Join(dir, "railpack")
	if err := safeToolDir(r.Dir); err != nil {
		return "", err
	}
	// A program already there is used only when it is the one fetched and
	// checked here: its own checksum, recorded beside it, still matches.
	if sum, err := os.ReadFile(bin + ".sha256"); err == nil {
		if st, err := os.Lstat(bin); err == nil && st.Mode().IsRegular() {
			if got, err := fileSHA256(bin); err == nil && got == strings.TrimSpace(string(sum)) {
				return bin, nil
			}
		}
	}
	_ = os.RemoveAll(dir) // anything else there is not ours: fetch it again
	sums := r.Sums
	if sums == nil {
		sums = railpackSums
	}
	url := fmt.Sprintf("https://github.com/railwayapp/railpack/releases/download/v%s/railpack-v%s-%s-unknown-linux-musl.tar.gz", RailpackVersion, RailpackVersion, name)
	fetch := r.Fetch
	if fetch == nil {
		fetch = httpFetch
	}
	rc, err := fetch(ctx, url)
	if err != nil {
		return "", railpackError("Railpack could not be downloaded from GitHub: " + err.Error())
	}
	defer func() { _ = rc.Close() }()
	raw, err := io.ReadAll(io.LimitReader(rc, 200<<20))
	if err != nil {
		return "", railpackError("Railpack could not be downloaded from GitHub: " + err.Error())
	}
	if SHA256Hex(raw) != sums[arch] {
		return "", railpackError("The Railpack download did not match its published checksum, so it was not used.")
	}
	zr, err := gzip.NewReader(strings.NewReader(string(raw)))
	if err != nil {
		return "", err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return "", railpackError("The Railpack release holds no railpack program.")
		}
		if err != nil {
			return "", err
		}
		if filepath.Base(h.Name) != "railpack" || h.Typeflag != tar.TypeReg {
			continue
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		tmp, err := os.CreateTemp(dir, "railpack-*")
		if err != nil {
			return "", err
		}
		if _, err := io.Copy(tmp, io.LimitReader(tr, 200<<20)); err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
			return "", err
		}
		_ = tmp.Close()
		if err := os.Chmod(tmp.Name(), 0o755); err != nil {
			return "", err
		}
		sum, err := fileSHA256(tmp.Name())
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(bin+".sha256", []byte(sum+"\n"), 0o600); err != nil {
			return "", err
		}
		if err := os.Rename(tmp.Name(), bin); err != nil {
			return "", err
		}
		return bin, nil
	}
}

func httpFetch(ctx context.Context, url string) (io.ReadCloser, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		cancel()
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		cancel()
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		_ = res.Body.Close()
		cancel()
		return nil, fmt.Errorf("GitHub answered %s", res.Status)
	}
	return struct {
		io.Reader
		io.Closer
	}{res.Body, closeAll{res.Body, cancel}}, nil
}

type closeAll struct {
	c      io.Closer
	cancel context.CancelFunc
}

func (c closeAll) Close() error { defer c.cancel(); return c.c.Close() }

// nothingFound is what Railpack says when it knows no way to build an app.
var nothingFound = regexp.MustCompile(`(?i)no provider|could not determine|unable to (detect|generate)|no supported`)

// Prepare has Railpack write the build plan for the app in dir (shown to
// people as folder) and gives the plan's path. The plan goes to a fresh
// folder made in outBase, outside the checkout, so nothing in the
// repository can choose where it is written. A checkout (root) holding a
// link that leads outside it is refused before Railpack reads anything.
// args are build arguments, which the app's build may read as variables.
func (r *Railpack) Prepare(ctx context.Context, bin, dir, folder string, args map[string]string, outBase, root string) (string, error) {
	if err := linksStayInside(root); err != nil {
		return "", err
	}
	out, err := os.MkdirTemp(outBase, "railpack-")
	if err != nil {
		return "", err
	}
	plan := filepath.Join(out, "railpack-plan.json")
	cmd := []string{"prepare", dir, "--plan-out", plan, "--info-out", filepath.Join(out, "railpack-info.json")}
	for k, v := range args {
		cmd = append(cmd, "--env", k+"="+v)
	}
	run := r.Run
	if run == nil {
		run = runCommand
	}
	said, err := run(ctx, bin, cmd)
	switch {
	case err != nil && nothingFound.MatchString(said):
		return "", railpackError("Railpack found no supported language in " + folder + ". Add a Dockerfile, or point the build folder at the app.")
	case err != nil:
		return "", railpackError("Railpack could not work out how to build " + folder + ": " + lastLines(said, 5))
	}
	return plan, nil
}

// linksStayInside refuses a checkout holding a link whose target is outside
// it: Railpack runs on the server and must never read the server's files.
func linksStayInside(root string) error {
	if root == "" {
		return nil
	}
	top, err := filepath.EvalSymlinks(root)
	if err != nil {
		return err
	}
	return filepath.WalkDir(top, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.Type()&os.ModeSymlink == 0 {
			return err
		}
		real, err := filepath.EvalSymlinks(p)
		if err != nil {
			return nil // a broken link reads nothing
		}
		if real != top && !strings.HasPrefix(real, top+string(filepath.Separator)) {
			rel, _ := filepath.Rel(top, p)
			return railpackError("The file " + filepath.ToSlash(rel) + " links to a place outside the repository, so Railpack does not read this commit. Remove the link, or add a Dockerfile.")
		}
		return nil
	})
}

// safeToolDir refuses a tools folder that is a link or that others could
// write to: the helper runs what it finds there.
func safeToolDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !st.IsDir() || (runtime.GOOS != "windows" && st.Mode().Perm()&0o022 != 0) {
		return railpackError("The folder " + dir + " for Railpack is a link or others can write to it, so Railpack is not run from it.")
	}
	return nil
}

func fileSHA256(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func runCommand(ctx context.Context, bin string, args []string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	// None of the helper's own settings reach Railpack.
	cmd.Env = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "HOME=" + os.TempDir()}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// RailpackPlan has Railpack write the build plan for req's build folder.
func (b *Builder) RailpackPlan(ctx context.Context, req ImageBuild, line func(string)) (string, error) {
	rp := b.Railpack
	if rp == nil {
		rp = &Railpack{Dir: RailpackTools}
		b.Railpack = rp
	}
	contextDir, _, err := (ImageBuild{Dir: req.Dir, Context: req.Context, Plan: "-"}).paths()
	if err != nil {
		return "", err
	}
	bin, err := rp.Ensure(ctx, runtime.GOARCH)
	if err != nil {
		return "", err
	}
	folder := req.Context
	if folder == "" || folder == "." {
		folder = "the repository"
	}
	line("Railpack " + RailpackVersion + " is working out how to build " + folder)
	// The plan goes beside the checkout, in the folder this build made.
	plan, err := rp.Prepare(ctx, bin, contextDir, folder, req.Args, filepath.Dir(req.Dir), req.Dir)
	if err != nil {
		return "", err
	}
	line("Railpack made a build plan; building it with its frontend " + RailpackFrontend)
	return plan, nil
}
