// Handlers for first-time setup, sign-in, two-step codes and the signed-in person.
package api

import (
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"

	"github.com/google/uuid"
)

func clientIP(r *http.Request) string {
	if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return h
	}
	return r.RemoteAddr
}

func (s *server) setupStatus(w http.ResponseWriter, r *http.Request) {
	_, needed, err := s.Setup.EnsureToken(r.Context())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	out := map[string]any{"needed": needed, "forgot": !needed && s.forgotOffered(r.Context())}
	if s.DevSignIn && !needed {
		if _, email, err := s.firstInstanceAdmin(r); err == nil {
			out["devSignIn"] = email
		}
	}
	writeJSON(w, 200, out)
}

// firstInstanceAdmin is the person the dev sign-in signs in as.
func (s *server) firstInstanceAdmin(r *http.Request) (uuid.UUID, string, error) {
	var id uuid.UUID
	var email string
	err := s.Pool.QueryRow(r.Context(), `select id, email from users where is_instance_admin order by created_at limit 1`).Scan(&id, &email)
	return id, email, err
}

// isLocalName says whether a host name (with or without a port) names this
// machine: localhost, 127.0.0.1 or ::1.
func isLocalName(hostport string) bool {
	h := hostport
	if hh, _, err := net.SplitHostPort(hostport); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	return h == "localhost" || (net.ParseIP(h) != nil && net.ParseIP(h).IsLoopback())
}

