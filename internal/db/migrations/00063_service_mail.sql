-- +goose Up
-- Send email through the workspace's mail, per app (Phase 10, mail): the
-- switch, when it was turned on, and when the mail service last changed in a
-- way apps see (its server, or the apps' key), so the Mail section can list
-- apps not yet redeployed since.
alter table services
    add column use_workspace_mail boolean not null default false,
    add column workspace_mail_at timestamptz;
alter table notification_mail
    add column apps_changed_at timestamptz not null default now();

-- +goose Down
alter table notification_mail drop column apps_changed_at;
alter table services
    drop column use_workspace_mail,
    drop column workspace_mail_at;
