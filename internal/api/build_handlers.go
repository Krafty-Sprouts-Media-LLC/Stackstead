// A deployment's steps for the pipeline screen: the list of steps with when
// each waited and ran, and a step's log, whole (to read or save) or followed
// live as Server-Sent Events. Logs are stored with secrets already hidden.
package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

func (s *server) mountBuilds(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	h("GET /api/v1/workspaces/{ws}/deployments/{id}/steps", ws(s.deploymentSteps))
	h("GET /api/v1/workspaces/{ws}/deployments/{id}/steps/{key}/log", ws(s.stepLog))
}

// pathDeployment is the deployment the address names, when the person can
// see it: in this workspace and in a project open to them.
func (s *server) pathDeployment(w http.ResponseWriter, r *http.Request) (deploys.Deployment, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return deploys.Deployment{}, false
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	d, err := deploys.Get(ctx, s.Pool, ws, id)
	if err == nil {
		_, err = projects.GetEnvironment(ctx, s.Pool, actorFrom(r), ws, d.EnvironmentID)
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return deploys.Deployment{}, false
	}
	return d, true
}

func (s *server) deploymentSteps(w http.ResponseWriter, r *http.Request) {
	d, ok := s.pathDeployment(w, r)
	if !ok {
		return
	}
	steps, err := s.Engine.Steps().List(r.Context(), d.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if steps == nil {
		steps = []deploys.Step{}
	}
	writeJSON(w, 200, map[string]any{"steps": steps})
}

// stepLog answers with a step's log as text; ?download=true saves it as a
// file, and ?follow=true streams it: the stored lines, then new ones as they
// are kept, then an end event when the step ends.
func (s *server) stepLog(w http.ResponseWriter, r *http.Request) {
	d, ok := s.pathDeployment(w, r)
	if !ok {
		return
	}
	ctx, key, steps := r.Context(), r.PathValue("key"), s.Engine.Steps()
	if r.URL.Query().Get("follow") != "true" {
		text, err := steps.Log(ctx, d.ID, key)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Query().Get("download") == "true" {
			name := "deployment-" + d.ID.String()[:8] + "-" + strings.ReplaceAll(key, ":", "-") + ".log"
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		}
		_, _ = w.Write([]byte(text))
		return
	}

	// Follow before reading what is stored, so nothing kept in between is
	// missed; what the stored log already holds is skipped by its offset.
	events, stop := steps.Follow(d.ID, key)
	defer stop()
	text, written, err := steps.LogAt(ctx, d.ID, key)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	state, err := steps.State(ctx, d.ID, key)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	send, ok := sse(w)
	if !ok {
		return
	}
	if text != "" {
		send("lines", map[string]any{"lines": strings.Split(strings.TrimSuffix(text, "\n"), "\n")})
	}
	if state.Ended() {
		send("end", map[string]any{"state": state})
		return
	}
	keep := time.NewTicker(25 * time.Second)
	defer keep.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-keep.C:
			send("ping", struct{}{})
		case ev, ok := <-events:
			if !ok {
				return // fell behind: the browser reconnects and replays
			}
			if ev.Done {
				send("end", map[string]any{"state": ev.State})
				return
			}
			if ev.Offset >= written {
				send("lines", map[string]any{"lines": ev.Lines})
			}
		}
	}
}
