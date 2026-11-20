-- The control server updates itself (design 2026-11-20-control-server-updates):
-- where releases come from (a private bucket, read with a read-only key kept
-- sealed), the channel, automatic updates in a window, and what the last
-- check found.

-- +goose Up
alter table instance add column release_endpoint text not null default '';
alter table instance add column release_bucket text not null default '';
alter table instance add column release_key_id text not null default '';
alter table instance add column release_key_sealed bytea;
alter table instance add column update_channel text not null default '' check (update_channel in ('', 'rc', 'final'));
alter table instance add column update_auto boolean not null default false;
alter table instance add column update_hour int not null default 3 check (update_hour between 0 and 23);
alter table instance add column update_days int[] not null default '{0,1,2,3,4,5,6}';
alter table instance add column update_time_zone text not null default 'UTC';
alter table instance add column update_checked_at timestamptz;
alter table instance add column update_check_error text not null default '';
alter table instance add column update_offer jsonb;
alter table instance add column update_needs_first text not null default '';
alter table instance add column update_newest text not null default '';
alter table instance add column update_undone text not null default '';
alter table instance add column update_reported_at timestamptz;
alter table instance add column update_last jsonb; -- how the last update ended, until dismissed

-- +goose Down
alter table instance drop column update_last;
alter table instance drop column update_reported_at;
alter table instance drop column update_undone;
alter table instance drop column update_newest;
alter table instance drop column update_needs_first;
alter table instance drop column update_offer;
alter table instance drop column update_check_error;
alter table instance drop column update_checked_at;
alter table instance drop column update_time_zone;
alter table instance drop column update_days;
alter table instance drop column update_hour;
alter table instance drop column update_auto;
alter table instance drop column update_channel;
alter table instance drop column release_key_sealed;
alter table instance drop column release_key_id;
alter table instance drop column release_bucket;
alter table instance drop column release_endpoint;
