// #1306 step 4e: one comment per pull request, edited as its preview
// changes, and the daily check.
package previews_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

type wrote struct {
	number int
	id     int64
	body   string
}

// commenter is a fake GitHub for comments: it numbers new ones from 900.
type commenter struct {
	calls []wrote
	err   error
	next  int64
}

func (c *commenter) write(_ context.Context, inst, repo int64, n int, id int64, body string) (int64, error) {
	c.calls = append(c.calls, wrote{n, id, body})
	if c.err != nil {
		return 0, c.err
	}
	if id != 0 {
		return id, nil
	}
	c.next++
	return 900 + c.next, nil
}

func (fl *follow) commenting() *commenter {
	c := &commenter{}
	fl.eng.Comment = c.write
	return c
}

// A pull request gets one comment, edited as its preview changes, and
// nothing is written when what it says is the same.
func TestComment_OneCommentEditedAsItChanges(t *testing.T) {
	fl := following(t)
	c := fl.commenting()
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.Comments(ctx)
	if len(c.calls) != 1 || c.calls[0].id != 0 || c.calls[0].number != 12 || !strings.Contains(c.calls[0].body, "Stackstead preview of Shop: Building") {
		t.Fatalf("first comment: %+v", c.calls)
	}
	fl.eng.Comments(ctx)
	if len(c.calls) != 1 {
		t.Fatalf("written again with nothing new: %+v", c.calls)
	}
	if _, err := fl.pool.Exec(ctx, `update previews set state = 'failed', reason = 'The deploy failed: the health check timed out.', updated_at = now() + interval '1 second' where number = 12`); err != nil {
		t.Fatal(err)
	}
	fl.eng.Comments(ctx)
	if len(c.calls) != 2 || c.calls[1].id != 901 || !strings.Contains(c.calls[1].body, ": Failed**") || !strings.Contains(c.calls[1].body, "health check timed out") {
		t.Fatalf("edit: %+v", c.calls)
	}
	var said, problem string
	var id int64
	_ = fl.pool.QueryRow(ctx, `select comment_id, comment_said, comment_problem from previews where number = 12`).Scan(&id, &said, &problem)
	if id != 901 || said != c.calls[1].body || problem != "" {
		t.Fatalf("stored %d %q %q", id, said, problem)
	}
}

// A public repository's comment says fixed words only.
func TestComment_PublicRepositoryIsGeneric(t *testing.T) {
	fl := following(t)
	c := fl.commenting()
	ctx := context.Background()
	p := open(12, "aaaaaaa1")
	p.Base.Repo.Private = false
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	if _, err := fl.pool.Exec(ctx, `update previews set state = 'failed', reason = 'The deploy failed on server edge-1.', updated_at = now() + interval '1 second' where number = 12`); err != nil {
		t.Fatal(err)
	}
	fl.eng.Comments(ctx)
	if len(c.calls) != 1 || strings.Contains(c.calls[0].body, "edge-1") || strings.Contains(c.calls[0].body, "Shop") ||
		!strings.Contains(c.calls[0].body, "**Stackstead preview: Failed**") || !strings.Contains(c.calls[0].body, "An admin can see why in Stackstead.") {
		t.Fatalf("public comment: %+v", c.calls)
	}
}

// GitHub refusing the comment is noted on the preview, which carries on;
// it is tried again when what the comment says changes.
func TestComment_RefusedIsNotedAndTriedAtTheNextChange(t *testing.T) {
	fl := following(t)
	c := fl.commenting()
	ctx := context.Background()
	c.err = &github.Error{Status: 403, Message: "Resource not accessible by integration"}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.Comments(ctx)
	var problem string
	_ = fl.pool.QueryRow(ctx, `select comment_problem from previews where number = 12`).Scan(&problem)
	if !strings.Contains(problem, "Resource not accessible") {
		t.Fatalf("problem %q", problem)
	}
	if s, _ := fl.preview(t, 12); s != "ready" {
		t.Fatalf("the preview stopped: %q", s)
	}
	fl.eng.Comments(ctx)
	if len(c.calls) != 1 {
		t.Fatalf("tried again with nothing new: %+v", c.calls)
	}
	c.err = nil
	if _, err := fl.pool.Exec(ctx, `update previews set state = 'running', updated_at = now() + interval '1 second' where number = 12`); err != nil {
		t.Fatal(err)
	}
	fl.eng.Comments(ctx)
	_ = fl.pool.QueryRow(ctx, `select comment_problem from previews where number = 12`).Scan(&problem)
	if len(c.calls) != 2 || c.calls[1].id != 0 || problem != "" {
		t.Fatalf("at the next change: %+v %q", c.calls, problem)
	}
}

