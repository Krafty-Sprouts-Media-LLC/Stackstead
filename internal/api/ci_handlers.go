// Deploying from CI: one call with a deploy token (or a personal one) and an
// image tag. It waits for the result (up to 30 minutes), so a deploy that
// fails also fails the CI run. The webhook form takes the token in the
// Authorization header like the call above, or a delivery signed with a
// deploy token's webhook secret (GitHub, GitLab: webhook_handlers.go), or,
// still, the old form: a deploy token in the address (#111).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/links"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/selfupdate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// CIWait is how long the deploy call waits before answering 202. It is a
// variable only so a test need not wait half an hour.
var CIWait = 30 * time.Minute

func (s *server) mountCI(h, hook func(string, http.HandlerFunc)) {
	h("POST /api/v1/deploy", func(w http.ResponseWriter, r *http.Request) {
		raw, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.ciDeploy(w, r, strings.TrimSpace(raw), uuid.Nil, false)
	})
	h("GET /api/v1/deploy", s.ciDeployments)     // #1339: and lists its target's newest ones
	h("GET /api/v1/deploy/{id}", s.ciDeployment) // #735: a deploy token reads its own deploys
	hook("POST /hooks/deploy/{target}", func(w http.ResponseWriter, r *http.Request) {
		target, err := uuid.Parse(r.PathValue("target"))
		if err != nil {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		// The header is the main way (#111): it stays out of proxy and access
		// logs, and any token may use it. A header that is present is never
		// second-guessed by the address.
		if raw, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && strings.TrimSpace(raw) != "" {
			s.ciDeploy(w, r, strings.TrimSpace(raw), target, false)
			return
		}
		// The old form, a deploy token in the address, keeps working until
		// its owner switches (never break a deploy that runs today); the
		// token is marked, so the dashboard says which still use it. It
		// comes before the signed forms: a GitLab
		// webhook made with ?t= may also send a secret token of its own, and
		// a deploy that runs today must keep running (#111 review).
		if r.URL.Query().Get("t") != "" {
			s.ciDeploy(w, r, r.URL.Query().Get("t"), target, true)
			return
		}
		// A provider's signed delivery: GitHub or GitLab, with a deploy
		// token's webhook secret.
		if r.Header.Get("X-Hub-Signature-256") != "" || r.Header.Get("X-Gitlab-Token") != "" || r.Header.Get("X-GitHub-Event") != "" {
			s.signedWebhook(w, r, target)
			return
		}
		// Nothing to go on: refused as before.
		s.ciDeploy(w, r, "", target, true)
	})
}

// ciDeploy deploys for a token. inAddress is true for the webhook form, where
// the token travels in the address and so can end up in proxy and access logs:
// only a deploy token, which can redeploy its own target and nothing else, may
// be sent that way (#111). A personal token must use the header.
func (s *server) ciDeploy(w http.ResponseWriter, r *http.Request, raw string, pathTarget uuid.UUID, inAddress bool) {
	ctx := r.Context()
	if raw == "" {
		WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "Send a deploy token: Authorization: Bearer ss_d_... (create one in Settings, API tokens)."}, s.Logf)
		return
	}
	// A workflow of an app built on GitHub signs in with GitHub's token for its run.
	if !inAddress && looksLikeJWT(raw) {
		s.oidcDeploy(w, r, raw)
		return
	}
	t, err := s.deployingToken(ctx, raw)
	if err != nil {
		WriteError(w, errBadToken, s.Logf)
		return
	}
	if inAddress && t.OfApp {
		// An app's own token goes in the header only: an address ends up in logs.
		WriteError(w, errBadToken, s.Logf)
		return
	}
	if inAddress && t.Scope != tokens.ScopeDeploy {
		WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "Only a deploy token can go in the webhook address, because addresses end up in logs. Send this token in the Authorization header instead, or make a deploy token for the target in Settings, API tokens."}, s.Logf)
		return
	}
	if inAddress {
		tokens.MarkAddressUsed(ctx, s.Pool, t.ID)
	}
	var body struct {
		Target *uuid.UUID
		Tag    string
		// Run is the link to the CI run that asks (#1800): the deployment
		// records it, and says it was built on GitHub when the app is.
		Run string
	}
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.deployFor(w, r, t, pathTarget, body.Target, body.Tag, body.Run, r.URL.Query().Get("wait") != "false")
}

