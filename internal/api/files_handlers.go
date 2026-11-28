// The Files tab's API (issue #815): an app's volumes, folders and text files,
// reached through the helper. Listing is open to everyone who sees the app;
// reading and changing follow the rights in internal/files. Changes go
// through the actions files.write, files.mkdir, files.rename and files.delete,
// so each one is in Activity with its volume and path. Upload and download
// (streamed) are a later step.
package api

import (
	"encoding/json"
	"net/http"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// maxFileBody is a text save's JSON body: 1 MiB of text, with room for escaping.
const maxFileBody = 2*proto.FilesMaxText + 4096

func (s *server) mountFiles(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	base := "/api/v1/workspaces/{ws}/services/{id}/files"
	h("GET "+base, ws(s.listFiles))
	h("GET "+base+"/content", ws(s.readFile))
	h("PUT "+base+"/content", ws(s.writeFile))
	h("POST "+base+"/folders", ws(s.makeFolder))
	h("POST "+base+"/rename", ws(s.renameFile))
	h("DELETE "+base, ws(s.deleteFile))
}

// fileTarget finds the named volume of the app in the path, for this call.
func (s *server) fileTarget(w http.ResponseWriter, r *http.Request) (filesvc.Target, bool) {
	x, ok := s.pathService(w, r)
	if !ok {
		return filesvc.Target{}, false
	}
	name := r.URL.Query().Get("volume")
	if name == "" {
		WriteError(w, invalid("Choose a volume first."), s.Logf)
		return filesvc.Target{}, false
	}
	t, err := filesvc.Resolve(r.Context(), s.Pool, x, name)
	if err != nil {
		WriteError(w, err, s.Logf)
		return filesvc.Target{}, false
	}
	return t, true
}

// listFiles lists an app's volumes (no volume named) or one folder of a volume.
func (s *server) listFiles(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	if r.URL.Query().Get("volume") == "" {
		type vol struct {
			Name     string `json:"name"`
			Path     string `json:"path"`
			ReadOnly bool   `json:"readOnly"`
		}
		vols := []vol{}
		for _, v := range filesvc.Volumes(x) {
			vols = append(vols, vol{Name: v.Name, Path: v.Path, ReadOnly: v.ReadOnly})
		}
		writeJSON(w, 200, map[string]any{"volumes": vols})
		return
	}
	t, ok := s.fileTarget(w, r)
	if !ok {
		return
	}
	res, p, err := filesvc.List(r.Context(), s.LogJobs, t, actorFrom(r).Role, r.URL.Query().Get("path"))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"volume": t.Name, "path": p, "readOnly": t.ReadOnly,
		"entries": res.Entries, "truncated": res.Truncated})
}

// readFile gives a text file's contents, up to 1 MiB.
func (s *server) readFile(w http.ResponseWriter, r *http.Request) {
	t, ok := s.fileTarget(w, r)
	if !ok {
		return
	}
	b, err := filesvc.Read(r.Context(), s.LogJobs, t, actorFrom(r).Role, r.URL.Query().Get("path"))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"volume": t.Name, "path": r.URL.Query().Get("path"), "content": string(b)})
}

// fileChange is the body of a text save.
type fileChange struct {
	Content string `json:"content"`
	To      string `json:"to"`
	Path    string `json:"path"`
}

// runFileAction sends one change to the action named name, with the app and
// the volume from the request, and answers with the action's output.
func (s *server) runFileAction(w http.ResponseWriter, r *http.Request, name string, body fileChange, status int) {
	x, ok := s.pathService(w, r)
	if !ok {
		return
	}
	in := struct {
		ServiceID string `json:"serviceId"`
		Volume    string `json:"volume"`
		Path      string `json:"path"`
		To        string `json:"to,omitempty"`
		Content   string `json:"content,omitempty"`
	}{ServiceID: x.ID.String(), Volume: r.URL.Query().Get("volume"), Path: body.Path, To: body.To, Content: body.Content}
	if in.Path == "" {
		in.Path = r.URL.Query().Get("path")
	}
	raw, err := json.Marshal(in)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out, err := s.Actions.Execute(r.Context(), name, callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, status, out)
}

func (s *server) writeFile(w http.ResponseWriter, r *http.Request) {
	var body fileChange
	// decode caps bodies at 1 MiB, which a full 1 MiB text does not fit in
	// once escaped, so this one reads its own (larger) limit.
	r.Body = http.MaxBytesReader(w, r.Body, maxFileBody)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		WriteError(w, invalid("The text is too large, or the request body is not valid JSON. Text files are limited to 1 MiB."), s.Logf)
		return
	}
	s.runFileAction(w, r, "files.write", body, 200)
}

func (s *server) makeFolder(w http.ResponseWriter, r *http.Request) {
	s.runFileAction(w, r, "files.mkdir", fileChange{}, 201)
}

func (s *server) renameFile(w http.ResponseWriter, r *http.Request) {
	var body fileChange
	if err := decode(r, &body); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.runFileAction(w, r, "files.rename", body, 200)
}

func (s *server) deleteFile(w http.ResponseWriter, r *http.Request) {
	s.runFileAction(w, r, "files.delete", fileChange{}, 200)
}
