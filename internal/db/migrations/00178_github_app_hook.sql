-- The GitHub App follows the control server (#1657): where GitHub was last
-- seen to send the app's webhooks, when, and why it could not be read; the
-- address the callback-URL note was last confirmed for; and when the app
-- was taken over from another control server.

-- +goose Up
alter table github_apps add column hook_url text;
alter table github_apps add column hook_checked_at timestamptz;
alter table github_apps add column hook_error text not null default '';
alter table github_apps add column callback_said text not null default '';
alter table github_apps add column taken_over_at timestamptz;

-- +goose Down
alter table github_apps drop column taken_over_at;
alter table github_apps drop column callback_said;
alter table github_apps drop column hook_error;
alter table github_apps drop column hook_checked_at;
alter table github_apps drop column hook_url;
