package agent

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// TestClickHouseHeavyLogsReal (#2509), on the real image as the others here:
//
//	STACKSTEAD_CLICKHOUSE_IMAGE=clickhouse/clickhouse-server:26.8 go test ./internal/agent -run TestClickHouseHeavyLogsReal -v
//
// A database from before 3.3.4 has the heavy logs on. Started again on the
// same data with them off, it writes no more of them, their tables are still
// there, and deleting them takes those tables and nothing else.
func TestClickHouseHeavyLogsReal(t *testing.T) {
	image := chImage(t)
	ctx := context.Background()
	p := startCHPart(t, image)
	run := execIn(p.d, p.name)
	made := func() []string {
		t.Helper()
		out, words := chLogsOf(ctx, run, false)
		if words != "" {
			t.Fatal(words)
		}
		return out.Tables
	}
	p.owner(t, "SELECT sum(number) FROM numbers(1000000)")
	time.Sleep(20 * time.Second) // the logs are written every 7.5 s
	p.owner(t, "SYSTEM FLUSH LOGS")
	if got := made(); len(got) != 0 {
		t.Fatalf("a new database writes %v", got)
	}
	if n := p.owner(t, "SELECT count() > 0 FROM system.query_log"); n != "1" {
		t.Fatal("the query log, which helps find a fault, is not kept")
	}

	// The tables an older one leaves, with one renamed by a version change.
	for _, l := range append(slices.Clone(proto.ClickHouseHeavyLogs), "metric_log_0") {
		p.owner(t, "CREATE TABLE system."+l+" (event_date Date, x String) ENGINE = MergeTree ORDER BY event_date")
		p.owner(t, "INSERT INTO system."+l+" SELECT today(), toString(number) FROM numbers(1000)")
	}
	p.owner(t, "CREATE TABLE system.my_metric_log (x UInt8) ENGINE = MergeTree ORDER BY x")
	p.owner(t, "CREATE TABLE default.metric_log (x UInt8) ENGINE = MergeTree ORDER BY x")
	out, words := chLogsOf(ctx, run, false)
	if words != "" || len(out.Tables) != len(proto.ClickHouseHeavyLogs)+1 || out.Bytes <= 0 {
		t.Fatalf("measured %+v %q", out, words)
	}
	if gone, words := chLogsOf(ctx, run, true); words != "" || gone.Bytes != out.Bytes {
		t.Fatalf("deleted %+v %q, want %+v", gone, words, out)
	}
	if got := made(); len(got) != 0 {
		t.Errorf("still there: %v", got)
	}
	if left := p.owner(t, "SELECT count() FROM system.tables WHERE name IN ('my_metric_log', 'query_log') AND database = 'system' OR name = 'metric_log' AND database = 'default'"); left != "3" {
		t.Errorf("something else was deleted: %s of 3 left", left)
	}
	time.Sleep(12 * time.Second)
	p.owner(t, "SYSTEM FLUSH LOGS")
	if got := made(); len(got) != 0 {
		t.Errorf("a log that is off made its table again: %v", strings.Join(got, ", "))
	}
}
