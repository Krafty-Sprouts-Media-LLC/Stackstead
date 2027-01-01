// The pipeline of a deploy from Git (design 7), before Phase 2's release
// step: the images built side by side on the server, then the wait for
// GitHub checks. Each step is recorded with its log for the pipeline
// screen, and the commit's check on GitHub follows the deploy along. A
// deploy can be cancelled until it switches, retried from the step that
// failed with the images already built, and taken live without waiting
// for checks by an owner or admin.
package deploys

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// buildTimeout is how long one image may take to build, waiting for a
// build slot included.
const buildTimeout = time.Hour

// runState is a deployment this control server has queued or is running.
type runState struct {
	ctx    context.Context
	cancel context.CancelCauseFunc

	mu         sync.Mutex
	live       bool   // it switched: it can no longer be cancelled
	superseded string // the newer commit that replaced it
	shas       []string
	skipped    bool
	wake       chan struct{} // a webhook said a commit's checks changed
	skip       chan struct{} // closed: go live without waiting for checks
	choices    []string      // what a waiting deploy offers (deploy.snapshot_choice)
	answer     chan string
}

func newRunState() *runState {
	ctx, cancel := context.WithCancelCause(context.Background())
	return &runState{ctx: ctx, cancel: cancel, wake: make(chan struct{}, 1), skip: make(chan struct{})}
}

// stopped ends a deploy before it goes live: the reason is what people see.
type stopped struct{ reason string }

func (s stopped) Error() string { return s.reason }

// stop cancels the deploy, unless it has already switched.
func (rs *runState) stop(reason string) bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if rs.live {
		return false
	}
	rs.cancel(stopped{reason})
	return true
}

// switched reports whether the deploy has gone past its point of no return,
// without stopping it.
func (rs *runState) switched() bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.live
}

// goLive marks the point of no return; false when it was cancelled first.
func (rs *runState) goLive() bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if rs.ctx.Err() != nil {
		return false
	}
	rs.live = true
	return true
}

func (rs *runState) supersede(by string) {
	rs.mu.Lock()
	rs.superseded = by
	rs.mu.Unlock()
	rs.poke()
}

func (rs *runState) supersededBy() string {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.superseded
}

func (rs *runState) poke() {
	select {
	case rs.wake <- struct{}{}:
	default:
	}
}

func (rs *runState) wakeFor(sha string) {
	rs.mu.Lock()
	match := slices.Contains(rs.shas, sha)
	rs.mu.Unlock()
	if match {
		rs.poke()
	}
}

func (rs *runState) setShas(shas []string) {
	rs.mu.Lock()
	rs.shas = shas
	rs.mu.Unlock()
}

func (rs *runState) skipChecks() {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	if !rs.skipped {
		rs.skipped = true
		close(rs.skip)
	}
}

func (rs *runState) checksSkipped() bool {
	rs.mu.Lock()
	defer rs.mu.Unlock()
	return rs.skipped
}

// register keeps what a queued deployment needs to run.
func (e *Engine) register(id uuid.UUID, req Request) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.reqs[id] = req
	e.done[id] = make(chan struct{})
	e.runs[id] = newRunState()
}

func (e *Engine) runOf(id uuid.UUID) *runState {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.runs[id]
}

// stopRun cancels a deployment this server is running, unless it switched.
func (e *Engine) stopRun(id uuid.UUID, reason string) bool {
	if rs := e.runOf(id); rs != nil {
		return rs.stop(reason)
	}
	return false
}

// supersede tells a running deployment a newer push replaced it: it stops
// waiting for its checks.
func (e *Engine) supersede(id uuid.UUID, by string) {
	if rs := e.runOf(id); rs != nil {
		rs.supersede(by)
	}
}

// stopReason says why a deploy stopped before going live, or false when
// it did not.
func stopReason(ctx context.Context, err error) (string, bool) {
	var s stopped
	if errors.As(err, &s) {
		return s.reason, true
	}
	if ctx.Err() != nil {
		if errors.As(context.Cause(ctx), &s) {
			return s.reason, true
		}
		return "Cancelled.", true
	}
	return "", false
}

// skipStep ends a step as skipped, with why.
type skipStep struct{ msg string }

func (s skipStep) Error() string { return s.msg }

// stage runs one step of the deploy and records it: running while fn
// runs, then how it ended. Lines logged meanwhile go to the step too.
func (r *deployRun) stage(ctx context.Context, key string, fn func() error) error {
	bg := context.WithoutCancel(ctx)
	st := r.e.steps
	if err := st.Begin(bg, r.d.ID, key); err != nil {
		r.e.d.Logf("deployment %s: could not record step %s: %v", r.d.ID, key, err)
	} else {
		_ = st.Running(bg, r.d.ID, key)
	}
	r.setCur(key)
	err := fn()
	r.setCur("")
	state, msg := StepSucceeded, ""
	var se stepError
	var sk skipStep
	switch {
	case err == nil:
	case errors.As(err, &sk):
		state, msg, err = StepSkipped, sk.msg, nil
	case func() bool { _, ok := stopReason(ctx, err); return ok }():
		state = StepCancelled
	case errors.As(err, &se):
		state, msg = StepFailed, variables.MaskValues(r.secret, se.msg)
	default:
		state, msg = StepFailed, "Something went wrong on the control server. It has been logged."
	}
	if err := st.Finish(bg, r.d.ID, key, state, msg); err != nil {
		r.e.d.Logf("deployment %s: could not record how step %s ended: %v", r.d.ID, key, err)
	}
	return err
}

// failStep records a step that failed before it could start.
func (r *deployRun) failStep(ctx context.Context, key, msg string) error {
	bg := context.WithoutCancel(ctx)
	_ = r.e.steps.Begin(bg, r.d.ID, key)
	_ = r.e.steps.Finish(bg, r.d.ID, key, StepFailed, variables.MaskValues(r.secret, msg))
	return stepError{key, msg}
}

