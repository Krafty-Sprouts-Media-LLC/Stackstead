-- +goose Up
-- #251 (design docs/superpowers/specs/2026-12-04-change-backup-key-design.md):
-- a workspace's backup key has generations. Each wrap belongs to one;
-- backup_key_generation is the one backups use now, and backup_key_earlier
-- is a retired one kept, only wrapped to helpers, while point-in-time
-- archives written with it are still inside their window (until
-- backup_key_earlier_until). Every key made so far is generation 1.
alter table backup_key_wraps add column generation int not null default 1 check (generation >= 1);
alter table backup_key_wraps drop constraint backup_key_wraps_pkey;
alter table backup_key_wraps add primary key (workspace_id, server_id, generation);
alter table workspaces
    add column backup_key_generation   int not null default 1 check (backup_key_generation >= 1),
    add column backup_key_earlier      int check (backup_key_earlier >= 1),
    add column backup_key_earlier_until timestamptz;

-- +goose Down
-- Only the generation in use is kept: it is the one every storage opens with.
delete from backup_key_wraps w using workspaces x where x.id = w.workspace_id and w.generation <> x.backup_key_generation;
alter table workspaces drop column backup_key_earlier_until, drop column backup_key_earlier, drop column backup_key_generation;
alter table backup_key_wraps drop constraint backup_key_wraps_pkey;
alter table backup_key_wraps add primary key (workspace_id, server_id);
alter table backup_key_wraps drop column generation;
