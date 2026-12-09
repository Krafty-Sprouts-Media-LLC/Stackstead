// Handlers for connecting GitHub (design 5.1). GitHub sends the browser
// back twice: after creating the app (with a code) and after installing it
// (with the installation and a code that stands for the person). Both carry
// the single-use state from the step that started them, which only the
// person who started it can use. The state says who started the step here;
// it does not say whose installation the address names, so that is checked
// with GitHub using the code before anything is linked. The browser then
// lands on the dashboard's /github page.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

func (s *server) mountGitHub(h func(string, http.HandlerFunc)) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(fn)) }
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string, path map[string]string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, 200, path) }
	}
	h("POST /api/v1/admin/github/connect", admin(act("github.connect", nil)))
	h("POST /api/v1/admin/github/replace", admin(act("github.replace", nil)))
	h("POST /api/v1/admin/github/hook/point", admin(s.reauthed("github.hook.point", "Send pushes here from Settings, GitHub, signed in: it asks for your password again.")))
	h("POST /api/v1/admin/github/take-over", admin(s.reauthed("github.take_over", "Use an app you already have from Settings, GitHub, signed in: it asks for your password again.")))
	h("POST /api/v1/admin/github/callback-done", admin(act("github.callback.done", nil)))
	h("GET /api/v1/github/manifest", s.requireSession(false, s.githubManifest))
	h("GET /api/v1/github/installed", s.requireSession(false, s.githubInstalled))
	h("GET /api/v1/github/failures/{ref}", s.requireSession(false, s.githubFailure))
	h("GET /api/v1/workspaces/{ws}/github", ws(s.githubStatus))
	h("POST /api/v1/workspaces/{ws}/github/install", sess(act("github.install_link", nil)))
	h("DELETE /api/v1/workspaces/{ws}/github/installations/{id}", sess(act("github.unlink_installation", map[string]string{"id": "id"})))
	h("GET /api/v1/workspaces/{ws}/github/taken-over", ws(s.githubTakenOver))
	h("POST /api/v1/workspaces/{ws}/github/taken-over/link", sess(act("github.link_taken_over", nil)))
}

// githubLanding sends the browser to the dashboard's GitHub page.
func githubLanding(w http.ResponseWriter, r *http.Request, query string) {
	http.Redirect(w, r, "/github?"+query, http.StatusSeeOther)
}

func (s *server) githubFailed(w http.ResponseWriter, r *http.Request, err error) {
	msg := "Something went wrong on the control server. It has been logged."
	var inv *actions.InvalidError
	if errors.As(err, &inv) {
		msg = inv.Message
	} else {
		s.Logf("github setup: %v", err)
	}
	// The address carries only a reference: a link anyone could make must
	// never put words on this page (#185). The reason is kept for the person
	// who was setting GitHub up, for ten minutes.
	ref := s.githubFailures.keep(userFrom(r).ID, msg, s.Now())
	githubLanding(w, r, "step=failed&ref="+url.QueryEscape(ref))
}

// failures keeps why a GitHub setup failed, each for its person, briefly.
type failures struct {
	mu   sync.Mutex
	kept map[string]failure
}

type failure struct {
	user uuid.UUID
	msg  string
	at   time.Time
}

const failureKept = 10 * time.Minute

func (f *failures) keep(user uuid.UUID, msg string, now time.Time) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	ref := hex.EncodeToString(b)
	f.mu.Lock()
	defer f.mu.Unlock()
	for k, v := range f.kept {
		if now.Sub(v.at) > failureKept {
			delete(f.kept, k)
		}
	}
	f.kept[ref] = failure{user: user, msg: msg, at: now}
	return ref
}

func (f *failures) read(user uuid.UUID, ref string, now time.Time) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.kept[ref]
	if !ok || v.user != user || now.Sub(v.at) > failureKept {
		return "", false
	}
	return v.msg, true
}

// githubFailure answers why a GitHub setup failed, to the person it failed for.
func (s *server) githubFailure(w http.ResponseWriter, r *http.Request) {
	msg, ok := s.githubFailures.read(userFrom(r).ID, r.PathValue("ref"), s.Now())
	if !ok {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"message": msg})
}

// githubManifest finishes creating the app: GitHub's redirect carries code and state.
func (s *server) githubManifest(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	purpose, err := github.ConsumeState(r.Context(), s.Pool, r.URL.Query().Get("state"), u.ID)
	if err == nil && purpose != github.PurposeManifest {
		err = github.ErrBadState
	}
	if err != nil {
		s.githubFailed(w, r, err)
		return
	}
	raw, _ := json.Marshal(map[string]any{"code": r.URL.Query().Get("code")})
	actor := actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: u.Email, InstanceAdmin: u.InstanceAdmin}
	if _, err := s.Actions.Execute(r.Context(), "github.save_app", actions.Call{Actor: actor, Input: raw}); err != nil {
		s.githubFailed(w, r, err)
		return
	}
	githubLanding(w, r, "step=created")
}

