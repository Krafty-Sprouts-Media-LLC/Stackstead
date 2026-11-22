-- The app standard (docs/superpowers/specs/2026-11-22-app-standard-design.md):
-- what only an app can change to run the Stackstead way (its To do), and
-- what it keeps that is not the Stackstead way (its exceptions).

-- +goose Up
create table project_notes (
    id         uuid primary key,
    project_id uuid not null references projects (id) on delete cascade,
    kind       text not null check (kind in ('todo', 'exception')),
    text       text not null,
    created_at timestamptz not null default now(),
    done_at    timestamptz
);
create index project_notes_project on project_notes (project_id, created_at);

-- +goose Down
drop table project_notes;
