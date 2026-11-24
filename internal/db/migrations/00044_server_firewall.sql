-- The server's own firewall as its helper found it at its last start (issue
-- 456): which firewall is on, the web rules the helper added to ufw, and
-- whether ports 80 and 443 still look closed. Stored as the helper sent it
-- (proto.Firewall); null until a helper that looks connects.

-- +goose Up
alter table servers add column firewall jsonb;

-- +goose Down
alter table servers drop column firewall;
