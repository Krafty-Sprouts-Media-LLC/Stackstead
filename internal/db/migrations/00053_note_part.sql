-- An exception names the part it is about (gap audit item 17): the app's
-- map flags that part. A note is the app's, so it names the part by its
-- name, which is the same in every environment. Empty: about the whole app.

-- +goose Up
alter table project_notes add column part text not null default '';
-- Exceptions made before this read "Runs its own <part> in front of the app, ...".
update project_notes set part = substring(text from '^Runs its own (.+?) in front of the app')
where kind = 'exception' and text ~ '^Runs its own .+? in front of the app';

-- +goose Down
alter table project_notes drop column part;
