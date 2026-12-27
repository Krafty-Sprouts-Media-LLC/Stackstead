// #2509: a running ClickHouse's heavy logs are turned off with one restart,
// after a backup, and what they wrote goes only when the person said so.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestClickHouseLogsOff(t *testing.T) {
	for _, c := range []struct {
		name      string
		deleteOld bool
	}{{"keeps what they wrote", false}, {"deletes what they wrote", true}} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t)
			ctx := context.Background()
			h := newHelper()
			var backedUp []uuid.UUID
			jobsAtBackup := -1
			e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
				BackupFirst: func(_ context.Context, _, db uuid.UUID) error {
					backedUp = append(backedUp, db)
					h.mu.Lock()
					jobsAtBackup = slices.IndexFunc(h.steps, func(s string) bool { return s == string(proto.JobStart) })
					h.mu.Unlock()
					return nil
				}})
			if err != nil {
				t.Fatal(err)
			}
			h.eng = e
			e.RegisterActions(f.reg)
			databases.RegisterActions(f.reg, f.box)
			id := f.must(t, owner, "database.create", map[string]any{"environmentId": f.env, "name": "events", "engine": "clickhouse", "version": "26.8"})["id"].(uuid.UUID)
			if d := f.deploy(t, e, deploys.Request{ServiceID: &id, Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
				t.Fatalf("first deploy: %s %s", d.Status, d.Reason)
			}
			// New ones start with them off.
			if _, err := f.call(owner, "database.clickhouse.logs_off", map[string]any{"databaseId": id}); err == nil || !strings.Contains(err.Error(), "off already") {
				t.Fatalf("on a new database: %v", err)
			}
			// One from before: its running file has them on.
			file := func(d proto.Desired) string {
				s, _ := desiredHas(d, id)
				for _, fl := range s.Files {
					if fl.Path == proto.ClickHouseConfigFile {
						return string(fl.Content)
					}
				}
				return ""
			}
			before := file(h.lastDesired())
			for _, l := range proto.ClickHouseHeavyLogs {
				before = strings.Replace(before, "  <"+l+" remove=\"1\"/>\n", "  <"+l+">\n    <ttl>event_date + INTERVAL 7 DAY DELETE</ttl>\n  </"+l+">\n", 1)
			}
			if err := variables.ReplaceNext(ctx, f.pool, f.box, f.ws, id, "CLICKHOUSE_CONFIG", before); err != nil {
				t.Fatal(err)
			}
			if d := f.deploy(t, e, deploys.Request{ServiceID: &id, Tag: "26.8", Trigger: deploys.TriggerDashboard, IncludeStaged: true}); d.Status != deploys.StatusSucceeded {
				t.Fatalf("the older file: %s %s", d.Status, d.Reason)
			}
			h.mu.Lock()
			h.steps, h.jobs, h.servers = nil, nil, nil
			h.mu.Unlock()
			backedUp = nil

			out := f.must(t, owner, "database.clickhouse.logs_off", map[string]any{"databaseId": id, "deleteOld": c.deleteOld})
			d, err := e.Wait(ctx, out["deploymentId"].(uuid.UUID))
			if err != nil || d.Status != deploys.StatusSucceeded {
				t.Fatalf("deploy: %+v %v", d, err)
			}
			if !databases.ClickHouseLogsOff(file(h.lastDesired())) {
				t.Error("it runs with a heavy log on")
			}
			if len(backedUp) != 1 || backedUp[0] != id || jobsAtBackup != -1 {
				t.Errorf("backed up %v, with the new copy started at step %d; want it once, before", backedUp, jobsAtBackup)
			}
			deletes := func() (n int) {
				h.mu.Lock()
				defer h.mu.Unlock()
				for _, j := range h.jobs {
					if j.Kind == proto.JobClickHouseLogs && j.ClickHouseLogs.Drop && j.ClickHouseLogs.ServiceID == id.String() {
						n++
					}
				}
				return n
			}
			want := 0
			if c.deleteOld {
				want = 1
			}
			for end := time.Now().Add(3 * time.Second); deletes() < want && time.Now().Before(end); {
				time.Sleep(20 * time.Millisecond)
			}
			if !c.deleteOld {
				time.Sleep(300 * time.Millisecond)
			}
			if n := deletes(); n != want {
				t.Errorf("deleted their tables %d times, want %d", n, want)
			}
		})
	}
	f := setup(t)
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: newHelper()})
	if err != nil {
		t.Fatal(err)
	}
	e.RegisterActions(f.reg)
	if _, err := f.call(owner, "database.clickhouse.logs_off", map[string]any{"databaseId": f.web}); err == nil || !strings.Contains(err.Error(), "not a ClickHouse") {
		t.Errorf("on an app part: %v", err)
	}
	if _, err := f.call(dev, "database.clickhouse.logs_off", map[string]any{"databaseId": f.web}); err == nil {
		t.Error("a developer restarted a database")
	}
}
