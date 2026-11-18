-- Phase 7, first cut: the MCP server for investigating. MCP keys are API
-- tokens of scope mcp, narrowed to the person's projects (all of them, as
-- they change, or chosen ones) and allowed logs or not. MCP is off in every
-- workspace until an owner or admin turns it on, and on for the
-- installation. Every call is logged, with no arguments beyond its target
-- and range and never what came back.

-- +goose Up
alter table api_tokens drop constraint api_tokens_scope_check;
alter table api_tokens add constraint api_tokens_scope_check check (scope in ('personal', 'deploy', 'mcp'));
alter table api_tokens add column all_projects boolean not null default false;
alter table api_tokens add column project_ids uuid[];
alter table api_tokens add column logs boolean not null default false;

alter table workspaces add column mcp_enabled boolean not null default false;
alter table instance add column mcp_enabled boolean not null default true;

create table mcp_calls (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    token_id     uuid references api_tokens (id) on delete set null,
    user_id      uuid references users (id) on delete set null,
    client       text not null default '',
    tool         text not null,
    target_kind  text not null default '',
    target_id    uuid,
    range_from   timestamptz,
    range_to     timestamptz,
    result       text not null default 'running' check (result in ('running', 'answered', 'refused', 'failed')),
    reason       text not null default '',
    duration_ms  int not null default 0,
    at           timestamptz not null default now()
);
create index mcp_calls_workspace_at on mcp_calls (workspace_id, at desc);
create index mcp_calls_token_at on mcp_calls (token_id, at desc);

-- +goose Down
drop table mcp_calls;
alter table instance drop column mcp_enabled;
alter table workspaces drop column mcp_enabled;
alter table api_tokens drop column logs;
alter table api_tokens drop column project_ids;
alter table api_tokens drop column all_projects;
alter table api_tokens drop constraint api_tokens_scope_check;
alter table api_tokens add constraint api_tokens_scope_check check (scope in ('personal', 'deploy'));
