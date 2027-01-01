// Previews follow their pull requests (#1306 step 3, decision 0019, "What
// starts one", "Who is trusted", "Limits", "Outside pull requests"). A
// delivery only marks a pull request to be read again (Nudge); the engine
// reads it from GitHub by the repository's id and acts on what it is now,
// so deliveries out of order, redelivered or missed change nothing.
//
// This step decides what each pull request gets: no preview, waiting for
// an owner or admin, waiting for room, or ready to be made. Making,
// deploying and deleting the copy come with the next step, with the
// server's walls around a preview; until then a preview stays "ready".
package previews

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// A preview's states. Those from "making" on are the next step's.
const (
	StateNew             = "new"              // nudged, not read yet
	StateOff             = "off"              // no preview: previews are off, or need an app domain
	StateWaitingApproval = "waiting_approval" // outside: waits for an owner or admin to allow its commit
	StateNotApproved     = "not_approved"     // nobody answered in 7 days
	StateDeclined        = "declined"         // an owner or admin declined this commit
	StateNever           = "never"            // outside, and the app's rule is never
	StateWaiting         = "waiting"          // waits for room: the app's or the server's limit
	StateReady           = "ready"            // may be made (or deploy its new commit)
	StateClosed          = "closed"           // closed or retargeted: deleted at remove_at
)

// holding is true of a preview that counts against the limits: one that
// is ready, or has a copy in any state (one waiting for a new approval,
// or closed and kept for 3 days, too). One whose copy could not be made
// ("failed" with none) holds no place.
const holding = `(state in ('ready', 'making', 'building', 'running') or environment_id is not null)`

// started are the states in which a copy was made: an approval is used up.
var started = map[string]bool{"making": true, "building": true, "running": true, "failed": true}

// PerServer is the most previews one server runs, across apps (decision
// 0019, question 6).
const PerServer = 4

const (
	approvalLasts = 24 * time.Hour     // an approval whose build hasn't started lapses
	requestLasts  = 7 * 24 * time.Hour // a request nobody answers lapses
	accessLasts   = 3 * 24 * time.Hour // a pull request GitHub won't show is deleted after
)

