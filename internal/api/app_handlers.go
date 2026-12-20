package api

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// mountApps adds Add an app: a repository's proposal, and making the app.
func (s *server) mountApps(h func(string, http.HandlerFunc), reader apps.Reader) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/apps/proposal", ws(func(w http.ResponseWriter, r *http.Request) { s.appProposal(w, r, reader) }))
	// An image or a pasted Compose file in place of a repository (#192).
	h("POST /api/v1/workspaces/{ws}/apps/proposal/source", ws(s.appSourceProposal))
	h("POST /api/v1/workspaces/{ws}/apps", ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, "app.create", 200, nil) }))
	// Cancel on the first deploy takes back an app that never ran (#1005).
	h("POST /api/v1/workspaces/{ws}/apps/{id}/cancel", ws(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "app.cancel_new", 200, map[string]string{"id": "projectId"})
	}))
	// Where the app builds (#1800): its server or GitHub.
	h("PUT /api/v1/workspaces/{ws}/projects/{id}/build-where", ws(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "app.set_build_where", 200, map[string]string{"id": "projectId"})
	}))
	// Build on GitHub (#1800): the workflow as it would be written, and
	// setting it up in the repository (a pull request, as the
	// GitHub App).
	h("GET /api/v1/workspaces/{ws}/projects/{id}/build/workflow", ws(s.buildWorkflow))
	h("POST /api/v1/workspaces/{ws}/projects/{id}/build/github", ws(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "app.build_github_setup", 200, map[string]string{"id": "projectId"})
	}))
	h("GET /api/v1/workspaces/{ws}/projects/{id}/notes", ws(s.appNotes))
	h("GET /api/v1/workspaces/{ws}/projects/{id}/mail-offers", ws(s.mailOffers))
	h("GET /api/v1/workspaces/{ws}/images/port", ws(s.imagePort))
	h("GET /api/v1/workspaces/{ws}/services/{id}/pushed-images", ws(func(w http.ResponseWriter, r *http.Request) { s.pushedImages(w, r, reader) }))
	h("POST /api/v1/workspaces/{ws}/projects/{id}/notes", ws(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "app.note_add", 200, map[string]string{"id": "projectId"})
	}))
	h("POST /api/v1/workspaces/{ws}/notes/{id}/move", ws(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "app.note_move", 200, map[string]string{"id": "id"})
	}))
	h("PUT /api/v1/workspaces/{ws}/notes/{id}", ws(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "app.note_done", 200, map[string]string{"id": "id"})
	}))
}

// FallbackPort is the port proposed for an image that says nothing about
// the port it listens on: the most common one for Node apps.
const FallbackPort = 3000

// imagePort proposes the port for an image from a registry (issue 454): the
// one it says it listens on (80 when it lists 80 among others, else the
// lowest), or FallbackPort when it says nothing or cannot be read. found
// tells which, and note says it in words. Developers and up only: the
// control server contacts the registry host named in the image (issue 501).
func (s *server) imagePort(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, actions.ErrForbidden, s.Logf)
		return
	}
	image := strings.TrimSpace(r.URL.Query().Get("image"))
	if image == "" {
		WriteError(w, &Error{Status: http.StatusUnprocessableEntity, Code: "invalid", Message: "Give the image first."}, s.Logf)
		return
	}
	if tag := strings.TrimSpace(r.URL.Query().Get("tag")); tag != "" && !strings.Contains(image, "@") {
		image += ":" + tag
	}
	var ports []int
	var err error
	if s.ImagePorts != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		// The server it will run on, when the page has one, picks the
		// platform; with none, any the image offers (#1924).
		var platform string
		if id, perr := uuid.Parse(r.URL.Query().Get("server")); perr == nil && s.Pool != nil {
			platform, err = apps.ServerPlatform(ctx, s.Pool, workspaceFrom(r), id)
		}
		if err == nil {
			ports, err = s.ImagePorts(ctx, workspaceFrom(r), image, platform)
		}
		cancel()
	}
	out := map[string]any{"ports": []int{}, "port": FallbackPort, "found": false}
	switch {
	case errors.Is(err, registry.ErrPlatform):
		// Say the real reason: no build for this server's processor (#1960).
		out["note"] = err.Error() + " Choose a server it is built for, or another tag."
		out["unread"] = true
	case err != nil:
		out["note"] = "Its port could not be read from the registry, so 3000 is proposed. Change it if the image says otherwise."
		out["unread"] = true
	case len(ports) == 0:
		out["note"] = "The image does not say which port it listens on, so 3000 is proposed. Change it if its documentation says otherwise."
	default:
		port := ports[0]
		if slices.Contains(ports, 80) {
			port = 80
		}
		out["ports"], out["port"], out["found"] = ports, port, true
		out["note"] = "The image says it listens on " + strconv.Itoa(port) + "."
	}
	writeJSON(w, 200, out)
}

