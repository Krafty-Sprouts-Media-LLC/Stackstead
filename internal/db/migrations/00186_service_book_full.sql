-- A part that counts at its whole memory limit on its server, whatever it
-- uses (#2034): for one that bursts rarely but hard (a video worker, an
-- import), so a new app is never placed in the room it needs for that.
-- +goose Up
alter table services add column book_full boolean not null default false;

-- +goose Down
alter table services drop column book_full;
