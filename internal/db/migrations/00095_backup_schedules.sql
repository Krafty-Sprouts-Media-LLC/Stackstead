-- More backup schedules (#987): every N hours, twice a day, on chosen
-- weekdays, weekly on one day and monthly on one day (or the last day).
-- Plans made before keep running as they did: every hour (hours 1), and
-- every day at one time, in UTC.
--   hours:     every N hours, for every = 'hour' (1, 2, 3, 4, 6 or 12).
--   at2:       the second time of a twice-a-day plan, or ''.
--   days:      weekdays (0 Sunday to 6 Saturday): those a daily plan runs on
--              (none is every day), or the one a weekly plan runs on.
--   month_day: the day of the month a monthly plan runs on, 1 to 28, or -1
--              for the last day.

-- +goose Up
alter table backup_policies drop constraint backup_policies_every_check;
alter table backup_policies add constraint backup_policies_every_check check (every in ('hour', 'day', 'week', 'month'));
alter table backup_policies add column hours int not null default 1 check (hours in (1, 2, 3, 4, 6, 12));
alter table backup_policies add column at2 text not null default '';
alter table backup_policies add column days int[] not null default '{}';
alter table backup_policies add column month_day int not null default 0 check (month_day = -1 or month_day between 0 and 28);

-- +goose Down
update backup_policies set every = 'day', at = coalesce(nullif(at, ''), '03:00') where every in ('week', 'month');
alter table backup_policies drop column month_day;
alter table backup_policies drop column days;
alter table backup_policies drop column at2;
alter table backup_policies drop column hours;
alter table backup_policies drop constraint backup_policies_every_check;
alter table backup_policies add constraint backup_policies_every_check check (every in ('hour', 'day'));