// appNotes lists an app's To do and its exceptions (the app standard).
func (s *server) appNotes(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	notes, err := apps.Notes(r.Context(), s.Pool, workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if notes == nil {
		notes = []apps.Note{}
	}
	writeJSON(w, 200, map[string]any{"notes": notes})
}

// appProposal reads a shared repository and says what Stackstead would
// make of it, and which servers it fits on.
func (s *server) appProposal(w http.ResponseWriter, r *http.Request, reader apps.Reader) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleAdmin) {
		WriteError(w, actions.ErrForbidden, s.Logf)
		return
	}
	inst, repoID, file, ok := proposalQuery(r.URL.Query())
	if !ok {
		WriteError(w, actions.Invalid("Choose a repository."), s.Logf)
		return
	}
	ctx := r.Context()
	repo, err := apps.SharedRepo(ctx, s.Pool, workspaceFrom(r), inst, repoID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// Its name, default branch and visibility change on GitHub; read them
	// again now, so an App that missed the event corrects itself (#1610).
	if rr, ok := reader.(apps.RepoReader); ok {
		apps.RefreshRepo(ctx, s.Pool, rr, inst, repoID)
		if repo, err = apps.SharedRepo(ctx, s.Pool, workspaceFrom(r), inst, repoID); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
	}
	// A Compose file the person chose to read instead (#1127); one the
	// repository does not have leaves the choice to Stackstead.
	repo.ComposeFile = file
	p, err := apps.Read(ctx, reader, repo)
	if errors.Is(err, github.ErrAccessRemoved) || github.IsNotFound(err) {
		WriteError(w, actions.Invalid("Stackstead can no longer read "+repo.FullName+". Share it with the Stack-Stead app on GitHub, then try again."), s.Logf)
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.answerProposal(w, r, p)
}

// answerProposal finishes a proposal with what only this workspace knows:
// the name when no app has it, else a free one (#1611), the servers it
// fits on, and the names taken.
func (s *server) answerProposal(w http.ResponseWriter, r *http.Request, p apps.Proposal) {
	ctx := r.Context()
	var err error
	if p.Name, err = apps.FreeName(ctx, s.Pool, workspaceFrom(r), p.Name); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// What the owner's own parts of each kind book: a new part starts there (#2034).
	learned, err := booking.Learned(ctx, s.Pool, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	p.Learn(learned)
	fits, err := apps.Fits(ctx, s.Pool, workspaceFrom(r), p)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if fits == nil {
		fits = []apps.ServerFit{}
	}
	taken, err := apps.TakenNames(ctx, s.Pool, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"proposal": p, "servers": fits, "takenNames": taken})
}

// proposalQuery reads the proposal's query: the repository, and the
// Compose file chosen to read, if any (#1127).
func proposalQuery(q url.Values) (inst, repoID int64, composeFile string, ok bool) {
	inst, err1 := strconv.ParseInt(q.Get("installationId"), 10, 64)
	repoID, err2 := strconv.ParseInt(q.Get("repoId"), 10, 64)
	return inst, repoID, strings.TrimSpace(q.Get("composeFile")), err1 == nil && err2 == nil
}

// mailOffers are the app's parts offered the workspace's mail.
func (s *server) mailOffers(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	offers, err := apps.MailOffers(r.Context(), s.Pool, actorFrom(r), workspaceFrom(r), id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if offers == nil {
		offers = []apps.MailOffer{}
	}
	writeJSON(w, 200, map[string]any{"offers": offers})
}

// pushedImages lists the images the GitHub workflows of a part's repository
// push, the part's own first (#887). GitHub out of reach is said, not an
// error page: the person can still type the image.
func (s *server) pushedImages(w http.ResponseWriter, r *http.Request, reader apps.Reader) {
	// Developers and up, as they switch the source: it spends the
	// installation's GitHub calls (#887 review).
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, actions.ErrForbidden, s.Logf)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	images, repo, err := apps.PartImages(r.Context(), s.Pool, reader, actorFrom(r), workspaceFrom(r), id)
	var inv *actions.InvalidError
	switch {
	case err == nil:
	case errors.Is(err, projects.ErrNotFound), errors.Is(err, actions.ErrForbidden):
		WriteError(w, err, s.Logf)
		return
	case errors.As(err, &inv):
		// The repository is no longer shared: said where the offers would be.
		writeJSON(w, 200, map[string]any{"images": []apps.PushedImage{}, "repo": repo, "note": inv.Error() + " Until then, type the image."})
		return
	default:
		s.Logf("pushed images of %s: %v", id, err)
		writeJSON(w, 200, map[string]any{"images": []apps.PushedImage{}, "repo": repo, "note": "GitHub could not be read, so the images your workflows push are not listed. Type the image instead."})
		return
	}
	if images == nil {
		images = []apps.PushedImage{}
	}
	writeJSON(w, 200, map[string]any{"images": images, "repo": repo})
}

// buildWorkflow answers the workflow Build on GitHub would add for an app,
// as text with what it is made of, so the dashboard can show the file before
// it is added (#1800). It holds no secret: the workflow keeps none and signs
// in with GitHub's token for its run. Developers and up, as for changing
// where the app builds.
func (s *server) buildWorkflow(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, actions.ErrForbidden, s.Logf)
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	p, err := projects.Get(ctx, s.Pool, actorFrom(r), ws, id)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	wf, err := apps.RenderWorkflow(ctx, s.Pool, actorFrom(r), ws, id, s.publicURL())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"path": wf.Path, "content": wf.Content, "repo": wf.Repo, "branch": wf.Branch, "platform": wf.Platform,
		"parts": wf.Parts, "buildWhere": p.BuildWhere, "setUp": p.BuildRepoID != nil, "pullRequestUrl": p.BuildPRURL})
}

