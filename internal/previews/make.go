// #1306 step 4a: a ready preview's copy is made, and a closed one's is
// deleted (decision 0019, "The copy", "Limits" and "Cleanup when the pull
// request closes"). The copy then deploys exactly build_sha (deploy.go).
package previews

import (
	"context"
	"errors"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

// StateMaking is a preview whose copy is made, waiting to deploy
// build_sha: its first commit, or a newer one pushed since.
const StateMaking = "making"

// Room on a server a preview needs besides its parts' memory.
const minFreeDisk = 2 << 30

// CopiesDue makes the copies of ready previews, moves those that have one
// to the commit they are at now, and deletes those of closed ones whose
// time has come.
func (e *Engine) CopiesDue(ctx context.Context) {
	for _, q := range []struct {
		sql string
		fn  func(context.Context, uuid.UUID) error
	}{
		// Ready: a copy to make, or a new commit for the copy it has.
		{`select id from previews where state = 'ready' order by opened_at, id limit 20`, e.make},
		// Made: deploy the commit it is at; deploying: follow the deploy.
		{`select id from previews where state = 'making' and environment_id is not null order by updated_at, id limit 20`, e.deploy},
		{`select id from previews where state = 'building' order by updated_at, id limit 50`, e.follow},
		{`select id from previews where state = 'closed' and environment_id is not null and remove_at <= now() order by remove_at limit 20`, e.remove},
	} {
		rows, err := e.Pool.Query(ctx, q.sql)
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
			if err := q.fn(ctx, id); err != nil {
				e.logf("preview %s: %v", id, err)
			}
		}
	}
}

