-- When a database's Go back began, until it ends (#1510 item 7): an
-- upgrade is refused meanwhile. Going back leaves no running row of its
-- own, so it was not seen.

-- +goose Up
alter table database_upgrade_runs add column going_back_since timestamptz;

-- +goose Down
alter table database_upgrade_runs drop column going_back_since;
