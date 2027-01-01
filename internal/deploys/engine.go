// The deploy engine: it takes a service or deploy group to a new version in a
// fixed order (pre-deploy checks, pull, release step, start, health checks,
// switch, stop the old copies), one deploy per service at a time. A failure
// at any step leaves the current version running and says which step failed
// and why. Every line it logs is masked.
package deploys

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/selfupdate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// InterruptedReason is given to deploys cut short by a control server restart.
const InterruptedReason = "The control server restarted during this deploy; nothing changed."

// Sender delivers messages to helpers (fleet.Hub).
type Sender interface {
	Send(ctx context.Context, serverID uuid.UUID, typ string, body any) error
}

// Problem is a setup mistake found before a deploy changes anything.
type Problem struct {
	What    string `json:"what"`
	Matters string `json:"matters"`
	ToDo    string `json:"todo"`
	// Warning problems are shown and logged but do not stop the deploy.
	Warning bool `json:"warning,omitempty"`
	// Part is the name of the part the problem is about, so the dashboard
	// heads each card with its own part and not with the deploy group's
	// first one (#1906). Empty when the problem is about the whole deploy.
	Part string `json:"part,omitempty"`
	// Code names a problem the dashboard words itself: CodeFirstOnGitHub.
	Code string `json:"code,omitempty"`
}

// CodeFirstOnGitHub is Problem.Code of a part whose app builds on GitHub and
// that GitHub has never built (#1906): its first deploy comes from GitHub,
// so the dashboard's deploy button is not the way forward.
const CodeFirstOnGitHub = "first_deploy_on_github"

// Check looks for problems in a deploy before it starts.
type Check func(ctx context.Context, q db.Querier, plan Plan) []Problem

// Plan is what one service will run after the deploy.
type Plan struct {
	Service  services.Service
	Desired  proto.DesiredService
	Snapshot ServiceSnapshot
	Resolved variables.Resolved
	ServerID uuid.UUID
	// Built is true when the image is built from Git for this deploy: it is
	// on the server once built, never pulled from a registry.
	Built bool
	// FirstOnGitHub is the branch whose push (or a run of the workflow)
	// makes GitHub build and deploy this part for the first time (#1906). It
	// is set for a part of an app built on GitHub that has never run: there
	// is no image yet in any registry, so the registry is not asked, and a
	// deploy from the dashboard has nothing to start. A deploy the workflow
	// asked for names its images and never sets it.
	FirstOnGitHub string
	// FirstFailed says GitHub built the part for FirstOnGitHub, but the
	// deploy of that image failed (#1915): the image exists, so the card
	// points at trying that deploy again, not at GitHub.
	FirstFailed bool
	// Unreadable says each setting written with a variable (an imported
	// Compose file's shm_size: ${SHM:-1g}) whose value at this deploy cannot
	// be read; the deploy is held on them (#1236).
	Unreadable []string
	// Reads is the variable set the deploy reads: staged (Next) or what
	// runs now (Live).
	Reads variables.Which
}

// EngineDeps are what the engine needs. Every hook is optional.
type EngineDeps struct {
	Pool *pgxpool.Pool
	Box  *secrets.Box
	Hub  Sender
	// PreviewWalls says whether a server's helper closes previews off
	// (proto.HelperCaps.PreviewWalls); a preview runs nowhere else. Nil:
	// no server does.
	PreviewWalls func(server uuid.UUID) bool
	// PreviewBuilder says whether a server's helper builds previews only in
	// its preview builder (proto.HelperCaps.PreviewBuilder); a preview is
	// built nowhere else. Nil: no server does.
	PreviewBuilder func(server uuid.UUID) bool
	// PGVector says whether a server's helper makes pgvector's extension
	// and reads a database's version() (proto.HelperCaps.PGVector, #1453).
	// Nil: no server does.
	PGVector func(server uuid.UUID) bool
	// ControlMachine says whether a server is the machine the control
	// server itself runs on: a deploy there takes an instance admin's word
	// first (servers.control_apps, #1448). Nil: no server is.
	ControlMachine func(server uuid.UUID) bool
	Now            func() time.Time
	Logf           func(string, ...any)
	// Checks are more pre-deploy checks (image, platform, domains...).
	Checks []Check
	// Automatic gives a service's automatic variables (database URLs, PUBLIC_URL).
	Automatic func(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error)
	// PanelURL is the address people open the dashboard at, read at each
	// deploy so a change of it reaches the parts at their next one. Every
	// app part gets it as STACKSTEAD_PANEL_URL (#1689); nil gives none.
	PanelURL func() string
	// Archive gives where a database that keeps every change sends each
	// timeline it spools from a server (backups.Deps.ArchiveFor), and false
	// when it does not; nil sends none.
	Archive func(ctx context.Context, q db.Querier, serverID uuid.UUID, s services.Service) ([]proto.Archive, bool)
	// Moment names a moment of a database that keeps every change before a
	// release step (backups.Deps.NameMoment, Phase 9 point-in-time task 4),
	// waiting until it is safely sent; nil names none.
	Moment func(ctx context.Context, ws uuid.UUID, db services.Service, name string) error
	// BackupFirst backs up a MariaDB or MySQL database before its update
	// within its line and waits for it (backups.Deps.BackupBeforeUpdate);
	// ErrNoBackupPolicy says it follows none. Nil takes none, and the
	// update asks to go on without one or cancel.
	BackupFirst func(ctx context.Context, ws, db uuid.UUID) error
	// Auth gives the registry login for an image.
	Auth func(ctx context.Context, q db.Querier, wsID uuid.UUID, image string) (*proto.RegistryAuth, error)
	// Digest gives what an image's tag points at now (promote deploys exactly that).
	Digest func(ctx context.Context, wsID uuid.UUID, image string) (string, error)
	// ImageDigest gives what image (name and tag) points at in its registry,
	// read with the login or the GitHub App's pull token. found false with no
	// error is "not there"; an error is "could not tell". A deploy call for an
	// app built on GitHub (#1800) is refused unless every image it names is
	// there with the digest the run built. Nil does not check.
	ImageDigest func(ctx context.Context, wsID uuid.UUID, image string) (digest string, found bool, err error)
	// AppImage says an image could be an app's own, not ready-made software
	// such as ClickHouse (apps.AppImage). It tells the parts of a deploy group
	// apart when nothing else does (#2063). Nil gives the tag to every part.
	AppImage func(image string) bool
	// Routes, Certs and Dashboard fill in a server's web proxy.
	Routes    func(ctx context.Context, q db.Querier, serverID uuid.UUID, svcs []proto.DesiredService) ([]proto.Route, error)
	Certs     func(ctx context.Context, q db.Querier, serverID uuid.UUID) ([]proto.CertBundle, error)
	Dashboard func(serverID uuid.UUID) (upstream string, hosts []string)
	// SFTP gives the volumes a server answers SFTP for (#815,
	// sftpaccess.ForServer); nil sends none.
	SFTP func(ctx context.Context, q db.Querier, serverID uuid.UUID) ([]proto.SFTPAccess, error)
	// Forwards are a moved app's routes on the server it left, forwarded
	// to the one it moved to, and that server's certificate for the
	// forwarded leg (#546).
	Forwards func(ctx context.Context, q db.Querier, serverID uuid.UUID) ([]proto.Route, []proto.CertBundle, error)
	// OnActual receives what a server reports it runs (certificate state...).
	OnActual func(ctx context.Context, serverID uuid.UUID, a proto.Actual)
	// OnMessage receives helper messages the engine does not use itself (logs, tunnels).
	OnMessage func(ctx context.Context, serverID uuid.UUID, env proto.Envelope)
	// GitHub builds services from GitHub and reports back; nil when GitHub
	// is not connected here.
	GitHub *GitHub
	// BuildPush says where a build is also pushed (the workspace's registry
	// set to take builds), or nil; an error is a registry that cannot take it.
	BuildPush func(ctx context.Context, q db.Querier, wsID uuid.UUID, local string) (*proto.RegistryPush, error)
	// Connected says whether a server's helper is connected now, so a
	// restart is refused at once rather than failing later; nil skips it.
	Connected func(serverID uuid.UUID) bool
	// DBUsers makes an app's own users in its MariaDB and MySQL databases
	// that are not made yet (databases.Users.MakeForApp), before the app's
	// release step and start: the app's address names its user from the
	// start (#96). Nil makes none. refresh says the app's address now names
	// a user the plan did not read, so it is read again (#1871). deploying
	// are the services this deploy takes live, so a paused database it starts
	// again is not left out.
	DBUsers func(ctx context.Context, ws, appID uuid.UUID, deploying []uuid.UUID) (refresh bool, err error)
	// RestartPart replaces Engine.RestartPart in tests.
	RestartPart func(ctx context.Context, serverID, serviceID uuid.UUID) error
}

// Request asks for a deploy of a group, one service, or (a push touching
// more than one group) a list of services of one environment.
type Request struct {
	WorkspaceID   uuid.UUID
	GroupID       *uuid.UUID
	ServiceID     *uuid.UUID
	ServiceIDs    []uuid.UUID
	Tag           string // empty: each service's own tag
	Trigger       Trigger
	IncludeStaged bool   // dashboard deploys apply staged changes; CI and registry deploys change only the image
	Source        string // where a CI deploy came from (a run URL), for the trigger log
	// CIRun is the link to the workflow run that asked for a CI deploy,
	// kept on the deployment; BuiltOn is "github" when the images were
	// built by the app's GitHub workflow (#1800).
	CIRun   string
	BuiltOn string
	// ownImage: each part runs the image it is set to now (the one its
	// GitHub workflow pushes) with the tag asked for, though it ran another
	// before: the first CI deploy after an app moved its builds to GitHub
	// (#1800). Staged settings and variables still stay staged.
	ownImage      bool
	Actor         actions.Actor
	Commit        string // the commit a deploy from Git builds
	CommitMessage string // the pushed commit's message, kept on the deployment
	Branch        string // the branch a push came from, kept on the deployment (#859)
	Delivery      string // the GitHub delivery that asked for it
	rollback      map[uuid.UUID]ServiceSnapshot
	along         map[uuid.UUID]bool            // databases a dashboard deploy took along; a tag typed for the deploy is not theirs (#902)
	refresh       bool                          // with rollback: what runs now, variables read again, nothing else changed
	images        map[uuid.UUID]BuiltImage      // services to build from Git, with their commit
	fixed         map[uuid.UUID]ServiceSnapshot // a retry deploys what the attempt before planned
	retry         bool
	retryFrom     string               // the step the attempt before failed at
	label         string               // what the deploy is when its tag does not say
	copyFrom      uuid.UUID            // a server holding the built images, to copy them from when missing
	tags          map[uuid.UUID]string // a tag for each service (promote: each part's own exact image, #137)
	snapshotSelf  bool                 // a database part deployed itself gets a snapshot (PostgreSQL) or a backup (MariaDB, MySQL) first (#710, #96)
	setImage      bool                 // with rollback: the image becomes the service's own too (pgvector turned on, #1453)
	batch         *uuid.UUID           // the deploy of an app this deployment is one of (#901)
	rollbackOf    *uuid.UUID           // the deployment a rollback brings back
	// takenAlong is the new databases this deployment waits for. A batch
	// that sets it (nil or not) gives each deployment its own set, and
	// createAll keeps what the batch actually takes along (#1878); left nil,
	// a deployment waits for every database an earlier one took along.
	takenAlong map[uuid.UUID]bool
	// keepTag: the tag is the live one only to run the same version; a tag
	// staged for the part stays staged (a Redis settings change, #116 review).
	keepTag bool
	// limits deploys what runs with only a database's memory and CPU
	// changed: its staged changes stay staged (#1034 review).
	limits *limits
}

// limits is a database's memory and CPU, put on what it runs.
type limits struct {
	memoryBytes int64
	cpu         float64
}

// Engine runs deploys.
type Engine struct {
	d EngineDeps

	mu       sync.Mutex
	jobs     map[string]chan proto.JobResult
	locks    map[uuid.UUID]chan struct{} // one deploy per service at a time
	active   map[uuid.UUID]bool          // deployments with a run going: one never runs twice at once (#988)
	reqs     map[uuid.UUID]Request
	done     map[uuid.UUID]chan struct{}
	actuals  map[uuid.UUID]proto.Actual
	actualAt map[uuid.UUID]time.Time // when each server last said it (#1340)
	steps    *Steps
	builds   map[string]stepID             // running build jobs, to the step their output belongs to
	follow   map[string]func([]string)     // running build jobs, to who follows their lines (#925)
	logs     map[string]func(proto.JobLog) // RunJob callers that take a job's output
	runs     map[uuid.UUID]*runState
	streams  atomic.Uint32 // image copy stream ids handed out

	pushMu sync.Mutex        // one push queued at a time
	reg    *actions.Registry // for what the engine does on a person's behalf later (a rollback after a restore)
	watch  Watcher           // hears deploys and scheduled runs end (the alert rules); nil until Watch
}

// Watcher hears how deploys and scheduled runs end (the alert rules).
type Watcher interface {
	DeployFailed(ctx context.Context, ws, service, deployment uuid.UUID, step, reason string)
	// AppDeployFailed is a failure of the whole deployment, at a step that
	// runs once for the app (the release step): one alert for the app, held
	// by service, not one for each part (#1827).
	AppDeployFailed(ctx context.Context, ws, service, deployment uuid.UUID, step, reason string)
	DeploySucceeded(ctx context.Context, ws, service uuid.UUID)
	RunFinished(ctx context.Context, ws, service uuid.UUID, outcome string, exitCode int, at time.Time)
}

// Watch sets who hears deploys and scheduled runs end.
func (e *Engine) Watch(w Watcher) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.watch = w
}

func (e *Engine) watcher() Watcher {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.watch
}

// NewEngine returns an engine. Deploys still queued or running from before
// (the control server restarted) are marked failed, or succeeded when their
// new version was live already.
func NewEngine(ctx context.Context, d EngineDeps) (*Engine, error) {
	if d.Now == nil {
		d.Now = time.Now
	}
	if d.Logf == nil {
		d.Logf = func(string, ...any) {}
	}
	if _, err := FailInterrupted(ctx, d.Pool, InterruptedReason); err != nil {
		return nil, err
	}
	return &Engine{d: d, jobs: map[string]chan proto.JobResult{}, locks: map[uuid.UUID]chan struct{}{},
		active: map[uuid.UUID]bool{}, reqs: map[uuid.UUID]Request{}, done: map[uuid.UUID]chan struct{}{}, actuals: map[uuid.UUID]proto.Actual{}, actualAt: map[uuid.UUID]time.Time{},
		steps: NewSteps(d.Pool, d.Box), builds: map[string]stepID{}, follow: map[string]func([]string){}, runs: map[uuid.UUID]*runState{},
		logs: map[string]func(proto.JobLog){}}, nil
}

// Steps is where deployments keep their steps and logs.
func (e *Engine) Steps() *Steps { return e.steps }

// Automatic is what Stackstead sets for a part at a deploy, but for
// STACKSTEAD_VERSION, which depends on what it runs: Automatic's values, and
// an app part's STACKSTEAD_PANEL_URL. The Variables list shows these, so it
// says what a deploy would set.
func (e *Engine) Automatic(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
	return e.automatic(ctx, q, s, s.Settings)
}

// automatic is Automatic for the settings the part runs or will run with,
// which say whether it updates its own app.
func (e *Engine) automatic(ctx context.Context, q db.Querier, s services.Service, st services.Settings) (map[string]variables.Automatic, error) {
	var out map[string]variables.Automatic
	if e.d.Automatic != nil {
		var err error
		if out, err = e.d.Automatic(ctx, q, s); err != nil {
			return nil, err
		}
	}
	// The panel's address: not a secret (its sign-in page is there) and with
	// no token; a database part gets none, as it gets no app variables.
	if e.d.PanelURL != nil && s.Kind != services.KindDatabase {
		if u := strings.TrimRight(e.d.PanelURL(), "/"); u != "" {
			if out == nil {
				out = map[string]variables.Automatic{}
			}
			out[variables.PanelURL] = variables.Automatic{Value: u}
		}
	}
	// Its own deploy token, for a part that updates its app (#2473). A pull
	// request's preview runs code nobody has taken yet, so it never gets one.
	if u := st.SelfUpdate; u != nil && s.Kind != services.KindDatabase && e.d.Box != nil {
		var preview bool
		if err := q.QueryRow(ctx, `select pull_request is not null from environments where id = $1`, s.EnvironmentID).Scan(&preview); err != nil {
			return nil, err
		}
		if !preview {
			if out == nil {
				out = map[string]variables.Automatic{}
			}
			out[u.Variable] = variables.Automatic{Value: selfupdate.Token(e.d.Box, s.ID, u.Key), Secret: true}
		}
	}
	return out, nil
}

func (e *Engine) auth(ctx context.Context, q db.Querier, wsID uuid.UUID, image string) (*proto.RegistryAuth, error) {
	if e.d.Auth == nil {
		return nil, nil
	}
	return e.d.Auth(ctx, q, wsID, image)
}

