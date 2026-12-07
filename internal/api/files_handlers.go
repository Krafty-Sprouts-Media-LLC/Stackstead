// The Files tab's API (issue #815): an app's volumes, folders and text files,
// reached through the helper. Listing is open to everyone who sees the app;
// reading and changing follow the rights in internal/files. Changes go
// through the actions files.write, files.mkdir, files.rename, files.delete and
// files.upload, so each one is in Activity with its volume and path. Downloads
// and uploads stream (filesvc.Transport), so a large file never sits in memory.
package api

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path"
	"strconv"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/files"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// maxFileBody is a text save's JSON body: 1 MiB of text, with room for escaping.
const maxFileBody = 2*proto.FilesMaxText + 4096

func (s *server) mountFiles(h, raw func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	base := "/api/v1/workspaces/{ws}/services/{id}/files"
	h("GET "+base, ws(s.listFiles))
	h("GET "+base+"/content", ws(s.readFile))
	h("PUT "+base+"/content", ws(s.writeFile))
	h("POST "+base+"/folders", ws(s.makeFolder))
	h("POST "+base+"/rename", ws(s.renameFile))
	h("DELETE "+base, ws(s.deleteFile))
	if s.Files != nil {
		h("GET "+base+"/download", ws(s.downloadFile))
		h("GET "+base+"/archive", ws(s.archiveFolder))
		h("GET "+base+"/upload-check", ws(s.uploadCheck))
		raw("PUT "+base+"/upload", ws(s.uploadFile)) // the body is the file, not JSON
	}
	s.mountSFTP(h)
}

// downloadFile streams one file to the person.
func (s *server) downloadFile(w http.ResponseWriter, r *http.Request) {
	t, ok := s.fileTarget(w, r)
	if !ok {
		return
	}
	p, err := files.Clean(r.URL.Query().Get("path"))
	if err != nil {
		WriteError(w, invalid(err.Error()), s.Logf)
		return
	}
	if err := t.Check(actorFrom(r).Role, files.OpDownload, p); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.streamDownload(w, r, t, proto.FilesJob{Op: proto.FilesGet, Path: p}, path.Base(p), "application/octet-stream")
}

// archiveFolder streams a folder as a .tar.gz. Secret-looking names go in only
// for admins and owners.
func (s *server) archiveFolder(w http.ResponseWriter, r *http.Request) {
	t, ok := s.fileTarget(w, r)
	if !ok {
		return
	}
	p, err := files.Clean(r.URL.Query().Get("path"))
	if err != nil {
		WriteError(w, invalid(err.Error()), s.Logf)
		return
	}
	role := actorFrom(r).Role
	if err := t.Check(role, files.OpDownload, p); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	name := t.Name
	if p != "" {
		name = path.Base(p)
	}
	job := proto.FilesJob{Op: proto.FilesTar, Path: p, IncludeSecret: role.AtLeast(tenancy.RoleAdmin)}
	s.streamDownload(w, r, t, job, name+".tar.gz", "application/gzip")
}

// streamDownload starts the transfer and writes the first bytes before the
// headers, so a refusal (a folder given as a file, a server that is off) is
// still answered with its words, not a broken download.
func (s *server) streamDownload(w http.ResponseWriter, r *http.Request, t filesvc.Target, job proto.FilesJob, name, contentType string) {
	body, err := s.Files.Download(r.Context(), t, job)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer func() { _ = body.Close() }()
	buf := make([]byte, 32<<10)
	n, err := body.Read(buf)
	if err != nil && err != io.EOF {
		WriteError(w, err, s.Logf)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf[:n])
	_, _ = io.Copy(w, body) // a broken connection ends the copy; the person sees a short file
}

