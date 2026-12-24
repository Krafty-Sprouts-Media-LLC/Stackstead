// Deployment records with their capped log, the trigger log, and scheduled
// job runs.
package deploys

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Limits on what is kept.
const (
	LogMax      = 1 << 20 // a deployment log keeps its first and last 512 KB
	TriggerKeep = 500     // trigger log entries per group or service
	RunsKeep    = 100     // scheduled runs per service
)

// Trigger is what started a deployment.
type Trigger string

// Triggers.
const (
	TriggerDashboard Trigger = "dashboard"
	TriggerCI        Trigger = "ci"
	TriggerRegistry  Trigger = "registry"
	TriggerRollback  Trigger = "rollback"
	TriggerPromote   Trigger = "promote"
	TriggerGit       Trigger = "git"     // a push to GitHub, or Re-run on GitHub
	TriggerRestore   Trigger = "restore" // a restore switching to restored data
	TriggerRefresh   Trigger = "refresh" // started again with its variables read again (a database password change)
	TriggerPreview   Trigger = "preview" // a pull request's preview at its commit (#1306), only through the previews engine
)

// Status is where a deployment is.
type Status string

// Statuses.
const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusWaiting   Status = "waiting" // for a person's choice (deploy.snapshot_choice)
	StatusSucceeded Status = "succeeded"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

// Deployment is one deploy of a service or group.
type Deployment struct {
	ID            uuid.UUID
	WorkspaceID   uuid.UUID
	EnvironmentID uuid.UUID
	GroupID       *uuid.UUID
	ServiceID     *uuid.UUID
	ServiceIDs    []uuid.UUID
	Trigger       Trigger
	Tag           string
	Status        Status
	FailedStep    string
	Reason        string
	Snapshot      json.RawMessage // map of service id to ServiceSnapshot
	Log           string
	StartedBy     string
	// StartedByUser is the person behind it: one who deployed from the
	// dashboard or with their own token. GitHub, CI and the registry name
	// nobody.
	StartedByUser *uuid.UUID
	// StartedByToken is the API token that started it, when one did
	// (#1339). Written only; deploy tokens read it in their own list.
	StartedByToken *uuid.UUID
	CreatedAt      time.Time
	StartedAt      *time.Time
	FinishedAt     *time.Time
	// Source is where the deployed image came from: services.SourceRegistry
	// or services.SourceGit. Empty is saved as the registry.
	Source string
	// CommitSHA is the commit a deployment from Git built; empty otherwise.
	CommitSHA string
	// CommitMessage is the first line of the pushed commit's message, at most
	// 200 characters; empty for a deployment not made from a push.
	CommitMessage string
	// Branch is the branch a push came from, kept when the deployment is
	// made (#859); empty for a deployment not made from a push, and for
	// older ones.
	Branch string
	// Images are the images built from Git for this deployment, by service.
	Images map[uuid.UUID]BuiltImage
	// WaitChecks is false once someone chose to go live without waiting for
	// GitHub checks; nil follows each service's setting.
	WaitChecks *bool
	// Delivery is the GitHub webhook delivery that queued it.
	Delivery string
	// Label says what the deploy is when its tag does not, for example
	// "Rebuilt 1e77b03 (not the original image)".
	Label string
	// BatchID is shared by the deployments started together as one deploy
	// of an app (#901); nil for one started on its own.
	BatchID *uuid.UUID
	// BuiltOn is "github" when the images were built by the app's GitHub
	// workflow (#1800), else empty. CIRun is the link to the workflow run
	// that asked for the deploy, when its call said which.
	BuiltOn string
	CIRun   string
	// RollbackOf is the deployment a rollback brought back.
	RollbackOf *uuid.UUID
}

// FirstLine is a commit message's first line, trimmed, at most 200 characters.
func FirstLine(msg string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(msg), "\n")
	line = strings.TrimSpace(line)
	if r := []rune(line); len(r) > 200 {
		line = string(r[:200])
	}
	return line
}

// BuiltImage is an image built from Git for one service of a deployment.
type BuiltImage struct {
	Image          string `json:"image"`            // repository and tag, stackstead/...
	Digest         string `json:"digest,omitempty"` // Docker's image ID on the server, once built
	Commit         string `json:"commit"`
	Repo           string `json:"repo"` // owner/name
	RepoID         int64  `json:"repoId"`
	InstallationID int64  `json:"installationId"`
	CheckRunID     int64  `json:"checkRunId,omitempty"` // the service's check on GitHub
}