// localOnly, while the dev sign-in is on, answers only requests that name this
// machine: a page on another site that rebinds its name to 127.0.0.1 still
// names its own host (and origin), and is refused. Without the dev sign-in it
// changes nothing.
func (s *server) localOnly(next http.Handler) http.Handler {
	if !s.DevSignIn {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isLocalName(r.Host) {
			WriteError(w, errForbidden, s.Logf)
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			if u, err := url.Parse(o); err != nil || !isLocalName(u.Host) {
				WriteError(w, errForbidden, s.Logf)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// devSignIn signs in as the first instance admin without a password. It
// exists only when the control server was started for local development
// (config.devSignInAllowed), and answers only requests from this machine.
func (s *server) devSignIn(w http.ResponseWriter, r *http.Request) {
	if !s.DevSignIn {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	if ip := net.ParseIP(clientIP(r)); ip == nil || !ip.IsLoopback() {
		WriteError(w, errForbidden, s.Logf)
		return
	}
	id, email, err := s.firstInstanceAdmin(r)
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	tok, err := s.Sessions.Create(r.Context(), id, true)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.touchLogin(r, id)
	if s.Logf != nil {
		s.Logf("dev sign-in as %s (local development)", email)
	}
	s.setCookie(w, tok)
	writeJSON(w, 200, map[string]any{"email": email})
}

func (s *server) setupComplete(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Email, Password, WorkspaceName string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	u, ws, err := s.Setup.Complete(r.Context(), in.Token, in.Email, in.Password, in.WorkspaceName)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	tok, err := s.Sessions.Create(r.Context(), u.ID, true)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.recordSignIn(r, u.ID, u.Email)
	s.setCookie(w, tok)
	writeJSON(w, 201, map[string]any{"user": map[string]any{"id": u.ID, "email": u.Email}, "workspace": map[string]any{"id": ws.ID, "name": ws.Name}})
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	email := strings.ToLower(strings.TrimSpace(in.Email))
	ip := clientIP(r)
	key, acct := email+"|"+ip, "account|"+email
	// Per address and email (a person mistyping), and per account across all
	// addresses (guesses spread over many machines). The account cap is skipped
	// on addresses this account signed in from before, so filling it from
	// elsewhere cannot lock the owner out of their own network.
	// Per address whatever the email, too: a new made-up email each time got a
	// fresh allowance and a 64 MiB hash (#45).
	known := s.KnownAddresses.Known(email, ip)
	// A known address (this account signed in from it before) skips the
	// per-address cap, so a flood from its network cannot lock its owner out.
	if (!known && !s.AddressLimiter.Attempt("ip|"+addressKey(ip))) || !s.Limiter.Attempt(key) || (!known && !s.AccountLimiter.Attempt(acct)) {
		WriteError(w, errRateLimited, s.Logf)
		return
	}
	u, hash, err := s.Store.UserByEmail(r.Context(), in.Email)
	if err != nil {
		// Spend the same time as a real check so response timing does not reveal
		// whether the email has an account.
		if _, berr := auth.VerifyPassword(dummyHash, in.Password); errors.Is(berr, auth.ErrBusy) {
			WriteError(w, berr, s.Logf)
			return
		}
		WriteError(w, errBadLogin, s.Logf)
		return
	}
	if ok, err := auth.VerifyPasswordFrom(hash, in.Password, known); err != nil || !ok {
		if errors.Is(err, auth.ErrBusy) {
			WriteError(w, err, s.Logf) // busy is not a wrong password
			return
		}
		WriteError(w, errBadLogin, s.Logf)
		return
	}
	// With two-step sign-in on, the password alone proves nothing yet: the
	// count is reset and the address remembered when the code passes
	// (verify2FA), so knowing the password does not buy fresh tries or skip
	// the account-wide cap (issue 46).
	if !u.TOTPEnabled {
		s.signedInFrom(email, ip)
	}
	// Whatever session this browser had ends here: sign-in starts a new one,
	// so a token planted or seen before sign-in is never upgraded (issue 46).
	if c, err := r.Cookie(auth.CookieName); err == nil && c.Value != "" {
		_ = s.Sessions.Delete(r.Context(), c.Value)
	}
	tok, err := s.Sessions.Create(r.Context(), u.ID, !u.TOTPEnabled)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if !u.TOTPEnabled {
		s.touchLogin(r, u.ID)
	}
	s.setCookie(w, tok)
	writeJSON(w, 200, map[string]any{"mfaRequired": u.TOTPEnabled})
}

// signedInFrom resets the per-address count and remembers the address once
// sign-in is complete. The account counter is not reset: it reflects guesses
// from everywhere, and a success from a known address must not hand those
// guessers a fresh allowance.
func (s *server) signedInFrom(email, ip string) {
	s.Limiter.Reset(email + "|" + ip)
	s.KnownAddresses.Remember(email, ip)
}

// dummyHash is a valid argon2id hash of a random value, used to equalise timing.
var dummyHash = func() string { h, _ := auth.HashPassword("timing-equaliser-not-a-password"); return h }()

func (s *server) verify2FA(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	u := userFrom(r)
	key := "2fa|" + u.ID.String()
	if !s.Limiter.Attempt(key) {
		WriteError(w, errRateLimited, s.Logf)
		return
	}
	ok, err := s.TOTP.Verify(r.Context(), u.ID, strings.TrimSpace(in.Code))
	if err != nil && err != auth.ErrBadCode {
		WriteError(w, err, s.Logf)
		return
	}
	if !ok {
		WriteError(w, auth.ErrBadCode, s.Logf)
		return
	}
	s.Limiter.Reset(key)
	// A new token once the code passes: the one from the password step stops
	// working (issue 46).
	tok, err := s.Sessions.PassMFA(r.Context(), tokenFrom(r))
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.signedInFrom(strings.ToLower(strings.TrimSpace(u.Email)), clientIP(r))
	s.touchLogin(r, u.ID)
	s.setCookie(w, tok)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	// A session that could not be ended still works: say so, and keep the
	// cookie, so trying again can end it.
	if err := s.Sessions.Delete(r.Context(), tokenFrom(r)); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	s.clearCookie(w)
	writeJSON(w, 200, map[string]any{"ok": true})
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	confirmed := u.EmailConfirmed // loaded with the session's user
	ms, err := s.Store.Memberships(r.Context(), u.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	wss := make([]map[string]any, 0, len(ms))
	for _, m := range ms {
		wss = append(wss, map[string]any{"id": m.Workspace.ID, "name": m.Workspace.Name, "slug": m.Workspace.Slug, "role": m.Role})
	}
	writeJSON(w, 200, map[string]any{
		"user": map[string]any{"id": u.ID, "email": u.Email, "instanceAdmin": u.InstanceAdmin, "totpEnabled": u.TOTPEnabled, "emailConfirmed": confirmed,
			// A code can be sent: there is mail to send it with (#11).
			"canConfirmEmail": !confirmed && s.forgotOffered(r.Context())},
		"workspaces": wss,
	})
}

func (s *server) begin2FA(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if u.TOTPEnabled {
		// Starting a new enrolment would switch the current one off; turning
		// it off needs the password and a code (disable2FA, #36).
		WriteError(w, invalid("Two-step sign-in is already on."), s.Logf)
		return
	}
	url, err := s.TOTP.Begin(r.Context(), u.ID, u.Email)
	if errors.Is(err, auth.ErrTOTPOn) {
		WriteError(w, invalid(auth.ErrTOTPOn.Error()), s.Logf)
		return
	}
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"otpauthUrl": url})
}

func (s *server) confirm2FA(w http.ResponseWriter, r *http.Request) {
	var in struct{ Code string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	if err := s.TOTP.Confirm(r.Context(), userFrom(r).ID, strings.TrimSpace(in.Code)); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// recordSignIn is what every session that starts fully signed in without
// the sign-in form (setup, accepting an invite for a new account) records:
// the sign-in time, for Members and People, and the address as known, so the
// account-wide sign-in limit does not count it against them (issue 39).
func (s *server) recordSignIn(r *http.Request, id uuid.UUID, email string) {
	s.touchLogin(r, id)
	s.KnownAddresses.Remember(strings.ToLower(strings.TrimSpace(email)), clientIP(r))
}

// touchLogin records a completed sign-in; a failure is logged, not shown.
func (s *server) touchLogin(r *http.Request, id uuid.UUID) {
	if err := s.Store.TouchLogin(r.Context(), id); err != nil {
		s.Logf("could not record sign-in time: %v", err)
	}
}

// addressKey is the address a per-address limit counts: an IPv4 address as
// it is, an IPv6 one by its /64, since one machine or network holds a whole
// /64 and could otherwise take a fresh allowance for each address in it
// (#1073 review).
func addressKey(ip string) string {
	a := net.ParseIP(ip)
	if a == nil || a.To4() != nil {
		return ip
	}
	return a.Mask(net.CIDRMask(64, 128)).String() + "/64"
}
