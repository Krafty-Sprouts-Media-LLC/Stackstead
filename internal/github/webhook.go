// GitHub's webhook deliveries. One address takes them all. The app is
// found by the app id GitHub sends, and the signature is checked on the
// raw body, in constant time, before anything is parsed. Each delivery is
// recorded by its id: one that was handled is never handled twice, and one
// that failed on our side is taken again when GitHub redelivers it.
// Repositories, branches and events nobody here uses are answered 200 and
// recorded, never refused.
package github

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// MaxWebhookBody is the largest delivery read: GitHub's own limit, 25 MiB.
const MaxWebhookBody = 25 << 20

// SkippedOutcome is recorded when a commit message asks not to deploy.
const SkippedOutcome = "skipped: the commit asks not to deploy"

// Push is a push GitHub told us about.
type Push struct {
	InstallationID int64
	RepoID         int64
	FullName       string
	Ref            string // refs/heads/main
	Before         string
	After          string
	HeadMessage    string
	Pusher         string
	Deleted        bool
	Forced         bool
}

// Handler is the pipeline's side of the webhook.
type Handler interface {
	// OnPush decides what a push deploys. delivery is GitHub's id for it,
	// the same on a redelivery, so the same push is never queued twice.
	OnPush(ctx context.Context, delivery string, p Push) (deploymentIDs []uuid.UUID, outcome string, err error)
	// OnCheck says a check suite or run changed for a commit.
	OnCheck(ctx context.Context, repoID int64, sha string)
	// OnRerequest says someone pressed "Re-run" on one of our own checks.
	OnRerequest(ctx context.Context, checkRunID int64)
}

// Webhook serves POST /hooks/github.
type Webhook struct {
	Pool   *pgxpool.Pool
	Box    *secrets.Box
	Client *Client // nil: one for the app's own GitHub address
	// Handler is nil until deploys from Git are wired in; pushes are then
	// recorded and left alone.
	Handler Handler
	// AccessLost and AccessRestored tell the services side that GitHub
	// access went or came back, for one repository or (repoID 0) for all of
	// an installation's. They run in the delivery's transaction, so the
	// tables and the services change together or not at all.
	AccessLost     func(ctx context.Context, q db.Querier, installationID, repoID int64) error
	AccessRestored func(ctx context.Context, q db.Querier, installationID, repoID int64) error
	// Skipped is told about a push whose commit asks not to deploy, so the
	// services that would have deployed can say so in their trigger log.
	Skipped func(ctx context.Context, q db.Querier, p Push) error
	// PullRequest is told that pull request number of a connected
	// repository changed (#1306): previews read it from GitHub and act on
	// what it is now, never on the delivery. nil: recorded and left alone.
	PullRequest func(ctx context.Context, q db.Querier, installationID, repoID int64, number int) (string, error)
	Logf        func(string, ...any)
}

// SkipsDeploy reports whether a commit message asks not to deploy:
// [skip ci], [ci skip], [skip deploy] or [deploy skip], in any case.
func SkipsDeploy(message string) bool {
	m := strings.ToLower(message)
	for _, marker := range []string{"[skip ci]", "[ci skip]", "[skip deploy]", "[deploy skip]"} {
		if strings.Contains(m, marker) {
			return true
		}
	}
	return false
}

// errUnreadable is a signed body that is not what GitHub sends.
var errUnreadable = errors.New("unreadable delivery")

func (h *Webhook) logf(format string, args ...any) {
	if h.Logf != nil {
		h.Logf(format, args...)
	}
}

func answer(w http.ResponseWriter, status int, body map[string]any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

// secretFor reads only the signing secret of the app GitHub names. The
// address takes requests from anyone, so nothing heavier is done for them.
func (h *Webhook) secretFor(ctx context.Context, appID int64) ([]byte, bool) {
	var id uuid.UUID
	var sealed []byte
	if err := h.Pool.QueryRow(ctx, `select id, webhook_secret from github_apps where app_id = $1`, appID).Scan(&id, &sealed); err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			h.logf("github webhook: could not read the app: %v", err)
		}
		return nil, false
	}
	secret, err := h.Box.Open(sealed, aad(id))
	if err != nil {
		h.logf("github webhook: could not open the signing secret: %v", err)
		return nil, false
	}
	return secret, true
}

// signed reports whether signature is GitHub's HMAC-SHA256 of body.
func signed(secret, body []byte, signature string) bool {
	given, ok := strings.CutPrefix(signature, "sha256=")
	if !ok {
		return false
	}
	want, err := hex.DecodeString(given)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(body)
	return hmac.Equal(mac.Sum(nil), want)
}

