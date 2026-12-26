// Tests for the deploy engine against a fake helper: the order of steps,
// failures at each step leaving the current version running, groups, CI
// deploys without staged changes, queuing, masking, rollback, and a restart
// of the control server mid-deploy.
package deploys_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeHelper answers jobs like a helper would. fail[kind] makes that step
// fail; gate[kind] holds that step until the channel is closed.
type fakeHelper struct {
	mu      sync.Mutex
	eng     *deploys.Engine
	steps   []string // job kinds and "desired", in order
	desired []proto.Desired
	jobs    []proto.Job
	fail    map[proto.JobKind]string
	// failFor makes one part's step fail: "name/kind" to the message.
	failFor map[string]string
	output  map[proto.JobKind]string
	detail  map[proto.JobKind]string
	gate    map[proto.JobKind]chan struct{}
	// gateFor holds one part's step: "name/kind" to the channel that lets it go.
	gateFor map[string]chan struct{}
	freed   map[proto.JobKind]int64
	// buildLines is what a build job writes while it runs, and digest the
	// image it makes.
	buildLines []string
	digest     string
	// failCommand makes a release job fail when it runs a command that starts
	// with this word: a hook, not the release step.
	failCommand string
	// desiredErr, when set, is what sending a desired state returns.
	desiredErr error
	// servers is the server each job went to; lacking lists servers that do
	// not have built images (until one is copied there); relays are the
	// copies relayed, from and to.
	servers []uuid.UUID
	lacking map[uuid.UUID]bool
	relays  [][2]uuid.UUID
	window  int // the window Relay gives an image copy (#1110)
	// dbBytes is how big databases say they are when a snapshot is asked for.
	dbBytes int64
	// pgVersion is what a database's version() says (DBQueryAbout).
	pgVersion string
}

// Relay records an image copy relayed between two servers.
func (h *fakeHelper) Relay(from uuid.UUID, _ uint32, to uuid.UUID, _ uint32) (int, func()) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.relays = append(h.relays, [2]uuid.UUID{from, to})
	return h.window, func() {}
}

// jobsTo lists the jobs of a kind sent to a server.
func (h *fakeHelper) jobsTo(server uuid.UUID, kind proto.JobKind) []proto.Job {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []proto.Job
	for i, j := range h.jobs {
		if j.Kind == kind && h.servers[i] == server {
			out = append(out, j)
		}
	}
	return out
}

func newHelper() *fakeHelper {
	return &fakeHelper{lacking: map[uuid.UUID]bool{}, fail: map[proto.JobKind]string{}, failFor: map[string]string{}, output: map[proto.JobKind]string{}, gate: map[proto.JobKind]chan struct{}{}, gateFor: map[string]chan struct{}{}, freed: map[proto.JobKind]int64{}}
}

func (h *fakeHelper) Send(ctx context.Context, server uuid.UUID, typ string, body any) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if err := ctx.Err(); err != nil && typ == proto.TypeJob {
		return err // as the real one does
	}
	switch typ {
	case proto.TypeDesired:
		if h.desiredErr != nil {
			return h.desiredErr
		}
		h.steps = append(h.steps, "desired")
		h.desired = append(h.desired, body.(proto.Desired))
	case proto.TypeJob:
		j := body.(proto.Job)
		h.steps = append(h.steps, string(j.Kind))
		h.jobs = append(h.jobs, j)
		h.servers = append(h.servers, server)
		res := proto.JobResult{ID: j.ID, OK: h.fail[j.Kind] == "", Step: string(j.Kind), Message: h.fail[j.Kind], Output: h.output[j.Kind], Detail: h.detail[j.Kind], FreedBytes: h.freed[j.Kind]}
		if msg := h.failFor[j.Service.Name+"/"+string(j.Kind)]; msg != "" {
			res.OK, res.Message = false, msg
		}
		if h.failCommand != "" && j.Kind == proto.JobRelease && len(j.Service.Command) > 0 && j.Service.Command[0] == h.failCommand {
			res.OK, res.Message = false, "the command exited with code 1"
		}
		var logs []proto.JobLog
		if j.Kind == proto.JobBuild {
			res.Digest = h.digest
			logs = []proto.JobLog{{JobID: j.ID, StepKey: j.Build.StepKey, Started: true}, {JobID: j.ID, StepKey: j.Build.StepKey, Lines: h.buildLines}}
		}
		if j.Kind == proto.JobImage {
			res.Digest = h.digest
			if h.lacking[server] {
				res.OK, res.Digest, res.Message, res.Layers = false, "", "The image is no longer on this server.", []string{"sha256:base"}
			}
		}
		if j.Kind == proto.JobSnapshot && res.OK {
			if h.dbBytes > j.Snapshot.MaxBytes {
				res.OK, res.TooBig, res.SizeBytes = false, true, h.dbBytes
				res.Message = "The database is over the size a snapshot is taken for."
			} else {
				res.Snapshot = &proto.Snapshot{Path: "/var/lib/stackstead/snapshots/" + j.Service.ID + "/" + j.Snapshot.DeploymentID + ".dump",
					Size: 61 << 20, SHA256: strings.Repeat("ab", 32), PGVersion: "18.1", TakenAt: time.Now()}
			}
		}
		if j.Kind == proto.JobDBQuery && j.DBQuery != nil && j.DBQuery.Mode == proto.DBQueryAbout && res.OK {
			res.DBQuery = &proto.DBQueryResult{Version: h.pgVersion}
		}
		if j.Kind == proto.JobImageImport {
			res.Digest = j.Copy.Digest
			delete(h.lacking, server)
		}
		if j.Kind == proto.JobStart {
			res.Containers = []string{proto.ContainerName(j.Service, 1)}
		}
		gate := h.gate[j.Kind]
		if g := h.gateFor[j.Service.Name+"/"+string(j.Kind)]; g != nil {
			gate = g
		}
		go func() {
			if gate != nil {
				<-gate
			}
			for _, l := range logs {
				raw, _ := json.Marshal(l)
				h.eng.HandleMessage(context.Background(), server, proto.Envelope{V: proto.Version, Type: proto.TypeJobLog, Body: raw})
			}
			raw, _ := json.Marshal(res)
			h.eng.HandleMessage(context.Background(), server, proto.Envelope{V: proto.Version, Type: proto.TypeJobResult, Body: raw})
		}()
	}
	return nil
}

