package github

// The app follows this control server's own address change (#1657), and the
// person's Send pushes here after a rebuild or restore onto another address.

import (
	"context"
	"errors"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// Follower points the app's webhook at this control server after the
// server changes its own address, but only when GitHub was sending the
// pushes to this server's previous address. A restored copy that sets an
// address of its own leaves another server's webhook alone: Settings,
// GitHub then offers Send pushes here.
type Follower struct {
	Pool      *pgxpool.Pool
	Box       *secrets.Box
	Client    *Client
	PublicURL func() string
	Logf      func(string, ...any)
	// Previous is this server's address before the change: set to the
	// address at start, and kept current by Follow.
	Previous string

	mu sync.Mutex     // one change at a time, each reading the address as it runs: the last wins
	wg sync.WaitGroup // for tests
}

// Moved is control's OnMoved: it must not block, so the call to GitHub
// runs on its own.
func (f *Follower) Moved() {
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		f.Follow(context.Background())
	}()
}

// Wait waits for the changes Moved started.
func (f *Follower) Wait() { f.wg.Wait() }

// Follow points the webhook at the current address and says so in Activity.
func (f *Follower) Follow(ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	a, err := LoadApp(ctx, f.Pool, f.Box, f.Client)
	if errors.Is(err, ErrNoApp) {
		return
	}
	if err != nil {
		f.logf("github: could not load the app to point its webhook at the new address: %v", err)
		return
	}
	now := f.PublicURL()
	prev := f.Previous
	f.Previous = now
	to := HookURL(now)
	was, err := ReadHook(ctx, f.Pool, a)
	if err != nil {
		f.logf("github: could not read the app %s's webhook after the address change: %v", a.Slug, err)
		return
	}
	if SameURL(was, to) {
		return
	}
	if prev == "" || !SameURL(was, HookURL(prev)) {
		f.logf("github: the app %s sends pushes to %s, not to this server's previous address: left as it is (Send pushes here moves them)", a.Slug, was)
		return
	}
	changed, was, err := PointHook(ctx, f.Pool, a, to)
	if err != nil {
		// The hourly read shows it on Settings, GitHub until it is mended.
		f.logf("github: could not point the app %s's webhook at %s: %v", a.Slug, to, err)
		return
	}
	if changed {
		if err := activity.Insert(ctx, f.Pool, activity.Entry{ActorKind: "system", ActorLabel: "Stackstead", Action: "github.hook.follow",
			TargetKind: "github_app", TargetID: a.ID.String(), Summary: pointedWords(a.Slug, to, was)}); err != nil {
			f.logf("github: recording the webhook change: %v", err)
		}
	}
}

func (f *Follower) logf(format string, args ...any) {
	if f.Logf != nil {
		f.Logf(format, args...)
	}
}

func pointedWords(slug, to, was string) string {
	s := "GitHub now sends pushes for the app " + slug + " to " + to
	if was != "" {
		s += " (it sent them to " + was + ")"
	}
	return s + "."
}

// registerHookActions adds Send pushes here.
func registerHookActions(reg *actions.Registry, box *secrets.Box, o Options) {
	reg.Register(actions.Definition{
		Name: "github.hook.point", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			if !actions.Reauthed(ctx) {
				return actions.Result{}, actions.Invalid("Send pushes here from Settings, GitHub: it asks for your password again.")
			}
			a, err := LoadApp(ctx, tx, box, o.client())
			if err != nil {
				return actions.Result{}, err
			}
			to := HookURL(o.PublicURL())
			changed, was, err := PointHook(ctx, tx, a, to)
			if err != nil {
				if Permanent(err) {
					return actions.Result{}, actions.Invalid(PermanentWords(a.Slug))
				}
				return actions.Result{}, actions.Invalid("GitHub could not be reached (" + err.Error() + "). Try again in a minute.")
			}
			if !changed {
				return actions.Result{Output: map[string]any{"hookUrl": to},
					Activity: activity.Entry{Summary: "Checked the GitHub app " + a.Slug + ": it already sends pushes to " + to + "."}}, nil
			}
			return actions.Result{Output: map[string]any{"hookUrl": to},
				Activity: activity.Entry{Summary: pointedWords(a.Slug, to, was), TargetKind: "github_app", TargetID: a.ID.String()}}, nil
		},
	})
}

// registerCallbackDone adds the person's Done on the callback-URL note:
// GitHub has no API for it, so the note stays until they say they set it,
// and comes back after the next address change.
func registerCallbackDone(reg *actions.Registry, o Options) {
	reg.Register(actions.Definition{
		Name: "github.callback.done", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			here := strings.TrimRight(o.PublicURL(), "/")
			var slug string
			if err := tx.QueryRow(ctx, `update github_apps set callback_said = $1 returning slug`, here).Scan(&slug); err != nil {
				return actions.Result{}, ErrNoApp
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Said the GitHub app " + slug + "'s callback URL is set to " + here + "/api/v1/github/installed on GitHub."}}, nil
		},
	})
}
