// Tests for spending and the cap: the month is UTC, an unknown price counts
// the known part and says "at least", a cap below the spend pauses at once,
// and the cap alert is raised and cleared.
package assistant_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
)

// capCalls records the cap alert being raised and cleared.
type capCalls struct{ reached, cleared int }

func (c *capCalls) CapReached(context.Context, uuid.UUID, int) { c.reached++ }
func (c *capCalls) CapCleared(context.Context, uuid.UUID)      { c.cleared++ }

func (w *setWorld) spend(t *testing.T, micros int64, known bool, at time.Time) {
	t.Helper()
	if err := assistant.RecordUsage(context.Background(), w.pool, w.ws, nil, assistant.Usage{Model: "claude-sonnet-5-5", CostMicros: micros, CostKnown: known}, at); err != nil {
		t.Fatal(err)
	}
}

func TestMonthSpendUTC(t *testing.T) {
	w := newSetWorld(t)
	w.spend(t, 2_000_000, true, time.Date(2026, 11, 30, 23, 59, 0, 0, time.UTC))
	w.spend(t, 5_000_000, true, time.Date(2026, 12, 1, 0, 1, 0, 0, time.UTC))
	// 1 December 01:30 in Lagos is still 30 November in UTC.
	lagos := time.FixedZone("WAT", 3600)
	micros, all, err := assistant.MonthSpend(context.Background(), w.pool, w.ws, time.Date(2026, 12, 1, 0, 30, 0, 0, lagos))
	if err != nil || micros != 2_000_000 || !all {
		t.Fatalf("November = %d %v %v", micros, all, err)
	}
}

func TestUnknownPriceCountsKnownPartAndSaysAtLeast(t *testing.T) {
	w := newSetWorld(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	w.spend(t, 1_000_000, true, now)
	w.spend(t, 0, false, now)
	micros, all, _ := assistant.MonthSpend(context.Background(), w.pool, w.ws, now)
	if micros != 1_000_000 || all {
		t.Fatalf("spend = %d, all known %v", micros, all)
	}
}

func TestCapBelowSpendPausesAtOnce(t *testing.T) {
	w := newSetWorld(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	_ = w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "key": "k-123456", "capCents": 100})
	w.spend(t, 1_500_000, true, now) // $1.50 against a $1 cap
	calls := &capCalls{}
	if err := assistant.CheckCap(context.Background(), w.pool, w.ws, now, calls); !errors.Is(err, assistant.ErrCapReached) {
		t.Fatalf("err = %v", err)
	}
	if calls.reached != 1 {
		t.Fatalf("alert raised %d times", calls.reached)
	}
}

func TestCapClearedNextMonthOrWhenRaised(t *testing.T) {
	w := newSetWorld(t)
	nov := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	_ = w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "key": "k-123456", "capCents": 100})
	w.spend(t, 1_500_000, true, nov)
	calls := &capCalls{}
	if err := assistant.CheckCap(context.Background(), w.pool, w.ws, time.Date(2026, 12, 1, 0, 5, 0, 0, time.UTC), calls); err != nil || calls.cleared != 1 {
		t.Fatalf("next month = %v, cleared %d", err, calls.cleared)
	}
	_ = w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "capCents": 500})
	if err := assistant.CheckCap(context.Background(), w.pool, w.ws, nov, calls); err != nil || calls.cleared != 2 {
		t.Fatalf("raised cap = %v, cleared %d", err, calls.cleared)
	}
}

// The hourly recheck ends "Assistant paused" when the month turns although
// nobody asked a question, and only looks at workspaces with the assistant on.
func TestRecheckCapsClearsWhenMonthTurns(t *testing.T) {
	w := newSetWorld(t)
	nov := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	_ = w.set(adminActor, map[string]any{"on": true, "provider": "anthropic", "model": "claude-sonnet-5-5", "key": "k-123456", "capCents": 100})
	w.spend(t, 1_500_000, true, nov)
	calls := &capCalls{}
	if err := assistant.RecheckCaps(context.Background(), w.pool, nov, calls); err != nil || calls.reached != 1 || calls.cleared != 0 {
		t.Fatalf("in November = %v, %+v", err, calls)
	}
	if err := assistant.RecheckCaps(context.Background(), w.pool, time.Date(2026, 12, 1, 0, 5, 0, 0, time.UTC), calls); err != nil || calls.cleared != 1 {
		t.Fatalf("in December = %v, %+v", err, calls)
	}
	_ = w.set(adminActor, map[string]any{"on": false, "provider": "anthropic", "model": "claude-sonnet-5-5", "capCents": 100})
	if err := assistant.RecheckCaps(context.Background(), w.pool, nov, calls); err != nil || calls.reached != 1 {
		t.Fatalf("assistant off = %v, %+v", err, calls)
	}
}
