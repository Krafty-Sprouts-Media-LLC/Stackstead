-- Phase 8, usual levels (docs/superpowers/specs/2026-11-26-phase-8-usual-levels-design.md):
-- for each web part, what is usual for each hour of the week in its
-- workspace's time zone (how: Monday 00:00 is 0, Sunday 23:00 is 167), the
-- median of the same hour over the last 4 weeks, hours with trouble left
-- out. A measure is null when fewer than 2 weeks had a good value for it.
-- Recomputed every hour from the hour roll-ups.

-- +goose Up
create table usual_levels (
    service_id   uuid not null references services (id) on delete cascade,
    how          int not null check (how between 0 and 167),
    p50_ms       float8,
    fail_pct     float8,
    requests_15m float8,
    weeks        int not null, -- weeks with at least one good value
    computed_at  timestamptz not null,
    primary key (service_id, how)
);

-- +goose Down
drop table usual_levels;
