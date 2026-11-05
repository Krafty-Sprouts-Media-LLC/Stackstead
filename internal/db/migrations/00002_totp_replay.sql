-- Remember the last two-step code window (30-second step) each person used, so
-- a code cannot be used twice, even within its validity window.

-- +goose Up
alter table users add column totp_last_step bigint;

-- +goose Down
alter table users drop column totp_last_step;
