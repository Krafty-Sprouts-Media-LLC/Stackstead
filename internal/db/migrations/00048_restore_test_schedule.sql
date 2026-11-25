-- Workspace restore-test schedule (Phase 8 rest, task 3): how often Stackstead
-- restores each backed-up part into a throwaway copy and checks it. week is the
-- default; never turns the schedule off. Owners and admins change it.

-- +goose Up
alter table workspaces
	add column restore_tests text not null default 'week'
		check (restore_tests in ('week', 'month', 'never'));

-- +goose Down
alter table workspaces drop column restore_tests;
