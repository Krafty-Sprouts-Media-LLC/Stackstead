-- Each invitation email sent through the installation's own mail (#1455
-- item 1): the hourly limit counted invites made, so sending one again
-- ("Send again") was never counted.

-- +goose Up
create table invite_sends (
    workspace_id uuid not null references workspaces (id) on delete cascade,
    sent_at      timestamptz not null default now()
);
create index invite_sends_recent on invite_sends (workspace_id, sent_at);

-- +goose Down
drop table invite_sends;
