-- Phase 8, the cause on every alert (design 2026-11-20-alert-cause): how a
-- copy ended includes Docker's out-of-memory flag, and an alert keeps its
-- cause, the alert that explains it, and whether it was held back.

-- +goose Up
alter table service_deaths add column oom_killed boolean not null default false;
alter table alerts
    add column cause_strength text not null default '',
    add column cause_text     text not null default '',
    add column cause_short    text not null default '',
    add column cause_facts    jsonb not null default '[]',
    add column cause_todo     text not null default '',
    add column cause_action   jsonb,
    add column caused_by      uuid,
    add column held           boolean not null default false;

-- +goose Down
alter table alerts
    drop column held, drop column caused_by, drop column cause_action, drop column cause_todo,
    drop column cause_facts, drop column cause_short, drop column cause_text, drop column cause_strength;
alter table service_deaths drop column oom_killed;
