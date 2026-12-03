// The assistant in the dashboard (Phase 7, second part): a question is
// POSTed and its answer read as a stream from the same request (design
// 12.2), so closing the tab stops it; each person's conversations are
// theirs alone; every member reads the settings (never the key) and owners
// and admins change them through the action.
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func (s *server) mountAssistant(h func(string, http.HandlerFunc)) {
	ws := func(fn http.HandlerFunc) http.HandlerFunc { return s.requireAuth(s.requireWorkspace(fn)) }
	base := "/api/v1/workspaces/{ws}/assistant"
	h("GET "+base+"/settings", ws(s.assistantSettings))
	h("PUT "+base+"/settings", ws(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "workspace.set_assistant", 200, nil)
		// A raised cap ends "Assistant paused" now, not at the next question.
		// (A refused save wrote nothing, and checking again is harmless.)
		if s.Assistant != nil {
			_ = assistant.CheckCap(context.WithoutCancel(r.Context()), s.Pool, workspaceFrom(r), s.Now(), s.Assistant.Notifier)
		}
	}))
	h("PUT /api/v1/platform/assistant", s.requireSession(false, s.requireInstanceAdmin(func(w http.ResponseWriter, r *http.Request) {
		s.runWithPath(w, r, "platform.set_assistant", 200, nil)
	})))
	if s.Assistant == nil {
		return
	}
	h("POST "+base+"/ask", ws(s.assistantAsk))
	h("GET "+base+"/conversations", ws(s.assistantConversations))
	h("GET "+base+"/conversations/{id}", ws(s.assistantConversation))
	h("DELETE "+base+"/conversations/{id}", ws(s.assistantDeleteConversation))
	h("PUT "+base+"/conversations/{id}/proposals/{call}", ws(s.assistantProposalState))
}

func (s *server) assistantSettings(w http.ResponseWriter, r *http.Request) {
	ctx, wsID := r.Context(), workspaceFrom(r)
	st, err := assistant.LoadSettings(ctx, s.Pool, wsID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	spent, allKnown, err := assistant.MonthSpend(ctx, s.Pool, wsID, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"on": st.On, "provider": st.Provider, "model": st.Model, "capCents": st.CapCents,
		"keySet": st.KeySet, "installationOn": st.InstallationOn, "spentMicros": spent, "allKnown": allKnown,
		"models": assistant.Models, "canChange": actorFrom(r).Role.AtLeast(tenancy.RoleAdmin)})
}

// assistantError maps a refusal before an answer starts.
func assistantError(err error) error {
	conflict := func(code string) *Error { return &Error{Status: http.StatusConflict, Code: code, Message: err.Error()} }
	switch {
	case errors.Is(err, assistant.ErrNoConversation):
		return errNotFound
	case errors.Is(err, assistant.ErrBadContext), errors.Is(err, assistant.ErrEmptyQuestion), errors.Is(err, assistant.ErrLongQuestion):
		return invalid(err.Error())
	case errors.Is(err, assistant.ErrTooMany):
		return &Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: err.Error()}
	case errors.Is(err, assistant.ErrBusy):
		return conflict("assistant_busy")
	case errors.Is(err, assistant.ErrProposalChanged):
		return conflict("proposal_changed")
	case errors.Is(err, assistant.ErrPaused):
		return conflict("assistant_paused")
	case errors.Is(err, assistant.ErrNotSetUp), errors.Is(err, assistant.ErrOff):
		return conflict("assistant_off")
	}
	return err
}

// assistantPing is how often an answer stream that is quiet gets a comment.
var assistantPing = 15 * time.Second