// make makes a ready preview's copy, after checking again everything that
// let it be ready: the rules, a live approval of the commit it is at, the
// limits and the server's room.
func (e *Engine) make(ctx context.Context, id uuid.UUID) error {
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, err := lockRow(ctx, tx, id)
	if err != nil || p.state != StateReady {
		return err
	}
	set := func(state, reason string) error {
		if p.hasCopy && state == StateOff {
			state = StateClosed // a copy is never left on an off row
		}
		if _, err := tx.Exec(ctx, `update previews set state = $2, reason = $3, updated_at = now(),
				closed_at = case when $2 = 'closed' then coalesce(closed_at, now()) else closed_at end,
				remove_at = case when $2 = 'closed' then now() else remove_at end
			where id = $1`, id, state, reason); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if p.outside && !e.approved(p) {
		if err := askAgain(ctx, tx, id, e.now()); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	r, err := Get(ctx, tx, p.ws, p.project)
	if err != nil {
		return err
	}
	if state, reason, err := gate(ctx, tx, p, r); err != nil || state != "" {
		if err != nil {
			return err
		}
		return set(state, reason)
	}
	if r.From == nil {
		return set(StateOff, "The app has no copy to make previews from.")
	}
	var repo int64
	if err := tx.QueryRow(ctx, `select repo_id from previews where id = $1`, id).Scan(&repo); err != nil {
		return err
	}
	branch, server, err := fromOf(ctx, tx, *r.From, repo)
	if err != nil {
		return err
	}
	if _, repos, err := sourceOf(ctx, tx, p.ws, *r.From); err != nil {
		return err
	} else if branch == "" || repos > 1 {
		return set(StateOff, "The copy previews come from is not built from this repository alone.")
	}
	sha := p.headSHA
	if p.outside {
		sha = p.approvedSHA
	}
	if p.hasCopy {
		// A new commit of a pull request that has its copy (review of
		// #1393): the copy builds that commit next, not the one it was
		// made at. An outside one's is the commit just approved.
		if _, err := tx.Exec(ctx, `update previews set build_sha = $2, state = $3, reason = '', updated_at = now() where id = $1`, id, sha, StateMaking); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if state, reason, err := room(ctx, tx, p, r.MaxOpen, server, r.From); err != nil || state != StateReady {
		if err != nil {
			return err
		}
		return set(state, reason)
	}
	from, err := projects.GetEnvironment(ctx, tx, actions.Actor{Kind: actions.ActorSystem}, p.ws, *r.From)
	if err != nil {
		return err
	}
	// A copy that can't be made leaves nothing behind: "Failed", tried
	// again on the next push.
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	made, err := deploys.CopyForPreview(ctx, sp, e.Box, p.ws, from, p.number, p.outside)
	if err != nil {
		_ = sp.Rollback(ctx)
		reason := "Could not make the copy. It is tried again on the next push."
		if inv := (*actions.InvalidError)(nil); errors.As(err, &inv) {
			reason = "Could not make the copy: " + inv.Error() + " It is tried again on the next push."
		} else {
			e.logf("preview %s: making the copy: %v", id, err)
		}
		return set("failed", reason)
	}
	if err := sp.Commit(ctx); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update previews set environment_id = $2, build_sha = $3, copy_outside = $4, not_run = $5, state = $6, reason = '',
			server_id = $7, updated_at = now() where id = $1`, id, made.EnvironmentID, sha, p.outside, nonNil(made.NotRun), StateMaking, server); err != nil {
		return err
	}
	if err := activity.Insert(ctx, tx, activity.Entry{WorkspaceID: &p.ws, ActorKind: string(actions.ActorSystem), ActorLabel: "Stackstead",
		Action: "preview.make", TargetKind: "environment", TargetID: made.EnvironmentID.String(), Summary: made.Summary}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// approved: an outside preview's approval is of the commit it is at, and
// live.
func (e *Engine) approved(p row) bool {
	return p.approvedSHA != "" && p.approvedSHA == p.headSHA && p.approvedAt != nil && e.now().Sub(*p.approvedAt) < approvalLasts
}

// askAgain asks an owner or admin again about an outside preview's head.
func askAgain(ctx context.Context, tx pgx.Tx, id uuid.UUID, now any) error {
	_, err := tx.Exec(ctx, `update previews set state = 'waiting_approval', approved_sha = '', approved_at = null, asked_at = $2,
			reason = '#' || number || ' ' || outside_reason || ' waits for an owner or admin to allow commit ' || left(head_sha, 7) || '.', updated_at = now()
		where id = $1`, id, now)
	return err
}

// remove deletes a closed preview's copy: by its own id, and only a copy
// that is this pull request's preview of this app. Nothing of the copy it
// was made from, or of production, is touched.
func (e *Engine) remove(ctx context.Context, id uuid.UUID) error {
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, err := lockRow(ctx, tx, id)
	if err != nil || p.state != StateClosed || !p.hasCopy || p.removeAt == nil || p.removeAt.After(e.now()) {
		return err
	}
	var env uuid.UUID
	var name string
	var server *uuid.UUID
	err = tx.QueryRow(ctx, `select e.id, e.name, e.server_id from previews p join environments e on e.id = p.environment_id
		where p.id = $1 and e.project_id = p.project_id and e.workspace_id = p.workspace_id and e.pull_request = p.number
		  and not exists (select 1 from projects where production_env_id = e.id)
		for update of e`, id).Scan(&env, &name, &server)
	if errors.Is(err, pgx.ErrNoRows) {
		e.logf("preview %s: its copy is not its pull request's preview; it is not deleted", id)
		return nil
	}
	if err != nil {
		return err
	}
	// Its parts, databases (with their data: previews take no backups),
	// variables and deployments go with it.
	if _, err := tx.Exec(ctx, `delete from environments where id = $1 and pull_request is not null`, env); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update previews set reason = reason || ' Deleted.', updated_at = now() where id = $1`, id); err != nil {
		return err
	}
	if err := activity.Insert(ctx, tx, activity.Entry{WorkspaceID: &p.ws, ActorKind: string(actions.ActorSystem), ActorLabel: "Stackstead",
		Action: "preview.delete", TargetKind: "project", TargetID: p.project.String(),
		Summary: "Deleted preview " + name + " of pull request #" + strconv.Itoa(p.number) + ", with its parts and databases."}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if server != nil && e.Gone != nil {
		// Its parts stop on the server.
		if err := e.Gone(context.WithoutCancel(ctx), *server); err != nil {
			e.logf("preview %s: telling the server: %v", id, err)
		}
	}
	return nil
}

// serverRoom: the server's memory, less what its running parts and the
// copies already made are limited to, covers the preview's parts at their
// preview limits, and it has 2 GB of disk free.
func serverRoom(ctx context.Context, q db.Querier, server uuid.UUID, from uuid.UUID) (string, error) {
	var total, used, need, disk, diskUsed *int64
	err := q.QueryRow(ctx, `select v.mem_total_bytes,
			coalesce((select sum(coalesce(nullif((s.live_settings ->> 'memoryBytes')::bigint, 0), $3::bigint))
				from services s join environments e on e.id = s.environment_id
				where e.server_id = v.id and s.live_settings is not null and coalesce((s.live_settings ->> 'paused')::boolean, false) = false), 0)
			+ coalesce((select sum(least(coalesce(nullif((s.settings ->> 'memoryBytes')::bigint, 0), $3::bigint), $3::bigint))
				from services s join environments e on e.id = s.environment_id
				where e.server_id = v.id and e.pull_request is not null and s.live_settings is null), 0),
			(select sum(least(coalesce(nullif((s.settings ->> 'memoryBytes')::bigint, 0), $3::bigint), $3::bigint)) from services s
				where s.environment_id = $2 and coalesce(s.settings ->> 'schedule', '') = ''),
			v.disk_total_bytes,
			(select m.disk_used_bytes from server_metrics m where m.server_id = v.id order by m.at desc limit 1)
		from servers v where v.id = $1`, server, from, int64(deploys.PreviewMemoryBytes)).Scan(&total, &used, &need, &disk, &diskUsed)
	if err != nil {
		return "", err
	}
	switch {
	case total == nil || disk == nil || diskUsed == nil:
		return "Waiting: the server hasn't said yet how much room it has.", nil
	case need != nil && *total-*used < *need:
		return "Waiting: the server's memory is taken by what runs there; the preview needs about " + mb(*need) + ".", nil
	case *disk-*diskUsed < minFreeDisk:
		return "Waiting: the server has less than 2 GB of disk free.", nil
	}
	return "", nil
}

func mb(b int64) string { return strconv.FormatInt(b>>20, 10) + " MB" }