// ServeHTTP takes one delivery.
func (h *Webhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	refused := func() {
		answer(w, http.StatusUnauthorized, map[string]any{"error": "This delivery is not signed by the GitHub app connected to this server."})
	}
	appID, err := strconv.ParseInt(r.Header.Get("X-GitHub-Hook-Installation-Target-Id"), 10, 64)
	if err != nil {
		refused()
		return
	}
	secret, ok := h.secretFor(ctx, appID)
	if !ok {
		refused()
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, MaxWebhookBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			answer(w, http.StatusRequestEntityTooLarge, map[string]any{"error": "This delivery is larger than 25 MB."})
			return
		}
		answer(w, http.StatusBadRequest, map[string]any{"error": "The delivery could not be read."})
		return
	}
	if !signed(secret, body, r.Header.Get("X-Hub-Signature-256")) {
		refused()
		return
	}
	event, delivery := r.Header.Get("X-GitHub-Event"), r.Header.Get("X-GitHub-Delivery")
	if event == "" || delivery == "" || len(delivery) > 200 || len(event) > 100 {
		answer(w, http.StatusBadRequest, map[string]any{"error": "The delivery has no event name or id."})
		return
	}

	outcome, err := h.take(ctx, appID, event, delivery, body)
	switch {
	case errors.Is(err, errUnreadable):
		answer(w, http.StatusBadRequest, map[string]any{"error": "The delivery is not something GitHub sends."})
	case err != nil:
		h.logf("github webhook: delivery %s (%s) failed: %v", delivery, event, err)
		answer(w, http.StatusInternalServerError, map[string]any{"error": "Stackstead could not handle this delivery. Redeliver it from the app's settings on GitHub."})
	default:
		answer(w, http.StatusOK, map[string]any{"ok": true, "outcome": outcome})
	}
}

// take claims the delivery and handles it once. The row is written first on
// its own, then locked while the work is done: a failure undoes the work
// and leaves the row with neither an outcome nor deployments, which is how
// a redelivery knows to take it again.
func (h *Webhook) take(ctx context.Context, appID int64, event, delivery string, body []byte) (string, error) {
	if _, err := h.Pool.Exec(ctx, `insert into github_deliveries (delivery_id, event) values ($1, $2) on conflict (delivery_id) do nothing`, delivery, event); err != nil {
		return "", err
	}
	tx, err := h.Pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var done *string
	var ids []uuid.UUID
	if err := tx.QueryRow(ctx, `select outcome, deployment_ids from github_deliveries where delivery_id = $1 for update`, delivery).Scan(&done, &ids); err != nil {
		return "", err
	}
	if done != nil || len(ids) > 0 {
		return "already handled", tx.Commit(ctx)
	}
	ids, outcome, err := h.handle(ctx, tx, appID, event, delivery, body)
	if err != nil {
		return "", err
	}
	if outcome == "" {
		outcome = "handled"
	}
	if len(ids) == 0 {
		ids = nil
	}
	if _, err := tx.Exec(ctx, `update github_deliveries set outcome = $2, deployment_ids = $3 where delivery_id = $1`, delivery, outcome, ids); err != nil {
		return "", err
	}
	return outcome, tx.Commit(ctx)
}