func (s *server) assistantAsk(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ConversationID *uuid.UUID      `json:"conversationId"`
		Question       string          `json:"question"`
		Context        json.RawMessage `json:"context"`
	}
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	pc, err := assistant.DecodeContext(in.Context)
	if err != nil {
		WriteError(w, assistantError(err), s.Logf)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		WriteError(w, errInternal, s.Logf)
		return
	}
	// The runner emits from this request's goroutine, the keep-alive from
	// another, so writes take turns.
	var mu sync.Mutex
	started := false
	emit := func(ev assistant.StreamEvent) {
		mu.Lock()
		defer mu.Unlock()
		if !started {
			started = true
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Accel-Buffering", "no")
			w.WriteHeader(http.StatusOK)
		}
		b, _ := json.Marshal(ev)
		_, _ = fmt.Fprintf(w, "data: %s\n\n", b)
		fl.Flush()
	}
	// A long thinking turn writes nothing for a while, and a proxy's idle
	// timeout (Cloudflare's is 100 s) would cut it: a comment every 15 s.
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(assistantPing)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-r.Context().Done():
				return
			case <-t.C:
				mu.Lock()
				if started {
					_, _ = fmt.Fprint(w, ": ping\n\n")
					fl.Flush()
				}
				mu.Unlock()
			}
		}
	}()
	_, err = s.Assistant.Ask(r.Context(), actorFrom(r), workspaceFrom(r), in.ConversationID, in.Question, pc, emit)
	mu.Lock()
	wrote := started
	mu.Unlock()
	if err != nil && !wrote {
		WriteError(w, assistantError(err), s.Logf)
	}
}

type conversationRow struct {
	ID     uuid.UUID `json:"id"`
	Title  string    `json:"title"`
	LastAt time.Time `json:"lastAt"`
}

func (s *server) assistantConversations(w http.ResponseWriter, r *http.Request) {
	rows, err := s.Pool.Query(r.Context(), `select id, title, last_at from assistant_conversations
		where workspace_id = $1 and user_id = $2 order by last_at desc limit 50`, workspaceFrom(r), actorFrom(r).UserID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	list, err := pgx.CollectRows(rows, pgx.RowToStructByPos[conversationRow])
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"conversations": list})
}

// ownConversation reads the {id} that is the person's own conversation.
func (s *server) ownConversation(w http.ResponseWriter, r *http.Request) (conversationRow, bool) {
	var c conversationRow
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return c, false
	}
	err = s.Pool.QueryRow(r.Context(), `select id, title, last_at from assistant_conversations where id = $1 and workspace_id = $2 and user_id = $3`,
		id, workspaceFrom(r), actorFrom(r).UserID).Scan(&c.ID, &c.Title, &c.LastAt)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		WriteError(w, errNotFound, s.Logf)
		return c, false
	case err != nil:
		WriteError(w, err, s.Logf)
		return c, false
	}
	return c, true
}

func (s *server) assistantConversation(w http.ResponseWriter, r *http.Request) {
	c, ok := s.ownConversation(w, r)
	if !ok {
		return
	}
	msgs, err := assistant.LoadMessages(r.Context(), s.Pool, c.ID)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// The provider's own shape holds the model's thinking, which the dock
	// does not show.
	for i := range msgs {
		msgs[i].Raw = nil
	}
	writeJSON(w, 200, map[string]any{"id": c.ID, "title": c.Title, "lastAt": c.LastAt, "messages": msgs})
}

func (s *server) assistantDeleteConversation(w http.ResponseWriter, r *http.Request) {
	c, ok := s.ownConversation(w, r)
	if !ok {
		return
	}
	if _, err := s.Pool.Exec(r.Context(), `delete from assistant_conversations where id = $1`, c.ID); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": true})
}

// assistantProposalState records what became of a suggested change in the
// person's own conversation: applied or turned down, once. It changes nothing
// else; applying is the person's own call to the settings actions.
func (s *server) assistantProposalState(w http.ResponseWriter, r *http.Request) {
	c, ok := s.ownConversation(w, r)
	if !ok {
		return
	}
	var in struct{ From, To string }
	if err := decode(r, &in); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	switch err := assistant.SetProposalState(r.Context(), s.Pool, c.ID, r.PathValue("call"), in.From, in.To); {
	case err != nil:
		WriteError(w, assistantError(err), s.Logf)
	default:
		writeJSON(w, 200, map[string]any{"state": in.To})
	}
}
