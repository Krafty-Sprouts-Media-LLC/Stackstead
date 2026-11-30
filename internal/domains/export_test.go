package domains

import "context"

// SyncAppRecords and SweepDomainRecords run the loop's DNS steps once (tests).
func (c *Certs) SyncAppRecords(ctx context.Context)     { c.syncAppRecords(ctx) }
func (c *Certs) SweepDomainRecords(ctx context.Context) { c.sweepDomainRecords(ctx) }
func (c *Certs) SweepCertificates(ctx context.Context)  { c.sweepCertificates(ctx) }
