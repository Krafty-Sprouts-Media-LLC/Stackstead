-- #2299 Why a move's copy could not start, said on its page: it goes back to
-- the step before, where it is tried again or cancelled.

-- +goose Up
alter table import_moves add column error text not null default '';

-- +goose Down
alter table import_moves drop column error;
