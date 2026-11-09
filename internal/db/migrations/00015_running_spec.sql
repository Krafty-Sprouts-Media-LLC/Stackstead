-- Phase 2 fix (#133): what each service runs, exactly as its last deploy
-- sent it, encrypted (it holds secret values). Pushes send this, so shared
-- or automatic values that change later reach a service only with its next
-- deploy, never by replacing running copies without one.

-- +goose Up
alter table services add column running_spec bytea;

-- +goose Down
alter table services drop column running_spec;
