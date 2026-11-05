-- People: when each person last signed in, and single-use password links an
-- instance admin can hand out (stored as SHA-256 hashes, valid for one hour).

-- +goose Up
alter table users add column last_login_at timestamptz;

create table password_resets (
    token_hash bytea primary key,
    user_id    uuid not null references users (id) on delete cascade,
    created_by uuid references users (id) on delete set null,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null,
    used_at    timestamptz
);
create index password_resets_user on password_resets (user_id);

-- +goose Down
drop table password_resets;
alter table users drop column last_login_at;