// payload is the part of GitHub's events this server reads.
type payload struct {
	Action string `json:"action"`
	Number int    `json:"number"`
	Ref    string `json:"ref"`
	Before string `json:"before"`
	After  string `json:"after"`

	Deleted    bool `json:"deleted"`
	Forced     bool `json:"forced"`
	Repository struct {
		ID            int64  `json:"id"`
		FullName      string `json:"full_name"`
		Private       bool   `json:"private"`
		DefaultBranch string `json:"default_branch"`
	} `json:"repository"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	HeadCommit struct {
		ID      string `json:"id"`
		Message string `json:"message"`
	} `json:"head_commit"`
	Pusher struct {
		Name string `json:"name"`
	} `json:"pusher"`
	CheckSuite struct {
		HeadSHA string `json:"head_sha"`
	} `json:"check_suite"`
	CheckRun struct {
		ID      int64  `json:"id"`
		HeadSHA string `json:"head_sha"`
		App     struct {
			ID int64 `json:"id"`
		} `json:"app"`
	} `json:"check_run"`
	RepositoriesAdded   []struct{ ID int64 } `json:"repositories_added"`
	RepositoriesRemoved []struct{ ID int64 } `json:"repositories_removed"`
}

func (h *Webhook) handle(ctx context.Context, tx pgx.Tx, appID int64, event, delivery string, body []byte) ([]uuid.UUID, string, error) {
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, "", errUnreadable
	}
	switch event {
	case "ping":
		return nil, "ping answered", nil
	case "push":
		return h.push(ctx, tx, delivery, p)
	case "pull_request":
		outcome, err := h.pullRequest(ctx, tx, p)
		return nil, outcome, err
	case "check_suite":
		return nil, h.check(ctx, p.Action, p.Repository.ID, p.CheckSuite.HeadSHA), nil
	case "check_run":
		if p.Action == "rerequested" {
			if p.CheckRun.App.ID != appID || h.Handler == nil {
				return nil, "ignored: a re-run of a check that is not this server's", nil
			}
			h.Handler.OnRerequest(ctx, p.CheckRun.ID)
			return nil, "asked to deploy that commit again", nil
		}
		return nil, h.check(ctx, p.Action, p.Repository.ID, p.CheckRun.HeadSHA), nil
	case "repository":
		outcome, err := h.repository(ctx, tx, p)
		return nil, outcome, err
	case "installation":
		outcome, err := h.installation(ctx, tx, p)
		return nil, outcome, err
	case "installation_repositories":
		outcome, err := h.repositories(ctx, tx, p)
		return nil, outcome, err
	}
	return nil, "ignored: this server does not act on " + clip(event) + " events", nil
}

// repository keeps what is shown of a repository current when GitHub says it
// changed: made public or private, renamed, or given another default branch
// (#1610). Only the three display fields change, on a repository already
// connected; who may read it is unchanged.
func (h *Webhook) repository(ctx context.Context, tx pgx.Tx, p payload) (string, error) {
	switch p.Action {
	case "publicized", "privatized", "renamed", "edited":
	default:
		return "ignored: nothing shown of the repository changed with " + clip(p.Action), nil
	}
	r := p.Repository
	if r.ID == 0 || r.FullName == "" {
		return "", errUnreadable
	}
	// A repository's visibility is what its action says; the flag is read
	// from the payload otherwise.
	private := r.Private
	switch p.Action {
	case "publicized":
		private = false
	case "privatized":
		private = true
	}
	tag, err := tx.Exec(ctx, `update github_repositories set full_name = $3, private = $4, default_branch = coalesce(nullif($5, ''), default_branch)
		where installation_id = $1 and repo_id = $2 and removed_at is null`, p.Installation.ID, r.ID, r.FullName, private, r.DefaultBranch)
	if err != nil {
		return "", err
	}
	if tag.RowsAffected() == 0 {
		return "ignored: this repository is not connected to a workspace here", nil
	}
	return "updated " + clip(r.FullName) + " (" + p.Action + ")", nil
}

// clip keeps a name GitHub sent short enough to record.
func clip(s string) string {
	if len(s) > 60 {
		return s[:60]
	}
	return s
}

func (h *Webhook) check(ctx context.Context, action string, repoID int64, sha string) string {
	// "requested" asks apps to start their own checks; nothing changed yet.
	if h.Handler == nil || repoID == 0 || sha == "" || action == "requested" || action == "rerequested" {
		return "ignored: nothing is waiting on this"
	}
	h.Handler.OnCheck(ctx, repoID, sha)
	return "checks changed for " + clip(sha)
}

// connected reports whether the repository is connected through a live
// installation.
func connected(ctx context.Context, tx pgx.Tx, installationID, repoID int64) (bool, error) {
	var known bool
	err := tx.QueryRow(ctx, `select exists (select 1 from github_repositories r
		join github_installations i on i.installation_id = r.installation_id
		where r.installation_id = $1 and r.repo_id = $2 and r.removed_at is null and i.removed_at is null and i.suspended_at is null)`,
		installationID, repoID).Scan(&known)
	return known, err
}

func (h *Webhook) pullRequest(ctx context.Context, tx pgx.Tx, p payload) (string, error) {
	known, err := connected(ctx, tx, p.Installation.ID, p.Repository.ID)
	if err != nil {
		return "", err
	}
	if !known {
		return "ignored: this repository is not connected to a workspace here", nil
	}
	if p.Number <= 0 {
		return "", errUnreadable
	}
	if h.PullRequest == nil {
		return "ignored: previews are not set up on this server", nil
	}
	return h.PullRequest(ctx, tx, p.Installation.ID, p.Repository.ID, p.Number)
}

func (h *Webhook) push(ctx context.Context, tx pgx.Tx, delivery string, p payload) ([]uuid.UUID, string, error) {
	push := Push{InstallationID: p.Installation.ID, RepoID: p.Repository.ID, FullName: p.Repository.FullName, Ref: p.Ref,
		Before: p.Before, After: p.After, HeadMessage: p.HeadCommit.Message, Pusher: p.Pusher.Name, Deleted: p.Deleted, Forced: p.Forced}
	if strings.HasPrefix(p.Ref, "refs/tags/") && p.HeadCommit.ID != "" {
		push.After = p.HeadCommit.ID // of an annotated tag, After is the tag's own id
	}
	known, err := connected(ctx, tx, push.InstallationID, push.RepoID)
	if err != nil {
		return nil, "", err
	}
	if !known {
		return nil, "ignored: this repository is not connected to a workspace here", nil
	}
	if SkipsDeploy(push.HeadMessage) {
		if h.Skipped != nil {
			if err := h.Skipped(ctx, tx, push); err != nil {
				return nil, "", err
			}
		}
		return nil, SkippedOutcome, nil
	}
	if h.Handler == nil {
		return nil, "ignored: deploying from Git is not set up on this server", nil
	}
	return h.Handler.OnPush(ctx, delivery, push)
}

func (h *Webhook) lost(ctx context.Context, tx pgx.Tx, installationID, repoID int64) error {
	if h.AccessLost == nil {
		return nil
	}
	return h.AccessLost(ctx, tx, installationID, repoID)
}

func (h *Webhook) restored(ctx context.Context, tx pgx.Tx, installationID, repoID int64) error {
	if h.AccessRestored == nil {
		return nil
	}
	return h.AccessRestored(ctx, tx, installationID, repoID)
}

const notLinked = "ignored: this installation is not connected to a workspace here"

// installation keeps an installation in step when the app is uninstalled,
// suspended or let back in.
func (h *Webhook) installation(ctx context.Context, tx pgx.Tx, p payload) (string, error) {
	id := p.Installation.ID
	changed := func(sql string) (bool, error) {
		tag, err := tx.Exec(ctx, sql, id)
		return tag.RowsAffected() > 0, err
	}
	switch p.Action {
	case "deleted":
		ok, err := changed(`update github_installations set removed_at = now() where installation_id = $1 and removed_at is null`)
		if err != nil || !ok {
			return notLinked, err
		}
		if _, err := tx.Exec(ctx, `update github_repositories set removed_at = now() where installation_id = $1 and removed_at is null`, id); err != nil {
			return "", err
		}
		return "the app was uninstalled: its services no longer have GitHub access", h.lost(ctx, tx, id, 0)
	case "suspend":
		ok, err := changed(`update github_installations set suspended_at = now() where installation_id = $1 and removed_at is null`)
		if err != nil || !ok {
			return notLinked, err
		}
		return "the app was suspended: its services no longer have GitHub access", h.lost(ctx, tx, id, 0)
	case "unsuspend":
		ok, err := changed(`update github_installations set suspended_at = null where installation_id = $1 and removed_at is null`)
		if err != nil || !ok {
			return notLinked, err
		}
		return "the app is no longer suspended", h.restored(ctx, tx, id, 0)
	case "new_permissions_accepted":
		return "the app's new permissions were accepted", nil
	}
	return "ignored: nothing to do for installation " + clip(p.Action), nil
}

// repositories keeps an installation's repositories in step when some are
// added to it or taken out.
func (h *Webhook) repositories(ctx context.Context, tx pgx.Tx, p payload) (string, error) {
	id := p.Installation.ID
	var linked bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from github_installations where installation_id = $1 and removed_at is null)`, id).Scan(&linked); err != nil {
		return "", err
	}
	if !linked {
		return notLinked, nil
	}
	for _, r := range p.RepositoriesRemoved {
		tag, err := tx.Exec(ctx, `update github_repositories set removed_at = now() where installation_id = $1 and repo_id = $2 and removed_at is null`, id, r.ID)
		if err != nil {
			return "", err
		}
		if tag.RowsAffected() == 0 {
			continue
		}
		if err := h.lost(ctx, tx, id, r.ID); err != nil {
			return "", err
		}
	}
	if len(p.RepositoriesAdded) > 0 {
		// GitHub's event does not carry a repository's default branch, so
		// the list is read again from GitHub.
		app, err := LoadApp(ctx, tx, h.Box, h.Client)
		if err != nil {
			return "", err
		}
		_, repos, err := app.Installed(ctx, id)
		if err != nil {
			return "", err
		}
		if err := SetRepos(ctx, tx, id, repos); err != nil {
			return "", err
		}
		now := map[int64]bool{}
		for _, r := range repos {
			now[r.ID] = true
		}
		for _, r := range p.RepositoriesAdded {
			if !now[r.ID] {
				continue
			}
			if err := h.restored(ctx, tx, id, r.ID); err != nil {
				return "", err
			}
		}
	}
	return "repositories updated: " + strconv.Itoa(len(p.RepositoriesAdded)) + " added, " + strconv.Itoa(len(p.RepositoriesRemoved)) + " removed", nil
}
