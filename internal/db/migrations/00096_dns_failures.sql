-- How many Cloudflare calls in a row failed for a DNS record Stackstead
-- keeps (#1249): one failure is tried again without being shown on the
-- address; the second in a row shows it as failed. A call that works
-- clears it.

-- +goose Up
alter table dns_records add column failures integer not null default 0;

-- +goose Down
alter table dns_records drop column failures;