// GitHub being down is not a refusal: the comment is tried again a minute
// later, with nothing else changing (#1432).
func TestComment_TriedAgainWhenGitHubWasDown(t *testing.T) {
	fl := following(t)
	c := fl.commenting()
	ctx := context.Background()
	c.err = &github.Error{Status: 502, Message: "Bad gateway"}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.Comments(ctx)
	fl.eng.Comments(ctx)
	if len(c.calls) != 1 {
		t.Fatalf("tried again at once: %+v", c.calls)
	}
	c.err = nil
	if _, err := fl.pool.Exec(ctx, `update previews set updated_at = updated_at - interval '2 minutes', comment_at = comment_at - interval '2 minutes' where number = 12`); err != nil {
		t.Fatal(err)
	}
	fl.eng.Comments(ctx)
	fl.eng.Comments(ctx)
	var problem, said string
	_ = fl.pool.QueryRow(ctx, `select comment_problem, comment_said from previews where number = 12`).Scan(&problem, &said)
	if len(c.calls) != 2 || problem != "" || said == "" {
		t.Fatalf("a minute later: %+v, problem %q, said %q; want it written once", c.calls, problem, said)
	}
}

// A preview that waits for its certificate is looked at again until the
// certificate is there, without anything else changing.
func TestComment_CertificatePendingThenReady(t *testing.T) {
	fl := following(t)
	c := fl.commenting()
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if _, err := fl.pool.Exec(ctx, `update previews set state = 'running', updated_at = now() + interval '1 second' where number = 12`); err != nil {
		t.Fatal(err)
	}
	fl.eng.Comments(ctx)
	if len(c.calls) != 1 || !strings.Contains(c.calls[0].body, ": Certificate pending**") {
		t.Fatalf("pending: %+v", c.calls)
	}
	var domain string
	_ = fl.pool.QueryRow(ctx, `select app_domain from workspaces where id = $1`, fl.ws).Scan(&domain)
	if _, err := fl.pool.Exec(ctx, `insert into certificates (id, workspace_id, hosts, cert_sealed, key_sealed, not_after) values (gen_random_uuid(), $1, array['*.' || $2], '\x00', '\x00', now() + interval '60 days')`,
		fl.ws, domain); err != nil {
		t.Fatal(err)
	}
	fl.eng.Comments(ctx)
	if len(c.calls) != 2 || !strings.Contains(c.calls[1].body, ": Ready**") {
		t.Fatalf("ready: %+v", c.calls)
	}
}

// A pull request closed before it was ever told anything is left alone.
func TestComment_ClosedNeverToldIsLeftAlone(t *testing.T) {
	fl := following(t)
	c := fl.commenting()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	p := fl.gh.prs[12]
	p.State = "closed"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != "closed" {
		t.Fatalf("state %q", s)
	}
	fl.eng.Comments(context.Background())
	if len(c.calls) != 0 {
		t.Fatalf("told: %+v", c.calls)
	}
}

// lister is a fake GitHub list of repository 7's open pull requests.
type lister struct {
	open  []github.PullRequest
	err   error
	asked []string // etags sent
	etag  string
}

func (l *lister) list(_ context.Context, inst, repo int64, etag string) ([]github.PullRequest, string, bool, error) {
	l.asked = append(l.asked, etag)
	if l.err != nil {
		return nil, "", false, l.err
	}
	if etag != "" && etag == l.etag {
		return nil, etag, true, nil
	}
	return l.open, l.etag, false, nil
}

func listed(n int, sha, base string) github.PullRequest {
	p := open(n, sha)
	p.Base.Ref = base
	return p
}

func (fl *follow) due(t *testing.T, n int) bool {
	t.Helper()
	var d bool
	if err := fl.pool.QueryRow(context.Background(), `select sync_due from previews where project_id = $1 and number = $2`, fl.project, n).Scan(&d); err != nil {
		t.Fatal(err)
	}
	return d
}

