package alerts

// The cause of a service's copies crashing or stopped, and of a failed
// scheduled run (design 2026-11-20-alert-cause, 7.3): the checks run in
// order and the first that fits gives the cause.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// exitMeaning says what an exit code usually means, in plain words.
func exitMeaning(code int) string {
	switch code {
	case 0:
		return "it finished"
	case 1:
		return "the app stopped with an error"
	case 126:
		return "its command is not allowed to run"
	case 127:
		return "its command was not found"
	case 137:
		return "it was killed"
	case 139:
		return "it crashed (segmentation fault)"
	case 143:
		return "it was asked to stop"
	}
	return fmt.Sprintf("it stopped with exit code %d", code)
}

// sizeWords is a memory size as people say it: "1 GB", "400 MB".
func sizeWords(b int64) string {
	if b >= 1<<30 {
		g := float64(b) / (1 << 30)
		if g == float64(int64(g)) {
			return fmt.Sprintf("%.0f GB", g)
		}
		return fmt.Sprintf("%.1f GB", g)
	}
	return fmt.Sprintf("%d MB", (b+(1<<19))>>20)
}

// copyLimit is the memory limit of one copy of a service as it runs now;
// 0 when none is set.
func copyLimit(ctx context.Context, q db.Querier, svc uuid.UUID) int64 {
	var b int64
	_ = q.QueryRow(ctx, `select coalesce((live_settings ->> 'memoryBytes')::bigint, 0) from services where id = $1`, svc).Scan(&b)
	return b
}

// alertLink opens one alert on the Alerts page.
func alertLink(ws, id uuid.UUID) string {
	return "/w/" + ws.String() + "/alerts?alert=" + id.String()
}

// serverCauseFirst is check 1 for every service rule: its server stopped
// reporting, with that alert to point at.
func (r *Rules) serverCauseFirst(ctx context.Context, ws, server uuid.UUID) *Cause {
	id, ok := OpenID(ctx, r.pool(), &ws, KindServerSilent, server)
	if !ok {
		return nil
	}
	var name string
	_ = r.pool().QueryRow(ctx, `select name from servers where id = $1`, server).Scan(&name)
	return &Cause{Strength: Known, Text: "Its server, " + name + ", stopped reporting.", Short: name + " stopped reporting",
		Todo: "Open " + name + "'s alert.", Action: &CauseAction{Label: "Open " + name + "'s alert", Link: alertLink(ws, id)}, CausedBy: &id}
}

// databaseDown is the open Stopped or Crashing alert of a database the
// service uses, if any.
func (r *Rules) databaseDown(ctx context.Context, ws, svc uuid.UUID) (name string, id uuid.UUID, ok bool) {
	err := r.pool().QueryRow(ctx, `select a.name, a.id from database_links l join alerts a on a.subject_id = l.database_id
		where l.service_id = $1 and a.workspace_id = $2 and a.kind in ('stopped', 'crashing') and a.state = 'open'
		order by a.opened_at limit 1`, svc, ws).Scan(&name, &id)
	return name, id, err == nil
}

// changeCause is a likely cause from a recent change.
func changeCause(c *Change, began time.Time) *Cause {
	short, todo := "a settings change", "If that change is the cause, put the old setting back."
	switch {
	case strings.HasPrefix(c.Action, "deploy."):
		short, todo = "a recent deploy", "If that deploy is the cause, roll it back from its page."
	case strings.HasPrefix(c.Action, "variable."):
		short, todo = "a variables change", "If that change is the cause, put the old value back."
	}
	return &Cause{Strength: Likely, Text: c.Sentence(began), Short: short, Todo: todo,
		Action: &CauseAction{Label: "See that change", Link: c.Link}}
}