func (r *deployRun) setCur(key string) {
	r.mu.Lock()
	r.cur = key
	r.mu.Unlock()
}

func (r *deployRun) curKey() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cur
}

func (r *deployRun) image(id uuid.UUID) (BuiltImage, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	b, ok := r.images[id]
	return b, ok
}

func (r *deployRun) setImage(id uuid.UUID, b BuiltImage) {
	r.mu.Lock()
	r.images[id] = b
	r.mu.Unlock()
}

// builtIDs lists the services built from Git, in a fixed order.
func (r *deployRun) builtIDs() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	ids := make([]uuid.UUID, 0, len(r.images))
	for id := range r.images {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	return ids
}

func (r *deployRun) saveImages(ctx context.Context) {
	r.mu.Lock()
	raw, err := json.Marshal(r.images)
	r.mu.Unlock()
	if err == nil {
		_, err = r.e.d.Pool.Exec(ctx, `update deployments set image_digests = $2 where id = $1`, r.d.ID, raw)
	}
	if err != nil {
		r.e.d.Logf("deployment %s: could not record its built images: %v", r.d.ID, err)
	}
}

// accessLost marks the services that build from the repository: GitHub no
// longer lets the app read it, so they stop deploying on push.
func (r *deployRun) accessLost(ctx context.Context, b BuiltImage) {
	if err := services.SourceAccessLost(ctx, r.e.d.Pool, b.InstallationID, b.RepoID); err != nil {
		r.e.d.Logf("deployment %s: could not mark access to %s as lost: %v", r.d.ID, b.Repo, err)
	}
}

// prepareBuilds settles which services this deploy builds from Git and at
// which commit: those a push or a re-run named, and, for a deploy from the
// dashboard, every service that builds from Git, at its branch's head. A
// group member a push did not touch keeps running the image it runs.
func (r *deployRun) prepareBuilds(ctx context.Context, svcs []services.Service) error {
	bg := context.WithoutCancel(ctx)
	for _, s := range svcs {
		b, ok := r.image(s.ID)
		if r.d.Trigger == TriggerPreview {
			// A preview builds exactly the commit its deployment is for, never
			// a branch's head (owner's review of #1409, 2).
			if s.Source.Active != services.SourceGit {
				continue
			}
			if !ok || b.Commit == "" || b.Commit != r.d.CommitSHA {
				return r.failStep(ctx, "build:"+s.ID.String(), "This preview builds only commit "+short(r.d.CommitSHA)+", so nothing was built.")
			}
		}
		if !ok {
			if r.req.rollback != nil || s.Source.Active != services.SourceGit {
				continue
			}
			if r.d.Trigger != TriggerDashboard && s.LiveImage != "" {
				continue // a group member the deploy did not ask for keeps its image
			}
			g := s.Source.Git
			b = BuiltImage{Repo: g.FullName, RepoID: g.RepoID, InstallationID: g.InstallationID}
		}
		if b.Commit == "" {
			sha, err := r.branchHead(ctx, b)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return r.failStep(ctx, "build:"+s.ID.String(), err.Error())
			}
			b.Commit = sha
		}
		if b.Image == "" {
			b.Image = imageName(s.ID, r.d.EnvironmentID, b.Commit, r.d.ID)
		}
		r.setImage(s.ID, b)
	}
	ids := r.builtIDs()
	if len(ids) == 0 {
		return nil
	}
	r.saveImages(bg)
	var shas []string
	for _, id := range ids {
		b, _ := r.image(id)
		shas = append(shas, b.Commit)
	}
	r.rs.setShas(shas)
	if r.d.CommitSHA == "" {
		first, _ := r.image(ids[0])
		for _, s := range svcs {
			if b, ok := r.image(s.ID); ok {
				first = b
				break
			}
		}
		r.d.CommitSHA = first.Commit
		if _, err := r.e.d.Pool.Exec(bg, `update deployments set commit_sha = $2, source = 'git' where id = $1`, r.d.ID, first.Commit); err != nil {
			return err
		}
	}
	return nil
}

// branchHead is the commit the environment's branch points at now.
func (r *deployRun) branchHead(ctx context.Context, b BuiltImage) (string, error) {
	gh := r.e.d.GitHub
	if gh == nil {
		return "", errors.New("GitHub is not connected on this control server, so " + b.Repo + " cannot be built. Connect GitHub in Settings.")
	}
	tok, err := gh.Tokens.Token(ctx, b.InstallationID)
	if errors.Is(err, github.ErrAccessRemoved) {
		r.accessLost(context.WithoutCancel(ctx), b)
		return "", errors.New(accessRemoved(b.Repo))
	}
	if err != nil {
		return "", errors.New("GitHub could not be reached to read " + b.Repo + ": " + err.Error())
	}
	sha, err := gh.Client.BranchHead(ctx, tok, b.Repo, r.branch)
	if github.IsNotFound(err) {
		return "", errors.New("The branch " + r.branch + " is not in " + b.Repo + ". Choose the branch this environment follows in its settings.")
	}
	if err != nil {
		return "", errors.New("GitHub could not be reached to read " + b.Repo + ": " + err.Error())
	}
	return sha, nil
}

