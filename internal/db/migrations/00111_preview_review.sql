-- Owner's review of #1378, before any preview copy is made.
--
-- remake: the copy was made while the pull request was trusted and it is
-- now from outside, so the copy (made with the app's variables and
-- opted-in secrets) is deleted and never deployed to again; a new one is
-- made, with none of them, once allowed. read_at: the pull request was
-- last read from GitHub (a daily read catches up a missed delivery).
-- access_lost_at: GitHub stopped letting Stackstead read it (the
-- repository moved, or access was removed); after 3 days the preview is
-- deleted. note: why a same-numbered pull request of another repository
-- has no preview yet; next_repo_id and next_installation_id: that pull
-- request, which takes the row once this preview's copy is gone.

-- +goose Up
alter table previews
    add column remake boolean not null default false,
    add column read_at timestamptz not null default now(),
    add column access_lost_at timestamptz,
    add column note text not null default '',
    add column next_repo_id bigint,
    add column next_installation_id bigint;

-- +goose Down
alter table previews drop column remake, drop column read_at, drop column access_lost_at, drop column note, drop column next_repo_id, drop column next_installation_id;
