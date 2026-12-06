// Build jobs: clone one commit of a repository, build its image with the
// server's builder, stream the build's output to the control server while it
// runs, and return the image's ID. The token that reads the repository goes
// in a request header and nowhere else, and the checkout holds no Git data,
// so neither the token nor anything about the repository can reach an image,
// a log line or the disk.
package agent

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-git/go-billy/v5/osfs"
	git "github.com/go-git/go-git/v5"
	gitconfig "github.com/go-git/go-git/v5/config"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/cache"
	"github.com/go-git/go-git/v5/plumbing/transport"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/go-git/go-git/v5/storage/filesystem"
	"github.com/moby/buildkit/client"
	bksession "github.com/moby/buildkit/session"
	"github.com/moby/buildkit/session/secrets/secretsprovider"
	"github.com/moby/buildkit/util/progress/progressui"
	"github.com/tonistiigi/fsutil"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const (
	// logFlush is how often a running job's new lines go to the control server.
	logFlush = 500 * time.Millisecond
	// logBatch sends lines at once when this many are waiting.
	logBatch = 1000
	// logBatchBytes sends lines at once before their encoded size passes
	// this: well under the control server's 1 MiB read limit (#1137).
	logBatchBytes = 512 << 10
	// maxLineBytes cuts one very long line (a minified file printed whole).
	maxLineBytes = 8 << 10
	// buildTimeout is a build's time limit when the job gives none.
	buildTimeout = time.Hour
	// maskWith replaces a secret in a log line, as the control server does.
	maskWith = "••••"
)

var commitHash = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ImageBuild is one image for BuildKit to build from a checkout.
type ImageBuild struct {
	Dir        string // the checkout
	Dockerfile string // relative to Dir
	Target     string // the Dockerfile stage to build; "" builds the last
	Context    string // the build folder, relative to Dir
	Tag        string
	Args       map[string]string
	Secrets    map[string]string // reach the build as secret mounts, by name
	Platform   string
	// Plan is a Railpack build plan; set, the image is built from it with
	// Railpack's frontend instead of from the Dockerfile.
	Plan string
	// NoCache: no step reads the build cache (an outside pull request's
	// preview, #1306).
	NoCache bool
}

// paths returns the build folder and the Dockerfile as real paths, refusing
// either when it leads outside the checkout, by its name or through a link
// in the repository: a build must never read the server's own files.
func (req ImageBuild) paths() (contextDir, dockerfile string, err error) {
	root, err := filepath.EvalSymlinks(req.Dir)
	if err != nil {
		return "", "", err
	}
	resolve := func(rel, what string) (string, error) {
		rel = cmp.Or(rel, ".")
		if !filepath.IsLocal(filepath.FromSlash(rel)) && filepath.Clean(rel) != "." {
			return "", sentence(fmt.Sprintf("The %s %s must be a path inside the repository.", what, rel))
		}
		real, err := filepath.EvalSymlinks(filepath.Join(root, filepath.FromSlash(rel)))
		if errors.Is(err, os.ErrNotExist) {
			return "", sentence(fmt.Sprintf("There is no %s at %s in this commit.", what, rel))
		}
		if err != nil {
			return "", err
		}
		if real != root && !strings.HasPrefix(real, root+string(filepath.Separator)) {
			return "", sentence(fmt.Sprintf("The %s %s links to a place outside the repository. It must be inside the repository.", what, rel))
		}
		return real, nil
	}
	if contextDir, err = resolve(req.Context, "build folder"); err != nil {
		return "", "", err
	}
	if req.Plan != "" {
		return contextDir, req.Plan, nil
	}
	if dockerfile, err = resolve(req.Dockerfile, "Dockerfile"); err != nil {
		return "", "", err
	}
	if st, err := os.Stat(dockerfile); err != nil || st.IsDir() {
		return "", "", sentence(fmt.Sprintf("The Dockerfile %s is a folder. Give the path of the file.", req.Dockerfile))
	}
	return contextDir, dockerfile, nil
}

