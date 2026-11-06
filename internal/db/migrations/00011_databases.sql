-- Phase 2: which services use which managed database. A link fills in the
-- connection address (DATABASE_URL, REDIS_URL) for the service.

-- +goose Up
create table database_links (
    database_id uuid not null references services (id) on delete cascade,
    service_id  uuid not null references services (id) on delete cascade,
    created_at  timestamptz not null default now(),
    primary key (database_id, service_id)
);
create index database_links_service on database_links (service_id);

-- +goose Down
drop table database_links;
