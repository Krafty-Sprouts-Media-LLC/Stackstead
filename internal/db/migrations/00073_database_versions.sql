-- Database updates within a version (#710): a database runs a moving tag
-- (postgres:18, redis:8), and a server that already has it never gets the
-- newer minor's fixes. Kept here for each database part:
--   running      the exact version its helper last read ("18.1"), and when;
--   newest       the newest version of the same major in the registry, and
--                newest_ref, the tag pinned to that image's digest
--                ("18@sha256:..."), which an update deploys so that going back
--                to the image on the server stays possible; checked_at when
--                the registry was last asked;
--   dismissed    the newest version the owner chose Not now for: the line
--                comes back only for a newer one.

-- +goose Up
create table database_versions (
    service_id   uuid primary key references services (id) on delete cascade,
    running      text not null default '',
    running_at   timestamptz,
    newest       text not null default '',
    newest_ref   text not null default '',
    checked_at   timestamptz,
    dismissed    text not null default ''
);

-- +goose Down
drop table database_versions;