func (h *fakeHelper) kinds() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.steps)
}

func (h *fakeHelper) lastDesired() proto.Desired {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.desired[len(h.desired)-1]
}

func newEngine(t *testing.T, f *fixture) (*deploys.Engine, *fakeHelper) {
	t.Helper()
	h := newHelper()
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	return e, h
}

func (f *fixture) deploy(t *testing.T, e *deploys.Engine, req deploys.Request) deploys.Deployment {
	t.Helper()
	req.WorkspaceID = f.ws
	req.Actor = dev
	id, err := e.Deploy(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	d, err := e.Wait(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (f *fixture) group(t *testing.T, release []string, members ...uuid.UUID) uuid.UUID {
	t.Helper()
	g := f.must(t, dev, "group.create", map[string]any{"environmentId": f.env, "name": "booking", "imageRepo": "ghcr.io/org/web"})["id"].(uuid.UUID)
	if release != nil {
		f.must(t, dev, "group.set_release", map[string]any{"groupId": g, "command": release})
	}
	for _, m := range members {
		f.must(t, dev, "service.set_group", map[string]any{"serviceId": m, "groupId": g})
	}
	return g
}

func (f *fixture) svc(t *testing.T) services.Service {
	t.Helper()
	s, err := services.Get(context.Background(), f.pool, dev, f.ws, f.web)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestDeploy_OrderOfSteps(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	g := f.group(t, []string{"php", "artisan", "migrate", "--force"}, f.web)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("status = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	want := []string{"pull", "imageFolders", "release", "start", "health", "desired", "stop"}
	if got := h.kinds(); !slices.Equal(got, want) {
		t.Fatalf("steps = %v, want %v", got, want)
	}
	if s := f.svc(t); s.LiveTag != "v2" || s.Tag != "v2" || s.LiveSettings == nil {
		t.Fatalf("service after deploy = tag %s, live %s", s.Tag, s.LiveTag)
	}
	des := h.lastDesired()
	if len(des.Services) != 1 || des.Services[0].Image != "ghcr.io/org/web:v2" || des.Services[0].Network != "ss-env-"+proto.ShortID(f.env.String(), 12) {
		t.Fatalf("desired = %+v", des.Services)
	}
}

func TestDeploy_ReleaseFailsNothingStarts(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	g := f.group(t, []string{"migrate"}, f.web)
	h.fail[proto.JobRelease] = "the command exited with code 1"
	h.output[proto.JobRelease] = "ERROR: column \"email\" already exists"
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "release" || !strings.Contains(d.Log, `column "email" already exists`) {
		t.Fatalf("deployment = %s at %s; log %q", d.Status, d.FailedStep, d.Log)
	}
	if got := h.kinds(); slices.Contains(got, "start") || slices.Contains(got, "desired") {
		t.Fatalf("steps after a failed release = %v", got)
	}
	if s := f.svc(t); s.LiveTag != "" {
		t.Fatalf("live tag = %q after a failed first deploy", s.LiveTag)
	}
}

func TestDeploy_HealthFailsOldKeepsServing(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	first := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if first.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %s %s", first.Status, first.Reason)
	}
	pushes := len(h.desired)
	h.fail[proto.JobHealth] = "web did not answer on port 3000 within 5m0s"
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "health" || !strings.Contains(d.Reason, "port 3000") {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	if len(h.desired) != pushes {
		t.Fatal("a failed deploy switched traffic")
	}
	if got := h.kinds(); got[len(got)-1] != "stop" {
		t.Fatalf("the new copies were not stopped after the failure: %v", got)
	}
	if s := f.svc(t); s.LiveTag != "v1" {
		t.Fatalf("live tag = %s, want v1 still", s.LiveTag)
	}
}

// A deployment says where its image came from: a registry, or a build of a
// commit. Rollback and history read it back.
func TestDeploy_RecordsItsSource(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v3", Trigger: deploys.TriggerDashboard})
	if d.Source != services.SourceRegistry || d.CommitSHA != "" {
		t.Fatalf("an image deploy recorded source %q, commit %q; want registry and no commit", d.Source, d.CommitSHA)
	}
	const sha = "4f1c2a9d0b6e8a7c5d3f1b2a4c6e8d0f1a3b5c7d"
	id, err := deploys.Create(ctx, f.pool, deploys.Deployment{WorkspaceID: f.ws, EnvironmentID: f.env, ServiceID: &f.web, ServiceIDs: []uuid.UUID{f.web},
		Trigger: deploys.TriggerDashboard, Tag: "4f1c2a9", StartedBy: "push", Source: services.SourceGit, CommitSHA: sha})
	if err != nil {
		t.Fatal(err)
	}
	got, err := deploys.Get(ctx, f.pool, f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Source != services.SourceGit || got.CommitSHA != sha {
		t.Fatalf("a build recorded source %q, commit %q; want git and %s", got.Source, got.CommitSHA, sha)
	}
}

func TestDeploy_GroupMovesAllToSameTag(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	worker := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "worker", "image": "ghcr.io/org/web", "tag": "v1", "settings": map[string]any{"command": []string{"php", "artisan", "queue:work"}}})["id"].(uuid.UUID)
	g := f.group(t, nil, f.web, worker)
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v3", Trigger: deploys.TriggerCI})
	if d.Status != deploys.StatusSucceeded || len(d.ServiceIDs) != 2 {
		t.Fatalf("deployment = %s, %d services", d.Status, len(d.ServiceIDs))
	}
	for _, id := range []uuid.UUID{f.web, worker} {
		s, _ := services.Get(context.Background(), f.pool, dev, f.ws, id)
		if s.LiveTag != "v3" {
			t.Fatalf("%s live tag = %s, want v3", s.Name, s.LiveTag)
		}
	}
}

// A deploy aimed at one service of a deploy group deploys the whole group,
// with its release step, so its services never run different versions (#123).
func TestDeploy_ServiceInGroupDeploysTheGroup(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	worker := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "worker", "image": "ghcr.io/org/web", "tag": "v1", "settings": map[string]any{"command": []string{"php", "artisan", "queue:work"}}})["id"].(uuid.UUID)
	g := f.group(t, nil, f.web, worker)
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v3", Trigger: deploys.TriggerCI})
	if d.Status != deploys.StatusSucceeded || len(d.ServiceIDs) != 2 || d.GroupID == nil || *d.GroupID != g {
		t.Fatalf("deployment = %s, %d services, group %v", d.Status, len(d.ServiceIDs), d.GroupID)
	}
	for _, id := range []uuid.UUID{f.web, worker} {
		s, _ := services.Get(context.Background(), f.pool, dev, f.ws, id)
		if s.LiveTag != "v3" {
			t.Fatalf("%s live tag = %s, want v3", s.Name, s.LiveTag)
		}
	}
}

// The stop after the switch names the switch's desired revision, so the
// helper stops old copies only once the web proxy points at the new ones.
func TestDeploy_StopWaitsForTheSwitchRevision(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy = %s %s", d.Status, d.Reason)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	var stop *proto.Job
	for i := range h.jobs {
		if h.jobs[i].Kind == proto.JobStop {
			stop = &h.jobs[i]
		}
	}
	if stop == nil {
		t.Fatalf("no stop job: %v", h.steps)
	}
	switchRev := h.desired[len(h.desired)-1].Revision
	if stop.AfterRevision == 0 || stop.AfterRevision != switchRev {
		t.Fatalf("stop waits for revision %d, the switch sent %d", stop.AfterRevision, switchRev)
	}
}

func TestDeploy_CIDoesNotIncludeStaged(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "MODE", "value": "staged-only"})
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": f.web, "settings": map[string]any{"replicas": 3}})
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerCI, Source: "https://github.com/org/web/actions/runs/4512"})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("CI deploy = %s %s", d.Status, d.Reason)
	}
	ds := h.lastDesired().Services[0]
	if ds.Image != "ghcr.io/org/web:v2" || ds.Env["MODE"] != "" || ds.Replicas != 1 {
		t.Fatalf("CI deploy took staged changes: image %s, MODE %q, replicas %d", ds.Image, ds.Env["MODE"], ds.Replicas)
	}
	trig, _ := deploys.Triggers(context.Background(), f.pool, f.ws, nil, &f.web, 10)
	if len(trig) == 0 || !strings.Contains(trig[0].Reason, "2 staged changes were not included") || !strings.Contains(trig[0].Reason, "runs/4512") {
		t.Fatalf("trigger log = %+v", trig)
	}
	if s := f.svc(t); s.Tag != "v2" || s.LiveTag != "v2" || s.Settings.Replicas != 3 {
		t.Fatalf("after CI: tag %s live %s replicas(next) %d", s.Tag, s.LiveTag, s.Settings.Replicas)
	}
}

