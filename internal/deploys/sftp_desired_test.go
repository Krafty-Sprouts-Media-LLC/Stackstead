// #815: a server is sent the SFTP of a volume only while a part on it
// mounts that volume.
package deploys_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestDesired_SFTPOnlyForAVolumeHere(t *testing.T) {
	f := setup(t)
	h := newHelper()
	ctx := context.Background()
	data := deploys.VolumeName(f.env, "data")
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		SFTP: func(context.Context, db.Querier, uuid.UUID) ([]proto.SFTPAccess, error) {
			return []proto.SFTPAccess{{ID: "a", Volume: data, Port: 2222}, {ID: "b", Volume: "ss-vol-elsewhere", Port: 2223}}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	if _, err := f.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{volumes}', '[{"name": "data", "path": "/data"}]') where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	if d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deploy: %s %s", d.Status, d.Reason)
	}
	if err := e.PushDesired(ctx, f.serverID(t), nil); err != nil {
		t.Fatal(err)
	}
	d := h.lastDesired()
	if len(d.SFTP) != 1 || d.SFTP[0].ID != "a" || d.SFTP[0].Volume != data {
		t.Fatalf("sent %+v", d.SFTP)
	}
}
