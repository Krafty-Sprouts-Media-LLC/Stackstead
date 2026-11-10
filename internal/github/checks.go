package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"time"
)

// Waiting for a commit's own checks before a deploy goes live (design 8,
// step 4). GitHub Actions reports through check runs and older tools
// through commit statuses, so both are read. A workflow whose later jobs
// have not started yet has no check run for them, so its check suite is
// read too: while that is running, the commit has not passed.

// Defaults for WaitOptions.
const (
	ChecksGrace = 30 * time.Second // how long a commit with no checks is given to show one
	ChecksMax   = 30 * time.Minute // the longest a deploy waits
	ChecksPoll  = 15 * time.Second // how often GitHub is read between wakes
)

// Why a wait ended without an answer.
var (
	// ErrSuperseded means a newer push replaced the deploy that was waiting.
	ErrSuperseded = errors.New("a newer push replaced this deploy")
	// ErrChecksTimedOut means the checks were still running after WaitOptions.Max.
	ErrChecksTimedOut = errors.New("the commit's checks did not finish in time")
	// ErrAccessRemoved means the app can no longer read the repository.
	ErrAccessRemoved = errors.New("GitHub access was removed")
)

// Clock tells the time and waits. Tests bring their own.
type Clock interface {
	Now() time.Time
	After(d time.Duration) <-chan time.Time
}

type realClock struct{}

func (realClock) Now() time.Time                         { return time.Now() }
func (realClock) After(d time.Duration) <-chan time.Time { return time.After(d) }

// WaitOptions shapes one wait. Zero values take the defaults above.
type WaitOptions struct {
	Grace time.Duration // nothing is final until this long after Since
	Max   time.Duration // give up after this long
	Poll  time.Duration // read GitHub this often
	// Since is when the commit arrived (the deploy was queued). The grace
	// runs from then, so a build that took a minute has already used it.
	// Zero means now.
	Since      time.Time
	Ignore     string          // our own app's slug: its checks never count
	Superseded func() bool     // true once a newer push replaced this deploy
	Wake       <-chan struct{} // a webhook said the commit's checks changed
	Clock      Clock
	Progress   func(Checks) // called after every read
}

// Checks is what a commit's checks say.
type Checks struct {
	State string // pending, passed, failed, none
	Items []Check
}

// Failed lists the checks that failed.
func (c Checks) Failed() []Check {
	var out []Check
	for _, i := range c.Items {
		if i.State == "failed" {
			out = append(out, i)
		}
	}
	return out
}

// Check is one check on a commit.
type Check struct {
	Name   string
	Source string // check (a check run) or status (a commit status)
	State  string // pending, passed, failed
	URL    string
	Took   time.Duration // check runs only; so far, for one still running
}

// WaitChecks waits until the commit's checks have an answer: passed,
// failed (at the first failure, without waiting for the rest) or none
// (nothing reported by the end of the grace). It gives ErrSuperseded,
// ErrChecksTimedOut or ErrAccessRemoved, with what was last seen, when
// there is no answer. GitHub being unreachable is waited out, never
// taken as a pass.
func WaitChecks(ctx context.Context, c *Client, tokens TokenSource, installationID int64, repo, sha string, o WaitOptions) (Checks, error) {
	last := Checks{State: "pending"}
	if !fullCommit(sha) {
		return last, fmt.Errorf("checks are read on a full commit id, not %q", sha)
	}
	if o.Clock == nil {
		o.Clock = realClock{}
	}
	if o.Grace <= 0 {
		o.Grace = ChecksGrace
	}
	if o.Max <= 0 {
		o.Max = ChecksMax
	}
	if o.Poll <= 0 {
		o.Poll = ChecksPoll
	}
	start := o.Clock.Now()
	if o.Since.IsZero() {
		o.Since = start
	}
	settles, deadline := o.Since.Add(o.Grace), start.Add(o.Max)
	var lastErr error
	for {
		if err := ctx.Err(); err != nil {
			return last, err
		}
		if o.Superseded != nil && o.Superseded() {
			return last, ErrSuperseded
		}
		got, waiting, err := readChecks(ctx, c, tokens, installationID, repo, sha, o.Ignore, o.Clock.Now())
		now := o.Clock.Now()
		settled := !now.Before(settles)
		switch {
		case errors.Is(err, ErrAccessRemoved):
			return last, err
		case accessGone(err):
			return last, fmt.Errorf("%w: %v", ErrAccessRemoved, err)
		case err != nil:
			lastErr, waiting = err, true
		default:
			lastErr, last = nil, got
			if last.State != "failed" && !waiting && settled {
				last.State = "passed"
				if len(last.Items) == 0 {
					last.State = "none"
				}
			}
			if o.Progress != nil {
				o.Progress(last)
			}
			if last.State != "pending" {
				return last, nil
			}
		}
		left := deadline.Sub(now)
		if left <= 0 {
			if lastErr != nil {
				return last, fmt.Errorf("%w: GitHub could not be read: %v", ErrChecksTimedOut, lastErr)
			}
			return last, ErrChecksTimedOut
		}
		sleep := min(o.Poll, left)
		if !waiting && !settled {
			// Only the grace is being waited on: wake when it ends.
			sleep = min(sleep, settles.Sub(now))
		}
		select {
		case <-ctx.Done():
			return last, ctx.Err()
		case <-o.Wake:
		case <-o.Clock.After(sleep):
		}
	}
}

