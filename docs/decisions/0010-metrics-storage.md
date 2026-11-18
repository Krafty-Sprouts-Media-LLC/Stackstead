# 0010: Charts read minute and hour roll-ups in PostgreSQL

**Context.** Decision 0002 kept 15-second server samples for 30 days and said to revisit before Phase 5, when per-app and per-site figures arrive. Phase 5 adds a sample for every app and every site address every 15 seconds. Kept raw for 30 days, a server with 20 apps would write about 3.5 million rows a month for apps alone, and a 30-day chart would average 172,800 rows per line. The control server must still run on a small machine (2 vCPU, 4 GB) and must not need another service to install or back up.

**Decision.**
1. **Raw samples are kept 2 hours.** Server samples stay in `server_metrics`; app samples go to `container_samples` and site samples to `site_samples`.
2. **Every minute, finished minutes become one row a minute** in `metric_rollups`, keeping the **average, the peak and the sum** of each series. Minute rows are kept **7 days**.
3. **Finished hours become one row an hour**, kept **30 days**.
4. **A chart asks for a range** (1 h, 6 h, 24 h, 7 d or 30 d) and gets at most 120 points:
   - 1 h, 6 h and 24 h read minute rows;
   - 7 d and 30 d read hour rows;
   - the last five minutes, not rolled up yet, are read from the raw samples.
5. **A bucket with no samples is a gap**, never a zero.
6. **An app's figures add up its copies on every server.** A site's request counts add up its addresses, and its response times are averaged weighted by requests.
7. **History is kept.** The migration that adds the roll-ups first rolls up the 30 days of server samples already stored, before their retention drops to 2 hours.

**Why not a time-series database** (VictoriaMetrics, TimescaleDB, Prometheus)?
- Each is another service to install, upgrade, back up and restore, on a control server that may share a small machine with apps.
- The numbers do not need one. With 20 servers and 200 apps, the roll-ups hold about 14 million minute rows and 2 million hour rows. A chart reads at most 10,080 minute rows or 720 hour rows per line.
- The peak column keeps what averaging would hide: a one-minute CPU spike still shows on a 30-day chart.
- ServerOS, the closest reference, does the same: one row a minute with an average and a peak, and a 120-point cap per chart.

**Revisit** if a 30-day chart takes more than 300 ms with 50 servers, or if the hosted offer needs months of history. The candidates are the same as in 0002.

**Consequences.**
- Live detail finer than a minute exists for 2 hours only.
- A chart's most recent minutes lag by at most a minute until they are rolled up; the raw read covers that.
- Prune runs hourly; the roll-up runs every minute.
