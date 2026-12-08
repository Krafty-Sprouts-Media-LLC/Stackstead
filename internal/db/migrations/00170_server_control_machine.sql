-- #1462 item 11: a server is marked as the control server's own machine the
-- first time its helper says so, and the mark stays. The guard on apps there
-- reads it too, so it holds while that helper is disconnected; before, it
-- asked only the live connection and let a deploy through in that gap.

-- +goose Up
alter table servers add column control_machine boolean not null default false;

-- +goose Down
alter table servers drop column control_machine;