// deployingToken finds the token a deploy call sends: one a person made, or
// the own token of a part that updates its app (#2473), which deploys that
// app's deploy group, or the part when it is in none.
func (s *server) deployingToken(ctx context.Context, raw string) (tokens.Token, error) {
	if !selfupdate.Looks(raw) {
		return tokens.Lookup(ctx, s.Pool, raw)
	}
	h, err := selfupdate.Lookup(ctx, s.Pool, s.Box, raw)
	if err != nil {
		return tokens.Token{}, err
	}
	// Its id is the part's: it tells the deploys the app started from others'.
	return tokens.Token{ID: h.Service, WorkspaceID: h.WorkspaceID, Name: h.Name + " (updates itself)", Scope: tokens.ScopeDeploy, TargetID: &h.Target, OfApp: true}, nil
}

// mayStillDeploy says whether a deploy token's maker can still deploy here;
// an app's own token has no maker, and its setting has let it.
func (s *server) mayStillDeploy(ctx context.Context, t tokens.Token) (tenancy.Role, bool) {
	if t.OfApp {
		return tenancy.RoleDeveloper, true
	}
	m, err := s.Store.Membership(ctx, t.WorkspaceID, t.UserID)
	return m.Role, err == nil && m.Role.AtLeast(tenancy.RoleDeveloper)
}

// maxRunLink bounds the link to a CI run that a deployment keeps.
const maxRunLink = 500

// runLink is the link to the CI run a call names. The body's run is strict:
// an https address of at most 500 characters, or a refusal, because a
// deployment shows it as a link and anything else (a script, a scheme that
// opens an app) must not be kept. The older X-Stackstead-CI-Run header is
// only a convenience, so a value that does not pass the same test is left out
// and the deploy goes ahead without it.
func runLink(body, header string) (string, error) {
	if link := strings.TrimSpace(body); link != "" {
		if !validRunLink(link) {
			return "", invalid("The run link must be the address of the CI run, starting with https://, at most 500 characters. For GitHub Actions: ${{ github.server_url }}/${{ github.repository }}/actions/runs/${{ github.run_id }}.")
		}
		return link, nil
	}
	if link := strings.TrimSpace(header); validRunLink(link) {
		return link, nil
	}
	return "", nil
}

// validRunLink reports whether link is an https address that a deployment
// may show as a link.
func validRunLink(link string) bool {
	u, err := url.Parse(link)
	return err == nil && u.Scheme == "https" && u.Host != "" && len(link) <= maxRunLink && !strings.ContainsAny(link, " \t\r\n\"<>")
}

