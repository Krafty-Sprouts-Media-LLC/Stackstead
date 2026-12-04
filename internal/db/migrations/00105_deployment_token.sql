-- #1339: the API token that started a deployment, when one did, so a deploy
-- token's own list can say "this token" or "another token" without naming
-- anyone. No foreign key: a revoked token's deploys keep the id.

-- +goose Up
alter table deployments add column started_by_token uuid;

-- +goose Down
alter table deployments drop column started_by_token;
