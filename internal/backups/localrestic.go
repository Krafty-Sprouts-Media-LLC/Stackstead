package backups

// restic on the control server, for the platform's own backup. A separate
// control server has no Docker (only all-in-one servers do), so it runs the
// restic release binary of the same version the helpers run in a container
// (agent.ResticImage; a test keeps them equal), fetched once and checked
// against the release's published checksum, like Railpack on the helpers.
// The password and the storage's keys reach it in files in a fresh 0600
// folder, never in its environment or command line.

import (
	"bytes"
	"compress/bzip2"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ResticVersion is the restic release the control server runs; it matches
// agent.ResticImage (renovate.json moves both).
const ResticVersion = "0.19.1"

// resticSums are the SHA-256 checksums of the release's Linux binaries
// (bzip2), as published in its SHA256SUMS.
var resticSums = map[string]string{
	"amd64": "f415415624dcc452f2a02b8c33641791a8c6d6d3b65bbb3543fcf9a25151585c",
	"arm64": "a5f64aaab53d51e311fa3829124c5b703f2d14cf187d8640b6be3b2b49376465",
}

// ResticError is restic ending with an exit code other than 0.
type ResticError struct {
	Code   int
	Stderr string
}

func (e *ResticError) Error() string {
	if e.Stderr != "" {
		return e.Stderr
	}
	return fmt.Sprintf("restic ended with exit code %d", e.Code)
}

// LocalRestic runs restic as a program on this machine.
type LocalRestic struct {
	Dir   string                                                       // where the binary and its cache live
	Arch  string                                                       // amd64 or arm64; "" is this machine's
	Fetch func(ctx context.Context, url string) (io.ReadCloser, error) // nil uses HTTPS
	Sums  map[string]string                                            // nil uses the pinned ones
	// TempDir is where each run's password and credentials files go; ""
	// is the system's. A rehearsal keeps them in its data folder, so they
	// go with it even when the run was killed (#1316).
	TempDir string

	mu sync.Mutex
}

// Ensure gives the restic binary's path, fetching it the first time. A
// download whose checksum is not the published one is refused and not kept.
func (l *LocalRestic) Ensure(ctx context.Context) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	arch := l.Arch
	if arch == "" {
		arch = runtime.GOARCH
	}
	sums := l.Sums
	if sums == nil {
		sums = resticSums
	}
	want, ok := sums[arch]
	if !ok {
		return "", fmt.Errorf("restic is not offered for %s servers", arch)
	}
	bin := filepath.Join(l.Dir, "restic-"+ResticVersion+"-"+arch)
	if _, err := os.Stat(bin); err == nil {
		return bin, nil
	}
	url := fmt.Sprintf("https://github.com/restic/restic/releases/download/v%s/restic_%s_linux_%s.bz2", ResticVersion, ResticVersion, arch)
	fetch := l.Fetch
	if fetch == nil {
		fetch = func(ctx context.Context, url string) (io.ReadCloser, error) {
			req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
			if err != nil {
				return nil, err
			}
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				return nil, err
			}
			if res.StatusCode != 200 {
				_ = res.Body.Close()
				return nil, fmt.Errorf("%s answered %s", url, res.Status)
			}
			return res.Body, nil
		}
	}
	body, err := fetch(ctx, url)
	if err != nil {
		return "", fmt.Errorf("could not download restic: %w", err)
	}
	defer func() { _ = body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(body, 100<<20))
	if err != nil {
		return "", fmt.Errorf("could not download restic: %w", err)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != want {
		return "", errors.New("the restic download does not match its published checksum, so it was not used")
	}
	plain, err := io.ReadAll(bzip2.NewReader(bytes.NewReader(raw)))
	if err != nil {
		return "", fmt.Errorf("the restic download could not be unpacked: %w", err)
	}
	if err := os.MkdirAll(l.Dir, 0o700); err != nil {
		return "", err
	}
	tmp := bin + ".partial"
	if err := os.WriteFile(tmp, plain, 0o755); err != nil {
		return "", err
	}
	return bin, os.Rename(tmp, bin)
}

