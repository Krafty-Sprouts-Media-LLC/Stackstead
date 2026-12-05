// The owner's review of #1378: what must hold before any preview copy is
// made.
package previews_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// withCopy gives preview #n a copy, as the next step will.
func (fl *follow) withCopy(t *testing.T, n int) uuid.UUID {
	t.Helper()
	env := fl.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": fl.project, "name": "pr-" + strconv.Itoa(n), "serverId": fl.srv})["id"].(uuid.UUID)
	if _, err := fl.pool.Exec(context.Background(), `update previews set environment_id = $1 where project_id = $2 and number = $3`, env, fl.project, n); err != nil {
		t.Fatal(err)
	}
	return env
}

// removedNow: a closed preview whose copy goes now, not after any keep.
func (fl *follow) removedNow(t *testing.T, n int) {
	t.Helper()
	var due bool
	if err := fl.pool.QueryRow(context.Background(), `select remove_at <= now() + interval '1 minute' from previews where project_id = $1 and number = $2`,
		fl.project, n).Scan(&due); err != nil || !due {
		t.Fatalf("#%d is not removed now: %v", n, err)
	}
}

// 1: switching previews off, or "never", ends a preview that has a copy,
// also while GitHub can't be read.
func TestReview1378_OffOrNeverEndsACopy(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	admin := as(tenancy.RoleAdmin)
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "keepDays": 3})
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.withCopy(t, 12)
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.deliver(t, 61)
	fl.must(t, admin, "preview.allow", map[string]any{"previewId": fl.id(t, 61), "sha": "bbbbbbb1"})
	fl.withCopy(t, 61)

	// "Never" for outside pull requests, read from GitHub.
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "outside": "never"})
	fl.deliver(t, 61)
	if s, why := fl.preview(t, 61); s != previews.StateClosed || !strings.Contains(why, "not made for pull requests from a fork") {
		t.Fatalf("#61 under never: %q %q", s, why)
	}
	fl.removedNow(t, 61)
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("an inside one under never: %q", s)
	}

	// Off, with GitHub down: the tick alone closes it.
	fl.gh.err = errors.New("GitHub is down")
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "on": false})
	fl.eng.SyncDue(ctx)
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, why := fl.preview(t, 12); s != previews.StateClosed || why != "Previews were switched off for this app." {
		t.Fatalf("#12 after off: %q %q", s, why)
	}
	fl.removedNow(t, 12)

	// And read from GitHub, it stays closed.
	fl.gh.err = nil
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateClosed {
		t.Fatalf("#12 read again while off: %q", s)
	}
}

// 2: an inside pull request that turns outside (its author left the
// organisation) loses the copy made with the app's variables; a new one
// is made once allowed, never into the old copy.
func TestReview1378_InsideTurnedOutsideIsRemade(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	admin := as(tenancy.RoleAdmin)
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	env := fl.withCopy(t, 12)

	left := open(12, "aaaaaaa1")
	left.AuthorAssociation = "CONTRIBUTOR"
	fl.gh.prs[12] = left
	fl.deliver(t, 12)
	s, why := fl.preview(t, 12)
	if s != previews.StateClosed || !strings.Contains(why, "#12 is now from outside: its preview had the app's variables, so it is deleted") {
		t.Fatalf("turned outside: %q %q", s, why)
	}
	fl.removedNow(t, 12)
	if _, err := fl.exec(admin, "preview.allow", map[string]any{"previewId": fl.id(t, 12), "sha": "aaaaaaa1"}); err == nil {
		t.Fatal("allowed a commit into the copy made with the app's variables")
	}
	// A new commit while the old copy is still there: it stays closed.
	left = open(12, "aaaaaaa2")
	left.AuthorAssociation = "CONTRIBUTOR"
	fl.gh.prs[12] = left
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateClosed {
		t.Fatalf("new commit before the copy is deleted: %q", s)
	}
	// Once the copy is deleted, it asks for an approval like any outside one.
	if _, err := fl.pool.Exec(ctx, `delete from environments where id = $1`, env); err != nil {
		t.Fatal(err)
	}
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateWaitingApproval {
		t.Fatalf("after the copy went: %q", s)
	}
	var remake bool
	_ = fl.pool.QueryRow(ctx, `select remake from previews where number = 12`).Scan(&remake)
	if remake {
		t.Fatal("still marked to be remade with no copy")
	}
	fl.must(t, admin, "preview.allow", map[string]any{"previewId": fl.id(t, 12), "sha": "aaaaaaa2"})
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("allowed: %q", s)
	}
}

