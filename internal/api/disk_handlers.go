// What fills a server's disk, and clearing what nothing uses (#845). Every
// member sees the groups; admins and owners also see the images Clear would
// remove and can clear them. The helper measures, and it looks at each image
// again before removing it.
package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/diskuse"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var (
	errDiskAway   = &Error{Status: 503, Code: "unavailable", Message: "This server's helper is not connected, so it cannot say what fills the disk right now."}
	errDiskOld    = invalid("This server's helper is older than Stackstead 1.6.1, so it cannot say what fills the disk. Update the helper on the server's Settings, Updates.")
	errDiskNoJobs = &Error{Status: 503, Code: "unavailable", Message: "This control server cannot reach helpers, so it cannot say what fills the disk."}
)

func (s *server) mountDisk(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	if s.Disk == nil && s.LogJobs != nil {
		s.Disk = &diskuse.Keeper{Pool: s.Pool, Jobs: s.LogJobs, Now: s.Now, Logf: s.Logf}
	}
	h("GET /api/v1/workspaces/{ws}/servers/{id}/disk", ws(s.serverDisk))
	h("GET /api/v1/workspaces/{ws}/environments/{id}/storage", ws(s.appStorage))
	// 202: the helper removes the images in the background, and Activity
	// says what it removed and what it kept.
	h("POST /api/v1/workspaces/{ws}/servers/{id}/disk/clear", ws(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Images []string }
		if err := decode(r, &body); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		s.execWithServerStatus(w, r, "server.clear_unused_images", map[string]any{"images": body.Images}, http.StatusAccepted)
	}))
	// Volumes nothing uses (#227): admins and owners see the list, mark one
	// Keep, and remove the ones they choose (202: Activity says each result).
	h("GET /api/v1/workspaces/{ws}/servers/{id}/volumes", ws(s.serverVolumes))
	h("POST /api/v1/workspaces/{ws}/servers/{id}/volumes/keep", ws(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Name string
			Keep bool
		}
		if err := decode(r, &body); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		s.execWithServerStatus(w, r, "server.volumes.keep", map[string]any{"name": body.Name, "keep": body.Keep}, http.StatusOK)
	}))
	h("POST /api/v1/workspaces/{ws}/servers/{id}/volumes/remove", ws(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Volumes []proto.VolumeSeen }
		if err := decode(r, &body); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		s.execWithServerStatus(w, r, "server.volumes.remove", map[string]any{"volumes": body.Volumes}, http.StatusAccepted)
	}))
}

var errVolumesRole = &Error{Status: 403, Code: "forbidden", Message: "Only admins and owners see the volumes nothing uses."}

// serverVolumes lists a server's volumes nothing uses, asking its helper.
func (s *server) serverVolumes(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathServer(w, r)
	if !ok {
		return
	}
	if !actorFrom(r).Role.AtLeast(tenancy.RoleAdmin) {
		WriteError(w, errVolumesRole, s.Logf)
		return
	}
	if s.Engine == nil {
		WriteError(w, errDiskNoJobs, s.Logf)
		return
	}
	view, err := s.Engine.UnusedVolumes(r.Context(), x.ID)
	switch {
	case err == nil:
	case strings.Contains(err.Error(), "does not know the step"):
		WriteError(w, invalid("This server's helper is older than this version of Stackstead, so it cannot list its volumes. Update the helper on the server's Settings, Updates."), s.Logf)
		return
	case strings.Contains(err.Error(), "not connected"):
		WriteError(w, errDiskAway, s.Logf)
		return
	default:
		WriteError(w, invalid("The volumes could not be listed: "+err.Error()), s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"at": view.At, "unused": view.Unused, "held": view.Held, "kept": view.Kept,
		"blocked": view.Blocked, "nothingMounts": view.NothingMounts, "total": view.Total()})
}

// serverDisk says what fills a server's disk, as last measured.
func (s *server) serverDisk(w http.ResponseWriter, r *http.Request) {
	x, ok := s.pathServer(w, r)
	if !ok {
		return
	}
	if s.Disk == nil {
		WriteError(w, errDiskNoJobs, s.Logf)
		return
	}
	last, measuring, err := s.lastDisk(r.Context(), x.ID, r.URL.Query().Has("fresh"))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	canClear := actorFrom(r).Role.AtLeast(tenancy.RoleAdmin)
	if last.At == nil {
		// The first measure of a server with much data goes on.
		writeJSON(w, 200, map[string]any{"measuring": true, "canClear": canClear})
		return
	}
	rep := last.Report
	if !canClear {
		rep.Clearable = nil // what is on the server, by name, is for those who may clear it
	}
	out := map[string]any{
		"measuring": measuring, "system": rep.System,
		"at": last.At, "appsData": rep.AppsData, "kept": rep.Kept, "logs": rep.Logs, "unused": rep.Unused,
		"other": rep.Other, "buildCache": rep.BuildCache, "backups": rep.Backups, "canClear": canClear,
	}
	if last.Error != "" {
		out["failed"] = diskError(errors.New(last.Error)).Error() // the figures are the last good ones
	}
	if rep.OtherName != "" {
		out["otherName"] = rep.OtherName
	}
	if rep.Partial != "" {
		out["partial"] = rep.Partial
	}
	if rep.Nameless > 0 {
		out["nameless"] = rep.Nameless
	}
	if rep.Data != nil {
		apps, err := s.diskApps(r, x.ID, rep.Data)
		if err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		out["apps"] = apps
	}
	if rep.Clearable != nil {
		out["clearable"] = rep.Clearable
	}
	writeJSON(w, 200, out)
}
