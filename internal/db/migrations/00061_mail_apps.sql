-- +goose Up
-- The mail service's second login, for apps only: a separate key of the same
-- provider, so an app's settings can never send Stackstead's own mail.
alter table notification_mail
    add column apps_username text not null default '',
    add column apps_secret_sealed bytea,
    add column apps_from text not null default '';

-- +goose Down
alter table notification_mail
    drop column apps_username,
    drop column apps_secret_sealed,
    drop column apps_from;
