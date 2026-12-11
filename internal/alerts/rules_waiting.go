package alerts

// A deploy left waiting for a person's choice (#1760). It holds its app's
// deploys, and it keeps the control server's automatic update from running
// (#1753), which says so only on the update page. After waitingFor it is an
// alert, naming the app and the question, until the deploy goes on or ends.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
)

// KindDeployWaiting is a deploy waiting for a choice for over waitingFor.
const KindDeployWaiting = "deploy-waiting"

// waitingFor is how long a deploy may wait for a choice before it is said.
const waitingFor = time.Hour

// deployWaitingRule raises KindDeployWaiting for each deploy waiting for a
// choice for waitingFor, and clears it once it no longer waits. When it
// started waiting is kept in memory: a control server that restarts fails
// every deploy still waiting, so none outlives it.
func (r *Rules) deployWaitingRule(ctx context.Context, now time.Time) error {
	// The app is the part deployed, or the project for a deploy of several.
	rows, err := r.pool().Query(ctx, `select d.id, d.workspace_id, coalesce(s.name, p.name), coalesce(d.reason, '') from deployments d
		join environments e on e.id = d.environment_id and e.workspace_id = d.workspace_id
		join projects p on p.id = e.project_id and p.workspace_id = d.workspace_id
		left join services s on s.id = d.service_id and s.workspace_id = d.workspace_id
		where d.status = 'waiting'`)
	if err != nil {
		return err
	}
	type waiting struct {
		id, ws        uuid.UUID
		app, question string
	}
	var list []waiting
	for rows.Next() {
		var x waiting
		if err := rows.Scan(&x.id, &x.ws, &x.app, &x.question); err != nil {
			rows.Close()
			return err
		}
		list = append(list, x)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	r.mu.Lock()
	if r.waitingSince == nil {
		r.waitingSince = map[waitKey]time.Time{}
	}
	still := map[waitKey]bool{}
	var due []waiting
	for _, x := range list {
		// A new question starts the wait anew: the last one was answered.
		k := waitKey{x.id, x.question}
		still[k] = true
		since, ok := r.waitingSince[k]
		if !ok {
			r.waitingSince[k] = now
			continue
		}
		if now.Sub(since) >= waitingFor {
			due = append(due, x)
		}
	}
	for k := range r.waitingSince {
		if !still[k] {
			delete(r.waitingSince, k)
		}
	}
	r.mu.Unlock()
	var errs []error
	for _, x := range due {
		what := "A deploy of " + x.app + " has waited over an hour for your choice."
		if x.question != "" {
			what += " It asks: " + x.question
		}
		if err := r.E.Raise(ctx, Alert{WorkspaceID: &x.ws, Kind: KindDeployWaiting, SubjectKind: "deployment", SubjectID: x.id, Name: x.app, Severity: Action,
			Title:   "A deploy of " + x.app + " is waiting for you",
			What:    what,
			Matters: "Nothing else deploys to " + x.app + " until it goes on, and the control server's automatic update waits for it.",
			Todo:    "Open the deploy and choose, or stop it. Until then the automatic update does not run.",
			Link:    "/w/" + x.ws.String() + "/deployments/" + x.id.String(),
		}); err != nil {
			errs = append(errs, err)
		}
	}
	// Those that no longer wait: the deploy went on, ended or is gone.
	open, err := r.pool().Query(ctx, `select workspace_id, subject_id from alerts a where kind = $1 and state = 'open'
		and not exists (select 1 from deployments d where d.id = a.subject_id and d.workspace_id = a.workspace_id and d.status = 'waiting')`, KindDeployWaiting)
	if err != nil {
		return errors.Join(append(errs, err)...)
	}
	type key struct{ ws, id uuid.UUID }
	var done []key
	for open.Next() {
		var k key
		if err := open.Scan(&k.ws, &k.id); err != nil {
			open.Close()
			return errors.Join(append(errs, err)...)
		}
		done = append(done, k)
	}
	open.Close()
	if err := open.Err(); err != nil {
		return errors.Join(append(errs, err)...)
	}
	for _, k := range done {
		if err := r.E.Clear(ctx, &k.ws, KindDeployWaiting, k.id); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// waitKey is a waiting deploy and the question it waits on.
type waitKey struct {
	id       uuid.UUID
	question string
}
