-- Whether a custom domain's record in Cloudflare is proxied (#1204, #1245):
-- set when the domain is added, then kept as Cloudflare last had it on each
-- sync. A tracked record that went missing at Cloudflare is made again by the
-- next sync, proxied as it was, so remaking it never exposes the server's
-- address behind a domain that was proxied. NULL is not known yet (rows from
-- before this column): such a record is not made again, and that is said.

-- +goose Up
alter table dns_records add column proxied boolean;

-- +goose Down
alter table dns_records drop column proxied;
