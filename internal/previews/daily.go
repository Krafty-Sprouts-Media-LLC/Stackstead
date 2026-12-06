// #1306 step 4e: the daily check (decision 0019, "The daily check"). Once
// a day Stackstead lists each followed repository's open pull requests,
// one paged call per repository rather than one per preview, and reads
// again every pull request whose preview no longer matches the list: one
// closed or reopened, moved to another base branch, or at another commit.
// A delivery that never came is caught up this way.
//
// GitHub's rate limit stops the check until the time GitHub gives, and a
// refused or failed list is never read as "closed": nothing changes
// because of it. An unchanged list is asked for with its etag, which
// GitHub does not count.
package previews

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

const (
	checkEvery = 24 * time.Hour // each repository's list is read once a day
	checkAgain = time.Hour      // after a failure other than the rate limit
	// Each pull request is read on its own when the daily check has not
	// covered it for this long (a repository the check can't list).
	readEvery = 36 * time.Hour
)

// openPull is one open pull request as the check stores it.
type openPull struct {
	Number int    `json:"n"`
	Head   string `json:"h"`
	Base   string `json:"b"`
}

// DailyCheck lists the open pull requests of each repository whose daily
// check is due, and marks to be read again each preview the list
// contradicts. It stops at GitHub's rate limit.
func (e *Engine) DailyCheck(ctx context.Context) error {
	if e.Open == nil {
		return nil
	}
	now := e.now()
	// Repositories previews follow: each one's newest installation, since a
	// repository moved to another account is read through the new one.
	rows, err := e.Pool.Query(ctx, `select distinct on (p.repo_id) p.repo_id, p.installation_id, coalesce(c.etag, ''), coalesce(c.open, '[]')
		from previews p left join preview_repo_checks c on c.repo_id = p.repo_id
		where (p.state <> 'closed' or p.environment_id is not null)
		  and (c.repo_id is null or (c.checked_at is null or c.checked_at <= $1) and (c.resume_at is null or c.resume_at <= $2))
		order by p.repo_id, p.updated_at desc`, now.Add(-checkEvery), now)
	if err != nil {
		return err
	}
	type due struct {
		repo, inst int64
		etag       string
		open       []byte
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
		var d due
		return d, r.Scan(&d.repo, &d.inst, &d.etag, &d.open)
	})
	if err != nil {
		return err
	}
	for _, d := range list {
		got, etag, unchanged, err := e.Open(ctx, d.inst, d.repo, d.etag)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			until, limited := github.RateLimited(err)
			if !limited {
				until = now.Add(checkAgain)
			}
			if _, uerr := e.Pool.Exec(ctx, `insert into preview_repo_checks (repo_id, installation_id, resume_at, problem) values ($1, $2, $3, $4)
				on conflict (repo_id) do update set installation_id = $2, resume_at = $3, problem = $4`, d.repo, d.inst, until, clipText(err.Error(), 300)); uerr != nil {
				return uerr
			}
			if limited {
				// The limit is the app's: no other repository is asked until it lifts.
				e.logf("previews: the daily check waits for GitHub's rate limit until %s", until.UTC().Format(time.RFC3339))
				return nil
			}
			e.logf("previews: the daily check could not list repository %d: %v", d.repo, err)
			continue
		}
		var cur []openPull
		if unchanged {
			if err := json.Unmarshal(d.open, &cur); err != nil {
				return err
			}
		} else {
			for _, p := range got {
				cur = append(cur, openPull{Number: p.Number, Head: p.Head.SHA, Base: p.Base.Ref})
			}
		}
		if err := e.checked(ctx, d.repo, d.inst, etag, cur); err != nil {
			return err
		}
	}
	return nil
}

// checked marks to be read again each preview of repo that list
// contradicts, notes the others as read, and stores the list.
func (e *Engine) checked(ctx context.Context, repo, inst int64, etag string, list []openPull) error {
	if list == nil {
		list = []openPull{}
	}
	stored, err := json.Marshal(list)
	if err != nil {
		return err
	}
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// A preview is read again when its pull request is open and the preview
	// is closed, or closed and the preview is not, or at another commit or
	// base branch than the preview last read.
	if _, err := tx.Exec(ctx, `with o as (select * from jsonb_to_recordset($2::jsonb) as x(n int, h text, b text))
		update previews p set sync_due = true
		where p.repo_id = $1 and not p.sync_due and (
			p.state <> 'closed' and not exists (select 1 from o where o.n = p.number)
			or exists (select 1 from o where o.n = p.number and (p.state = 'closed' or o.h <> p.head_sha or o.b <> p.base_ref)))`, repo, stored); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update previews set read_at = $2 where repo_id = $1 and not sync_due`, repo, e.now()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `insert into preview_repo_checks (repo_id, installation_id, etag, open, checked_at, resume_at, problem) values ($1, $2, $3, $4, $5, null, '')
		on conflict (repo_id) do update set installation_id = $2, etag = $3, open = $4, checked_at = $5, resume_at = null, problem = ''`,
		repo, inst, etag, stored, e.now()); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
