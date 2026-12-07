-- SFTP access to one volume of one part (#815, decision 0021). A row is one
-- time SFTP was turned on; turned_off_at is set when it ends (turned off,
-- after 7 days, or its part, volume or server went). Only one row per
-- volume is on at a time, and a server's port serves one volume at a time.
-- What signs in is kept as its public half only: the public key, or the
-- password's bcrypt hash. The host key is sealed.

-- +goose Up
create table sftp_access (
    id               uuid primary key,
    workspace_id     uuid not null references workspaces (id) on delete cascade,
    service_id       uuid not null references services (id) on delete cascade,
    server_id        uuid not null references servers (id) on delete cascade,
    volume           text not null,
    docker_volume    text not null,
    read_only        boolean not null,
    port             int not null check (port between 2222 and 2299),
    username         text not null,
    auth             text not null check (auth in ('key', 'password')),
    public_key       text not null default '',
    password_hash    text not null default '',
    host_key_sealed  bytea not null,
    host_fingerprint text not null,
    expires_at       timestamptz not null,
    created_by       uuid references users (id) on delete set null,
    created_at       timestamptz not null default now(),
    turned_off_at    timestamptz,
    turned_off_by    uuid references users (id) on delete set null,
    check ((auth = 'key' and public_key <> '' and password_hash = '') or (auth = 'password' and password_hash <> '' and public_key = ''))
);
create unique index sftp_access_on_volume on sftp_access (service_id, volume) where turned_off_at is null;
create unique index sftp_access_on_port on sftp_access (server_id, port) where turned_off_at is null;
create index sftp_access_workspace on sftp_access (workspace_id);

-- +goose Down
drop table sftp_access;
