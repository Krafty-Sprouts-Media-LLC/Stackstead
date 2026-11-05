// Package metrics stores server samples sent by helpers and answers range
// queries for the dashboard charts.
package metrics

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
)

// Insert stores one sample. A repeated sample (same server and time, for
// example resent after a reconnect) is ignored.
func Insert(ctx context.Context, q db.Querier, serverID uuid.UUID, m proto.Metrics) error {
	_, err := q.Exec(ctx,
		`insert into server_metrics (server_id, at, cpu_pct, mem_used_bytes, disk_used_bytes, load1, load5, load15, net_rx_bps, net_tx_bps)
		 values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) on conflict (server_id, at) do nothing`,
		serverID, m.At, m.CPUPct, int64(m.MemUsedBytes), int64(m.DiskUsedBytes), m.Load1, m.Load5, m.Load15,
		int64(m.NetRxBps), int64(m.NetTxBps))
	return err
}
