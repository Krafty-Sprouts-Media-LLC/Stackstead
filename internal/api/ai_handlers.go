// The AI page (#2452): the requests for changes that AIs make, for a person
// to approve, decline or undo, and which changes an AI may ask for. Deciding
// needs a signed-in person: no token, key or AI client reaches these routes.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/airequests"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/files"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// aiRequests builds what the assistant and AI clients ask with, and
// registers the person's side of it. nil without a master key: a request is
// sealed.
func (s *server) aiRequests() *airequests.Deps {
	if s.Box == nil || s.Pool == nil {
		return nil
	}
	d := &airequests.Deps{Pool: s.Pool, Box: s.Box, Registry: s.Actions, Now: s.Now, Logf: s.Logf, Reader: s.reader, Image: func(ws uuid.UUID) apps.ImageLook { return s.imageLook(ws, "") }}
	if s.LogJobs != nil {
		d.Query = s.aiQuery
	}
	if s.Terminals != nil {
		d.Command = s.aiCommand
	}
	if s.Files != nil {
		d.PutFile = s.aiPutFile
	}
	if s.Alerts != nil {
		d.Asked = func(ctx context.Context, r airequests.Request) {
			alerts.AIAsked(ctx, s.Alerts, r.WorkspaceID, r.ID, r.Who(), r.Title)
		}
		d.Settled = func(ctx context.Context, r airequests.Request) {
			alerts.AISettled(ctx, s.Alerts, r.WorkspaceID, r.ID, "The request of "+r.Who()+" was "+r.How()+": "+r.Title+".")
		}
	}
	d.RegisterActions(s.Actions)
	return d
}

func (s *server) mountAI(h func(string, http.HandlerFunc), d *airequests.Deps) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	sess := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireWorkspace(fn)) }
	base := "/api/v1/workspaces/{ws}/ai"
	h("GET "+base+"/requests", ws(func(w http.ResponseWriter, r *http.Request) {
		list, err := d.List(r.Context(), actorFrom(r), workspaceFrom(r), r.URL.Query().Get("history") == "1")
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		writeJSON(w, 200, map[string]any{"requests": list, "now": s.Now().UTC()})
	}))
	h("POST "+base+"/requests/{id}/approve", sess(func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Secrets map[string]string `json:"secrets"`
			Careful bool              `json:"careful"`
		}
		s.decideAI(w, r, &in, func(id uuid.UUID) error {
			return d.Approve(r.Context(), callFor(r, nil), id, in.Secrets, in.Careful)
		})
	}))
	h("POST "+base+"/requests/{id}/decline", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "ai.request.decline", 200, map[string]string{"id": "id"})
	}))
	h("POST "+base+"/requests/{id}/undo", sess(func(w http.ResponseWriter, r *http.Request) {
		var in struct{}
		s.decideAI(w, r, &in, func(id uuid.UUID) error { return d.Undo(r.Context(), callFor(r, nil), id) })
	}))
	h("GET "+base+"/changes", ws(func(w http.ResponseWriter, r *http.Request) {
		on, err := airequests.Allowed(r.Context(), s.Pool, workspaceFrom(r))
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		type line struct {
			Name    string `json:"name"`
			Group   string `json:"group"`
			Label   string `json:"label"`
			Hint    string `json:"hint,omitempty"`
			Allowed bool   `json:"allowed"`
		}
		out := []line{}
		for _, c := range airequests.Changes() {
			out = append(out, line{c.Name, c.Group, c.Label, c.Hint, on[c.Name]})
		}
		writeJSON(w, 200, map[string]any{"changes": out, "canChange": actorFrom(r).Role.AtLeast(tenancy.RoleAdmin)})
	}))
	h("PUT "+base+"/changes", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "ai.changes.set", 200, nil)
	}))
	h("PUT /api/v1/workspaces/{ws}/tokens/{id}/access", sess(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "token.set_access", 200, map[string]string{"id": "id"})
	}))
}

// decideAI reads the body into in and runs fn on the request the path names.
func (s *server) decideAI(w http.ResponseWriter, r *http.Request, in any, fn func(uuid.UUID) error) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if err := decode(r, in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	switch err := fn(id); {
	case errors.Is(err, airequests.ErrChanged):
		WriteError(w, &Error{Status: http.StatusConflict, Code: "request_changed",
			Message: "Something changed since this was asked, so it was worked out again. Look at it once more, then approve it."}, s.Logf)
	case err != nil:
		WriteError(w, err, s.Logf)
	default:
		writeJSON(w, 200, map[string]any{"ok": true})
	}
}

