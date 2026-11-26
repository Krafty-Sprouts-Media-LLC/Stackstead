-- An app's "what" line (v6 drawing, gap audit item 21): one short sentence
-- saying what the app is for, shown under its name. Empty means not given.

-- +goose Up
alter table projects add column description text not null default '';

-- +goose Down
alter table projects drop column description;
