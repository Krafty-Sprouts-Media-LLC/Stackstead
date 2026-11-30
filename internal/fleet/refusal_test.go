// #1138: a helper connection over the port's caps is no longer turned away
// in silence. The control server's log says why (once a minute per
// address), and the server's page says it too while it is not reporting.
package fleet_test

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
)

type logLines struct {
	mu    sync.Mutex
	lines []string
}

func (l *logLines) logf(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

func (l *logLines) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

func TestLimitListener_SaysWhyItTurnedAConnectionAway(t *testing.T) {
	raw, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var log logLines
	ref := fleet.NewRefusals(log.logf, time.Now)
	ln := fleet.LimitListener(raw, 5, 1, ref.Note)
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			if _, err := ln.Accept(); err != nil {
				return
			}
		}
	}()
	dial := func() net.Conn {
		c, err := net.Dial("tcp", raw.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}
	dial()
	for range 3 {
		if c := dial(); !closed(c) {
			t.Fatal("a connection over the per-address limit was kept")
		}
	}
	lines := log.all()
	if len(lines) != 1 {
		t.Fatalf("log = %q, want one line for three refusals from one address", lines)
	}
	if !strings.Contains(lines[0], "127.0.0.1") || !strings.Contains(lines[0], "1 connection") {
		t.Errorf("log line %q does not name the address and the limit", lines[0])
	}
	r, ok := ref.Recent("127.0.0.1")
	if !ok || !strings.Contains(r.Why, "127.0.0.1") {
		t.Fatalf("Recent = %+v, %v; want the refusal kept for the server's page", r, ok)
	}
}

func TestRefusals_LogOncePerAddressPerMinuteAndForgetLater(t *testing.T) {
	now := time.Date(2026, 11, 30, 14, 2, 0, 0, time.UTC)
	var log logLines
	ref := fleet.NewRefusals(log.logf, func() time.Time { return now })
	ref.Note("203.0.113.5", true, "64 connections were already open from 203.0.113.5, the most one address may have")
	ref.Note("203.0.113.5", true, "64 connections were already open from 203.0.113.5, the most one address may have")
	ref.Note("198.51.100.7", false, "4096 helper connections were already open, the most the control server takes")
	if n := len(log.all()); n != 2 {
		t.Fatalf("%d log lines, want one per address", n)
	}
	now = now.Add(fleet.RefusalLogEvery + time.Second)
	ref.Note("203.0.113.5", true, "again")
	if n := len(log.all()); n != 3 {
		t.Fatalf("%d log lines after a minute, want the address logged again", n)
	}
	now = now.Add(fleet.RefusalShownFor + time.Second)
	if _, ok := ref.Recent("203.0.113.5"); ok {
		t.Error("a refusal is still shown long after the last one")
	}
}

func TestStatusSentence_SaysTheHelperWasTurnedAway(t *testing.T) {
	now := time.Date(2026, 11, 30, 14, 10, 0, 0, time.UTC)
	seen := now.Add(-5 * time.Minute)
	s := servers.Server{LastSeenAt: &seen}
	r := &fleet.Refusal{At: now.Add(-time.Minute), Why: "64 connections were already open from 203.0.113.5, the most one address may have", Do: "Give some of them another address."}
	got := fleet.StatusSentenceWith(s, now, r)
	if !strings.Contains(got, "turned") || !strings.Contains(got, "14:09") || !strings.Contains(got, r.Why) || !strings.Contains(got, r.Do) {
		t.Errorf("sentence = %q, want when and why the helper was turned away, and what to do", got)
	}
	if strings.Contains(got, "Check that the server is on") {
		t.Errorf("sentence = %q points at the wrong cause", got)
	}
	// Online: an old refusal does not matter any more.
	seen = now.Add(-5 * time.Second)
	if got := fleet.StatusSentenceWith(s, now, r); strings.Contains(got, "turned") {
		t.Errorf("an online server's sentence mentions a refusal: %q", got)
	}
	if got, want := fleet.StatusSentenceWith(s, now, nil), fleet.StatusSentence(s, now); got != want {
		t.Errorf("without a refusal: %q, want %q", got, want)
	}
}

// A flood of refused addresses neither grows memory without end nor floods
// the log: the log says how many it left out.
func TestRefusals_AFloodOfAddressesIsBounded(t *testing.T) {
	now := time.Date(2026, 11, 30, 14, 2, 0, 0, time.UTC)
	var log logLines
	ref := fleet.NewRefusals(log.logf, func() time.Time { return now })
	for i := range 3 * fleet.RefusalKeep {
		ref.Note(fmt.Sprintf("2001:db8::%x", i), false, "4096 helper connections were already open, the most the control server takes")
	}
	if n := len(log.all()); n != fleet.RefusalLogMax {
		t.Fatalf("%d log lines in a minute, want at most %d", n, fleet.RefusalLogMax)
	}
	now = now.Add(fleet.RefusalLogEvery)
	ref.Note("203.0.113.9", false, "4096 helper connections were already open, the most the control server takes")
	lines := log.all()
	if last := lines[len(lines)-1]; !strings.Contains(last, "more refusals") {
		t.Errorf("the next line %q does not count the refusals left out", last)
	}
	if _, ok := ref.Recent(fmt.Sprintf("2001:db8::%x", 3*fleet.RefusalKeep-1)); ok {
		t.Error("an address past the bound was kept")
	}
	if _, ok := ref.Recent("2001:db8::0"); !ok {
		t.Error("an address within the bound was lost")
	}
}
