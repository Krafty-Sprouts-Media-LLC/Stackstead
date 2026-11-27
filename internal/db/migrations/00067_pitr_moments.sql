-- +goose Up
-- Named moments (Phase 9 point-in-time, task 4; design 5.4): a restore
-- point a person, or Stackstead before a deploy's release step, named. It is
-- stored only once the WAL file it is in was confirmed sent. lsn is where to
-- stop when restoring to it. by_user is null for Stackstead's own.
create table pitr_moments (
    id            uuid primary key,
    workspace_id  uuid not null references workspaces (id) on delete cascade,
    service_id    uuid not null,
    generation_id uuid not null references pitr_generations (id) on delete cascade,
    name          text not null,
    lsn           text not null,
    wal_file      text not null,
    at            timestamptz not null,
    by_user       uuid references users (id) on delete set null,
    by_label      text not null default '',
    automatic     boolean not null default false,
    created_at    timestamptz not null default now()
);
create unique index pitr_moments_name on pitr_moments (service_id, lower(name));
create index pitr_moments_service on pitr_moments (service_id, at desc);

-- +goose Down
drop table pitr_moments;
