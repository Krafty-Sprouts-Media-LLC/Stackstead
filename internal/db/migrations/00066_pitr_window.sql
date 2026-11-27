-- +goose Up
-- How each generation's sending is doing, as its helper last reported
-- (Phase 9 point-in-time, task 3): the newest second the storage confirmed
-- (never "now"), the last failure, what waits on the server, how PostgreSQL's
-- own copying goes, and the disk
-- guard's last drop. A drop ends the generation ('disk') and starts the
-- next ('disk'), with a base backup at once.
alter table pitr_generations
    add column last_sent_at      timestamptz,
    add column last_sent_file    text not null default '',
    add column last_ok_at        timestamptz,
    add column last_error        text not null default '',
    add column last_error_at     timestamptz,
    add column waiting_files     int not null default 0,
    add column waiting_bytes     bigint not null default 0,
    add column oldest_waiting_at timestamptz,
    add column reported_at       timestamptz,
    add column dropped_at        timestamptz,
    -- What PostgreSQL itself says about copying into the spool: pg_wal's
    -- size, the WAL files waiting to be copied and since when, and whether
    -- the last copy failed.
    add column pg_wal_bytes      bigint not null default 0,
    add column archive_ready     int not null default 0,
    add column archive_oldest_at timestamptz,
    add column archive_failing   boolean not null default false;

alter table pitr_generations drop constraint pitr_generations_start_reason_check;
alter table pitr_generations add constraint pitr_generations_start_reason_check
    check (start_reason in ('on', 'timeline', 'storage', 'resumed', 'disk'));
alter table pitr_generations drop constraint pitr_generations_end_reason_check;
alter table pitr_generations add constraint pitr_generations_end_reason_check
    check (end_reason in ('timeline', 'storage', 'off', 'no-policy', 'removed', 'disk'));

-- +goose Down
delete from pitr_generations where start_reason = 'disk' or end_reason = 'disk';
alter table pitr_generations drop constraint pitr_generations_end_reason_check;
alter table pitr_generations add constraint pitr_generations_end_reason_check
    check (end_reason in ('timeline', 'storage', 'off', 'no-policy', 'removed'));
alter table pitr_generations drop constraint pitr_generations_start_reason_check;
alter table pitr_generations add constraint pitr_generations_start_reason_check
    check (start_reason in ('on', 'timeline', 'storage', 'resumed'));
alter table pitr_generations
    drop column last_sent_at, drop column last_sent_file, drop column last_ok_at, drop column last_error,
    drop column last_error_at, drop column waiting_files, drop column waiting_bytes, drop column oldest_waiting_at,
    drop column reported_at, drop column dropped_at, drop column pg_wal_bytes, drop column archive_ready,
    drop column archive_oldest_at, drop column archive_failing;