// Create records a new (queued) deployment.
func Create(ctx context.Context, q db.Querier, d Deployment) (uuid.UUID, error) {
	// A preview deploys only its pull request's commit, through the previews
	// engine (#1306): never by hand, a push or anything else. 00132 holds it
	// in the database too, with the exact commit.
	var preview *int
	if err := q.QueryRow(ctx, `select pull_request from environments where id = $1`, d.EnvironmentID).Scan(&preview); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, err
	}
	if preview != nil && d.Trigger != TriggerPreview {
		return uuid.Nil, actions.Invalid("This copy is the preview of pull request #" + strconv.Itoa(*preview) + ": it deploys only that pull request's commits, never by hand.")
	}
	if preview == nil && d.Trigger == TriggerPreview {
		return uuid.Nil, errors.New("only a preview copy deploys a pull request's commit")
	}
	id := uuid.Must(uuid.NewV7())
	if d.ServiceIDs == nil {
		d.ServiceIDs = []uuid.UUID{}
	}
	if d.Source == "" {
		d.Source = services.SourceRegistry
	}
	var images []byte
	if d.Images != nil {
		var err error
		if images, err = json.Marshal(d.Images); err != nil {
			return uuid.Nil, err
		}
	}
	_, err := q.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, group_id, service_id, service_ids, trigger, tag, snapshot, started_by, source, commit_sha, image_digests, delivery, label, commit_message, started_by_user, batch_id, rollback_of, started_by_token, git_branch, built_on, ci_run)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, nullif($12, ''), $13, nullif($14, ''), nullif($15, ''), $16, $17, $18, $19, $20, nullif($21, ''), nullif($22, ''), nullif($23, ''))`,
		id, d.WorkspaceID, d.EnvironmentID, d.GroupID, d.ServiceID, d.ServiceIDs, d.Trigger, d.Tag, d.Snapshot, d.StartedBy, d.Source, d.CommitSHA, images, d.Delivery, d.Label, FirstLine(d.CommitMessage), d.StartedByUser,
		d.BatchID, d.RollbackOf, d.StartedByToken, d.Branch, d.BuiltOn, d.CIRun)
	return id, err
}

const depCols = `id, workspace_id, environment_id, group_id, service_id, service_ids, trigger, tag, status, coalesce(failed_step, ''), coalesce(reason, ''),
	snapshot, log, started_by, created_at, started_at, finished_at, source, coalesce(commit_sha, ''), image_digests, wait_checks, coalesce(delivery, ''), coalesce(label, ''), commit_message,
	batch_id, rollback_of, started_by_user, coalesce(git_branch, '')`

func scanDep(r pgx.Row) (Deployment, error) {
	var d Deployment
	var images []byte
	err := r.Scan(&d.ID, &d.WorkspaceID, &d.EnvironmentID, &d.GroupID, &d.ServiceID, &d.ServiceIDs, &d.Trigger, &d.Tag, &d.Status, &d.FailedStep, &d.Reason,
		&d.Snapshot, &d.Log, &d.StartedBy, &d.CreatedAt, &d.StartedAt, &d.FinishedAt, &d.Source, &d.CommitSHA, &images, &d.WaitChecks, &d.Delivery, &d.Label, &d.CommitMessage,
		&d.BatchID, &d.RollbackOf, &d.StartedByUser, &d.Branch)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deployment{}, projects.ErrNotFound
	}
	if err == nil && images != nil {
		err = json.Unmarshal(images, &d.Images)
	}
	return d, err
}

// Get returns one deployment. Callers check project access through its environment.
func Get(ctx context.Context, q db.Querier, wsID, id uuid.UUID) (Deployment, error) {
	return scanDep(q.QueryRow(ctx, `select `+depCols+` from deployments where workspace_id = $1 and id = $2`, wsID, id))
}

// ForService returns a service's newest deployments (its own and its group's).
func ForService(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID, limit int) ([]Deployment, error) {
	rows, err := q.Query(ctx, `select `+depCols+` from deployments where workspace_id = $1 and $2 = any(service_ids)
		order by created_at desc limit $3`, wsID, serviceID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Deployment, error) { return scanDep(r) })
}

// listCols are depCols without the log and the settings snapshot, which a
// list never shows: the workspace's list is polled every few seconds.
var listCols = strings.Replace(depCols, "snapshot, log,", "null::jsonb, ''::text,", 1)

// ForWorkspace lists a workspace's deployments in the given environments,
// newest first: those made before before (when set) and with the given
// status (when not empty), at most limit.
func ForWorkspace(ctx context.Context, q db.Querier, wsID uuid.UUID, envIDs []uuid.UUID, before *time.Time, status Status, limit int) ([]Deployment, error) {
	rows, err := q.Query(ctx, `select `+listCols+` from deployments
		where workspace_id = $1 and environment_id = any($2)
		and ($3::timestamptz is null or created_at < $3) and ($4 = '' or status = $4)
		order by created_at desc limit $5`, wsID, envIDs, before, string(status), limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Deployment, error) { return scanDep(r) })
}

// SetStatus moves a deployment on; finished statuses set finished_at.
func SetStatus(ctx context.Context, q db.Querier, wsID, id uuid.UUID, s Status, failedStep, reason string) error {
	_, err := q.Exec(ctx, `update deployments set status = $3, failed_step = nullif($4, ''), reason = nullif($5, ''),
		started_at = case when $3 = 'running' and started_at is null then now() else started_at end,
		finished_at = case when $3 in ('succeeded', 'failed', 'cancelled') then now() else finished_at end
		where workspace_id = $1 and id = $2`, wsID, id, s, failedStep, reason)
	return err
}

// FailInterrupted marks every deployment still queued or running as failed,
// with reason; one whose new version was live already succeeded. The control
// server calls it when it starts, so a deploy cut short by a restart does not
// look as if it is still going.
func FailInterrupted(ctx context.Context, q db.Querier, reason string) (int64, error) {
	// Its new version was live already, and only the old copies were still to
	// stop: it succeeded, and the server finishes stopping them (#141).
	live, err := q.Exec(ctx, `update deployments set status = 'succeeded', finished_at = now() where status = 'running' and switched_at is not null`)
	if err != nil {
		return 0, err
	}
	if n := live.RowsAffected(); n > 0 {
		if _, err := q.Exec(ctx, `update deployment_steps s set finished_at = now(),
				state = case when s.state = 'running' or s.key = 'stop' then 'succeeded' else 'skipped' end from deployments d
			where d.id = s.deployment_id and d.switched_at is not null and d.status = 'succeeded' and s.state in ('running', 'waiting')`); err != nil {
			return 0, err
		}
	}
	// One still queued in an environment a move holds was waiting for the
	// move: queued, it ran no step, so nothing changed, and it is said how to
	// go on (#1388 item 2). A running one may have started before the move
	// did, and keeps the plain words.
	waited, err := q.Exec(ctx, `update deployments d set status = 'failed', reason = $1, finished_at = now()
		where d.status = 'queued' and not `+moves.NotMovingSQL("d.environment_id"), MoveInterruptedReason)
	if err != nil {
		return 0, err
	}
	tag, err := q.Exec(ctx, `update deployments set status = 'failed', reason = $1, finished_at = now() where status in ('queued', 'running', 'waiting')`, reason)
	return waited.RowsAffected() + tag.RowsAffected(), err
}

// MoveInterruptedReason is why a deploy that waited for a move ended when
// the control server restarted.
const MoveInterruptedReason = "The control server restarted while this deploy waited for its app's move to end; nothing changed. Deploy again once the move ends."

var leftOut = regexp.MustCompile(`\n\[\.\.\. (\d+) lines left out \.\.\.\]\n`)

// AppendLog adds text (already masked) to a deployment's log. Past LogMax
// the log keeps its first half and its newest half, and says how many lines
// were left out between them.
func AppendLog(ctx context.Context, q db.Querier, wsID, id uuid.UUID, add string) error {
	// In a transaction of its own, so the row lock holds until the write:
	// a build's steps are said while the deploy says other things (#925),
	// and two appends at once must not lose either's lines.
	if b, ok := q.(interface {
		Begin(context.Context) (pgx.Tx, error)
	}); ok {
		return pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error { return appendLog(ctx, tx, wsID, id, add) })
	}
	return appendLog(ctx, q, wsID, id, add)
}

func appendLog(ctx context.Context, q db.Querier, wsID, id uuid.UUID, add string) error {
	var cur string
	if err := q.QueryRow(ctx, `select log from deployments where workspace_id = $1 and id = $2 for update`, wsID, id).Scan(&cur); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `update deployments set log = $3 where workspace_id = $1 and id = $2`, wsID, id, capLog(cur, add))
	return err
}

func capLog(cur, add string) string {
	if len(cur)+len(add) <= LogMax {
		return cur + add
	}
	half := LogMax / 2
	var head, tail string
	dropped := 0
	if loc := leftOut.FindStringSubmatchIndex(cur); loc != nil {
		head, tail = cur[:loc[0]], cur[loc[1]:]
		dropped, _ = strconv.Atoi(cur[loc[2]:loc[3]])
	} else {
		head = cur
		if len(head) > half {
			cut := strings.LastIndexByte(head[:half], '\n') + 1
			if cut <= 0 {
				cut = half
			}
			head, tail = head[:cut], head[cut:]
		}
	}
	tail += add
	for len(tail) > half {
		nl := strings.IndexByte(tail, '\n')
		if nl < 0 || nl+1 >= len(tail) {
			tail = tail[len(tail)-half:]
			dropped++
			break
		}
		tail = tail[nl+1:]
		dropped++
	}
	return strings.TrimRight(head, "\n") + fmt.Sprintf("\n[... %d lines left out ...]\n", dropped) + tail
}

// Trigger log outcomes.
const (
	OutcomeDeployed   = "deployed"
	OutcomeNothingNew = "nothing new"
	OutcomeIgnored    = "ignored"
	OutcomeFailed     = "failed"
	OutcomeQueued     = "queued"
)

// TriggerEvent is one deploy request or registry check, with what came of it.
type TriggerEvent struct {
	ID           uuid.UUID  `json:"id"`
	WorkspaceID  uuid.UUID  `json:"-"`
	GroupID      *uuid.UUID `json:"groupId"`
	ServiceID    *uuid.UUID `json:"serviceId"`
	At           time.Time  `json:"at"`
	Source       string     `json:"source"`  // dashboard, CI, registry
	Outcome      string     `json:"outcome"` // deployed, nothing new, ignored, failed, queued
	Reason       string     `json:"reason"`
	DeploymentID *uuid.UUID `json:"deploymentId"`
}

// LogTrigger records an event (its reason already masked) and keeps the
// newest TriggerKeep for its group or service.
func LogTrigger(ctx context.Context, q db.Querier, e TriggerEvent) error {
	if e.ID == uuid.Nil {
		e.ID = uuid.Must(uuid.NewV7())
	}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	// A registry check that finds nothing new keeps one line, moved to the time
	// of the last check, so a check every minute does not bury the deploys (#892).
	if e.Outcome == OutcomeNothingNew && e.Source == "registry" {
		tag, err := q.Exec(ctx, `update trigger_events set at = $4, reason = $5 where workspace_id = $1 and group_id is not distinct from $2
			and service_id is not distinct from $3 and source = 'registry' and outcome = $6`, e.WorkspaceID, e.GroupID, e.ServiceID, e.At, e.Reason, OutcomeNothingNew)
		if err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			return nil
		}
	}
	if _, err := q.Exec(ctx, `insert into trigger_events (id, workspace_id, group_id, service_id, at, source, outcome, reason, deployment_id)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, e.ID, e.WorkspaceID, e.GroupID, e.ServiceID, e.At, e.Source, e.Outcome, e.Reason, e.DeploymentID); err != nil {
		return err
	}
	_, err := q.Exec(ctx, `delete from trigger_events where workspace_id = $1 and group_id is not distinct from $2 and service_id is not distinct from $3
		and id not in (select id from trigger_events where workspace_id = $1 and group_id is not distinct from $2 and service_id is not distinct from $3
			order by at desc, id desc limit $4)`, e.WorkspaceID, e.GroupID, e.ServiceID, TriggerKeep)
	return err
}

