-- MariaDB and MySQL as databases Stackstead runs (#96, decision 0020).
--
-- database_links.databases: the databases a MariaDB or MySQL part gives a
-- linked app (section 3). Its user is granted on each, and the first is the
-- one its variables name. A new link gets one database of its own, named
-- when its user is made; an import or a conversion keeps the databases the
-- app already used. PostgreSQL's other databases stay in names (#733).
--
-- backup_runs.saved_objects: what a MariaDB or MySQL backup held, per
-- database (tables, views, routines, triggers, events, and the tables that
-- are not InnoDB), counted from the dump as it streamed (section 2). The
-- restore test compares the copy with it.

-- +goose Up
alter table database_links add column databases text[] not null default '{}';
alter table backup_runs add column saved_objects jsonb;

-- +goose Down
alter table backup_runs drop column saved_objects;
alter table database_links drop column databases;
