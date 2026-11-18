-- Phase 5, basic observe: per-service samples, per-site samples, and minute
-- and hour roll-ups (average, peak and sum) that charts read (decision 0010).
-- The existing 15-second server samples are rolled up here, before their
-- retention drops from 30 days to 2 hours, so no chart history is lost.

-- +goose Up
create table container_samples (
    service_id      uuid not null,
    server_id       uuid not null references servers (id) on delete cascade,
    at              timestamptz not null,
    cpu_pct         real,
    mem_bytes       bigint,
    mem_limit_bytes bigint,
    net_rx_bps      bigint,
    net_tx_bps      bigint,
    disk_read_bps   bigint,
    disk_write_bps  bigint,
    primary key (service_id, at, server_id)
);

create table site_samples (
    host       text not null,
    service_id uuid not null,
    server_id  uuid not null references servers (id) on delete cascade,
    at         timestamptz not null,
    requests   bigint not null default 0,
    r2xx       bigint not null default 0,
    r3xx       bigint not null default 0,
    r4xx       bigint not null default 0,
    r5xx       bigint not null default 0,
    p50_ms     real,
    p95_ms     real,
    primary key (host, server_id, at)
);
create index site_samples_service_at on site_samples (service_id, at);

create table metric_rollups (
    step    int not null,
    kind    text not null,
    subject text not null,
    name    text not null,
    at      timestamptz not null,
    avg     double precision,
    peak    double precision,
    sum     double precision,
    primary key (step, kind, subject, name, at)
);

insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
select 60, 'server', m.server_id::text, x.n, date_trunc('minute', m.at), avg(x.v), max(x.v), sum(x.v)
from server_metrics m,
     lateral (values ('cpu', m.cpu_pct::float8), ('mem', m.mem_used_bytes::float8),
                     ('disk', m.disk_used_bytes::float8), ('load1', m.load1::float8),
                     ('net_rx', m.net_rx_bps::float8), ('net_tx', m.net_tx_bps::float8)) x(n, v)
where x.v is not null
group by 1, 2, 3, 4, 5;

insert into metric_rollups (step, kind, subject, name, at, avg, peak, sum)
select 3600, kind, subject, name, date_trunc('hour', at), avg(avg), max(peak), sum(sum)
from metric_rollups where step = 60
group by 1, 2, 3, 4, 5;

-- +goose Down
drop table metric_rollups;
drop table site_samples;
drop table container_samples;