// buildImages builds every image of the deploy at once; the server runs
// as many side by side as its build slots allow. Each build is its own
// step. When one fails the others still finish, so a retry reuses them.
func (r *deployRun) buildImages(ctx context.Context, plans []Plan, server uuid.UUID) error {
	var todo []Plan
	for _, p := range plans {
		if p.Built {
			todo = append(todo, p)
		}
	}
	if len(todo) == 0 {
		return nil
	}
	bg := context.WithoutCancel(ctx)
	r.reportStep(bg, "Building")
	var arch string
	_ = r.e.d.Pool.QueryRow(bg, `select coalesce(arch, '') from servers where id = $1`, server).Scan(&arch)
	// Parts built from the same commit, Dockerfile, target, context and
	// build arguments make the same image: it is built once, by the first,
	// and the others run it (#729).
	var leaders []Plan
	followers := map[uuid.UUID][]Plan{}
	byKey := map[string]uuid.UUID{}
	for _, p := range todo {
		k := r.buildKey(p)
		if lead, ok := byKey[k]; ok {
			followers[lead] = append(followers[lead], p)
			continue
		}
		byKey[k] = p.Service.ID
		leaders = append(leaders, p)
	}
	errs := make([]error, len(leaders))
	var wg sync.WaitGroup
	for i, p := range leaders {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = r.buildOne(ctx, p, server, arch)
			r.shareBuild(bg, p, followers[p.Service.ID], errs[i])
		}()
	}
	wg.Wait()
	r.saveImages(bg)
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// buildKey is what decides a build's image: the commit and how it is built,
// secret build values included (by their hash, never themselves).
func (r *deployRun) buildKey(p Plan) string {
	b, _ := r.image(p.Service.ID)
	g := p.Service.Source.Git
	args := BuildArgs(g.BuildArgs, b.Commit)
	names := make([]string, 0, len(args)+len(g.SecretBuildArgs))
	for k, v := range args {
		names = append(names, "arg "+k+"="+v)
	}
	for _, name := range g.SecretBuildArgs {
		sum := sha256.Sum256([]byte(p.Resolved.Env[name]))
		names = append(names, "secret "+name+"="+hex.EncodeToString(sum[:]))
	}
	slices.Sort(names)
	return strings.Join(append([]string{b.Repo, b.Commit, g.Builder, g.Dockerfile, g.Target, g.Context}, names...), "\x00")
}

// useBuiltImages points each built part's plan, and the deployment's
// snapshot, at the image its build ended with. The plans are made before the
// builds; a part that shares another's build (#729) gets the other's image
// only then, and started under its own planned name it asked the registry
// for an image that was never made (owner's Telema test, 2026-11-30).
func (r *deployRun) useBuiltImages(ctx context.Context, plans []Plan, snaps map[uuid.UUID]ServiceSnapshot) error {
	changed := false
	for i := range plans {
		if !plans[i].Built {
			continue
		}
		b, ok := r.image(plans[i].Service.ID)
		if !ok || b.Image == "" || b.Image == plans[i].Desired.Image {
			continue
		}
		plans[i].Desired.Image = b.Image
		snap := plans[i].Snapshot
		snap.Image, snap.Tag, _ = strings.Cut(b.Image, ":")
		plans[i].Snapshot = snap
		snaps[plans[i].Service.ID] = snap
		changed = true
	}
	if !changed {
		return nil
	}
	raw, err := json.Marshal(snaps)
	if err != nil {
		return err
	}
	_, err = r.e.d.Pool.Exec(ctx, `update deployments set snapshot = $2 where id = $1`, r.d.ID, raw)
	return err
}

// shareBuild gives the parts that build the same image as lead its image,
// once lead's build has ended, each with a step that says so.
func (r *deployRun) shareBuild(bg context.Context, lead Plan, others []Plan, leadErr error) {
	if len(others) == 0 {
		return
	}
	lb, _ := r.image(lead.Service.ID)
	st := r.e.steps
	for _, p := range others {
		key := "build:" + p.Service.ID.String()
		_ = st.Begin(bg, r.d.ID, key)
		_ = st.Running(bg, r.d.ID, key)
		if leadErr != nil || lb.Digest == "" {
			_ = st.Finish(bg, r.d.ID, key, StepFailed, "Not built: it uses the same build as "+lead.Service.Name+", which failed.")
			continue
		}
		b, _ := r.image(p.Service.ID)
		b.Image, b.Digest = lb.Image, lb.Digest
		r.setImage(p.Service.ID, b)
		_ = st.Append(bg, r.d.ID, key, []string{"Built once with " + lead.Service.Name + " (the same commit, Dockerfile and build arguments): " + lb.Image})
		_ = st.Finish(bg, r.d.ID, key, StepSucceeded, "")
	}
}