// One list per repository a day: a pull request closed without a delivery
// is read again and its preview closes; one that matches is left alone,
// and counts as read, so it is not read on its own.
func TestDailyCheck_CatchesAMissedClose(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	l := &lister{etag: `"e1"`}
	fl.eng.Open = l.list
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.gh.prs[13] = open(13, "bbbbbbb1")
	fl.deliver(t, 12)
	fl.deliver(t, 13)
	// #12 closed on GitHub; the delivery never came.
	p := fl.gh.prs[12]
	p.State = "closed"
	fl.gh.prs[12] = p
	l.open = []github.PullRequest{listed(13, "bbbbbbb1", "main")}
	if err := fl.eng.DailyCheck(ctx); err != nil {
		t.Fatal(err)
	}
	if len(l.asked) != 1 {
		t.Fatalf("lists: %v, want one for the repository", l.asked)
	}
	if !fl.due(t, 12) || fl.due(t, 13) {
		t.Fatalf("due: #12 %v #13 %v", fl.due(t, 12), fl.due(t, 13))
	}
	read := len(fl.gh.read)
	fl.eng.SyncDue(ctx)
	if s, _ := fl.preview(t, 12); s != "closed" {
		t.Fatalf("#12 %q", s)
	}
	if len(fl.gh.read) != read+1 {
		t.Fatalf("read %d pull requests, want only #12", len(fl.gh.read)-read)
	}
	// Not again within a day.
	if err := fl.eng.DailyCheck(ctx); err != nil || len(l.asked) != 1 {
		t.Fatalf("listed again within a day: %v %v", l.asked, err)
	}
	// 30 hours on, #13 is covered by the check: not read on its own.
	fl.now = fl.now.Add(30 * time.Hour)
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if fl.due(t, 13) {
		t.Fatal("#13 was read on its own although the daily check covered it")
	}
	// The next day's list is asked for with the etag, and an unchanged
	// answer is read from what was stored.
	if err := fl.eng.DailyCheck(ctx); err != nil {
		t.Fatal(err)
	}
	if len(l.asked) != 2 || l.asked[1] != `"e1"` || fl.due(t, 13) {
		t.Fatalf("second day: %v, #13 due %v", l.asked, fl.due(t, 13))
	}
}

// A new commit, a new base branch or a reopen without a delivery is read
// again; #14's reopen comes back as open from GitHub.
func TestDailyCheck_NewCommitBaseOrReopen(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	l := &lister{}
	fl.eng.Open = l.list
	for _, n := range []int{12, 13, 14} {
		fl.gh.prs[n] = open(n, "aaaaaaa1")
		fl.deliver(t, n)
	}
	p := fl.gh.prs[14]
	p.State = "closed"
	fl.gh.prs[14] = p
	fl.deliver(t, 14)
	p.State = "open"
	fl.gh.prs[14] = p
	l.open = []github.PullRequest{listed(12, "aaaaaaa2", "main"), listed(13, "aaaaaaa1", "next"), listed(14, "aaaaaaa1", "main")}
	if err := fl.eng.DailyCheck(ctx); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{12, 13, 14} {
		if !fl.due(t, n) {
			t.Fatalf("#%d not read again", n)
		}
	}
	fl.eng.SyncDue(ctx)
	if s, _ := fl.preview(t, 14); s == "closed" {
		t.Fatal("#14 reopened is still closed")
	}
}

