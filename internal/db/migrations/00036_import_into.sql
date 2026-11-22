-- A move from Dokploy can fill an app Add an app made, instead of making a
-- project of its own: its data items are paired with that app's parts.

-- +goose Up
alter table import_moves add column into_project_id uuid references projects (id) on delete set null;

-- +goose Down
alter table import_moves drop column into_project_id;