// A deploy from the registry while another of the same part runs waits its
// turn, so a new image is never dropped (decision 0012).
func TestDeploy_SecondDeployQueued(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	h.gate[proto.JobStart] = make(chan struct{})
	ctx := context.Background()
	first, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool { return slices.Contains(h.kinds(), "start") })
	second, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerRegistry})
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, func() bool {
		trig, _ := deploys.Triggers(ctx, f.pool, f.ws, nil, &f.web, 10)
		return len(trig) > 0 && trig[0].Outcome == deploys.OutcomeQueued
	})
	if d, _ := deploys.Get(ctx, f.pool, f.ws, second); d.Status != deploys.StatusQueued {
		t.Fatalf("second deploy = %s, want queued", d.Status)
	}
	close(h.gate[proto.JobStart])
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d1, _ := e.Wait(wctx, first)
	d2, _ := e.Wait(wctx, second)
	if d1.Status != deploys.StatusSucceeded || d2.Status != deploys.StatusSucceeded || !d2.StartedAt.After(*d1.FinishedAt) && !d2.StartedAt.Equal(*d1.FinishedAt) {
		t.Fatalf("first %s, second %s (the second must start after the first ends)", d1.Status, d2.Status)
	}
}

func TestDeploy_LogMasksSecrets(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "DB_PASSWORD", "value": "pa55-w0rd-xyz", "secret": true})
	g := f.group(t, []string{"env"}, f.web)
	h.output[proto.JobRelease] = "PATH=/usr/bin\nDB_PASSWORD=pa55-w0rd-xyz\n"
	d := f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if strings.Contains(d.Log, "pa55-w0rd-xyz") || !strings.Contains(d.Log, "DB_PASSWORD=••••") {
		t.Fatalf("log = %q", d.Log)
	}
	if strings.Contains(string(d.Snapshot), "pa55-w0rd-xyz") {
		t.Fatal("the snapshot has the secret")
	}
}

