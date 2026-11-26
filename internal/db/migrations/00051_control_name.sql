-- The control server's name (ruling 2026-11-26): "control-01" by default,
-- given at setup, shown to every member in the sidebar.

-- +goose Up
alter table instance add column control_name text not null default 'control-01';

-- +goose Down
alter table instance drop column control_name;