func (r *deployRun) buildOne(ctx context.Context, p Plan, server uuid.UUID, arch string) error {
	id := p.Service.ID
	key := "build:" + id.String()
	bg := context.WithoutCancel(ctx)
	b, _ := r.image(id)
	if b.Digest != "" {
		// Built for an earlier attempt: used again while the server still has it.
		res, err := r.e.job(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobImage, Service: proto.DesiredService{Image: b.Image}, Timeout: time.Minute})
		if err == nil && res.OK && res.Digest == b.Digest {
			st := r.e.steps
			_ = st.Begin(bg, r.d.ID, key)
			_ = st.Running(bg, r.d.ID, key)
			_ = st.Append(bg, r.d.ID, key, []string{"Using the image built for the earlier attempt: " + b.Image})
			_ = st.Finish(bg, r.d.ID, key, StepSucceeded, "")
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if from := r.req.copyFrom; from != uuid.Nil && from != server {
			return r.copyImage(ctx, key, b, from, server)
		}
		r.log("The image of %s built before is no longer on the server, so it is built again", p.Service.Name)
		b.Digest = ""
		r.setImage(id, b)
	}
	// A server where builds are turned off never builds: say so and where to
	// build instead, before anything is cloned (#780).
	off, name, err := servers.BuildsOffOn(ctx, r.e.d.Pool, server)
	switch {
	case err != nil && ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		// Never build on a guess: a server that may have builds off is not asked to build (#1014).
		return r.failStep(ctx, key, "Stackstead could not check whether builds are turned on for this server, so nothing was built. Nothing was changed; deploy again in a moment. ("+err.Error()+")")
	case off:
		return r.failStep(ctx, key, servers.NoBuildsSentence(name))
	}
	gh := r.e.d.GitHub
	if gh == nil {
		return r.failStep(ctx, key, "GitHub is not connected on this control server, so "+b.Repo+" cannot be built. Connect GitHub in Settings.")
	}
	tok, err := gh.cloneToken(ctx, b.InstallationID, b.Repo)
	switch {
	case errors.Is(err, github.ErrAccessRemoved):
		r.accessLost(bg, b)
		return r.failStep(ctx, key, accessRemoved(b.Repo))
	case err != nil && ctx.Err() != nil:
		return ctx.Err()
	case err != nil:
		return r.failStep(ctx, key, "GitHub could not be reached for access to "+b.Repo+": "+err.Error())
	}
	g := p.Service.Source.Git
	secrets := map[string]string{}
	for _, name := range g.SecretBuildArgs {
		if v, ok := p.Resolved.Env[name]; ok {
			secrets[name] = v
		}
	}
	platform := ""
	if arch != "" {
		platform = "linux/" + arch
	}
	job := proto.BuildJob{RepoURL: strings.TrimRight(gh.Client.Web, "/") + "/" + b.Repo + ".git", Commit: b.Commit, Token: tok, Builder: g.Builder,
		Dockerfile: g.Dockerfile, Target: g.Target, Context: g.Context, Tag: b.Image, Args: BuildArgs(g.BuildArgs, b.Commit), Secrets: secrets, Platform: platform, StepKey: key}
	// Whether it is a preview's build is settled first: a preview's is
	// built only in the preview builder and never pushed anywhere (owner's
	// review of #1409, 1).
	if job.Preview, job.NoCache, err = r.e.previewBuild(ctx, r.d.EnvironmentID, server); errors.Is(err, ErrNoPreviewBuilder) {
		return r.failStep(ctx, key, noPreviewBuilder)
	} else if err != nil {
		return r.failStep(ctx, key, err.Error())
	}
	if job.Preview && b.Commit != r.d.CommitSHA {
		return r.failStep(ctx, key, "This preview builds only commit "+short(r.d.CommitSHA)+", so nothing was built.")
	}
	if job.Preview {
		// An outside pull request's build gets none of the app's build
		// arguments either, only the commit's own (owner's review of #1409, 2).
		outside, err := previewOutside(ctx, r.e.d.Pool, r.d.EnvironmentID)
		if err != nil {
			return r.failStep(ctx, key, err.Error())
		}
		if outside {
			job.Args = BuildArgs(nil, b.Commit)
		}
	}
	if !job.Preview {
		if job.Push, err = r.e.buildPush(ctx, r.d.WorkspaceID, r.d.EnvironmentID, b.Image); err != nil {
			return r.failStep(ctx, key, err.Error())
		}
	}
	// The deploy log says a build is under way and keeps saying so: a build can
	// take minutes, and its own lines are in the Build step (#896).
	began := r.e.d.Now()
	r.log("Building %s from %s on %s. Its progress is in the Build step.", p.Service.Name, short(b.Commit), b.Repo)
	stop := make(chan struct{})
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				r.log("Still building %s (%s so far)", p.Service.Name, minutes(r.e.d.Now().Sub(began).Round(time.Second)))
			}
		}
	}()
	// Each of the build's own steps is said as it starts, once (#925).
	// The helper's message loop only hands the step over: the deploy log is
	// written here, masked as the Build step is, and nothing is said once
	// the build has ended.
	var (
		seen   = map[string]bool{}
		mu     sync.Mutex
		ended  bool
		said   = make(chan string, 64)
		writer = make(chan struct{})
	)
	follow := func(lines []string) {
		mu.Lock()
		defer mu.Unlock()
		for _, l := range lines {
			if n, step, ok := buildStep(l); ok && !ended && !seen[n] {
				seen[n] = true
				select {
				case said <- step:
				default: // far behind: the Build step keeps every line
				}
			}
		}
	}
	go func() {
		defer close(writer)
		for step := range said {
			mask, err := r.e.steps.masker(ctx, r.d.ID, job.StepKey)
			if err != nil {
				continue
			}
			r.log("Building %s: %s", p.Service.Name, mask(step))
		}
	}()
	digest, err := r.e.buildImage(ctx, server, r.d.ID, job, buildTimeout, follow)
	mu.Lock()
	ended = true
	close(said)
	mu.Unlock()
	<-writer
	close(stop)
	if err == nil {
		r.log("Built %s in %s", p.Service.Name, minutes(r.e.d.Now().Sub(began).Round(time.Second)))
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return stepError{key, err.Error()}
	}
	b.Digest = digest
	r.setImage(id, b)
	return nil
}

// copyImage brings a built image from the server that has it, as the
// service's build step.
func (r *deployRun) copyImage(ctx context.Context, key string, b BuiltImage, from, to uuid.UUID) error {
	bg := context.WithoutCancel(ctx)
	st := r.e.steps
	var name string
	_ = r.e.d.Pool.QueryRow(bg, `select name from servers where id = $1`, from).Scan(&name)
	_ = st.Begin(bg, r.d.ID, key)
	_ = st.Running(bg, r.d.ID, key)
	_ = st.Append(bg, r.d.ID, key, []string{"Copying " + b.Image + " (" + b.Digest + ") from " + name + "; only the layers this server lacks are sent"})
	if err := r.e.CopyImage(ctx, b.Digest, b.Image, from, to); err != nil {
		if ctx.Err() != nil {
			_ = st.Finish(bg, r.d.ID, key, StepCancelled, "")
			return ctx.Err()
		}
		msg := "The image could not be copied from " + name + ": " + err.Error()
		_ = st.Finish(bg, r.d.ID, key, StepFailed, msg)
		return stepError{key, msg}
	}
	_ = st.Append(bg, r.d.ID, key, []string{"Copied; the image is the same, " + b.Digest})
	_ = st.Finish(bg, r.d.ID, key, StepSucceeded, "")
	return nil
}

