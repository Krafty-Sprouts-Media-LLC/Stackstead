// Stackstead's own logs in the dashboard (#880): the control server's log,
// for instance admins, and each server's helper log, for the workspace's
// admins, so neither needs SSH and journalctl. Both are searched like an
// app's kept output (same query, same pages) and every line is masked here
// before it is answered: the control server's with every service's secrets
// and its own, a helper's with the secrets of every service in its
// workspace (it may have run any of them). Built cleaners are reused for a
// few seconds, as Live asks often.
package api

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logs"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ownLogBuckets is how many slices the chart above the lines counts.
const ownLogBuckets = 30

var (
	errNoOwnLog       = &Error{Status: 503, Code: "unavailable", Message: "This control server keeps no log of its own, so there is nothing to show. It is kept from Stackstead 1.6.1 on, once it restarts."}
	errHelperLogRole  = &Error{Status: 403, Code: "forbidden", Message: "Only admins and owners can read a server's helper log. Ask an owner to make you an admin."}
	errHelperOffline  = &Error{Status: 503, Code: "unavailable", Message: "This server's helper is not connected, so its log cannot be read right now. Nothing is lost: it keeps its log on the server for 14 days."}
	errHelperTooOld   = invalid("This server's helper is older than Stackstead 1.6.1, so it keeps no log of its own yet. Update the helper on the server's Settings, Updates; its log starts then.")
	helperUnknownStep = "does not know the step"
	helperNoDocker    = "Docker is not available"
)

func (s *server) mountOwnLogs(h func(string, http.HandlerFunc)) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(fn)) }
	h("GET /api/v1/admin/control/logs", admin(s.searchControlLog))
	h("GET /api/v1/admin/control/logs/around", admin(s.controlLogAround))
	if s.LogJobs != nil && s.Servers != nil {
		ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
		h("GET /api/v1/workspaces/{ws}/servers/{id}/logs", ws(s.searchHelperLog))
		h("GET /api/v1/workspaces/{ws}/servers/{id}/logs/around", ws(s.helperLogAround))
	}
}

// ownLogQuery reads a search's range, text, levels and cursor, as an app's
// log search takes them; ok is false once an error is written.
func (s *server) ownLogQuery(w http.ResponseWriter, v url.Values) (proto.LogQuery, bool) {
	from, err1 := time.Parse(time.RFC3339, v.Get("from"))
	to, err2 := time.Parse(time.RFC3339, v.Get("to"))
	if err1 != nil || err2 != nil || !from.Before(to) {
		WriteError(w, errNoLogRange, s.Logf)
		return proto.LogQuery{}, false
	}
	level, minLevel, ok := logLevels(w, v, s.Logf)
	if !ok {
		return proto.LogQuery{}, false
	}
	q := proto.LogQuery{ServiceID: "own", From: from, To: to, Text: v.Get("q"), Level: level, MinLevel: minLevel, Cursor: v.Get("cursor")}
	// The chart is asked for on the first page only.
	if q.Cursor == "" && v.Get("buckets") != "0" {
		q.Buckets = ownLogBuckets
	}
	if n, err := strconv.Atoi(v.Get("limit")); err == nil && n > 0 {
		q.Limit = n
	}
	return q, true
}

// cleanPage masks every line of p with clean, into new lines.
func cleanPage(p proto.LogPage, clean func(string) string) proto.LogPage {
	lines := make([]proto.LogLine, len(p.Lines))
	for i, l := range p.Lines {
		l.Text = clean(l.Text)
		lines[i] = l
	}
	p.Lines = lines
	if p.Buckets == nil {
		p.Buckets = []proto.LogBucket{}
	}
	return p
}

// cleanerTTL is how long a built cleaner is reused: Live asks every 4
// seconds, and building one decrypts every secret it hides. A secret set in
// the last few seconds may be missed for that long; the line is still
// masked for every shape of secret.
const cleanerTTL = 5 * time.Second

// ownCleaners keeps built cleaners briefly, by database and whose log
// they mask. Each key builds on its own: a slow build for one workspace does
// not hold up another's search (#1259).
type ownCleaners struct {
	mu   sync.Mutex
	byOf map[string]*ownCleaner
}

type ownCleaner struct {
	mu sync.Mutex // one build at a time for this key
	fn func(string) string
	at time.Time
}

var cleaners = &ownCleaners{byOf: map[string]*ownCleaner{}}

// get returns the cleaner for key, building it with build when it is older
// than cleanerTTL.
func (c *ownCleaners) get(key string, now time.Time, build func() (func(string) string, error)) (func(string) string, error) {
	c.mu.Lock()
	for k, x := range c.byOf { // drop the stale ones nobody is building
		if x.mu.TryLock() {
			if now.Sub(x.at) >= cleanerTTL {
				delete(c.byOf, k)
			}
			x.mu.Unlock()
		}
	}
	x, ok := c.byOf[key]
	if !ok {
		x = &ownCleaner{}
		c.byOf[key] = x
	}
	c.mu.Unlock()

	x.mu.Lock()
	defer x.mu.Unlock()
	if x.fn != nil && now.Sub(x.at) < cleanerTTL {
		return x.fn, nil
	}
	fn, err := build()
	if err != nil {
		return nil, err
	}
	// Fresh from when it was built, not from when it was asked for.
	x.fn, x.at = fn, time.Now()
	return fn, nil
}

