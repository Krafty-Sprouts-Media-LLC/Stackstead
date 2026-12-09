// Tests for GitHub's webhook deliveries: the signature is checked on the
// raw body before anything is parsed, a redelivery never deploys twice
// while one that failed on our side is taken again, unknown repositories
// and events are answered 200, a commit can ask not to deploy, and
// uninstalling, suspending or removing a repository is kept in step.
package github_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// fakeHandler is the pipeline's side of the webhook.
type fakeHandler struct {
	pushes     []github.Push
	deliveries []string
	fail       error
	ids        []uuid.UUID
	checks     []string
	reruns     []int64
}

func (f *fakeHandler) OnPush(_ context.Context, delivery string, p github.Push) ([]uuid.UUID, string, error) {
	f.pushes, f.deliveries = append(f.pushes, p), append(f.deliveries, delivery)
	if f.fail != nil {
		return nil, "", f.fail
	}
	return f.ids, "deployed", nil
}

func (f *fakeHandler) OnCheck(_ context.Context, repoID int64, sha string) {
	f.checks = append(f.checks, fmt.Sprintf("%d@%s", repoID, sha))
}

func (f *fakeHandler) OnRerequest(_ context.Context, checkRunID int64) {
	f.reruns = append(f.reruns, checkRunID)
}

type hookEnv struct {
	t        *testing.T
	pool     *pgxpool.Pool
	gh       *fakeGitHub
	hook     *github.Webhook
	h        *fakeHandler
	lost     []string
	lostErr  error
	restored []string
	skipped  []github.Push
}

