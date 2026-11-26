-- Phase 9 database tools, task 8: changing an app's database password
-- without cutting it off. A second user takes over, the app's part is
-- deployed again as it runs with its variables read again (a deploy
-- started by 'refresh'), then the first user is removed. changing_since
-- marks the pair whose password is changing, so a second change waits;
-- retired_at is when a user stopped being the one the address carries, so
-- it is removed once nothing runs with it.

-- +goose Up
alter table deployments drop constraint deployments_trigger_check;
alter table deployments add constraint deployments_trigger_check check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote', 'git', 'restore', 'refresh'));
alter table database_users add column changing_since timestamptz;
alter table database_users add column retired_at timestamptz;

-- +goose Down
alter table database_users drop column changing_since;
alter table database_users drop column retired_at;
delete from deployments where trigger = 'refresh';
alter table deployments drop constraint deployments_trigger_check;
alter table deployments add constraint deployments_trigger_check check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote', 'git', 'restore'));
