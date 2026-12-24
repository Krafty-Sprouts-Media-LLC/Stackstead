// Tests for deploying when a version is tagged (#1843).
package deploys_test

import (
	"strings"
	"testing"
)

func TestATagDeploysAndAPushDoesNot(t *testing.T) {
	g := setupGit(t)
	admin := owner
	g.must(t, admin, "environment.set_tags", map[string]any{"environmentId": g.env, "tags": "v*"})
	head, off := commit('a'), commit('b')
	g.gh.heads["main"] = head
	g.gh.compareBy[head+"..."+off] = "diverged"

	// A push to the branch: nothing, and the log says why.
	if ids, outcome := g.onPush(t, "d-push", push(head)); len(ids) != 0 || !strings.Contains(outcome, "tagged (v*)") {
		t.Fatalf("a push = %v %q, want nothing deployed", ids, outcome)
	}
	tagged := func(tag, sha string) ([]string, string) {
		t.Helper()
		p := push(sha)
		p.Ref = "refs/tags/" + tag
		return g.affected(t, p)
	}
	if got, why := tagged("nightly-3", head); len(got) != 0 {
		t.Fatalf("a tag that does not match deployed %v (%s)", got, why)
	}
	if got, why := tagged("v2.0.0", off); len(got) != 0 || !strings.Contains(why, "not on main") {
		t.Fatalf("a tag off the branch deployed %v (%q)", got, why)
	}
	if got, why := tagged("v2.0.0", head); len(got) == 0 {
		t.Fatalf("a tag that matches, on the branch, deployed nothing: %q", why)
	}
	// Through the webhook, the deploy is called by its version.
	p := push(head)
	p.Ref = "refs/tags/v2.0.0"
	ids, outcome := g.onPush(t, "d-tag", p)
	if len(ids) != 1 {
		t.Fatalf("queued %v (%q), want one", ids, outcome)
	}
	if d := g.get(t, ids[0]); d.Label != "v2.0.0" || d.CommitSHA != head {
		t.Fatalf("deploy = label %q commit %s", d.Label, d.CommitSHA)
	}

	// Turned off, a push deploys again and a tag does not.
	g.must(t, admin, "environment.set_tags", map[string]any{"environmentId": g.env, "tags": ""})
	if got, why := g.affected(t, push(head)); len(got) == 0 {
		t.Fatalf("a push deployed nothing once tags were off: %q", why)
	}
	if got, _ := tagged("v2.1.0", head); len(got) != 0 {
		t.Fatalf("a tag deployed %v once tags were off", got)
	}
	for _, bad := range []string{"v[0-9]", "v?", "../x", "v**", "a b"} {
		if _, err := g.call(admin, "environment.set_tags", map[string]any{"environmentId": g.env, "tags": bad}); err == nil {
			t.Errorf("the pattern %q was accepted", bad)
		}
	}
}

// A tag on a commit older than what runs is refused: that is a rollback.
func TestATagOlderThanWhatRunsIsNotDeployed(t *testing.T) {
	g := setupGit(t)
	g.must(t, owner, "environment.set_tags", map[string]any{"environmentId": g.env, "tags": "v*"})
	live, old := commit('c'), commit('d')
	g.deployed(t, g.web, live, "succeeded", 0)
	g.gh.heads["main"] = live
	g.gh.compareBy[live+"..."+old] = "behind"
	p := push(old)
	p.Ref = "refs/tags/v1.0.0"
	if got, why := g.affected(t, p); len(got) != 0 || !strings.Contains(why, "older than what runs") {
		t.Fatalf("an old tag deployed %v (%q)", got, why)
	}
}
