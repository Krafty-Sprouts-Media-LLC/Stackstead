-- The DNS records Stackstead makes in a connected Cloudflare zone: an app's
-- address under the workspace's app domain ('app'), and a domain added to a
-- service ('domain'). Kept so that:
--   - a record left behind (its app, domain, app domain or server gone) is
--     removed, while it is still Stackstead's and still points at the IP it
--     set, so a released IP someone else gets cannot take the name (#559);
--   - an app-domain address whose record Stackstead could not make (the name
--     already has someone else's record) is not shown as the app's address
--     (#562).
-- state is 'ours' (made or kept by Stackstead), 'not-ours' (another record
-- holds the name) or 'failed' (Cloudflare refused); detail says why.

-- +goose Up
create table dns_records (
    host         text primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    kind         text not null check (kind in ('app', 'domain')),
    ip           text not null default '',
    state        text not null check (state in ('ours', 'not-ours', 'failed')),
    detail       text not null default '',
    updated_at   timestamptz not null default now()
);
create index dns_records_workspace on dns_records (workspace_id);

-- +goose Down
drop table dns_records;