// Triggers returns a group's or service's newest trigger log entries.
func Triggers(ctx context.Context, q db.Querier, wsID uuid.UUID, groupID, serviceID *uuid.UUID, limit int) ([]TriggerEvent, error) {
	rows, err := q.Query(ctx, `select id, group_id, service_id, at, source, outcome, reason, deployment_id from trigger_events
		where workspace_id = $1 and group_id is not distinct from $2 and service_id is not distinct from $3 order by at desc, id desc limit $4`,
		wsID, groupID, serviceID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TriggerEvent, error) {
		var e TriggerEvent
		e.WorkspaceID = wsID
		err := r.Scan(&e.ID, &e.GroupID, &e.ServiceID, &e.At, &e.Source, &e.Outcome, &e.Reason, &e.DeploymentID)
		return e, err
	})
}

// Run is one finished scheduled job run.
type Run struct {
	ID         uuid.UUID `json:"id"`
	StartedAt  time.Time `json:"startedAt"`
	FinishedAt time.Time `json:"finishedAt"`
	ExitCode   *int      `json:"exitCode"`
	Outcome    string    `json:"outcome"`
	Output     string    `json:"output"`
}

// RecordRun stores a run the helper reported (its output already masked)
// and keeps the newest RunsKeep for the service.
func RecordRun(ctx context.Context, q db.Querier, wsID uuid.UUID, r proto.JobRun) error {
	svc, err := uuid.Parse(r.ServiceID)
	if err != nil {
		return projects.ErrNotFound
	}
	var code *int
	if r.Outcome != proto.RunSkipped {
		code = &r.ExitCode
	}
	if _, err := q.Exec(ctx, `insert into job_runs (id, workspace_id, service_id, started_at, finished_at, exit_code, outcome, output)
		select $1, $2, $3, $4, $5, $6, $7, $8 where exists (select 1 from services where workspace_id = $2 and id = $3)`,
		uuid.Must(uuid.NewV7()), wsID, svc, r.StartedAt, r.FinishedAt, code, r.Outcome, r.Output); err != nil {
		return err
	}
	_, err = q.Exec(ctx, `delete from job_runs where workspace_id = $1 and service_id = $2 and id not in
		(select id from job_runs where workspace_id = $1 and service_id = $2 order by started_at desc limit $3)`, wsID, svc, RunsKeep)
	return err
}

