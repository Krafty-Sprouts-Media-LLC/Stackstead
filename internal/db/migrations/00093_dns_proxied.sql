-- The Cloudflare proxy setting a custom domain's record was added with
-- (#1204): a record Stackstead tracks that went missing at Cloudflare is made
-- again by the next sync, proxied as it was asked for, so remaking it never
-- exposes the server's address behind a domain that was proxied.

-- +goose Up
alter table dns_records add column proxied boolean not null default false;

-- +goose Down
alter table dns_records drop column proxied;