// waitChecks waits, after the builds, for the GitHub checks of each commit
// built: going live waits until they pass. A failed check stops the deploy
// and names it; a newer push ends the wait; an owner or admin can go live
// without it.
func (r *deployRun) waitChecks(ctx context.Context, plans []Plan) error {
	gh := r.e.d.GitHub
	if gh == nil {
		return nil
	}
	var targets []BuiltImage
	seen := map[string]bool{}
	for _, p := range plans {
		b, ok := r.image(p.Service.ID)
		if !ok || !p.Built {
			continue
		}
		if w := p.Service.Source.Git.WaitForChecks; w != nil && !*w {
			continue
		}
		if k := b.Repo + "@" + b.Commit; !seen[k] {
			seen[k] = true
			targets = append(targets, b)
		}
	}
	if len(targets) == 0 {
		return nil
	}
	if prior := r.prior["checks"]; prior == StepSucceeded || prior == StepSkipped {
		r.log("The GitHub checks were settled in the earlier attempt")
		return nil
	}
	bg := context.WithoutCancel(ctx)
	return r.stage(ctx, "checks", func() error {
		const skipped = "Went live without waiting for GitHub checks."
		if (r.d.WaitChecks != nil && !*r.d.WaitChecks) || r.rs.checksSkipped() {
			return skipStep{skipped}
		}
		r.reportStep(bg, "Waiting for GitHub checks")
		slug := ""
		if gh.Slug != nil {
			slug = gh.Slug(bg)
		}
		longest := gh.Wait.Max
		if longest <= 0 {
			longest = github.ChecksMax
		}
		for _, b := range targets {
			sha := short(b.Commit)
			r.log("Waiting for the checks of %s on GitHub. The images are built; they go live only when every check passes.", sha)
			o := gh.Wait
			o.Since, o.Ignore, o.Wake = r.d.CreatedAt, slug, r.rs.wake
			o.Superseded = func() bool { return r.rs.supersededBy() != "" }
			subs := &checkSteps{r: r, ctx: bg, said: map[string]string{}}
			o.Progress = subs.progress
			defer subs.end()
			wctx, cancel := context.WithCancel(ctx)
			go func() {
				select {
				case <-r.rs.skip:
					cancel()
				case <-wctx.Done():
				}
			}()
			got, err := github.WaitChecks(wctx, gh.Client, gh.Tokens, b.InstallationID, b.Repo, b.Commit, o)
			cancel()
			if r.rs.checksSkipped() && ctx.Err() == nil {
				return skipStep{skipped}
			}
			switch {
			case errors.Is(err, github.ErrSuperseded):
				return stopped{"replaced by a newer push (" + r.rs.supersededBy() + ")"}
			case errors.Is(err, github.ErrAccessRemoved):
				r.accessLost(bg, b)
				return stepError{"checks", accessRemoved(b.Repo)}
			case errors.Is(err, github.ErrChecksTimedOut):
				return stepError{"checks", fmt.Sprintf("The checks on %s did not finish within %s, so nothing changed. Deploy again once they finish.", sha, minutes(longest))}
			case err != nil && ctx.Err() != nil:
				return ctx.Err()
			case err != nil:
				return stepError{"checks", "The checks on " + sha + " could not be read: " + err.Error()}
			case got.State == "failed":
				f := got.Failed()[0]
				msg := fmt.Sprintf("The check %s failed on %s, so nothing changed.", f.Name, sha)
				if f.URL != "" {
					msg += " " + f.URL
				}
				return stepError{"checks", msg}
			case got.State == "none":
				r.log("%s has no checks on GitHub", sha)
			default:
				r.log("Every check passed on %s", sha)
			}
		}
		return nil
	})
}

// checkSteps keeps a step for each GitHub check, checks:<name>; a second
// check of the same name is checks:<name> 2.
type checkSteps struct {
	r    *deployRun
	ctx  context.Context
	said map[string]string // state by step key
}

func (c *checkSteps) progress(got github.Checks) {
	st, dep := c.r.e.steps, c.r.d.ID
	seen := map[string]int{}
	for _, i := range got.Items {
		seen[i.Name]++
		key := "checks:" + i.Name
		if n := seen[i.Name]; n > 1 {
			key += fmt.Sprintf(" %d", n)
		}
		if c.said[key] == i.State {
			continue
		}
		if c.said[key] == "" {
			_ = st.Begin(c.ctx, dep, key)
			_ = st.Running(c.ctx, dep, key)
		}
		c.said[key] = i.State
		switch i.State {
		case "passed":
			c.r.log("%s passed", i.Name)
			_ = st.Finish(c.ctx, dep, key, StepSucceeded, "")
		case "failed":
			c.r.log("%s failed", i.Name)
			_ = st.Finish(c.ctx, dep, key, StepFailed, strings.TrimSpace(i.Name+" failed. "+i.URL))
		default:
			c.r.log("%s is running", i.Name)
		}
	}
}

// end stops waiting on checks that are still running.
func (c *checkSteps) end() {
	for key, state := range c.said {
		if state == "pending" {
			_ = c.r.e.steps.Finish(c.ctx, c.r.d.ID, key, StepCancelled, "No longer waited on.")
		}
	}
}

func minutes(d time.Duration) string {
	if m := int(d.Minutes()); m >= 1 {
		return fmt.Sprintf("%d minute%s", m, plural(m, "", "s"))
	}
	return d.String()
}

// What goes back to GitHub. None of it can fail the deploy.