// Runs returns a scheduled job's newest runs.
func Runs(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID, limit int) ([]Run, error) {
	rows, err := q.Query(ctx, `select id, started_at, finished_at, exit_code, outcome, output from job_runs
		where workspace_id = $1 and service_id = $2 order by started_at desc limit $3`, wsID, serviceID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Run])
}

// TokenEntry is one deployment as a deploy token lists it (#1339): what it
// is and how it went, and what kind of starter it had, never who.
type TokenEntry struct {
	ID         uuid.UUID  `json:"deploymentId"`
	Status     Status     `json:"status"`
	Tag        string     `json:"tag"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	// StartedBy is thisToken, anotherToken (any other API token, or a CI
	// deploy made before tokens were recorded), person (the dashboard, a
	// rollback or a promote, or the assistant for a person) or automatic (a
	// push, the registry, a restore switching to restored data, a restart
	// with variables read again), grouped as the engine groups them.
	StartedBy string `json:"startedBy"`
}

// ForToken lists target's newest deployments for a deploy token, newest
// first: those made for the target itself (its deploy group or service),
// the same ones the token reads one by one.
func ForToken(ctx context.Context, q db.Querier, ws, target, token uuid.UUID, limit int) ([]TokenEntry, error) {
	rows, err := q.Query(ctx, `select id, status, tag, created_at, finished_at,
			case when started_by_token = $3 then 'thisToken'
				when started_by_token is not null or trigger = 'ci' then 'anotherToken'
				when trigger in ('git', 'registry', 'restore', 'refresh', 'preview') then 'automatic'
				else 'person' end
		from deployments where workspace_id = $1 and (group_id = $2 or service_id = $2)
		order by created_at desc, id desc limit $4`, ws, target, token, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TokenEntry, error) {
		var e TokenEntry
		err := r.Scan(&e.ID, &e.Status, &e.Tag, &e.StartedAt, &e.FinishedAt, &e.StartedBy)
		return e, err
	})
}