// HandleMessage takes the helper messages the engine needs: job results,
// what a server runs (pushing the desired state again to a helper that is
// behind), and scheduled runs. Others go to OnMessage.
func (e *Engine) HandleMessage(ctx context.Context, serverID uuid.UUID, env proto.Envelope) {
	switch env.Type {
	case proto.TypeJobResult:
		var r proto.JobResult
		if json.Unmarshal(env.Body, &r) != nil {
			return
		}
		e.mu.Lock()
		ch := e.jobs[r.ID]
		delete(e.jobs, r.ID)
		e.mu.Unlock()
		if ch != nil {
			ch <- r
		}
	case proto.TypeJobLog:
		// Handled in order, before the job's result, so a step's log is
		// complete when the step ends.
		var l proto.JobLog
		if json.Unmarshal(env.Body, &l) != nil {
			return
		}
		e.mu.Lock()
		id, ok := e.builds[l.JobID]
		take := e.logs[l.JobID]
		follow := e.follow[l.JobID]
		e.mu.Unlock()
		if take != nil {
			take(l)
			return
		}
		if !ok || id.key != l.StepKey {
			return
		}
		if l.Started {
			if err := e.steps.Running(ctx, id.dep, id.key); err != nil {
				e.d.Logf("could not mark step %s of deployment %s running: %v", id.key, id.dep, err)
			}
		}
		if err := e.steps.Append(ctx, id.dep, id.key, l.Lines); err != nil {
			e.d.Logf("could not keep %d lines of step %s of deployment %s: %v", len(l.Lines), id.key, id.dep, err)
		}
		if follow != nil && len(l.Lines) > 0 {
			follow(l.Lines)
		}
	case proto.TypeActual:
		var a proto.Actual
		if json.Unmarshal(env.Body, &a) != nil {
			return
		}
		e.mu.Lock()
		e.actuals[serverID] = a
		e.actualAt[serverID] = time.Now()
		e.mu.Unlock()
		// A report means Docker answers again (#1961).
		if _, err := e.d.Pool.Exec(ctx, `update servers set docker_error = null, docker_error_at = null where id = $1 and docker_error is not null`, serverID); err != nil {
			e.d.Logf("could not clear the Docker error of %s: %v", serverID, err)
		}
		if e.d.OnActual != nil {
			go e.d.OnActual(context.WithoutCancel(ctx), serverID, a)
		}
		go func() {
			if err := NoteVolumes(context.WithoutCancel(ctx), e.d.Pool, serverID, a, time.Now()); err != nil {
				e.d.Logf("could not record the anonymous volumes of %s: %v", serverID, err)
			}
		}()
		go e.resend(context.WithoutCancel(ctx), serverID, a.Revision)
	case proto.TypeDockerDown:
		// Docker answered that it is not running; the helper itself is fine (#1961).
		var d proto.DockerDown
		if json.Unmarshal(env.Body, &d) != nil {
			return
		}
		msg := d.Error
		if len(msg) > 500 {
			msg = msg[:500]
		}
		if _, err := e.d.Pool.Exec(ctx, `update servers set docker_error = $2, docker_error_at = coalesce(docker_error_at, now()) where id = $1`, serverID, msg); err != nil {
			e.d.Logf("could not keep the Docker error of %s: %v", serverID, err)
		}
	case proto.TypeJobRun:
		var r proto.JobRun
		if json.Unmarshal(env.Body, &r) != nil {
			return
		}
		go e.recordRun(context.WithoutCancel(ctx), serverID, r)
	default:
		if e.d.OnMessage != nil {
			e.d.OnMessage(ctx, serverID, env)
		}
	}
}

// ActualSeen is Actual with when the server said it (#1340).
func (e *Engine) ActualSeen(serverID uuid.UUID) (proto.Actual, time.Time, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a, ok := e.actuals[serverID]
	return a, e.actualAt[serverID], ok
}

// Actual returns what a server last said it runs.
func (e *Engine) Actual(serverID uuid.UUID) (proto.Actual, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a, ok := e.actuals[serverID]
	return a, ok
}

func (e *Engine) recordRun(ctx context.Context, serverID uuid.UUID, r proto.JobRun) {
	id, err := uuid.Parse(r.ServiceID)
	if err != nil {
		return
	}
	var ws uuid.UUID
	if err := e.d.Pool.QueryRow(ctx, `select s.workspace_id from services s join environments e on e.id = s.environment_id
		where s.id = $1 and e.server_id = $2`, id, serverID).Scan(&ws); err != nil {
		return // not a service of this server
	}
	// Without the secrets to hide, the output is not kept (fail closed).
	if mask, err := variables.MaskerFor(ctx, e.d.Pool, e.d.Box, ws, id, variables.Live); err == nil {
		r.Output = mask(r.Output)
	} else {
		r.Output = "(the output is hidden: the secrets to hide in it could not be read)"
	}
	if err := RecordRun(ctx, e.d.Pool, ws, r); err != nil {
		e.d.Logf("could not store a scheduled run: %v", err)
	}
	if w := e.watcher(); w != nil {
		w.RunFinished(ctx, ws, id, r.Outcome, r.ExitCode, r.StartedAt)
	}
}

// targets loads a request's services, checking the person may see them.
func targets(ctx context.Context, q db.Querier, req Request) ([]services.Service, uuid.UUID, error) {
	switch {
	case req.GroupID != nil:
		g, err := services.GetGroup(ctx, q, req.Actor, req.WorkspaceID, *req.GroupID)
		if err != nil {
			return nil, uuid.Nil, err
		}
		svcs, err := services.InGroup(ctx, q, req.WorkspaceID, g.ID)
		if err != nil {
			return nil, uuid.Nil, err
		}
		if len(svcs) == 0 {
			return nil, uuid.Nil, actions.Invalid("The deploy group " + g.Name + " has no services yet. Add services to it first.")
		}
		return svcs, g.EnvironmentID, nil
	case req.ServiceID != nil:
		s, err := services.Get(ctx, q, req.Actor, req.WorkspaceID, *req.ServiceID)
		if err != nil {
			return nil, uuid.Nil, err
		}
		return []services.Service{s}, s.EnvironmentID, nil
	case len(req.ServiceIDs) > 0:
		var out []services.Service
		for _, id := range req.ServiceIDs {
			s, err := services.Get(ctx, q, req.Actor, req.WorkspaceID, id)
			if err != nil {
				return nil, uuid.Nil, err
			}
			if len(out) > 0 && s.EnvironmentID != out[0].EnvironmentID {
				return nil, uuid.Nil, actions.Invalid("A deploy covers services of one environment.")
			}
			out = append(out, s)
		}
		return out, out[0].EnvironmentID, nil
	}
	return nil, uuid.Nil, actions.Invalid("Choose the service or deploy group to deploy.")
}

// withGroup turns a deploy of a service in a deploy group into a deploy of
// the group (with its release step), so the group's services never run
// different versions. A rollback restores exactly what was deployed, so it
// is left as is.
func withGroup(ctx context.Context, q db.Querier, req Request) Request {
	if req.ServiceID != nil && req.GroupID == nil && req.rollback == nil {
		if s, err := services.Get(ctx, q, req.Actor, req.WorkspaceID, *req.ServiceID); err == nil && s.GroupID != nil {
			req.GroupID, req.ServiceID = s.GroupID, nil
		}
	}
	return req
}

// Create records a queued deployment (in q, which may be the caller's
// transaction). Start runs it once that is saved. It goes through createAll,
// as every deploy does, so it takes the part locks and the overlap check.
func (e *Engine) Create(ctx context.Context, q db.Querier, req Request) (uuid.UUID, error) {
	ids, err := e.createAll(ctx, q, []Request{req})
	if err != nil {
		return uuid.Nil, err
	}
	return ids[0], nil
}

// createAll records the deployments of one deploy, in order: one, or each of
// an app's deploy (start_app, rollback_app, promote). Every path that starts
// a deploy comes through here (#977), so two deploys of the same part can
// never both be under way, whatever started them:
//
//  1. Every part of the whole deploy (and each new database it would take
//     along) is locked first, in one sorted order, until the transaction
//     ends. Two deploys sharing parts then cannot wait on each other
//     (40P01), and a check and the write that follows it cannot interleave
//     with another deploy's (#926).
//  2. A deploy a person asks for (dashboard, assistant, MCP, CI with a token,
//     rollback, promote) is refused while another deploy of any of its parts
//     is queued, running or waiting: they hear at once and can try again.
//  3. Pushes, the registry watcher, restores and the steps Stackstead takes
//     itself are not refused: they wait their turn, so a new image or a
//     restore in progress is never dropped (decision 0012).
//  4. The one refusal for every deploy: none of a database moving to a new
//     version, or of a part that uses it (RefuseUpgrading, #1507 review).
//     It would start them on the old data mid-move. The registry watcher
//     tries again at its next check; a push's delivery says why.
//
// When q is not a transaction, createAll makes one, since the locks hold
// only until a transaction ends.
func (e *Engine) createAll(ctx context.Context, q db.Querier, reqs []Request) ([]uuid.UUID, error) {
	tx, own, err := e.within(ctx, q)
	if err != nil {
		return nil, err
	}
	if own {
		defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	}
	var locks, checked []uuid.UUID
	for _, req := range reqs {
		parts, along, err := partsOfRequest(ctx, tx, req)
		if err != nil {
			return nil, err
		}
		locks = append(append(locks, parts...), along...)
		if refuses(req) {
			checked = append(checked, parts...)
			if takesAlong(req) {
				checked = append(checked, along...)
			}
		}
	}
	if err := lockParts(ctx, tx, locks); err != nil {
		return nil, err
	}
	if err := refuseActive(ctx, tx, reqs[0].WorkspaceID, checked); err != nil {
		return nil, err
	}
	if err := RefuseUpgrading(ctx, tx, reqs[0].WorkspaceID, locks); err != nil {
		return nil, err
	}
	out := make([]uuid.UUID, 0, len(reqs))
	regs := make([]Request, 0, len(reqs))
	taken := map[uuid.UUID]bool{}
	for _, req := range reqs {
		// A new database an earlier deployment of the same deploy takes
		// along is not taken again by a later one: it is up by the time
		// the later one runs (decision 0011, point 4).
		if req.takenAlong != nil {
			own := map[uuid.UUID]bool{}
			for id := range req.takenAlong {
				if taken[id] {
					own[id] = true
				}
			}
			req.takenAlong = own
		} else if len(out) > 0 {
			req.takenAlong = maps.Clone(taken)
		}
		id, req, covered, err := e.create(ctx, tx, req)
		if err != nil {
			return nil, err
		}
		for _, sid := range covered {
			taken[sid] = true
		}
		out, regs = append(out, id), append(regs, req)
	}
	if own {
		if err := tx.Commit(ctx); err != nil {
			return nil, err
		}
	}
	for i, id := range out {
		e.register(id, regs[i])
	}
	return out, nil
}

// within is q when it is a transaction already, or a new one (own) the
// caller commits.
func (e *Engine) within(ctx context.Context, q db.Querier) (tx pgx.Tx, own bool, err error) {
	if tx, ok := q.(pgx.Tx); ok {
		return tx, false, nil
	}
	if b, ok := q.(interface {
		Begin(context.Context) (pgx.Tx, error)
	}); ok {
		tx, err = b.Begin(ctx)
	} else {
		tx, err = e.d.Pool.Begin(ctx)
	}
	return tx, true, err
}

// refuses says whether a deploy is refused while another deploy of the same
// parts is under way, rather than waiting its turn (decision 0012). A person
// asked for it, so they are told at once. A push, a registry watch, a
// restore and a restart with variables read again wait instead, as does a
// deploy Stackstead starts itself (moving apps over from Dokploy).
func refuses(req Request) bool {
	switch req.Trigger {
	case TriggerGit, TriggerRegistry, TriggerRestore, TriggerRefresh, TriggerPreview:
		return false
	case TriggerDashboard:
		return req.Actor.Kind != actions.ActorSystem
	}
	return true
}

// partsOfRequest is the parts a request's deployment covers, and the new
// databases they are linked to (a dashboard deploy takes those along; any
// deploy locks them, so no two start one at once).
func partsOfRequest(ctx context.Context, q db.Querier, req Request) (parts, along []uuid.UUID, err error) {
	svcs, _, err := targets(ctx, q, withGroup(ctx, q, req))
	if err != nil {
		return nil, nil, err
	}
	more, err := newLinkedDatabases(ctx, q, req.WorkspaceID, svcs)
	if err != nil {
		return nil, nil, err
	}
	for _, s := range svcs {
		parts = append(parts, s.ID)
	}
	for _, s := range more {
		along = append(along, s.ID)
	}
	return parts, along, nil
}

// takesAlong says whether a deploy starts the new databases its parts are
// linked to (#902): a dashboard deploy that applies staged changes.
func takesAlong(req Request) bool {
	return req.IncludeStaged && req.rollback == nil && req.Trigger == TriggerDashboard
}

// create writes one deployment in tx, the parts already locked. It gives the
// request as it will run and the parts the deployment covers.
func (e *Engine) create(ctx context.Context, tx pgx.Tx, req Request) (uuid.UUID, Request, []uuid.UUID, error) {
	var q db.Querier = tx
	// A converted part kept for its backups never runs again (#1558):
	// asked of itself it is refused, in a wider deploy it is left out.
	if err := refuseKeptDirect(ctx, q, req); err != nil {
		return uuid.Nil, req, nil, err
	}
	req = withGroup(ctx, q, req)
	svcs, envID, err := targets(ctx, q, req)
	if err != nil {
		return uuid.Nil, req, nil, err
	}
	if svcs, err = leaveKeptOut(ctx, q, svcs); err != nil {
		return uuid.Nil, req, nil, err
	}
	if takesAlong(req) {
		more, err := newLinkedDatabases(ctx, q, req.WorkspaceID, svcs)
		if err != nil {
			return uuid.Nil, req, nil, err
		}
		more = slices.DeleteFunc(more, func(m services.Service) bool { return req.takenAlong[m.ID] })
		for _, m := range more {
			if req.along == nil {
				req.along = map[uuid.UUID]bool{}
			}
			req.along[m.ID] = true
		}
		svcs = append(more, svcs...)
	}
	if err := e.controlApps(ctx, q, envID); err != nil {
		return uuid.Nil, req, nil, err
	}
	// A database held stopped stays stopped: a deploy would wait for it
	// to answer (#1034).
	for _, s := range svcs {
		if Stopped(s) {
			return uuid.Nil, req, nil, stoppedWords(ctx, q, s)
		}
	}
	tag := strings.TrimSpace(req.Tag)
	if tag == "" && !req.IncludeStaged && req.rollback == nil && req.Trigger != TriggerGit && len(req.images) == 0 && len(req.tags) == 0 {
		return uuid.Nil, req, nil, actions.Invalid("Give the image tag to deploy, for example v2.3.1.")
	}
	ids := make([]uuid.UUID, 0, len(svcs))
	source := services.SourceRegistry
	for _, s := range svcs {
		ids = append(ids, s.ID)
		if req.rollback == nil && s.Source.Active == services.SourceGit && (req.Trigger != TriggerGit || req.images[s.ID].Commit != "") {
			source = services.SourceGit
		}
	}
	shown := tag
	if shown == "" {
		lead := svcs[services.Lead(svcs)]
		shown = lead.Tag
		// Each part's own tag (promote): the app's own part's, else the first
		// one's, without its digest.
		for _, s := range append([]services.Service{lead}, svcs...) {
			if t := req.tags[s.ID]; t != "" {
				shown, _, _ = strings.Cut(t, "@")
				break
			}
		}
	}
	if req.Commit != "" {
		shown, source = short(req.Commit), services.SourceGit
	}
	id, err := Create(ctx, q, Deployment{WorkspaceID: req.WorkspaceID, EnvironmentID: envID, GroupID: req.GroupID, ServiceID: req.ServiceID,
		ServiceIDs: ids, Trigger: req.Trigger, Tag: shown, StartedBy: req.Actor.Label, StartedByUser: personBehind(req.Actor), StartedByToken: tokenBehind(req.Actor), BuiltOn: req.BuiltOn, CIRun: req.CIRun, Source: source, CommitSHA: req.Commit, CommitMessage: req.CommitMessage, Branch: req.Branch,
		Images: req.images, Delivery: req.Delivery, Label: req.label, BatchID: req.batch, RollbackOf: req.rollbackOf})
	if err != nil {
		return uuid.Nil, req, nil, err
	}
	return id, req, ids, nil
}

// controlApps refuses a deploy to the control server's own machine until an
// instance admin allowed apps there (#1448): what is deployed is built and
// run beside the control server and everything it keeps. Every deployment
// is made through create, so builds, rollbacks, previews and pushes are
// covered alike.
func (e *Engine) controlApps(ctx context.Context, q db.Querier, env uuid.UUID) error {
	if e.d.ControlMachine == nil {
		return nil
	}
	var server uuid.UUID
	err := q.QueryRow(ctx, `select server_id from environments where id = $1 and server_id is not null`, env).Scan(&server)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // no server yet: other checks say so
	}
	if err != nil {
		return err
	}
	return e.MayDeployServer(ctx, q, server)
}

// MayDeployServer is the same refusal for a server an app would be put on
// another way than a deploy: moved there, imported there, or a deleted app
// restored there (#1462). nil, or why not, in words for the person.
func (e *Engine) MayDeployServer(ctx context.Context, q db.Querier, server uuid.UUID) error {
	if e.d.ControlMachine == nil {
		return nil
	}
	var name string
	var allowed, marked bool
	err := q.QueryRow(ctx, `select name, control_apps, control_machine from servers where id = $1`, server).Scan(&name, &allowed, &marked)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	// marked: its helper said so once; it stays so while it is offline (#1462).
	if allowed || !marked && !e.d.ControlMachine(server) {
		return nil
	}
	return actions.Invalid(name + " is the machine the control server itself runs on. An app deployed there runs beside the control server and everything it keeps, so an instance admin must allow it first: Servers, " + name + ", Settings, Apps on this machine. With it off, apps already there are refused too when they restart with new variables, change their limits or roll back; they keep running as they are.")
}

// MayDeploy is the refusal a deploy to env would get before anything else
// is looked at, for a flow that changes things before it deploys (a
// restore closes live databases first): nil, or why not, in words for the
// person.
func (e *Engine) MayDeploy(ctx context.Context, q db.Querier, env uuid.UUID) error {
	return e.controlApps(ctx, q, env)
}

// Start runs a created deployment in the background.
func (e *Engine) Start(id uuid.UUID) { go e.run(id) }

// Deploy creates and starts a deployment.
func (e *Engine) Deploy(ctx context.Context, req Request) (uuid.UUID, error) {
	id, err := e.Create(ctx, e.d.Pool, req)
	if err != nil {
		return uuid.Nil, err
	}
	e.Start(id)
	return id, nil
}