// sourceBody is what the page posts to read an image or a Compose file. The
// design writes the source's fields at the top ({kind, image, file, files,
// name}); the plan nests them ({source, name}). Both are read: source, when
// given, wins.
type sourceBody struct {
	apps.Source
	Nested *apps.Source `json:"source"`
	Name   string       `json:"name"`
}

// appSourceProposal reads an image or a pasted Compose file and says what
// Stackstead would make of it, as appProposal does for a repository. It needs
// no GitHub, and an admin, as making the app does. The control server reads
// the source again when the app is made: nothing here is trusted later.
func (s *server) appSourceProposal(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleAdmin) {
		WriteError(w, actions.ErrForbidden, s.Logf)
		return
	}
	var body sourceBody
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	src := body.Source
	if body.Nested != nil {
		src = *body.Nested
	}
	p, err := apps.ReadSource(r.Context(), src, s.imageLook(workspaceFrom(r), ""))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// The name the person typed, if any; a free one otherwise.
	if n := strings.TrimSpace(body.Name); n != "" {
		p.Name = n
	}
	s.answerProposal(w, r, p)
}

// imageLook is how an image is read for ws: its registry, with the
// workspace's saved logins. nil when this control server has none.
func (s *server) imageLook(ws uuid.UUID, platform string) apps.ImageLook {
	if s.ImageConfig == nil {
		return nil
	}
	return func(ctx context.Context, image string) (registry.ImageConfig, error) {
		return s.ImageConfig(ctx, ws, image, platform)
	}
}
