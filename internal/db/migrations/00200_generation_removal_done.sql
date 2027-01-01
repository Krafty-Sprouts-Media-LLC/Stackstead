-- #2289 Whether an old generation of changes is really gone from its storage.
-- removed_at is written before the helper is asked, so a control server that
-- stopped in between looked as if it had removed it, and never tried again.

-- +goose Up
alter table pitr_generations add column removal_done boolean not null default false;
-- What an earlier version marked is taken as gone: nothing says otherwise.
update pitr_generations set removal_done = true where removed_at is not null;

-- +goose Down
alter table pitr_generations drop column removal_done;