// lexicalCheck refuses a path that leaves the repository by its name alone,
// before anything is cloned.
func lexicalCheck(j *proto.BuildJob) error {
	for _, p := range []struct{ path, what string }{{j.Context, "build folder"}, {j.Dockerfile, "Dockerfile"}} {
		rel := cmp.Or(p.path, ".")
		if !filepath.IsLocal(filepath.FromSlash(rel)) && filepath.Clean(rel) != "." {
			return sentence(fmt.Sprintf("The %s %s must be a path inside the repository.", p.what, rel))
		}
	}
	return nil
}

// Clone puts commit j.Commit of j.RepoURL in dst: that commit only, without
// history and without Git data. j.Token, when set, goes in each request's
// header as GitHub expects an installation token; it is never part of an
// address, written to disk or shown in log or in an error. Git's own data
// sits beside dst while the clone runs and is gone when Clone returns.
func Clone(ctx context.Context, dst string, j proto.BuildJob, log func(string)) error {
	if !commitHash.MatchString(j.Commit) {
		return sentence("The commit to build must be given by its full hash.")
	}
	short := j.Commit[:7]
	gitDir := dst + ".git"
	defer func() { _ = os.RemoveAll(gitDir) }()
	if err := os.MkdirAll(dst, 0o755); err != nil {
		return err
	}
	// Both are bound to their folder: a symlink in the repository can't make
	// the checkout read or write anywhere else on the server (owner's review
	// of #1403, 2).
	st := filesystem.NewStorage(osfs.New(gitDir, osfs.WithBoundOS()), cache.NewObjectLRUDefault())
	repo, err := git.Init(st, osfs.New(dst, osfs.WithBoundOS()))
	if err != nil {
		return err
	}
	// An anonymous remote is never written to Git's settings.
	remote, err := repo.CreateRemoteAnonymous(&gitconfig.RemoteConfig{Name: "anonymous", URLs: []string{j.RepoURL}})
	if err != nil {
		return sentence("The repository's address is not one Stackstead can clone.")
	}
	var auth transport.AuthMethod
	if j.Token != "" {
		auth = &githttp.BasicAuth{Username: "x-access-token", Password: j.Token}
	}
	log("Fetching commit " + short + " (that commit only, without history).")
	start := time.Now()
	const ref = plumbing.ReferenceName("refs/heads/stackstead-build")
	err = remote.FetchContext(ctx, &git.FetchOptions{
		RefSpecs: []gitconfig.RefSpec{gitconfig.RefSpec(j.Commit + ":" + string(ref))},
		Depth:    1, Auth: auth, Tags: git.NoTags,
	})
	if err != nil && !errors.Is(err, git.NoErrAlreadyUpToDate) {
		return cloneError(ctx, err, j, short)
	}
	wt, err := repo.Worktree()
	if err != nil {
		return err
	}
	if err := wt.Checkout(&git.CheckoutOptions{Hash: plumbing.NewHash(j.Commit), Force: true}); err != nil {
		return sentence("Could not check out commit " + short + ": " + scrub(err.Error(), j) + ".")
	}
	// What is checked out is exactly the commit asked for (#1306 review of
	// #1378, 4): never a branch or a ref that moved.
	if head, err := repo.Head(); err != nil || head.Hash().String() != strings.ToLower(j.Commit) {
		return sentence("The checkout is not commit " + short + ", so nothing was built.")
	}
	// Git keeps a pointer to its data in the checkout; the data goes away,
	// and the build folder holds the commit's files only. (Git never tracks
	// a .git of its own, so this is never one of them.)
	if err := os.Remove(filepath.Join(dst, git.GitDirName)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	log(fmt.Sprintf("Checked out commit %s in %.1f s.", short, time.Since(start).Seconds()))
	if j.Preview {
		// A pull request's files are read on the server before they reach
		// the walled builder (Railpack's plan, the checks below): none may
		// lead outside the checkout.
		if err := linksInside(dst); err != nil {
			return err
		}
	}
	if err := checkUnfetched(dst, j.Context, log); err != nil {
		return err
	}
	return nil
}

// linksInside refuses a checkout with a symlink that leads outside it, or
// to nothing (which a later write could follow out), as the kernel would
// follow it now.
func linksInside(dst string) error {
	root, err := filepath.EvalSymlinks(dst)
	if err != nil {
		return err
	}
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.Type()&fs.ModeSymlink == 0 {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return sentence("The link " + filepath.ToSlash(rel) + " in this pull request leads to nothing, so its preview was not built. Remove it, or point it at a file in the repository.")
		}
		if in, rerr := filepath.Rel(root, real); rerr != nil || in == ".." || strings.HasPrefix(in, ".."+string(filepath.Separator)) {
			return sentence("The link " + filepath.ToSlash(rel) + " in this pull request leads outside the repository, so its preview was not built. Remove it, or point it at a file in the repository.")
		}
		return nil
	})
}

