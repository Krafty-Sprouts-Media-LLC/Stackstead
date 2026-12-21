// #1306 step 3: previews follow their pull requests, read from GitHub by
// the repository's id; who is trusted, approvals per commit and their
// lapses, the limits, and closing.
package previews_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// gh is a fake GitHub: the pull requests of repository 7 as they are now.
type gh struct {
	prs   map[int]github.PullRequest
	err   error
	read  []int64 // repository ids asked for
	insts []int64 // installations asked as
	inst  int64   // the installation that can read it (0: 42)
}

func (g *gh) pull(_ context.Context, inst, repo int64, n int) (github.PullRequest, error) {
	g.read = append(g.read, repo)
	g.insts = append(g.insts, inst)
	if g.err != nil {
		return github.PullRequest{}, g.err
	}
	can := g.inst
	if can == 0 {
		can = 42
	}
	p, ok := g.prs[n]
	if !ok || inst != can || repo != 7 {
		return github.PullRequest{}, &github.Error{Status: 404, Message: "Not Found"}
	}
	return p, nil
}

// open is an open pull request from a member, on main, in acme/shop.
func open(n int, sha string) github.PullRequest {
	var p github.PullRequest
	p.Number, p.State, p.Title = n, "open", "Change "+sha
	p.Base.Ref = "main"
	p.Base.Repo.ID, p.Base.Repo.FullName, p.Base.Repo.Private = 7, "acme/shop", true
	p.Head.SHA = sha
	p.Head.Repo = &struct {
		ID int64 `json:"id"`
	}{7}
	p.User.Login, p.User.Type = "ada", "User"
	p.AuthorAssociation = "MEMBER"
	return p
}

func fork(p github.PullRequest) github.PullRequest {
	p.Head.Repo = &struct {
		ID int64 `json:"id"`
	}{99}
	p.AuthorAssociation = "CONTRIBUTOR"
	return p
}

type follow struct {
	*fixture
	gh  *gh
	eng *previews.Engine
	now time.Time
}

