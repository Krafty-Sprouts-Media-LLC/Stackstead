# 0002: Phase 1 metrics are stored in PostgreSQL

**Context.** The design leaves the metrics store to the builder, within limits: it must run on a 2 vCPU / 4 GB control server and answer 1 h to 30 d ranges quickly.

**Decision.**
- Phase 1 stores 15-second server samples in the `server_metrics` table.
- Range queries use `date_bin` buckets. Each range has a fixed point count, and empty buckets come back as gaps (null), never zeros.
- Samples older than 30 days are pruned hourly.

**Revisit** before Phase 5 if a 30-day query over 20 servers takes more than 300 ms, or when per-container and per-request metrics arrive. Candidates: downsampled rollup tables, or a lightweight time-series database such as VictoriaMetrics single-node.

**Consequences.** No extra service to run or back up in Phase 1.
