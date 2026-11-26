// Tests for restarting a part on the helper: copies restart one at a time as
// the saved desired state has them, and the first copy that does not come
// back ends the job with the others untouched.
package agent_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRestart_EachCopyInTurnWithItsCheck(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	web := svc("aaaaaaaa-0000", "web:v1", 2)
	_ = r.Apply(ctx, desired(1, web))
	one, two := proto.ContainerName(web, 1), proto.ContainerName(web, 2)
	f.mu.Lock()
	f.calls = nil
	f.mu.Unlock()

	// Only the ID is read: the helper restarts what it runs, not what the job says.
	res := r.RunJob(ctx, job(proto.JobRestart, proto.DesiredService{ID: web.ID, Image: "other:v9"}))
	if !res.OK {
		t.Fatalf("restart = %+v", res)
	}
	want := []string{"restart " + one, "health " + one, "restart " + two, "health " + two}
	if !slices.Equal(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
	if got := f.names(web.ID); !slices.Equal(got, []string{one, two}) {
		t.Fatalf("copies after = %v, want the same two containers", got)
	}
}

func TestRestart_FirstUnhealthyCopyStopsTheRest(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	web := svc("aaaaaaaa-0000", "web:v1", 2)
	_ = r.Apply(ctx, desired(1, web))
	f.healthErr = errors.New("the copy did not answer")
	res := r.RunJob(ctx, job(proto.JobRestart, web))
	if res.OK || !strings.Contains(res.Message, "not healthy") || !strings.Contains(res.Message, "The other copy was not restarted and keeps running") {
		t.Fatalf("restart = %+v", res)
	}
	if n := f.countCalls("restart "); n != 1 {
		t.Fatalf("restarted %d copies, want only the first", n)
	}
}

func TestRestart_Refusals(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	cron := svc("cccccccc-0000", "jobs:v1", 1)
	cron.Schedule = "0 * * * *"
	_ = r.Apply(ctx, desired(1, web, cron))

	cases := map[string]proto.DesiredService{
		"does not run on this server": {ID: "unknown"},
		"scheduled job":               cron,
	}
	for want, s := range cases {
		if res := r.RunJob(ctx, job(proto.JobRestart, s)); res.OK || !strings.Contains(res.Message, want) {
			t.Fatalf("%s: %+v", want, res)
		}
	}
	// A deploy under way holds the part: a restart would fight it.
	r.Hold(svc(web.ID, "web:v2", 1), agent.DeployHold)
	if res := r.RunJob(ctx, job(proto.JobRestart, web)); res.OK || !strings.Contains(res.Message, "deploy of") {
		t.Fatalf("held: %+v", res)
	}
	r.Release(web.ID)
	// Nothing running: nothing to restart, and the server heals it on its own.
	_ = f.Stop(ctx, proto.ContainerName(web, 1), 0)
	if res := r.RunJob(ctx, job(proto.JobRestart, web)); res.OK || !strings.Contains(res.Message, "No copy") {
		t.Fatalf("stopped: %+v", res)
	}
	if n := f.countCalls("restart "); n != 0 {
		t.Fatalf("a refused restart restarted %d copies", n)
	}
}
