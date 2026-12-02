-- Signed deploy webhooks (#111): a deploy token may have a webhook secret,
-- sealed with the master key, that GitHub signs deliveries with
-- (X-Hub-Signature-256) or GitLab sends (X-Gitlab-Token), so no token
-- travels in the address. address_used_at is the last time the token came
-- in a webhook address (?t=), the old form the dashboard asks people to
-- leave; rotating the token clears it.

-- +goose Up
alter table api_tokens
    add column webhook_secret_sealed bytea,
    add column address_used_at timestamptz;

-- +goose Down
alter table api_tokens
    drop column webhook_secret_sealed,
    drop column address_used_at;
