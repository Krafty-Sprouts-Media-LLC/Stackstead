-- +goose Up
-- #1618: a link remembers that its app named the database with WordPress's
-- own variables (WORDPRESS_DB_*), dropped when Stackstead began to run the
-- database. The link then fills them again for any image, not only one
-- named wordpress (StacksteadPress, Bitnami WordPress, a custom image).
alter table database_links add column wordpress_names boolean not null default false;

-- +goose Down
alter table database_links drop column if exists wordpress_names;
