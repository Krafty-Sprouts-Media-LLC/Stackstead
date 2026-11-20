package assistant

// Conversations and their messages (design section 9): stored per person,
// shown only to that person, deleted 90 days after their last message.
// Follow-ups send the earlier messages back; past about 60 KB the oldest
// tool results are replaced by their receipts (section 12.9).

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// KeepConversations is how long a conversation is kept after its last message.
const KeepConversations = 90 * 24 * time.Hour

// HistoryLimit is about how much of a conversation goes back to the model.
const HistoryLimit = 60 << 10

// ErrNoConversation is a conversation that is not this person's.
var ErrNoConversation error = sentence("That conversation was not found. Start a new one.")

// openConversation returns the person's conversation and its messages, or
// a new conversation titled by the question.
func openConversation(ctx context.Context, q db.Querier, ws, user uuid.UUID, id *uuid.UUID, question string, now time.Time) (uuid.UUID, []Message, error) {
	if id == nil {
		title := []rune(question)
		if len(title) > 80 {
			title = append(title[:79], '…')
		}
		nid := uuid.Must(uuid.NewV7())
		_, err := q.Exec(ctx, `insert into assistant_conversations (id, workspace_id, user_id, title, created_at, last_at)
			values ($1, $2, $3, $4, $5, $5)`, nid, ws, user, string(title), now)
		return nid, nil, err
	}
	var found bool
	if err := q.QueryRow(ctx, `select exists (select 1 from assistant_conversations where id = $1 and workspace_id = $2 and user_id = $3)`,
		*id, ws, user).Scan(&found); err != nil {
		return uuid.Nil, nil, err
	}
	if !found {
		return uuid.Nil, nil, ErrNoConversation
	}
	msgs, err := LoadMessages(ctx, q, *id)
	return *id, msgs, err
}

// LoadMessages is a conversation's messages, oldest first.
func LoadMessages(ctx context.Context, q db.Querier, conv uuid.UUID) ([]Message, error) {
	rows, err := q.Query(ctx, `select content from assistant_messages where conversation_id = $1 order by at, id`, conv)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Message, error) {
		var raw []byte
		var m Message
		if err := r.Scan(&raw); err != nil {
			return m, err
		}
		return m, json.Unmarshal(raw, &m)
	})
}

// saveMessage stores one message and moves the conversation's last time.
func saveMessage(ctx context.Context, q db.Querier, conv uuid.UUID, m Message, now time.Time) error {
	role := m.Role
	if len(m.ToolResults) > 0 {
		role = "tool"
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `insert into assistant_messages (id, conversation_id, at, role, content) values ($1, $2, $3, $4, $5)`,
		uuid.Must(uuid.NewV7()), conv, now, role, raw); err != nil {
		return err
	}
	_, err = q.Exec(ctx, `update assistant_conversations set last_at = $2 where id = $1`, conv, now)
	return err
}

// Prune deletes conversations whose last message is older than 90 days.
func Prune(ctx context.Context, q db.Querier, now time.Time) error {
	_, err := q.Exec(ctx, `delete from assistant_conversations where last_at < $1`, now.Add(-KeepConversations))
	return err
}

// size is about how much a message sends.
func size(m Message) int {
	n := len(m.Text) + len(m.Raw)
	for _, r := range m.ToolResults {
		n += len(r.Content)
	}
	for _, c := range m.ToolCalls {
		n += len(c.Input)
	}
	return n
}

// receiptLine is what a trimmed tool result becomes.
func receiptLine(r ToolResult) string {
	if r.Receipt == nil {
		return "An earlier tool answer was dropped to keep the conversation short; call the tool again if it is needed."
	}
	s := "Looked at this earlier with " + r.Receipt.Tool
	if r.Receipt.TargetKind != "" {
		s += " (" + r.Receipt.TargetKind + " " + r.Receipt.Target + ")"
	}
	return s + ": " + r.Receipt.Result + ". The answer was dropped to keep the conversation short; call the tool again if it is needed."
}

// TrimHistory replaces the oldest tool results by their receipts until the
// conversation is under limit bytes. msgs is not changed.
func TrimHistory(msgs []Message, limit int) []Message {
	out := make([]Message, len(msgs))
	copy(out, msgs)
	total := 0
	for _, m := range out {
		total += size(m)
	}
	trimmed := false
	for i := 0; i < len(out) && total > limit; i++ {
		if len(out[i].ToolResults) == 0 {
			continue
		}
		rs := make([]ToolResult, len(out[i].ToolResults))
		copy(rs, out[i].ToolResults)
		for j := range rs {
			line := receiptLine(rs[j])
			total -= len(rs[j].Content) - len(line)
			rs[j].Content = line
		}
		out[i].ToolResults = rs
		trimmed = true
	}
	if trimmed {
		// The conversation changed, so the provider's own shapes (which
		// carry thinking bound to the untrimmed history) are not replayed.
		for i := range out {
			out[i].Raw = nil
		}
	}
	return out
}
