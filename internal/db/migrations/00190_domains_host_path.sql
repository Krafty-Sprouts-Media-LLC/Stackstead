-- One address on two parts of an app (#2062): the same host may be saved more
-- than once in a workspace when the paths differ, as Dokploy and Coolify
-- allow, so /ingest on one part and the rest of the site on another share a
-- host, its certificate and its DNS record. domain.add keeps such a host to
-- the parts of one app copy.

-- +goose Up
drop index domains_host;
create unique index domains_host on domains (workspace_id, lower(host), coalesce(path_prefix, ''));

-- +goose Down
drop index domains_host;
create unique index domains_host on domains (workspace_id, lower(host));
