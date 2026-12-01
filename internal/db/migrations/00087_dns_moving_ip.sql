-- A DNS record move cut short (#1140 review): the new record is made at the
-- server's new address first, then Stackstead's old one is deleted. While
-- that delete has not gone through, both records are Stackstead's, so the
-- address being moved to is kept here too: removing the domain removes
-- both, and a later move takes both along. '' when no move is under way.

-- +goose Up
alter table dns_records add column moving_ip text not null default '';

-- +goose Down
alter table dns_records drop column moving_ip;