// uploadCheck answers, before any byte is sent, whether an upload of size bytes
// to path would be taken: the same 409, 413 and 507 refusals uploadFile gives.
// A browser sending a large file may not read a refusal that comes before its
// body is sent, so the dashboard asks this first (#1234).
func (s *server) uploadCheck(w http.ResponseWriter, r *http.Request) {
	size, err := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	if err != nil || size < 0 {
		WriteError(w, invalid("Send the file's size. Nothing was changed."), s.Logf)
		return
	}
	t, p, replace, ok := s.uploadTarget(w, r, size)
	if !ok {
		return
	}
	if err := s.Files.Fits(r.Context(), t, p, size, replace); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// uploadFile takes a file's bytes from the request body. The size must be sent
// (Content-Length), so a broken upload never replaces the file.
func (s *server) uploadFile(w http.ResponseWriter, r *http.Request) {
	if r.ContentLength < 0 {
		WriteError(w, invalid("Send the file with its size. Nothing was changed."), s.Logf)
		return
	}
	t, p, replace, ok := s.uploadTarget(w, r, r.ContentLength)
	if !ok {
		return
	}
	if err := s.Files.Upload(r.Context(), t, p, r.ContentLength, r.Body, replace); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// The change is recorded now that it went through (files.upload).
	raw, _ := json.Marshal(map[string]string{"serviceId": s.pathID(r), "volume": t.Name, "path": p})
	out, err := s.Actions.Execute(r.Context(), "files.upload", callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// uploadTarget reads an upload's volume, path and replace=1 (the person
// choosing Replace for a name that is there), checks the person may upload
// there, and refuses a size over the control server's limit.
func (s *server) uploadTarget(w http.ResponseWriter, r *http.Request, size int64) (filesvc.Target, string, bool, bool) {
	t, ok := s.fileTarget(w, r)
	if !ok {
		return t, "", false, false
	}
	p, err := files.Clean(r.URL.Query().Get("path"))
	if err != nil {
		WriteError(w, invalid(err.Error()), s.Logf)
		return t, "", false, false
	}
	if err := t.Check(actorFrom(r).Role, files.OpUpload, p); err != nil {
		WriteError(w, err, s.Logf)
		return t, "", false, false
	}
	if limit := s.uploadMax(); size > limit {
		WriteError(w, &Error{Status: http.StatusRequestEntityTooLarge, Code: "files_too_big",
			Message: fmt.Sprintf("%s is %s, over the upload limit of %s, so nothing was sent. The limit is STACKSTEAD_FILES_UPLOAD_MAX on the control server.",
				path.Base(p), sizeWords(size), sizeWords(limit))}, s.Logf)
		return t, "", false, false
	}
	return t, p, r.URL.Query().Get("replace") == "1", true
}

// uploadMax is the largest upload the control server takes.
func (s *server) uploadMax() int64 {
	if s.FilesUploadMax > 0 {
		return s.FilesUploadMax
	}
	return config.DefaultFilesUploadMax
}

// sizeWords is a size as the dashboard writes it: bytes under 1 KB, then
// decimal KB, MB or GB with one decimal.
func sizeWords(n int64) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d bytes", n)
	case n < 1_000_000:
		return fmt.Sprintf("%.1f KB", float64(n)/1e3)
	case n < 1_000_000_000:
		return fmt.Sprintf("%.1f MB", float64(n)/1e6)
	}
	return fmt.Sprintf("%.1f GB", float64(n)/1e9)
}

// pathID is the app id in the request path (already checked by fileTarget).
func (s *server) pathID(r *http.Request) string { return r.PathValue("id") }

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
	// version names what was opened, so a save can be refused when the file
	// changed since (#1234).
	writeJSON(w, 200, map[string]any{"volume": t.Name, "path": r.URL.Query().Get("path"), "content": string(b), "version": files.Version(b)})
}

// fileChange is the body of a text save.
type fileChange struct {
	Content string `json:"content"`
	To      string `json:"to"`
	Path    string `json:"path"`
	Version string `json:"version"` // what a save was opened at (#1234)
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
		Version   string `json:"version,omitempty"`
	}{ServiceID: x.ID.String(), Volume: r.URL.Query().Get("volume"), Path: body.Path, To: body.To, Content: body.Content, Version: body.Version}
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