func TestRollback_RedeploysSnapshot(t *testing.T) {
	inZone(t, time.FixedZone("WAT", 3600)) // the database hands times back in the server's zone (#1806)
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	v1 := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": f.web, "settings": map[string]any{"port": 9000}})
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	out := f.must(t, dev, "deploy.rollback", map[string]any{"deploymentId": v1.ID})
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	d, err := e.Wait(wctx, out["deploymentId"].(uuid.UUID))
	if err != nil || d.Status != deploys.StatusSucceeded || d.Trigger != deploys.TriggerRollback {
		t.Fatalf("rollback = %+v %v", d, err)
	}
	if ds := h.lastDesired().Services[0]; ds.Image != "ghcr.io/org/web:v1" {
		t.Fatalf("rolled back to %s", ds.Image)
	}
	if s := f.svc(t); s.LiveTag != "v1" || s.LiveSettings.Port != 3000 {
		t.Fatalf("after rollback: live %s port %d", s.LiveTag, s.LiveSettings.Port)
	}
	acts, _ := activity.List(ctx, f.pool, f.ws, activity.Filter{})
	if !slices.ContainsFunc(acts, func(a activity.Row) bool {
		return strings.HasPrefix(a.Summary, "Rolled back web to v1") && strings.Contains(a.Summary, "Database changes were not undone") &&
			strings.Contains(a.Summary, "(deployment of "+v1.CreatedAt.UTC().Format("2 Jan 15:04")+" UTC)")
	}) {
		t.Fatal("rollback is not in Activity with its warning")
	}
}

func TestRestartMarksRunningFailed(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id, _ := deploys.Create(ctx, f.pool, deploys.Deployment{WorkspaceID: f.ws, EnvironmentID: f.env, ServiceID: &f.web, Trigger: deploys.TriggerCI, Tag: "v9"})
	_ = deploys.SetStatus(ctx, f.pool, f.ws, id, deploys.StatusRunning, "", "")
	newEngine(t, f) // the control server starts again
	d, _ := deploys.Get(ctx, f.pool, f.ws, id)
	if d.Status != deploys.StatusFailed || d.Reason != "The control server restarted during this deploy; nothing changed." {
		t.Fatalf("interrupted deploy = %s %q", d.Status, d.Reason)
	}
}

