package uptime

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// tickEvery is how often due checks are looked for; each check is due every
// minute, and 30 seconds after a first failure.
const tickEvery = 10 * time.Second

// Run keeps the checks in step with the apps' addresses and looks over the
// check-ins every minute,
// checks what is due every 10 seconds, writes the daily rows hourly and reads
// certificates daily, until ctx ends.
func Run(ctx context.Context, pool *pgxpool.Pool, p *Prober, logf func(string, ...any)) {
	t := time.NewTicker(tickEvery)
	defer t.Stop()
	var synced, rolled, certs time.Time
	for {
		now := time.Now()
		if now.Sub(synced) >= time.Minute {
			if err := Sync(ctx, pool); err != nil && ctx.Err() == nil {
				logf("uptime: could not follow the apps' addresses: %v", err)
			}
			if err := CheckinTick(ctx, pool, p.Alerts, p.Gate, now); err != nil && ctx.Err() == nil {
				logf("uptime: could not look over the check-ins: %v", err)
			}
			synced = now
		}
		if err := p.Tick(ctx); err != nil && ctx.Err() == nil {
			logf("uptime: %v", err)
		}
		if now.Sub(rolled) >= time.Hour {
			if err := Rollup(ctx, pool, now); err != nil && ctx.Err() == nil {
				logf("uptime: could not write the daily rows: %v", err)
			}
			rolled = now
		}
		if now.Sub(certs) >= 24*time.Hour {
			if err := p.CertCheck(ctx); err != nil && ctx.Err() == nil {
				logf("uptime: could not read certificates: %v", err)
			}
			certs = now
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
