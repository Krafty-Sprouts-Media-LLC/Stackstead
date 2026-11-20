package alerts

// The cause on every alert (design 2026-11-20-alert-cause): why a problem
// happened, as far as Stackstead can tell, and how sure it is.

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// How sure a cause is.
const (
	Known   = "known"  // Stackstead knows: "Cause"
	Likely  = "likely" // a match in time or a strong sign: "Likely cause"
	NoClear = "none"   // nothing fits: "No clear cause", with what was seen
)

// Cause is why an alert's problem happened.
type Cause struct {
	Strength string
	Text     string // one sentence
	Short    string // a few words, for the list
	Todo     string // when set, replaces the alert's What to do
	Facts    []Fact // at most three
	Action   *CauseAction
	// CausedBy is another open alert that explains this one. With a known
	// cause it holds this alert's messages back while it is open.
	CausedBy *uuid.UUID
}

// Fact is one piece of evidence, with its time when it has one.
type Fact struct {
	At   *time.Time `json:"at,omitempty"`
	Text string     `json:"text"`
}

// CauseAction is the one button a cause offers: where to act on it.
type CauseAction struct {
	Label string `json:"label"`
	Link  string `json:"link"`
}

// Line is the cause as a message says it, or "" when it says nothing.
func (c *Cause) Line() string {
	switch {
	case c == nil || c.Text == "":
		return ""
	case c.Strength == Known:
		return "Cause: " + c.Text
	case c.Strength == Likely:
		return "Likely cause: " + c.Text
	}
	return ""
}

// OpenID is the id of a rule's open alert for a subject.
func OpenID(ctx context.Context, q db.Querier, ws *uuid.UUID, kind string, subject uuid.UUID) (uuid.UUID, bool) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `select id from alerts where workspace_id is not distinct from $1 and kind = $2 and subject_id = $3 and state = 'open'`,
		ws, kind, subject).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) || err != nil {
		return uuid.Nil, false
	}
	return id, true
}
