-- #1034: a part protected from deletion: its app cannot be deleted until
-- Protect is turned off. A database is protected from the start.

-- +goose Up
alter table services add column protected boolean not null default false;
update services set protected = true where kind = 'database' and restore_of is null;

-- +goose Down
alter table services drop column protected;
