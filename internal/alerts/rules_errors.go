package alerts

// A part with no health check that writes errors all the time (#905). A
// worker has no port and no check, so Stackstead only knows it runs, and it
// showed green while every queue failed. Its own output tells: when it wrote
// errors in most of the last 15 minutes, an advisory says so, with a link to
// the errors, and the part shows amber. A part with a health check is judged
// by that check and left alone here.

import (
	"context"
	"fmt"
	"net/url"
	"time"
)

const (
	// quietWindow is how far back errors are counted.
	quietWindow = 15 * time.Minute
	// quietMinutes is how many of those minutes must have errors in them,
	// and quietErrors how many error lines in all: a brief burst is not it.
	quietMinutes = 10
	quietErrors  = 15
	// quietClearMinutes is the most minutes with errors at which it ends.
	quietClearMinutes = 2
)

// partErrorsRule raises or clears Running, but writing errors for one running
// part. Deploys do not count: since leaves out what a deploy wrote.
func (r *Rules) partErrorsRule(ctx context.Context, s watched, now time.Time) error {
	if !s.noCheck {
		return r.E.Clear(ctx, &s.ws, KindPartErrors, s.id)
	}
	var lines, minutes int
	if err := r.pool().QueryRow(ctx, `select coalesce(sum(errors), 0)::int, (count(*) filter (where errors > 0))::int from log_counts
		where service_id = $1 and minute >= $2 and minute <= $3`, s.id, r.since(ctx, s.id, now, quietWindow), now).Scan(&lines, &minutes); err != nil {
		return err
	}
	switch {
	case minutes >= quietMinutes && lines >= quietErrors:
		return r.E.Raise(ctx, Alert{WorkspaceID: &s.ws, Kind: KindPartErrors, SubjectKind: "service", SubjectID: s.id, Name: s.name, Severity: Advisory,
			Title:   "Running, but writing errors: " + s.name,
			What:    fmt.Sprintf("%s has no health check, so Stackstead only knows it runs. In the last 15 minutes it wrote %d error lines, in %d of those minutes.", s.name, lines, minutes),
			Matters: "It may not be doing its work, even though it is running. Nothing is lost by this alert.",
			Todo:    "Open its errors to see why. A command health check in its settings lets Stackstead tell by itself.",
			Link:    partURL(ctx, r.pool(), s.ws, s.id, "logs", url.Values{"level": {"error"}}),
		})
	case minutes <= quietClearMinutes:
		return r.E.Clear(ctx, &s.ws, KindPartErrors, s.id)
	}
	return nil
}