// Wait returns a deployment once it has finished, or when ctx ends.
func (e *Engine) Wait(ctx context.Context, id uuid.UUID) (Deployment, error) {
	e.mu.Lock()
	done := e.done[id]
	ws := e.reqs[id].WorkspaceID
	e.mu.Unlock()
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
			return Deployment{}, ctx.Err()
		}
		return Get(ctx, e.d.Pool, ws, id)
	}
	for {
		var d Deployment
		err := e.d.Pool.QueryRow(ctx, `select workspace_id from deployments where id = $1`, id).Scan(&ws)
		if err == nil {
			d, err = Get(ctx, e.d.Pool, ws, id)
		}
		if err != nil {
			return Deployment{}, err
		}
		if d.Status != StatusQueued && d.Status != StatusRunning && d.Status != StatusWaiting {
			return d, nil
		}
		select {
		case <-ctx.Done():
			return d, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// lock takes every service of a deploy, in a fixed order, waiting (and
// saying so in the trigger log) while another deploy has one of them. It
// gives up, holding nothing, when ctx ends first.
func (e *Engine) lock(ctx context.Context, ids []uuid.UUID, queued func()) (func(), error) {
	sorted := slices.Clone(ids)
	slices.SortFunc(sorted, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	var held []chan struct{}
	release := func() {
		for _, ch := range held {
			<-ch
		}
	}
	said := false
	for _, id := range sorted {
		e.mu.Lock()
		ch := e.locks[id]
		if ch == nil {
			ch = make(chan struct{}, 1)
			e.locks[id] = ch
		}
		e.mu.Unlock()
		select {
		case ch <- struct{}{}:
		default:
			if !said {
				queued()
				said = true
			}
			select {
			case ch <- struct{}{}:
			case <-ctx.Done():
				release()
				return nil, ctx.Err()
			}
		}
		held = append(held, ch)
	}
	return release, nil
}

// moveWaitEvery is how often a deploy held by a move looks again, in
// nanoseconds (atomic: a test changes it while other runs may read it).
var moveWaitEvery atomic.Int64

func init() { moveWaitEvery.Store(int64(15 * time.Second)) }

// waitForMove holds a deploy while a move has locked the environment of any
// of its parts (#546): it waits, and runs after the move on whichever server
// is live then. It holds no part locks while it waits, so the move's own
// work on the parts is never stuck behind it. said is told once, when it
// starts waiting. It ends early only when ctx does.
func (e *Engine) waitForMove(ctx context.Context, ids []uuid.UUID, said func(moves.Lock)) error {
	told := false
	for {
		l, err := moves.OfServices(ctx, e.d.Pool, ids...)
		switch {
		case err != nil:
			// Not known: it waits and looks again, rather than run into a move.
			e.d.Logf("deploy of %v: could not check for a move, looking again: %v", ids, err)
		case l == nil:
			return nil
		case !told:
			told = true
			if said != nil {
				said(*l)
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Duration(moveWaitEvery.Load())):
		}
	}
}

// claim marks a queued deployment running, under a share lock on its
// environment's row: a move's start takes that row for update and checks
// for deploys in the same transaction (backups.startMove, #1546), so the
// two never pass each other. The move is looked for in a statement after
// the lock, whose snapshot sees a move that committed while it waited.
// moving says a move holds the environment (not claimed); claimed false
// with moving false is a deployment replaced or cancelled meanwhile.
func (e *Engine) claim(ctx context.Context, d Deployment) (moving, claimed bool, err error) {
	tx, err := e.d.Pool.Begin(ctx)
	if err != nil {
		return false, false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `select 1 from environments where id = $1 for share`, d.EnvironmentID); err != nil {
		return false, false, err
	}
	l, err := moves.OfEnv(ctx, tx, d.EnvironmentID)
	if err != nil {
		return false, false, err
	}
	if l != nil {
		return true, false, nil
	}
	tag, err := tx.Exec(ctx, `update deployments set status = 'running', started_at = coalesce(started_at, now())
		where workspace_id = $1 and id = $2 and status = 'queued'`, d.WorkspaceID, d.ID)
	if err != nil {
		return false, false, err
	}
	return false, tag.RowsAffected() == 1, tx.Commit(ctx)
}

// waitWords is what a deploy held by a move says while it waits.
func waitWords(l moves.Lock) string {
	return l.Say("This deploy waits until the move ends.")
}

// deployRun is one deployment in progress.
type deployRun struct {
	e      *Engine
	d      Deployment
	req    Request
	rs     *runState
	secret []string

	mu      sync.Mutex
	cur     string                   // the step being run, whose log gets what is logged
	images  map[uuid.UUID]BuiltImage // what is built from Git, by service
	names   map[uuid.UUID]string     // service names, for GitHub
	envName string                   // the environment's name and the branch it follows
	branch  string
	prior   map[string]StepState // a retry: how each step ended in the attempt before
	logTo   []TriggerEvent       // where trigger log entries go
	tail    []string             // the last lines a copy wrote before it failed its health check (#896)
}

// utcWhen is a moment for an Activity line: UTC, said as UTC. The database hands times back in the
// control server's own zone, which the reader is not told (#1806).
func utcWhen(t time.Time) string { return t.UTC().Format("2 Jan 15:04") + " UTC" }

// stepStamp is a step line's clock. It is always UTC, whatever zone the control server is in,
// because the dashboard reads it as UTC and moves it to the viewer's zone (#1792).
func stepStamp(t time.Time) string { return t.UTC().Format("15:04:05") }

func (r *deployRun) log(format string, args ...any) {
	line := stepStamp(r.e.d.Now()) + "  " + fmt.Sprintf(format, args...)
	line = variables.MaskValues(r.secret, line)
	if !strings.HasSuffix(line, "\n") {
		line += "\n"
	}
	bg := context.Background()
	if err := AppendLog(bg, r.e.d.Pool, r.d.WorkspaceID, r.d.ID, line); err != nil {
		r.e.d.Logf("deployment %s: could not write its log: %v", r.d.ID, err)
	}
	if key := r.curKey(); key != "" {
		if err := r.e.steps.Append(bg, r.d.ID, key, strings.Split(strings.TrimSuffix(line, "\n"), "\n")); err != nil {
			r.e.d.Logf("deployment %s: could not write the log of step %s: %v", r.d.ID, key, err)
		}
	}
}

// trigger writes to the trigger log of the deploy's group or service; a
// deploy of several groups writes to each.
func (r *deployRun) trigger(outcome, reason string) {
	src := string(r.req.Trigger)
	switch r.req.Trigger {
	case TriggerCI:
		src = "CI"
	case TriggerGit:
		src = triggerGitHub
	}
	if r.req.Source != "" {
		reason += " (" + r.req.Source + ")"
	}
	for _, at := range r.logTargets() {
		ev := TriggerEvent{WorkspaceID: r.d.WorkspaceID, GroupID: at.GroupID, ServiceID: at.ServiceID, Source: src, Outcome: outcome,
			Reason: variables.MaskValues(r.secret, reason), DeploymentID: &r.d.ID}
		if err := LogTrigger(context.Background(), r.e.d.Pool, ev); err != nil {
			r.e.d.Logf("deployment %s: could not write the trigger log: %v", r.d.ID, err)
		}
	}
}

func (r *deployRun) logTargets() []TriggerEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.logTo != nil {
		return r.logTo
	}
	if r.d.GroupID != nil || r.d.ServiceID != nil {
		r.logTo = []TriggerEvent{{GroupID: r.d.GroupID, ServiceID: r.d.ServiceID}}
		return r.logTo
	}
	seen := map[uuid.UUID]bool{}
	rows, err := r.e.d.Pool.Query(context.Background(), `select id, group_id from services where id = any($1) order by created_at`, r.d.ServiceIDs)
	if err == nil {
		for rows.Next() {
			var id uuid.UUID
			var g *uuid.UUID
			if rows.Scan(&id, &g) != nil {
				continue
			}
			switch {
			case g == nil:
				r.logTo = append(r.logTo, TriggerEvent{ServiceID: &id})
			case !seen[*g]:
				seen[*g] = true
				r.logTo = append(r.logTo, TriggerEvent{GroupID: g})
			}
		}
		rows.Close()
	}
	if r.logTo == nil {
		r.logTo = []TriggerEvent{{}}
	}
	return r.logTo
}

// withUnprovedNote adds to a failed step's message that the part uses its new
// own database user, which has not signed in from the app's network
// yet, so the user is a suspect when the step's own error does not say (#1869).
// It names the user, never its password.
func withUnprovedNote(msg string, users []string) string {
	if len(users) == 0 {
		return msg
	}
	slices.Sort(users)
	note := "It uses its new own database user " + users[0] + ", which has not been checked yet."
	if len(users) > 1 {
		note = "It uses its new own database users " + strings.Join(users[:len(users)-1], ", ") + " and " + users[len(users)-1] + ", which have not been checked yet."
	}
	msg = strings.TrimRight(msg, " \n")
	if msg != "" && !strings.HasSuffix(msg, ".") && !strings.HasSuffix(msg, "!") && !strings.HasSuffix(msg, "?") {
		msg += "."
	}
	return strings.TrimSpace(msg + " " + note)
}

// stepError is a failed step, with a message for people.
type stepError struct{ step, msg string }

func (s stepError) Error() string { return s.msg }

func (e *Engine) run(id uuid.UUID) { e.runHolding(id, false) }

// runHolding runs a deployment. holding is true only for a deployment of an
// app deploy, whose batch already holds the run locks of all its parts
// (startInOrder, #988); every other run, a Try again included, takes its own.
// A deployment that already has a run going is not run a second time: it
// returns at once, touching nothing the running one uses.
func (e *Engine) runHolding(id uuid.UUID, holding bool) {
	e.mu.Lock()
	if e.active[id] {
		e.mu.Unlock()
		e.d.Logf("deployment %s already has a run going; not starting it twice", id)
		return
	}
	e.active[id] = true
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		delete(e.active, id)
		e.mu.Unlock()
	}()
	e.mu.Lock()
	req := e.reqs[id]
	done := e.done[id]
	rs := e.runs[id]
	e.mu.Unlock()
	if rs == nil {
		rs = newRunState()
	}
	ctx, bg := rs.ctx, context.Background()
	defer func() {
		rs.cancel(nil)
		e.mu.Lock()
		delete(e.reqs, id)
		delete(e.done, id)
		delete(e.runs, id)
		e.mu.Unlock()
		if done != nil {
			close(done)
		}
	}()
	d, err := Get(bg, e.d.Pool, req.WorkspaceID, id)
	if err != nil {
		e.d.Logf("deployment %s vanished: %v", id, err)
		return
	}
	r := &deployRun{e: e, d: d, req: req, rs: rs, images: map[uuid.UUID]BuiltImage{}}
	for sid, b := range d.Images {
		r.images[sid] = b
	}
	// The commit's checks on GitHub show it queued from now on.
	r.reportStart(bg)
	// A part of an app's deploy runs under the locks its app deploy took for
	// every part up front (startInOrder, #988); anything else takes its own.
	if !holding {
		// An app's deploy waited for a move before taking its locks
		// (startInOrder); anything else waits here, before its own.
		if err := e.waitForMove(ctx, d.ServiceIDs, func(l moves.Lock) { r.trigger(OutcomeQueued, waitWords(l)) }); err != nil {
			reason, _ := stopReason(ctx, err)
			r.reportCancel(bg, reason)
			return
		}
		release, err := e.lock(ctx, d.ServiceIDs, func() { r.trigger(OutcomeQueued, "waiting for the deploy that is running to finish") })
		if err != nil {
			reason, _ := stopReason(ctx, err)
			r.reportCancel(bg, reason)
			return
		}
		defer release()
	}
	// Claimed only if still queued: one replaced or cancelled while it
	// waited stays as it is. And only while no move holds its environment,
	// under the lock a move's start takes (#1546): a move that began after
	// waitForMove looked is waited for now.
	for {
		moving, claimed, err := e.claim(bg, d)
		if err != nil || !moving && !claimed {
			if err != nil {
				e.d.Logf("deployment %s: %v", id, err)
				// Not left queued: a queued deploy would hold back every
				// move of its environment (review of #1548).
				_, _ = e.d.Pool.Exec(bg, `update deployments set status = 'failed', reason = $3, finished_at = now()
					where workspace_id = $1 and id = $2 and status = 'queued'`, d.WorkspaceID, id,
					"This deploy could not start (the database did not answer); nothing changed. Deploy again.")
			}
			r.reportCancel(bg, "This deploy was replaced or cancelled before it started.")
			return
		}
		if claimed {
			break
		}
		if err := e.waitForMove(ctx, d.ServiceIDs, func(l moves.Lock) { r.trigger(OutcomeQueued, waitWords(l)) }); err != nil {
			reason, _ := stopReason(ctx, err)
			r.reportCancel(bg, reason)
			return
		}
	}
	err = r.steps(ctx)
	var se stepError
	reason, isStopped := stopReason(ctx, err)
	w := e.watcher()
	tell := func(failed bool, key, reason string) {
		step := stepName(key)
		if w == nil {
			return
		}
		if !failed {
			for _, sid := range d.ServiceIDs {
				w.DeploySucceeded(bg, d.WorkspaceID, sid)
			}
			return
		}
		// The release step runs once for the app: its failure is the
		// deployment's, so one alert says it, and the parts that did not
		// start because of it are not failures of their own (#1827).
		if wholeDeployStep(key) && len(d.ServiceIDs) > 1 {
			w.AppDeployFailed(bg, d.WorkspaceID, appAlertPart(bg, e.d.Pool, d), id, step, reason)
			return
		}
		for _, sid := range failedParts(bg, e.d.Pool, d) {
			w.DeployFailed(bg, d.WorkspaceID, sid, id, step, reason)
		}
	}
	switch {
	case err == nil:
		_ = SetStatus(bg, e.d.Pool, d.WorkspaceID, id, StatusSucceeded, "", "")
		r.reportFinish(bg, true, "")
		tell(false, "", "")
	case isStopped:
		r.log("Stopped: %s", reason)
		_ = SetStatus(bg, e.d.Pool, d.WorkspaceID, id, StatusCancelled, "", reason)
		r.trigger(OutcomeIgnored, "cancelled: "+reason)
		r.reportCancel(bg, reason+" Nothing changed.")
	case errors.As(err, &se):
		r.log("Failed at %s: %s", stepName(se.step), se.msg)
		why := se.msg
		if tail := r.failTailText(8); tail != "" {
			why += "\n\nIts last output:\n" + tail
		}
		_ = SetStatus(bg, e.d.Pool, d.WorkspaceID, id, StatusFailed, se.step, variables.MaskValues(r.secret, why))
		r.trigger(OutcomeFailed, "failed at "+stepName(se.step)+": "+se.msg)
		r.reportFinish(bg, false, "Failed at the "+stepName(se.step)+" step: "+se.msg+" The version that was running keeps running.")
		tell(true, se.step, variables.MaskValues(r.secret, se.msg))
	default:
		r.log("Failed: %v", err)
		_ = SetStatus(bg, e.d.Pool, d.WorkspaceID, id, StatusFailed, "deploy", "Something went wrong on the control server. It has been logged.")
		r.trigger(OutcomeFailed, "failed: an error on the control server")
		r.reportFinish(bg, false, "Something went wrong on the control server. The version that was running keeps running.")
		e.d.Logf("deployment %s: %v", id, err)
		tell(true, "deploy", "Something went wrong on the control server. It has been logged.")
	}
}

// wholeDeployStep reports whether a step that failed runs once for the
// whole deployment, before any part starts (checks, pull, the folders its
// images keep, the before hook, snapshots and backups, the release step), so
// its failure is the deployment's, not each part's (#1827). It takes the
// step's key, not its name. The after hook runs once the deploy ends and
// never fails it; it is listed so that it could not become a part's own. It is an
// allow-list (#1862): a step added later is a part's own until it is named
// here, so it never joins the app's alert unnoticed. A build is its own
// part's, and the steps from start on are told about the parts they failed
// for.
func wholeDeployStep(step string) bool {
	switch step {
	case "checks", "pull", "folders", "before", "after", "release", "deploy":
		return true
	}
	// Taken once for each database, before anything stops.
	for _, p := range []string{"snapshot:", "backup:", "moment:"} {
		if strings.HasPrefix(step, p) {
			return true
		}
	}
	return false
}

// appAlertPart is the part an app's one Deploy failed alert is held by (#1856):
// the first of the deployment's parts that is on the web and not a database
// (as an app's limits are held), else the first that is not a database, else
// the first one left. Its card, mutes and "Only what is mine" follow it, so
// it must not be a database put first by a new link, nor a part that is gone.
func appAlertPart(ctx context.Context, q db.Querier, d Deployment) uuid.UUID {
	var id uuid.UUID
	err := q.QueryRow(ctx, `select id from services where workspace_id = $1 and id = any($2)
		order by kind = 'database', coalesce((coalesce(live_settings, settings) ->> 'port')::int, 0) = 0, created_at, id limit 1`,
		d.WorkspaceID, d.ServiceIDs).Scan(&id)
	if err != nil {
		return d.ServiceIDs[0]
	}
	return id
}

// failedParts are the parts a failed deployment's alert is about (#1199):
// one whose own start failed, or one that runs nothing because of it (it
// never ran). A part that started, or kept the version it had, is not, so
// its card does not turn red over another part's failure. When no part is
// either (the deploy failed before any start, or after every start, at the
// switch), it is about every part it took: nothing else would say it failed.
func failedParts(ctx context.Context, q db.Querier, d Deployment) []uuid.UUID {
	steps, err := StepsOf(ctx, q, d.ID)
	if err != nil {
		return d.ServiceIDs
	}
	own := map[uuid.UUID]bool{}
	for _, st := range steps {
		if sid, ok := strings.CutPrefix(st.Key, "start:"); ok && st.State == StepFailed {
			if id, err := uuid.Parse(sid); err == nil {
				own[id] = true
			}
		}
	}
	ran := map[uuid.UUID]bool{}
	rows, err := q.Query(ctx, `select id from services where workspace_id = $1 and id = any($2) and coalesce(live_image, '') <> ''`, d.WorkspaceID, d.ServiceIDs)
	if err != nil {
		return d.ServiceIDs
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return d.ServiceIDs
	}
	for _, id := range ids {
		ran[id] = true
	}
	var out []uuid.UUID
	for _, sid := range d.ServiceIDs {
		if own[sid] || !ran[sid] {
			out = append(out, sid)
		}
	}
	if len(out) == 0 {
		return d.ServiceIDs
	}
	return out
}

// readsOf is the variable set a deploy of s reads when it takes what is
// staged: all of it for a dashboard deploy, and for a first deploy from CI,
// the registry or Git the part's own, with the shared ones as they run now
// (#1653).
func readsOf(req Request, s services.Service) variables.Which {
	switch {
	case keepsSharedStaged(req, s):
		return variables.FirstDeploy
	case req.IncludeStaged:
		return variables.Next
	}
	return variables.Live
}

// keepsSharedStaged says whether this deploy of s is its first and leaves the
// environment's shared variable changes staged (#1653): any first deploy
// that is not a dashboard one, a restore's or a conversion's new part
// included (it is deployed with the staged changes included, but nobody chose
// to deploy the shared ones with it).
func keepsSharedStaged(req Request, s services.Service) bool {
	return s.LiveSettings == nil && (!req.IncludeStaged || req.Trigger == TriggerRestore)
}

// plan works out what each service runs after the deploy. built names the
// images built from Git, which run instead of a registry image.
func (e *Engine) plan(ctx context.Context, q db.Querier, req Request, svcs []services.Service, tag string, built map[uuid.UUID]BuiltImage) ([]Plan, error) {
	var out []Plan
	takes := func(uuid.UUID, string) bool { return true }
	if tag != "" {
		var err error
		if takes, err = e.takesTag(ctx, q, svcs); err != nil {
			return nil, err
		}
	}
	for _, s := range svcs {
		var serverID uuid.UUID
		var preview bool
		if err := q.QueryRow(ctx, `select server_id, pull_request is not null from environments where id = $1`, s.EnvironmentID).Scan(&serverID, &preview); err != nil {
			return nil, err
		}
		var snap ServiceSnapshot
		which := variables.Live
		switch {
		case req.rollback != nil:
			rs, ok := req.rollback[s.ID]
			if !ok {
				return nil, actions.Invalid(s.Name + " was not part of that deployment.")
			}
			snap = ServiceSnapshot{Image: rs.Image, Tag: rs.Tag, Settings: rs.Settings}
		case req.fixed[s.ID].Image != "":
			// A retry: what the attempt before planned.
			snap = req.fixed[s.ID]
			which = readsOf(req, s)
		case req.IncludeStaged || s.LiveSettings == nil:
			// A dashboard deploy, or the first deploy of a service: everything
			// staged goes, except that a first deploy that is not a dashboard
			// one leaves the shared variables' changes staged (#1653).
			var err error
			if snap, err = Snapshot(ctx, q, s.WorkspaceID, s.ID); err != nil {
				return nil, err
			}
			which = readsOf(req, s)
		default:
			snap = ServiceSnapshot{Image: s.LiveImage, Tag: s.LiveTag, Settings: *s.LiveSettings}
			if req.limits != nil && !req.retry {
				snap.Settings.MemoryBytes, snap.Settings.CPU = req.limits.memoryBytes, req.limits.cpu
			}
		}
		// Only a part the workflow built moves to its own image; a ready-made
		// part that goes out with its group keeps the image it runs.
		if req.ownImage && req.tags[s.ID] != "" && s.Image != "" {
			snap.Image = s.Image
		}
		if tag != "" && !req.along[s.ID] && takes(s.ID, snap.Image) {
			snap.Tag = tag
		}
		if t := req.tags[s.ID]; t != "" {
			snap.Tag = t
		}
		b, isBuilt := built[s.ID]
		if isBuilt {
			snap.Image, snap.Tag, _ = strings.Cut(b.Image, ":")
		}
		if err := keepsPGVector(s, snap); err != nil {
			return nil, err
		}
		// A database follows a moving tag (postgres:18, pgvector:pg18); it is
		// pinned to the image the tag points at now, so a later deploy, a
		// heal or a new server never brings another version under its data.
		// Only an update moves it (#734, #710). A registry that can't be
		// read leaves it as it was.
		if s.Kind == services.KindDatabase && e.d.Digest != nil && snap.Tag != "" && !strings.Contains(snap.Tag, "@") {
			if d, err := e.d.Digest(ctx, s.WorkspaceID, snap.Image+":"+snap.Tag); err == nil && d != "" {
				snap.Tag += "@" + d
			}
		}
		auto, err := e.automatic(variables.ForDeploy(ctx, which), q, s, snap.Settings)
		if err != nil {
			return nil, err
		}
		if v := Version(b.Commit, snap.Tag); v != "" {
			if auto == nil {
				auto = map[string]variables.Automatic{}
			}
			auto["STACKSTEAD_VERSION"] = variables.Automatic{Value: v}
		}
		res, err := variables.Resolve(ctx, q, e.d.Box, s.WorkspaceID, s.ID, auto, which)
		if err != nil {
			return nil, err
		}
		outside, err := previewOutside(ctx, q, s.EnvironmentID)
		if err != nil {
			return nil, err
		}
		if outside {
			res = stackOwnOnly(res)
		}
		snap.Automatic = filledBy(res)
		image := snap.Image + ":" + snap.Tag
		var auth *proto.RegistryAuth
		if !isBuilt {
			if auth, err = e.auth(ctx, q, s.WorkspaceID, image); err != nil {
				return nil, err
			}
		}
		// Settings written with a variable take the environment's value now;
		// the snapshot keeps them as written, so the next deploy reads the
		// variable again (#1236).
		st, unreadable := snap.Settings.Filled(res.Env)
		for i, u := range unreadable {
			unreadable[i] = variables.Mask(res, u) // a secret's value is never shown
		}
		ds := toDesired(s, image, st, res, auth)
		if !outside {
			// Its names as the server's own `docker ps` can show them (#2493).
			// Only here: what runs keeps what its deploy gave it, so renaming
			// the app never starts a part again.
			if err := nameLabels(ctx, q, s, ds.Labels); err != nil {
				return nil, err
			}
		}
		if preview {
			// Every job of a preview's deploy (the release step, the early
			// database start, the start of its copies) carries it as a preview
			// runs, so the helper puts it behind its walls from the first
			// container, before any desired state has named its network.
			ds = AsPreview(ds)
		}
		firstGH, firstFailed, err := e.firstOnGitHub(ctx, q, req, s, snap)
		if err != nil {
			return nil, err
		}
		out = append(out, Plan{Service: s, Desired: ds, Snapshot: snap, Resolved: res, ServerID: serverID, Built: isBuilt, FirstOnGitHub: firstGH, FirstFailed: firstFailed, Unreadable: unreadable, Reads: which})
	}
	return out, nil
}

// firstOnGitHub is the deploy branch of a part that is waiting for GitHub's
// first build (#1906, #1913), and empty for every other part. Such a part is
// built from a repository, is set to pull the image its app's workflow
// pushes, has never run that image, and this deploy names no image for it:
// nothing can be pulled yet. A part that already runs, built on the server,
// and was then switched to GitHub waits the same way until GitHub's first run.
func (e *Engine) firstOnGitHub(ctx context.Context, q db.Querier, req Request, s services.Service, snap ServiceSnapshot) (branch string, failed bool, err error) {
	if s.Kind == services.KindDatabase || s.Source.Git.RepoID == 0 || s.Source.Active != services.SourceRegistry ||
		req.rollback != nil || req.retry || req.Tag != "" || req.tags[s.ID] != "" || req.fixed[s.ID].Image != "" || len(req.images) > 0 {
		return "", false, nil
	}
	// It runs nothing yet, or what the server built; any other live image is
	// not a sign that GitHub has not built it.
	if s.LiveImage != "" && !strings.HasPrefix(s.LiveImage, builtPrefix) {
		return "", false, nil
	}
	_, on, err := OnGitHub(ctx, q, s.WorkspaceID, []services.Service{s})
	if err != nil || !on {
		return "", false, err
	}
	// A part that a deploy has put on the GitHub image before is a registry
	// part, even when it was rolled back to a server build since (#1913).
	// One whose deploy of GitHub's image only failed has that image, but has
	// never run it (#1915).
	var ran bool
	if err := q.QueryRow(ctx, `select coalesce(bool_or(status = 'succeeded'), false), coalesce(bool_or(status = 'failed'), false)
		from deployments where workspace_id = $1 and environment_id = $4 and $2 = any(service_ids) and snapshot->($2::text)->>'image' = $3`,
		s.WorkspaceID, s.ID, s.Image, s.EnvironmentID).Scan(&ran, &failed); err != nil || ran {
		return "", false, err
	}
	if err := q.QueryRow(ctx, `select coalesce(git_branch, '') from environments where id = $1`, s.EnvironmentID).Scan(&branch); err != nil {
		return "", false, err
	}
	return cmp.Or(branch, "the deploy branch"), failed, nil
}

// firstOnGitHubProblem says a part's first deploy comes from GitHub (#1906),
// in the dialog's three parts.
func firstOnGitHubProblem(p Plan) Problem {
	if p.FirstFailed {
		// GitHub built it; the deploy of that image is what failed (#1915).
		keeps := "Nothing runs it yet."
		if p.Service.LiveImage != "" {
			keeps = p.Service.Name + " keeps running as it is until then."
		}
		return Problem{
			What:    "GitHub built " + p.Service.Name + ", but its first deploy failed.",
			Matters: "Its image is ready on GitHub, so this button has nothing newer to start. " + keeps,
			// A retry deploys the settings of the attempt that failed: a part whose
			// settings were changed since (more memory, say) goes again from GitHub.
			ToDo: "Open the failed deploy and read why it failed. If nothing needs changing, choose Try this deploy again. If you changed " + p.Service.Name + "'s settings since, push to " + p.FirstOnGitHub + " or run the Stackstead workflow on GitHub (the repository's Actions tab, then Stackstead, then Run workflow): a retry uses the settings of the attempt that failed.",
			Code: CodeFirstOnGitHub,
		}
	}
	if p.Service.LiveImage != "" {
		// It runs now, built on the server, so nothing is missing: it only
		// has no GitHub image to switch to yet (#1913).
		return Problem{
			What:    p.Service.Name + " is built on GitHub, and GitHub has not built it yet.",
			Matters: "The first deploy from GitHub has not run yet, so this button has no image to start. " + p.Service.Name + " keeps running as it is until then.",
			ToDo:    "Push to " + p.FirstOnGitHub + ", or run the Stackstead workflow on GitHub (the repository's Actions tab, then Stackstead, then Run workflow). GitHub builds it and deploys it.",
			Code:    CodeFirstOnGitHub,
		}
	}
	return Problem{
		What:    p.Service.Name + " is built on GitHub, and GitHub has not built it yet.",
		Matters: "The first deploy comes from GitHub, not from this button: there is no image to start until GitHub builds one.",
		ToDo:    "Push to " + p.FirstOnGitHub + ", or run the Stackstead workflow on GitHub (the repository's Actions tab, then Stackstead, then Run workflow). GitHub builds it and deploys it.",
		Code:    CodeFirstOnGitHub,
	}
}

// filledBy names the variables Stackstead filled, sorted; never nil, so a
// deploy that filled none still records that it filled none.
func filledBy(res variables.Resolved) []string {
	out := []string{}
	for n, src := range res.Sources {
		if src == variables.FromAutomatic {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// Version is what STACKSTEAD_VERSION says a part runs (#728): the commit
// it was built from, or else its image tag.
func Version(commit, tag string) string {
	if commit != "" {
		return commit
	}
	return tag
}

// Check runs the pre-deploy checks for a request without deploying.
func (e *Engine) Check(ctx context.Context, req Request) ([]Problem, error) {
	// A converted part kept for its backups is not deployed (#1558), so
	// its problems are not listed: the dialog says it is left out, or, when
	// nothing else is deployed, that it does not run (#1563 item 5).
	if p, err := keptProblem(ctx, e.d.Pool, req); err != nil || p != nil {
		if p != nil {
			return []Problem{*p}, nil
		}
		return nil, err
	}
	svcs, _, err := coveredParts(ctx, e.d.Pool, withGroup(ctx, e.d.Pool, req))
	if err != nil {
		return nil, err
	}
	// The control server's own machine, as create refuses it: said here so
	// the dialog never looks clear and then refuses (#1462 item 3).
	if len(svcs) > 0 {
		var inv *actions.InvalidError
		if err := e.controlApps(ctx, e.d.Pool, svcs[0].EnvironmentID); errors.As(err, &inv) {
			// Said in the dialog's three parts: what, why it matters, what to do.
			what, todo, _ := strings.Cut(inv.Message, ", so an instance admin must allow it first: ")
			return []Problem{{What: what + ".", Matters: "Nothing is deployed there until an instance admin allows apps on it.",
				ToDo: "An instance admin allows it in " + strings.TrimSuffix(todo, ".") + "."}}, nil
		} else if err != nil {
			return nil, err
		}
	}
	if req.IncludeStaged && req.rollback == nil {
		more, err := newLinkedDatabases(ctx, e.d.Pool, req.WorkspaceID, svcs)
		if err != nil {
			return nil, err
		}
		for _, m := range more {
			if req.along == nil {
				req.along = map[uuid.UUID]bool{}
			}
			req.along[m.ID] = true
		}
		svcs = append(more, svcs...)
	}
	// A part that builds from Git is built by the deploy, as create marks it:
	// it has no registry image to check. Planned without this, its empty
	// registry name (":") was checked and blocked the deploy of every
	// Git-built app (owner's Telema test, 2026-11-30).
	built := map[uuid.UUID]BuiltImage{}
	if req.rollback == nil {
		for _, s := range svcs {
			if s.Source.Active == services.SourceGit {
				built[s.ID] = BuiltImage{Image: imageName(s.ID, s.EnvironmentID, "check", uuid.Nil)}
			}
		}
	}
	plans, err := e.plan(ctx, e.d.Pool, req, svcs, req.Tag, built)
	if err != nil {
		return nil, err
	}
	out := e.problems(ctx, plans)
	// A release step that runs in another part's image than the one it
	// names is said before the deploy, not only in its log (#1195 low).
	g := withGroup(ctx, e.d.Pool, req)
	if len(plans) > 0 {
		for _, rel := range releasesOf(ctx, e.d.Pool, req.WorkspaceID, g.GroupID, g.ServiceID, plans) {
			if rel.note != "" {
				what, todo, _ := strings.Cut(rel.note, ". ")
				out = append(out, Problem{What: strings.ToUpper(what[:1]) + what[1:], ToDo: todo + ".", Warning: true})
			}
		}
	}
	return out, nil
}

// Along names the databases a dashboard deploy of the request takes along,
// because they were added and never deployed (#902): the deploy dialog says
// so before anything starts.
func (e *Engine) Along(ctx context.Context, req Request) ([]string, error) {
	svcs, _, err := coveredParts(ctx, e.d.Pool, withGroup(ctx, e.d.Pool, req))
	if err != nil {
		// Nothing but a kept part: Check says so, and nothing is taken along.
		if _, kept := keptOnly(err); kept {
			return []string{}, nil
		}
		return nil, err
	}
	more, err := newLinkedDatabases(ctx, e.d.Pool, req.WorkspaceID, svcs)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(more))
	for _, m := range more {
		out = append(out, m.Name)
	}
	return out, nil
}

func (e *Engine) problems(ctx context.Context, plans []Plan) []Problem {
	var out []Problem
	for _, p := range plans {
		mine := len(out)
		out = append(out, requiredVars(p)...)
		out = append(out, copiesShareFiles(p)...)
		if p.FirstOnGitHub != "" {
			// Nothing is in a registry yet: the registry checks would only say
			// that "ghcr.io/…/web:" is not an image name (#1906).
			out = append(out, firstOnGitHubProblem(p))
		} else {
			for _, c := range e.d.Checks {
				out = append(out, c(ctx, e.d.Pool, p)...)
			}
		}
		for i := mine; i < len(out); i++ {
			if out[i].Part == "" {
				out[i].Part = p.Service.Name
			}
		}
	}
	out = append(out, e.waitWarnings(ctx, plans)...)
	return append(out, waitLoops(plans)...)
}

// waitWarnings say what a part's Start after does not do (#881 review): a
// part waited for with no health check is healthy once it kept running 10
// seconds, and a name that is no part of the environment is not waited for.
func (e *Engine) waitWarnings(ctx context.Context, plans []Plan) []Problem {
	var out []Problem
	health := map[uuid.UUID]map[string]string{} // environment: part name to its health check kind
	unread := map[uuid.UUID]bool{}              // environments whose parts could not be read
	for _, p := range plans {
		env := p.Service.EnvironmentID
		if len(p.Snapshot.Settings.WaitFor) == 0 || unread[env] {
			continue
		}
		if health[env] == nil {
			svcs, err := services.InEnvironment(ctx, e.d.Pool, p.Service.WorkspaceID, env)
			if err != nil {
				// Not known is not missing: no part's Start after is
				// said to name nothing (#1195 low items).
				unread[env] = true
				continue
			}
			health[env] = map[string]string{}
			for _, s := range svcs {
				health[env][s.Name] = s.Settings.Health.Kind
			}
			// What this deploy runs, as it will run.
			for _, q := range plans {
				if q.Service.EnvironmentID == env {
					health[env][q.Service.Name] = q.Snapshot.Settings.Health.Kind
				}
			}
		}
		for _, n := range p.Snapshot.Settings.WaitFor {
			kind, ok := health[env][n]
			switch {
			case !ok:
				out = append(out, Problem{What: p.Service.Name + "'s Start it after names " + n + ", which is no part of this environment, so it does not wait for it",
					ToDo: "Correct the name in " + p.Service.Name + "'s Settings, Checking that it works.", Warning: true})
			case kind == "stays-up" || kind == "":
				// No kind saved is stays-up, as Settings.Check makes it.
				out = append(out, Problem{What: p.Service.Name + " waits for " + n + ", which has no health check, so healthy only means it kept running for 10 seconds",
					ToDo: "Give " + n + " a health check in its Settings, Checking that it works, so " + p.Service.Name + " starts once it is ready.", Warning: true})
			}
		}
	}
	return out
}

// waitLoops: parts of one deploy that wait for each other to be healthy
// can never start (#881).
func waitLoops(plans []Plan) []Problem {
	waits := map[string][]string{}
	for _, p := range plans {
		waits[p.Service.Name] = p.Snapshot.Settings.WaitFor
	}
	if loop := WaitLoop(waits); len(loop) > 0 {
		return []Problem{{What: "Its parts wait for each other to be healthy (" + strings.Join(loop, " waits for ") + ")", Matters: "None of them could ever start.",
			ToDo: "In one part's Settings, Checking that it works, take another off Start it after."}}
	}
	return nil
}

// WaitLoop is a loop of parts that wait for each other, by name, as "a, b,
// a"; nil when there is none.
func WaitLoop(waits map[string][]string) []string {
	state := map[string]int{} // 1 on the path, 2 done
	var loop []string
	var visit func(n string, path []string) bool
	visit = func(n string, path []string) bool {
		switch state[n] {
		case 1:
			loop = append(path[slices.Index(path, n):], n)
			return true
		case 2:
			return false
		}
		state[n] = 1
		for _, m := range waits[n] {
			if _, ok := waits[m]; ok && visit(m, append(path, n)) {
				return true
			}
		}
		state[n] = 2
		return false
	}
	names := slices.Sorted(maps.Keys(waits))
	for _, n := range names {
		if visit(n, nil) {
			return loop
		}
	}
	return nil
}

// requiredVars: variables the service needs that are not set, and variables
// whose required reference came out empty (${NAME:?why} with nothing to fill
// it in), which Compose would refuse to start (#1188).
func requiredVars(p Plan) []Problem {
	var out []Problem
	var missing []string
	for _, n := range p.Service.Settings.RequiredVars {
		if _, ok := p.Resolved.Sources[n]; !ok {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		out = append(out, Problem{
			What:    p.Service.Name + " is missing " + strings.Join(missing, ", "),
			Matters: "The app reads these when it starts; without them it usually fails to start or misbehaves.",
			ToDo:    "Set them in " + p.Service.Name + "'s variables, or as shared variables of the environment, then deploy again.",
		})
	}
	if len(p.Unreadable) > 0 {
		out = append(out, Problem{
			What:    p.Service.Name + "'s settings can't be read from its variables: " + strings.TrimSuffix(strings.Join(p.Unreadable, " "), "."),
			Matters: "Its file sets these from variables, and Compose would not start it with these values.",
			ToDo:    "Change the variables to a value that can be read, then deploy again.",
		})
	}
	app := p.Service.Kind == services.KindApp
	var empty, appHold, appWarn []string
	for _, n := range p.Resolved.Unfilled {
		switch {
		case slices.Contains(missing, n):
		case app && slices.Contains(p.Resolved.NoAppAddress, n) && slices.Contains(p.Resolved.SoftUnfilled, n):
			// A shared ${PUBLIC_URL:?...} that lacks nothing else: the part
			// may not read it, so it warns, as any shared value needing the
			// address (#1242).
			appWarn = append(appWarn, n)
		case app && slices.Contains(p.Resolved.NoAppAddress, n):
			// Empty because the app's address is: say so (review of #1221).
			appHold = append(appHold, n)
		default:
			empty = append(empty, n)
		}
	}
	if len(p.Resolved.LimitedAway) > 0 {
		out = append(out, Problem{
			What:    p.Service.Name + " would get no value for " + strings.Join(p.Resolved.LimitedAway, ", "),
			Matters: "These shared variables refer to values limited to other parts, so they are empty for " + p.Service.Name + ". If " + p.Service.Name + " reads them, it gets nothing.",
			ToDo:    "If " + p.Service.Name + " reads them, add it to the parts those values are for; if not, limit these to the parts that do.",
			Warning: true,
		})
	}
	if len(empty) > 0 {
		out = append(out, Problem{
			What:    p.Service.Name + " would get no value for " + strings.Join(empty, ", "),
			Matters: "Each takes its value from another variable that has none, and the app says it cannot start without it.",
			ToDo:    "Give the variables they refer to a value in " + p.Service.Name + "'s variables, or as shared variables of the environment, then deploy again.",
		})
	}
	// An app part whose variable refers to an address that is empty here is
	// held when the variable is the part's own. A shared one, which the part
	// may not read, only warns (#1196, as #1188). For PUBLIC_URL the words
	// name it: the part has no address and no app to take one from (#1216,
	// review of #1221).
	if app {
		var own, shared []string
		for _, n := range p.Resolved.NoAddress {
			isOwn := p.Resolved.Sources[n] == variables.FromService
			switch {
			case slices.Contains(missing, n), slices.Contains(empty, n), slices.Contains(appHold, n), slices.Contains(appWarn, n):
			case slices.Contains(p.Resolved.NoAppAddress, n) && isOwn:
				appHold = append(appHold, n)
			case slices.Contains(p.Resolved.NoAppAddress, n):
				appWarn = append(appWarn, n)
			case isOwn:
				own = append(own, n)
			default:
				shared = append(shared, n)
			}
		}
		slices.Sort(appHold)
		empty := "PUBLIC_URL is empty for " + p.Service.Name + ": it has no address of its own, and no part of its deploy group has one to give it."
		if len(appHold) > 0 {
			out = append(out, Problem{
				What:    p.Service.Name + " has no app address (PUBLIC_URL) for " + strings.Join(appHold, ", "),
				Matters: "They refer to PUBLIC_URL. " + empty,
				ToDo:    "Put " + p.Service.Name + " in the deploy group of its app's web part, or set these variables in " + p.Service.Name + "'s variables, then deploy again.",
			})
		}
		if len(appWarn) > 0 {
			out = append(out, Problem{
				What:    p.Service.Name + " has no app address (PUBLIC_URL) for " + strings.Join(appWarn, ", "),
				Matters: "These shared variables refer to PUBLIC_URL. " + empty + " If " + p.Service.Name + " reads them, it gets no address.",
				ToDo:    "If " + p.Service.Name + " reads them, put it in the deploy group of its app's web part; if not, limit them to the parts that do.",
				Warning: true,
			})
		}
		for _, x := range []struct {
			names []string
			warn  bool
		}{{own, false}, {shared, true}} {
			if len(x.names) > 0 {
				out = append(out, Problem{
					What:    p.Service.Name + " would get no address in " + strings.Join(x.names, ", "),
					Matters: "Each refers to a part's address (PUBLIC_URL or STACKSTEAD_URL_<PART>) that is empty for " + p.Service.Name + ".",
					ToDo:    "Set them to the address in " + p.Service.Name + "'s variables, or put " + p.Service.Name + " in the deploy group of its app's web part, then deploy again.",
					Warning: x.warn,
				})
			}
		}
	}
	return out
}

func (r *deployRun) steps(ctx context.Context) error {
	e, d := r.e, r.d
	bg := context.WithoutCancel(ctx)
	svcs := make([]services.Service, 0, len(d.ServiceIDs))
	for _, id := range d.ServiceIDs {
		s, err := services.Get(ctx, e.d.Pool, actions.Actor{Kind: actions.ActorSystem}, d.WorkspaceID, id)
		if err != nil {
			return stepError{"checks", "A service of this deploy was deleted."}
		}
		svcs = append(svcs, s)
	}
	if err := r.alongStarted(ctx, svcs); err != nil {
		return err
	}
	// Databases come first, so each is up before the parts that use it.
	slices.SortStableFunc(svcs, func(a, b services.Service) int {
		return cmp.Compare(boolInt(b.Kind == services.KindDatabase), boolInt(a.Kind == services.KindDatabase))
	})
	if err := e.d.Pool.QueryRow(bg, `select name, git_branch from environments where id = $1`, d.EnvironmentID).Scan(&r.envName, &r.branch); err != nil {
		return err
	}
	if r.req.retry {
		r.prior = map[string]StepState{}
		if list, err := e.steps.List(bg, d.ID); err == nil {
			for _, s := range list {
				r.prior[s.Key] = s.State
			}
		}
		if r.req.retryFrom != "" {
			r.log("Retrying from the %s step", stepName(r.req.retryFrom))
		}
	}
	if err := r.prepareBuilds(ctx, svcs); err != nil {
		return err
	}
	r.reportStart(bg)
	r.mu.Lock()
	built := maps.Clone(r.images)
	r.mu.Unlock()
	tag := strings.TrimSpace(r.req.Tag)
	plans, err := e.plan(ctx, e.d.Pool, r.req, svcs, tag, built)
	if err != nil {
		var ie *actions.InvalidError
		if errors.As(err, &ie) {
			return r.failStep(ctx, "checks", ie.Message)
		}
		return err
	}
	for _, p := range plans {
		r.secret = append(r.secret, p.Resolved.SecretValues()...)
	}
	snaps := map[uuid.UUID]ServiceSnapshot{}
	for _, p := range plans {
		snaps[p.Service.ID] = p.Snapshot
	}
	// What the deploy is called is the app's own part: a database, cache or
	// search engine deployed with it must not name its version (#902, #2451).
	parts := make([]services.Service, len(plans))
	for i, p := range plans {
		parts[i] = p.Service
	}
	lead := plans[services.Lead(parts)]
	shown := lead.Snapshot.Tag
	if b, ok := built[lead.Service.ID]; ok {
		shown = short(b.Commit)
	}
	raw, _ := json.Marshal(snaps)
	if _, err := e.d.Pool.Exec(bg, `update deployments set snapshot = $3, tag = $4 where workspace_id = $1 and id = $2`, d.WorkspaceID, d.ID, raw, shown); err != nil {
		return err
	}
	server := plans[0].ServerID
	var serverName string
	_ = e.d.Pool.QueryRow(bg, `select name from servers where id = $1`, server).Scan(&serverName)
	r.log("Deploying %s to %s on %s", names(plans), shown, serverName)
	if r.req.rollback != nil && !r.req.refresh {
		for _, p := range plans {
			if note := crossSources(p.Service, built[p.Service.ID], p.Snapshot, "this rollback runs"); note != "" {
				r.log("%s", note)
			}
		}
	}

	// 1. Pre-deploy checks. Warnings are logged; anything else stops the deploy.
	var blocking []string
	for _, p := range e.problems(ctx, plans) {
		if p.Warning {
			r.log("Warning: %s. %s", p.What, p.ToDo)
			continue
		}
		blocking = append(blocking, p.What+". "+p.ToDo)
	}
	if len(blocking) > 0 {
		return r.failStep(ctx, "checks", strings.Join(blocking, " "))
	}
	if err := r.waitedAcross(ctx, plans); err != nil {
		return err
	}
	// unproved holds, for a part, the names of its own database users that its
	// address carries without the user ever having signed in from the app's
	// network (#1825): a failing release step or health check says so (#1869).
	unproved := map[string][]string{}
	jobIn := func(ctx context.Context, kind proto.JobKind, ds proto.DesiredService, old []string, timeout time.Duration) (proto.JobResult, error) {
		res, err := e.job(ctx, server, proto.Job{ID: uuid.NewString(), Kind: kind, Service: ds, Auth: ds.Auth, Old: old, Timeout: timeout})
		if err != nil {
			if ctx.Err() != nil {
				return res, context.Cause(ctx)
			}
			return res, stepError{string(kind), "The server " + serverName + " is not connected. Check it in Servers; deploy again once it is back."}
		}
		if res.Output != "" && kind == proto.JobHealth {
			// What the copy itself wrote before it failed its check: kept
			// with the deploy, since the copy is stopped and Logs has
			// nothing of it (#896).
			r.setTail(strings.Split(strings.TrimRight(res.Output, "\n"), "\n"))
			r.log("The last lines %s wrote:\n%s", ds.Name, strings.TrimRight(res.Output, "\n"))
		} else if res.Output != "" {
			r.log("%s", strings.TrimRight(res.Output, "\n"))
		}
		if !res.OK {
			msg := res.Message
			if msg == "" {
				msg = "the step did not succeed"
			}
			if kind == proto.JobRelease || kind == proto.JobHealth {
				msg = withUnprovedNote(msg, unproved[ds.ID])
			}
			return res, stepError{string(kind), msg}
		}
		return res, nil
	}
	job := func(kind proto.JobKind, ds proto.DesiredService, old []string, timeout time.Duration) (proto.JobResult, error) {
		return jobIn(ctx, kind, ds, old, timeout)
	}

	stopAfter := func(rev int64, ds proto.DesiredService, old []string, timeout time.Duration) (proto.JobResult, error) {
		res, err := e.job(bg, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobStop, Service: ds, Old: old, Timeout: timeout, AfterRevision: rev})
		if err == nil && !res.OK {
			err = stepError{string(proto.JobStop), res.Message}
		}
		return res, err
	}

	// 2. Build the images from Git side by side, then wait for the
	// commits' checks on GitHub before anything changes.
	if err := r.buildImages(ctx, plans, server); err != nil {
		return err
	}
	// A part that shares another's build was planned with an image name of
	// its own, before the build; it runs the image the build made (#729).
	if err := r.useBuiltImages(bg, plans, snaps); err != nil {
		return err
	}
	if err := r.waitChecks(ctx, plans); err != nil {
		return err
	}
	if len(built) > 0 {
		r.reportStep(bg, "Going live")
	}

	// 3. Download the new images (one built here is on the server already).
	var pulls []proto.DesiredService
	for _, p := range plans {
		if !p.Built && !slices.ContainsFunc(pulls, func(ds proto.DesiredService) bool { return ds.Image == p.Desired.Image }) {
			pulls = append(pulls, p.Desired)
		}
	}
	if len(pulls) > 0 {
		if err := r.stage(ctx, "pull", func() error {
			for _, ds := range pulls {
				r.log("Downloading %s", ds.Image)
				if _, err := job(proto.JobPull, ds, nil, 30*time.Minute); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}

	// 3b. The folders each image keeps get their volumes before anything
	// starts (#227). A refresh runs what runs now, as it is.
	if !r.req.refresh {
		if err := r.imageFolders(ctx, plans, server, snaps); err != nil {
			return err
		}
	}

	// The new copies started so far, and how to stop them when the deploy
	// does not go on.
	started := map[uuid.UUID][]string{}
	stopNew := func() {
		for _, p := range plans {
			if names := started[p.Service.ID]; len(names) > 0 {
				r.log("Stopping the new copies of %s; the current version keeps running", p.Service.Name)
				_, _ = e.job(bg, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobStop, Service: p.Desired, Old: names, Timeout: p.Desired.StopGrace + time.Minute})
			}
		}
	}
	// Each service is a step of its own, start:<serviceID>: its new copies
	// start, then they are checked.
	sub := func(p Plan, fn func() error) error {
		key := "start:" + p.Service.ID.String()
		_ = e.steps.Begin(bg, d.ID, key)
		_ = e.steps.Running(bg, d.ID, key)
		err := fn()
		state, msg := StepSucceeded, ""
		var se stepError
		switch {
		case err == nil:
		case errors.As(err, &se):
			state, msg = StepFailed, variables.MaskValues(r.secret, se.msg)
		default:
			state = StepCancelled
		}
		if err != nil || p.Desired.Schedule != "" {
			_ = e.steps.Finish(bg, d.ID, key, state, msg)
		}
		return err
	}
	checked := map[uuid.UUID]bool{}
	check := func(p Plan) error {
		key := "start:" + p.Service.ID.String()
		r.log("Checking %s is healthy (%s)", p.Service.Name, p.Desired.Health.Kind)
		if _, err := job(proto.JobHealth, p.Desired, started[p.Service.ID], p.Desired.Health.Timeout+30*time.Second); err != nil {
			msg := ""
			var se stepError
			if errors.As(err, &se) {
				msg = variables.MaskValues(r.secret, se.msg)
			}
			if lines := r.tailLines(); len(lines) > 0 {
				_ = e.steps.Append(bg, d.ID, key, append([]string{"The last lines " + p.Service.Name + " wrote:"}, lines...))
			}
			_ = e.steps.Finish(bg, d.ID, key, StepFailed, msg)
			return err
		}
		checked[p.Service.ID] = true
		_ = e.steps.Finish(bg, d.ID, key, StepSucceeded, "")
		return nil
	}
	// An app's own MariaDB and MySQL users are made before it first runs
	// (its release step or its start), once per deploy (#96). One that had
	// to take another name than the app's address holds stops the deploy;
	// any other failure is left to the minute's loop, as a database not
	// running yet.
	usersMade := map[uuid.UUID]bool{}
	var rels []release // set below, from the plans
	// current is p as the plans hold it now, after refreshAddress.
	current := func(p Plan) Plan {
		for _, q := range plans {
			if q.Service.ID == p.Service.ID {
				return q
			}
		}
		return p
	}
	// refreshAddress puts the addresses the part's own user changes into the
	// plans and release steps that hold it, so its release step and start sign
	// in as its own user (#1825). Only the address changes: the plan is not
	// made again, so a variable staged since the deploy began does not enter
	// it (#1873).
	refreshAddress := func(p Plan, step string) error {
		auto, err := e.automatic(variables.ForDeploy(databases.TrustForDeploy(ctx), p.Reads), e.d.Pool, p.Service, p.Service.Settings)
		if err != nil {
			e.d.Logf("deployment %s: reading %s's database address again: %v", d.ID, p.Service.Name, err)
			return stepError{step, "Stackstead could not read " + p.Service.Name + "'s database address again after making its database user. Nothing live changed; deploy again."}
		}
		res := current(p).Resolved
		for _, name := range slices.Sorted(maps.Keys(auto)) {
			// Only a PostgreSQL address Stackstead filled: one the app set itself
			// stays, and so does every other value, whatever changed under it.
			if a := auto[name]; a.OwnUser && a.Unproved != "" && res.Sources[name] == variables.FromAutomatic && !slices.Contains(unproved[p.Service.ID.String()], a.Unproved) {
				unproved[p.Service.ID.String()] = append(unproved[p.Service.ID.String()], a.Unproved)
			}
			if old := res.Env[name]; auto[name].OwnUser && res.Sources[name] == variables.FromAutomatic && old != "" && old != auto[name].Value {
				res = res.Swapped(old, auto[name].Value)
			}
		}
		r.secret = append(r.secret, res.SecretValues()...)
		apply := func(q *Plan) {
			if q.Service.ID == p.Service.ID {
				q.Desired.Env, q.Desired.Files, q.Resolved = res.Env, res.Files, res
			}
		}
		for i := range plans {
			apply(&plans[i])
		}
		for i := range rels {
			apply(&rels[i].plan)
		}
		return nil
	}
	makeUsers := func(p Plan, step string) error {
		if e.d.DBUsers == nil || p.Service.Kind == services.KindDatabase || usersMade[p.Service.ID] {
			return nil
		}
		usersMade[p.Service.ID] = true
		refresh, err := e.d.DBUsers(ctx, d.WorkspaceID, p.Service.ID, d.ServiceIDs)
		var named *databases.NamedAgainError
		switch {
		case err == nil:
		case errors.As(err, &named):
			return stepError{"start", named.Words}
		default:
			r.log("Warning: %s's own database user is not made yet (%v); Stackstead tries again every minute", p.Service.Name, err)
		}
		// The plan read the app's address before its new database was there
		// to make a user in, so it holds the owner's login (#1825). Only a
		// part whose address now names a user is read again (#1871).
		if refresh {
			return refreshAddress(p, step)
		}
		return nil
	}
	startOne := func(p Plan) error {
		return sub(p, func() error {
			// A scheduled part gets its own user and the address naming it as
			// well: what is stored as running is what its runs read (#1825).
			if err := makeUsers(p, "start"); err != nil {
				return err
			}
			p = current(p)
			if p.Desired.Schedule != "" {
				r.log("%s runs on its schedule, so no copy starts now", p.Service.Name)
				return nil // scheduled jobs run on their schedule, not all the time
			}
			r.log("Starting %d new cop%s of %s", p.Desired.Replicas, plural(p.Desired.Replicas, "y", "ies"), p.Service.Name)
			res, err := job(proto.JobStart, p.Desired, nil, 5*time.Minute)
			started[p.Service.ID] = res.Containers
			return err
		})
	}

	// 4. A snapshot of each linked PostgreSQL database, then the release
	// step, once per deploy group, while the old version keeps serving.
	rels = r.releases(bg, plans)
	for _, rel := range rels {
		if rel.note != "" {
			r.log("Warning: %s", rel.note)
		}
	}
	// A database's own update has no release step, and its snapshot is
	// taken all the same, before anything stops (#710).
	if len(rels) == 0 && r.req.snapshotSelf {
		if err := r.snapshots(ctx, server); err != nil {
			return err
		}
	}
	if len(rels) > 0 {
		// After, once the deploy ends, whether it worked or not, so what
		// Before began (maintenance mode) always ends (#732).
		// Sent though the deploy was cancelled or replaced meanwhile (#2274).
		after := func(kind proto.JobKind, ds proto.DesiredService, old []string, timeout time.Duration) (proto.JobResult, error) {
			return jobIn(bg, kind, ds, old, timeout)
		}
		defer func() { _ = r.runHook(bg, after, rels, "after") }() // its failure is on its own step
		if err := r.runHook(ctx, job, rels, "before"); err != nil {
			return err
		}
		if err := r.snapshots(ctx, server); err != nil {
			return err
		}
		// A new database the deploy takes along (an app's first deploy)
		// starts, and is healthy, just before the release step, which needs
		// it: its tables are what the step makes (#1195). It has no version
		// before it to keep serving, so starting it early changes nothing
		// anyone uses; it has no data, so it has no snapshot either.
		for _, p := range plans {
			if p.Service.Kind != services.KindDatabase || p.Service.LiveSettings != nil || p.Desired.Schedule != "" {
				continue
			}
			if err := startOne(p); err != nil {
				stopNew()
				return err
			}
			if err := check(p); err != nil {
				stopNew()
				return err
			}
		}
		if r.req.retry && r.prior["release"] == StepSucceeded {
			r.log("The release step succeeded in the earlier attempt, so it does not run again")
		} else if err := r.stage(ctx, "release", func() error {
			for _, rel := range rels {
				if len(rel.cmd) == 0 {
					continue
				}
				if err := makeUsers(rel.plan, "release"); err != nil {
					return err
				}
				rd := releaseSpec(current(rel.plan), rel.cmd)
				r.log("Running the release step in %s: %s", rel.plan.Service.Name, strings.Join(rel.cmd, " "))
				if _, err := job(proto.JobRelease, rd, nil, 30*time.Minute); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			stopNew() // a new database started for it goes no further
			return err
		}
	}

	// A part that waits for others (depends_on: condition: service_healthy,
	// or set by hand) starts once their new copies are healthy; when one
	// never is, it does not start, and its step says why (#881).
	byName := map[string]Plan{}
	for _, p := range plans {
		byName[p.Service.Name] = p
	}
	begun := map[uuid.UUID]bool{}
	var startAfter func(p Plan) error
	startAfter = func(p Plan) error {
		if begun[p.Service.ID] {
			return nil
		}
		begun[p.Service.ID] = true
		for _, n := range p.Snapshot.Settings.WaitFor {
			q, ok := byName[n]
			if !ok || q.Service.ID == p.Service.ID || q.Desired.Schedule != "" {
				continue // not in this deploy (it runs already), or runs only on its schedule
			}
			r.log("%s waits for %s to be healthy", p.Service.Name, n)
			err := startAfter(q)
			if err == nil && !checked[q.Service.ID] {
				err = check(q)
			}
			if err != nil {
				var se stepError
				if !errors.As(err, &se) {
					return err
				}
				why := p.Service.Name + " waits for " + n + ", which did not become healthy, so it did not start."
				key := "start:" + p.Service.ID.String()
				_ = e.steps.Begin(bg, d.ID, key)
				_ = e.steps.Finish(bg, d.ID, key, StepFailed, why)
				return stepError{se.step, strings.TrimSuffix(se.msg, ".") + ". " + why}
			}
			r.log("%s is healthy, so %s starts", n, p.Service.Name)
		}
		if checked[p.Service.ID] {
			return nil // a new database, started before the release step
		}
		return startOne(p)
	}

	// 5 and 6. Start the new copies next to the old ones, then check them.
	if err := r.stage(ctx, "start", func() error {
		for _, p := range plans {
			if checked[p.Service.ID] {
				continue // a new database, started before the release step
			}
			if err := startAfter(p); err != nil {
				return err
			}
			// A database is waited for until healthy before the next part starts (#902).
			if p.Service.Kind == services.KindDatabase && p.Desired.Schedule == "" {
				if err := check(p); err != nil {
					return err
				}
			}
		}
		for _, p := range plans {
			if p.Desired.Schedule != "" || checked[p.Service.ID] {
				continue
			}
			if err := check(p); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		stopNew()
		return err
	}

	// 7. Switch: what was deployed becomes live, and the server gets it.
	// From here on the deploy can no longer be cancelled.
	staged, _ := Pending(bg, e.d.Pool, e.d.Box, d.WorkspaceID, d.EnvironmentID)
	left := 0
	for _, c := range staged {
		if c.ServiceID == nil || slices.ContainsFunc(plans, func(p Plan) bool { return p.Service.ID == *c.ServiceID }) {
			left++
		}
	}
	var switchRev int64
	if err := r.stage(ctx, "switch", func() error {
		if !r.rs.goLive() {
			return context.Cause(ctx)
		}
		tx, err := e.d.Pool.Begin(bg)
		if err != nil {
			return err
		}
		defer func() { _ = tx.Rollback(bg) }()
		if err := r.makeLive(bg, tx, plans, snaps, tag); err != nil {
			return err
		}
		if _, err := tx.Exec(bg, `update services set status = 'running' where workspace_id = $1 and id = any($2)`, d.WorkspaceID, d.ServiceIDs); err != nil {
			return err
		}
		overrides := map[uuid.UUID]proto.DesiredService{}
		for _, p := range plans {
			overrides[p.Service.ID] = p.Desired
			// What runs from now on, until the service's next deploy (#133).
			if err := e.saveRunning(bg, tx, d.WorkspaceID, p.Service.ID, p.Desired); err != nil {
				return err
			}
		}
		r.log("Switching traffic to the new version")
		// The switch is sent before the new version is recorded as live: if it
		// cannot be made or does not reach the server, nothing changes and the
		// old copies keep serving (#135).
		switchRev, err = e.pushDesired(bg, tx, server, overrides)
		if err != nil {
			r.log("The switch did not reach %s: %v", serverName, err)
			return errSwitchNotSent{stepError{"switch", "The switch to the new version did not reach " + serverName + ", so the current version keeps running. Check the server in Servers, then deploy again."}}
		}
		// A failed commit leaves the server with the new version, so its new
		// copies stay; the next change sent to the server brings it back in
		// line with what is recorded.
		//
		// Live from this commit on, whatever happens to the control server next
		// (#141). The last thing before it: this holds the deploy's row, which
		// every line of its log needs from another connection.
		if _, err := tx.Exec(bg, `update deployments set switched_at = now() where workspace_id = $1 and id = $2`, d.WorkspaceID, d.ID); err != nil {
			return err
		}
		return tx.Commit(bg)
	}); err != nil {
		var ns errSwitchNotSent
		if errors.As(err, &ns) {
			stopNew()
			return ns.stepError
		}
		if _, ok := stopReason(ctx, err); ok {
			stopNew()
		}
		return err
	}

	// 8. Stop the old copies after their graceful stop.
	_ = r.stage(bg, "stop", func() error {
		a, _ := e.Actual(server)
		for _, p := range plans {
			if p.Desired.Schedule != "" {
				continue
			}
			// Old lists the copies the brain knows of; the helper also stops any
			// other copy of an older version it finds.
			old := oldCopies(a, p.Desired)
			r.log("Stopping the old copies of %s (up to %s each)", p.Service.Name, p.Desired.StopGrace)
			// The helper stops them only once it has applied the switch (switchRev).
			if _, err := stopAfter(switchRev, p.Desired, old, p.Desired.StopGrace+3*time.Minute); err != nil {
				r.log("The old copies did not all stop cleanly; the server finishes stopping them")
			}
		}
		return nil
	})
	r.reportDeployed(bg, plans)

	reason := "deployed " + shown
	switch {
	case r.req.refresh:
		reason = "started again with its current variables"
	case r.req.rollback != nil:
		reason = "rolled back to " + shown
	}
	if !r.req.IncludeStaged && r.req.rollback == nil && left > 0 {
		reason += fmt.Sprintf("; %d staged change%s %s not included", left, plural(left, "", "s"), plural(left, "was", "were"))
	}
	r.log("Done: %s", reason)
	r.trigger(OutcomeDeployed, reason)
	return nil
}

// errSwitchNotSent is a switch that never reached the server: the new
// copies are stopped again.
type errSwitchNotSent struct{ stepError }

func (e errSwitchNotSent) Unwrap() error { return e.stepError }

// untagged is a tag without the digest a database's is pinned with.
func untagged(tag string) string {
	t, _, _ := strings.Cut(tag, "@")
	return t
}

// makeLive records what was deployed as live, in tx.
func (r *deployRun) makeLive(ctx context.Context, tx pgx.Tx, plans []Plan, snaps map[uuid.UUID]ServiceSnapshot, tag string) error {
	d := r.d
	switch {
	case r.req.refresh:
		// What runs now runs again: nothing live or staged changes.
	case r.req.rollback != nil:
		// Going back: the next deploy starts from the rolled-back version
		// too. An image built from Git leaves the registry tag as it is.
		for _, p := range plans {
			s := snaps[p.Service.ID]
			b, _ := json.Marshal(s.Settings)
			q := `update services set settings = $3, tag = $4, live_settings = $3, live_image = $5, live_tag = $4 where workspace_id = $1 and id = $2`
			if r.req.setImage && !p.Built {
				q = `update services set image = $5, settings = $3, tag = $4, live_settings = $3, live_image = $5, live_tag = $4 where workspace_id = $1 and id = $2`
			}
			if p.Built {
				q = `update services set settings = $3, live_settings = $3, live_image = $5, live_tag = $4 where workspace_id = $1 and id = $2`
			}
			if _, err := tx.Exec(ctx, q, d.WorkspaceID, p.Service.ID, b, s.Tag, s.Image); err != nil {
				return err
			}
		}
	case r.req.IncludeStaged:
		all, first := map[uuid.UUID]ServiceSnapshot{}, map[uuid.UUID]ServiceSnapshot{}
		for _, p := range plans {
			if keepsSharedStaged(r.req, p.Service) {
				first[p.Service.ID] = snaps[p.Service.ID]
			}
		}
		for id, snap := range snaps {
			if _, ok := first[id]; !ok {
				all[id] = snap
			}
		}
		if err := ApplyStaged(ctx, tx, d.WorkspaceID, d.EnvironmentID, all); err != nil {
			return err
		}
		if err := ApplyFirstDeploy(ctx, tx, d.WorkspaceID, d.EnvironmentID, first); err != nil {
			return err
		}
		if tag != "" && !r.req.keepTag {
			// "Deploy a tag": the next deploy keeps that tag instead of going
			// back. An image built from Git has no tag of its own to keep.
			var ids []uuid.UUID
			for _, p := range plans {
				// Only a part that took it: a ready-made part of the group, or a
				// database taken along, keeps its own (#2293).
				if !p.Built && untagged(snaps[p.Service.ID].Tag) == untagged(tag) {
					ids = append(ids, p.Service.ID)
				}
			}
			if _, err := tx.Exec(ctx, `update services set tag = $3 where workspace_id = $1 and id = any($2)`, d.WorkspaceID, ids, tag); err != nil {
				return err
			}
		}
	default:
		// CI, registry and Git deploys change only the image; a first deploy of a service takes all of it.
		for _, p := range plans {
			if r.req.limits != nil && p.Service.LiveSettings != nil {
				// A database's new memory and CPU go live; nothing else staged does.
				if _, err := tx.Exec(ctx, `update services set live_settings = live_settings || jsonb_build_object('memoryBytes', $3::bigint, 'cpu', $4::float8)
					where workspace_id = $1 and id = $2`, d.WorkspaceID, p.Service.ID, p.Snapshot.Settings.MemoryBytes, p.Snapshot.Settings.CPU); err != nil {
					return err
				}
			}
			if p.Service.LiveSettings == nil {
				if err := ApplyFirstDeploy(ctx, tx, d.WorkspaceID, d.EnvironmentID, map[uuid.UUID]ServiceSnapshot{p.Service.ID: p.Snapshot}); err != nil {
					return err
				}
			}
			q := `update services set tag = $3, live_tag = $3, live_image = $4 where workspace_id = $1 and id = $2`
			s := p.Service
			stays := s.LiveSettings != nil && s.Tag != s.LiveTag && p.Snapshot.Image == s.LiveImage && untagged(p.Snapshot.Tag) == untagged(s.LiveTag)
			if p.Built || r.req.Trigger == TriggerGit || r.req.limits != nil || stays {
				// The registry image and tag stay as they are, for when the
				// service goes back to its registry; after a database's own
				// limits deploy, a tag staged for it stays staged (#1034), and
				// so does one staged for a part this deploy gave no new version
				// (#2294).
				q = `update services set live_tag = $3, live_image = $4 where workspace_id = $1 and id = $2`
			}
			if _, err := tx.Exec(ctx, q, d.WorkspaceID, p.Service.ID, p.Snapshot.Tag, p.Snapshot.Image); err != nil {
				return err
			}
		}
	}
	return nil
}

// keepsPGVector refuses a deploy that would run a database whose live
// settings have pgvector without it, on whatever path it came: its vector
// columns need it, and it is never turned off (#1453 review).
func keepsPGVector(s services.Service, snap ServiceSnapshot) error {
	if s.Kind != services.KindDatabase || s.LiveSettings == nil {
		return nil
	}
	var now, then databases.Settings
	_ = json.Unmarshal(s.LiveSettings.Database, &now)
	if !slices.Contains(now.Extensions, "pgvector") {
		return nil
	}
	_ = json.Unmarshal(snap.Settings.Database, &then)
	if slices.Contains(then.Extensions, "pgvector") && proto.PGVectorImage(snap.Image) {
		return nil
	}
	return actions.Invalid(s.Name + " runs with pgvector, and this deploy would run it without: pgvector can't be turned off, its vector columns need it. Nothing was changed.")
}

// keepsDatabaseImage refuses a rollback that would run a database on
// another image, or with other extensions, than it runs now (#1453 review):
// a database rolled back past pgvector's Turn on would run the official
// image on data that holds the vector extension, and could neither be read
// nor backed up. Rolling back within one image (a minor update) goes on.
func keepsDatabaseImage(svcs []services.Service, snaps map[uuid.UUID]ServiceSnapshot) error {
	for _, s := range svcs {
		snap, ok := snaps[s.ID]
		if s.Kind != services.KindDatabase || !ok || s.LiveSettings == nil || s.LiveImage == "" {
			continue
		}
		var now, then databases.Settings
		_ = json.Unmarshal(s.LiveSettings.Database, &now)
		_ = json.Unmarshal(snap.Settings.Database, &then)
		if snap.Image == s.LiveImage && slices.Equal(now.Extensions, then.Extensions) {
			continue
		}
		if slices.Contains(now.Extensions, "pgvector") && !slices.Contains(then.Extensions, "pgvector") {
			return actions.Invalid(s.Name + " can't be rolled back to before pgvector was turned on: pgvector can't be turned off, its vector columns need it.")
		}
		return actions.Invalid(s.Name + " ran another image then (" + snap.Image + "), so it can't be rolled back to it: its data stays on the image it runs now.")
	}
	return nil
}

// crossSources says when a rollback runs an image from the other source
// than the one the service uses now, or "".
func crossSources(s services.Service, b BuiltImage, snap ServiceSnapshot, runs string) string {
	isBuilt := b.Commit != "" || strings.HasPrefix(snap.Image, builtPrefix)
	switch {
	case isBuilt && s.Source.Active != services.SourceGit:
		return s.Name + " deploys from its registry now; " + runs + " the image built from GitHub at " + short(b.Commit)
	case !isBuilt && s.Source.Active == services.SourceGit:
		return s.Name + " builds from GitHub now; " + runs + " the registry image " + snap.Image + ":" + snap.Tag
	}
	return ""
}

// release is a deploy group's release step and the service it runs as.
type release struct {
	cmd           []string
	before, after []string // the group's commands around it (#732)
	plan          Plan
	// note says the part the group names was not found, so it runs in
	// another's image (#1276 review).
	note string
}

// hookJob runs one job on the deploy's server (the release step's way).
type hookJob func(kind proto.JobKind, ds proto.DesiredService, old []string, timeout time.Duration) (proto.JobResult, error)

// runHook runs the groups' Before or After commands (which: "before" or
// "after"), as the release step runs: once, in a one-off copy of the new
// version with the part's variables and volumes, for at most 10 minutes.
func (r *deployRun) runHook(ctx context.Context, job hookJob, rels []release, which string) error {
	var any bool
	for _, rel := range rels {
		if len(map[string][]string{"before": rel.before, "after": rel.after}[which]) > 0 {
			any = true
		}
	}
	if !any {
		return nil
	}
	return r.stage(ctx, which, func() error {
		for _, rel := range rels {
			cmd := map[string][]string{"before": rel.before, "after": rel.after}[which]
			if len(cmd) == 0 {
				continue
			}
			rd := releaseSpec(rel.plan, cmd)
			r.log("Running the %s command in %s: %s", map[string]string{"before": "before-release", "after": "after-deploy"}[which], rel.plan.Service.Name, strings.Join(cmd, " "))
			if _, err := job(proto.JobRelease, rd, nil, 10*time.Minute); err != nil {
				// The job is a release job, but the hook is its own step:
				// the deployment failed there, not at the release step
				// (#1863).
				var se stepError
				if errors.As(err, &se) {
					se.step = which
					return se
				}
				return err
			}
		}
		return nil
	})
}

// releaseSpec is the one-off copy a release step or a group's command runs
// in: the part's, running cmd as written. An entrypoint the part's own
// settings set (an installer's `php artisan teme:installer`) is not put in
// front of it; the image's own entrypoint stays (#1710).
func releaseSpec(p Plan, cmd []string) proto.DesiredService {
	rd := p.Desired
	rd.Command, rd.Entrypoint = cmd, nil
	return rd
}

// mainPart says a part is the app's main one: on the web, not run on a
// schedule, with no entrypoint or command of its own (#1710).
func mainPart(p Plan) bool {
	st := p.Snapshot.Settings
	return st.Port > 0 && st.Schedule == "" && len(st.Entrypoint) == 0 && len(st.Command) == 0
}

// releases are the release steps of the deploy's groups: the group's for a
// deploy of a group, each group's for a deploy of several, none for one
// service on its own (a rollback of one service of a group).
func (r *deployRun) releases(ctx context.Context, plans []Plan) []release {
	return releasesOf(ctx, r.e.d.Pool, r.d.WorkspaceID, r.d.GroupID, r.d.ServiceID, plans)
}

// releasesOf are the release steps of a deploy of group, of service, or of
// the plans' groups when neither is given. The deploy dialog's checks say
// their notes too (#1195 low items).
func releasesOf(ctx context.Context, q db.Querier, ws uuid.UUID, group, service *uuid.UUID, plans []Plan) []release {
	var groups []uuid.UUID
	switch {
	case group != nil:
		groups = []uuid.UUID{*group}
	case service == nil:
		for _, p := range plans {
			if g := p.Service.GroupID; g != nil && !slices.Contains(groups, *g) {
				groups = append(groups, *g)
			}
		}
	}
	var out []release
	for _, gid := range groups {
		g, err := services.GetGroup(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, gid)
		if err != nil || len(g.ReleaseCommand)+len(g.BeforeRelease)+len(g.AfterDeploy) == 0 {
			continue
		}
		inGroup := func(p Plan) bool { return p.Service.GroupID != nil && *p.Service.GroupID == gid }
		// It runs in the app's own image: a part built from the repository
		// first, never a ready-made one of the group (an app's MinIO has no
		// npx) unless the group has nothing else (#1195).
		// The part the group names comes first: the one whose folder
		// holds the migrations (#1267), or the one a person chose, also
		// one running the app's own image (#947).
		i := -1
		if g.ReleasePart != "" {
			i = slices.IndexFunc(plans, func(p Plan) bool { return inGroup(p) && p.Service.Name == g.ReleasePart })
		}
		named := i >= 0
		// Else the app's main part built from the repository, then one
		// with no entrypoint or command of its own, never the first by
		// name only (#1710).
		fromGit := func(p Plan) bool { return inGroup(p) && p.Service.Source.Active == services.SourceGit }
		if i < 0 {
			i = slices.IndexFunc(plans, func(p Plan) bool { return fromGit(p) && mainPart(p) })
		}
		if i < 0 {
			i = slices.IndexFunc(plans, func(p Plan) bool {
				return fromGit(p) && len(p.Snapshot.Settings.Entrypoint) == 0 && len(p.Snapshot.Settings.Command) == 0
			})
		}
		if i < 0 {
			i = slices.IndexFunc(plans, fromGit)
		}
		// None built from the repository (an app its CI builds): the same
		// order among the group's parts.
		if i < 0 {
			i = slices.IndexFunc(plans, func(p Plan) bool { return inGroup(p) && mainPart(p) })
		}
		if i < 0 {
			i = slices.IndexFunc(plans, func(p Plan) bool {
				return inGroup(p) && len(p.Snapshot.Settings.Entrypoint) == 0 && len(p.Snapshot.Settings.Command) == 0
			})
		}
		if i < 0 {
			i = slices.IndexFunc(plans, inGroup)
		}
		if i < 0 {
			i = 0
		}
		var note string
		if g.ReleasePart != "" && !named && len(g.ReleaseCommand) > 0 {
			note = "the release step names " + g.ReleasePart + ", which is not a part in this deploy, so it runs in " +
				plans[i].Service.Name + "'s image. If that image cannot run it, change the step in the app's Settings, New versions"
		}
		out = append(out, release{cmd: g.ReleaseCommand, before: g.BeforeRelease, after: g.AfterDeploy, plan: plans[i], note: note})
	}
	return out
}

// oldCopies names a service's copies that run another version than ds.
func oldCopies(a proto.Actual, ds proto.DesiredService) []string {
	hash := proto.SpecHash(ds)
	var out []string
	for _, s := range a.Services {
		if s.ID != ds.ID {
			continue
		}
		for _, c := range s.Containers {
			if h, _, ok := proto.ParseContainerName(c.Name); ok && h != hash {
				out = append(out, c.Name)
			}
		}
	}
	return out
}

func names(plans []Plan) string {
	var n []string
	for _, p := range plans {
		n = append(n, p.Service.Name)
	}
	return strings.Join(n, ", ")
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}

// RunJob sends one job to a server's helper and waits for its result; logs
// (or nil) receives the job's output as it comes, before the result. Other
// packages run their jobs through it (backups).
func (e *Engine) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error) {
	if logs != nil {
		e.mu.Lock()
		e.logs[j.ID] = logs
		e.mu.Unlock()
		defer func() {
			e.mu.Lock()
			delete(e.logs, j.ID)
			e.mu.Unlock()
		}()
	}
	return e.job(ctx, server, j)
}

// job sends one step to a helper and waits for its result.
func (e *Engine) job(ctx context.Context, server uuid.UUID, j proto.Job) (proto.JobResult, error) {
	wait, err := e.startJob(ctx, server, j)
	if err != nil {
		return proto.JobResult{}, err
	}
	return wait()
}

// StartJob sends a job to a server's helper without waiting for it; the
// returned wait gives its answer. A stream the job uses may be sent right after
// this returns: the helper reads the job before any later frame.
func (e *Engine) StartJob(ctx context.Context, server uuid.UUID, j proto.Job) (func() (proto.JobResult, error), error) {
	return e.startJob(ctx, server, j)
}

// startJob sends one step to a helper; wait gives its result.
func (e *Engine) startJob(ctx context.Context, server uuid.UUID, j proto.Job) (wait func() (proto.JobResult, error), err error) {
	ch := make(chan proto.JobResult, 1)
	e.mu.Lock()
	e.jobs[j.ID] = ch
	e.mu.Unlock()
	forget := func() {
		e.mu.Lock()
		delete(e.jobs, j.ID)
		e.mu.Unlock()
	}
	if err := e.d.Hub.Send(ctx, server, proto.TypeJob, j); err != nil {
		forget()
		return nil, err
	}
	return func() (proto.JobResult, error) {
		defer forget()
		limit := j.Timeout + time.Minute
		select {
		case r := <-ch:
			return r, nil
		case <-time.After(limit):
			return proto.JobResult{ID: j.ID, Step: string(j.Kind), Message: fmt.Sprintf("the server did not finish this step within %s", limit)}, nil
		case <-ctx.Done():
			return proto.JobResult{}, ctx.Err()
		}
	}, nil
}

// RegisterActions adds deploy.start and deploy.rollback to reg.
func (e *Engine) RegisterActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "deploy.start", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				GroupID   *uuid.UUID
				ServiceID *uuid.UUID
				Tag       string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			req := Request{WorkspaceID: c.WorkspaceID, GroupID: in.GroupID, ServiceID: in.ServiceID, Tag: in.Tag, Trigger: TriggerDashboard, IncludeStaged: true, Actor: c.Actor}
			id, err := e.Create(ctx, tx, req)
			if err != nil {
				return actions.Result{}, err
			}
			svcs, _, _ := coveredParts(ctx, tx, req) // the kept parts were left out (#1563 item 6)
			return actions.Result{
				Output:      map[string]any{"deploymentId": id},
				Activity:    activityEntry("Started a deploy of "+serviceNames(svcs), "deployment", id),
				AfterCommit: func() { e.Start(id) },
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "deploy.request", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				GroupID   *uuid.UUID
				ServiceID *uuid.UUID
				// ProjectID deploys the whole app, built on GitHub (#1800).
				ProjectID *uuid.UUID
				Tag       string
				Source    string
				Run       string // the workflow run's link
				// Digests are what the workflow built, by part name (#1800).
				Digests map[string]string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if in.ProjectID != nil {
				return e.requestApp(ctx, tx, c, *in.ProjectID, in.Tag, in.Source, in.Run, in.Digests)
			}
			req := Request{WorkspaceID: c.WorkspaceID, GroupID: in.GroupID, ServiceID: in.ServiceID, Tag: in.Tag, Trigger: TriggerCI, Source: in.Source, CIRun: in.Run, Actor: c.Actor}
			id, err := e.Create(ctx, tx, req)
			if err != nil {
				return actions.Result{}, err
			}
			svcs, _, _ := coveredParts(ctx, tx, withGroup(ctx, tx, req)) // the kept parts were left out (#1563 item 6)
			return actions.Result{
				Output:      map[string]any{"deploymentId": id},
				Activity:    activityEntry("Deploy of "+serviceNames(svcs)+" to "+strings.TrimSpace(in.Tag)+" requested from CI", "deployment", id),
				AfterCommit: func() { e.Start(id) },
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "deploy.promote", Risk: actions.RiskHigh, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				FromServiceID   *uuid.UUID
				FromGroupID     *uuid.UUID
				ToEnvironmentID uuid.UUID
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			from, fromEnv, err := targets(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: in.FromServiceID, GroupID: in.FromGroupID, Actor: c.Actor})
			if err != nil {
				return actions.Result{}, err
			}
			to, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, in.ToEnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			src, err := projects.GetEnvironment(ctx, tx, c.Actor, c.WorkspaceID, fromEnv)
			if err != nil {
				return actions.Result{}, err
			}
			if src.ProjectID != to.ProjectID || src.ID == to.ID {
				return actions.Result{}, actions.Invalid("Promote to another environment of the same project.")
			}
			// A preview runs a pull request's code, built apart and walled: it
			// is never taken into another copy (#1306, Opus review of 4c-2b).
			var preview *int
			if err := tx.QueryRow(ctx, `select pull_request from environments where id = $1`, src.ID).Scan(&preview); err != nil {
				return actions.Result{}, err
			}
			if preview != nil {
				return actions.Result{}, actions.Invalid("This copy is the preview of pull request #" + strconv.Itoa(*preview) + ": its code is never promoted. Merge the pull request and deploy that.")
			}
			dest, err := services.InEnvironment(ctx, tx, c.WorkspaceID, to.ID)
			if err != nil {
				return actions.Result{}, err
			}
			byName := map[string]services.Service{}
			for _, s := range dest {
				byName[s.Name] = s
			}
			var fromServer uuid.UUID
			if err := tx.QueryRow(ctx, `select server_id from environments where id = $1`, src.ID).Scan(&fromServer); err != nil {
				return actions.Result{}, err
			}
			// A server with another processor can't run a copied image (exec
			// format error): the same commit is built there instead (#593).
			var fromArch, toArch string
			_ = tx.QueryRow(ctx, `select coalesce(arch, '') from servers where id = $1`, fromServer).Scan(&fromArch)
			_ = tx.QueryRow(ctx, `select coalesce(s.arch, '') from servers s join environments e on e.server_id = s.id where e.id = $1`, to.ID).Scan(&toArch)
			rebuild := fromArch != "" && toArch != "" && fromArch != toArch

			// Each destination part's own exact image first (#137): a built
			// image by its ID, or the registry tag pinned to its digest.
			type unit struct {
				group   *uuid.UUID
				ids     []uuid.UUID
				tags    map[uuid.UUID]string
				images  map[uuid.UUID]BuiltImage
				commit  string
				hasCopy bool
			}
			units := map[uuid.UUID]*unit{} // by destination group, or by part when it has none
			var order []uuid.UUID
			var parts []string
			var dests []services.Service
			for _, s := range from {
				t, ok := byName[s.Name]
				if !ok {
					return actions.Result{}, actions.Invalid(to.Name + " has no service called " + s.Name + ".")
				}
				dests = append(dests, t)
				if s.LiveTag == "" {
					return actions.Result{}, actions.Invalid(s.Name + " in " + src.Name + " has not been deployed yet, so there is nothing to promote.")
				}
				key := t.ID
				if t.GroupID != nil {
					key = *t.GroupID
				}
				u := units[key]
				if u == nil {
					u = &unit{group: t.GroupID, tags: map[uuid.UUID]string{}, images: map[uuid.UUID]BuiltImage{}}
					units[key] = u
					order = append(order, key)
				}
				u.ids = append(u.ids, t.ID)
				if strings.HasPrefix(s.LiveImage, builtPrefix) {
					// Built here from Git: the same image, by its ID, copied
					// from the server it runs on when the other one lacks it.
					b, ok := builtImageOf(ctx, tx, c.WorkspaceID, s.ID, s.LiveImage+":"+s.LiveTag)
					if !ok {
						return actions.Result{}, actions.Invalid(s.Name + " in " + src.Name + " runs an image whose record is missing, so it cannot be promoted. Deploy it again first.")
					}
					b.CheckRunID = 0
					if rebuild {
						b = BuiltImage{Commit: b.Commit, Repo: b.Repo, RepoID: b.RepoID, InstallationID: b.InstallationID}
					} else {
						u.hasCopy = true
					}
					u.images[t.ID] = b
					u.commit = b.Commit
					parts = append(parts, s.Name+" "+short(b.Commit))
					continue
				}
				tag := s.LiveTag
				if e.d.Digest != nil && !strings.Contains(tag, "@") {
					d, err := e.d.Digest(ctx, c.WorkspaceID, s.LiveImage+":"+tag)
					if err != nil {
						return actions.Result{}, actions.Invalid("Could not read the exact image of " + s.Name + " from its registry: " + err.Error())
					}
					tag += "@" + d
				}
				u.tags[t.ID] = tag
				shown, _, _ := strings.Cut(tag, "@")
				parts = append(parts, s.Name+" "+shown)
			}
			// Then one deployment for each destination deploy group, so its
			// release step runs once, and one for each part on its own.
			var reqs []Request
			batch := uuid.Must(uuid.NewV7()) // one deploy of the app, in the Deployments tab (#901)
			// A part waited for deploys before the part waiting (#881).
			order = keysInWaitOrder(order, dests)
			for _, key := range order {
				u := units[key]
				req := Request{WorkspaceID: c.WorkspaceID, Trigger: TriggerPromote, Actor: c.Actor, Source: "from " + src.Name, Commit: u.commit, tags: u.tags, batch: &batch}
				if u.group != nil {
					req.GroupID = u.group
				} else {
					req.ServiceID = &u.ids[0]
				}
				if len(u.images) > 0 {
					req.images = u.images
				}
				if u.hasCopy {
					req.copyFrom = fromServer
				}
				if rebuild && len(u.images) > 0 {
					req.Source = "from " + src.Name + ", built again for " + toArch
				}
				reqs = append(reqs, req)
			}
			ids, err := e.createAll(ctx, tx, reqs)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"deploymentIds": ids},
				Activity: activityEntry("Promoted "+strings.Join(parts, ", ")+" from "+src.Name+" to "+to.Name, "environment", to.ID),
				AfterCommit: func() {
					for _, id := range ids {
						e.Start(id)
					}
				},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "deploy.rollback", Risk: actions.RiskHigh, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DeploymentID uuid.UUID
				How          string // copy or rebuild, when the image is no longer on the server
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			old, err := Get(ctx, tx, c.WorkspaceID, in.DeploymentID)
			if err != nil {
				return actions.Result{}, err
			}
			req, summary, err := e.rollbackRequest(ctx, tx, c, old, in.How)
			if err != nil {
				return actions.Result{}, err
			}
			id, err := e.Create(ctx, tx, req)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:      map[string]any{"deploymentId": id},
				Activity:    activityEntry(summary, "deployment", id),
				AfterCommit: func() { e.Start(id) },
			}, nil
		},
	})

	e.registerBatchActions(reg)
	e.registerPipelineActions(reg)
	e.registerSnapshotActions(reg)
	e.registerRestartActions(reg)
	e.registerStatementsAction(reg)
	e.registerDBUpdateActions(reg)
	e.registerPGVectorAction(reg)
	e.registerRedisSettingsAction(reg)
	e.registerClickHouseLogsAction(reg)
	e.registerDatabaseControlActions(reg)
	e.registerStopActions(reg)
	e.registerArchiveAction(reg)
	e.reg = reg
}

func serviceNames(svcs []services.Service) string {
	var n []string
	for _, s := range svcs {
		n = append(n, s.Name)
	}
	if len(n) == 0 {
		return "the service"
	}
	return strings.Join(n, ", ")
}

func activityEntry(summary, kind string, id uuid.UUID) activity.Entry {
	return activity.Entry{Summary: summary, TargetKind: kind, TargetID: id.String()}
}

// ClearBuildCache has a server's helper remove its build cache and returns
// how many bytes that freed. The helper waits for running builds first.
func (e *Engine) ClearBuildCache(ctx context.Context, serverID uuid.UUID) (int64, error) {
	res, err := e.job(ctx, serverID, proto.Job{ID: uuid.NewString(), Kind: proto.JobClearCache, Timeout: clearCacheTimeout})
	if err != nil {
		return 0, err
	}
	if !res.OK {
		return 0, errors.New(res.Message) // the helper's own sentence
	}
	return res.FreedBytes, nil
}

// RestartProxy has a server's helper restart its web proxy and load its
// routes again (issue 455).
func (e *Engine) RestartProxy(ctx context.Context, serverID uuid.UUID) error {
	res, err := e.job(ctx, serverID, proto.Job{ID: uuid.NewString(), Kind: proto.JobProxyRestart, Timeout: 2 * time.Minute})
	if err != nil {
		return err
	}
	if !res.OK {
		return errors.New(res.Message) // the helper's own sentence
	}
	return nil
}

// DiskClear has a server's helper remove the given images, each only if it
// is still one nothing uses when the helper looks again, and says what it
// removed and what it kept (#845).
func (e *Engine) DiskClear(ctx context.Context, serverID uuid.UUID, images []string) (proto.DiskCleared, error) {
	res, err := e.job(ctx, serverID, proto.Job{ID: uuid.NewString(), Kind: proto.JobDiskClear, Timeout: proto.DiskJobTimeout, DiskClear: &proto.DiskClear{Images: images}})
	if err != nil {
		return proto.DiskCleared{}, err
	}
	if !res.OK || res.Cleared == nil {
		return proto.DiskCleared{}, errors.New(res.Message) // the helper's own sentence
	}
	return *res.Cleared, nil
}

// clearCacheTimeout is how long a helper may take to clear its build cache,
// most of it waiting for the builds that were running to finish.
const clearCacheTimeout = time.Hour

// BuildImage has a server's helper build one image for deployment dep, with
// the build's output kept in its step (b.StepKey), and returns the image's
// ID.
// The step waits while the build waits for a slot on the server, and runs
// once the helper says the build started.
func (e *Engine) BuildImage(ctx context.Context, server, dep uuid.UUID, b proto.BuildJob, timeout time.Duration) (string, error) {
	return e.buildImage(ctx, server, dep, b, timeout, nil)
}

// buildImage is BuildImage, with follow given the build's lines as they
// come (#925).
func (e *Engine) buildImage(ctx context.Context, server, dep uuid.UUID, b proto.BuildJob, timeout time.Duration, follow func([]string)) (string, error) {
	key := b.StepKey
	if err := e.steps.Begin(ctx, dep, key); err != nil {
		return "", err
	}
	id := uuid.NewString()
	e.mu.Lock()
	e.builds[id] = stepID{dep, key}
	if follow != nil {
		e.follow[id] = follow
	}
	e.mu.Unlock()
	defer func() {
		e.mu.Lock()
		delete(e.builds, id)
		delete(e.follow, id)
		e.mu.Unlock()
	}()
	res, err := e.job(ctx, server, proto.Job{ID: id, Kind: proto.JobBuild, Build: &b, Timeout: timeout})
	after := context.WithoutCancel(ctx)
	switch {
	case err != nil && ctx.Err() != nil:
		// The deploy was cancelled or replaced: the server stops the build
		// too, so its build slot is free at once.
		go func() {
			cctx, cancel := context.WithTimeout(after, time.Minute)
			defer cancel()
			_, _ = e.job(cctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobCancel, Target: id, Timeout: 30 * time.Second})
		}()
		_ = e.steps.Finish(after, dep, key, StepCancelled, "")
		return "", err
	case err != nil:
		_ = e.steps.Finish(after, dep, key, StepFailed, "The server could not be asked to build: "+err.Error())
		return "", err
	case !res.OK:
		_ = e.steps.Finish(after, dep, key, StepFailed, res.Message)
		return "", errors.New(res.Message) // the helper's own sentence
	}
	if err := e.steps.Finish(after, dep, key, StepSucceeded, ""); err != nil {
		return "", err
	}
	return res.Digest, nil
}

// personBehind is the person a deploy is theirs for: one acting from the
// dashboard or with their own token (or through the assistant). A deploy
// token, GitHub or the registry acts as the system and names nobody.
// tokenBehind is the API token that started a deploy, when one did (#1339).
func tokenBehind(a actions.Actor) *uuid.UUID {
	if a.TokenID == uuid.Nil {
		return nil
	}
	id := a.TokenID
	return &id
}

func personBehind(a actions.Actor) *uuid.UUID {
	if a.UserID == uuid.Nil || a.Kind != actions.ActorPerson && a.Kind != actions.ActorAssistant {
		return nil
	}
	id := a.UserID
	return &id
}

// copiesShareFiles warns when a part with a volume runs more than one copy
// (#789): every copy, on the same server, uses the same files. That is fine
// when each copy writes files of its own, and not when two could write the
// same file at once. A warning, never a refusal.
func copiesShareFiles(p Plan) []Problem {
	st := p.Snapshot.Settings
	if p.Desired.Replicas > 0 {
		st.Replicas = p.Desired.Replicas // as read from its variables (#1236)
	}
	if st.Replicas <= 1 || st.OneCopyAtATime || len(st.Volumes) == 0 {
		return nil
	}
	var names []string
	for _, v := range st.Volumes {
		if !v.ReadOnly {
			names = append(names, v.Name)
		}
	}
	if len(names) == 0 {
		return nil // copies that only read share nothing they could clash on
	}
	return []Problem{{
		What:    fmt.Sprintf("%s runs %d copies that use the same files in %s", p.Service.Name, st.Replicas, strings.Join(names, ", ")),
		Matters: "That is fine when each copy writes files of its own (uploads under their own names). If two copies could write the same file at once, one can overwrite the other.",
		ToDo:    "Keep it if each copy writes its own files. Otherwise run one copy, or turn on One copy at a time.",
		Warning: true,
	}}
}

// boolInt is 1 for true, for sorting.
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// newLinkedDatabases lists the databases the services are linked to that
// were added but never deployed: a dashboard deploy takes them along and
// starts them first, so a part is never started against a database that
// does not exist yet (#902).
func newLinkedDatabases(ctx context.Context, q db.Querier, ws uuid.UUID, svcs []services.Service) ([]services.Service, error) {
	ids := make([]uuid.UUID, 0, len(svcs))
	for _, s := range svcs {
		ids = append(ids, s.ID)
	}
	rows, err := q.Query(ctx, `select distinct d.id from database_links l join services d on d.id = l.database_id
		join services s on s.id = l.service_id
		where l.service_id = any($1) and d.workspace_id = $2 and d.kind = 'database' and d.live_settings is null
		and d.environment_id = s.environment_id and d.id <> all($1) order by d.id`, ids, ws)
	if err != nil {
		return nil, err
	}
	dbs, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	var out []services.Service
	for _, id := range dbs {
		d, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, id)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// alongStarted stops a later deployment of an app's deploy when a new
// database an earlier one was taking along never started (that one failed
// or was cancelled first): its parts would start against a database that is
// not there (#977). Nothing changes for them; they keep what they run. Only
// the databases in the deployment's own takenAlong set count, never every
// database a part of it is linked to (#1878).
func (r *deployRun) alongStarted(ctx context.Context, svcs []services.Service) error {
	if len(r.req.takenAlong) == 0 {
		return nil
	}
	missing, err := newLinkedDatabases(ctx, r.e.d.Pool, r.d.WorkspaceID, svcs)
	if err != nil {
		return err
	}
	var names []string
	for _, m := range missing {
		if r.req.takenAlong[m.ID] {
			names = append(names, m.Name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	db := strings.Join(names, ", ")
	return r.failStep(ctx, "checks", "The new database "+db+" never started, because the deploy before this one, which was starting it, did not finish. "+
		serviceNames(svcs)+" was not started against a database that is not there, and nothing about it changed. Fix what stopped the deploy before, then deploy again.")
}

// waitedAcross stops a later deployment of an app's deploy when a part it
// waits for was in an earlier one that did not end healthy: that part never
// became healthy, so this one does not start (#881). Nothing changes for it.
func (r *deployRun) waitedAcross(ctx context.Context, plans []Plan) error {
	if r.d.BatchID == nil {
		return nil
	}
	here := map[string]bool{}
	for _, p := range plans {
		here[p.Service.Name] = true
	}
	waits := map[string][]string{}
	for _, p := range plans {
		for _, n := range p.Snapshot.Settings.WaitFor {
			if !here[n] {
				waits[n] = append(waits[n], p.Service.Name)
			}
		}
	}
	if len(waits) == 0 {
		return nil
	}
	rows, err := r.e.d.Pool.Query(ctx, `select s.name from deployments d join services s on s.id = any(d.service_ids)
		where d.workspace_id = $1 and d.batch_id = $2 and d.id <> $3 and d.status <> 'succeeded' and s.name = any($4)
		  and not exists (select 1 from deployments l where l.workspace_id = $1 and s.id = any(l.service_ids) and l.status = 'succeeded'
		    and l.created_at > d.created_at)`,
		r.d.WorkspaceID, *r.d.BatchID, r.d.ID, slices.Collect(maps.Keys(waits)))
	if err != nil {
		return err
	}
	failed, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil || len(failed) == 0 {
		return err
	}
	slices.Sort(failed)
	n := failed[0]
	return r.failStep(ctx, "checks", strings.Join(waits[n], " and ")+" waits for "+n+", whose deploy in this deploy of the app has not succeeded, so it did not start. Nothing about it changed. Deploy "+n+" first.")
}

// refuseActive refuses when a deploy of any of the parts is queued, running
// or waiting: two at once restart what the first one is starting (#908), and
// a rollback beside a deploy can leave the parts on different versions
// (#977). The caller holds the parts' locks (lockParts), so no deploy of
// them can be written between this check and its own write.
func refuseActive(ctx context.Context, q db.Querier, ws uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	var name string
	var id uuid.UUID
	err := q.QueryRow(ctx, `select s.name, d.id from deployments d join services s on s.id = any(d.service_ids)
		where d.workspace_id = $1 and d.status in ('queued', 'running', 'waiting') and s.id = any($2)
		order by s.name, d.created_at desc, d.id limit 1`, ws, ids).Scan(&name, &id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return &RunningError{DeploymentID: id, refusal: actions.InvalidError{
		Message: "A deploy of " + name + " is already running. Wait for it to finish, then try again. If it is stuck, cancel it from Deployments first."}}
}

// RefuseUpgrading refuses any deploy or restore of a database moving to a new version,
// or of a part that uses one, whoever starts it (#1507 review). A deploy
// would run the database again on its old volume while its files are copied,
// or start its parts there, so what they write would stay behind on a volume
// the switch leaves. The deploy can be made again once the move has ended.
func RefuseUpgrading(ctx context.Context, q db.Querier, ws uuid.UUID, ids []uuid.UUID) error {
	if len(ids) == 0 {
		return nil
	}
	// The parts' deploy locks, until q's transaction ends: an upgrade's start
	// takes them too (databases.refuseDeploying), so this check and what the
	// caller writes next (a deploy, a restore's claim) cannot interleave with
	// it. They are taken again by a deploy that holds them already.
	if err := lockParts(ctx, q, slices.Clone(ids)); err != nil {
		return err
	}
	var name string
	err := q.QueryRow(ctx, `select s.name from database_upgrade_runs r join services s on s.id = r.database_id
		where r.workspace_id = $1 and r.kind = 'upgrade' and r.state = 'running'
			and (r.database_id = any($2) or exists (select 1 from database_links l where l.database_id = r.database_id and l.service_id = any($2)))
		order by s.name limit 1`, ws, ids).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return actions.Invalid(name + " is moving to a new version, so it and the parts that use it are not deployed until that ends. Deploy again once it has.")
}

// RunningError refuses a deploy because another deploy of the same parts is
// queued, running or waiting (#977). The API answers it with 409 and code
// deploy_running, with the running deployment's id, so a caller can tell
// "try again shortly" from "your request is wrong" (#1341). It unwraps to
// the actions.InvalidError it always was, so every place that shows an
// invalid action's words (the assistant, MCP, a failed step) still does.
type RunningError struct {
	DeploymentID uuid.UUID
	refusal      actions.InvalidError
}

func (e *RunningError) Error() string { return e.refusal.Message }

// Unwrap gives the refusal as an actions.InvalidError.
func (e *RunningError) Unwrap() error { return &e.refusal }

// lockParts locks each part (in one fixed order, so two deploys cannot wait on
// each other) until this transaction ends. A check and the write that follows
// it then cannot interleave with another deploy or retry of the same parts:
// the second waits, then sees the first's deployment (#926, #956, #977). A
// transaction takes all its parts in one call: locking more later, out of
// order, could deadlock. ids is sorted in place.
func lockParts(ctx context.Context, q db.Querier, ids []uuid.UUID) error {
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	ids = slices.Compact(ids)
	for _, id := range ids {
		if _, err := q.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('deploy_overlap:' || $1::text, 0))`, id); err != nil {
			return err
		}
	}
	return nil
}

// setTail keeps a failed copy's last lines with the run.
func (r *deployRun) setTail(lines []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.tail = lines
}

// tailLines are the lines setTail kept.
func (r *deployRun) tailLines() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.tail)
}

// failTailText is the last n kept lines as text, or "" when there are none.
func (r *deployRun) failTailText(n int) string {
	lines := r.tailLines()
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// rollbackTargets says which parts a rollback to old covers. The deploy's own
// group is used while it still holds only parts the deploy had; otherwise
// the parts of the snapshot that are still there, each in the group it is in
// now (their release steps run for it) or on its own.
func (e *Engine) rollbackTargets(ctx context.Context, q db.Querier, req *Request, old Deployment, snaps map[uuid.UUID]ServiceSnapshot) error {
	if old.GroupID != nil {
		// Keep the group only when it still holds exactly the parts of the
		// snapshot that still exist: a part that left the group would
		// otherwise be skipped and stay on its newer version (#927).
		if members, err := services.InGroup(ctx, q, req.WorkspaceID, *old.GroupID); err == nil && len(members) > 0 &&
			!slices.ContainsFunc(members, func(s services.Service) bool { _, ok := snaps[s.ID]; return !ok }) {
			inGroup := make(map[uuid.UUID]bool, len(members))
			for _, m := range members {
				inGroup[m.ID] = true
			}
			whole := true
			for id := range snaps {
				if inGroup[id] {
					continue
				}
				if s, err := services.Get(ctx, q, req.Actor, req.WorkspaceID, id); err == nil && s.EnvironmentID == old.EnvironmentID {
					whole = false // still there, but no longer in the group
					break
				}
			}
			if whole {
				return nil
			}
		}
	}
	var here []uuid.UUID
	for id := range snaps {
		s, err := services.Get(ctx, q, req.Actor, req.WorkspaceID, id)
		if err != nil || s.EnvironmentID != old.EnvironmentID {
			continue // deleted since, or moved to another environment
		}
		here = append(here, s.ID)
	}
	if len(here) == 0 {
		return actions.Invalid("Everything that deploy ran has been deleted since, so there is nothing left to roll back.")
	}
	slices.SortFunc(here, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	req.GroupID, req.ServiceID, req.ServiceIDs = nil, nil, here
	if len(here) == 1 {
		req.ServiceID, req.ServiceIDs = &here[0], nil
	}
	return nil
}

// rollbackRequest is the deploy that brings back what old ran, and what the
// Activity says of it. how is copy or rebuild, for an image built from Git
// that is no longer on the server.
func (e *Engine) rollbackRequest(ctx context.Context, tx pgx.Tx, c actions.Call, old Deployment, how string) (Request, string, error) {
	if old.Status != StatusSucceeded || old.Snapshot == nil {
		return Request{}, "", actions.Invalid("Only a deployment that succeeded can be rolled back to.")
	}
	var snaps map[uuid.UUID]ServiceSnapshot
	if err := json.Unmarshal(old.Snapshot, &snaps); err != nil {
		return Request{}, "", err
	}
	if how != "" && how != "copy" && how != "rebuild" {
		return Request{}, "", actions.Invalid("Choose how to bring the image back: copy it from another server, or rebuild it from its commit.")
	}
	req := Request{WorkspaceID: c.WorkspaceID, GroupID: old.GroupID, ServiceID: old.ServiceID, ServiceIDs: old.ServiceIDs, Trigger: TriggerRollback, Actor: c.Actor, rollback: snaps, rollbackOf: &old.ID}
	// The snapshot runs for the parts it has that are still there, in
	// the group each is in now, or on its own: a part that left the
	// group the deploy was made in is not refused for it (#892).
	if err := e.rollbackTargets(ctx, tx, &req, old, snaps); err != nil {
		return Request{}, "", err
	}
	svcs, _, _ := targets(ctx, tx, req)
	if err := keepsDatabaseImage(svcs, snaps); err != nil {
		return Request{}, "", err
	}
	// The Activity names the parts the rollback really changes: a kept
	// converted part is left out of it, as it is of a deploy (#1605).
	named := svcs
	if covered, _, err := coveredParts(ctx, tx, req); err == nil {
		named = covered
	}
	summary := "Rolled back " + serviceNames(named) + " to " + old.Tag
	// A database whose older deploy recorded only a moving tag ("18") would
	// be pinned to what that tag is today: it stays as it runs, and that is
	// said (#1764).
	for _, s := range svcs {
		snap, ok := snaps[s.ID]
		if ok && s.Kind == services.KindDatabase && !strings.Contains(snap.Tag, "@") && strings.Contains(s.LiveTag, "@") {
			snap.Tag = s.LiveTag
			snaps[s.ID] = snap
			summary += "; " + s.Name + " keeps the version it runs, as that deploy did not record its own"
		}
	}

	// Images built from Git run as they were: the server is asked
	// whether it still has each one, by its image ID.
	built := map[uuid.UUID]BuiltImage{}
	for id, b := range old.Images {
		if _, ok := snaps[id]; ok && b.Digest != "" {
			b.CheckRunID = 0
			built[id] = b
		}
	}
	if len(built) > 0 {
		var server uuid.UUID
		var serverName string
		if err := tx.QueryRow(ctx, `select s.id, s.name from environments e join servers s on s.id = e.server_id where e.id = $1`, old.EnvironmentID).Scan(&server, &serverName); err != nil {
			return Request{}, "", err
		}
		missing, err := e.missingImages(ctx, server, built)
		if err != nil {
			return Request{}, "", actions.Invalid("The server " + serverName + " is not connected, so it cannot be asked whether it still has the image to roll back to. Check it in Servers.")
		}
		if len(missing) > 0 {
			var names, commits, digests []string
			for _, s := range svcs {
				if missing[s.ID] {
					names = append(names, s.Name)
					commits = append(commits, short(built[s.ID].Commit))
					digests = append(digests, built[s.ID].Digest)
				}
			}
			switch how {
			case "":
				held, err := serversWith(ctx, tx, c.WorkspaceID, server, digests)
				if err != nil {
					return Request{}, "", err
				}
				from := []string{}
				for _, h := range held {
					from = append(from, h.name)
				}
				return Request{}, "", &ImageMissingError{Service: strings.Join(names, ", "), Commit: strings.Join(slices.Compact(commits), ", "),
					Server: serverName, Choices: []string{"copy", "rebuild"}, CopyFrom: from}
			case "copy":
				held, err := serversWith(ctx, tx, c.WorkspaceID, server, digests)
				if err != nil {
					return Request{}, "", err
				}
				if len(held) == 0 {
					return Request{}, "", actions.Invalid("No other server has this image. Rebuild it from its commit instead.")
				}
				req.copyFrom = held[0].id
				summary += ", copied from " + held[0].name
			case "rebuild":
				for id := range missing {
					b := built[id]
					b.Image, b.Digest = "", ""
					built[id] = b
				}
				shown := strings.Join(slices.Compact(commits), ", ")
				req.label = "Rebuilt " + shown + " (not the original image)"
				summary += ", rebuilt from " + shown + ", not the original image"
			}
		}
		req.images, req.Commit = built, old.CommitSHA
	}
	summary += fmt.Sprintf(" (deployment of %s). Database changes were not undone, and variables keep their current values.", utcWhen(old.CreatedAt))
	for _, s := range svcs {
		if note := crossSources(s, built[s.ID], snaps[s.ID], "this runs"); note != "" {
			summary += " " + note + "."
		}
	}
	return req, summary, nil
}

// MySQLHelperCheck stops a deploy of a MariaDB or MySQL part, or of an app
// linked to one, on a server whose helper is connected and cannot do such
// a part's jobs (#1463 item 5): it would run the part and refuse its
// users, so the app would start with a user that is never made. runs says
// whether the server's helper is known and can.
func MySQLHelperCheck(runs func(server uuid.UUID) (known, can bool)) Check {
	return func(ctx context.Context, q db.Querier, p Plan) []Problem {
		if known, can := runs(p.ServerID); !known || can {
			return nil
		}
		var part string
		if p.Service.Kind == services.KindDatabase {
			if d, err := databases.Of(p.Service); err == nil && databases.MySQLLike(d.Engine) {
				part = p.Service.Name
			}
		} else {
			err := q.QueryRow(ctx, `select d.name from database_links l join services d on d.id = l.database_id
				where l.service_id = $1 and d.settings->'database'->>'engine' in ('mariadb', 'mysql') order by d.name limit 1`, p.Service.ID).Scan(&part)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				// Not known, so not let through as if it had none (#1463 item 37).
				return []Problem{{
					What:    "Stackstead could not check whether " + p.Service.Name + " uses a MariaDB or MySQL database: " + err.Error() + ".",
					Matters: "This server's helper is too old for one, and the deploy would start an app that cannot sign in.",
					ToDo:    "Deploy again in a minute.",
				}}
			}
		}
		if part == "" {
			return nil
		}
		return []Problem{{
			What:    "This server's helper is too old to run " + part + ", a MariaDB or MySQL database.",
			Matters: "It would start the database but could not make the apps' users or back it up, so " + p.Service.Name + " would not sign in.",
			ToDo:    proto.UpdateForMySQLWords,
		}}
	}
}
