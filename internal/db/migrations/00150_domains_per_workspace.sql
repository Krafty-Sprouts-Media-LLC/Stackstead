-- A domain is unique in its workspace, not across the installation (#104):
-- one workspace can no longer hold a name before its owner adds it, or learn
-- from a refusal which names another workspace uses. Two workspaces may both
-- add a name; visitors reach the one its DNS points at, and only that one
-- gets its certificate. The DNS records Stackstead keeps are per workspace
-- too, so one workspace's record of a name is never another's to rewrite.
-- The index keeps its name: domain.add knows a doubled name by it.

-- +goose Up
drop index domains_host;
create unique index domains_host on domains (workspace_id, lower(host));

alter table dns_records drop constraint dns_records_pkey;
alter table dns_records add primary key (workspace_id, host);
-- The key starts with the workspace now, so this index says nothing more.
drop index dns_records_workspace;

-- +goose Down
-- A name two workspaces hold is kept for the one that had it first.
delete from dns_records r using dns_records o
    where o.host = r.host and (o.updated_at, o.workspace_id) < (r.updated_at, r.workspace_id);
delete from domains d using domains o
    where lower(o.host) = lower(d.host) and (o.created_at, o.id) < (d.created_at, d.id);
create index dns_records_workspace on dns_records (workspace_id);
alter table dns_records drop constraint dns_records_pkey;
alter table dns_records add primary key (host);
drop index domains_host;
create unique index domains_host on domains (lower(host));
