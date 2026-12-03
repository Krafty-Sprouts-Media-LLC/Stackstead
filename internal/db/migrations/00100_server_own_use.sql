-- #781: what Stackstead itself uses on a server (its helper, the web proxy,
-- builds, Docker), each sample's [{name, memBytes, cpuPct}]. Null: the
-- helper did not say (one older than 1.7.0).

-- +goose Up
alter table server_metrics add column own jsonb;

-- +goose Down
alter table server_metrics drop column own;