// cloneError says in plain words why a fetch failed, without the token or
// the repository's address.
func cloneError(ctx context.Context, err error, j proto.BuildJob, short string) error {
	switch {
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, transport.ErrAuthenticationRequired), errors.Is(err, transport.ErrAuthorizationFailed):
		return sentence("The repository did not accept Stackstead's access. Check that the Stackstead GitHub app is still installed with access to this repository. If it is, its access ran out while the build waited its turn: deploy again.")
	case errors.Is(err, transport.ErrRepositoryNotFound):
		return sentence("The repository was not found. It may have been renamed, moved or deleted, or the Stackstead GitHub app may no longer have access to it.")
	}
	msg := err.Error()
	if strings.Contains(msg, "not our ref") || strings.Contains(msg, "couldn't find remote ref") || strings.Contains(msg, "object not found") {
		return sentence("The commit " + short + " is not in the repository. A force push may have removed it.")
	}
	return sentence("Could not fetch commit " + short + ": " + scrub(msg, j) + ".")
}

// scrub removes the token and the repository's address from text.
func scrub(text string, j proto.BuildJob) string {
	var hide []string
	if j.Token != "" {
		hide = append(hide, j.Token)
	}
	if u := j.RepoURL; u != "" {
		hide = append(hide, u, strings.TrimSuffix(u, ".git"))
		if _, rest, ok := strings.Cut(u, "://"); ok {
			host, path, _ := strings.Cut(rest, "/")
			hide = append(hide, rest, host, strings.TrimSuffix(path, ".git"))
		}
	}
	slices.SortFunc(hide, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	for _, h := range hide {
		if h != "" {
			text = strings.ReplaceAll(text, h, "the repository")
		}
	}
	return strings.TrimSuffix(text, ".")
}

// Build builds req with the builder and returns the image's ID. The caller
// holds a build slot.
func (b *Builder) Build(ctx context.Context, req ImageBuild, line func(string)) (string, error) {
	if _, _, err := req.paths(); err != nil {
		return "", err
	}
	solve := b.Solve
	if solve == nil {
		solve = b.buildkitSolve
	}
	if err := solve(ctx, req, line); err != nil {
		return "", err
	}
	return b.Driver.ImageID(ctx, req.Tag)
}

// buildkitSolve builds req in the builder container with BuildKit's
// Dockerfile frontend, and streams the image into Docker as BuildKit writes
// it. Build arguments go in as build arguments; secrets only as secret
// mounts, which never reach the image or its history.
func (b *Builder) buildkitSolve(ctx context.Context, req ImageBuild, line func(string)) error {
	contextDir, dockerfile, err := req.paths()
	if err != nil {
		return err
	}
	ctxFS, err := fsutil.NewFS(contextDir)
	if err != nil {
		return err
	}
	dfFS, err := fsutil.NewFS(filepath.Dir(dockerfile))
	if err != nil {
		return err
	}
	attrs := map[string]string{"filename": filepath.Base(dockerfile)}
	frontend := "dockerfile.v0"
	if req.Plan != "" {
		// Railpack's own frontend, at the pinned version, builds the plan.
		frontend, attrs["source"] = "gateway.v0", RailpackFrontend
	}
	for k, v := range req.Args {
		attrs["build-arg:"+k] = v
	}
	if req.Platform != "" {
		attrs["platform"] = req.Platform
	}
	if req.NoCache {
		attrs["no-cache"] = "" // no step reads the cache
	}
	if req.Target != "" && req.Plan == "" {
		attrs["target"] = req.Target // one Dockerfile, a stage per part (#714)
	}
	secrets := map[string][]byte{}
	for k, v := range req.Secrets {
		secrets[k] = []byte(v)
	}

	c, err := b.Client(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()

	// The image goes from BuildKit straight into Docker, without a file.
	pr, pw := io.Pipe()
	loaded := make(chan error, 1)
	go func() {
		err := b.Driver.LoadImage(ctx, pr)
		_ = pr.CloseWithError(cmp.Or(err, io.ErrClosedPipe)) // BuildKit stops writing if Docker gave up
		loaded <- err
	}()

	lw := &lineWriter{line: line}
	disp, err := progressui.NewDisplay(lw, progressui.PlainMode)
	if err != nil {
		_ = pw.CloseWithError(err)
		return errors.Join(err, <-loaded)
	}
	status := make(chan *client.SolveStatus)
	shown := make(chan struct{})
	go func() {
		defer close(shown)
		_, _ = disp.UpdateFrom(context.WithoutCancel(ctx), status)
	}()
	_, err = c.Solve(ctx, nil, client.SolveOpt{
		Frontend:      frontend,
		FrontendAttrs: attrs,
		LocalMounts:   map[string]fsutil.FS{"context": ctxFS, "dockerfile": dfFS},
		Session:       []bksession.Attachable{secretsprovider.FromMap(secrets)},
		Exports: []client.ExportEntry{{
			Type: client.ExporterDocker, Attrs: map[string]string{"name": req.Tag},
			Output: func(map[string]string) (io.WriteCloser, error) { return pw, nil },
		}},
	}, status)
	<-shown
	lw.flush()
	_ = pw.CloseWithError(err)
	if lerr := <-loaded; err == nil && lerr != nil {
		err = fmt.Errorf("docker did not take the built image: %w", lerr)
	}
	return err
}

// lineWriter turns what the progress display writes into lines.
type lineWriter struct {
	line func(string)
	buf  []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := slices.Index(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.line(strings.TrimRight(string(w.buf[:i]), "\r"))
		w.buf = w.buf[i+1:]
	}
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.line(string(w.buf))
		w.buf = nil
	}
}

// jobOutput collects a running job's lines and sends them every logFlush.
type jobOutput struct {
	send     func(proto.JobLog) error
	id, key  string
	hide     []string // secrets, longest first
	mu       sync.Mutex
	lines    []string
	size     int // the waiting lines' encoded size
	stop     chan struct{}
	stopped  chan struct{}
	stopOnce sync.Once
}

// startOutput says the job started running, then sends its lines as they
// come. send may be nil.
func startOutput(id, key string, send func(proto.JobLog) error, secrets ...string) *jobOutput {
	o := &jobOutput{send: send, id: id, key: key, stop: make(chan struct{}), stopped: make(chan struct{})}
	for _, s := range secrets {
		if len(s) >= 4 {
			o.hide = append(o.hide, s)
		}
	}
	slices.SortFunc(o.hide, func(a, b string) int { return cmp.Compare(len(b), len(a)) })
	o.emit(proto.JobLog{Started: true})
	go func() {
		defer close(o.stopped)
		t := time.NewTicker(logFlush)
		defer t.Stop()
		for {
			select {
			case <-o.stop:
				return
			case <-t.C:
				o.flush()
			}
		}
	}()
	return o
}

// line adds one line, with secrets hidden and cut when very long.
func (o *jobOutput) line(s string) {
	for _, h := range o.hide {
		s = strings.ReplaceAll(s, h, maskWith)
	}
	if len(s) > maxLineBytes {
		cut := maxLineBytes
		for cut > 0 && !utf8.RuneStart(s[cut]) {
			cut--
		}
		s = s[:cut] + " … (line cut)"
	}
	// Its size once encoded: control characters grow sixfold in JSON.
	enc, _ := json.Marshal(s)
	o.mu.Lock()
	if len(o.lines) > 0 && o.size+len(enc) > logBatchBytes {
		o.mu.Unlock()
		o.flush()
		o.mu.Lock()
	}
	o.lines = append(o.lines, s)
	o.size += len(enc)
	full := len(o.lines) >= logBatch || o.size >= logBatchBytes
	o.mu.Unlock()
	if full {
		o.flush()
	}
}

func (o *jobOutput) flush() {
	o.mu.Lock()
	lines := o.lines
	o.lines, o.size = nil, 0
	o.mu.Unlock()
	if len(lines) > 0 {
		o.emit(proto.JobLog{Lines: lines})
	}
}

func (o *jobOutput) emit(l proto.JobLog) {
	if o.send == nil {
		return
	}
	l.JobID, l.StepKey, l.At = o.id, o.key, time.Now()
	_ = o.send(l) // a lost batch is not worth failing the build for
}

// close sends what is left and stops. It may be called more than once.
func (o *jobOutput) close() {
	o.stopOnce.Do(func() {
		close(o.stop)
		<-o.stopped
		o.flush()
	})
}

// RunJobWith is RunJob for jobs that write output while they run: logs
// receives it, labelled with the job and its pipeline step.
func (r *Reconciler) RunJobWith(ctx context.Context, j proto.Job, logs func(proto.JobLog) error) proto.JobResult {
	if j.Kind == proto.JobBuild {
		// A build can be stopped by a JobCancel naming it.
		ctx, stop := r.cancellable(ctx, j.ID)
		defer stop()
		res := r.build(ctx, j, logs)
		if !res.OK && errors.Is(context.Cause(ctx), errJobCancelled) {
			res.Message = "The build was cancelled."
		}
		return res
	}
	if isBackupKind(j.Kind) {
		return r.backupJob(ctx, j, logs)
	}
	if j.Kind == proto.JobImportCopy {
		timeout := j.Timeout
		if timeout <= 0 {
			timeout = importCopyTimeout
		}
		cctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		return r.importJob(cctx, j, logs)
	}
	return r.RunJob(ctx, j)
}

// errJobCancelled is why a job a JobCancel stopped ended.
var errJobCancelled = errors.New("cancelled")

// cancellable lets a JobCancel stop the job id while it runs.
func (r *Reconciler) cancellable(ctx context.Context, id string) (context.Context, func()) {
	ctx, cancel := context.WithCancelCause(ctx)
	r.mu.Lock()
	if r.cancels == nil {
		r.cancels = map[string]context.CancelCauseFunc{}
	}
	r.cancels[id] = cancel
	r.mu.Unlock()
	return ctx, func() {
		r.mu.Lock()
		delete(r.cancels, id)
		r.mu.Unlock()
		cancel(nil)
	}
}

// cancelJob stops the job id if it still runs; true when it did.
func (r *Reconciler) cancelJob(id string) bool {
	r.mu.Lock()
	cancel := r.cancels[id]
	r.mu.Unlock()
	if cancel != nil {
		cancel(errJobCancelled)
	}
	return cancel != nil
}

// build runs a JobBuild: it waits for a build slot, clones the commit,
// builds the image and returns its ID. The checkout is gone afterwards.
func (r *Reconciler) build(ctx context.Context, j proto.Job, logs func(proto.JobLog) error) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(err error) proto.JobResult {
		res.OK, res.Message = false, err.Error()
		return res
	}
	bj := j.Build
	if bj == nil {
		return fail(sentence("The build job did not say what to build. Update the control server."))
	}
	b := r.Builder
	if bj.Preview {
		// A preview builds only in the preview builder, never in the app
		// builder (#1306, decision 0019 "Builds").
		b = r.PreviewBuilder
		if b == nil {
			return fail(sentence("This server can't build previews: its helper has no preview builder. Update the helper."))
		}
		if bj.Push != nil {
			return fail(sentence("A preview's image is never pushed to a registry. Update the control server."))
		}
	} else if bj.NoCache {
		return fail(sentence("Only a preview builds without the build cache. Update the control server."))
	}
	if b == nil {
		return fail(sentence("This server is not set up for builds: its helper could not reach Docker when it started."))
	}
	if err := lexicalCheck(bj); err != nil {
		return fail(err)
	}
	ctx, cancel := context.WithTimeout(ctx, cmp.Or(j.Timeout, buildTimeout))
	defer cancel()

	release, err := b.Slot(ctx) // waits its turn, then checks free space
	if err != nil {
		return fail(err)
	}
	defer release()
	if bj.Preview {
		if bj.NoCache {
			// BuildKit's no-cache leaves cache mounts (RUN --mount=type=cache)
			// readable: an outside build starts from an empty cache.
			b.markDirty()
		}
		if err := b.clean(ctx); err != nil {
			return fail(err)
		}
	}
	secrets := []string{bj.Token}
	for _, v := range bj.Secrets {
		secrets = append(secrets, v)
	}
	if bj.Push != nil && bj.Push.Auth.Password != "" {
		secrets = append(secrets, bj.Push.Auth.Password)
	}
	out := startOutput(j.ID, bj.StepKey, logs, secrets...)
	defer out.close()

	dir, err := os.MkdirTemp(b.WorkDir, "build-")
	if err != nil {
		return fail(err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	src := filepath.Join(dir, "src")
	if err := Clone(ctx, src, *bj, out.line); err != nil {
		return fail(err)
	}
	ib := ImageBuild{
		Dir: src, Dockerfile: bj.Dockerfile, Target: bj.Target, Context: bj.Context, Tag: bj.Tag,
		Args: bj.Args, Secrets: bj.Secrets, Platform: bj.Platform, NoCache: bj.NoCache,
	}
	if bj.NoCache {
		// An outside pull request's build leaves nothing in the cache for
		// another preview to read: the builder has one slot, so all of it
		// is this build's or older and goes (decision 0019, "Builds").
		defer b.dropCache(context.WithoutCancel(ctx), out.line)
	}
	if bj.Builder == "railpack" {
		plan, err := b.RailpackPlan(ctx, ib, out.line)
		if err != nil {
			return fail(err)
		}
		ib.Plan = plan
	}
	id, err := b.Build(ctx, ib, out.line)
	if err != nil {
		return fail(b.Explain(ctx, err))
	}
	res.Digest = id
	r.MadeImage(bj.Tag)
	if p := bj.Push; p != nil {
		// The registry is a copy kept elsewhere: the image on this server is
		// what deploys, so a push that fails is said and the deploy goes on.
		out.line("Pushing the image to " + p.Image)
		if err := b.Driver.PushImage(ctx, bj.Tag, p.Image, p.Auth); err != nil {
			out.line("Warning: the image was not pushed to " + p.Auth.Server + ": " + err.Error())
		} else {
			out.line("Pushed to " + p.Image)
		}
	}
	return res
}

// checkUnfetched stops a build that would go out with files missing:
// Stackstead fetches one commit's own files, never Git submodules or Git LFS
// content (#592). A submodule outside the build folder is only said.
func checkUnfetched(dir, context string, log func(string)) error {
	if b, err := os.ReadFile(filepath.Join(dir, ".gitattributes")); err == nil && strings.Contains(string(b), "filter=lfs") {
		return sentence("This repository keeps files in Git LFS, which Stackstead does not fetch yet: the build would get small pointer files instead of them. Commit the files themselves, or download them in the Dockerfile.")
	}
	b, err := os.ReadFile(filepath.Join(dir, ".gitmodules"))
	if err != nil {
		return nil
	}
	ctx := filepath.ToSlash(filepath.Clean(cmpOr(context, ".")))
	for line := range strings.Lines(string(b)) {
		k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
		if !ok || strings.TrimSpace(k) != "path" {
			continue
		}
		sub := filepath.ToSlash(filepath.Clean(strings.TrimSpace(v)))
		if ctx == "." || sub == ctx || strings.HasPrefix(sub, ctx+"/") || strings.HasPrefix(ctx, sub+"/") {
			return sentence("The Git submodule " + sub + " is in the build folder, and Stackstead does not fetch submodules yet: the build would see it empty. Commit its files, or fetch it in the Dockerfile.")
		}
		log("The Git submodule " + sub + " is not fetched; it is outside the build folder.")
	}
	return nil
}
