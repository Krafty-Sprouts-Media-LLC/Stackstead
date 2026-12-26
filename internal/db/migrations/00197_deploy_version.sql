-- #2451 A deploy of a whole app was named by its first plain part, so an app
-- with its own Meilisearch showed Meilisearch's version as its own. Saved
-- deploys named that way take the tag of the app's own part (the rule is
-- services.Lead): web first, then other code, then a proxy.

-- +goose Up
with parts as (
    select d.id, d.tag as shown, p.v ->> 'tag' as tag, sv.name,
        lower(regexp_replace(regexp_replace(coalesce(p.v ->> 'image', ''), '^.*/', ''), '[:@].*$', '')) as image,
        coalesce(sv.kind, 'app') as kind,
        coalesce(p.v -> 'settings' ->> 'schedule', '') as schedule,
        coalesce(nullif(p.v -> 'settings' ->> 'port', '')::int, 0) as port
    from deployments d
    cross join lateral jsonb_each(case when jsonb_typeof(d.snapshot) = 'object' then d.snapshot else '{}' end) as p(k, v)
    left join services sv on sv.id::text = p.k
    where d.source = 'registry'
), ranked as (
    select *, case
        when kind = 'database' then 0
        when schedule <> '' then 4
        when image = any (stores) or lower(coalesce(name, '')) = any (stores) then 2
        when image = any (proxies) or lower(coalesce(name, '')) = any (proxies) then 3
        when port > 0 then 5
        else 4 end as rank
    from parts, (select
        array['redis', 'valkey', 'memcached', 'keydb', 'dragonfly', 'minio', 'rustfs', 'seaweedfs', 'garage', 'meilisearch', 'typesense',
            'elasticsearch', 'opensearch', 'manticore', 'postgres', 'postgresql', 'mysql', 'mariadb', 'mongo', 'mongodb', 'clickhouse'] as stores,
        array['nginx', 'caddy', 'traefik', 'haproxy', 'envoy', 'openresty'] as proxies) as names
), lead as (
    select distinct on (id) id, tag from ranked where rank >= 3 and coalesce(tag, '') <> '' order by id, rank desc, name
)
update deployments d set tag = lead.tag
from lead
where d.id = lead.id and d.tag <> lead.tag
    and exists (select 1 from ranked r where r.id = d.id and r.rank = 2 and r.tag = d.tag);

-- +goose Down
select 1;
