package agent

// restic, the backup engine (docs/superpowers/specs/2026-11-17-phase-4-backups-design.md,
// section 4): the official image, pinned by version and digest, run as a
// short-lived container with CPU and memory caps. The repository's password
// and the storage's keys reach it only as files copied into the container
// (docker.OneShot.Files), never in its environment or command line.

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ResticImage is the restic release backups use, pinned by digest
// (renovate.json keeps it current, a week after each release).
const ResticImage = "restic/restic:0.19.1@sha256:136600b6ff6843d61d355f7f71f460a166429f35de6fd11b568fece3c9a4d510"

// Limits of a restic container: one core, 512 MB, low disk priority, so
// backups never slow the apps down.
const (
	resticCPU    = 1e9
	resticMemory = 512 << 20
	resticBlkio  = 100
)

// resticCache is the volume restic keeps its cache in, shared by every job
// on the server; it holds only encrypted repository data.
const resticCache = "stackstead-restic-cache"

// Where the secret files sit inside the container.
const (
	resticPasswordFile = "/run/stackstead/password"
	resticCredsFile    = "/run/stackstead/credentials"
	// resticNewPasswordFile is the key a "key add" adds (#251).
	resticNewPasswordFile = "/run/stackstead/new-password"
)

// lockWait is how long restic waits for another server's lock on a shared
// repository (retention, prune) before it gives up.
const lockWait = "30m"

// locking are the commands that take a repository lock.
var locking = map[string]bool{"backup": true, "forget": true, "prune": true, "tag": true, "restore": true,
	"dump": true, "stats": true, "ls": true, "snapshots": true, "check": true, "key": true}

// WithLockWait adds --retry-lock to a command that takes a lock: every server
// of a workspace writes to the same repository.
func WithLockWait(args []string) []string {
	if len(args) == 0 || !locking[args[0]] {
		return args
	}
	return append([]string{args[0], "--retry-lock", lockWait}, args[1:]...)
}

// ResticDriver is what restic needs from Docker (docker.Driver).
type ResticDriver interface {
	RunOnce(ctx context.Context, o docker.OneShot, stdin io.Reader, stdout io.Writer) (string, error)
	HasImage(ctx context.Context, ref string) bool
	Pull(ctx context.Context, image string, auth *proto.RegistryAuth) error
}

// volumeRemover is a ResticDriver that can also remove volumes.
type volumeRemover interface {
	RemoveVolume(ctx context.Context, name string) error
}

// Restic runs restic commands.
type Restic struct {
	Driver ResticDriver
}

// Run runs restic with args against repo, with mounts, stdin (or none) and
// stdout, and gives the last of what it wrote to stderr. The image is pulled
// the first time.
func (r *Restic) Run(ctx context.Context, repo proto.Repo, password []byte, args []string, mounts []docker.Mount, stdin io.Reader, stdout io.Writer) (string, error) {
	return r.run(ctx, repo, password, nil, nil, args, mounts, stdin, stdout)
}

// AddKey runs "restic key add" with password opening repo and newPassword
// as the key it adds, each in a file, never an argument (#251).
func (r *Restic) AddKey(ctx context.Context, repo proto.Repo, password, newPassword []byte, stdout io.Writer) (string, error) {
	return r.run(ctx, repo, password, map[string][]byte{resticNewPasswordFile: newPassword}, nil,
		[]string{"key", "add", "--new-password-file", resticNewPasswordFile}, nil, nil, stdout)
}

func (r *Restic) run(ctx context.Context, repo proto.Repo, password []byte, extra map[string][]byte, entrypoint, args []string, mounts []docker.Mount, stdin io.Reader, stdout io.Writer) (string, error) {
	if !r.Driver.HasImage(ctx, ResticImage) {
		if err := r.Driver.Pull(ctx, ResticImage, nil); err != nil {
			return "", fmt.Errorf("could not download restic (%s): %w", ResticImage, err)
		}
	}
	// The cache is made with Stackstead's label, so the list of volumes
	// nothing uses never offers it (#227). One made before, without the
	// label, is used as it is: it is left out of that list by its name.
	if ve, ok := r.Driver.(interface {
		EnsureVolume(ctx context.Context, name string, labels map[string]string) error
	}); ok {
		_ = ve.EnsureVolume(ctx, resticCache, nil)
	}
	env := []string{
		"RESTIC_REPOSITORY=" + repo.URL,
		"RESTIC_PASSWORD_FILE=" + resticPasswordFile,
		"AWS_SHARED_CREDENTIALS_FILE=" + resticCredsFile,
		"RESTIC_CACHE_DIR=/cache",
	}
	if repo.Region != "" {
		env = append(env, "AWS_DEFAULT_REGION="+repo.Region)
	}
	creds := fmt.Sprintf("[default]\naws_access_key_id = %s\naws_secret_access_key = %s\n", repo.AccessKeyID, repo.SecretKey)
	args = WithLockWait(args)
	files := map[string][]byte{resticPasswordFile: password, resticCredsFile: []byte(creds)}
	for k, v := range extra {
		files[k] = v
	}
	o := docker.OneShot{
		Image:       ResticImage,
		Entrypoint:  entrypoint,
		Cmd:         args,
		Env:         env,
		Files:       files,
		Mounts:      append([]docker.Mount{{Volume: resticCache, Target: "/cache"}}, mounts...),
		NanoCPUs:    resticCPU,
		Memory:      resticMemory,
		BlkioWeight: resticBlkio,
		Labels:      map[string]string{docker.LabelJob: resticJob(args)},
	}
	return r.Driver.RunOnce(ctx, o, stdin, stdout)
}

// resticJob names a restic one-off for the out-of-memory alerts (#306): a
// restore when it restores or dumps, else a backup.
func resticJob(args []string) string {
	for _, a := range args {
		if a == "restore" || a == "dump" || strings.Contains(a, "restic restore") || strings.Contains(a, "restic dump") {
			return "restore"
		}
	}
	return "backup"
}

// RunShell is Run for a shell script in the restic image, for writing what
// restic dumps into a mounted volume ("restic dump ... > /out/file").
func (r *Restic) RunShell(ctx context.Context, repo proto.Repo, password []byte, script string, mounts []docker.Mount) (string, error) {
	return r.run(ctx, repo, password, nil, []string{"/bin/sh", "-c"}, []string{script}, mounts, nil, io.Discard)
}
