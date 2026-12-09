package github_test

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

type hookRig struct {
	gh   *fakeGitHub
	pool *pgxpool.Pool
	box  *secrets.Box
	c    *github.Client
	app  *github.App
}

func newHookRig(t *testing.T) *hookRig {
	t.Helper()
	ctx := context.Background()
	gh := newFakeGitHub(t, "")
	pool := dbtest.New(t)
	box := newBox(t)
	c := &github.Client{API: gh.srv.URL, Web: gh.srv.URL, HTTP: gh.srv.Client()}
	conv, _ := c.ConvertManifest(ctx, "code")
	tx, _ := pool.Begin(ctx)
	if _, err := github.SaveApp(ctx, tx, box, conv, "https://github.com"); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)
	app, err := github.LoadApp(ctx, pool, box, c)
	if err != nil {
		t.Fatal(err)
	}
	return &hookRig{gh: gh, pool: pool, box: box, c: c, app: app}
}

func (r *hookRig) stored(t *testing.T) (url, why string) {
	t.Helper()
	var u *string
	if err := r.pool.QueryRow(context.Background(), `select hook_url, hook_error from github_apps`).Scan(&u, &why); err != nil {
		t.Fatal(err)
	}
	if u != nil {
		url = *u
	}
	return url, why
}

// #1657: one trailing slash and the case of scheme and host don't count;
// the path's case does.
func TestSameURL(t *testing.T) {
	if !github.SameURL("https://Panel.Example.com/hooks/github/", "HTTPS://panel.example.com/hooks/github") {
		t.Fatal("slash or host case counted")
	}
	if github.SameURL("https://panel.example.com/Hooks/github", "https://panel.example.com/hooks/github") {
		t.Fatal("path case ignored")
	}
	if github.HookURL("https://panel.example.com/") != "https://panel.example.com/hooks/github" {
		t.Fatal(github.HookURL("https://panel.example.com/"))
	}
}

// PointHook changes GitHub only when the webhook goes elsewhere, and
// stores what GitHub now uses.
func TestPointHookOnlyWhenDifferent(t *testing.T) {
	r := newHookRig(t)
	ctx := context.Background()
	r.gh.hookURL = "https://new.example/hooks/github"
	changed, _, err := github.PointHook(ctx, r.pool, r.app, "https://new.example/hooks/github/")
	if err != nil || changed || len(r.gh.hookPatch) != 0 {
		t.Fatalf("same address: changed=%v err=%v patches=%d", changed, err, len(r.gh.hookPatch))
	}
	r.gh.hookURL = "https://old.example/hooks/github"
	changed, was, err := github.PointHook(ctx, r.pool, r.app, "https://new.example/hooks/github")
	if err != nil || !changed || was != "https://old.example/hooks/github" || len(r.gh.hookPatch) != 1 {
		t.Fatalf("other address: changed=%v was=%q err=%v patches=%d", changed, was, err, len(r.gh.hookPatch))
	}
	if p := r.gh.hookPatch[0]; p["url"] != "https://new.example/hooks/github" || p["content_type"] != "json" || p["secret"] != nil {
		t.Fatalf("patch = %v", p)
	}
	if u, why := r.stored(t); u != "https://new.example/hooks/github" || why != "" {
		t.Fatalf("stored %q %q", u, why)
	}
}

// A start reads where GitHub sends the webhooks and never changes it: a
// rehearsal or test restore holds the live app's key.
func TestStartReadsHookAndNeverPatches(t *testing.T) {
	r := newHookRig(t)
	r.gh.hookURL = "https://live.example/hooks/github"
	w := &github.HookWatch{Pool: r.pool, Box: r.box, Client: r.c, Every: time.Millisecond}
	w.Run(context.Background())
	if len(r.gh.hookPatch) != 0 {
		t.Fatalf("a start changed GitHub: %v", r.gh.hookPatch)
	}
	if u, _ := r.stored(t); u != "https://live.example/hooks/github" {
		t.Fatalf("stored %q", u)
	}
}

// 401, 403 and 404 stop the reads and say what to do.
func TestHookPermanentFailureStops(t *testing.T) {
	r := newHookRig(t)
	r.gh.hookStatus = http.StatusNotFound
	w := &github.HookWatch{Pool: r.pool, Box: r.box, Client: r.c, Every: time.Millisecond}
	w.Run(context.Background())
	if n := r.gh.hookReads.Load(); n != 1 {
		t.Fatalf("read %d times", n)
	}
	if _, why := r.stored(t); why != github.PermanentWords("stackstead-panel") {
		t.Fatalf("why = %q", why)
	}
}

// A failure worth trying again is tried again, and clears once it reads.
func TestHookTransientRetries(t *testing.T) {
	r := newHookRig(t)
	r.gh.hookStatus = http.StatusBadGateway
	r.gh.hookURL = "https://live.example/hooks/github"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	w := &github.HookWatch{Pool: r.pool, Box: r.box, Client: r.c, Every: 50 * time.Millisecond, Logf: func(string, ...any) {
		r.gh.hookStatus = 0 // GitHub is back for the next read
	}}
	w.Run(ctx)
	if n := r.gh.hookReads.Load(); n != 2 {
		t.Fatalf("read %d times", n)
	}
	if u, why := r.stored(t); u != "https://live.example/hooks/github" || why != "" {
		t.Fatalf("stored %q %q", u, why)
	}
}

// Two address changes in a row: GitHub ends at the last.
func TestOwnAddressChangeLastWins(t *testing.T) {
	r := newHookRig(t)
	r.gh.hookURL = "https://old.example/hooks/github"
	var mu sync.Mutex
	addr := "https://a.example"
	f := &github.Follower{Pool: r.pool, Box: r.box, Client: r.c, Previous: "https://old.example", PublicURL: func() string { mu.Lock(); defer mu.Unlock(); return addr }}
	f.Moved()
	mu.Lock()
	addr = "https://b.example"
	mu.Unlock()
	f.Moved()
	f.Wait()
	if r.gh.hookURL != "https://b.example/hooks/github" {
		t.Fatalf("GitHub sends to %q", r.gh.hookURL)
	}
	var n int
	_ = r.pool.QueryRow(context.Background(), `select count(*) from activity where action = 'github.hook.follow'`).Scan(&n)
	if n < 1 {
		t.Fatal("the change was not said in Activity")
	}
}

// B2: a restored copy changes its address while GitHub sends the pushes to
// the live server: nothing is sent to GitHub.
func TestOwnAddressChangeLeavesAnotherServersHook(t *testing.T) {
	r := newHookRig(t)
	r.gh.hookURL = "https://live.example/hooks/github"
	f := &github.Follower{Pool: r.pool, Box: r.box, Client: r.c, Previous: "https://copy.sslip.io", PublicURL: func() string { return "https://copy.example" }}
	f.Moved()
	f.Wait()
	if len(r.gh.hookPatch) != 0 || r.gh.hookURL != "https://live.example/hooks/github" {
		t.Fatalf("a copy took the live server's pushes: %v", r.gh.hookPatch)
	}
}