// Engine follows pull requests.
type Engine struct {
	Pool *pgxpool.Pool
	// Pull reads a pull request as an installation (github.Access.Pull).
	Pull func(ctx context.Context, installationID, repoID int64, number int) (github.PullRequest, error)
	// Box seals the copies' variables.
	Box *secrets.Box
	// Gone tells a server what it runs now, once a preview's copy is
	// deleted (deploys.Engine.PushDesired): its containers stop, and the
	// helper removes the preview's network, firewall rules and volumes. Its
	// app-domain DNS records are removed then too (the record sync).
	Gone func(ctx context.Context, server uuid.UUID) error
	// Deploy deploys a preview's copy at its commit
	// (deploys.Engine.DeployPreview). Nil: copies are made but not deployed.
	Deploy func(ctx context.Context, ws, env uuid.UUID, sha string) (uuid.UUID, error)
	// Comment writes a pull request's one preview comment
	// (github.Access.PreviewComment). Nil: pull requests are told nothing.
	Comment func(ctx context.Context, installationID, repoID int64, number int, id int64, body string) (int64, error)
	// DetailsURL is a deployment's page in the dashboard, linked from the
	// comment on a private repository.
	DetailsURL func(ws, dep uuid.UUID) string
	// Open lists a repository's open pull requests for the daily check
	// (github.Access.OpenPulls). Nil: each pull request is read on its own
	// once a day instead.
	Open func(ctx context.Context, installationID, repoID int64, etag string) ([]github.PullRequest, string, bool, error)
	Now  func() time.Time
	Logf func(string, ...any)
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func (e *Engine) logf(format string, args ...any) {
	if e.Logf != nil {
		e.Logf(format, args...)
	}
}

// Nudge marks pull request number of repository repoID to be read again,
// for each app that previews it: one whose previews are on and whose
// copied-from copy builds from that repository, or one that already has a
// preview of it (so a close is never missed when previews were switched
// off). It runs in the delivery's transaction.
//
// Repositories are matched by id, whichever of the workspace's
// installations delivered: a repository moved to another account is read
// from then on through the installation that now sends its deliveries
// (owner's review of #1378, 3).
func Nudge(ctx context.Context, q db.Querier, installationID, repoID int64, number int) (string, error) {
	rows, err := q.Query(ctx, `select distinct e.workspace_id, e.project_id from services s join environments e on e.id = s.environment_id
		join github_installations i on i.installation_id = $1 and i.workspace_id = e.workspace_id and i.removed_at is null
		where s.source->>'active' = 'git' and (s.source->'git'->>'repoId')::bigint = $2 and e.pull_request is null
		union
		select p.workspace_id, p.project_id from previews p where p.repo_id = $2 and p.number = $3
		  and (p.installation_id = $1 or exists (select 1 from github_installations i
			where i.installation_id = $1 and i.workspace_id = p.workspace_id and i.removed_at is null))`, installationID, repoID, number)
	if err != nil {
		return "", err
	}
	type app struct{ ws, project uuid.UUID }
	apps, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (app, error) {
		var a app
		return a, r.Scan(&a.ws, &a.project)
	})
	if err != nil {
		return "", err
	}
	n := 0
	for _, a := range apps {
		tag, err := q.Exec(ctx, `update previews set sync_due = true, installation_id = $4 where project_id = $1 and repo_id = $2 and number = $3`,
			a.project, repoID, number, installationID)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() > 0 {
			n++
			continue
		}
		r, err := Get(ctx, q, a.ws, a.project)
		if err != nil {
			return "", err
		}
		if !r.On || r.From == nil {
			continue
		}
		var builds bool
		if err := q.QueryRow(ctx, `select exists (select 1 from services s where s.environment_id = $1 and s.source->>'active' = 'git'
			and (s.source->'git'->>'repoId')::bigint = $2)`, *r.From, repoID).Scan(&builds); err != nil {
			return "", err
		}
		if !builds {
			continue
		}
		tag, err = q.Exec(ctx, `insert into previews (id, workspace_id, project_id, installation_id, repo_id, repo, number, head_sha, state, sync_due)
			values ($1, $2, $3, $4, $5, '', $6, '', $7, true) on conflict (project_id, number) do nothing`,
			uuid.Must(uuid.NewV7()), a.ws, a.project, installationID, repoID, number, StateNew)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			// The app's preview #number is of another repository: previews
			// were copied from a copy that built it.
			if tag, err = takeOver(ctx, q, a.project, installationID, repoID, number); err != nil {
				return "", err
			}
		}
		n += int(tag.RowsAffected())
	}
	if n == 0 {
		return "ignored: no app previews this repository's pull requests", nil
	}
	return "previews will read pull request #" + strconv.Itoa(number), nil
}

// takeOver gives the app's preview #number, of a repository previews are no
// longer copied from, to repository repoID's pull request. One with a copy,
// or one whose copy may be being made, is deleted first: until then the
// page says why the new one has none, and Tick hands the row over after
// (owner's review of #1378, 6).
func takeOver(ctx context.Context, q db.Querier, project uuid.UUID, installationID, repoID int64, number int) (pgconn.CommandTag, error) {
	tag, err := q.Exec(ctx, `update previews set installation_id = $3, repo_id = $4, repo = '', title = '', author = '', head_sha = '', head_message = '',
			outside = false, outside_reason = '', approved_sha = '', approved_at = null, asked_at = null, state = $5, reason = '', closed_at = null,
			remove_at = null, remake = false, access_lost_at = null, note = '', sync_due = true, retry_at = null, sync_failures = 0, server_id = null,
			opened_at = now(), updated_at = now()
			, next_repo_id = null, next_installation_id = null
		where project_id = $1 and number = $2 and repo_id <> $4 and environment_id is null and state not in ('ready', 'making', 'building', 'running', 'failed')`,
		project, number, installationID, repoID, StateNew)
	if err != nil || tag.RowsAffected() > 0 {
		return tag, err
	}
	_, err = q.Exec(ctx, `update previews set sync_due = true, next_repo_id = $3, next_installation_id = $4,
			note = 'Pull request #' || number || ' of the repository previews now come from gets its preview once this one is deleted.'
		where project_id = $1 and number = $2 and repo_id <> $3`, project, number, repoID, installationID)
	return pgconn.CommandTag{}, err
}

// commentEvery is how often the comments due are looked for.
const commentEvery = 5 * time.Second

