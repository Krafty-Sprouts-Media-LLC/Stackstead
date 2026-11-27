-- Which database engine's files a volumes backup held ("MySQL", "MongoDB",
-- "PostgreSQL", "SQLite"), or ''. Copied while the app runs, they may not
-- start again, so the backups page names the engine and suggests a dump
-- (#599). The sqlite column stays: it is true whenever this is set.

-- +goose Up
alter table backup_runs add column live_db text not null default '';

-- +goose Down
alter table backup_runs drop column live_db;
