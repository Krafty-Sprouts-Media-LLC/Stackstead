-- Who hears about which alert, fourth part (issue 430): quiet hours. One
-- window per workspace, in its time zone, off until turned on. During it,
-- Tell me today waits, and what is still open at its end goes out once, as
-- one morning message per channel and person (morning marks those rows).

-- +goose Up
alter table workspaces
    add column time_zone   text not null default 'UTC',
    add column quiet_on    boolean not null default false,
    add column quiet_from  text not null default '23:00' check (quiet_from ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$'),
    add column quiet_until text not null default '07:00' check (quiet_until ~ '^([01][0-9]|2[0-3]):[0-5][0-9]$');

alter table notification_outbox add column morning boolean not null default false;

-- +goose Down
alter table notification_outbox drop column morning;
alter table workspaces drop column quiet_until, drop column quiet_from, drop column quiet_on, drop column time_zone;
