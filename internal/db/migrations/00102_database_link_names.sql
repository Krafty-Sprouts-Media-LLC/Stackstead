-- #733: a PostgreSQL part may hold more than one database. A link to the
-- part gives the app its main database's address (DATABASE_URL); names are
-- the part's other databases this app is linked to as well, each its own
-- address (DATABASE_URL_<NAME>).

-- +goose Up
alter table database_links add column names text[] not null default '{}';

-- +goose Down
alter table database_links drop column names;
