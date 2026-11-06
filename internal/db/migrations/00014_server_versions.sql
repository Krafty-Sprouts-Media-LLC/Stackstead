-- Phase 2: the Docker Engine and web proxy (Caddy) versions each server
-- reports, shown on the Servers page.

-- +goose Up
alter table servers add column docker_version text, add column caddy_version text;

-- +goose Down
alter table servers drop column caddy_version, drop column docker_version;
