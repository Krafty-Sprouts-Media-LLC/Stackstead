// Tests for the helper following a service's output.
package agent_test

import (
	"context"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestFollowLogs_SendsEachCopysLines(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 2)
	_ = r.Apply(context.Background(), desired(1, web))
	var mu sync.Mutex
	got := map[string]bool{}
	stop := r.FollowLogs(context.Background(), web.ID, func(ll proto.LogLines) error {
		mu.Lock()
		defer mu.Unlock()
		for _, l := range ll.Lines {
			got[l.Text] = true
		}
		return nil
	})
	defer stop()
	waitUntil(t, func() bool {
		mu.Lock()
		defer mu.Unlock()
		return got["hello from "+proto.ContainerName(web, 1)] && got["hello from "+proto.ContainerName(web, 2)]
	})
}