// aiQuery runs a question a person approved, reading only, and gives its
// answer as text for the AI that asked.
func (s *server) aiQuery(ctx context.Context, server uuid.UUID, ref any, sql string) (string, error) {
	db, ok := ref.(proto.DBRef)
	if !ok {
		return "", errors.New("api: a question without its database")
	}
	res, err := s.insideJob(ctx, server, proto.DBQueryJob{Database: db, Mode: proto.DBQueryRead, SQL: sql, MaxRows: 200}, time.Minute)
	if err != nil {
		return "", err
	}
	if res.Error != "" {
		return "", actions.Invalid("the database said: " + res.Error)
	}
	b, err := json.Marshal(map[string]any{"columns": res.Columns, "rows": res.Rows, "rowCount": res.RowCount, "truncated": res.Truncated})
	return string(b), err
}

// How long a command an AI asked for may run, and how much of what it prints
// is kept.
const (
	aiCommandTime = 10 * time.Minute
	aiCommandMax  = 256 << 10
)

var (
	aiBegin = regexp.MustCompile(`(?:^|\n)SS_BEGIN\r?\n`)
	aiEnd   = regexp.MustCompile(`\r?\nSS_END (\d+)\r?\n`)
	escapes = regexp.MustCompile("\x1b(?:\\[[0-9;?]*[ -/]*[@-~]|\\][^\x07]*\x07|[@-Z\\\\-_])")
)

// aiCommand runs one command in a part, in a terminal of the person who
// approved it, and gives what it printed, cleaned of the part's secrets.
func (s *server) aiCommand(ctx context.Context, c actions.Call, service uuid.UUID, command string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, aiCommandTime)
	defer cancel()
	clean, err := variables.CleanerFor(ctx, s.Pool, s.Box, c.WorkspaceID, service)
	if err != nil {
		return "", err
	}
	sess, err := s.Terminals.Open(ctx, s.Actions, c, terminals.Target{Kind: proto.TermPart, ServiceID: service, Cols: 200, Rows: 50})
	if err != nil {
		var refused *terminals.Refusal
		if errors.As(err, &refused) {
			return "", actions.Invalid(refused.Words)
		}
		return "", err
	}
	defer sess.End("end")
	// The marks tell the command's own output from the prompt and the echo
	// of this line.
	line := " printf '\\nSS_BEGIN\\n'; (" + command + "\n); printf '\\nSS_END %s\\n' \"$?\"; exit\n"
	if err := sess.Input(ctx, line); err != nil {
		return "", err
	}
	var out strings.Builder
	for {
		select {
		case <-ctx.Done():
			return "", actions.Invalid("the command did not end within 10 minutes, so it was stopped.")
		case <-sess.Done():
			return aiOutput(out.String(), clean)
		case ev, ok := <-sess.Events():
			if !ok {
				return aiOutput(out.String(), clean)
			}
			switch ev.Type {
			case "output":
				if out.Len() < aiCommandMax {
					out.WriteString(ev.Data)
				}
				if aiEnd.MatchString(out.String()) {
					return aiOutput(out.String(), clean)
				}
			case "stopped":
				return "", actions.Invalid("Stackstead stopped the command: " + ev.Words)
			case "closed":
				return aiOutput(out.String(), clean)
			}
		}
	}
}

// aiOutput takes a command's own output and exit code from what the terminal showed.
func aiOutput(all string, clean func(string) string) (string, error) {
	i := aiBegin.FindStringIndex(all)
	if i == nil {
		return "", actions.Invalid("the command did not start. The part may have no shell.")
	}
	text := all[i[1]:]
	code := ""
	if m := aiEnd.FindStringSubmatchIndex("\n" + text); m != nil {
		code = ("\n" + text)[m[2]:m[3]]
		text = ("\n" + text)[:m[0]]
	}
	text = strings.TrimSpace(strings.ReplaceAll(escapes.ReplaceAllString(clean(text), ""), "\r\n", "\n"))
	switch code {
	case "0":
		return "It ended well (exit code 0).\n" + text, nil
	case "":
		return "It was cut off before it ended.\n" + text, nil
	}
	return "It ended with exit code " + code + ".\n" + text, nil
}

// aiPutFile writes a file a person approved into a part's volume.
func (s *server) aiPutFile(ctx context.Context, c actions.Call, f airequests.File) error {
	x, err := services.Get(ctx, s.Pool, c.Actor, c.WorkspaceID, f.ServiceID)
	if err != nil {
		return err
	}
	t, err := filesvc.Resolve(ctx, s.Pool, x, f.Volume)
	if err != nil {
		return err
	}
	p, err := files.Clean(f.Path)
	if err != nil {
		return actions.Invalid(err.Error())
	}
	if err := t.Check(c.Actor.Role, files.OpUpload, p); err != nil {
		return err
	}
	if err := s.Files.Upload(ctx, t, p, int64(len(f.Content)), strings.NewReader(f.Content), f.Replace); err != nil {
		var no *filesvc.RefusedError
		if errors.As(err, &no) {
			return actions.Invalid(no.Message)
		}
		return err
	}
	c.Input = mustJSON(map[string]any{"serviceId": f.ServiceID, "volume": f.Volume, "path": p})
	_, err = s.Actions.Execute(ctx, "files.upload", c)
	return err
}
