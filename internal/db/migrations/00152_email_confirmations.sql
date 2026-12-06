-- The code a signed-in person is emailed to confirm their address is theirs,
-- without changing their password (#11). One per person; stored as a hash;
-- good for 15 minutes and five tries.

-- +goose Up
create table email_confirmations (
    user_id    uuid primary key references users (id) on delete cascade,
    code_hash  bytea not null,
    attempts   integer not null default 0,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null
);

-- +goose Down
drop table email_confirmations;
