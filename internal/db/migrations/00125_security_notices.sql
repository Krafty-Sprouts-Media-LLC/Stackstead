-- +goose Up
-- #36 (design docs/superpowers/specs/2026-12-04-turn-off-two-step-design.md):
-- a security notice is one email to one person, not a channel's message. It
-- has no channel (channel_id null); mail_scope is the workspace whose mail
-- sends it, or null for the installation's own mail; workspace_id is the
-- workspace it is about (null when the person is in none), for the alert
-- raised if it never arrives; last_error is kept on the row, since there is
-- no channel to keep it on.
alter table notification_outbox alter column channel_id drop not null;
alter table notification_outbox
    add column mail_scope   uuid references workspaces (id) on delete cascade,
    add column workspace_id uuid references workspaces (id) on delete cascade,
    add column last_error   text not null default '';
alter table notification_outbox drop constraint notification_outbox_level_check;
alter table notification_outbox add constraint notification_outbox_level_check
    check (level in ('wake', 'today', 'keep', 'security'));
-- A row without a channel is always a security email to one address.
alter table notification_outbox add constraint notification_outbox_direct_check
    check (channel_id is not null or (level = 'security' and recipient <> ''));
create index notification_outbox_direct_due on notification_outbox (next_at)
    where channel_id is null and sent_at is null and dropped_at is null;

-- +goose Down
delete from notification_outbox where channel_id is null;
drop index notification_outbox_direct_due;
alter table notification_outbox drop constraint notification_outbox_direct_check;
alter table notification_outbox drop constraint notification_outbox_level_check;
delete from notification_outbox where level = 'security';
alter table notification_outbox add constraint notification_outbox_level_check
    check (level in ('wake', 'today', 'keep'));
alter table notification_outbox drop column last_error, drop column workspace_id, drop column mail_scope;
alter table notification_outbox alter column channel_id set not null;
