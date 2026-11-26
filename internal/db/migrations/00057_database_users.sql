-- Phase 9 database tools, task 7: each linked app its own PostgreSQL user.
-- One row per user Stackstead made for an app in a database: its name, its
-- password sealed like the other secrets, whether it is the one the app's
-- address uses, when it was made in the database, and the last sign-in
-- proof from the app's side. A link has at most two (they take turns when
-- the password changes), one active. A user whose link went away keeps its
-- row, with unlinked_at, until the app's next deploy no longer uses it; a
-- user whose app was deleted keeps its row (service_id null) until it is
-- removed from the database.

-- +goose Up
create table database_users (
    id              uuid primary key,
    workspace_id    uuid not null references workspaces (id) on delete cascade,
    database_id     uuid not null references services (id) on delete cascade,
    service_id      uuid references services (id) on delete set null,
    name            text not null,
    password_sealed bytea not null,
    active          boolean not null default true,
    made_at         timestamptz,
    proof_at        timestamptz,
    proved_at       timestamptz,
    proof_error     text not null default '',
    unlinked_at     timestamptz,
    created_at      timestamptz not null default now(),
    unique (database_id, name)
);
create unique index database_users_active on database_users (database_id, service_id) where active;

-- +goose Down
drop table database_users;