// ServiceCause is why a service's copies crash or stopped, or why its
// scheduled run failed (runExit is that run's exit code). server may be
// uuid.Nil; it is then looked up.
func (r *Rules) ServiceCause(ctx context.Context, ws, svc, server uuid.UUID, kind string, began time.Time, runExit *int) *Cause {
	q := r.pool()
	if server == uuid.Nil {
		_ = q.QueryRow(ctx, `select e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server)
	}
	// 1. Its server stopped reporting. Not for a run whose exit code the
	// helper sent: its server was there to see it end (a run reported after
	// a reconnect, while the old silence is still open).
	if runExit == nil {
		if c := r.serverCauseFirst(ctx, ws, server); c != nil {
			return c
		}
	}
	// How it ended: the run's exit code, or its newest death.
	var code, deaths int // deaths: those Docker flagged as out of memory
	var dbCode *int      // nil: Docker restarted the copy before its exit was seen
	var oom bool
	var died time.Time
	hasExit := false
	if runExit != nil {
		code, died, hasExit = *runExit, began, true
	} else if err := q.QueryRow(ctx, `select exit_code, oom_killed, at, count(*) filter (where oom_killed) over () from service_deaths
		where service_id = $1 and at >= $2 order by at desc limit 1`, svc, began.Add(-crashWindow)).Scan(&dbCode, &oom, &died, &deaths); err == nil && dbCode != nil {
		code, hasExit = *dbCode, true
	} else if err == nil && oom {
		hasExit = true // the out-of-memory flag without its code
		code = 137
	}
	// Memory before it ended: the highest share of its limit, the last, and
	// the limit of one copy. Samples add up every copy, limits too, so the
	// shares hold; with no limit set there is none to be at.
	var share, last float64
	limit := copyLimit(ctx, q, svc)
	if hasExit && limit > 0 {
		_ = q.QueryRow(ctx, `select coalesce(max(mem_bytes::float8 / mem_limit_bytes), 0),
			coalesce((array_agg(mem_bytes::float8 / mem_limit_bytes order by at desc))[1], 0)
			from container_samples where service_id = $1 and mem_limit_bytes > 0 and at between $2 and $3
			and server_id in (select id from servers where workspace_id = $4)`,
			svc, died.Add(-5*time.Minute), died, ws).Scan(&share, &last)
	}
	change, _ := RecentChange(ctx, q, ws, svc, began)
	memoryTodo := "Give it more memory in its settings."
	if change != nil && strings.HasPrefix(change.Action, "deploy.") {
		memoryTodo = "Give it more memory in its settings, or roll back that deploy."
	}
	memoryAction := &CauseAction{Label: "Change its memory", Link: servicePage(ctx, r.pool(), ws, svc, "resources")}
	// 2. Docker said it ran out of memory.
	if hasExit && oom {
		text := "It ran out of memory."
		if limit > 0 {
			text += " Docker stopped it at its " + sizeWords(limit) + " limit."
		}
		stopped := "Stopped by Docker for memory (exit 137)"
		if deaths > 1 {
			stopped = fmt.Sprintf("Stopped by Docker for memory %d times (exit 137)", deaths)
		}
		at := died
		facts := []Fact{{At: &at, Text: stopped}}
		if change != nil {
			facts = append(facts, Fact{At: &change.At, Text: change.Sentence(began)})
			var before float64
			if err := q.QueryRow(ctx, `select avg(mem_bytes) from container_samples where service_id = $1 and at between $2 and $3
				and server_id in (select id from servers where workspace_id = $4)`,
				svc, change.At.Add(-time.Hour), change.At, ws).Scan(&before); err == nil && before > 0 {
				facts = append(facts, Fact{Text: "Before that change it used about " + sizeWords(int64(before))})
			}
		}
		return &Cause{Strength: Known, Text: text, Short: "out of memory", Todo: memoryTodo, Facts: facts, Action: memoryAction}
	}
	// 3. Killed with memory at its limit.
	if hasExit && code == 137 && share >= 0.95 {
		return &Cause{Strength: Likely, Short: "memory at its limit", Todo: memoryTodo, Action: memoryAction,
			Text: fmt.Sprintf("It was killed (exit 137) with memory at %.0f%% of its %s limit.", share*100, sizeWords(limit))}
	}
	// 4. Its command cannot run.
	if hasExit && (code == 127 || code == 126) {
		text, short := "The command that starts it was not found (exit 127).", "command not found"
		if code == 126 {
			text, short = "The command that starts it is not allowed to run (exit 126).", "command not allowed"
		}
		return &Cause{Strength: Known, Text: text, Short: short, Todo: "Check the start command in its Source & build settings.",
			Action: &CauseAction{Label: "Open Source & build", Link: servicePage(ctx, r.pool(), ws, svc, "source")}}
	}
	// 5. A database it uses is down.
	if name, id, ok := r.databaseDown(ctx, ws, svc); ok {
		return &Cause{Strength: Likely, Text: "Its database, " + name + ", is down.", Short: "its database is down",
			Todo: "Open " + name + "'s alert: this service cannot work while it is down.", CausedBy: &id,
			Action: &CauseAction{Label: "Open " + name + "'s alert", Link: alertLink(ws, id)}}
	}
	// 6. A recent change.
	if change != nil {
		return changeCause(change, began)
	}
	// 7. No clear cause: what was seen.
	var facts []Fact
	if hasExit {
		at := died
		facts = append(facts, Fact{At: &at, Text: fmt.Sprintf("Its last copy ended with exit code %d (%s)", code, exitMeaning(code))})
	}
	if cs, _ := changes(ctx, q, ws, svc, began.Add(-time.Hour), began, 1); len(cs) > 0 {
		facts = append(facts, Fact{At: &cs[0].At, Text: cs[0].Sentence(began)})
	} else {
		facts = append(facts, Fact{Text: "Nothing changed in the hour before: no deploy, setting or variable"})
	}
	if limit > 0 {
		facts = append(facts, Fact{Text: fmt.Sprintf("Memory was at %.0f%% of its limit", last*100)})
	}
	return &Cause{Strength: NoClear, Text: "Nothing Stackstead checks explains it.", Short: "no clear cause", Facts: facts,
		Action: &CauseAction{Label: "See its last log lines", Link: logsAt(ctx, r.pool(), ws, svc, began)}}
}
