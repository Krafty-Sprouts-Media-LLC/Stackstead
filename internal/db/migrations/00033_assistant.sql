-- Phase 7, second part: the assistant in the dashboard (design
-- 2026-11-20-phase-7-assistant). Per workspace: on or off, the provider, the
-- model, the key (sealed) and the monthly cap; an installation switch; where
-- each logged tool call came from; conversations, their messages and what
-- each model call cost.

-- +goose Up
alter table workspaces add column assistant_on boolean not null default false;
alter table workspaces add column assistant_provider text not null default '' check (assistant_provider in ('', 'anthropic', 'openrouter'));
alter table workspaces add column assistant_model text not null default '';
alter table workspaces add column assistant_key_sealed bytea;
alter table workspaces add column assistant_cap_cents int not null default 2000 check (assistant_cap_cents >= 0);
alter table instance add column assistant_enabled boolean not null default true;
alter table mcp_calls add column source text not null default 'mcp' check (source in ('mcp', 'assistant'));

create table assistant_conversations (
    id           uuid primary key,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    user_id      uuid not null references users (id) on delete cascade,
    title        text not null default '',
    created_at   timestamptz not null default now(),
    last_at      timestamptz not null default now()
);
create index assistant_conversations_person on assistant_conversations (workspace_id, user_id, last_at desc);

create table assistant_messages (
    id              uuid primary key,
    conversation_id uuid not null references assistant_conversations (id) on delete cascade,
    at              timestamptz not null default now(),
    role            text not null check (role in ('user', 'assistant', 'tool')),
    content         jsonb not null
);
create index assistant_messages_conversation on assistant_messages (conversation_id, at);

create table assistant_usage (
    id            uuid primary key,
    workspace_id  uuid not null references workspaces (id) on delete cascade,
    user_id       uuid references users (id) on delete set null,
    at            timestamptz not null default now(),
    model         text not null,
    input_tokens  int not null default 0,
    output_tokens int not null default 0,
    cost_micros   bigint not null default 0,
    cost_known    boolean not null default true
);
create index assistant_usage_month on assistant_usage (workspace_id, at);

-- +goose Down
drop table assistant_usage;
drop table assistant_messages;
drop table assistant_conversations;
alter table mcp_calls drop column source;
alter table instance drop column assistant_enabled;
alter table workspaces drop column assistant_cap_cents;
alter table workspaces drop column assistant_key_sealed;
alter table workspaces drop column assistant_model;
alter table workspaces drop column assistant_provider;
alter table workspaces drop column assistant_on;
