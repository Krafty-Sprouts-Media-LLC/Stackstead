package github

// Where GitHub sends the app's webhooks, kept pointed at this control
// server (#1657, docs/superpowers/specs/2026-12-09-github-app-reuse-design.md).
// A start only reads it: a rebuild rehearsal or a test restore holds the
// live app's key at another address and must never take its webhooks.
// Only an own address change, or the person's Send pushes here, changes it.

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// HookURL is where GitHub should send the app's webhooks for a control
// server at publicURL.
func HookURL(publicURL string) string { return strings.TrimRight(publicURL, "/") + "/hooks/github" }

// SameURL compares two addresses as GitHub delivers to them: one trailing
// slash and the case of the scheme and host do not count; the path's does.
func SameURL(a, b string) bool {
	norm := func(s string) string {
		u, err := url.Parse(strings.TrimRight(strings.TrimSpace(s), "/"))
		if err != nil {
			return s
		}
		u.Scheme, u.Host = strings.ToLower(u.Scheme), strings.ToLower(u.Host)
		return u.String()
	}
	return norm(a) == norm(b)
}

// Permanent reports a failure trying again will not mend: GitHub refused
// the app's key, or the app is gone.
func Permanent(err error) bool {
	switch StatusOf(err) {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound:
		return true
	}
	return false
}

// PermanentWords say what to do when the app can't be reached any more.
func PermanentWords(slug string) string {
	return "The app " + slug + " refused Stackstead's key, or was deleted on GitHub. Replace it, or use an app you already have."
}

// ReadHook reads where GitHub sends a's webhooks and stores it, or why it
// could not be read.
func ReadHook(ctx context.Context, q db.Querier, a *App) (string, error) {
	jwt, err := a.JWT()
	if err == nil {
		var h HookConfig
		if h, err = a.Client.HookConfig(ctx, jwt); err == nil {
			_, err = q.Exec(ctx, `update github_apps set hook_url = $2, hook_checked_at = now(), hook_error = '' where id = $1`, a.ID, h.URL)
			return h.URL, err
		}
	}
	why := err.Error()
	if Permanent(err) {
		why = PermanentWords(a.Slug)
	}
	_, _ = q.Exec(ctx, `update github_apps set hook_error = $2, hook_checked_at = now() where id = $1`, a.ID, why)
	return "", err
}

// PointHook sends a's webhooks to url when GitHub sends them elsewhere, and
// stores it. It reports whether it changed anything, and where GitHub sent
// them before.
func PointHook(ctx context.Context, q db.Querier, a *App, to string) (changed bool, was string, err error) {
	was, err = ReadHook(ctx, q, a)
	if err != nil {
		return false, "", err
	}
	if SameURL(was, to) {
		return false, was, nil
	}
	jwt, err := a.JWT()
	if err != nil {
		return false, was, err
	}
	if err := a.Client.SetHookConfig(ctx, jwt, HookConfig{URL: to, ContentType: "json"}); err != nil {
		return false, was, err
	}
	_, err = q.Exec(ctx, `update github_apps set hook_url = $2, hook_checked_at = now(), hook_error = '' where id = $1`, a.ID, to)
	return true, was, err
}

// HookWatch reads where GitHub sends the app's webhooks as the control
// server starts, and again every hour while the last read failed for a
// reason worth trying again. It never changes anything on GitHub.
type HookWatch struct {
	Pool   *pgxpool.Pool
	Box    *secrets.Box
	Client *Client
	Every  time.Duration // an hour when zero
	Logf   func(string, ...any)
}

// Run reads at once, then as said, until ctx ends.
func (w *HookWatch) Run(ctx context.Context) {
	every := w.Every
	if every == 0 {
		every = time.Hour
	}
	for {
		again := w.once(ctx)
		if !again {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
	}
}

// once reads the hook; it reports whether to read again later.
func (w *HookWatch) once(ctx context.Context) bool {
	a, err := LoadApp(ctx, w.Pool, w.Box, w.Client)
	if errors.Is(err, ErrNoApp) {
		return false
	}
	if err != nil {
		w.logf("github: could not load the app to read its webhook: %v", err)
		return true
	}
	if _, err := ReadHook(ctx, w.Pool, a); err != nil {
		if Permanent(err) {
			w.logf("github: the app %s's webhook can't be read: %v", a.Slug, err)
			return false
		}
		w.logf("github: could not read the app %s's webhook yet: %v", a.Slug, err)
		return true
	}
	return false
}

func (w *HookWatch) logf(format string, args ...any) {
	if w.Logf != nil {
		w.Logf(format, args...)
	}
}
