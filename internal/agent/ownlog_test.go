// Tests for the helper's own-log jobs (#880).
package agent

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestOwnLogJobSearchesTheHelpersOwnLog(t *testing.T) {
	own := logkeep.NewOwn(t.TempDir(), "helper")
	_, _ = own.Write([]byte("Docker is not available (no socket), so this server cannot run apps.\nfine\n"))
	_ = own.Store.Flush()
	now := time.Now()
	q := proto.LogQuery{From: now.Add(-time.Hour), To: now.Add(time.Hour), Text: "docker"}
	res := OwnLogJob(context.Background(), own, proto.Job{ID: "j", Kind: proto.JobOwnLogSearch, Logs: &q})
	if !res.OK || res.Logs == nil || len(res.Logs.Lines) != 1 {
		t.Fatalf("search = %+v", res)
	}
	a := proto.LogQuery{Around: res.Logs.Lines[0].Cursor}
	res = OwnLogJob(context.Background(), own, proto.Job{ID: "k", Kind: proto.JobOwnLogAround, Logs: &a})
	if !res.OK || len(res.Logs.Lines) != 2 {
		t.Fatalf("around = %+v", res)
	}
	if res := OwnLogJob(context.Background(), nil, proto.Job{ID: "l", Kind: proto.JobOwnLogSearch, Logs: &q}); res.OK {
		t.Fatal("a helper keeping no log answered")
	}
}