// Run runs restic with args against repo; stdin may be nil.
func (l *LocalRestic) Run(ctx context.Context, repo proto.Repo, password []byte, args []string, stdin io.Reader, stdout io.Writer) (string, error) {
	bin, err := l.Ensure(ctx)
	if err != nil {
		return "", err
	}
	secret, err := os.MkdirTemp(l.TempDir, "stackstead-restic-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(secret) }()
	_ = os.Chmod(secret, 0o700)
	pwFile, credsFile := filepath.Join(secret, "password"), filepath.Join(secret, "credentials")
	creds := fmt.Sprintf("[default]\naws_access_key_id = %s\naws_secret_access_key = %s\n", repo.AccessKeyID, repo.SecretKey)
	if err := os.WriteFile(pwFile, password, 0o600); err != nil {
		return "", err
	}
	if err := os.WriteFile(credsFile, []byte(creds), 0o600); err != nil {
		return "", err
	}
	// When the input fails part way, restic is killed before it can save
	// what it got as a whole snapshot.
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	if stdin != nil {
		stdin = stopOnError(stdin, stop)
	}
	cmd := exec.CommandContext(ctx, bin, withLockWait(args)...)
	cmd.Env = []string{"PATH=/usr/bin:/bin", "HOME=" + l.Dir, "RESTIC_REPOSITORY=" + repo.URL, "RESTIC_PASSWORD_FILE=" + pwFile,
		"AWS_SHARED_CREDENTIALS_FILE=" + credsFile, "RESTIC_CACHE_DIR=" + filepath.Join(l.Dir, "restic-cache")}
	if repo.Region != "" {
		cmd.Env = append(cmd.Env, "AWS_DEFAULT_REGION="+repo.Region)
	}
	cmd.Stdin, cmd.Stdout = stdin, stdout
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	err = cmd.Run()
	tail := stderr.String()
	if len(tail) > 4096 {
		tail = tail[len(tail)-4096:]
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return tail, &ResticError{Code: ee.ExitCode(), Stderr: lastLine(tail)}
	}
	return tail, err
}

// lastLine is the last non-empty line, without restic's "Fatal: ".
func lastLine(s string) string {
	lines := bytes.Split(bytes.TrimSpace([]byte(s)), []byte("\n"))
	if len(lines) == 0 {
		return ""
	}
	return string(bytes.TrimPrefix(bytes.TrimSpace(lines[len(lines)-1]), []byte("Fatal: ")))
}

// resticRepoMissing is restic's exit code for "no repository here".
const resticRepoMissing = 10

// summary reads restic's --json backup output: the new snapshot and what it
// added.
func summary(out []byte) (id string, added int64) {
	for _, line := range bytes.Split(out, []byte("\n")) {
		var m struct {
			Type      string `json:"message_type"`
			Snapshot  string `json:"snapshot_id"`
			DataAdded int64  `json:"data_added"`
		}
		if json.Unmarshal(line, &m) == nil && m.Type == "summary" {
			id, added = m.Snapshot, m.DataAdded
		}
	}
	return id, added
}

// withLockWait adds --retry-lock to a command that takes a repository lock
// (as agent.WithLockWait does for the helpers).
func withLockWait(args []string) []string {
	switch {
	case len(args) == 0:
		return args
	case args[0] == "init" || args[0] == "cat" || args[0] == "version":
		return args
	}
	return append([]string{args[0], "--retry-lock", "30m"}, args[1:]...)
}

// stopOnError calls stop when reading r fails (not at its end).
func stopOnError(r io.Reader, stop func()) io.Reader { return &stoppingReader{r, stop} }

type stoppingReader struct {
	r    io.Reader
	stop func()
}

func (s *stoppingReader) Read(p []byte) (int, error) {
	n, err := s.r.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		s.stop()
	}
	return n, err
}