func TestChecks_MissingRequiredVariable(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.must(t, dev, "service.set_required_vars", map[string]any{"serviceId": f.web, "names": []string{"APP_KEY", "SMTP_HOST", "PORT"}})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "PORT", "value": "3000"})
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "checks" || !strings.Contains(d.Reason, "APP_KEY, SMTP_HOST") {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	if len(h.kinds()) != 0 {
		t.Fatalf("a deploy that failed its checks reached the server: %v", h.kinds())
	}
	problems, err := e.Check(context.Background(), deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &f.web, IncludeStaged: true})
	if err != nil || len(problems) != 1 || problems[0].ToDo == "" || problems[0].Matters == "" {
		t.Fatalf("Check = %+v %v", problems, err)
	}
}

// #1188: a variable whose required reference resolves to empty holds the
// deploy before anything starts, naming it; Telema's first deploy went ahead
// and failed at start instead.
func TestChecks_UnfilledReferenceHoldsTheDeploy(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "S3_ENDPOINT", "value": "${S3_ENDPOINT:?S3_ENDPOINT is required}", "expand": true})
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "checks" || !strings.Contains(d.Reason, "S3_ENDPOINT") {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	if len(h.kinds()) != 0 {
		t.Fatalf("a deploy that failed its checks reached the server: %v", h.kinds())
	}
}

func TestDeploy_ServerNotConnected(t *testing.T) {
	f := setup(t)
	h := newHelper()
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: offline{}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || !strings.Contains(d.Reason, "main-01 is not connected") {
		t.Fatalf("deploy to an offline server = %s: %q", d.Status, d.Reason)
	}
}

type offline struct{}

func (offline) Send(context.Context, uuid.UUID, string, any) error {
	return errors.New("the server is not connected")
}

func waitUntil(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 5 s")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestDesired_ControlMachineHasDashboardRoute(t *testing.T) {
	f := setup(t)
	h := newHelper()
	var server uuid.UUID
	_ = f.pool.QueryRow(context.Background(), `select server_id from environments where id = $1`, f.env).Scan(&server)
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Dashboard: func(id uuid.UUID) (string, []string) {
			if id == server {
				return "127.0.0.1:8080", []string{"2-29-115-157.sslip.io"}
			}
			return "", nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	if err := e.PushDesired(context.Background(), server, nil); err != nil {
		t.Fatal(err)
	}
	p := h.lastDesired().Proxy
	if p.DashboardUpstream != "127.0.0.1:8080" || len(p.DashboardHosts) != 1 {
		t.Fatalf("proxy = %+v", p)
	}
}

// When the switch does not reach the server, nothing old is stopped, the
// deploy fails at the switch, and the current version stays live (#135).
func TestDeploy_SwitchThatFailsStopsNothingOld(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %s %s", d.Status, d.Reason)
	}
	h.mu.Lock()
	h.desiredErr = errors.New("server is not connected")
	jobsBefore := len(h.jobs)
	h.mu.Unlock()
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "switch" {
		t.Fatalf("deployment = %s at %q: %s", d.Status, d.FailedStep, d.Reason)
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	var started []string
	for _, j := range h.jobs[jobsBefore:] {
		switch j.Kind {
		case proto.JobStart:
			started = append(started, proto.ContainerName(j.Service, 1))
		case proto.JobStop:
			if j.AfterRevision != 0 || !slices.Equal(j.Old, started) {
				t.Fatalf("a stop job for %v (after revision %d): only the new copies %v may stop", j.Old, j.AfterRevision, started)
			}
		}
	}
	if s := f.svc(t); s.LiveTag != "v1" {
		t.Fatalf("live tag = %q, want v1 still", s.LiveTag)
	}
}

// A service runs what was deployed, nothing else: a shared variable that
// went live with another service's deploy reaches it only with its own
// deploy, and until then shows as a change waiting for it (#133).
func TestDesired_ServicesRunWhatWasDeployed(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	api := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "api", "image": "ghcr.io/org/api", "tag": "v1", "settings": map[string]any{"port": 3000}})["id"].(uuid.UUID)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "MODE", "value": "slow"})
	for _, id := range []uuid.UUID{f.web, api} {
		if d := f.deploy(t, e, deploys.Request{ServiceID: &id, Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
			t.Fatalf("first deploy = %s %s", d.Status, d.Reason)
		}
	}
	web := func() proto.DesiredService {
		for _, s := range h.lastDesired().Services {
			if s.ID == f.web.String() {
				return s
			}
		}
		t.Fatal("web is not in the desired state")
		return proto.DesiredService{}
	}
	deployed := proto.SpecHash(web())

	// The shared value changes and goes live with api's deploy only.
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "MODE", "value": "fast"})
	if d := f.deploy(t, e, deploys.Request{ServiceID: &api, Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("api deploy = %s %s", d.Status, d.Reason)
	}
	if err := e.PushDesired(ctx, f.serverID(t), nil); err != nil {
		t.Fatal(err)
	}
	if got := web(); proto.SpecHash(got) != deployed || got.Env["MODE"] != "slow" {
		t.Fatalf("web changed without a deploy: MODE=%q", got.Env["MODE"])
	}
	waiting, err := e.Waiting(ctx, f.ws, f.env)
	if err != nil {
		t.Fatal(err)
	}
	if len(waiting) != 1 || waiting[0].ServiceID == nil || *waiting[0].ServiceID != f.web || waiting[0].Kind != deploys.KindWaiting || waiting[0].Target != "MODE" {
		t.Fatalf("waiting = %+v, want one change for web naming MODE", waiting)
	}

	// web's own deploy brings it in.
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("web deploy = %s %s", d.Status, d.Reason)
	}
	if got := web(); got.Env["MODE"] != "fast" {
		t.Fatalf("after web's deploy, MODE=%q", got.Env["MODE"])
	}
	if waiting, _ := e.Waiting(ctx, f.ws, f.env); len(waiting) != 0 {
		t.Fatalf("after web's deploy, waiting = %+v", waiting)
	}
}