// githubInstalled links an installation: GitHub's redirect carries
// installation_id, setup_action, a code for the person, and the state,
// whose purpose names the workspace.
func (s *server) githubInstalled(w http.ResponseWriter, r *http.Request) {
	ctx, u, q := r.Context(), userFrom(r), r.URL.Query()
	purpose, err := github.ConsumeState(ctx, s.Pool, q.Get("state"), u.ID)
	wsID, perr := uuid.Parse(strings.TrimPrefix(purpose, "install:"))
	if err == nil && (!strings.HasPrefix(purpose, "install:") || perr != nil) {
		err = github.ErrBadState
	}
	if err != nil {
		s.githubFailed(w, r, err)
		return
	}
	if q.Get("setup_action") == "request" {
		// An organisation member asked its owners to install the app.
		githubLanding(w, r, "step=requested&ws="+wsID.String())
		return
	}
	id, err := strconv.ParseInt(q.Get("installation_id"), 10, 64)
	if err != nil {
		s.githubFailed(w, r, actions.Invalid("GitHub did not say which installation was made. Try again from Settings."))
		return
	}
	m, err := s.Store.Membership(ctx, wsID, u.ID)
	if err != nil {
		s.githubFailed(w, r, actions.Invalid("You are no longer a member of that workspace."))
		return
	}
	raw, _ := json.Marshal(map[string]any{"installationId": id, "code": q.Get("code")})
	actor := actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: u.Email, Role: m.Role}
	if _, err := s.Actions.Execute(ctx, "github.link_installation", actions.Call{Actor: actor, WorkspaceID: wsID, Input: raw}); err != nil {
		s.githubFailed(w, r, err)
		return
	}
	githubLanding(w, r, "step=installed&ws="+wsID.String())
}

// githubStatus says whether GitHub is connected and lists the workspace's installations.
func (s *server) githubStatus(w http.ResponseWriter, r *http.Request) {
	ctx, ws := r.Context(), workspaceFrom(r)
	out := map[string]any{"connected": false, "installations": []any{}}
	var slug, owner, hookErr, callbackSaid string
	var hook *string
	var taken *time.Time
	if err := s.Pool.QueryRow(ctx, `select slug, owner_login, hook_url, hook_error, callback_said, taken_over_at from github_apps`).
		Scan(&slug, &owner, &hook, &hookErr, &callbackSaid, &taken); err == nil {
		// Where GitHub sends the app's pushes, and what GitHub won't let
		// Stackstead change (#1657).
		here := strings.TrimRight(s.publicURL(), "/")
		app := map[string]any{"slug": slug, "owner": owner, "hookChecked": hook != nil, "hookError": hookErr, "takenOver": taken != nil,
			"callbackUrl": here + "/api/v1/github/installed", "callbackDone": callbackSaid != "" && github.SameURL(callbackSaid, here),
			"appUrl": github.WebBase(s.GitHubURL) + "/apps/" + slug}
		if hook != nil {
			app["hookUrl"], app["hookIsHere"] = *hook, github.SameURL(*hook, github.HookURL(here))
		}
		out["connected"], out["app"] = true, app
	}
	rows, err := s.Pool.Query(ctx, `select i.id, i.installation_id, i.account_login, i.account_type, i.suspended_at,
			(select count(*) from github_repositories r where r.installation_id = i.installation_id and r.removed_at is null)
		from github_installations i where i.workspace_id = $1 and i.removed_at is null order by i.account_login`, ws)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer rows.Close()
	var list []any
	for rows.Next() {
		var id uuid.UUID
		var instID int64
		var login, typ string
		var suspended *time.Time
		var repos int
		if err := rows.Scan(&id, &instID, &login, &typ, &suspended, &repos); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		list = append(list, map[string]any{"id": id, "installationId": instID, "accountLogin": login, "accountType": typ, "suspended": suspended != nil, "repositories": repos})
	}
	if list != nil {
		out["installations"] = list
	}
	writeJSON(w, 200, out)
}

// githubTakenOver lists a taken-over app's installations for the workspace
// (#1657): which can be linked here, and which are on another account.
func (s *server) githubTakenOver(w http.ResponseWriter, r *http.Request) {
	// Only an instance admin can link them, so only they see them.
	if !actorFrom(r).InstanceAdmin {
		writeJSON(w, 200, map[string]any{"installations": []any{}})
		return
	}
	list, err := github.TakenOverInstallations(r.Context(), s.Pool, s.Box, s.githubClient(), workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"installations": list})
}

// githubClient is the GitHub client the actions use.
func (s *server) githubClient() *github.Client {
	if s.GitHubClient != nil {
		return s.GitHubClient
	}
	return github.NewClient(s.GitHubURL)
}
