// The control server updating itself (design 2026-11-20): what is running
// and on offer, Check now, Update (answered at once; the download, checks
// and backup go on behind and the screen follows them), and the settings.
// Instance admins only. The bucket's read-only key is written, never read.
package api

import (
	"context"
	"encoding/json"
	"net/http"
)

func (s *server) mountUpdates(h func(string, http.HandlerFunc)) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(fn)) }
	h("GET /api/v1/admin/updates", admin(s.getUpdates))
	h("POST /api/v1/admin/updates/check", admin(s.checkUpdates))
	h("POST /api/v1/admin/updates/apply", admin(s.applyUpdate))
	h("PUT /api/v1/admin/updates/settings", admin(func(w http.ResponseWriter, r *http.Request) { s.runAction(w, r, "platform.set_updates", 200) }))
	h("DELETE /api/v1/admin/updates/source", admin(func(w http.ResponseWriter, r *http.Request) { s.runAction(w, r, "platform.use_github_releases", 200) }))
	h("PUT /api/v1/admin/updates/source", admin(func(w http.ResponseWriter, r *http.Request) { s.runAction(w, r, "platform.set_release_source", 200) }))
	h("POST /api/v1/admin/updates/dismiss", admin(func(w http.ResponseWriter, r *http.Request) { s.runAction(w, r, "platform.dismiss_update_result", 200) }))
}

// updatesState is the state with where a started update is and whether
// Stackstead's own backup is set (automatic updates need it).
func (s *server) updatesState(ctx context.Context) (map[string]any, error) {
	st, err := s.Updates.State(ctx)
	if err != nil {
		return nil, err
	}
	b, _ := json.Marshal(st)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	backupSet := false
	if s.UpdateBackupSet != nil {
		backupSet, _ = s.UpdateBackupSet(ctx)
	}
	out["backupSet"] = backupSet
	out["autoWaiting"] = ""
	if st.Auto && !backupSet {
		out["autoWaiting"] = "Set up Stackstead's backup to update automatically."
	} else if st.Auto && s.Updater != nil {
		// Why the window, open now, has not started it: deploys running,
		// say, or one waiting for a choice nobody made (#1753).
		out["autoWaiting"] = s.Updater.AutoWaiting()
	}
	if s.Updater != nil {
		out["progress"] = s.Updater.Progress()
	}
	return out, nil
}

func (s *server) getUpdates(w http.ResponseWriter, r *http.Request) {
	out, err := s.updatesState(r.Context())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, out)
}

func (s *server) checkUpdates(w http.ResponseWriter, r *http.Request) {
	if _, err := s.Updates.Check(r.Context()); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.getUpdates(w, r)
}

// applyUpdate starts an update and answers 202 at once; the screen follows
// its progress, and a refusal (no backup, a bad file) shows there.
func (s *server) applyUpdate(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Version         string `json:"version"`
		ConfirmNoBackup bool   `json:"confirmNoBackup"`
	}
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	actor := actorFrom(r)
	go func() {
		if err := s.Updater.Start(context.Background(), actor, in.Version, in.ConfirmNoBackup); err != nil && s.Logf != nil {
			s.Logf("update: %v", err)
		}
	}()
	writeJSON(w, 202, map[string]any{"started": true})
}
