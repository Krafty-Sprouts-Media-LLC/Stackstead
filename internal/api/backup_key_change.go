// Changing the workspace's backup key (#251): the start asks the owner for
// their password again, and a current code when two-step sign-in is on, as
// turning two-step sign-in off does (#36). The rest are plain owner
// actions; the action itself refuses a start that did not pass here.
package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
)

// keyChangeKey is the start's own limiter key, so wrong answers here never
// use up the sign-in's.
func keyChangeKey(id uuid.UUID) string { return "key-change|" + id.String() }

func (s *server) mountBackupKeyChange(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	act := func(name string) http.HandlerFunc {
		return ws(func(w http.ResponseWriter, r *http.Request) { s.runWithPath(w, r, name, 200, nil) })
	}
	h("GET /api/v1/workspaces/{ws}/backups/key/change", ws(s.backupKeyChange))
	h("POST /api/v1/workspaces/{ws}/backups/key/change", ws(s.reauthed("backup.key.change.start", "Change the backup key from the dashboard, signed in: it asks for your password again.")))
	// Give a waiting server the key from the recovery kit (#1629): the same
	// password check.
	h("POST /api/v1/workspaces/{ws}/backups/key/give", ws(s.reauthed("backup.key.give", "Give the backup key from the dashboard, signed in: it asks for your password again.")))
	h("POST /api/v1/workspaces/{ws}/backups/key/change/confirm", act("backup.key.change.confirm"))
	h("POST /api/v1/workspaces/{ws}/backups/key/change/cancel", act("backup.key.change.cancel"))
}

// backupKeyChange is the workspace's key change going on, else its last.
func (s *server) backupKeyChange(w http.ResponseWriter, r *http.Request) {
	c, err := backups.LatestKeyChange(r.Context(), s.Pool, workspaceFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"change": c})
}

// reauthed runs action name once the person has given their password again,
// and a current code when two-step sign-in is on. The action refuses a call
// that did not pass here (backups.WithReauth).
func (s *server) reauthed(name, signedOut string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s.runReauthed(w, r, name, signedOut)
	}
}

func (s *server) runReauthed(w http.ResponseWriter, r *http.Request, name, signedOut string) {
	in := map[string]any{}
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	password, _ := in["password"].(string)
	code, _ := in["code"].(string)
	delete(in, "password")
	delete(in, "code")
	if tokenFrom(r) == "" {
		WriteError(w, invalid(signedOut), s.Logf)
		return
	}
	u := userFrom(r)
	if strings.TrimSpace(password) == "" || (u.TOTPEnabled && strings.TrimSpace(code) == "") {
		msg := "Enter your password."
		if u.TOTPEnabled {
			msg = "Enter your password and a code from your app."
		}
		WriteError(w, invalid(msg), s.Logf)
		return
	}
	key := keyChangeKey(u.ID)
	if !s.Limiter.Attempt(key) {
		WriteError(w, errRateLimited, s.Logf)
		return
	}
	// The password first: when it is wrong the code is never checked, so a
	// valid code is not used up by a wrong password.
	_, hash, err := s.Store.UserByEmail(r.Context(), u.Email)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if ok, err := auth.VerifyPassword(hash, password); err != nil || !ok {
		if errors.Is(err, auth.ErrBusy) {
			WriteError(w, err, s.Logf)
			return
		}
		WriteError(w, invalid("That password is not right."), s.Logf)
		return
	}
	if u.TOTPEnabled {
		ok, err := s.TOTP.Verify(r.Context(), u.ID, strings.TrimSpace(code))
		if err != nil && !errors.Is(err, auth.ErrBadCode) {
			WriteError(w, err, s.Logf)
			return
		}
		if !ok {
			WriteError(w, invalid(auth.ErrBadCode.Error()), s.Logf)
			return
		}
	}
	// The password and code passed: the limiter guards guessing them, so an
	// action that then refuses (a wrong kit, a server offline) never spends
	// one of the owner's tries.
	s.Limiter.Reset(key)
	raw, _ := json.Marshal(in)
	out, err := s.Actions.Execute(backups.WithReauth(r.Context()), name, callFor(r, raw))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, out)
}
