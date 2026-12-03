-- A DNS record Stackstead made that the owner then deleted at Cloudflare is
-- not made again (#1249, the owner's decision): Stackstead stops managing it
-- ('removed') and offers to add it back. made says whether Stackstead has
-- seen its record in Cloudflare: only a record never made (Cloudflare refused
-- it, so the gap is Stackstead's own) is made by the next sync.

-- +goose Up
alter table dns_records drop constraint dns_records_state_check;
alter table dns_records add constraint dns_records_state_check check (state in ('ours', 'not-ours', 'failed', 'removed'));
alter table dns_records add column made boolean not null default false;
-- A row with an address and a domain had its record made ('failed' rows
-- too: a passing error since). A refused add's row has an address but no
-- domain: nothing moves it, and the sweep removes it.
update dns_records set made = true where state in ('ours', 'failed') and ip <> '';

-- +goose Down
-- Rows of records the owner removed go: 1.6.0 would make those again.
delete from dns_records where state = 'removed';
alter table dns_records drop column made;
alter table dns_records drop constraint dns_records_state_check;
alter table dns_records add constraint dns_records_state_check check (state in ('ours', 'not-ours', 'failed'));