// newHookEnv connects the app (id 9001) and links installation 42 with
// repository 7 (harbourpine/booking) to a workspace.
func newHookEnv(t *testing.T) *hookEnv {
	t.Helper()
	ctx := context.Background()
	e := &hookEnv{t: t, pool: dbtest.New(t), gh: newFakeGitHub(t, ""), h: &fakeHandler{ids: []uuid.UUID{uuid.Must(uuid.NewV7())}}}
	box := newBox(t)
	c := &github.Client{API: e.gh.srv.URL, Web: e.gh.srv.URL, HTTP: e.gh.srv.Client()}
	conv, _ := c.ConvertManifest(ctx, "code")
	ws, err := tenancy.NewStore(e.pool).CreateWorkspace(ctx, e.pool, "Harbourpine")
	if err != nil {
		t.Fatal(err)
	}
	tx, _ := e.pool.Begin(ctx)
	if _, err := github.SaveApp(ctx, tx, box, conv, "https://github.com"); err != nil {
		t.Fatal(err)
	}
	inst := github.Installation{ID: 42}
	inst.Account.Login, inst.Account.Type = "harbourpine", "Organization"
	if err := github.LinkInstallation(ctx, tx, ws.ID, inst, []github.Repo{{ID: 7, FullName: "harbourpine/booking", DefaultBranch: "main", Private: true}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	e.hook = &github.Webhook{Pool: e.pool, Box: box, Client: c, Handler: e.h,
		AccessLost: func(_ context.Context, _ db.Querier, inst, repo int64) error {
			if e.lostErr != nil {
				return e.lostErr
			}
			e.lost = append(e.lost, fmt.Sprintf("%d/%d", inst, repo))
			return nil
		},
		AccessRestored: func(_ context.Context, _ db.Querier, inst, repo int64) error {
			e.restored = append(e.restored, fmt.Sprintf("%d/%d", inst, repo))
			return nil
		},
		Skipped: func(_ context.Context, _ db.Querier, p github.Push) error {
			e.skipped = append(e.skipped, p)
			return nil
		},
	}
	return e
}

func sign(secret string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

// deliver sends one signed delivery, as GitHub would.
func (e *hookEnv) deliver(event, delivery string, body any) *httptest.ResponseRecorder {
	e.t.Helper()
	raw, ok := body.([]byte)
	if !ok {
		raw, _ = json.Marshal(body)
	}
	return e.send(event, delivery, raw, sign("webhook-secret-value", raw), "9001")
}

func (e *hookEnv) send(event, delivery string, raw []byte, signature, appID string) *httptest.ResponseRecorder {
	e.t.Helper()
	r := httptest.NewRequest("POST", "/hooks/github", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("X-GitHub-Event", event)
	r.Header.Set("X-GitHub-Delivery", delivery)
	if appID != "" {
		r.Header.Set("X-GitHub-Hook-Installation-Target-Id", appID)
	}
	if signature != "" {
		r.Header.Set("X-Hub-Signature-256", signature)
	}
	w := httptest.NewRecorder()
	e.hook.ServeHTTP(w, r)
	return w
}

// row is what was recorded for a delivery.
func (e *hookEnv) row(delivery string) (outcome string, deployments int, found bool) {
	e.t.Helper()
	var o *string
	var ids []uuid.UUID
	err := e.pool.QueryRow(context.Background(), `select outcome, deployment_ids from github_deliveries where delivery_id = $1`, delivery).Scan(&o, &ids)
	if err != nil {
		return "", 0, false
	}
	if o != nil {
		outcome = *o
	}
	return outcome, len(ids), true
}

func push(repoID int64, message string) map[string]any {
	return map[string]any{
		"ref": "refs/heads/main", "before": "1111111111111111111111111111111111111111", "after": "2222222222222222222222222222222222222222",
		"deleted": false, "forced": true,
		"repository":   map[string]any{"id": repoID, "full_name": "harbourpine/booking"},
		"installation": map[string]any{"id": 42},
		"head_commit":  map[string]any{"message": message},
		"pusher":       map[string]any{"name": "amara"},
	}
}

func TestWebhook_BadSignatureRefusedBeforeParsing(t *testing.T) {
	e := newHookEnv(t)
	notJSON := []byte("this is {not json")
	good := sign("webhook-secret-value", notJSON)
	for name, w := range map[string]*httptest.ResponseRecorder{
		"a wrong signature":          e.send("push", "d-bad-1", notJSON, "sha256="+strings.Repeat("ab", 32), "9001"),
		"no signature":               e.send("push", "d-bad-2", notJSON, "", "9001"),
		"the old sha1 form":          e.send("push", "d-bad-3", notJSON, "sha1="+strings.Repeat("ab", 20), "9001"),
		"an app this server has not": e.send("push", "d-bad-4", notJSON, good, "1234"),
		"no app id":                  e.send("push", "d-bad-5", notJSON, good, ""),
		"another secret":             e.send("push", "d-bad-6", notJSON, sign("some-other-secret", notJSON), "9001"),
		"a signature of other bytes": e.send("push", "d-bad-7", notJSON, sign("webhook-secret-value", []byte("{}")), "9001"),
	} {
		if w.Code != http.StatusUnauthorized {
			t.Fatalf("%s: answered %d %s, want 401", name, w.Code, w.Body)
		}
	}
	var n int
	_ = e.pool.QueryRow(context.Background(), `select count(*) from github_deliveries`).Scan(&n)
	if n != 0 || len(e.h.pushes) != 0 {
		t.Fatalf("an unsigned delivery left %d rows and %d pushes", n, len(e.h.pushes))
	}
	// Signed properly, the same body is read, and only then found unreadable.
	if w := e.deliver("push", "d-bad-8", notJSON); w.Code != http.StatusBadRequest {
		t.Fatalf("a signed body that is not JSON answered %d, want 400", w.Code)
	}
}

func TestWebhook_BodyOverTheCapRefused(t *testing.T) {
	e := newHookEnv(t)
	big := bytes.Repeat([]byte("a"), github.MaxWebhookBody+1)
	if w := e.deliver("push", "d-big", big); w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("a body over 25 MiB answered %d, want 413", w.Code)
	}
}

func TestWebhook_PushReachesThePipeline(t *testing.T) {
	e := newHookEnv(t)
	if w := e.deliver("push", "d-1", push(7, "Add the booking form")); w.Code != 200 {
		t.Fatalf("push = %d %s", w.Code, w.Body)
	}
	want := github.Push{InstallationID: 42, RepoID: 7, FullName: "harbourpine/booking", Ref: "refs/heads/main",
		Before: "1111111111111111111111111111111111111111", After: "2222222222222222222222222222222222222222",
		HeadMessage: "Add the booking form", Pusher: "amara", Forced: true}
	if len(e.h.pushes) != 1 || e.h.pushes[0] != want || e.h.deliveries[0] != "d-1" {
		t.Fatalf("the pipeline got %+v (%v)", e.h.pushes, e.h.deliveries)
	}
}

func TestWebhook_RedeliveryNeverDeploysTwice(t *testing.T) {
	e := newHookEnv(t)
	for i := range 3 {
		if w := e.deliver("push", "d-1", push(7, "Add the booking form")); w.Code != 200 {
			t.Fatalf("delivery %d = %d %s", i+1, w.Code, w.Body)
		}
	}
	if len(e.h.pushes) != 1 {
		t.Fatalf("the same delivery reached the pipeline %d times", len(e.h.pushes))
	}
	if outcome, n, _ := e.row("d-1"); outcome != "deployed" || n != 1 {
		t.Fatalf("recorded %q with %d deployments", outcome, n)
	}
	// A different delivery of the same commit is its own event.
	e.deliver("push", "d-2", push(7, "Add the booking form"))
	if len(e.h.pushes) != 2 {
		t.Fatalf("a new delivery was not taken (%d)", len(e.h.pushes))
	}
}

func TestWebhook_RedeliveryAfterOurFailureIsTakenAgain(t *testing.T) {
	e := newHookEnv(t)
	e.h.fail = errors.New("the database went away")
	w := e.deliver("push", "d-1", push(7, "Add the booking form"))
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("our failure answered %d, want 500 so GitHub shows it failed", w.Code)
	}
	if strings.Contains(w.Body.String(), "database went away") {
		t.Fatalf("the answer leaks our error: %s", w.Body)
	}
	if outcome, n, found := e.row("d-1"); !found || outcome != "" || n != 0 {
		t.Fatalf("after our failure the row is %q/%d (found %v), want one with neither", outcome, n, found)
	}
	e.h.fail = nil
	if w := e.deliver("push", "d-1", push(7, "Add the booking form")); w.Code != 200 {
		t.Fatalf("redelivery = %d %s", w.Code, w.Body)
	}
	if len(e.h.pushes) != 2 {
		t.Fatalf("the redelivery was not taken again (%d calls)", len(e.h.pushes))
	}
	e.deliver("push", "d-1", push(7, "Add the booking form"))
	if outcome, n, _ := e.row("d-1"); len(e.h.pushes) != 2 || outcome != "deployed" || n != 1 {
		t.Fatalf("once it worked, a further redelivery deployed again (%d calls, %q, %d)", len(e.h.pushes), outcome, n)
	}
}

func TestWebhook_UnknownRepoAndEventAnswer200(t *testing.T) {
	e := newHookEnv(t)
	if w := e.deliver("push", "d-1", push(999, "A repository nobody connected")); w.Code != 200 {
		t.Fatalf("unknown repository = %d %s", w.Code, w.Body)
	}
	if outcome, _, _ := e.row("d-1"); !strings.HasPrefix(outcome, "ignored: ") || !strings.Contains(outcome, "repository") {
		t.Fatalf("unknown repository recorded %q", outcome)
	}
	if w := e.deliver("star", "d-2", map[string]any{"action": "created"}); w.Code != 200 {
		t.Fatalf("unknown event = %d %s", w.Code, w.Body)
	}
	if outcome, _, _ := e.row("d-2"); !strings.HasPrefix(outcome, "ignored: ") || !strings.Contains(outcome, "star") {
		t.Fatalf("unknown event recorded %q", outcome)
	}
	if w := e.deliver("ping", "d-3", map[string]any{"zen": "Keep it logically awesome."}); w.Code != 200 {
		t.Fatalf("ping = %d %s", w.Code, w.Body)
	}
	if len(e.h.pushes) != 0 {
		t.Fatalf("the pipeline was reached %d times", len(e.h.pushes))
	}
}

func TestWebhook_SkipDeployInMessage(t *testing.T) {
	e := newHookEnv(t)
	for i, msg := range []string{"Fix a typo [skip deploy]", "docs: wording\n\n[skip ci]", "chore: bump [SKIP CI]", "wip [ci skip]"} {
		d := fmt.Sprintf("d-%d", i)
		if w := e.deliver("push", d, push(7, msg)); w.Code != 200 {
			t.Fatalf("%q = %d %s", msg, w.Code, w.Body)
		}
		if outcome, n, _ := e.row(d); outcome != "skipped: the commit asks not to deploy" || n != 0 {
			t.Fatalf("%q recorded %q with %d deployments", msg, outcome, n)
		}
	}
	if len(e.h.pushes) != 0 {
		t.Fatalf("a commit that asked not to deploy reached the pipeline %d times", len(e.h.pushes))
	}
	if len(e.skipped) != 4 || e.skipped[0].RepoID != 7 || e.skipped[0].Ref != "refs/heads/main" {
		t.Fatalf("the skips were not handed on for the trigger log: %+v", e.skipped)
	}
	e.deliver("push", "d-plain", push(7, "Skip the queue when the cart is empty"))
	if len(e.h.pushes) != 1 {
		t.Fatal("an ordinary commit that mentions skip was not deployed")
	}
}

func TestWebhook_ChecksWakeThePipeline(t *testing.T) {
	e := newHookEnv(t)
	repo := map[string]any{"id": 7}
	e.deliver("check_suite", "d-1", map[string]any{"action": "completed", "repository": repo, "check_suite": map[string]any{"head_sha": "abc"}})
	e.deliver("check_run", "d-2", map[string]any{"action": "completed", "repository": repo, "check_run": map[string]any{"id": 5, "head_sha": "def", "app": map[string]any{"id": 15368}}})
	if !slices.Equal(e.h.checks, []string{"7@abc", "7@def"}) {
		t.Fatalf("checks = %v", e.h.checks)
	}
	// "Re-run" on another app's check is theirs; on ours it deploys that commit again.
	e.deliver("check_run", "d-3", map[string]any{"action": "rerequested", "repository": repo, "check_run": map[string]any{"id": 6, "head_sha": "def", "app": map[string]any{"id": 15368}}})
	e.deliver("check_run", "d-4", map[string]any{"action": "rerequested", "repository": repo, "check_run": map[string]any{"id": 77, "head_sha": "def", "app": map[string]any{"id": 9001}}})
	if !slices.Equal(e.h.reruns, []int64{77}) {
		t.Fatalf("reruns = %v", e.h.reruns)
	}
	// Asked again by a redelivery, it is not deployed a second time.
	e.deliver("check_run", "d-4", map[string]any{"action": "rerequested", "repository": repo, "check_run": map[string]any{"id": 77, "head_sha": "def", "app": map[string]any{"id": 9001}}})
	if len(e.h.reruns) != 1 {
		t.Fatalf("a redelivered re-run ran %d times", len(e.h.reruns))
	}
}

func (e *hookEnv) state() (instRemoved, instSuspended, repoRemoved bool) {
	e.t.Helper()
	ctx := context.Background()
	if err := e.pool.QueryRow(ctx, `select removed_at is not null, suspended_at is not null from github_installations where installation_id = 42`).Scan(&instRemoved, &instSuspended); err != nil {
		e.t.Fatal(err)
	}
	if err := e.pool.QueryRow(ctx, `select removed_at is not null from github_repositories where installation_id = 42 and repo_id = 7`).Scan(&repoRemoved); err != nil {
		e.t.Fatal(err)
	}
	return
}

// Review Focus 5: GitHub access goes away. The tables are kept in step and
// the services side is told (Task 5 marks the services).
func TestWebhook_UninstallMarksServicesAccessLost(t *testing.T) {
	e := newHookEnv(t)
	inst := map[string]any{"id": 42}

	// One repository is taken out of the installation.
	if w := e.deliver("installation_repositories", "d-1", map[string]any{"action": "removed", "installation": inst,
		"repositories_removed": []any{map[string]any{"id": 7, "full_name": "harbourpine/booking"}}}); w.Code != 200 {
		t.Fatalf("repository removed = %d %s", w.Code, w.Body)
	}
	if _, _, repoGone := e.state(); !repoGone || !slices.Equal(e.lost, []string{"42/7"}) {
		t.Fatalf("after removing the repository: gone %v, told %v", repoGone, e.lost)
	}
	if w := e.deliver("push", "d-2", push(7, "A push after access went")); w.Code != 200 || len(e.h.pushes) != 0 {
		t.Fatalf("a push to a removed repository = %d, reached the pipeline %d times", w.Code, len(e.h.pushes))
	}

	// It is added back: the list is read from GitHub again.
	if w := e.deliver("installation_repositories", "d-3", map[string]any{"action": "added", "installation": inst,
		"repositories_added": []any{map[string]any{"id": 7, "full_name": "harbourpine/booking"}}}); w.Code != 200 {
		t.Fatalf("repository added = %d %s", w.Code, w.Body)
	}
	if _, _, repoGone := e.state(); repoGone || !slices.Equal(e.restored, []string{"42/7"}) {
		t.Fatalf("after adding it back: gone %v, told %v", repoGone, e.restored)
	}

	// The account is suspended, then not.
	e.lost, e.restored = nil, nil
	e.deliver("installation", "d-4", map[string]any{"action": "suspend", "installation": inst})
	if _, suspended, _ := e.state(); !suspended || !slices.Equal(e.lost, []string{"42/0"}) {
		t.Fatalf("after suspending: suspended %v, told %v", suspended, e.lost)
	}
	if w := e.deliver("push", "d-4b", push(7, "A push while suspended")); w.Code != 200 || len(e.h.pushes) != 0 {
		t.Fatalf("a push while suspended = %d, reached the pipeline %d times", w.Code, len(e.h.pushes))
	}
	e.deliver("installation", "d-5", map[string]any{"action": "unsuspend", "installation": inst})
	if _, suspended, _ := e.state(); suspended || !slices.Equal(e.restored, []string{"42/0"}) {
		t.Fatalf("after unsuspending: suspended %v, told %v", suspended, e.restored)
	}

	// The app is uninstalled.
	e.lost = nil
	if w := e.deliver("installation", "d-6", map[string]any{"action": "deleted", "installation": inst}); w.Code != 200 {
		t.Fatalf("uninstall = %d %s", w.Code, w.Body)
	}
	if gone, _, repoGone := e.state(); !gone || !repoGone || !slices.Equal(e.lost, []string{"42/0"}) {
		t.Fatalf("after uninstalling: installation gone %v, repository gone %v, told %v", gone, repoGone, e.lost)
	}
	// An installation Stackstead never linked is answered and left alone.
	if w := e.deliver("installation", "d-7", map[string]any{"action": "deleted", "installation": map[string]any{"id": 4040}}); w.Code != 200 {
		t.Fatalf("an unknown installation = %d %s", w.Code, w.Body)
	}
}

// If the services cannot be marked, nothing is recorded as removed either,
// and GitHub's redelivery finishes the job.
func TestWebhook_UninstallIsAllOrNothing(t *testing.T) {
	e := newHookEnv(t)
	body := map[string]any{"action": "deleted", "installation": map[string]any{"id": 42}}
	e.lostErr = errors.New("could not mark the services")
	if w := e.deliver("installation", "d-1", body); w.Code != http.StatusInternalServerError {
		t.Fatalf("a failure on our side answered %d, want 500", w.Code)
	}
	if gone, _, repoGone := e.state(); gone || repoGone {
		t.Fatalf("half of the uninstall was kept: installation gone %v, repository gone %v", gone, repoGone)
	}
	e.lostErr = nil
	if w := e.deliver("installation", "d-1", body); w.Code != 200 {
		t.Fatalf("redelivery = %d %s", w.Code, w.Body)
	}
	if gone, _, repoGone := e.state(); !gone || !repoGone || !slices.Equal(e.lost, []string{"42/0"}) {
		t.Fatalf("after the redelivery: installation gone %v, repository gone %v, told %v", gone, repoGone, e.lost)
	}
}

// #1306 step 3: a pull_request delivery is only a nudge: the pull request's
// repository id and number go to previews, once per delivery, and nothing
// from the delivery's action or body is trusted beyond that.
func TestWebhook_PullRequestNudgesPreviews(t *testing.T) {
	e := newHookEnv(t)
	type nudge struct {
		inst, repo int64
		n          int
	}
	var got []nudge
	e.hook.PullRequest = func(_ context.Context, _ db.Querier, inst, repo int64, n int) (string, error) {
		got = append(got, nudge{inst, repo, n})
		return "preview checks pull request", nil
	}
	body := map[string]any{"action": "closed", "number": 12,
		"repository": map[string]any{"id": 7, "full_name": "harbourpine/booking"}, "installation": map[string]any{"id": 42},
		"pull_request": map[string]any{"number": 12, "state": "open"}}
	for range 2 {
		if w := e.deliver("pull_request", "d-pr-1", body); w.Code != 200 {
			t.Fatalf("%d %s", w.Code, w.Body)
		}
	}
	if len(got) != 1 || got[0] != (nudge{42, 7, 12}) {
		t.Fatalf("nudges = %+v, want one for 42/7 #12", got)
	}
	// A repository nobody connected is recorded and left alone.
	body["repository"] = map[string]any{"id": 999, "full_name": "someone/else"}
	e.deliver("pull_request", "d-pr-2", body)
	if outcome, _, _ := e.row("d-pr-2"); !strings.Contains(outcome, "not connected") || len(got) != 1 {
		t.Fatalf("outcome %q, nudges %+v", outcome, got)
	}
}

// #1610: a repository made public (or private), renamed, or given another
// default branch is shown as GitHub now has it.
func TestWebhook_RepositoryEventKeepsWhatIsShownCurrent(t *testing.T) {
	e := newHookEnv(t)
	show := func() (name, branch string, private bool) {
		e.t.Helper()
		if err := e.pool.QueryRow(context.Background(), `select full_name, default_branch, private from github_repositories where installation_id = 42 and repo_id = 7`).Scan(&name, &branch, &private); err != nil {
			e.t.Fatal(err)
		}
		return
	}
	event := func(action, name, branch string, private bool, repoID int64) map[string]any {
		return map[string]any{"action": action, "installation": map[string]any{"id": 42},
			"repository": map[string]any{"id": repoID, "full_name": name, "default_branch": branch, "private": private}}
	}
	if name, branch, private := show(); name != "harbourpine/booking" || branch != "main" || !private {
		t.Fatalf("before: %q %q %v", name, branch, private)
	}
	if w := e.deliver("repository", "d-1", event("publicized", "harbourpine/booking", "main", false, 7)); w.Code != 200 {
		t.Fatalf("publicized = %d %s", w.Code, w.Body)
	}
	if _, _, private := show(); private {
		t.Fatal("made public, still shown Private")
	}
	if w := e.deliver("repository", "d-2", event("renamed", "harbourpine/reservations", "main", false, 7)); w.Code != 200 {
		t.Fatalf("renamed = %d %s", w.Code, w.Body)
	}
	if name, _, _ := show(); name != "harbourpine/reservations" {
		t.Fatalf("renamed, shown %q", name)
	}
	if w := e.deliver("repository", "d-3", event("edited", "harbourpine/reservations", "trunk", false, 7)); w.Code != 200 {
		t.Fatalf("edited = %d %s", w.Code, w.Body)
	}
	if _, branch, _ := show(); branch != "trunk" {
		t.Fatalf("default branch shown %q", branch)
	}
	if w := e.deliver("repository", "d-4", event("privatized", "harbourpine/reservations", "", true, 7)); w.Code != 200 {
		t.Fatalf("privatized = %d %s", w.Code, w.Body)
	}
	if _, branch, private := show(); !private || branch != "trunk" {
		t.Fatalf("privatized: private %v, branch %q (kept when the event has none)", private, branch)
	}
	if outcome, _, _ := e.row("d-4"); !strings.HasPrefix(outcome, "updated ") {
		t.Fatalf("recorded %q", outcome)
	}
	// A repository not connected here, and an action that changes nothing shown.
	if w := e.deliver("repository", "d-5", event("renamed", "other/thing", "main", false, 999)); w.Code != 200 {
		t.Fatalf("unknown repository = %d %s", w.Code, w.Body)
	}
	if outcome, _, _ := e.row("d-5"); !strings.HasPrefix(outcome, "ignored: ") {
		t.Fatalf("unknown repository recorded %q", outcome)
	}
	if w := e.deliver("repository", "d-6", event("archived", "x/y", "main", true, 7)); w.Code != 200 {
		t.Fatalf("archived = %d %s", w.Code, w.Body)
	}
	if outcome, _, _ := e.row("d-6"); !strings.HasPrefix(outcome, "ignored: ") {
		t.Fatalf("archived recorded %q", outcome)
	}
	if name, _, _ := show(); name != "harbourpine/reservations" {
		t.Fatalf("an ignored event changed the name to %q", name)
	}
}