// deployFor deploys tag to target (the webhook's, or the body's) for a token
// already checked, and answers: the result when wait is set (up to CIWait),
// otherwise at once with the deployment queued.
func (s *server) deployFor(w http.ResponseWriter, r *http.Request, t tokens.Token, pathTarget uuid.UUID, bodyTarget *uuid.UUID, tag, runBody string, wait bool) {
	ctx := r.Context()
	run, err := runLink(runBody, r.Header.Get("X-Stackstead-CI-Run"))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	body := struct {
		Target *uuid.UUID
		Tag    string
	}{bodyTarget, tag}
	target := pathTarget
	if body.Target != nil {
		if target != uuid.Nil && *body.Target != target {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		target = *body.Target
	}
	actor := actions.Actor{Kind: actions.ActorSystem, UserID: t.UserID, Label: "Token " + t.Name, Role: tenancy.RoleDeveloper}
	switch t.Scope {
	case tokens.ScopeDeploy:
		// The token deploys with its creator's access, as it is now (#95).
		role, ok := s.mayStillDeploy(ctx, t)
		if !ok {
			WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "The person who made this deploy token can no longer deploy here. Ask a developer to make a new one."}, s.Logf)
			return
		}
		if target == uuid.Nil {
			target = *t.TargetID
		}
		if target != *t.TargetID {
			WriteError(w, errNotFound, s.Logf) // a deploy token deploys its own target only
			return
		}
		// ...including the projects they may see now (#136): the token itself
		// acts as the system, which sees every project.
		creator := actions.Actor{Kind: actions.ActorPerson, UserID: t.UserID, Role: role}
		if t.OfApp {
			creator = actor
		}
		if _, err := services.GetGroup(ctx, s.Pool, creator, t.WorkspaceID, target); err != nil {
			if _, err := services.Get(ctx, s.Pool, creator, t.WorkspaceID, target); err != nil {
				WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "The person who made this deploy token can no longer deploy this project. Ask a developer who can to make a new one."}, s.Logf)
				return
			}
		}
		// A service in a deploy group deploys with the whole group. A token
		// made for the service alone never deploys more than that.
		if sv, err := services.Get(ctx, s.Pool, actor, t.WorkspaceID, target); err == nil && sv.GroupID != nil {
			name := "its deploy group"
			if g, err := services.GetGroup(ctx, s.Pool, actor, t.WorkspaceID, *sv.GroupID); err == nil {
				name = "deploy group " + g.Name
			}
			WriteError(w, invalid(sv.Name+" deploys together with the rest of "+name+", so this token, made for "+sv.Name+" alone, cannot deploy it. Make a deploy token for the group in Settings, API tokens."), s.Logf)
			return
		}
	case tokens.ScopePersonal:
		u, err := s.Store.UserByID(ctx, t.UserID)
		if err != nil {
			WriteError(w, errBadToken, s.Logf)
			return
		}
		m, err := s.Store.Membership(ctx, t.WorkspaceID, u.ID)
		if err != nil {
			WriteError(w, errNotFound, s.Logf)
			return
		}
		actor = actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: "Token " + t.Name + " (" + u.Email + ")", Role: m.Role}
		if target == uuid.Nil {
			WriteError(w, invalid("Say what to deploy: {\"target\": \"<deploy group or service id>\", \"tag\": \"v2.3.1\"}."), s.Logf)
			return
		}
	default:
		// Only deploy and personal tokens deploy; an MCP key only looks.
		WriteError(w, errBadToken, s.Logf)
		return
	}
	actor.TokenID = t.ID // #1339: the deploy token's own list tells its deploys from others'
	in := map[string]any{"tag": body.Tag, "source": run, "run": run}
	var targets []services.Service
	if _, err := services.GetGroup(ctx, s.Pool, actor, t.WorkspaceID, target); err == nil {
		in["groupId"] = target
		if targets, err = services.InGroup(ctx, s.Pool, t.WorkspaceID, target); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	} else if svc, err := services.Get(ctx, s.Pool, actor, t.WorkspaceID, target); err == nil {
		in["serviceId"] = target
		targets = []services.Service{svc}
	} else if _, err := projects.Get(ctx, s.Pool, actor, t.WorkspaceID, target); err == nil {
		// An app that builds on GitHub deploys from its workflow, which
		// signs in with GitHub; no token deploys it (#1800).
		WriteError(w, invalid("An app is deployed from its GitHub workflow, which signs in with GitHub, so a token cannot deploy it. Deploy a service or a deploy group with a token, or run the app's workflow."), s.Logf)
		return
	} else {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	// A service that builds from Git deploys on push; a tag from CI has
	// nothing to say about it. One such service refuses its whole group.
	if git := services.GitActive(targets); len(git) > 0 {
		WriteError(w, &Error{Status: http.StatusConflict, Code: "builds_from_git", Message: git[0] + " builds from Git, so it deploys on push. Remove the Stackstead deploy step from your workflow, or switch the service back to an image from a registry."}, s.Logf)
		return
	}
	// A part of an app that builds on GitHub is deployed by the app's
	// workflow, not by an older token for the part or its group (#1800).
	if app, on, err := deploys.OnGitHub(ctx, s.Pool, t.WorkspaceID, targets); err != nil {
		WriteError(w, err, s.Logf)
		return
	} else if on {
		WriteError(w, &Error{Status: http.StatusConflict, Code: "builds_on_github", Message: app + " builds on GitHub, so its production parts are deployed by its GitHub workflow, which signs in with GitHub. Remove the Stackstead deploy step that uses this token, or change where the app builds (Settings, New versions)."}, s.Logf)
		return
	}
	s.runDeploy(w, r, t.WorkspaceID, actor, in, &t, wait)
}