// GitHub's rate limit stops the check until the time GitHub gives, and is
// never read as "closed".
func TestDailyCheck_RateLimitStopsAndNothingCloses(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	l := &lister{err: &github.Error{Status: 403, Message: "API rate limit exceeded", Until: fl.now.Add(time.Hour)}}
	fl.eng.Open = l.list
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if err := fl.eng.DailyCheck(ctx); err != nil {
		t.Fatal(err)
	}
	if fl.due(t, 12) {
		t.Fatal("a rate-limited list marked #12")
	}
	if s, _ := fl.preview(t, 12); s != "ready" {
		t.Fatalf("#12 %q", s)
	}
	if err := fl.eng.DailyCheck(ctx); err != nil || len(l.asked) != 1 {
		t.Fatalf("asked again before the limit lifts: %v %v", l.asked, err)
	}
	var problem string
	_ = fl.pool.QueryRow(ctx, `select problem from preview_repo_checks where repo_id = 7`).Scan(&problem)
	if !strings.Contains(problem, "rate limit") {
		t.Fatalf("problem %q", problem)
	}
	fl.now = fl.now.Add(61 * time.Minute)
	l.err = nil
	l.open = []github.PullRequest{listed(12, "aaaaaaa1", "main")}
	if err := fl.eng.DailyCheck(ctx); err != nil || len(l.asked) != 2 || fl.due(t, 12) {
		t.Fatalf("after the limit: %v %v due %v", l.asked, err, fl.due(t, 12))
	}
	// Any other failure waits an hour, and changes nothing either.
	fl.now = fl.now.Add(25 * time.Hour)
	l.err = errors.New("could not reach GitHub")
	if err := fl.eng.DailyCheck(ctx); err != nil || fl.due(t, 12) {
		t.Fatalf("failure: %v due %v", err, fl.due(t, 12))
	}
}

// A repository turned public, or an author turned outside, without a
// delivery, is read again: what the comment may say, and whether the
// copy keeps the app's variables, follow it (owner's review of #1378, 5).
func TestDailyCheck_PublicOrOutsideIsReadAgain(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	l := &lister{}
	fl.eng.Open = l.list
	for _, n := range []int{12, 13, 14} {
		fl.gh.prs[n] = open(n, "aaaaaaa1")
		fl.deliver(t, n)
	}
	public := listed(12, "aaaaaaa1", "main")
	public.Base.Repo.Private = false
	gone := listed(13, "aaaaaaa1", "main")
	gone.AuthorAssociation = "CONTRIBUTOR"
	l.open = []github.PullRequest{public, gone, listed(14, "aaaaaaa1", "main")}
	if err := fl.eng.DailyCheck(ctx); err != nil {
		t.Fatal(err)
	}
	if !fl.due(t, 12) || !fl.due(t, 13) || fl.due(t, 14) {
		t.Fatalf("due: #12 %v #13 %v #14 %v", fl.due(t, 12), fl.due(t, 13), fl.due(t, 14))
	}
}

// GitHub's rate limit holds every repository of that installation, not
// only the one refused.
func TestDailyCheck_RateLimitHoldsTheInstallation(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	l := &lister{err: &github.Error{Status: 429, Message: "slow down", Until: fl.now.Add(time.Hour)}}
	fl.eng.Open = l.list
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	// Another repository of the same installation, previewed by a row of its own.
	if _, err := fl.pool.Exec(ctx, `insert into previews (id, workspace_id, project_id, installation_id, repo_id, repo, number, head_sha, state)
		values (gen_random_uuid(), $1, $2, 42, 8, 'acme/other', 3, 'ccccccc1', 'ready')`, fl.ws, fl.project); err != nil {
		t.Fatal(err)
	}
	if err := fl.eng.DailyCheck(ctx); err != nil {
		t.Fatal(err)
	}
	if err := fl.eng.DailyCheck(ctx); err != nil {
		t.Fatal(err)
	}
	if len(l.asked) != 1 {
		t.Fatalf("asked %d times at the rate limit, want 1", len(l.asked))
	}
}

// A GitHub that does not answer about a comment holds up no pull request's
// preview (#1432).
func TestComment_AHangingOneHoldsUpNoPreview(t *testing.T) {
	fl := following(t)
	ctx, stop := context.WithCancel(context.Background())
	asked := make(chan struct{}, 1)
	fl.eng.Comment = func(ctx context.Context, _, _ int64, _ int, _ int64, _ string) (int64, error) {
		select {
		case asked <- struct{}{}:
		default:
		}
		<-ctx.Done()
		return 0, ctx.Err()
	}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	done := make(chan struct{})
	go func() { defer close(done); fl.eng.Run(ctx) }()
	defer func() { stop(); <-done }()
	select {
	case <-asked:
	case <-time.After(15 * time.Second):
		t.Fatal("the comment was never written")
	}
	if _, err := fl.pool.Exec(ctx, `update previews set sync_due = true, title = 'old' where number = 12`); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		var due bool
		_ = fl.pool.QueryRow(ctx, `select sync_due from previews where number = 12`).Scan(&due)
		if !due {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the pull request was not read while a comment hung")
}