// following: Shop's previews are on (app domain, staging built from
// acme/shop's main through installation 42).
func following(t *testing.T) *follow {
	t.Helper()
	f := setup(t)
	f.appDomain(t)
	f.fromGitHub(t)
	// Installation 42 is the workspace's.
	if _, err := f.pool.Exec(context.Background(), `insert into github_installations (id, workspace_id, installation_id, account_login, account_type)
		values ($1, $2, 42, 'acme', 'Organization')`, uuid.Must(uuid.NewV7()), f.ws); err != nil {
		t.Fatal(err)
	}
	f.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": f.project, "on": true})
	// Shop's parts have run for a day: the server's own measure includes them,
	// so their limits no longer count as new (#2050).
	if _, err := f.pool.Exec(context.Background(), `update services set created_at = now() - interval '1 day' where workspace_id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
	g := &gh{prs: map[int]github.PullRequest{}}
	fl := &follow{fixture: f, gh: g, now: time.Now()}
	fl.eng = &previews.Engine{Pool: f.pool, Pull: g.pull, Box: f.box, Now: func() time.Time { return fl.now }}
	return fl
}

// deliver nudges #n as a delivery would, and reads what was nudged.
func (fl *follow) deliver(t *testing.T, n int) {
	t.Helper()
	if _, err := previews.Nudge(context.Background(), fl.pool, 42, 7, n); err != nil {
		t.Fatal(err)
	}
	fl.eng.SyncDue(context.Background())
}

func (fl *follow) preview(t *testing.T, n int) (state, reason string) {
	t.Helper()
	if err := fl.pool.QueryRow(context.Background(), `select state, reason from previews where project_id = $1 and number = $2`, fl.project, n).
		Scan(&state, &reason); err != nil {
		t.Fatalf("#%d: %v", n, err)
	}
	return state, reason
}

func (fl *follow) id(t *testing.T, n int) uuid.UUID {
	t.Helper()
	var id uuid.UUID
	if err := fl.pool.QueryRow(context.Background(), `select id from previews where project_id = $1 and number = $2`, fl.project, n).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestFollow_InsidePullRequestIsReady(t *testing.T) {
	fl := following(t)
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("state %q", s)
	}
	var repo, title string
	_ = fl.pool.QueryRow(context.Background(), `select repo, title from previews where number = 12`).Scan(&repo, &title)
	if repo != "acme/shop" || title != "Change aaaaaaa1" {
		t.Fatalf("repo %q title %q", repo, title)
	}
	for _, id := range fl.gh.read {
		if id != 7 {
			t.Fatalf("read repository %d: pull requests are read by the repository's id", id)
		}
	}
	list, err := previews.List(context.Background(), fl.pool, fl.ws, fl.project)
	if err != nil || len(list) != 1 || list[0].Number != 12 || list[0].Outside {
		t.Fatalf("list %+v %v", list, err)
	}
}

// A delivery is only a nudge: what GitHub says now wins, whatever the
// delivery said or the order they came in.
func TestFollow_WhatIsReadNowWins(t *testing.T) {
	fl := following(t)
	p := open(12, "aaaaaaa1")
	p.State = "closed" // the "opened" delivery arrives after the pull request closed
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateClosed {
		t.Fatalf("state %q, want closed", s)
	}
	// Reopened: ready again.
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("reopened: %q", s)
	}
}

func TestFollow_ClosedIsRemovedPerTheRule(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	f := fl.fixture
	f.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": f.project, "keepDays": 3})
	p := open(12, "aaaaaaa1")
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	p.State = "closed"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	var removeAt time.Time
	_ = fl.pool.QueryRow(ctx, `select remove_at from previews where number = 12`).Scan(&removeAt)
	if d := removeAt.Sub(fl.now); d < 71*time.Hour || d > 73*time.Hour {
		t.Fatalf("removed %v after closing, want 3 days", d)
	}
	// Another delivery while closed keeps the first time.
	fl.now = fl.now.Add(time.Hour)
	fl.deliver(t, 12)
	var again time.Time
	_ = fl.pool.QueryRow(ctx, `select remove_at from previews where number = 12`).Scan(&again)
	if !again.Equal(removeAt) {
		t.Fatalf("remove_at moved from %v to %v", removeAt, again)
	}
}

// Retargeted away from the copied-from copy's branch: closed at once;
// retargeted back: a preview again.
func TestFollow_RetargetAwayAndBack(t *testing.T) {
	fl := following(t)
	p := open(12, "aaaaaaa1")
	p.Base.Ref = "release"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	if s, why := fl.preview(t, 12); s != previews.StateClosed || !strings.Contains(why, "no longer targets main") {
		t.Fatalf("state %q %q", s, why)
	}
	p.Base.Ref = "main"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("retargeted back: %q", s)
	}
}

// An outside pull request waits for an owner or admin, and the approval
// is for the commit they saw.
func TestFollow_OutsideWaitsForAnApprovalOfThatCommit(t *testing.T) {
	fl := following(t)
	f := fl.fixture
	admin := as(tenancy.RoleAdmin)
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.deliver(t, 61)
	s, why := fl.preview(t, 61)
	if s != previews.StateWaitingApproval || !strings.Contains(why, "#61 from a fork waits for an owner or admin to allow commit bbbbbbb") {
		t.Fatalf("state %q %q", s, why)
	}
	id := fl.id(t, 61)
	if _, err := f.exec(as(tenancy.RoleDeveloper), "preview.allow", map[string]any{"previewId": id, "sha": "bbbbbbb1"}); err == nil {
		t.Fatal("a developer allowed an outside commit")
	}
	// The head moves while the admin looks.
	fl.gh.prs[61] = fork(open(61, "bbbbbbb2"))
	fl.deliver(t, 61)
	if _, err := f.exec(admin, "preview.allow", map[string]any{"previewId": id, "sha": "bbbbbbb1"}); err == nil ||
		!strings.Contains(err.Error(), "#61 has a newer commit; look at it first") {
		t.Fatalf("allowed a commit that is no longer the head: %v", err)
	}
	f.must(t, admin, "preview.allow", map[string]any{"previewId": id, "sha": "bbbbbbb2"})
	if s, _ := fl.preview(t, 61); s != previews.StateReady {
		t.Fatalf("allowed: %q", s)
	}
	// Another delivery for the same commit keeps it allowed.
	fl.deliver(t, 61)
	if s, _ := fl.preview(t, 61); s != previews.StateReady {
		t.Fatalf("after another delivery: %q", s)
	}
	// A new push asks again.
	fl.gh.prs[61] = fork(open(61, "bbbbbbb3"))
	fl.deliver(t, 61)
	if s, _ := fl.preview(t, 61); s != previews.StateWaitingApproval {
		t.Fatalf("new push: %q", s)
	}
	f.must(t, admin, "preview.decline", map[string]any{"previewId": id, "sha": "bbbbbbb3"})
	fl.deliver(t, 61)
	if s, _ := fl.preview(t, 61); s != previews.StateDeclined {
		t.Fatalf("declined, then another delivery: %q", s)
	}
	var said int
	_ = fl.pool.QueryRow(context.Background(), `select count(*) from activity where action in ('preview.allow', 'preview.decline')`).Scan(&said)
	if said != 2 {
		t.Fatalf("activity lines = %d", said)
	}
}

// A bot's and an outside author's pull requests from the repository itself
// are outside too; "never" makes nothing.
func TestFollow_BotsAndOutsideAuthors(t *testing.T) {
	fl := following(t)
	bot := open(70, "ccccccc1")
	bot.User.Type = "Bot"
	fl.gh.prs[70] = bot
	collab := open(71, "ccccccc2")
	collab.AuthorAssociation = "COLLABORATOR"
	fl.gh.prs[71] = collab
	fl.deliver(t, 70)
	fl.deliver(t, 71)
	if s, why := fl.preview(t, 70); s != previews.StateWaitingApproval || !strings.Contains(why, "from a bot") {
		t.Fatalf("bot: %q %q", s, why)
	}
	if s, why := fl.preview(t, 71); s != previews.StateWaitingApproval || !strings.Contains(why, "from outside") {
		t.Fatalf("collaborator: %q %q", s, why)
	}
	fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "outside": "never"})
	fl.deliver(t, 70)
	if s, _ := fl.preview(t, 70); s != previews.StateNever {
		t.Fatalf("never: %q", s)
	}
}

// An approval whose build hasn't started in 24 hours lapses; a request
// nobody answers lapses after 7 days, and the next push asks again.
func TestFollow_ApprovalsAndRequestsLapse(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	f := fl.fixture
	admin := as(tenancy.RoleAdmin)
	f.must(t, admin, "previews.set", map[string]any{"projectId": f.project, "maxOpen": 1})
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12) // takes the one place
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.deliver(t, 61)
	f.must(t, admin, "preview.allow", map[string]any{"previewId": fl.id(t, 61), "sha": "bbbbbbb1"})
	if s, _ := fl.preview(t, 61); s != previews.StateWaiting {
		t.Fatalf("allowed with no room: %q", s)
	}
	// 25 hours on, still no room: the approval lapses.
	fl.now = fl.now.Add(25 * time.Hour)
	if _, err := f.pool.Exec(ctx, `update previews set approved_at = approved_at - interval '25 hours' where number = 61`); err != nil {
		t.Fatal(err)
	}
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, why := fl.preview(t, 61); s != previews.StateWaitingApproval || !strings.Contains(why, "lapsed") {
		t.Fatalf("after 25 hours: %q %q", s, why)
	}
	// Nobody answers for 7 days.
	if _, err := f.pool.Exec(ctx, `update previews set asked_at = asked_at - interval '8 days' where number = 61`); err != nil {
		t.Fatal(err)
	}
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, _ := fl.preview(t, 61); s != previews.StateNotApproved {
		t.Fatalf("after 7 days: %q", s)
	}
	fl.deliver(t, 61) // the same commit: still not approved
	if s, _ := fl.preview(t, 61); s != previews.StateNotApproved {
		t.Fatalf("same commit again: %q", s)
	}
	fl.gh.prs[61] = fork(open(61, "bbbbbbb2"))
	fl.deliver(t, 61)
	if s, _ := fl.preview(t, 61); s != previews.StateWaitingApproval {
		t.Fatalf("next push: %q", s)
	}
}

// Over the app's limit a pull request waits, oldest first, and starts when
// one closes.
func TestFollow_WaitsForRoomOldestFirst(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "maxOpen": 1})
	for _, n := range []int{12, 13, 14} {
		fl.gh.prs[n] = open(n, "aaaaaa"+string(rune('0'+n-10)))
		fl.deliver(t, n)
	}
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("#12: %q", s)
	}
	if s, why := fl.preview(t, 13); s != previews.StateWaiting || !strings.Contains(why, "the most this app allows") {
		t.Fatalf("#13: %q %q", s, why)
	}
	// #14 delivered again: still behind #13.
	fl.deliver(t, 14)
	p := fl.gh.prs[12]
	p.State = "closed"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, _ := fl.preview(t, 13); s != previews.StateReady {
		t.Fatalf("#13 after #12 closed: %q", s)
	}
	if s, _ := fl.preview(t, 14); s != previews.StateWaiting {
		t.Fatalf("#14: %q", s)
	}
}

// At most 4 previews on a server, across apps.
func TestFollow_FourPerServer(t *testing.T) {
	fl := following(t)
	fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "maxOpen": 6})
	for n := 1; n <= 5; n++ {
		fl.gh.prs[n] = open(n, "ddddddd"+string(rune('0'+n)))
		fl.deliver(t, n)
	}
	if s, why := fl.preview(t, 5); s != previews.StateWaiting || !strings.Contains(why, "this server already runs 4 previews") {
		t.Fatalf("#5: %q %q", s, why)
	}
}

// Previews off, or no app domain: no new preview, and none listed.
func TestFollow_NoneWhenOffOrWithoutAnAppDomain(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	if _, err := fl.pool.Exec(ctx, `update workspaces set app_domain = null where id = $1`, fl.ws); err != nil {
		t.Fatal(err)
	}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, why := fl.preview(t, 12); s != previews.StateOff || why != previews.NeedsAppDomain {
		t.Fatalf("no app domain: %q %q", s, why)
	}
	if list, _ := previews.List(ctx, fl.pool, fl.ws, fl.project); len(list) != 0 {
		t.Fatalf("listed %+v", list)
	}
	fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "on": false})
	if out, _ := previews.Nudge(ctx, fl.pool, 42, 7, 13); !strings.Contains(out, "no app previews") {
		t.Fatalf("nudge with previews off = %q", out)
	}
}

// GitHub can't be read: nothing changes.
func TestFollow_NothingChangesWhenGitHubFails(t *testing.T) {
	fl := following(t)
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.gh.err = errors.New("GitHub is down")
	p := fl.gh.prs[12]
	p.State = "closed"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("state %q after GitHub failed", s)
	}
}

// Review of step 3, 1: a rule changed while a preview waits is the rule
// it is made under: "never" since it was allowed means no preview.
func TestFollow_RulesNowGateWaitingAndAllowed(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	admin := as(tenancy.RoleAdmin)
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "maxOpen": 1})
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.gh.prs[62] = fork(open(62, "bbbbbbb2"))
	fl.deliver(t, 61)
	fl.deliver(t, 62)
	fl.must(t, admin, "preview.allow", map[string]any{"previewId": fl.id(t, 61), "sha": "bbbbbbb1"})
	if s, _ := fl.preview(t, 61); s != previews.StateWaiting {
		t.Fatalf("#61 %q", s)
	}
	// Forks become "never"; #12 closes, so there is room.
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "outside": "never"})
	if _, err := fl.exec(admin, "preview.allow", map[string]any{"previewId": fl.id(t, 62), "sha": "bbbbbbb2"}); err == nil {
		t.Fatal("allowed a fork's commit under never")
	}
	fl.gh.err = errors.New("GitHub is down") // nothing re-read: the tick alone must hold
	if _, err := fl.pool.Exec(ctx, `update previews set state = 'closed' where number = 12`); err != nil {
		t.Fatal(err)
	}
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if s, _ := fl.preview(t, 61); s != previews.StateNever {
		t.Fatalf("#61 after never: %q", s)
	}
}

// Review of step 3, 2: a long title is cut by characters, never mid-way
// through one.
func TestFollow_LongTitleIsCutCleanly(t *testing.T) {
	fl := following(t)
	p := open(12, "aaaaaaa1")
	p.Title = strings.Repeat("a", 299) + "日本語"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	var title string
	_ = fl.pool.QueryRow(context.Background(), `select title from previews where number = 12`).Scan(&title)
	if title != strings.Repeat("a", 299)+"日" {
		t.Fatalf("title %q", title)
	}
}

// Review of step 3, 3: a read that fails is tried again; what the delivery
// said is never lost.
func TestFollow_AFailedReadIsTriedAgain(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.gh.err = errors.New("GitHub is down")
	p := fl.gh.prs[12]
	p.State = "closed"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	var due bool
	_ = fl.pool.QueryRow(ctx, `select sync_due from previews where number = 12`).Scan(&due)
	if !due {
		t.Fatal("the failed read was dropped")
	}
	fl.gh.err = nil
	if _, err := fl.pool.Exec(ctx, `update previews set retry_at = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	fl.eng.SyncDue(ctx)
	if s, _ := fl.preview(t, 12); s != previews.StateClosed {
		t.Fatalf("after GitHub came back: %q", s)
	}
}

// Review of step 3, 4: one app's queue never holds a server's places from
// another app.
func TestFollow_OneAppsQueueDoesNotBlockAnother(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	owner, admin := as(tenancy.RoleOwner), as(tenancy.RoleAdmin)
	fl.must(t, admin, "previews.set", map[string]any{"projectId": fl.project, "maxOpen": 1})
	// Shop: #1 runs, #2 and #3 wait for Shop's one place.
	for n := 1; n <= 3; n++ {
		fl.gh.prs[n] = open(n, "eeeeeee"+string(rune('0'+n)))
		fl.deliver(t, n)
	}
	// Blog, on the same server, previews the same repository.
	blog := fl.must(t, owner, "project.create", map[string]any{"name": "Blog"})["id"].(uuid.UUID)
	env := fl.must(t, owner, "environment.create", map[string]any{"projectId": blog, "name": "main", "serverId": fl.srv})["id"].(uuid.UUID)
	stg := fl.must(t, owner, "environment.create", map[string]any{"projectId": blog, "name": "staging", "serverId": fl.srv})["id"].(uuid.UUID)
	_ = env
	web := fl.must(t, owner, "service.create", map[string]any{"environmentId": stg, "name": "web", "image": "app"})["id"].(uuid.UUID)
	if _, err := fl.pool.Exec(ctx, `update services set source = '{"active":"git","git":{"installationId":42,"repoId":7,"fullName":"acme/shop","branch":"main"}}' where id = $1`, web); err != nil {
		t.Fatal(err)
	}
	fl.must(t, admin, "previews.set", map[string]any{"projectId": blog, "on": true})
	fl.gh.prs[9] = open(9, "fffffff9")
	fl.deliver(t, 9)
	var s string
	_ = fl.pool.QueryRow(ctx, `select state from previews where project_id = $1 and number = 9`, blog).Scan(&s)
	if s != previews.StateReady {
		t.Fatalf("Blog's #9 = %q: Shop's waiting queue held the server", s)
	}
}

// Review of step 3, 8: a preview already being made at this commit is not
// reset by a delivery that changes nothing (a title edit).
func TestFollow_StartedIsKept(t *testing.T) {
	fl := following(t)
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if _, err := fl.pool.Exec(context.Background(), `update previews set state = 'making' where number = 12`); err != nil {
		t.Fatal(err)
	}
	p := fl.gh.prs[12]
	p.Title = "A better title"
	fl.gh.prs[12] = p
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != "making" {
		t.Fatalf("state %q", s)
	}
}

// Review of step 3, 9: a part from a second repository added after
// previews were switched on stops new previews.
func TestFollow_SecondRepositoryAddedLater(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	api := fl.must(t, as(tenancy.RoleOwner), "service.create", map[string]any{"environmentId": fl.stg, "name": "api", "image": "app"})["id"].(uuid.UUID)
	if _, err := fl.pool.Exec(ctx, `update services set source = '{"active":"git","git":{"installationId":42,"repoId":8,"fullName":"acme/api","branch":"main"}}' where id = $1`, api); err != nil {
		t.Fatal(err)
	}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, why := fl.preview(t, 12); s != previews.StateOff || !strings.Contains(why, "more than one repository") {
		t.Fatalf("state %q %q", s, why)
	}
}

// Re-review of step 3, 1: a preview with a copy counts against the limits
// in any state, waiting for a new approval too.
func TestFollow_ACopyAlwaysCounts(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.must(t, as(tenancy.RoleAdmin), "previews.set", map[string]any{"projectId": fl.project, "maxOpen": 1})
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.deliver(t, 61)
	copyEnv := fl.must(t, as(tenancy.RoleOwner), "environment.create", map[string]any{"projectId": fl.project, "name": "pr-61", "serverId": fl.srv})["id"].(uuid.UUID)
	if _, err := fl.pool.Exec(ctx, `update previews set environment_id = $1 where number = 61`, copyEnv); err != nil {
		t.Fatal(err)
	}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateWaiting {
		t.Fatalf("#12 = %q: #61's copy, waiting for approval, holds the one place", s)
	}
}

// Re-review of step 3, 3: previews held back for want of an app domain
// are read again once the workspace has one.
func TestFollow_AppDomainBack(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	if _, err := fl.pool.Exec(ctx, `update workspaces set app_domain = null where id = $1`, fl.ws); err != nil {
		t.Fatal(err)
	}
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	if s, _ := fl.preview(t, 12); s != previews.StateOff {
		t.Fatalf("state %q", s)
	}
	fl.appDomain(t)
	if err := fl.eng.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	fl.eng.SyncDue(ctx)
	if s, _ := fl.preview(t, 12); s != previews.StateReady {
		t.Fatalf("after the app domain came back: %q", s)
	}
}