// runDeploy asks deploy.request to deploy and answers: the result when wait
// is set (up to CIWait), otherwise at once with the deployment queued. tok is
// the deploy token that asked, nil for a workflow that signed in with GitHub.
func (s *server) runDeploy(w http.ResponseWriter, r *http.Request, ws uuid.UUID, actor actions.Actor, in map[string]any, tok *tokens.Token, wait bool) {
	ctx := r.Context()
	out, err := s.Actions.Execute(ctx, "deploy.request", actions.Call{Actor: actor, WorkspaceID: ws, Input: mustJSON(in)})
	var running *deploys.RunningError
	if errors.As(err, &running) {
		// #1341: the running deployment's id and page, beside the error, as
		// a failed deploy gives them, so the caller can follow that one. A
		// deploy token gets them only for a deploy it can read (made for its
		// own target, as GET /api/v1/deploy/{id} checks); for another, such
		// as one part's deploy under a group's token, only the refusal
		// (review of #1344).
		if tok != nil && tok.Scope == tokens.ScopeDeploy {
			d, err := deploys.Get(ctx, s.Pool, ws, running.DeploymentID)
			own := err == nil && deploys.OwnsDeployment(*tok.TargetID, d)
			if !own {
				writeJSON(w, http.StatusConflict, map[string]any{
					"error": map[string]any{"code": "deploy_running", "message": running.Error()}, "status": "refused",
				})
				return
			}
		}
		url := strings.TrimRight(s.publicURL(), "/") + links.Named(ctx, s.Pool, "/w/"+ws.String()+"/deployments/"+running.DeploymentID.String())
		writeJSON(w, http.StatusConflict, map[string]any{
			"error":        map[string]any{"code": "deploy_running", "message": running.Error(), "deploymentId": running.DeploymentID},
			"deploymentId": running.DeploymentID, "status": "refused", "url": url,
		})
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	res := out.(map[string]any)
	id := res["deploymentId"].(uuid.UUID)
	// An app's deploy is several deployments, one after another (#1800).
	all := []uuid.UUID{id}
	if ids, ok := res["deploymentIds"].([]uuid.UUID); ok && len(ids) > 0 {
		all = ids
	}
	// The deployment's own page: its steps and log as they happen.
	url := strings.TrimRight(s.publicURL(), "/") + links.Named(ctx, s.Pool, "/w/"+ws.String()+"/deployments/"+id.String())
	answer := func(m map[string]any) map[string]any {
		if len(all) > 1 {
			m["deploymentIds"] = all
		}
		return m
	}
	if !wait {
		writeJSON(w, http.StatusAccepted, answer(map[string]any{"deploymentId": id, "status": "queued", "url": url}))
		return
	}
	wctx, cancel := context.WithTimeout(ctx, CIWait)
	defer cancel()
	// Every deployment is waited for; the answer is the first that failed,
	// else the first, so one failed part fails the CI step.
	var first, failed *deploys.Deployment
	for _, one := range all {
		d, err := s.Engine.Wait(wctx, one)
		if err != nil {
			if errors.Is(err, context.DeadlineExceeded) {
				// The id and the address name the same deployment: the app's
				// answer (a built part's), whichever one is still running.
				writeJSON(w, http.StatusAccepted, answer(map[string]any{"deploymentId": id, "status": "running", "url": url,
					"message": "The deploy is still running after 30 minutes. Follow it at the address given."}))
				return
			}
			WriteError(w, err, s.Logf)
			return
		}
		if one == id { // the answer is the deployment of a built part (#1841)
			first = &d
		}
		if failed == nil && d.Status != deploys.StatusSucceeded {
			failed = &d
		}
	}
	if failed == nil {
		writeJSON(w, http.StatusOK, answer(map[string]any{"deploymentId": id, "status": first.Status, "tag": first.Tag, "url": url}))
		return
	}
	if failed.ID != id {
		url = strings.TrimRight(s.publicURL(), "/") + links.Named(ctx, s.Pool, "/w/"+ws.String()+"/deployments/"+failed.ID.String())
	}
	writeJSON(w, 422, answer(map[string]any{
		"error":        map[string]any{"code": "deploy_failed", "message": failed.Reason, "detail": "Failed at " + failed.FailedStep + ". The current version keeps running."},
		"deploymentId": failed.ID, "status": failed.Status, "url": url,
	}))
}

// ciDeployments answers GET /api/v1/deploy for a deploy token (#1339): its
// own target's newest deployments, newest first, so a self-updater that lost
// the id it started (or wants one started by hand) finds it. Each says what
// kind of starter it had (this token, another token, a person, automatic),
// never a name or email: a token is a machine credential. ?limit= is 1 to
// 50, 20 when absent. ?target= may name the token's own target; any other id
// is 404, the same as a deployment of another target, so ids can't be probed.
func (s *server) ciDeployments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, ok := s.deployTokenReading(w, r)
	if !ok {
		return
	}
	if q := r.URL.Query().Get("target"); q != "" {
		if id, err := uuid.Parse(q); err != nil || id != *t.TargetID {
			WriteError(w, errNotFound, s.Logf)
			return
		}
	}
	limit := 20
	if q := r.URL.Query().Get("limit"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || n < 1 {
			WriteError(w, invalid("limit is how many deployments to list: a whole number from 1 to 50."), s.Logf)
			return
		}
		limit = min(n, 50)
	}
	list, err := deploys.ForToken(ctx, s.Pool, t.WorkspaceID, *t.TargetID, t.ID, limit)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"deployments": list})
}

