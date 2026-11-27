// Name this moment on the helper (Phase 9 point-in-time, task 4): a restore
// point with Stackstead's own name, given to psql as a variable it quotes,
// then the WAL file switched; a name Stackstead does not make is refused
// before anything runs.
package agent_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const point = "stackstead-0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b"

func momentJob(h *helperWorld, p string) proto.JobResult {
	return h.r.RunJob(context.Background(), proto.Job{ID: "m1", Kind: proto.JobDBQuery, Timeout: time.Minute,
		DBQuery: &proto.DBQueryJob{Database: proto.DBRef{ServiceID: "db1", Engine: "postgres", User: "shop", Name: "orders"}, Mode: proto.DBQueryMoment, Point: p}})
}

func TestNameMomentMakesARestorePoint(t *testing.T) {
	h := newHelperWorld(t)
	h.d.execOut = func(cmd []string) (string, bool) {
		return "0/5000028\t000000010000000000000005\t2026-11-27T05:40:01.123456Z\n0/5000110\n", cmd[0] == "psql"
	}
	res := momentJob(h, point)
	if !res.OK || res.DBQuery == nil || res.DBQuery.Moment == nil {
		t.Fatalf("res = %+v", res)
	}
	m := res.DBQuery.Moment
	if m.LSN != "0/5000028" || m.WALFile != "000000010000000000000005" || !m.At.Equal(time.Date(2026, 11, 27, 5, 40, 1, 123456000, time.UTC)) {
		t.Fatalf("moment = %+v", m)
	}
	cmd := h.d.findExec("psql")
	if !slices.Contains(cmd, "point="+point) || !slices.Contains(cmd, "-U") || !slices.Contains(cmd, "shop") || !slices.Contains(cmd, "orders") {
		t.Fatalf("command = %v", cmd)
	}
	sql := string(h.d.stdins[len(h.d.stdins)-1])
	if !strings.Contains(sql, "pg_create_restore_point(:'point')") || !strings.Contains(sql, "pg_switch_wal()") || strings.Contains(sql, point) {
		t.Fatalf("sql = %s", sql)
	}
}

func TestNameMomentRefusesAnotherName(t *testing.T) {
	for _, p := range []string{"Before the import", "stackstead-x'); drop table orders; --", "", point + "x"} {
		h := newHelperWorld(t)
		if res := momentJob(h, p); res.OK || len(h.d.execs) != 0 {
			t.Fatalf("%q: ok %v, commands %v", p, res.OK, h.d.execs)
		}
	}
}
