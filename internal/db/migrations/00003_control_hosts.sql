-- The dashboard's addresses, primary first. Older addresses stay listed so they
-- keep working and redirect to the primary one. Empty until the first start,
-- which seeds it from STACKSTEAD_PUBLIC_URL.

-- +goose Up
alter table instance add column public_hosts text[] not null default '{}';

-- +goose Down
alter table instance drop column public_hosts;
