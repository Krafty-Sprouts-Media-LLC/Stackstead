-- A check-in's rhythm can be a schedule (#737): a 5-field cron in its time
-- zone, such as 0 6 1 * * for 06:00 on the 1st of each month, as scheduled
-- parts use. Still exactly one rhythm per check-in.

-- +goose Up
alter table checkins add column schedule text;
alter table checkins drop constraint checkins_check;
alter table checkins add constraint checkins_one_rhythm check (num_nonnulls(every_minutes, daily_at, schedule) = 1);

-- +goose Down
delete from checkins where schedule is not null;
alter table checkins drop constraint checkins_one_rhythm;
alter table checkins add constraint checkins_check check ((every_minutes is null) <> (daily_at is null));
alter table checkins drop column schedule;
