package mcp

// Signing in with an MCP key, checked on every HTTP request and again on
// every tool call: MCP on for the installation, the key valid and of scope
// mcp, MCP on in its workspace, its person still a member (with their role
// now), and the per-key rate limit.

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/airequests"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
)

// Defaults for Deps.
const (
	DefaultPerMinute = 60
	DefaultMaxAnswer = 20 << 10
)

// Deps are what the endpoint needs.
type Deps struct {
	Pool     *pgxpool.Pool
	Registry *actions.Registry
	Store    *tenancy.Store
	Now      func() time.Time
	Logf     func(string, ...any)
	// PerMinute is the calls a key may make a minute (DefaultPerMinute when 0).
	PerMinute int
	// MaxAnswer is the longest answer in bytes (DefaultMaxAnswer when 0).
	MaxAnswer int
	// SessionIdle closes a session after this long without a request
	// (DefaultSessionIdle when 0).
	SessionIdle time.Duration

	// Requests lets an AI ask for changes (#2452); nil: every client only looks.
	Requests *airequests.Deps
	// Metadata is where a client learns how to sign in with the browser; ""
	// when it cannot.
	Metadata func() string

	mu      sync.Mutex
	calls   map[uuid.UUID][]time.Time
	limited map[uuid.UUID]time.Time // when each key's limit refusal was last logged
}

// DefaultSessionIdle is how long an unused session is kept.
const DefaultSessionIdle = 30 * time.Minute

func (d *Deps) sessionIdle() time.Duration {
	if d.SessionIdle > 0 {
		return d.SessionIdle
	}
	return DefaultSessionIdle
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// refusal is a reason a call is refused, with its HTTP status.
type refusal struct {
	status int
	msg    string
}

func (r *refusal) Error() string { return r.msg }

var (
	errNoKey     = &refusal{http.StatusUnauthorized, "Sign in, or send a key as a bearer token. Stackstead shows how under AI, Connect."}
	errBadKey    = &refusal{http.StatusUnauthorized, "This key or sign-in is not valid: it may have been disconnected or have ended."}
	errPlatform  = &refusal{http.StatusForbidden, "MCP is off for this Stackstead installation."}
	errWorkspace = &refusal{http.StatusForbidden, "MCP is off in this workspace; ask an owner."}
	errGone      = &refusal{http.StatusUnauthorized, "The person this key belongs to is no longer in the workspace."}
	errTooMany   = &refusal{http.StatusTooManyRequests, "Too many calls: wait a minute."}
)

// caller is who a request comes from, checked now.
type caller struct {
	token tokens.Token
	call  actions.Call
}

// resolve checks a request's key and builds the call its tools run as.
func (d *Deps) resolve(ctx context.Context, h http.Header) (caller, error) {
	raw, ok := strings.CutPrefix(h.Get("Authorization"), "Bearer ")
	if !ok || strings.TrimSpace(raw) == "" {
		return caller{}, errNoKey
	}
	on, err := InstallationOn(ctx, d.Pool)
	if err != nil {
		return caller{}, err
	}
	if !on {
		return caller{}, errPlatform
	}
	t, err := tokens.Lookup(ctx, d.Pool, strings.TrimSpace(raw))
	if err != nil || t.Scope != tokens.ScopeMCP {
		return caller{}, errBadKey
	}
	if on, err := WorkspaceOn(ctx, d.Pool, t.WorkspaceID); err != nil {
		return caller{}, err
	} else if !on {
		return caller{}, errWorkspace
	}
	role, _, err := d.Store.MemberRole(ctx, d.Pool, t.WorkspaceID, t.UserID)
	if err != nil {
		return caller{}, errGone
	}
	label := "MCP key " + t.Name
	if u, err := d.Store.UserByID(ctx, t.UserID); err == nil {
		label = u.Email
	}
	return caller{token: t, call: actions.Call{
		Actor:       actions.Actor{Kind: actions.ActorMCP, UserID: t.UserID, Label: label, Role: role},
		WorkspaceID: t.WorkspaceID,
		Scope:       &actions.Scope{AllProjects: t.AllProjects, Projects: t.ProjectIDs, Logs: t.Logs},
	}}, nil
}

// logRefused writes a refused tool call to the call log when the key names
// a workspace, even a revoked or ended key. A request with no key, or a key
// that is not an MCP key, is not logged: there is no workspace to log it in.
func (d *Deps) logRefused(ctx context.Context, h http.Header, client, tool string, why error) {
	raw, ok := strings.CutPrefix(h.Get("Authorization"), "Bearer ")
	if !ok || tool == "" {
		return
	}
	t, err := tokens.Identify(ctx, d.Pool, strings.TrimSpace(raw))
	if err != nil || t.Scope != tokens.ScopeMCP {
		return
	}
	tok, user := t.ID, t.UserID
	id, err := Record(ctx, d.Pool, Entry{WorkspaceID: t.WorkspaceID, TokenID: &tok, UserID: &user, Client: client, Tool: tool})
	if err == nil {
		err = Finish(ctx, d.Pool, id, Refused, why.Error(), 0)
	}
	if err != nil && d.Logf != nil {
		d.Logf("mcp: could not log a refused call: %v", err)
	}
}

// firstLimitThisMinute reports whether this is a key's first call refused
// for the rate limit in a minute: only that one is logged, so a client
// looping past the limit does not write a row per call.
func (d *Deps) firstLimitThisMinute(key uuid.UUID) bool {
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.limited == nil {
		d.limited = map[uuid.UUID]time.Time{}
	}
	if at, ok := d.limited[key]; ok && now.Sub(at) < time.Minute {
		return false
	}
	for k, at := range d.limited {
		if now.Sub(at) >= time.Minute {
			delete(d.limited, k)
		}
	}
	d.limited[key] = now
	return true
}

// allow takes one call from a key's minute.
func (d *Deps) allow(key uuid.UUID) bool {
	limit := d.PerMinute
	if limit <= 0 {
		limit = DefaultPerMinute
	}
	now := d.now()
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.calls == nil {
		d.calls = map[uuid.UUID][]time.Time{}
	}
	kept := d.calls[key][:0]
	for _, at := range d.calls[key] {
		if now.Sub(at) < time.Minute {
			kept = append(kept, at)
		}
	}
	if len(kept) >= limit {
		d.calls[key] = kept
		return false
	}
	d.calls[key] = append(kept, now)
	return true
}

// writeRefusal answers an HTTP request with a refusal.
func (d *Deps) writeRefusal(w http.ResponseWriter, err error) {
	var r *refusal
	if !errors.As(err, &r) {
		r = &refusal{http.StatusInternalServerError, "Something went wrong on the control server."}
	}
	if r.status == http.StatusUnauthorized && d.Metadata != nil {
		// Where to sign in with the browser (RFC 9728).
		w.Header().Set("WWW-Authenticate", `Bearer resource_metadata="`+d.Metadata()+`"`)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(r.status)
	_, _ = w.Write([]byte(`{"error":{"message":` + quote(r.msg) + `}}`))
}

func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
