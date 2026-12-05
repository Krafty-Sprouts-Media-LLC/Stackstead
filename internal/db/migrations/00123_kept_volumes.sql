-- +goose Up
-- #227 (design 0018): volumes a person marked Keep on a server's list of
-- volumes nothing uses. They leave the list for good, until undone.
create table kept_volumes (
    server_id uuid not null references servers (id) on delete cascade,
    name      text not null,
    kept_by   uuid references users (id) on delete set null,
    kept_at   timestamptz not null default now(),
    primary key (server_id, name)
);

-- +goose Down
drop table if exists kept_volumes;