func (r *deployRun) reporter() *github.Reporter {
	gh := r.e.d.GitHub
	if gh == nil {
		return nil
	}
	return &github.Reporter{Client: gh.Client, Tokens: gh.Tokens, Logf: r.e.d.Logf}
}

// serviceChecks are the checks on GitHub of the services built, by service.
func (r *deployRun) serviceChecks(ctx context.Context) map[uuid.UUID]github.ServiceCheck {
	ids := r.builtIDs()
	if len(ids) == 0 || r.d.Trigger == TriggerPreview {
		return nil // a preview says how it went in its own comment (step 4e), not as checks with a re-run button
	}
	if r.names == nil {
		r.names = map[uuid.UUID]string{}
		rows, err := r.e.d.Pool.Query(ctx, `select id, name from services where id = any($1)`, r.d.ServiceIDs)
		if err == nil {
			for rows.Next() {
				var id uuid.UUID
				var name string
				if rows.Scan(&id, &name) == nil {
					r.names[id] = name
				}
			}
			rows.Close()
		}
	}
	details := ""
	if gh := r.e.d.GitHub; gh != nil && gh.DetailsURL != nil {
		details = gh.DetailsURL(r.d.WorkspaceID, r.d.ID)
	}
	out := map[uuid.UUID]github.ServiceCheck{}
	for _, id := range ids {
		b, _ := r.image(id)
		if b.Commit == "" {
			continue
		}
		out[id] = github.ServiceCheck{InstallationID: b.InstallationID, Repo: b.Repo, SHA: b.Commit, Service: r.names[id], DetailsURL: details, ID: b.CheckRunID}
	}
	return out
}

// reportStart adds each built service's check, queued, on its commit.
func (r *deployRun) reportStart(ctx context.Context) {
	rep := r.reporter()
	if rep == nil {
		return
	}
	changed := false
	for id, c := range r.serviceChecks(ctx) {
		if c.ID != 0 {
			continue
		}
		if n := rep.Start(ctx, c); n != 0 {
			b, _ := r.image(id)
			b.CheckRunID = n
			r.setImage(id, b)
			changed = true
		}
	}
	if changed {
		r.saveImages(ctx)
	}
}

func (r *deployRun) reportStep(ctx context.Context, title string) {
	rep := r.reporter()
	if rep == nil {
		return
	}
	for _, c := range r.serviceChecks(ctx) {
		rep.Step(ctx, c, title)
	}
}

func (r *deployRun) reportFinish(ctx context.Context, ok bool, summary string) {
	rep := r.reporter()
	if rep == nil {
		return
	}
	for _, c := range r.serviceChecks(ctx) {
		rep.Finish(ctx, c, ok, variables.MaskValues(r.secret, summary))
	}
}

func (r *deployRun) reportCancel(ctx context.Context, summary string) {
	rep := r.reporter()
	if rep == nil {
		return
	}
	for _, c := range r.serviceChecks(ctx) {
		rep.Cancel(ctx, c, summary)
	}
}

// reportDeployed records on GitHub, once for each repository and commit,
// that the environment now runs it, with its address when it has one.
func (r *deployRun) reportDeployed(ctx context.Context, plans []Plan) {
	rep := r.reporter()
	if rep == nil {
		return
	}
	done := map[string]bool{}
	for _, p := range plans {
		b, ok := r.image(p.Service.ID)
		if !ok || done[b.Repo+"@"+b.Commit] {
			continue
		}
		done[b.Repo+"@"+b.Commit] = true
		live := ""
		if auto, err := r.e.automatic(ctx, r.e.d.Pool, p.Service, p.Service.Settings); err == nil {
			live = auto["PUBLIC_URL"].Value
		}
		rep.Deployed(ctx, b.InstallationID, b.Repo, b.Commit, r.envName, live)
	}
}

// stepName is how a step key reads in a sentence.
func stepName(key string) string {
	if strings.HasPrefix(key, "build:") {
		return "build"
	}
	// The hooks run in a release job but are steps of their own (#1863).
	switch key {
	case "before":
		return "before-release"
	case "after":
		return "after-deploy"
	}
	return key
}