// readChecks reads the commit once. waiting is true while a check, a
// status or a workflow is still running.
func readChecks(ctx context.Context, c *Client, tokens TokenSource, installationID int64, repo, sha, ignore string, now time.Time) (Checks, bool, error) {
	out := Checks{State: "pending"}
	tok, err := tokens.Token(ctx, installationID)
	if err != nil {
		return out, false, err
	}
	runs, err := c.CheckRuns(ctx, tok, repo, sha)
	if err != nil {
		return out, false, err
	}
	statuses, err := c.CombinedStatus(ctx, tok, repo, sha)
	if err != nil {
		return out, false, err
	}
	suites, err := c.CheckSuites(ctx, tok, repo, sha)
	if err != nil {
		return out, false, err
	}
	for _, r := range runs {
		if ignore != "" && r.App.Slug == ignore {
			continue
		}
		i := Check{Name: r.Name, Source: "check", State: runState(r), URL: r.HTMLURL}
		switch {
		case r.StartedAt == nil:
		case r.CompletedAt != nil:
			i.Took = r.CompletedAt.Sub(*r.StartedAt)
		case i.State == "pending":
			i.Took = now.Sub(*r.StartedAt)
		}
		if i.Took < 0 {
			i.Took = 0
		}
		out.Items = append(out.Items, i)
	}
	for _, s := range statuses.Statuses {
		i := Check{Name: s.Context, Source: "status", State: "failed", URL: s.TargetURL}
		switch s.State {
		case "pending":
			i.State = "pending"
		case "success":
			i.State = "passed"
		}
		out.Items = append(out.Items, i)
	}
	sort.SliceStable(out.Items, func(a, b int) bool {
		if out.Items[a].Name != out.Items[b].Name {
			return out.Items[a].Name < out.Items[b].Name
		}
		return out.Items[a].Source < out.Items[b].Source
	})
	waiting := false
	for _, i := range out.Items {
		switch i.State {
		case "failed":
			out.State = "failed"
		case "pending":
			waiting = true
		}
	}
	for _, s := range suites {
		// A suite with no check runs belongs to an app that is installed
		// but reports nothing; GitHub leaves it queued for ever.
		if s.Status != "completed" && s.LatestCheckRunsCount > 0 && (ignore == "" || s.App.Slug != ignore) {
			waiting = true
		}
	}
	return out, waiting, nil
}

// runState is what a check run means for going live. Anything GitHub
// says that is not a known pass counts as failed.
func runState(r CheckRun) string {
	if r.Status != "completed" {
		return "pending"
	}
	switch r.Conclusion {
	case "success", "neutral", "skipped":
		return "passed"
	}
	return "failed"
}

// accessGone tells GitHub's "you cannot see this any more" from a hiccup.
func accessGone(err error) bool {
	var e *Error
	return errors.As(err, &e) && (e.Status == http.StatusNotFound || e.Status == http.StatusUnauthorized)
}