// deployTokenReading checks the deploy token of a read (#735, #1339): a
// deploy token with a target, whose maker can still deploy here. It answers
// the refusal itself.
func (s *server) deployTokenReading(w http.ResponseWriter, r *http.Request) (tokens.Token, bool) {
	raw, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	t, err := s.deployingToken(r.Context(), strings.TrimSpace(raw))
	if err != nil || t.Scope != tokens.ScopeDeploy || t.TargetID == nil {
		WriteError(w, errBadToken, s.Logf)
		return tokens.Token{}, false
	}
	// As for deploying: only while the token's maker can still deploy here.
	if _, ok := s.mayStillDeploy(r.Context(), t); !ok {
		WriteError(w, &Error{Status: 401, Code: "unauthenticated", Message: "The person who made this deploy token can no longer deploy here. Ask a developer to make a new one."}, s.Logf)
		return tokens.Token{}, false
	}
	return t, true
}

// ciDeployment answers GET /api/v1/deploy/{id} for a deploy token (#735): a
// self-updater that started a deploy with ?wait=false reads how it went.
// The token reads only deployments of its own target (its deploy group or
// service), and only what CI needs: the state, why it failed, and each
// part's tag.
func (s *server) ciDeployment(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	t, ok := s.deployTokenReading(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	d, err := deploys.Get(ctx, s.Pool, t.WorkspaceID, id)
	own := err == nil && deploys.OwnsDeployment(*t.TargetID, d)
	if !own {
		WriteError(w, errNotFound, s.Logf) // another target's, or none: never said which
		return
	}
	parts := []map[string]any{}
	for _, sid := range d.ServiceIDs {
		var name, tag string
		var server uuid.UUID
		var paused bool
		if s.Pool.QueryRow(ctx, `select s.name, coalesce(s.live_tag, ''), e.server_id, coalesce((s.live_settings ->> 'paused')::boolean, false)
			from services s join environments e on e.id = s.environment_id where s.id = $1 and s.workspace_id = $2`, sid, t.WorkspaceID).Scan(&name, &tag, &server, &paused) == nil {
			if b, ok := d.Images[sid]; ok && b.Commit != "" {
				tag = b.Commit
			}
			part := map[string]any{"name": name, "tag": tag}
			s.addHealth(ctx, part, t.WorkspaceID, sid, server, paused)
			parts = append(parts, part)
		}
	}
	out := map[string]any{"deploymentId": d.ID, "status": d.Status, "tag": d.Tag, "parts": parts,
		"startedAt": d.CreatedAt, "finishedAt": d.FinishedAt}
	if d.Status == deploys.StatusFailed {
		out["error"] = map[string]any{"message": d.Reason, "failedAt": d.FailedStep}
	}
	writeJSON(w, http.StatusOK, out)
}

// addHealth adds a part's health as its server last said it (#1340): health
// is healthy, starting, unhealthy (with reason), stopped, or unknown while
// the server hasn't said; lastSeenAt is when it said it. The reason is the
// failing check's first line (proto.HealthLine) with the part's secret
// values hidden, or a fixed sentence: never log lines or variable values.
func (s *server) addHealth(ctx context.Context, part map[string]any, ws, sid, server uuid.UUID, paused bool) {
	part["health"], part["lastSeenAt"] = "unknown", nil
	if s.Engine == nil {
		return
	}
	a, at, ok := s.Engine.ActualSeen(server)
	if !ok {
		return
	}
	part["lastSeenAt"] = at.UTC()
	var copies []proto.ContainerState
	for _, sv := range a.Services {
		if sv.ID == sid.String() {
			copies = sv.Containers
		}
	}
	health, reason, ours := partHealth(copies, paused)
	part["health"] = health
	if health != "unhealthy" {
		return
	}
	if ours {
		// Stackstead's own sentence: no app output in it.
		part["reason"] = reason
		return
	}
	// The helper sent only the first line; it is cut again here, in case an
	// older or broken helper sent more, then the part's secrets are hidden.
	// When they can't be loaded, the line isn't shown at all.
	if line := proto.HealthLine(reason); line != "" {
		if hidden, ok := s.hideValues(ctx, ws, sid, line); ok {
			part["reason"] = hidden
			return
		}
	}
	// Review of #1346: whatever the app's line says, it is not shown unhidden.
	part["reason"] = "Its health check fails."
}

// hideValues hides in a health check's line every value the part has
// (#1340: never variable values): its secrets, with the start of one cut at
// the line's end (MaskerFor, #1126); its plain values; and, through the
// cleaner, its linked databases' secrets, their encoded forms and common
// secret shapes. Then a cut line's mark is shortened to "…". ok is false
// when the values can't be loaded: the line is then not shown.
func (s *server) hideValues(ctx context.Context, ws, sid uuid.UUID, line string) (string, bool) {
	mask, err := variables.MaskerFor(ctx, s.Pool, s.Box, ws, sid, variables.Live)
	if err != nil {
		return "", false
	}
	clean, err := variables.CleanerFor(ctx, s.Pool, s.Box, ws, sid)
	if err != nil {
		return "", false
	}
	res, err := variables.Resolve(ctx, s.Pool, s.Box, ws, sid, nil, variables.Live)
	if err != nil {
		return "", false
	}
	plain := make([]string, 0, len(res.Env))
	for _, v := range res.Env {
		plain = append(plain, v)
	}
	line = clean(variables.MaskValues(plain, mask(line)))
	if body, cut := strings.CutSuffix(line, proto.LineCutMark); cut {
		line = body + "…"
	}
	return line, true
}

// partHealth is one word for a part's copies (#1340): stopped when none
// runs (or the part is paused), unhealthy when one fails its check or keeps
// restarting, starting while one is still being checked, else healthy (a
// copy without a Docker health check passed Stackstead's at deploy). reason
// is the failing check's output, or, when ours is true, a sentence of
// Stackstead's own with no app output in it.
func partHealth(copies []proto.ContainerState, paused bool) (health, reason string, ours bool) {
	if paused {
		return "stopped", "", false
	}
	health = "stopped"
	for _, c := range copies {
		switch {
		case c.State == "restarting":
			return "unhealthy", "It keeps restarting (last exit code " + strconv.Itoa(c.ExitCode) + ").", true
		case c.State != "running":
			continue
		case c.Health == "unhealthy":
			return "unhealthy", c.HealthOutput, false
		case c.Health == "starting":
			health = "starting"
		case health == "stopped":
			health = "healthy"
		}
	}
	return health, "", false
}

func mustJSON(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

// publicURL is the dashboard's address now.
func (s *server) publicURL() string {
	if s.PublicURLFunc != nil {
		return s.PublicURLFunc()
	}
	return s.PublicURL
}
