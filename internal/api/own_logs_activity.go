// Activity for Stackstead's own logs (#880 follow-up): who read or downloaded
// the control server's log or a server's helper log, and when. Reading is
// recorded here, on the control server, once a read has been answered;
// Live asks every few seconds, so it is recorded once an hour for each person
// and log. A download is made in the browser from lines already read, so the
// dashboard says when it saves one and every download is recorded: what it
// reports is what is recorded, while the reads are recorded by the control
// server whatever asks. Both are records of access, not changes, so they are
// written straight to Activity (AGENTS.md, one write path, exempt) rather than
// as actions with a risk and a role of their own; the read itself is checked
// by the route that answers it.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// logReadEvery is how often one person's reading of one log is recorded.
const logReadEvery = time.Hour

// logDownloadMax is the most lines a download may say it holds: far more
// than the page loads.
const logDownloadMax = 100_000

// logRecordWait is how long recording a read may hold the answer up.
const logRecordWait = 3 * time.Second

var logReads = struct {
	mu   sync.Mutex
	last map[string]time.Time
}{last: map[string]time.Time{}}

// ownLogEntry is an Activity entry by the request's actor about one log.
func ownLogEntry(r *http.Request, ws *uuid.UUID, action, targetKind, targetID, summary string) activity.Entry {
	a := actorFrom(r)
	e := activity.Entry{WorkspaceID: ws, ActorKind: string(a.Kind), ActorLabel: a.Label, Action: action,
		TargetKind: targetKind, TargetID: targetID, Summary: summary}
	if a.UserID != uuid.Nil {
		id := a.UserID
		e.ActorID = &id
	}
	return e
}

// recordLogRead records e unless the same person's reading of the same log
// was recorded within logReadEvery. A failure is logged, never shown: the
// lines were already answered.
func (s *server) recordLogRead(ctx context.Context, e activity.Entry) {
	key := fmt.Sprintf("%p|%v|%s|%s|%s", s.Pool, e.ActorID, e.ActorLabel, e.Action, e.TargetID)
	now := s.Now()
	logReads.mu.Lock()
	if at, ok := logReads.last[key]; ok && now.Sub(at) < logReadEvery {
		logReads.mu.Unlock()
		return
	}
	logReads.last[key] = now
	if len(logReads.last) > 10_000 {
		for k, at := range logReads.last {
			if now.Sub(at) >= logReadEvery {
				delete(logReads.last, k)
			}
		}
		// Still full within the hour: start again, at worst recording a read twice.
		if len(logReads.last) > 10_000 {
			logReads.last = map[string]time.Time{key: now}
		}
	}
	logReads.mu.Unlock()
	ictx, cancel := context.WithTimeout(context.WithoutCancel(ctx), logRecordWait)
	defer cancel()
	if err := activity.Insert(ictx, s.Pool, e); err != nil {
		// Tried again a minute later, not on every Live poll.
		logReads.mu.Lock()
		logReads.last[key] = now.Add(time.Minute - logReadEvery)
		logReads.mu.Unlock()
		s.Logf("own logs: could not record a read in Activity: %v", err)
	}
}

// downloadedWords reads a download's report: its format (log or csv) and how
// many lines it held, as "120 lines … as .csv"; ok is false once an error is written.
func (s *server) downloadedWords(w http.ResponseWriter, r *http.Request) (lines int, format string, ok bool) {
	var in struct {
		Format string `json:"format"`
		Lines  int    `json:"lines"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || (in.Format != "log" && in.Format != "csv") || in.Lines < 1 || in.Lines > logDownloadMax {
		WriteError(w, invalid("The download was not recorded in Activity: it did not say its format (log or csv) or how many lines it held. The file itself was saved."), s.Logf)
		return 0, "", false
	}
	return in.Lines, in.Format, true
}

func lineWords(n int) string {
	if n == 1 {
		return "1 line"
	}
	return fmt.Sprintf("%d lines", n)
}

// controlLogDownloaded records a download of the control server's log.
func (s *server) controlLogDownloaded(w http.ResponseWriter, r *http.Request) {
	n, f, ok := s.downloadedWords(w, r)
	if !ok {
		return
	}
	e := ownLogEntry(r, nil, "log.control.download", "control", "control",
		"Downloaded "+lineWords(n)+" of the control server's log as ."+f)
	if err := activity.Insert(r.Context(), s.Pool, e); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// helperLogDownloaded records a download of a server's helper log, for its
// workspace's admins and owners (who may read it).
func (s *server) helperLogDownloaded(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleAdmin) {
		WriteError(w, errHelperLogRole, s.Logf)
		return
	}
	x, ok := s.pathServer(w, r)
	if !ok {
		return
	}
	n, f, ok := s.downloadedWords(w, r)
	if !ok {
		return
	}
	ws := x.WorkspaceID
	e := ownLogEntry(r, &ws, "log.helper.download", "server", x.ID.String(),
		"Downloaded "+lineWords(n)+" of "+x.Name+"'s helper log as ."+f)
	if err := activity.Insert(r.Context(), s.Pool, e); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}