// Run follows pull requests until ctx ends: the nudged ones every few
// seconds, and the waiting ones and lapses every 15 seconds. The comments on
// pull requests are written beside them: a GitHub that does not answer holds up
// no preview (#1432).
func (e *Engine) Run(ctx context.Context) {
	var beside sync.WaitGroup
	defer beside.Wait()
	beside.Go(func() {
		t := time.NewTicker(commentEvery)
		defer t.Stop()
		for {
			e.Comments(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	})
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	last := time.Time{}
	for {
		e.SyncDue(ctx)
		e.CopiesDue(ctx)
		if time.Since(last) >= 15*time.Second {
			if err := e.Tick(ctx); err != nil {
				e.logf("previews: %v", err)
			}
			if err := e.DailyCheck(ctx); err != nil {
				e.logf("previews: the daily check: %v", err)
			}
			last = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// SyncDue reads every nudged pull request.
func (e *Engine) SyncDue(ctx context.Context) {
	rows, err := e.Pool.Query(ctx, `select id from previews where sync_due and (retry_at is null or retry_at <= now()) order by updated_at limit 100`)
	if err != nil {
		e.logf("previews: %v", err)
		return
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		e.logf("previews: %v", err)
		return
	}
	for _, id := range ids {
		if err := e.Sync(ctx, id); err != nil {
			e.logf("preview %s: %v", id, err)
			// Read again later: a failed read never loses what a delivery
			// said (a close, a new commit), also when it failed because the
			// control server is stopping. The wait doubles from a minute
			// to at most an hour.
			if _, rerr := e.Pool.Exec(context.WithoutCancel(ctx), `update previews set sync_due = true, sync_failures = sync_failures + 1,
					retry_at = now() + least(interval '1 minute' * power(2, least(sync_failures, 6)), interval '1 hour')
				where id = $1`, id); rerr != nil {
				e.logf("preview %s: %v", id, rerr)
			}
		}
	}
}

// Sync reads one preview's pull request from GitHub and acts on what it
// is now. When GitHub can't be read nothing changes: SyncDue reads it
// again later, and so does the next delivery.
func (e *Engine) Sync(ctx context.Context, id uuid.UUID) error {
	var inst, repo int64
	var number int
	err := e.Pool.QueryRow(ctx, `update previews set sync_due = false where id = $1 and sync_due returning installation_id, repo_id, number`, id).
		Scan(&inst, &repo, &number)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	pr, err := e.Pull(ctx, inst, repo, number)
	if err != nil {
		if errors.Is(err, github.ErrAccessRemoved) || github.IsNotFound(err) {
			// Tick deletes the preview when this lasts 3 days.
			if _, lerr := e.Pool.Exec(context.WithoutCancel(ctx), `update previews set access_lost_at = coalesce(access_lost_at, now()) where id = $1`, id); lerr != nil {
				e.logf("preview %s: %v", id, lerr)
			}
		}
		return fmt.Errorf("could not read pull request #%d from GitHub: %w", number, err)
	}
	if pr.Base.Repo.ID != repo || pr.Number != number {
		return fmt.Errorf("GitHub answered for another pull request (%d #%d)", pr.Base.Repo.ID, pr.Number)
	}
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	row, err := lockRow(ctx, tx, id)
	if err != nil {
		return err
	}
	// Handed to another repository's pull request while GitHub was read:
	// what was read is not this row's any more (it is due to be read).
	var nowRepo int64
	if err := tx.QueryRow(ctx, `select repo_id from previews where id = $1`, id).Scan(&nowRepo); err != nil {
		return err
	}
	if nowRepo != repo {
		return nil
	}
	r, err := Get(ctx, tx, row.ws, row.project)
	if err != nil {
		return err
	}
	in := input{rules: r, pr: pr, row: row, now: e.now()}
	if r.From != nil {
		if in.branch, in.server, err = fromOf(ctx, tx, *r.From, repo); err != nil {
			return err
		}
		// What switching on checks can change later (a part added, the
		// copy deleted): checked again on every read.
		_, repos, err := sourceOf(ctx, tx, row.ws, *r.From)
		if err != nil {
			return err
		}
		if repos > 1 {
			in.problem = "The copy previews come from builds parts from more than one repository, so a pull request's number doesn't say which one."
		}
	}
	if in.branch == "" && in.problem == "" {
		in.problem = "The copy previews come from is not built from this repository."
	}
	domain, err := appDomainOf(ctx, tx, row.ws)
	if err != nil {
		return err
	}
	in.appDomain = domain != ""
	out := decide(in)
	if out.state == StateWaiting {
		if out.state, out.reason, err = room(ctx, tx, row, r.MaxOpen, in.server, r.From); err != nil {
			return err
		}
	}
	outside, why := pr.Outside()
	if _, err := tx.Exec(ctx, `update previews set repo = $2, title = $3, author = $4, head_sha = $5, outside = $6, outside_reason = $7,
			private = $8, base_ref = $9, state = $10, reason = $11, asked_at = $12, approved_sha = $13, approved_at = $14,
			closed_at = $15, remove_at = $16, retry_at = null, sync_failures = 0, server_id = case when environment_id is null then $17 else server_id end,
			remake = $18, read_at = now(), access_lost_at = null, updated_at = now()
		where id = $1`, id, pr.Base.Repo.FullName, clipText(pr.Title, 300), clipText(pr.User.Login, 100), pr.Head.SHA, outside, why,
		pr.Base.Repo.Private, clipText(pr.Base.Ref, 255), out.state, out.reason, out.askedAt, out.approvedSHA, out.approvedAt,
		out.closedAt, out.removeAt, in.server, out.remake); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// clipText keeps at most n characters, never splitting one.
func clipText(s string, n int) string {
	s = strings.ToValidUTF8(s, "")
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// row is a preview as stored, for deciding.
type row struct {
	id, ws, project uuid.UUID
	number          int
	state, headSHA  string
	approvedSHA     string
	approvedAt      *time.Time
	askedAt         *time.Time
	closedAt        *time.Time
	removeAt        *time.Time
	openedAt        time.Time
	hasCopy         bool
	server          *uuid.UUID
	outside         bool
	remake          bool // its copy was made while trusted, and it is now from outside
	outsideReason   string
}

func lockRow(ctx context.Context, tx pgx.Tx, id uuid.UUID) (row, error) {
	var r row
	err := tx.QueryRow(ctx, `select id, workspace_id, project_id, number, state, head_sha, approved_sha, approved_at, asked_at, closed_at, remove_at,
			opened_at, environment_id is not null, server_id, outside, remake, outside_reason
		from previews where id = $1 for update`, id).Scan(&r.id, &r.ws, &r.project, &r.number, &r.state, &r.headSHA, &r.approvedSHA,
		&r.approvedAt, &r.askedAt, &r.closedAt, &r.removeAt, &r.openedAt, &r.hasCopy, &r.server, &r.outside, &r.remake, &r.outsideReason)
	return r, err
}

// fromOf is the branch the copied-from copy builds repo from (the copy's own
// branch, as its deploys from Git read it, #2459), and its server; no branch
// when none of its parts is built from repo.
func fromOf(ctx context.Context, q db.Querier, env uuid.UUID, repo int64) (string, *uuid.UUID, error) {
	var branch string
	var server *uuid.UUID
	err := q.QueryRow(ctx, `select case when exists (select 1 from services s where s.environment_id = e.id and s.source->>'active' = 'git'
			and (s.source->'git'->>'repoId')::bigint = $2) then coalesce(e.git_branch, '') else '' end, e.server_id
		from environments e where e.id = $1`, env, repo).Scan(&branch, &server)
	return branch, server, err
}

type input struct {
	rules     Rules
	branch    string // the copied-from copy's branch
	server    *uuid.UUID
	appDomain bool
	problem   string // why the copied-from copy can't have previews of this repository
	pr        github.PullRequest
	row       row
	now       time.Time
}

type outcome struct {
	state, reason string
	askedAt       *time.Time
	approvedSHA   string
	approvedAt    *time.Time
	closedAt      *time.Time
	removeAt      *time.Time
	remake        bool
}

// decide is what a pull request as read now leads to (decision 0019's
// table under "What starts one", and "Outside pull requests"). StateWaiting
// means "ready, if there is room": the caller counts the limits.
func decide(in input) outcome {
	r, pr, row, now := in.rules, in.pr, in.row, in.now
	outside, why := pr.Outside()
	n := "#" + strconv.Itoa(pr.Number)
	// Owner's review of #1378, 2: a copy made while the pull request was
	// trusted has the app's variables and opted-in secrets. Once it is from
	// outside, whatever else it is now (closed and kept, retargeted, inside
	// again), that copy is deleted and never deployed to again; a new one,
	// with none of them, is made once allowed. Every read records outside,
	// so the turn is never missed.
	out := outcome{askedAt: row.askedAt, approvedSHA: row.approvedSHA, approvedAt: row.approvedAt,
		remake: row.hasCopy && (row.remake || outside && !row.outside)}
	at := func(t time.Time) *time.Time { return &t }
	closeAt := func(reason string, after time.Duration) outcome {
		out.state, out.reason = StateClosed, reason
		if out.remake {
			after = 0
		}
		if row.state == StateClosed && row.closedAt != nil {
			out.closedAt, out.removeAt = row.closedAt, row.removeAt
			if after == 0 && (out.removeAt == nil || out.removeAt.After(now)) {
				out.removeAt = at(now) // a kept one goes now
			}
		} else {
			out.closedAt, out.removeAt = at(now), at(now.Add(after))
		}
		return out
	}
	switch {
	case pr.State != "open":
		return closeAt("The pull request is closed.", time.Duration(r.KeepDays)*24*time.Hour)
	case in.problem != "" && row.hasCopy:
		return closeAt(in.problem, 0)
	case in.problem != "":
		out.state, out.reason = StateOff, in.problem
		return out
	case pr.Base.Ref != in.branch:
		return closeAt("The pull request no longer targets "+in.branch+", the branch previews are made from.", 0)
	}
	if out.remake {
		if !outside {
			return closeAt(n+"'s preview had the app's variables when it came from outside, so it is deleted first.", 0)
		}
		return closeAt(n+" is now "+why+": its preview had the app's variables, so it is deleted. A new one, without them, is made once an owner or admin allows it.", 0)
	}
	// Owner's review of #1378, 1: switching previews off, or "never", ends
	// a preview that has a copy too.
	switch {
	case !r.On && row.hasCopy:
		return closeAt("Previews were switched off for this app.", 0)
	case !r.On:
		out.state, out.reason = StateOff, "Previews are off for this app."
		return out
	case !in.appDomain && !row.hasCopy:
		out.state, out.reason = StateOff, NeedsAppDomain
		return out
	case outside && r.Outside == OutsideNever && row.hasCopy:
		return closeAt("Previews are not made for pull requests "+why+" here.", 0)
	}
	if !outside {
		out.askedAt, out.approvedSHA, out.approvedAt = nil, "", nil
		if pr.Head.SHA == row.headSHA && started[row.state] {
			out.state = row.state // already being made or run at this commit
			return out
		}
		if row.hasCopy {
			out.state = StateReady // a new commit deploys to the copy it has
			return out
		}
		out.state = StateWaiting
		return out
	}
	if r.Outside == OutsideNever {
		out.state, out.reason = StateNever, "Previews are not made for pull requests "+why+" here."
		return out
	}
	head := pr.Head.SHA
	newHead := head != row.headSHA
	switch {
	case !newHead && row.state == StateDeclined:
		out.state, out.reason = StateDeclined, "An owner or admin declined this commit."
		return out
	case !newHead && started[row.state] && row.approvedSHA == head:
		out.state = row.state // approved, and its build started: the approval is used
		return out
	case row.approvedSHA == head && row.approvedAt != nil && now.Sub(*row.approvedAt) < approvalLasts:
		out.state = StateWaiting
		if row.hasCopy {
			out.state = StateReady
		}
		return out
	}
	// It asks (again): a new commit, or an approval that lapsed.
	if newHead || row.askedAt == nil || row.approvedSHA != "" {
		out.askedAt, out.approvedSHA, out.approvedAt = at(now), "", nil
	} else if now.Sub(*row.askedAt) >= requestLasts {
		out.state, out.reason = StateNotApproved, "Not approved in 7 days. The next push asks again."
		return out
	}
	out.state, out.reason = StateWaitingApproval, n+" "+why+" waits for an owner or admin to allow commit "+short(head)+"."
	return out
}

func short(sha string) string {
	if len(sha) > 7 {
		return sha[:7]
	}
	return sha
}

// gate is what the app's rules say before room is counted: a preview with
// no copy is never made while previews are off or there is no app domain,
// and an outside one never under "never". It is checked wherever a
// preview may become ready (owner's review of #1374, 1; review of step 3).
func gate(ctx context.Context, q db.Querier, p row, r Rules) (state, reason string, err error) {
	if p.hasCopy && p.remake {
		return StateClosed, "#" + strconv.Itoa(p.number) + " is now " + p.outsideReason + ": its preview had the app's variables, so it is deleted first.", nil
	}
	if p.hasCopy && !r.On {
		return StateClosed, "Previews were switched off for this app.", nil
	}
	if !p.hasCopy {
		if !r.On {
			return StateOff, "Previews are off for this app.", nil
		}
		domain, err := appDomainOf(ctx, q, p.ws)
		if err != nil {
			return "", "", err
		}
		if domain == "" {
			return StateOff, NeedsAppDomain, nil
		}
	}
	if p.outside && r.Outside == OutsideNever {
		state = StateNever
		if p.hasCopy {
			state = StateClosed
		}
		return state, "Previews are not made for pull requests " + p.outsideReason + " here.", nil
	}
	return "", "", nil
}

// room says whether a preview that may be made fits the limits now: the
// app's "At most at once" and PerServer, oldest waiting first. The server
// is locked for the count, so two apps never both take its last place.
func room(ctx context.Context, tx pgx.Tx, p row, maxOpen int, server, from *uuid.UUID) (string, string, error) {
	if p.hasCopy {
		return StateReady, "", nil
	}
	if server != nil {
		if _, err := tx.Exec(ctx, `select 1 from servers where id = $1 for update`, *server); err != nil {
			return "", "", err
		}
	}
	var app, older int
	if err := tx.QueryRow(ctx, `select count(*) filter (where `+holding+`),
			count(*) filter (where state = 'waiting' and (opened_at, id) < ($3, $2))
		from previews where project_id = $1 and id <> $2`, p.project, p.id, p.openedAt).Scan(&app, &older); err != nil {
		return "", "", err
	}
	if app >= maxOpen {
		return StateWaiting, "Waiting: " + strconv.Itoa(app) + " previews are running, the most this app allows. It starts when one closes.", nil
	}
	if older > 0 && app+older >= maxOpen {
		return StateWaiting, "Waiting: older pull requests wait for this app's places first.", nil
	}
	if server != nil {
		var on, waiting int
		// Older waiting ones count only when their own app has a place:
		// one app's queue never holds the server's places from others.
		if err := tx.QueryRow(ctx, `select count(*) filter (where `+holding+`),
				count(*) filter (where w.state = 'waiting' and (w.opened_at, w.id) < ($3, $2)
					and (select count(*) from previews o where o.project_id = w.project_id and `+holding+`)
						< coalesce((select max_open from preview_rules where project_id = w.project_id), 3))
			from previews w where w.server_id = $1 and w.id <> $2`, *server, p.id, p.openedAt).Scan(&on, &waiting); err != nil {
			return "", "", err
		}
		if on >= PerServer || waiting > 0 && on+waiting >= PerServer {
			return StateWaiting, "Waiting: this server already runs " + strconv.Itoa(PerServer) + " previews.", nil
		}
		if from != nil {
			why, err := serverRoom(ctx, tx, *server, *from)
			if err != nil || why != "" {
				return StateWaiting, why, err
			}
		}
	}
	return StateReady, "", nil
}

// Tick moves waiting previews on when there is room, oldest first, and
// lets approvals and requests lapse. It reads nothing from GitHub.
func (e *Engine) Tick(ctx context.Context) error {
	now := e.now()
	// An approval whose build hasn't started in 24 hours lapses: it asks again.
	if _, err := e.Pool.Exec(ctx, `update previews set state = 'waiting_approval', approved_sha = '', approved_at = null, asked_at = $1,
			reason = '#' || number || ' ' || outside_reason || ' waits for an owner or admin to allow commit ' || left(head_sha, 7) || ' (the approval lapsed: it did not start in 24 hours).',
			updated_at = now()
		where outside and state in ('waiting', 'ready') and approved_at < $2`, now, now.Add(-approvalLasts)); err != nil {
		return err
	}
	// Previews held back only for want of an app domain are read again
	// once the workspace has one.
	if _, err := e.Pool.Exec(ctx, `update previews p set sync_due = true from workspaces w
		where w.id = p.workspace_id and w.app_domain is not null and p.state = 'off' and p.reason = $1 and not p.sync_due`, NeedsAppDomain); err != nil {
		return err
	}
	// Switching previews off, or "never" for outside pull requests, ends
	// the previews that have a copy at once, without waiting for GitHub
	// (owner's review of #1378, 1).
	if _, err := e.Pool.Exec(ctx, `update previews p set state = 'closed', closed_at = coalesce(p.closed_at, now()), remove_at = least(coalesce(p.remove_at, now()), now()),
			reason = case when not r.enabled then 'Previews were switched off for this app.'
				else 'Previews are not made for pull requests ' || p.outside_reason || ' here.' end, updated_at = now()
		from preview_rules r where r.project_id = p.project_id and p.environment_id is not null and (p.state <> 'closed' or p.remove_at > now())
		  and (not r.enabled or p.outside and r.outside = 'never')`); err != nil {
		return err
	}
	// GitHub no longer lets Stackstead read the pull request (the
	// repository moved, or access was removed): after 3 days the preview
	// is deleted (owner's review of #1378, 3).
	if _, err := e.Pool.Exec(ctx, `update previews set state = 'closed', closed_at = coalesce(closed_at, now()), remove_at = least(coalesce(remove_at, now()), now()),
			reason = 'Stackstead could not read #' || number || ' for 3 days (the repository moved, or its access was removed).', updated_at = now()
		where access_lost_at < $1 and (state <> 'closed' or remove_at > now())`, now.Add(-accessLasts)); err != nil {
		return err
	}
	// Each pull request is read at least daily, so a missed delivery
	// catches up (owner's review of #1378, 5); one whose old copy was just
	// deleted to be remade is read at once, to ask for its approval.
	// With the daily check (DailyCheck), one call per repository covers
	// them, and a pull request is read on its own only when it has not.
	every := 24 * time.Hour
	if e.Open != nil {
		every = readEvery
	}
	if _, err := e.Pool.Exec(ctx, `update previews set sync_due = true
		where not sync_due and (read_at < $1 and (state <> 'closed' or environment_id is not null) or remake and environment_id is null)`,
		now.Add(-every)); err != nil {
		return err
	}
	// A same-numbered pull request of the repository previews now come
	// from takes the row once its copy is gone.
	if err := e.handOver(ctx); err != nil {
		return err
	}
	// A request nobody answers lapses after 7 days.
	if _, err := e.Pool.Exec(ctx, `update previews set state = 'not_approved', reason = 'Not approved in 7 days. The next push asks again.', updated_at = now()
		where state = 'waiting_approval' and asked_at < $1`, now.Add(-requestLasts)); err != nil {
		return err
	}
	rows, err := e.Pool.Query(ctx, `select id from previews where state = 'waiting' order by opened_at, id`)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := e.promote(ctx, id); err != nil {
			e.logf("preview %s: %v", id, err)
		}
	}
	return nil
}

func (e *Engine) handOver(ctx context.Context) error {
	rows, err := e.Pool.Query(ctx, `select project_id, number, next_installation_id, next_repo_id from previews
		where next_repo_id is not null and environment_id is null and state not in ('ready', 'making', 'building', 'running', 'failed')`)
	if err != nil {
		return err
	}
	type next struct {
		project    uuid.UUID
		number     int
		inst, repo int64
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (next, error) {
		var x next
		return x, r.Scan(&x.project, &x.number, &x.inst, &x.repo)
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		if _, err := takeOver(ctx, e.Pool, x.project, x.inst, x.repo, x.number); err != nil {
			return err
		}
	}
	return nil
}

func (e *Engine) promote(ctx context.Context, id uuid.UUID) error {
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, err := lockRow(ctx, tx, id)
	if err != nil || p.state != StateWaiting {
		return err
	}
	// An outside one goes on only with a live approval of the commit it is
	// at: it asks again otherwise (owner's review of #1378, 4).
	if p.outside && (p.approvedSHA != p.headSHA || p.approvedAt == nil || e.now().Sub(*p.approvedAt) >= approvalLasts) {
		if _, err := tx.Exec(ctx, `update previews set state = 'waiting_approval', approved_sha = '', approved_at = null, asked_at = $2,
				reason = '#' || number || ' ' || outside_reason || ' waits for an owner or admin to allow commit ' || left(head_sha, 7) || '.', updated_at = now()
			where id = $1`, id, e.now()); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	r, err := Get(ctx, tx, p.ws, p.project)
	if err != nil {
		return err
	}
	state, reason, err := gate(ctx, tx, p, r)
	if err != nil {
		return err
	}
	if state == "" {
		if state, reason, err = room(ctx, tx, p, r.MaxOpen, p.server, r.From); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update previews set state = $2, reason = $3, updated_at = now(),
			closed_at = case when $2 = 'closed' then coalesce(closed_at, now()) else closed_at end,
			remove_at = case when $2 = 'closed' then now() else remove_at end
		where id = $1 and (state, reason) is distinct from ($2, $3)`, id, state, reason); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
