// Tests for checking a copy: the same count of every table (and its newest
// row) on both sides, run as the same query text, and the same files.
package agent_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// tablesJSON is the Dokploy side's list of tables: schema, table, first
// timestamp column ("" for none). One name is hostile.
const tablesJSON = `[["public","orders","created_at"],["public","tags",""],["public","x\"; drop table orders; --",""]]`

func checkJob(r *agent.Reconciler, w *sshWorld, items ...proto.ImportItem) proto.JobResult {
	return r.RunJob(context.Background(), proto.Job{ID: "j1", Kind: proto.JobImportCheck, Timeout: time.Minute,
		Import: &proto.ImportJob{Address: w.addr, MoveID: moveID, PrivateKey: w.private, Fingerprint: w.fingerprint, Items: items}})
}

func pgCheckWorld(t *testing.T, here string) (*agent.Reconciler, *importDocker, *sshWorld) {
	t.Helper()
	r, d, w := newImportWorld(t, nil)
	w.answerIn = func(cmd, in string) (string, int) {
		w.mu.Lock()
		w.stdin = append(w.stdin, in)
		w.mu.Unlock()
		switch {
		case strings.Contains(cmd, "datistemplate"):
			return "shop\n", 0
		case strings.Contains(cmd, "pg_attribute"):
			return tablesJSON + "\n", 0
		case strings.Contains(in, "count(*)"):
			return `[["public.orders",42,"2026-11-18 10:00:00+00"],["public.tags",7,null],["public.x\"; drop table orders; --",0,null]]` + "\n", 0
		}
		return "", 1
	}
	d.execOut = func(cmd []string) (string, bool) {
		if slices.Contains(cmd, "-f") {
			return here + "\n", true
		}
		return "", false
	}
	return r, d, w
}

var pgItem = proto.ImportItem{ID: "pg", Kind: "postgres", Container: "db-z9.1.abc", User: "shop", DBName: "shop", Into: "db1"}

func TestCheckCountsEveryTable(t *testing.T) {
	r, _, w := pgCheckWorld(t, `[["public.orders",41,"2026-11-18 09:00:00+00"],["public.tags",7,null],["public.x\"; drop table orders; --",0,null]]`)
	res := checkJob(r, w, pgItem)
	if !res.OK || res.Import == nil {
		t.Fatalf("result = %+v", res)
	}
	got := map[string]proto.ImportCount{}
	for _, c := range res.Import.Counts {
		got[c.What] = c
	}
	if o := got["shop.public.orders"]; o.Item != "pg" || o.There != 42 || o.Here != 41 {
		t.Fatalf("orders = %+v (all %+v)", o, res.Import.Counts)
	}
	if tg := got["shop.public.tags"]; tg.There != 7 || tg.Here != 7 || len(got) != 3 {
		t.Fatalf("counts = %+v", res.Import.Counts)
	}
}

func TestCheckNewestRow(t *testing.T) {
	r, _, w := pgCheckWorld(t, `[["public.orders",42,"2026-11-18 09:00:00+00"],["public.tags",7,null],["public.x\"; drop table orders; --",0,null]]`)
	res := checkJob(r, w, pgItem)
	for _, c := range res.Import.Counts {
		if c.What == "shop.public.orders" && (c.NewestThere != "2026-11-18 10:00:00+00" || c.NewestHere != "2026-11-18 09:00:00+00") {
			t.Fatalf("orders = %+v", c)
		}
		if c.What == "shop.public.tags" && (c.NewestThere != "" || c.NewestHere != "") {
			t.Fatalf("tags = %+v", c)
		}
	}
}

func TestCheckSameQueryBothSides(t *testing.T) {
	r, d, w := pgCheckWorld(t, `[]`)
	checkJob(r, w, pgItem)
	var local string
	for i, c := range d.execs {
		if slices.Contains(c, "-f") {
			local = string(d.stdins[i])
		}
	}
	if !strings.Contains(local, "count(*)") {
		t.Fatal("the count did not run here, on standard input")
	}
	if !slices.Contains(w.stdin, local) {
		t.Fatalf("the Dokploy side did not read the same query on standard input: %q", local)
	}
	for _, c := range w.commands() {
		if strings.Contains(c, "count(*)") {
			t.Fatalf("the query went in the command line, where a long one does not fit: %.80q", c)
		}
	}
	if !strings.Contains(local, `"x""; drop table orders; --"`) || !strings.Contains(local, `'public.x"; drop table orders; --'`) {
		t.Fatalf("the hostile name is not quoted: %s", local)
	}
}

func TestCheckFiles(t *testing.T) {
	r, d, w := newImportWorld(t, func(cmd string) (string, int) {
		if strings.HasPrefix(cmd, "find '/var/lib/docker/volumes/web-uploads/_data' -type f") {
			return "12 4096\n", 0
		}
		return "", 1
	})
	d.shotOut = "11 4000\n"
	res := checkJob(r, w, proto.ImportItem{ID: "v", Kind: "volume", Name: "web-uploads", Into: "ss-vol-abc-uploads"})
	if !res.OK {
		t.Fatalf("result = %+v", res)
	}
	got := map[string]proto.ImportCount{}
	for _, c := range res.Import.Counts {
		got[c.What] = c
	}
	if got["files"].There != 12 || got["files"].Here != 11 || got["bytes"].There != 4096 || got["bytes"].Here != 4000 {
		t.Fatalf("counts = %+v", res.Import.Counts)
	}
	if len(d.shots) != 1 || d.shots[0].Mounts[0].Volume != "ss-vol-abc-uploads" || !strings.Contains(strings.Join(d.shots[0].Cmd, " "), "find /data -type f") {
		t.Fatalf("local count = %+v", d.shots)
	}
}