// controlLogCleaner hides every service's secrets and the control server's own.
func (s *server) controlLogCleaner(r *http.Request) (func(string) string, error) {
	return cleaners.get(fmt.Sprintf("%p|control", s.Pool), time.Now(), func() (func(string) string, error) {
		own, values, err := s.controlSecrets(r.Context())
		if err != nil {
			return nil, err
		}
		return variables.InstanceCleaner(r.Context(), s.Pool, s.Box, own, values...)
	})
}

func (s *server) searchControlLog(w http.ResponseWriter, r *http.Request) {
	if s.OwnLog == nil {
		WriteError(w, errNoOwnLog, s.Logf)
		return
	}
	q, ok := s.ownLogQuery(w, r.URL.Query())
	if !ok {
		return
	}
	s.answerControlLog(w, r, func() (proto.LogPage, error) { return s.OwnLog.Search(r.Context(), q) })
}

func (s *server) controlLogAround(w http.ResponseWriter, r *http.Request) {
	if s.OwnLog == nil {
		WriteError(w, errNoOwnLog, s.Logf)
		return
	}
	s.answerControlLog(w, r, func() (proto.LogPage, error) { return s.OwnLog.Around(r.Context(), r.URL.Query().Get("cursor")) })
}

// answerControlLog masks first: a cleaner that cannot load the secrets
// refuses, and no line leaves.
func (s *server) answerControlLog(w http.ResponseWriter, r *http.Request, read func() (proto.LogPage, error)) {
	clean, err := s.controlLogCleaner(r)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	page, err := read()
	if err != nil {
		WriteError(w, invalid(err.Error()), s.Logf)
		return
	}
	writeJSON(w, 200, cleanPage(page, clean))
}

// helperLog checks the role and the server, then runs kind on its helper
// and answers the page, masked with the secrets of everything on it.
func (s *server) helperLog(w http.ResponseWriter, r *http.Request, kind proto.JobKind, q proto.LogQuery) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleAdmin) {
		WriteError(w, errHelperLogRole, s.Logf)
		return
	}
	x, ok := s.pathServer(w, r)
	if !ok {
		return
	}
	clean, err := cleaners.get(fmt.Sprintf("%p|%s", s.Pool, x.WorkspaceID), time.Now(), func() (func(string) string, error) {
		return variables.WorkspaceCleaner(r.Context(), s.Pool, s.Box, x.WorkspaceID)
	})
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	page, err := logs.Search(r.Context(), s.LogJobs, x.ID, kind, q, clean)
	var je *logs.JobError
	switch {
	// An older helper does not know the step; one without Docker says
	// so instead, as a current one never does for these jobs.
	case errors.As(err, &je) && (strings.Contains(je.Message, helperUnknownStep) || strings.Contains(je.Message, helperNoDocker)):
		WriteError(w, errHelperTooOld, s.Logf)
		return
	case errors.As(err, &je):
		WriteError(w, invalid(je.Message), s.Logf)
		return
	case err != nil:
		WriteError(w, errHelperOffline, s.Logf)
		return
	}
	// A helper of 1.6.1's first builds kept its log where the control
	// server's was, so its page could hold the control server's lines: it
	// shows nothing until it is updated (#1259).
	if page.Writer != logkeep.Helper.Service {
		WriteError(w, errHelperTooOld, s.Logf)
		return
	}
	writeJSON(w, 200, cleanPage(page, func(t string) string { return t }))
}

func (s *server) searchHelperLog(w http.ResponseWriter, r *http.Request) {
	q, ok := s.ownLogQuery(w, r.URL.Query())
	if !ok {
		return
	}
	s.helperLog(w, r, proto.JobOwnLogSearch, q)
}

func (s *server) helperLogAround(w http.ResponseWriter, r *http.Request) {
	s.helperLog(w, r, proto.JobOwnLogAround, proto.LogQuery{ServiceID: "own", Around: r.URL.Query().Get("cursor")})
}

// controlSecrets is every secret the control server holds, opened, so its
// own log never shows one (#1259): the ones it is started with (its
// database password, its master key), every backup storage's key and the
// platform backup key, every connection's token, every alert channel's and
// mail service's secret, the release source's key, its CA key, the GitHub
// app's keys, every move's keys and copied databases' passwords, every API
// token's webhook secret, every assistant key, every database user's
// password, every DNS-01 certificate's key and every person's two-step
// secret (#1273 review).
//
// own are the ones it is started with, hidden however short; values are the
// rest, which workspaces may set.
func (s *server) controlSecrets(ctx context.Context) (own, values []string, err error) {
	for _, v := range s.OwnSecrets {
		own = append(own, secrets.Forms([]byte(v))...)
	}
	for _, of := range []func(context.Context, secrets.Querier, *secrets.Box) ([]string, error){
		backups.SecretValues, integrations.SecretValues, notify.SecretValues, update.SecretValues, pki.SecretValues,
		github.SecretValues, importer.SecretValues, tokens.SecretValues, assistant.SecretValues, databases.SecretValues,
		domains.SecretValues, auth.SecretValues,
	} {
		v, err := of(ctx, s.Pool, s.Box)
		if err != nil {
			return nil, nil, err
		}
		values = append(values, v...)
	}
	return own, values, nil
}
