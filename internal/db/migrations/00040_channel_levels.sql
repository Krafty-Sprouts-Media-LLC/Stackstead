-- Who hears about which alert, second part (issue 428): each channel takes
-- the levels it wants (Wake me and Tell me today to start), and a channel
-- that cannot deliver says so. Three setup failures in a row (a token or
-- login refused) pause it; troubled_at marks that its "Channel not
-- delivering" alert was raised, so it is raised once, not on every look.

-- +goose Up
alter table notification_channels
    add column levels      text[] not null default '{wake,today}'
        check (cardinality(levels) > 0 and levels <@ array['wake', 'today', 'keep']),
    add column paused_at   timestamptz,
    add column setup_fails int not null default 0,
    add column troubled_at timestamptz;

-- When a message was queued by the brain's clock, for the 15 minutes a Wake
-- me message may wait (created_at is the wall clock, kept for ordering).
alter table notification_outbox add column queued_at timestamptz not null default now();

-- +goose Down
alter table notification_outbox drop column queued_at;
alter table notification_channels drop column troubled_at, drop column setup_fails, drop column paused_at, drop column levels;