// 3: a repository moved to another account is read through the
// installation that now delivers for it; one nobody can read any more is
// deleted after 3 days.
func TestReview1378_MovedRepository(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if _, err := fl.pool.Exec(ctx, `insert into github_installations (id, workspace_id, installation_id, account_login, account_type)
		values ($1, $2, 43, 'acme-new', 'Organization')`, uuid.Must(uuid.NewV7()), fl.ws); err != nil {
		t.Fatal(err)
	}
	fl.gh.inst = 43 // moved: only the new installation can read it
	fl.gh.prs[12] = open(12, "aaaaaaa2")
	if _, err := previews.Nudge(ctx, fl.pool, 43, 7, 12); err != nil {
		t.Fatal(err)
	}
	fl.eng.SyncDue(ctx)
	if got := fl.gh.insts[len(fl.gh.insts)-1]; got != 43 {
		t.Fatalf("read as installation %d", got)
	}
	var head string
	_ = fl.pool.QueryRow(ctx, `select head_sha from previews where number = 12`).Scan(&head)
	if head != "aaaaaaa2" {
		t.Fatalf("head %q", head)
	}
	// Another workspace's installation never takes it over.
	other := uuid.Must(uuid.NewV7())
	if _, err := fl.pool.Exec(ctx, `insert into workspaces (id, name, slug) values ($1, 'Other', 'other')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := fl.pool.Exec(ctx, `insert into github_installations (id, workspace_id, installation_id, account_login, account_type)
		values ($1, $2, 44, 'mallory', 'Organization')`, uuid.Must(uuid.NewV7()), other); err != nil {
		t.Fatal(err)
	}
	if _, err := previews.Nudge(ctx, fl.pool, 44, 7, 12); err != nil {
		t.Fatal(err)
	}
	var inst int64
	_ = fl.pool.QueryRow(ctx, `select installation_id from previews where number = 12`).Scan(&inst)
	if inst != 43 {
		t.Fatalf("another workspace's installation took it: %d", inst)
	}

	// Access is lost: nothing for 3 days, then it is deleted.
	fl.withCopy(t, 12)
	fl.gh.inst = 99
	fl.deliver(t, 12)
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("closed at once: %q", s)
	}
	fl.now = fl.now.Add(73 * time.Hour)
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, why := fl.preview(t, 12); s != previews.StateClosed || !strings.Contains(why, "could not read #12 for 3 days") {
		t.Fatalf("after 3 days: %q %q", s, why)
	}
	fl.removedNow(t, 12)
}

// 4: an approval waits for a read GitHub said is due, and a waiting one
// goes on only with a live approval of the commit it is at.
func TestReview1378_ApprovalIsOfTheHeadAsRead(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	admin := as(tenancy.RoleAdmin)
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.deliver(t, 61)
	id := fl.id(t, 61)
	// A push arrived; it is not read yet.
	fl.gh.prs[61] = fork(open(61, "bbbbbbb2"))
	if _, err := previews.Nudge(ctx, fl.pool, 42, 7, 61); err != nil {
		t.Fatal(err)
	}
	if _, err := fl.exec(admin, "preview.allow", map[string]any{"previewId": id, "sha": "bbbbbbb1"}); err == nil ||
		!strings.Contains(err.Error(), "Checking #61 for new commits; try again in a moment.") {
		t.Fatalf("allowed while a read is due: %v", err)
	}
	// A read that failed and waits to be tried again holds it too.
	fl.gh.err = errors.New("GitHub is down")
	fl.eng.SyncDue(ctx)
	if _, err := fl.exec(admin, "preview.allow", map[string]any{"previewId": id, "sha": "bbbbbbb1"}); err == nil {
		t.Fatal("allowed while a read is backing off")
	}
	fl.gh.err = nil
	if _, err := fl.pool.Exec(ctx, `update previews set retry_at = now() where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	fl.eng.SyncDue(ctx)
	fl.must(t, admin, "preview.allow", map[string]any{"previewId": id, "sha": "bbbbbbb2"})

	// Waiting for room, its head changes underneath (as a read would
	// leave it): it is not promoted on the old approval.
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "maxOpen": 1})
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.gh.prs[62] = fork(open(62, "ccccccc1"))
	fl.deliver(t, 62)
	fl.must(t, admin, "preview.allow", map[string]any{"previewId": fl.id(t, 62), "sha": "ccccccc1"})
	if s, _ := fl.preview(t, 62); s != previews.StateWaiting {
		t.Fatalf("#62 %q", s)
	}
	if _, err := fl.pool.Exec(ctx, `update previews set head_sha = 'ccccccc2' where number = 62;
		update previews set state = 'closed' where number in (12, 61)`); err != nil {
		t.Fatal(err)
	}
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, why := fl.preview(t, 62); s != previews.StateWaitingApproval || !strings.Contains(why, "allow commit ccccccc") {
		t.Fatalf("#62 promoted on an old approval: %q %q", s, why)
	}
}