// registerPipelineActions adds deploy.retry, deploy.cancel and
// deploy.skip_checks.
func (e *Engine) registerPipelineActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "deploy.retry", Risk: actions.RiskHigh, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DeploymentID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			old, err := visibleDeployment(ctx, tx, c, in.DeploymentID)
			if err != nil {
				return actions.Result{}, err
			}
			if old.Status != StatusFailed && old.Status != StatusCancelled {
				return actions.Result{}, actions.Invalid("Only a deploy that failed or was cancelled can be retried.")
			}
			// A preview deploys only the commit its preview is at, through the
			// previews engine: an older one is never run again by hand (#1306).
			if old.Trigger == TriggerPreview {
				return actions.Result{}, actions.Invalid("A pull request's preview is deployed again on its next push, never by retrying an older deploy.")
			}
			if e.runOf(old.ID) != nil {
				return actions.Result{}, actions.Invalid("This deploy is still running.")
			}
			// Turn on writes the database's own image and settings only when
			// it runs as Turn on; a retry would make only the live ones
			// pgvector's, so the next deploy would go back to the official
			// image. Turn on is also admin-only, a retry is not (#1453 review).
			if old.Label == labelPGVector {
				return actions.Result{}, actions.Invalid("Press Turn on again to turn on pgvector: a failed Turn on is not retried.")
			}
			// The same part locks every deploy takes (#926, #977), before the
			// checks, so a retry and a deploy of the same part at the same
			// moment cannot both pass: whichever comes second sees the other
			// (#956). The databases the parts would take along are locked
			// too, as a deploy locks them.
			req := Request{WorkspaceID: c.WorkspaceID, GroupID: old.GroupID, ServiceID: old.ServiceID, ServiceIDs: old.ServiceIDs, Trigger: old.Trigger,
				IncludeStaged: old.Trigger == TriggerDashboard, Commit: old.CommitSHA, Branch: old.Branch, Actor: c.Actor, retry: true, retryFrom: old.FailedStep}
			if old.Label == labelLimits || old.Label == labelStarted {
				// Only the database's memory and CPU, as the first attempt (#1034 review).
				req.IncludeStaged, req.limits, req.label = false, &limits{}, old.Label
			}
			parts, err := servicesByID(ctx, tx, c.WorkspaceID, old.ServiceIDs)
			if err != nil {
				return actions.Result{}, err
			}
			more, err := newLinkedDatabases(ctx, tx, c.WorkspaceID, parts)
			if err != nil {
				return actions.Result{}, err
			}
			ids := slices.Clone(old.ServiceIDs)
			for _, s := range more {
				ids = append(ids, s.ID)
			}
			// A deploy from GitHub takes along exactly the new databases the
			// unit waited for on the request (#1878): the one rule both use
			// (waitedDatabases). A deploy of a part that already runs leaves a
			// newly linked database alone, and so does its retry.
			var take []services.Service
			if old.Trigger == TriggerCI && len(more) > 0 {
				on, _, err := RanOn(ctx, tx, c.WorkspaceID, old.ID)
				if err != nil {
					return actions.Result{}, err
				}
				// A unit of ready-made parts only (a part the first deploy starts
				// too) has no built-on record; its batch says it is part of the deploy.
				if on == BuiltOnGitHub || old.BatchID != nil && len(services.BuiltFromGit(parts)) == 0 {
					if take, err = retryWaitedDatabases(ctx, tx, c.WorkspaceID, old, parts); err != nil {
						return actions.Result{}, err
					}
				}
			}
			// A database an earlier retry already took along is one of the
			// deployment's own parts now: never add it a second time (#1878).
			take = slices.DeleteFunc(take, func(s services.Service) bool { return slices.Contains(old.ServiceIDs, s.ID) })
			takeAlong := len(take) > 0
			takeIDs := slices.Clone(old.ServiceIDs)
			for _, s := range take {
				takeIDs = append(takeIDs, s.ID)
			}
			if takeAlong {
				req.ServiceIDs = takeIDs
				req.along = map[uuid.UUID]bool{}
				for _, s := range take {
					req.along[s.ID] = true
				}
			}
			if err := lockParts(ctx, tx, ids); err != nil {
				return actions.Result{}, err
			}
			// A newer deploy waiting on checks or its turn counts too (#956).
			var newer bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from deployments where workspace_id = $1 and id <> $2 and service_ids && $3
				and created_at > $4 and status in ('queued', 'running', 'waiting', 'succeeded'))`, c.WorkspaceID, old.ID, old.ServiceIDs, old.CreatedAt).Scan(&newer); err != nil {
				return actions.Result{}, err
			}
			if newer {
				return actions.Result{}, actions.Invalid("A newer deploy of these services has run since, so retrying this one would go back to older code. Deploy again instead.")
			}
			// Any deploy of these parts still under way, older ones too: a
			// retry never runs beside another deploy of the same part.
			if err := refuseActive(ctx, tx, c.WorkspaceID, ids); err != nil {
				return actions.Result{}, err
			}
			if old.Snapshot != nil {
				var snaps map[uuid.UUID]ServiceSnapshot
				if err := json.Unmarshal(old.Snapshot, &snaps); err != nil {
					return actions.Result{}, err
				}
				switch old.Trigger {
				case TriggerRollback:
					req.rollback = snaps
				case TriggerRefresh:
					// What runs, again, with its variables: nothing staged is
					// taken or lost, as in the attempt before (#2295).
					req.rollback, req.refresh, req.label = snaps, true, old.Label
					for _, s := range parts {
						if img, ok := liveBuild(ctx, tx, s); ok {
							req.images = map[uuid.UUID]BuiltImage{s.ID: img}
							req.Commit = img.Commit
						}
					}
				default:
					req.fixed = snaps
				}
			}
			// Only from failed or cancelled: a second retry at the same moment
			// waits on this row, then finds it queued and is refused.
			tag, err := tx.Exec(ctx, `update deployments set status = 'queued', failed_step = null, reason = null, finished_at = null
				where id = $1 and status in ('failed', 'cancelled')`, old.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if tag.RowsAffected() == 0 {
				return actions.Result{}, actions.Invalid("This deploy is already being retried.")
			}
			if takeAlong {
				if _, err := tx.Exec(ctx, `update deployments set service_ids = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, old.ID, takeIDs); err != nil {
					return actions.Result{}, err
				}
			}
			svcs, _ := servicesByID(ctx, tx, c.WorkspaceID, old.ServiceIDs)
			summary := "Retried the deploy of " + serviceNames(svcs)
			if old.FailedStep != "" {
				summary += " from its " + stepName(old.FailedStep) + " step"
			}
			if takeAlong {
				summary += ", and started " + serviceNames(take) + " first, which never ran before"
			}
			return actions.Result{
				Output:   map[string]any{"deploymentId": old.ID},
				Activity: activityEntry(summary, "deployment", old.ID),
				AfterCommit: func() {
					e.register(old.ID, req)
					e.Start(old.ID)
				},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "deploy.cancel", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DeploymentID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			d, err := visibleDeployment(ctx, tx, c, in.DeploymentID)
			if err != nil {
				return actions.Result{}, err
			}
			reason := "Cancelled by " + c.Actor.Label + "."
			switch d.Status {
			case StatusQueued:
				if _, err := tx.Exec(ctx, `update deployments set status = 'cancelled', reason = $2, finished_at = now() where id = $1 and status = 'queued'`, d.ID, reason); err != nil {
					return actions.Result{}, err
				}
				e.stopRun(d.ID, reason)
			case StatusRunning, StatusWaiting:
				if !e.stopRun(d.ID, reason) {
					return actions.Result{}, actions.Invalid("This deploy has already switched to the new version, so it can no longer be cancelled. Roll back to the version before instead.")
				}
			default:
				return actions.Result{}, actions.Invalid("This deploy has already finished.")
			}
			svcs, _ := servicesByID(ctx, tx, c.WorkspaceID, d.ServiceIDs)
			return actions.Result{Output: map[string]any{"deploymentId": d.ID}, Activity: activityEntry("Cancelled the deploy of "+serviceNames(svcs), "deployment", d.ID)}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "deploy.skip_checks", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DeploymentID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			d, err := visibleDeployment(ctx, tx, c, in.DeploymentID)
			if err != nil {
				return actions.Result{}, err
			}
			if d.CommitSHA == "" {
				return actions.Result{}, actions.Invalid("This deploy does not build from GitHub, so it does not wait for checks.")
			}
			if d.Status != StatusQueued && d.Status != StatusRunning && d.Status != StatusWaiting {
				return actions.Result{}, actions.Invalid("This deploy has already finished.")
			}
			if _, err := tx.Exec(ctx, `update deployments set wait_checks = false where id = $1`, d.ID); err != nil {
				return actions.Result{}, err
			}
			rs := e.runOf(d.ID)
			return actions.Result{
				Output:   map[string]any{"deploymentId": d.ID},
				Activity: activityEntry("Went live without waiting for GitHub checks on "+short(d.CommitSHA), "deployment", d.ID),
				AfterCommit: func() {
					if rs != nil {
						rs.skipChecks()
					}
				},
			}, nil
		},
	})
}