func (f *fixture) serverID(t *testing.T) uuid.UUID {
	t.Helper()
	var server uuid.UUID
	if err := f.pool.QueryRow(context.Background(), `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	return server
}

// watcher records how deploys end, as the alert rules hear it.
type watcher struct {
	mu        sync.Mutex
	failed    []string    // step: reason
	failedFor []uuid.UUID // the part each per-part failure was told about
	// app is the app's one alert (AppDeployFailed): step: reason, and the
	// part it was held by. It is kept apart from the per-part ones, so a test
	// can tell which kind was raised (#1862).
	app       []string
	appFor    []uuid.UUID
	succeeded int
}

func (w *watcher) DeployFailed(_ context.Context, _, svc, _ uuid.UUID, step, reason string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.failed = append(w.failed, step+": "+reason)
	w.failedFor = append(w.failedFor, svc)
}

func (w *watcher) AppDeployFailed(_ context.Context, _, svc, _ uuid.UUID, step, reason string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.app = append(w.app, step+": "+reason)
	w.appFor = append(w.appFor, svc)
}

func (w *watcher) DeploySucceeded(context.Context, uuid.UUID, uuid.UUID) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.succeeded++
}

func (w *watcher) RunFinished(context.Context, uuid.UUID, uuid.UUID, string, int, time.Time) {}

func TestDeploy_WatcherHearsHowItEnded(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	w := &watcher{}
	e.Watch(w)
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %s", d.Status)
	}
	h.fail[proto.JobHealth] = "web did not answer on port 3000 within 5m0s"
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.succeeded != 1 || len(w.failed) != 1 || !strings.Contains(w.failed[0], "port 3000") {
		t.Fatalf("succeeded %d, failed %v", w.succeeded, w.failed)
	}
}

// #1196: an app part whose own variable refers to an address that is empty
// here is held at checks, naming it, not started with no address. A shared
// one, which the part may not read, only warns (as #1188).
func TestChecks_EmptyAddressHoldsTheDeploy(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "AUTH_URL", "value": "${STACKSTEAD_URL_NOT_A_PART}", "expand": true})
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("a shared empty address held the deploy: %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	before := len(h.kinds())
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "API_URL", "value": "${STACKSTEAD_URL_NOT_A_PART}/v1", "expand": true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "OPTIONAL_URL", "value": "${PUBLIC_URL:-}", "expand": true})
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "checks" || !strings.Contains(d.Reason, "no address in API_URL") || strings.Contains(d.Reason, "OPTIONAL_URL") {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	if len(h.kinds()) != before {
		t.Fatalf("a deploy that failed its checks reached the server: %v", h.kinds())
	}
}

// #1216, review of #1221: a shared ${PUBLIC_URL} that is empty for a part
// (no address of its own, no app in its deploy group to take one from) only
// warns, naming PUBLIC_URL: the part may not read it. A part's own value
// that needs it holds, naming PUBLIC_URL, and so does its own
// ${NAME:?} that reads such a shared value.
func TestChecks_NoAppAddress(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "BETTER_AUTH_URL", "value": "${PUBLIC_URL}/auth", "expand": true})
	req := deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}
	ps, err := e.Check(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || !ps[0].Warning || !strings.Contains(ps[0].What, "no app address (PUBLIC_URL) for BETTER_AUTH_URL") {
		t.Fatalf("checks = %+v, want one warning naming PUBLIC_URL", ps)
	}
	if d := f.deploy(t, e, req); d.Status != deploys.StatusSucceeded {
		t.Fatalf("a shared value needing the app's address held the deploy: %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	// A part the value is not limited to (a cron made with New service
	// beside an app made by Add an app) does not read it: no word at all.
	cron := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "cron", "image": "busybox", "tag": "1"})["id"].(uuid.UUID)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "SITE_URL", "value": "${PUBLIC_URL}", "expand": true, "limitedTo": []uuid.UUID{f.web}})
	if ps, err := e.Check(context.Background(), deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &cron, Tag: "1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); err != nil || slices.ContainsFunc(ps, func(p deploys.Problem) bool { return strings.Contains(p.What, "SITE_URL") }) {
		t.Fatalf("cron checks = %+v, %v; want nothing about SITE_URL", ps, err)
	}
	before := len(h.kinds())
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "LINKS", "value": "${PUBLIC_URL}/l", "expand": true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "BETTER_AUTH_URL", "value": "${BETTER_AUTH_URL:?needs the address}", "expand": true})
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed || d.FailedStep != "checks" || !strings.Contains(d.Reason, "no app address (PUBLIC_URL) for BETTER_AUTH_URL, LINKS") {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	if len(h.kinds()) != before {
		t.Fatalf("a deploy that failed its checks reached the server: %v", h.kinds())
	}
}

// #1692: an address read inside a default that is used is named too, and only
// while the value comes out empty.
func TestChecks_NoAppAddressInsideADefault(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "APP_URL", "value": "${SITE_URL:-${PUBLIC_URL}}", "expand": true})
	req := deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}
	ps, err := e.Check(context.Background(), req)
	if err != nil || len(ps) != 1 || ps[0].Warning || !strings.Contains(ps[0].What, "no app address (PUBLIC_URL) for APP_URL") {
		t.Fatalf("checks = %+v, %v; want the deploy held, naming PUBLIC_URL", ps, err)
	}
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "SITE_URL", "value": "https://shop.example.com"})
	if ps, err := e.Check(context.Background(), req); err != nil || len(ps) != 0 {
		t.Fatalf("with SITE_URL set: checks = %+v, %v; want none", ps, err)
	}
}

// #1236: a setting an imported Compose file writes with a variable is read
// from the environment's variables at each deploy: setting the variable
// changes the part's memory limit, and a value that can't be read holds the
// deploy. A limit changed by hand is no longer read from the variable.
func TestDeploy_TypedSettingFollowsItsVariable(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	video := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "worker-video", "image": "ghcr.io/org/worker", "tag": "v1",
		"settings": map[string]any{"memoryBytes": 3 << 30, "fromVars": map[string]string{"memoryBytes": "${VIDEO_WORKER_MEMORY:-3g}"}}})["id"].(uuid.UUID)
	memory := func() int64 {
		for _, s := range h.lastDesired().Services {
			if s.ID == video.String() {
				return s.MemoryBytes
			}
		}
		t.Fatal("worker-video is not in the desired state")
		return 0
	}
	deploy := func() deploys.Deployment {
		return f.deploy(t, e, deploys.Request{ServiceID: &video, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	}
	if d := deploy(); d.Status != deploys.StatusSucceeded || memory() != 3<<30 {
		t.Fatalf("with nothing set: %s %s, memory %d, want 3 GiB", d.Status, d.Reason, memory())
	}
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "VIDEO_WORKER_MEMORY", "value": "6g"})
	if d := deploy(); d.Status != deploys.StatusSucceeded || memory() != 6<<30 {
		t.Fatalf("with VIDEO_WORKER_MEMORY=6g: %s %s, memory %d, want 6 GiB", d.Status, d.Reason, memory())
	}
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "VIDEO_WORKER_MEMORY", "value": "lots"})
	if d := deploy(); d.Status != deploys.StatusFailed || d.FailedStep != "checks" || !strings.Contains(d.Reason, `memory limit is written as ${VIDEO_WORKER_MEMORY:-3g}, which gives "lots"`) {
		t.Fatalf("with VIDEO_WORKER_MEMORY=lots: %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	} else if strings.Contains(d.Reason, "..") {
		t.Fatalf("a double period in the reason: %q", d.Reason) // #1238
	}
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": video, "settings": map[string]any{"memoryBytes": 2 << 30}})
	if d := deploy(); d.Status != deploys.StatusSucceeded || memory() != 2<<30 {
		t.Fatalf("after a limit set by hand: %s %s, memory %d, want 2 GiB", d.Status, d.Reason, memory())
	}
}

// #1242: a shared value whose required reference is limited to other parts
// only warns on a part it is limited away from (it may not read it), and a
// shared ${PUBLIC_URL:?...} on a part with no address only warns too.
// A shared value that also asks for a value missing outright still holds,
// even when it refers to the address or to a value limited away (#1242).
func TestChecks_SharedValueMissingMoreStillHolds(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	cron := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "cron", "image": "busybox", "tag": "1"})["id"].(uuid.UUID)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "BETTER_AUTH_URL", "value": "https://shop.example", "limitedTo": []uuid.UUID{f.web}})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "SIGNED", "value": "${PUBLIC_URL:?}/${SIGNING_KEY:?}", "expand": true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "CALLBACK", "value": "${BETTER_AUTH_URL:?}/${SIGNING_KEY:?}", "expand": true})
	req := deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &cron, Tag: "1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}
	ps, err := e.Check(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	held := ""
	for _, p := range ps {
		if !p.Warning {
			held += p.What + "\n"
		}
	}
	for _, want := range []string{"SIGNED", "CALLBACK"} {
		if !strings.Contains(held, want) {
			t.Errorf("%s is not held; held: %q, all: %+v", want, held, ps)
		}
	}
}

func TestChecks_SharedRequiredReferenceOnlyWarns(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	cron := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "cron", "image": "busybox", "tag": "1"})["id"].(uuid.UUID)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "BETTER_AUTH_URL", "value": "https://shop.example", "limitedTo": []uuid.UUID{f.web}})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "CALLBACK", "value": "${BETTER_AUTH_URL:?}/cb", "expand": true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "SITE", "value": "${PUBLIC_URL:?needs the address}", "expand": true})
	// A bare ${OPTIONAL_PATH} never holds on its own, so it changes nothing.
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "PATHED", "value": "${BETTER_AUTH_URL:?}/${OPTIONAL_PATH}", "expand": true})
	req := deploys.Request{WorkspaceID: f.ws, Actor: dev, ServiceID: &cron, Tag: "1", Trigger: deploys.TriggerDashboard, IncludeStaged: true}
	ps, err := e.Check(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if !p.Warning {
			t.Errorf("held: %+v", p)
		}
	}
	all := fmt.Sprintf("%+v", ps)
	for _, want := range []string{"CALLBACK", "SITE", "PATHED"} {
		if !strings.Contains(all, want) {
			t.Errorf("no word about %s in %s", want, all)
		}
	}
	if d := f.deploy(t, e, req); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
}

// #1427: a command an imported Compose file writes with variables is filled
// in from the environment's variables at each deploy, $$ becoming $; a
// required one with no value holds the deploy at its checks with Compose's
// own words, and a secret's value is never in what the deploy says.
func TestDeploy_CommandFollowsItsVariables(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	redis := f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "cache", "image": "redis", "tag": "8",
		"settings": map[string]any{"fillCommand": true, "command": []string{"redis-server", "--maxmemory", "${REDIS_MAXMEMORY:-512mb}", "--requirepass", "${REDIS_PASSWORD:?set a password}", "--dir", "$$HOME"}}})["id"].(uuid.UUID)
	command := func() []string {
		for _, s := range h.lastDesired().Services {
			if s.ID == redis.String() {
				return s.Command
			}
		}
		t.Fatal("cache is not in the desired state")
		return nil
	}
	deploy := func() deploys.Deployment {
		return f.deploy(t, e, deploys.Request{ServiceID: &redis, Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	}
	if d := deploy(); d.Status != deploys.StatusFailed || d.FailedStep != "checks" || !strings.Contains(d.Reason, "required variable REDIS_PASSWORD is missing a value: set a password") {
		t.Fatalf("with no password: %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	const secret = "s3cret-redis-pass"
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "REDIS_PASSWORD", "value": secret, "secret": true})
	d := deploy()
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("with a password: %s %s", d.Status, d.Reason)
	}
	if want := []string{"redis-server", "--maxmemory", "512mb", "--requirepass", secret, "--dir", "$HOME"}; !slices.Equal(command(), want) {
		t.Fatalf("command = %q, want %q", command(), want)
	}
	if strings.Contains(d.Reason+d.Log, secret) {
		t.Errorf("the deploy says the secret: %q %q", d.Reason, d.Log)
	}
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "REDIS_MAXMEMORY", "value": "2gb"})
	if d := deploy(); d.Status != deploys.StatusSucceeded || command()[2] != "2gb" {
		t.Fatalf("with REDIS_MAXMEMORY=2gb: %s %s, command %q", d.Status, d.Reason, command())
	}
	// Written by hand, it runs as written.
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": redis, "settings": map[string]any{"command": []string{"redis-server", "--save", "${NOT_FILLED}"}}})
	if d := deploy(); d.Status != deploys.StatusSucceeded || !slices.Equal(command(), []string{"redis-server", "--save", "${NOT_FILLED}"}) {
		t.Fatalf("after a command set by hand: %s %s, command %q", d.Status, d.Reason, command())
	}
}
