package agent

// The tables of ClickHouse's own heavy logs (#2509), measured or deleted as
// the owner. A version change renames a log's table and starts another
// (metric_log_0), so those are found too. Nothing else is ever named: the
// names come from the server, held to this pattern.

import (
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// chHeavyLog is a heavy log's table, or an older one of it.
var chHeavyLog = regexp.MustCompile(`^(` + strings.Join(proto.ClickHouseHeavyLogs, "|") + `)(_[0-9]+)?$`)

const chLogTables = "SELECT name, ifNull(total_bytes, 0) FROM system.tables WHERE database = 'system' AND name LIKE '%\\_log%' ORDER BY name"

// clickHouseLogs runs a JobClickHouseLogs.
func (r *Reconciler) clickHouseLogs(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(words string) proto.JobResult {
		res.OK, res.Message = false, words
		return res
	}
	if j.ClickHouseLogs == nil {
		return fail("The job names no database.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	name, err := r.runningContainer(ctx, j.ClickHouseLogs.ServiceID)
	if err != nil {
		return fail("The database is not running, so its logs cannot be looked at. Start it, then try again.")
	}
	if !waitClickHouse(ctx, ex, name) {
		return fail(ClickHouseStartingWords)
	}
	out, words := chLogsOf(ctx, execIn(ex, name), j.ClickHouseLogs.Drop)
	if words != "" {
		return fail(words)
	}
	res.ClickHouseLogs = &out
	return res
}

// chLogsOf measures the heavy logs' tables and, with drop, deletes them. A
// table a running log still writes to is made again by it, so drop is for
// logs that are off.
func chLogsOf(ctx context.Context, run DBExec, drop bool) (proto.ClickHouseLogsResult, string) {
	out := proto.ClickHouseLogsResult{Tables: []string{}}
	rows, err := chQuery(ctx, run, chLogTables)
	if err != nil {
		return out, "Could not read ClickHouse's own logs: " + err.Error()
	}
	for _, row := range rows {
		if len(row) != 2 || !chHeavyLog.MatchString(row[0]) {
			continue
		}
		n, _ := strconv.ParseInt(row[1], 10, 64)
		out.Tables, out.Bytes = append(out.Tables, row[0]), out.Bytes+n
	}
	if !drop {
		return out, ""
	}
	for _, t := range out.Tables {
		// ClickHouse refuses to drop a table over 50 GB without being told so
		// (max_table_size_to_drop); this is a log the person agreed to delete.
		if se, err := run(ctx, chClient("-q", "DROP TABLE IF EXISTS system."+t+" SYNC SETTINGS max_table_size_to_drop = 0"), nil, io.Discard); err != nil {
			return out, "Could not delete " + t + ": " + chError(se, err)
		}
	}
	return out, ""
}