// visibleDeployment is a deployment of the workspace in a project open to
// the person.
func visibleDeployment(ctx context.Context, q pgx.Tx, c actions.Call, id uuid.UUID) (Deployment, error) {
	d, err := Get(ctx, q, c.WorkspaceID, id)
	if err != nil {
		return Deployment{}, err
	}
	if _, err := projects.GetEnvironment(ctx, q, c.Actor, c.WorkspaceID, d.EnvironmentID); err != nil {
		return Deployment{}, err
	}
	return d, nil
}

func servicesByID(ctx context.Context, q pgx.Tx, ws uuid.UUID, ids []uuid.UUID) ([]services.Service, error) {
	var out []services.Service
	for _, id := range ids {
		s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, id)
		if err != nil {
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

// BuildArgs is a part's build arguments with STACKSTEAD_COMMIT, the commit
// being built (#728); one the part sets itself wins.
func BuildArgs(args map[string]string, commit string) map[string]string {
	out := make(map[string]string, len(args)+1)
	if commit != "" {
		out["STACKSTEAD_COMMIT"] = commit
	}
	for k, v := range args {
		out[k] = v
	}
	return out
}

// buildKitStep is a step's first line in BuildKit's plain progress: "#5
// [build 2/4] RUN npm ci", or "[linux/amd64 build 2/4]" with a platform. Its other lines (output, DONE, CACHED) and
// BuildKit's own work ("[internal] load …") have no count.
var buildKitStep = regexp.MustCompile(`^#(\d+) \[(?:(.+?) )?(\d+/\d+)\] (.+)$`)

// buildStep is a build's own step a line starts, by its number in
// BuildKit's progress, in the deploy log's words: "build 2/4, RUN npm ci".
func buildStep(line string) (string, string, bool) {
	m := buildKitStep.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil {
		return "", "", false
	}
	where := m[3]
	if m[2] != "" {
		where = m[2] + " " + m[3]
	}
	return m[1], where + ", " + m[4], true
}

// buildPush says where a build is also pushed: the workspace's registry
// set to take builds, never from a pull request's preview (#1306 review of
// #1393): its code is unreviewed and must not land beside the app's own
// images.
func (e *Engine) buildPush(ctx context.Context, ws, env uuid.UUID, image string) (*proto.RegistryPush, error) {
	if e.d.BuildPush == nil {
		return nil, nil
	}
	var preview bool
	if err := e.d.Pool.QueryRow(ctx, `select pull_request is not null from environments where id = $1`, env).Scan(&preview); err != nil {
		return nil, err
	}
	if preview {
		return nil, nil
	}
	return e.d.BuildPush(ctx, e.d.Pool, ws, image)
}

// previewBuild says whether env's builds are a pull request's preview's,
// built only in the server's preview builder, and whether without the
// build cache: an outside pull request's, or one whose preview row is
// missing (#1306, decision 0019 "Builds"). A preview is refused on a
// server whose helper has no preview builder: it would ignore the mark and
// build with production's cache (owner's review of #1403, 1).
func (e *Engine) previewBuild(ctx context.Context, env, server uuid.UUID) (preview, noCache bool, err error) {
	err = e.d.Pool.QueryRow(ctx, `select e.pull_request is not null,
			e.pull_request is not null and coalesce((select p.copy_outside from previews p where p.environment_id = e.id), true)
		from environments e where e.id = $1`, env).Scan(&preview, &noCache)
	if err == nil && preview && (e.d.PreviewBuilder == nil || !e.d.PreviewBuilder(server)) {
		return preview, noCache, ErrNoPreviewBuilder
	}
	return preview, noCache, err
}

// ErrNoPreviewBuilder is why a preview isn't built on a server whose helper
// has no preview builder; the deploy says noPreviewBuilder.
var ErrNoPreviewBuilder = errors.New("the server's helper has no preview builder")

const noPreviewBuilder = "This server's helper can't build previews apart from the apps, so the preview was not built. Update the helper on this server (Servers, then the server, then Update)."
