-- A bucket rule that expires or deletes objects under stackstead/ silently
-- breaks backups: restore points lose files and cannot be restored. The
-- storage test reads the bucket's lifecycle rules and keeps the answer on the
-- storage so the dashboard can show it: expiry_state is '' (not checked yet),
-- 'none', 'rules' (one would delete) or 'unchecked' (the provider could not
-- say); expiry_note is the sentence shown (#777).

-- +goose Up
alter table backup_storages add column expiry_state text not null default '';
alter table backup_storages add column expiry_note text not null default '';

-- +goose Down
alter table backup_storages drop column expiry_note;
alter table backup_storages drop column expiry_state;
