-- The cause on every alert, final review: a death whose exit code was not
-- seen (Docker restarted the copy first) stores none rather than 0, and
-- alerts are found by the alert that caused them.

-- +goose Up
alter table service_deaths alter column exit_code drop not null;
create index alerts_caused_by on alerts (caused_by) where caused_by is not null;

-- +goose Down
drop index alerts_caused_by;
update service_deaths set exit_code = 0 where exit_code is null;
alter table service_deaths alter column exit_code set not null;
