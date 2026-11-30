-- A helper renews its client certificate before it expires (#43): the hub
-- signs a new one over the connection and keeps the one it replaced valid
-- until the helper first connects with the new one, so a helper that never
-- saved the new certificate (it crashed, its disk was full) is never shut out.

-- +goose Up
alter table servers add column cert_serial_prev text;

-- +goose Down
alter table servers drop column cert_serial_prev;