// 5: every pull request is read at least daily, so a missed delivery
// catches up.
func TestReview1378_ReadDaily(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	closed := open(12, "aaaaaaa1")
	closed.State = "closed"
	fl.gh.prs[12] = closed // the delivery was missed
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	fl.eng.SyncDue(ctx)
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("read again before a day: %q", s)
	}
	fl.now = fl.now.Add(25 * time.Hour)
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	fl.eng.SyncDue(ctx)
	if s, _ := fl.preview(t, 12); s != previews.StateClosed {
		t.Fatalf("after a day: %q", s)
	}
}

// 6: previews now copied from a copy building another repository: that
// repository's #12 takes the old #12's place, or, while the old one's copy
// is still there, the page says why it has none yet.
func TestReview1378_SameNumberOfAnotherRepository(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = fork(open(12, "aaaaaaa1")) // waits for an approval: no copy is being made
	fl.deliver(t, 12)
	fl.gh.prs[13] = open(13, "aaaaaaa3")
	fl.deliver(t, 13)
	fl.withCopy(t, 13)
	if _, err := fl.pool.Exec(ctx, `update services set source = jsonb_set(source, '{git,repoId}', '8') where environment_id = $1`, fl.stg); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{12, 13} {
		if _, err := previews.Nudge(ctx, fl.pool, 42, 8, n); err != nil {
			t.Fatal(err)
		}
	}
	var repo int64
	var state string
	_ = fl.pool.QueryRow(ctx, `select repo_id, state from previews where number = 12`).Scan(&repo, &state)
	if repo != 8 || state != previews.StateNew {
		t.Fatalf("#12 of the new repository: repo %d state %q", repo, state)
	}
	_ = fl.pool.QueryRow(ctx, `select repo_id from previews where number = 13`).Scan(&repo)
	if repo != 7 {
		t.Fatalf("#13 with a copy was taken over: repo %d", repo)
	}
	list, err := previews.List(ctx, fl.pool, fl.ws, fl.project)
	if err != nil {
		t.Fatal(err)
	}
	var note string
	for _, p := range list {
		if p.Number == 13 {
			note = p.Note
		}
	}
	if !strings.Contains(note, "Pull request #13 of the repository previews now come from gets its preview once this one is deleted.") {
		t.Fatalf("note %q", note)
	}
}

