// #1306 step 4c-2b: a made copy deploys the commit its preview is at, and
// the preview follows that deploy.
package previews_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

type deployCall struct {
	env uuid.UUID
	sha string
}

// deploying records each deploy the engine starts and answers with a
// deployment row of the copy (made directly, as the deploy engine would).
func (fl *follow) deploying(t *testing.T, fail error) *[]deployCall {
	t.Helper()
	var calls []deployCall
	fl.eng.Deploy = func(ctx context.Context, ws, env uuid.UUID, sha string) (uuid.UUID, error) {
		calls = append(calls, deployCall{env, sha})
		if fail != nil {
			return uuid.Nil, fail
		}
		id := uuid.Must(uuid.NewV7())
		_, err := fl.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_ids, trigger, commit_sha, snapshot, started_by)
			values ($1, $2, $3, '{}', 'preview', $4, '{}', 'test')`, id, ws, env, sha)
		return id, err
	}
	return &calls
}

func (fl *follow) deployment(t *testing.T, n int) uuid.UUID {
	t.Helper()
	var id *uuid.UUID
	_ = fl.pool.QueryRow(context.Background(), `select deployment_id from previews where number = $1`, n).Scan(&id)
	if id == nil {
		t.Fatalf("#%d has no deployment", n)
	}
	return *id
}

func (fl *follow) ends(t *testing.T, dep uuid.UUID, status, reason string) {
	t.Helper()
	if _, err := fl.pool.Exec(context.Background(), `update deployments set status = $2, reason = $3, finished_at = now() where id = $1`, dep, status, reason); err != nil {
		t.Fatal(err)
	}
}

func TestDeploy_InsideCopyDeploysItsHeadAndFollows(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	calls := fl.deploying(t, nil)
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	env, _ := fl.copyOf(t, 12)
	if s, why := fl.preview(t, 12); s != previews.StateBuilding || len(*calls) != 1 || (*calls)[0] != (deployCall{env, "aaaaaaa1"}) {
		t.Fatalf("state %q %q, deploys %v", s, why, *calls)
	}
	dep := fl.deployment(t, 12)
	fl.eng.CopiesDue(ctx) // still running: it waits, and deploys nothing more
	if s, _ := fl.preview(t, 12); s != previews.StateBuilding || len(*calls) != 1 {
		t.Fatalf("while deploying: %q, deploys %v", s, *calls)
	}
	fl.ends(t, dep, "succeeded", "")
	fl.eng.CopiesDue(ctx)
	if s, why := fl.preview(t, 12); s != previews.StateRunning || why != "" {
		t.Fatalf("after success: %q %q", s, why)
	}
	// A new commit deploys into the same copy, at that commit.
	fl.gh.prs[12] = open(12, "aaaaaaa2")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	if s, _ := fl.preview(t, 12); s != previews.StateBuilding || len(*calls) != 2 || (*calls)[1] != (deployCall{env, "aaaaaaa2"}) {
		t.Fatalf("new commit: %q, deploys %v", s, *calls)
	}
	fl.ends(t, fl.deployment(t, 12), "failed", "The build failed.")
	fl.eng.CopiesDue(ctx)
	if s, why := fl.preview(t, 12); s != previews.StateFailed || why != "The deploy failed: The build failed. It is tried again on the next push." {
		t.Fatalf("after failure: %q %q", s, why)
	}
}

func TestDeploy_CancelledOrGoneDeploy(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	calls := fl.deploying(t, nil)
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	fl.ends(t, fl.deployment(t, 12), "cancelled", "")
	fl.eng.CopiesDue(ctx)
	if s, why := fl.preview(t, 12); s != previews.StateFailed || !strings.Contains(why, "cancelled") {
		t.Fatalf("cancelled: %q %q", s, why)
	}
	// A deployment that is gone is deployed again.
	fl.gh.prs[12] = open(12, "aaaaaaa2")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	if _, err := fl.pool.Exec(ctx, `delete from deployments where id = $1`, fl.deployment(t, 12)); err != nil {
		t.Fatal(err)
	}
	fl.eng.CopiesDue(ctx) // back to making
	fl.eng.CopiesDue(ctx) // deployed again
	if s, _ := fl.preview(t, 12); s != previews.StateBuilding || len(*calls) != 3 || (*calls)[2].sha != "aaaaaaa2" {
		t.Fatalf("gone: %q, deploys %v", s, *calls)
	}
}

// An outside commit deploys only while an approval of exactly it is live.
func TestDeploy_OutsideOnlyOnALiveApprovalOfIt(t *testing.T) {
	fl := following(t)
	ctx := context.Background()
	fl.gh.prs[61] = fork(open(61, "bbbbbbb1"))
	fl.deliver(t, 61)
	fl.must(t, as(tenancy.RoleAdmin), "preview.allow", map[string]any{"previewId": fl.id(t, 61), "sha": "bbbbbbb1"})
	// The copy is made, then its approval lapses before it deploys.
	fl.eng.CopiesDue(ctx)
	if s, _ := fl.preview(t, 61); s != previews.StateMaking {
		t.Fatalf("not made: %q", s)
	}
	calls := fl.deploying(t, nil)
	if _, err := fl.pool.Exec(ctx, `update previews set approved_at = approved_at - interval '25 hours' where number = 61`); err != nil {
		t.Fatal(err)
	}
	fl.eng.CopiesDue(ctx)
	if s, _ := fl.preview(t, 61); s != previews.StateWaitingApproval || len(*calls) != 0 {
		t.Fatalf("deployed on a lapsed approval: %q, deploys %v", s, *calls)
	}
	// Allowed again: it deploys exactly the allowed commit.
	fl.must(t, as(tenancy.RoleAdmin), "preview.allow", map[string]any{"previewId": fl.id(t, 61), "sha": "bbbbbbb1"})
	fl.eng.CopiesDue(ctx)
	env, _ := fl.copyOf(t, 61)
	if s, why := fl.preview(t, 61); s != previews.StateBuilding || len(*calls) != 1 || (*calls)[0] != (deployCall{env, "bbbbbbb1"}) {
		t.Fatalf("allowed: %q %q, deploys %v", s, why, *calls)
	}
	// Its build_sha moved off the approved commit under it: no deploy.
	fl.ends(t, fl.deployment(t, 61), "succeeded", "")
	if _, err := fl.pool.Exec(ctx, `update previews set state = 'making', build_sha = 'bbbbbbb2', head_sha = 'bbbbbbb2' where number = 61`); err != nil {
		t.Fatal(err)
	}
	fl.eng.CopiesDue(ctx)
	if s, _ := fl.preview(t, 61); s != previews.StateWaitingApproval || len(*calls) != 1 {
		t.Fatalf("deployed an unapproved commit: %q, deploys %v", s, *calls)
	}
}

func TestDeploy_RefusedDeployFailsThePreview(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{deploys.ErrPreviewServer, "This server can't run previews"},
		{actions.Invalid("The preview has no parts to deploy."), "Could not deploy commit aaaaaaa: The preview has no parts to deploy."},
	} {
		fl := following(t)
		ctx := context.Background()
		fl.deploying(t, c.err)
		fl.gh.prs[12] = open(12, "aaaaaaa1")
		fl.deliver(t, 12)
		fl.eng.CopiesDue(ctx)
		if s, why := fl.preview(t, 12); s != previews.StateFailed || !strings.HasPrefix(why, c.want) {
			t.Fatalf("%v: %q %q", c.err, s, why)
		}
	}
	// Anything else is tried again on the next round.
	fl := following(t)
	ctx := context.Background()
	calls := fl.deploying(t, errors.New("connection reset"))
	fl.gh.prs[12] = open(12, "aaaaaaa1")
	fl.deliver(t, 12)
	fl.eng.CopiesDue(ctx)
	fl.eng.CopiesDue(ctx)
	if s, _ := fl.preview(t, 12); s != previews.StateMaking || len(*calls) != 2 {
		t.Fatalf("not tried again: %q, deploys %v", s, *calls)
	}
}
