// JSON error responses. Every error a person sees answers what happened and
// what to do; internal errors are logged with a request id and never leak details.
package api

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Error is an API error with an HTTP status, a stable code and a plain-words message.
type Error struct {
	Status  int
	Code    string
	Message string
	Detail  string
	// Fields go in the error's JSON beside code and message.
	Fields map[string]any
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Common errors.
var (
	errNotFound = &Error{Status: 404, Code: "not_found",
		Message: "We couldn't find that. It may have been removed, or it belongs to a workspace you're not in."}
	errForbidden = &Error{Status: 403, Code: "forbidden",
		Message: "Your role doesn't allow this. Ask a workspace owner or admin."}
	errUnauthenticated = &Error{Status: 401, Code: "unauthenticated", Message: "Please sign in."}
	// errMFAPending has its own code so the dashboard can send someone who
	// reloads between the password and the code back to the code step, not
	// the password (issue 33). It stays a 401: nothing is signed in yet.
	errMFAPending = &Error{Status: 401, Code: "mfa_pending",
		Message: "Enter the 6-digit code from your authenticator app to finish signing in."}
	errBadLogin = &Error{Status: 401, Code: "unauthenticated",
		Message: "That email and password don't match. Check for typos, or ask your workspace owner to reset access."}
	errRateLimited = &Error{Status: 429, Code: "rate_limited", Message: "Too many attempts. Wait 15 minutes, then try again."}
	errContentType = &Error{Status: 415, Code: "unsupported_media_type", Message: "Send changes as JSON, with the header Content-Type: application/json, even when there is no body."}
	errInternal    = &Error{Status: 500, Code: "internal", Message: "Something went wrong on the control server. It has been logged."}
)

func invalid(msg string) *Error { return &Error{Status: 422, Code: "invalid", Message: msg} }

// toAPIError maps known errors to API errors; it returns nil for unknown ones.
func toAPIError(err error) *Error {
	var ae *Error
	switch {
	case errors.As(err, &ae):
		return ae
	case errors.As(err, new(*deploys.ImageMissingError)):
		var me *deploys.ImageMissingError
		errors.As(err, &me)
		return &Error{Status: http.StatusConflict, Code: "image_missing", Message: me.Error(),
			Fields: map[string]any{"choices": me.Choices, "copyFrom": me.CopyFrom}}
	case errors.As(err, new(*deploys.RunningError)):
		// Another deploy of the same parts is under way (#1341): not a
		// malformed request, so not 422. Checked before InvalidError, which
		// it unwraps to.
		var re *deploys.RunningError
		errors.As(err, &re)
		return &Error{Status: http.StatusConflict, Code: "deploy_running", Message: re.Error(),
			Fields: map[string]any{"deploymentId": re.DeploymentID}}
	case errors.As(err, new(*filesvc.RefusedError)):
		// A Files step the helper would not take (#1234): the tab asks
		// Replace, offers Reload, or says there is no room.
		var re *filesvc.RefusedError
		errors.As(err, &re)
		status := http.StatusConflict
		if re.Code == proto.FilesNoRoom {
			status = http.StatusInsufficientStorage
		}
		return &Error{Status: status, Code: "files_" + re.Code, Message: re.Message}
	case errors.Is(err, auth.ErrBusy):
		// Every password-hashing slot is taken (#45): a retry soon works.
		return &Error{Status: http.StatusServiceUnavailable, Code: "busy", Message: err.Error()}
	case errors.As(err, new(*actions.InvalidError)):
		var ie *actions.InvalidError
		errors.As(err, &ie)
		return invalid(ie.Message)
	case errors.Is(err, tenancy.ErrNotFound), errors.Is(err, tenancy.ErrNotMember), errors.Is(err, servers.ErrNotFound),
		errors.Is(err, projects.ErrNotFound):
		return errNotFound
	case errors.As(err, new(interface{ ForbiddenMessage() string })):
		// A refusal that says what it refuses (a secret file, #815).
		var fm interface{ ForbiddenMessage() string }
		errors.As(err, &fm)
		return &Error{Status: 403, Code: "forbidden", Message: fm.ForbiddenMessage()}
	case errors.Is(err, actions.ErrForbidden):
		return errForbidden
	case errors.Is(err, actions.ErrNeedsApproval):
		return &Error{Status: 409, Code: "needs_approval", Message: "This needs a person's approval first. It is waiting in Approvals."}
	case errors.Is(err, actions.ErrUnknownAction):
		return errNotFound
	case errors.Is(err, auth.ErrNoSession):
		return errUnauthenticated
	case errors.Is(err, auth.ErrSetupDone):
		return &Error{Status: 409, Code: "setup_done", Message: err.Error()}
	case errors.Is(err, auth.ErrSetupToken):
		return &Error{Status: 403, Code: "forbidden", Message: err.Error()}
	case errors.Is(err, actions.ErrInvalidInput):
		return invalid("Some of the details sent were not in the expected format.")
	case errors.Is(err, auth.ErrPasswordTooShort), errors.Is(err, auth.ErrBadCode),
		errors.Is(err, tenancy.ErrInviteInvalid), errors.Is(err, tenancy.ErrEmailTaken), errors.Is(err, auth.ErrInvalidEmail):
		return invalid(err.Error())
	case errors.Is(err, tenancy.ErrAlreadyMember):
		return invalid("You are already a member of this workspace. Sign in to open it.")
	case errors.Is(err, tenancy.ErrLastOwner), errors.Is(err, tenancy.ErrLastInstanceAdmin), errors.Is(err, tenancy.ErrResetLinkInvalid):
		return invalid(err.Error())
	case errors.Is(err, tenancy.ErrPasswordRequired):
		return invalid("Choose a password of at least 12 characters to create your account.")
	}
	return nil
}

// WriteError writes err as JSON. Unknown errors are logged with a request id
// and returned as a generic "internal" error with no detail.
func WriteError(w http.ResponseWriter, err error, logf func(string, ...any)) {
	ae := toAPIError(err)
	if ae == nil {
		b := make([]byte, 4)
		_, _ = rand.Read(b)
		id := hex.EncodeToString(b)
		if logf != nil {
			logf("request %s: internal error: %v", id, err)
		}
		w.Header().Set("X-Request-Id", id)
		ae = errInternal
	}
	body := map[string]any{"code": ae.Code, "message": ae.Message}
	if ae.Detail != "" {
		body["detail"] = ae.Detail
	}
	for k, v := range ae.Fields {
		body[k] = v
	}
	writeJSON(w, ae.Status, map[string]any{"error": body})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
