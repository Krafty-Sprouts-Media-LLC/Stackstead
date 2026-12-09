-- users.email_confirmed_at had default now() (00151), so any path that made
-- an account was confirmed without anyone deciding it (#1455 item 2). The
-- code that makes accounts now sets it on purpose; the default goes.
-- Expired email confirmation codes are cleared by the server (#1455 item 10).

-- +goose Up
alter table users alter column email_confirmed_at drop default;

-- +goose Down
alter table users alter column email_confirmed_at set default now();
