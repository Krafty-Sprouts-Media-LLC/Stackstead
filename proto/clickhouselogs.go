// ClickHouse's own heavy logs (#2509): tables it writes about itself, some
// with thousands of columns, whose merging takes memory the apps' questions
// need. Stackstead turns them off in the settings file; what they wrote stays
// on the disk, and is still merged, until it is deleted.
package proto

// JobClickHouseLogs measures the tables of the logs that are turned off, or
// deletes them.
const JobClickHouseLogs JobKind = "clickHouseLogs"

// ClickHouseHeavyLogs are the logs Stackstead turns off. ClickHouse's own
// advice for under 16 GB of memory names the first four; query_metric_log is
// as wide as metric_log (1,566 columns in 26.8), and its merges took more.
var ClickHouseHeavyLogs = []string{"metric_log", "asynchronous_metric_log", "trace_log", "text_log", "query_metric_log"}

// ClickHouseLogsJob is a JobClickHouseLogs's work: ServiceID is the database
// part, and Drop deletes the tables instead of only measuring them.
type ClickHouseLogsJob struct {
	ServiceID string `json:"serviceId"`
	Drop      bool   `json:"drop,omitempty"`
}

// ClickHouseLogsResult is what the tables take on the disk; after Drop, what
// they took.
type ClickHouseLogsResult struct {
	Tables []string `json:"tables"`
	Bytes  int64    `json:"bytes"`
}
