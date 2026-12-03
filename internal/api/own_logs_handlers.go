// Stackstead's own logs in the dashboard (#880): the control server's log,
// for instance admins, and each server's helper log, for the workspace's
// admins, so neither needs SSH and journalctl. Both are searched like an
// app's kept output (same query, same pages) and every line is masked here
// before it is answered: the control server's with every service's secrets
// and its own, a helper's with the secrets of every service on its server.
package api

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logs"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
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

// controlLogCleaner hides every service's secrets and the control server's own.
func (s *server) controlLogCleaner(r *http.Request) (func(string) string, error) {
	return variables.InstanceCleaner(r.Context(), s.Pool, s.Box, s.OwnSecrets...)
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
	clean, err := variables.ServerCleaner(r.Context(), s.Pool, s.Box, x.WorkspaceID, x.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	page, err := logs.Search(r.Context(), s.LogJobs, x.ID, kind, q, clean)
	var je *logs.JobError
	switch {
	case errors.As(err, &je) && strings.Contains(je.Message, helperUnknownStep):
		WriteError(w, errHelperTooOld, s.Logf)
		return
	case errors.As(err, &je):
		WriteError(w, invalid(je.Message), s.Logf)
		return
	case err != nil:
		WriteError(w, errHelperOffline, s.Logf)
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
