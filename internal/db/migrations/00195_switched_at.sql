-- When a deploy's new version went live, set in the transaction of the switch (#141). A control server
-- restart after it then says the deploy succeeded, not that nothing changed.
-- +goose Up
alter table deployments add column switched_at timestamptz;

-- +goose Down
alter table deployments drop column switched_at;
