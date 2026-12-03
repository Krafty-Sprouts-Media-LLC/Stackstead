package domains

import "context"

// SyncAppRecords and SweepDomainRecords run the loop's DNS steps once (tests).
func (c *Certs) SyncAppRecords(ctx context.Context)     { c.syncAppRecords(ctx) }
func (c *Certs) SweepDomainRecords(ctx context.Context) { c.sweepDomainRecords(ctx) }
func (c *Certs) SweepCertificates(ctx context.Context)  { c.sweepCertificates(ctx) }

// SweepAfterRemove runs the sweep domain.remove starts after its commit (tests).
func (c *Certs) SweepAfterRemove(ctx context.Context) { c.sweepAfterRemove(ctx) }

// WaitBackground waits for the DNS work actions start after they commit.
func (c *Certs) WaitBackground() { c.bg.Wait() }
