-- The last lines of a copy that stopped or was replaced, kept 7 days so a
-- crash can be read after the copy is gone (#960). One row per copy; its
-- lines are cut to 200 lines and 64 KB, and a part keeps its newest 20
-- copies with lines and its newest 20 without (#1786), so a crash loop cannot
-- fill the disk. Secrets are masked when the lines are read, as for every
-- other output.

-- +goose Up
create table stopped_copies (
    service_id uuid not null,
    container  text not null,
    stopped_at timestamptz not null,
    server_id  uuid not null references servers (id) on delete cascade,
    exit_code  int,
    replaced   boolean not null default false,
    lines      jsonb not null,
    bytes      int not null,
    primary key (service_id, container, stopped_at)
);
create index stopped_copies_at on stopped_copies (stopped_at);

-- +goose Down
drop table stopped_copies;
