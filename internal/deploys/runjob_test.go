// Tests for RunJob, the engine's job call other packages use (backups): the
// result comes back, and the job's log lines reach the caller in order.
package deploys_test

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// loggingHelper answers every job with two log lines, then its result.
type loggingHelper struct{ eng *deploys.Engine }

func (h *loggingHelper) Send(_ context.Context, server uuid.UUID, typ string, body any) error {
	if typ != proto.TypeJob {
		return nil
	}
	j := body.(proto.Job)
	go func() {
		for _, line := range []string{"first", "second"} {
			raw, _ := json.Marshal(proto.JobLog{JobID: j.ID, StepKey: string(j.Kind), Lines: []string{line}})
			h.eng.HandleMessage(context.Background(), server, proto.Envelope{V: proto.Version, Type: proto.TypeJobLog, Body: raw})
		}
		raw, _ := json.Marshal(proto.JobResult{ID: j.ID, OK: true, Step: string(j.Kind), Backup: &proto.BackupResult{RepoBytes: 7}})
		h.eng.HandleMessage(context.Background(), server, proto.Envelope{V: proto.Version, Type: proto.TypeJobResult, Body: raw})
	}()
	return nil
}

func (h *loggingHelper) SendFrame(context.Context, uuid.UUID, uint32, []byte) error { return nil }

func TestRunJobRoutesLogsThenResult(t *testing.T) {
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	h := &loggingHelper{}
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: pool, Box: box, Hub: h})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	var lines []string
	res, err := e.RunJob(context.Background(), uuid.New(), proto.Job{ID: uuid.NewString(), Kind: proto.JobStorageCheck, Timeout: 1e9},
		func(l proto.JobLog) { lines = append(lines, l.Lines...) })
	if err != nil || !res.OK || res.Backup == nil || res.Backup.RepoBytes != 7 {
		t.Fatalf("res = %+v, %v", res, err)
	}
	if len(lines) != 2 || lines[0] != "first" || lines[1] != "second" {
		t.Fatalf("lines = %v", lines)
	}
}
