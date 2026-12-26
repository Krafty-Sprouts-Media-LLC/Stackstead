-- #2452 An AI asks for a change; a person approves it, and it runs as that
-- person. What it asks for, what it changes and how to undo it are sealed:
-- they can hold variable values.

-- +goose Up
create table ai_requests (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    project_id   uuid references projects (id) on delete cascade, -- the app it is about; null: a server or a new app
    source       text not null check (source in ('assistant', 'mcp')),
    client       text not null default '',                        -- the AI client's name
    token_id     uuid,                                            -- the key or sign-in it came by
    user_id      uuid not null references users (id) on delete cascade, -- the person the AI acts for
    title        text not null,
    min_role     text not null,                                   -- who may approve it
    sealed       bytea not null,
    state        text not null default 'waiting' check (state in ('waiting', 'running', 'done', 'failed', 'declined', 'withdrawn', 'expired')),
    step         int not null default 0,
    reason       text not null default '',                        -- why it failed or was declined
    decided_by   text not null default '',
    decided_at   timestamptz,
    undone_at    timestamptz,
    created_at   timestamptz not null default now(),
    finished_at  timestamptz
);
create index ai_requests_workspace on ai_requests (workspace_id, created_at desc);
create index ai_requests_waiting on ai_requests (workspace_id) where state in ('waiting', 'running');

-- What an AI may ask for: a change named here is off, or on when it starts off.
create table ai_changes (
    workspace_id uuid not null references workspaces (id) on delete cascade,
    change       text not null,
    allowed      boolean not null,
    primary key (workspace_id, change)
);

-- A key or sign-in may look only, or look and ask for changes. Keys made
-- before this only look.
alter table api_tokens add column may_ask boolean not null default false;

-- #334 Signing in from an AI client with the browser (OAuth 2.1). A
-- connection is a row of api_tokens like a key: its hash is the access
-- token of the hour, and refresh_hash gets the next one. The one before
-- works for a minute more, so a lost answer does not disconnect anyone.
alter table api_tokens add column client text not null default '';
alter table api_tokens add column hash_expires_at timestamptz;
alter table api_tokens add column refresh_hash bytea unique;
alter table api_tokens add column refresh_was bytea;
alter table api_tokens add column refreshed_at timestamptz;

create table oauth_clients (
    id            uuid primary key,
    name          text not null,
    redirect_uris text[] not null,
    created_at    timestamptz not null default now(),
    used_at       timestamptz
);
create table oauth_codes (
    hash         bytea primary key,
    client_id    uuid not null references oauth_clients (id) on delete cascade,
    redirect_uri text not null,
    challenge    text not null,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    user_id      uuid not null references users (id) on delete cascade,
    all_projects boolean not null,
    project_ids  uuid[],
    logs         boolean not null,
    may_ask      boolean not null,
    expires_at   timestamptz not null
);

-- +goose Down
drop table oauth_codes;
drop table oauth_clients;
delete from api_tokens where refresh_hash is not null;
alter table api_tokens drop column refreshed_at;
alter table api_tokens drop column refresh_was;
alter table api_tokens drop column refresh_hash;
alter table api_tokens drop column hash_expires_at;
alter table api_tokens drop column client;
alter table api_tokens drop column may_ask;
drop table ai_changes;
drop table ai_requests;
