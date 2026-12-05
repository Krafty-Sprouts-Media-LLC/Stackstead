-- +goose Up
-- #227 (design 0018): whose each anonymous volume is. The helper reports
-- each copy's anonymous volumes and the folder each is mounted at; a row
-- stays after the copy is removed, so a stopped part's data keeps its owner.
-- Rows go only when the part is deleted and its deleted-app backups are gone.
create table part_volumes_seen (
    service_id uuid not null,
    server_id  uuid not null references servers (id) on delete cascade,
    folder     text not null,
    volume     text not null,
    first_seen timestamptz not null,
    last_seen  timestamptz not null,
    primary key (service_id, server_id, folder, volume)
);
create index part_volumes_seen_server on part_volumes_seen (server_id, volume);

-- +goose Down
drop table if exists part_volumes_seen;