// Re-review: the turn is caught while the pull request is closed and its
// copy kept, and holds if it turns inside again; once the copy is gone it
// asks for an approval without waiting for a push.
func TestReview1378_RemakeSurvivesCloseAndReopen(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	admin := as(tenancy.RoleAdmin)
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "keepDays": 3})
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	env := fl.withCopy(t, 12)
	closed := open(12, "aaaaaaa1")
	closed.State = "closed"
	fl.gh.prs[12] = closed
	fl.deliver(t, 12)
	// The author leaves while it is closed and kept.
	closed.AuthorAssociation = "CONTRIBUTOR"
	fl.gh.prs[12] = closed
	fl.deliver(t, 12)
	fl.removedNow(t, 12)
	// Reopened: it stays closed, nothing to allow.
	reopened := open(12, "aaaaaaa1")
	reopened.AuthorAssociation = "CONTRIBUTOR"
	fl.gh.prs[12] = reopened
	fl.deliver(t, 12)
	if s, why := fl.preview(t, 12); s != previews.StateClosed || !strings.Contains(why, "#12 is now from outside") {
		t.Fatalf("reopened: %q %q", s, why)
	}
	if _, err := fl.exec(admin, "preview.allow", map[string]any{"previewId": fl.id(t, 12), "sha": "aaaaaaa1"}); err == nil {
		t.Fatal("allowed into the copy with the app's variables")
	}
	// Inside again while the copy is still there: still closed.
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, why := fl.preview(t, 12); s != previews.StateClosed || !strings.Contains(why, "deleted first") {
		t.Fatalf("inside again before the copy went: %q %q", s, why)
	}
	// Outside, the copy goes; the tick reads it at once.
	fl.gh.prs[12] = reopened
	fl.deliver(t, 12)
	if _, err := fl.pool.Exec(ctx, `delete from environments where id = $1`, env); err != nil {
		t.Fatal(err)
	}
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	fl.eng.SyncDue(ctx)
	if s, _ := fl.preview(t, 12); s != previews.StateWaitingApproval {
		t.Fatalf("after the copy went: %q", s)
	}
}

// Re-review: switching off also ends a closed preview's kept copy now.
func TestReview1378_OffEndsAKeptCopy(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	admin := as(tenancy.RoleAdmin)
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "keepDays": 3})
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.withCopy(t, 12)
	closed := open(12, "aaaaaaa1")
	closed.State = "closed"
	fl.gh.prs[12] = closed
	fl.deliver(t, 12)
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "on": false})
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	fl.removedNow(t, 12)
}

// Re-review: a row whose copy may be being made is never handed to
// another repository's pull request; once it is gone, the tick hands it
// over.
func TestReview1378_HandOverWaitsForTheCopy(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12) // ready: step 4 may be making its copy
	if _, err := fl.pool.Exec(ctx, `update services set source = jsonb_set(source, '{git,repoId}', '8') where environment_id = $1`, fl.stg); err != nil {
		t.Fatal(err)
	}
	if _, err := previews.Nudge(ctx, fl.pool, 42, 8, 12); err != nil {
		t.Fatal(err)
	}
	var repo int64
	_ = fl.pool.QueryRow(ctx, `select repo_id from previews where number = 12`).Scan(&repo)
	if repo != 7 {
		t.Fatalf("a ready row was taken over: repo %d", repo)
	}
	// Read: it is no longer built from here, so it is off; then handed over.
	fl.eng.SyncDue(ctx)
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	_ = fl.pool.QueryRow(ctx, `select repo_id, state from previews where number = 12`).Scan(&repo, &state)
	if repo != 8 || state != previews.StateNew {
		t.Fatalf("after: repo %d state %q", repo, state)
	}
}

// Re-review: a read that finds the row handed to another repository's
// pull request meanwhile writes nothing onto it.
func TestReview1378_ReadDuringHandOverWritesNothing(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = fork(open(12, "aaaaaaa1"))
	fl.deliver(t, 12)
	id := fl.id(t, 12)
	if _, err := previews.Nudge(ctx, fl.pool, 42, 7, 12); err != nil {
		t.Fatal(err)
	}
	pull := fl.eng.Pull
	fl.eng.Pull = func(ctx context.Context, inst, repo int64, n int) (github.PullRequest, error) {
		p, err := pull(ctx, inst, repo, n)
		// The takeover commits while GitHub answers.
		if _, xerr := fl.pool.Exec(ctx, `update previews set repo_id = 8, head_sha = '', state = 'new', sync_due = true where id = $1`, id); xerr != nil {
			t.Fatal(xerr)
		}
		return p, err
	}
	if err := fl.eng.Sync(ctx, id); err != nil {
		t.Fatal(err)
	}
	var head, state string
	_ = fl.pool.QueryRow(ctx, `select head_sha, state from previews where id = $1`, id).Scan(&head, &state)
	if head != "" || state != previews.StateNew {
		t.Fatalf("the old repository's read was written: head %q state %q", head, state)
	}
}
