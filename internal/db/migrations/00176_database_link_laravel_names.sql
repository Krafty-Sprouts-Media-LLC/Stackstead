-- +goose Up
-- #1621: as 00175 for WordPress, a link remembers that its app named the
-- database with Laravel's own variables (DB_HOST and its family), dropped
-- when Stackstead began to run the database. The link then fills them again,
-- with DB_CONNECTION, even when the app does not set DB_CONNECTION itself.
alter table database_links add column laravel_names boolean not null default false;

-- +goose Down
alter table database_links drop column if exists laravel_names;
