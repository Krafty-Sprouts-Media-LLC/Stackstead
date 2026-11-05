/* =========================================================================
 * Stackstead demo v2: sample data.
 * Everything here is invented sample data held in memory. Nothing is real.
 * ========================================================================= */
window.B = window.B || {};

/* ---------- Deterministic random + time series ---------- */
B.rng = function (seed) {
  let s = 0;
  for (const c of String(seed)) s = (s * 31 + c.charCodeAt(0)) >>> 0;
  s = s || 1;
  return () => ((s = (s * 1664525 + 1013904223) >>> 0) / 4294967296);
};

B.RANGES = {
  '1h': { n: 60, stepMin: 1, label: 'Last hour' },
  '6h': { n: 72, stepMin: 5, label: 'Last 6 hours' },
  '24h': { n: 96, stepMin: 15, label: 'Last 24 hours' },
  '7d': { n: 84, stepMin: 120, label: 'Last 7 days' },
  '30d': { n: 90, stepMin: 480, label: 'Last 30 days' },
};

/** Builds a seeded series that follows a daily rhythm plus noise. */
B.series = function (seed, range, base, amp, noise, opts = {}) {
  const r = B.rng(seed + range), cfg = B.RANGES[range], out = [];
  const minutesTotal = cfg.n * cfg.stepMin;
  for (let i = 0; i < cfg.n; i++) {
    const minutesAgo = (cfg.n - 1 - i) * cfg.stepMin;
    const hourOfDay = ((new Date().getHours() * 60 - minutesAgo) / 60 + 48) % 24;
    const daily = Math.sin(((hourOfDay - 9) / 24) * Math.PI * 2);
    let v = base + amp * daily + (r() - 0.5) * noise;
    if (opts.spike && minutesAgo < opts.spike.withinMin && minutesAgo > (opts.spike.afterMin || 0)) v += opts.spike.add;
    if (opts.trend) v += opts.trend * (i / cfg.n) * (minutesTotal / 1440);
    v = Math.max(opts.min ?? 0, Math.min(opts.max ?? 1e12, v));
    out.push(+v.toFixed(opts.dp ?? 1));
  }
  return out;
};

/** X-axis labels for a range. */
B.labels = function (range) {
  const cfg = B.RANGES[range], now = Date.now(), out = [];
  for (let i = 0; i < cfg.n; i++) {
    const d = new Date(now - (cfg.n - 1 - i) * cfg.stepMin * 60000);
    out.push(range === '7d' || range === '30d'
      ? d.toLocaleDateString([], { day: 'numeric', month: 'short' }) + (range === '7d' ? ' ' + d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }) : '')
      : d.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }));
  }
  return out;
};

/* ---------- Workspaces ---------- */
B.data = {
  workspaces: {
    hp: { id: 'hp', name: 'Harbour & Pine Studio', initials: 'HP', plan: 'Self-hosted', role: 'Owner' },
    ok: { id: 'ok', name: 'Okafor Bakeries', initials: 'OB', plan: 'Client workspace', role: 'Owner' },
  },
};

/* ---------- Harbour & Pine (the full sample) ---------- */
B.data.hp = {
  control: { name: 'control-01', provider: 'Hetzner', region: 'Helsinki', plan: 'CX22', spec: '2 vCPU, 4 GB, 40 GB', version: 'Stackstead 0.1.0 (demo)', db: 'PostgreSQL 18', uptime: '41 days', backup: 'Hourly to R2, last 12 min ago', cpu: 7, mem: 38, disk: 22 },

  servers: [
    { id: 'main-01', name: 'main-01', label: 'Main apps', provider: 'Hetzner', region: 'Falkenstein (fsn1)', plan: 'CPX41', vcpu: 8, ram: 16, diskGb: 240, os: 'Ubuntu 24.04 LTS', docker: '29.9', ip: '49.12.188.31', ipv6: '2a01:4f8:c17:3e1::1', role: 'Apps', cpu: 31, mem: 64, disk: 47, load: [1.9, 2.1, 2.4], uptime: '41 days', agent: '0.1.0', seen: '2 s ago', status: 'ok', containers: 14, net: '42 Mbit/s' },
    { id: 'edge-01', name: 'edge-01', label: 'Customer apps', provider: 'DigitalOcean', region: 'London (lon1)', plan: 's-4vcpu-8gb', vcpu: 4, ram: 8, diskGb: 160, os: 'Debian 12', docker: '29.9', ip: '178.62.40.117', ipv6: '2a03:b0c0:1:d0::e1:7001', role: 'Apps', cpu: 42, mem: 71, disk: 81, load: [1.6, 1.4, 1.5], uptime: '12 days', agent: '0.1.0', seen: '1 s ago', status: 'warn', containers: 11, net: '18 Mbit/s' },
    { id: 'build-01', name: 'build-01', label: 'Builds only', provider: 'Hetzner', region: 'Nuremberg (nbg1)', plan: 'CPX21', vcpu: 3, ram: 4, diskGb: 80, os: 'Ubuntu 24.04 LTS', docker: '29.9', ip: '159.69.21.44', ipv6: '2a01:4f8:1c1e:7b2::1', role: 'Builds', cpu: 6, mem: 22, disk: 38, load: [0.1, 0.3, 0.2], uptime: '41 days', agent: '0.1.0', seen: '3 s ago', status: 'ok', containers: 2, net: '1 Mbit/s' },
  ],

  projects: [
    { id: 'bakery', name: 'Corner Bakery', desc: 'WooCommerce shop for a client bakery', envs: ['production', 'staging'], color: 'amber', tags: ['client', 'wordpress'] },
    { id: 'portal', name: 'Customer Portal', desc: 'Next.js portal and Laravel booking API', envs: ['production', 'pr-142'], color: 'accent', tags: ['product'] },
    { id: 'internal', name: 'Internal tools', desc: 'Automations, status page and analytics', envs: ['production'], color: 'emerald', tags: ['internal'] },
  ],

  services: [
    { id: 'bakery-shop', name: 'bakery-shop', title: 'Bakery Shop', project: 'bakery', env: 'production', kind: 'app', type: 'wordpress', status: 'healthy', url: 'shop.cornerbakery.example', urls: ['shop.cornerbakery.example', 'www.cornerbakery.example'], server: 'main-01', source: { type: 'image', image: 'wordpress:php8.3-fpm-alpine' }, builder: 'Docker image', port: 80, replicas: 1, cpu: 14, memMb: 412, memLimitMb: 1024, cpuLimit: 1, p95: 820, rps: 4.2, errRate: 0.3, uptime30: 99.94, backup: { db: 'ok', files: 'fail', settings: 'ok' }, volumes: [{ name: 'bakery-uploads', mount: '/var/www/html/wp-content/uploads', size: '6.4 GB' }], depends: ['bakery-db', 'bakery-cache'], lastDeploy: 'd-1042' },
    { id: 'bakery-db', name: 'bakery-db', title: 'Shop database', project: 'bakery', env: 'production', kind: 'database', type: 'mariadb', engine: 'MariaDB 11.4', status: 'healthy', url: 'bakery-db:3306 (private)', server: 'main-01', cpu: 6, memMb: 610, memLimitMb: 1024, cpuLimit: 1, sizeGb: 1.9, conns: 12, maxConns: 151, backup: { db: 'ok', files: 'na', settings: 'ok' }, lastDeploy: null },
    { id: 'bakery-cache', name: 'bakery-cache', title: 'Shop cache', project: 'bakery', env: 'production', kind: 'database', type: 'redis', engine: 'Redis 8', status: 'healthy', url: 'bakery-cache:6379 (private)', server: 'main-01', cpu: 1, memMb: 64, memLimitMb: 256, cpuLimit: 0.5, sizeGb: 0.05, conns: 4, maxConns: 10000, backup: { db: 'na', files: 'na', settings: 'ok' }, lastDeploy: null },
    { id: 'bakery-shop-stg', name: 'bakery-shop', title: 'Bakery Shop (staging)', project: 'bakery', env: 'staging', kind: 'app', type: 'wordpress', status: 'sleeping', url: 'staging-shop.cornerbakery.example', urls: ['staging-shop.cornerbakery.example'], server: 'main-01', source: { type: 'image', image: 'wordpress:php8.3-fpm-alpine' }, builder: 'Docker image', port: 80, replicas: 1, cpu: 0, memMb: 0, memLimitMb: 512, cpuLimit: 0.5, p95: 0, rps: 0, errRate: 0, uptime30: 100, backup: { db: 'ok', files: 'ok', settings: 'ok' }, volumes: [], lastDeploy: 'd-1031' },

    { id: 'portal-web', name: 'portal-web', title: 'Portal website', project: 'portal', env: 'production', kind: 'app', type: 'next', status: 'healthy', url: 'portal.example.com', urls: ['portal.example.com'], server: 'edge-01', source: { type: 'git', repo: 'harbourpine/customer-portal', branch: 'main', provider: 'GitHub' }, builder: 'Railpack', port: 3000, replicas: 2, cpu: 9, memMb: 540, memLimitMb: 1024, cpuLimit: 1, p95: 240, rps: 11.8, errRate: 0.1, uptime30: 99.98, backup: { db: 'na', files: 'ok', settings: 'ok' }, volumes: [], depends: ['booking-api'], lastDeploy: 'd-1047' },
    { id: 'booking-api', name: 'booking-api', title: 'Booking API', project: 'portal', env: 'production', kind: 'app', type: 'laravel', status: 'degraded', url: 'api.portal.example.com', urls: ['api.portal.example.com'], server: 'edge-01', source: { type: 'git', repo: 'harbourpine/booking-api', branch: 'main', provider: 'GitHub' }, builder: 'Dockerfile', port: 8000, replicas: 1, cpu: 68, memMb: 930, memLimitMb: 1024, cpuLimit: 1, p95: 1840, rps: 9.4, errRate: 1.7, uptime30: 99.97, backup: { db: 'ok', files: 'ok', settings: 'ok' }, volumes: [{ name: 'booking-storage', mount: '/app/storage/app', size: '1.2 GB' }], workers: [{ name: 'queue', cmd: 'php artisan queue:work --tries=3', replicas: 1, status: 'healthy' }, { name: 'scheduler', cmd: 'php artisan schedule:work', replicas: 1, status: 'healthy' }], depends: ['orders-db'], lastDeploy: 'd-1049' },
    { id: 'orders-db', name: 'orders-db', title: 'Orders database', project: 'portal', env: 'production', kind: 'database', type: 'postgres', engine: 'PostgreSQL 18', status: 'healthy', url: 'orders-db:5432 (private)', server: 'edge-01', cpu: 18, memMb: 1460, memLimitMb: 2048, cpuLimit: 2, sizeGb: 4.7, conns: 38, maxConns: 100, pitr: true, backup: { db: 'ok', files: 'na', settings: 'ok' }, lastDeploy: null },
    { id: 'portal-web-pr142', name: 'portal-web', title: 'Portal website (PR #142)', project: 'portal', env: 'pr-142', kind: 'app', type: 'next', status: 'healthy', url: 'pr-142.portal.preview.example', urls: ['pr-142.portal.preview.example'], server: 'edge-01', source: { type: 'git', repo: 'harbourpine/customer-portal', branch: 'feat/dark-mode', provider: 'GitHub' }, builder: 'Railpack', port: 3000, replicas: 1, cpu: 2, memMb: 210, memLimitMb: 512, cpuLimit: 0.5, p95: 260, rps: 0.2, errRate: 0, uptime30: 100, backup: { db: 'na', files: 'na', settings: 'ok' }, volumes: [], preview: { pr: 142, title: 'Add dark mode toggle', ttl: 'Deleted 3 days after the PR closes' }, lastDeploy: 'd-1046' },

    { id: 'automations', name: 'automations', title: 'Automations (n8n)', project: 'internal', env: 'production', kind: 'app', type: 'n8n', status: 'healthy', url: 'flows.harbourpine.example', urls: ['flows.harbourpine.example'], server: 'main-01', source: { type: 'image', image: 'n8nio/n8n:stable' }, builder: 'Docker image', port: 5678, replicas: 1, cpu: 4, memMb: 310, memLimitMb: 768, cpuLimit: 1, p95: 180, rps: 0.6, errRate: 0, uptime30: 99.81, backup: { db: 'ok', files: 'ok', settings: 'ok' }, volumes: [{ name: 'n8n-data', mount: '/home/node/.n8n', size: '380 MB' }], lastDeploy: 'd-1038' },
    { id: 'status-page', name: 'status-page', title: 'Status page', project: 'internal', env: 'production', kind: 'app', type: 'static', status: 'healthy', url: 'status.harbourpine.example', urls: ['status.harbourpine.example'], server: 'main-01', source: { type: 'git', repo: 'harbourpine/status', branch: 'main', provider: 'GitHub' }, builder: 'Static', port: 80, replicas: 1, cpu: 0, memMb: 12, memLimitMb: 128, cpuLimit: 0.25, p95: 40, rps: 0.3, errRate: 0, uptime30: 100, backup: { db: 'na', files: 'ok', settings: 'ok' }, volumes: [], lastDeploy: 'd-1029' },
    { id: 'analytics', name: 'analytics', title: 'Web analytics (Plausible)', project: 'internal', env: 'production', kind: 'app', type: 'plausible', status: 'healthy', url: 'stats.harbourpine.example', urls: ['stats.harbourpine.example'], server: 'main-01', source: { type: 'image', image: 'ghcr.io/plausible/community-edition:v3' }, builder: 'Docker image', port: 8000, replicas: 1, cpu: 7, memMb: 690, memLimitMb: 1536, cpuLimit: 1, p95: 310, rps: 2.1, errRate: 0.2, uptime30: 99.99, backup: { db: 'ok', files: 'ok', settings: 'ok' }, volumes: [{ name: 'plausible-events', mount: '/var/lib/clickhouse', size: '2.1 GB' }], lastDeploy: 'd-1048' },
  ],

  deployments: [
    { id: 'd-1050', svc: 'booking-api', status: 'building', commit: '8c41f0e', msg: 'Add SMS booking reminders', branch: 'main', by: 'Adaeze Nwosu', via: 'GitHub push', started: '2 min ago', duration: null, stage: 2 },
    { id: 'd-1049', svc: 'booking-api', status: 'live', commit: '5d2c0aa', msg: 'Cache availability lookups', branch: 'main', by: 'Adaeze Nwosu', via: 'GitHub push', started: 'Today 09:08', duration: '2m 41s' },
    { id: 'd-1048', svc: 'analytics', status: 'failed', commit: null, msg: 'Update image to latest v3', branch: null, by: 'Assistant', via: 'Scheduled update', started: 'Today 04:00', duration: '1m 12s', failedStage: 4, failReason: 'Health check failed: database migration "add_goal_props" timed out after 60 s. The previous version kept running, so visitors were not affected.' },
    { id: 'd-1047', svc: 'portal-web', status: 'live', commit: 'a3f9e21', msg: 'Fix login button on Safari', branch: 'main', by: 'Tomasz Wiśniewski', via: 'GitHub push', started: 'Today 08:15', duration: '1m 58s' },
    { id: 'd-1046', svc: 'portal-web-pr142', status: 'live', commit: 'f71d3b2', msg: 'Add dark mode toggle', branch: 'feat/dark-mode', by: 'Tomasz Wiśniewski', via: 'Pull request #142', started: 'Yesterday 17:40', duration: '2m 05s' },
    { id: 'd-1045', svc: 'portal-web', status: 'superseded', commit: '77c01bd', msg: 'Add order history page', branch: 'main', by: 'Adaeze Nwosu', via: 'GitHub push', started: 'Monday 16:02', duration: '2m 11s' },
    { id: 'd-1044', svc: 'booking-api', status: 'superseded', commit: 'e5d9a40', msg: 'Update payment library', branch: 'main', by: 'Tomasz Wiśniewski', via: 'GitHub push', started: 'Last Thu 11:20', duration: '2m 37s' },
    { id: 'd-1043', svc: 'booking-api', status: 'cancelled', commit: '0b7e1c4', msg: 'WIP: queue retries', branch: 'main', by: 'Adaeze Nwosu', via: 'GitHub push', started: 'Last Thu 10:51', duration: '0m 44s' },
    { id: 'd-1042', svc: 'bakery-shop', status: 'live', commit: null, msg: 'WooCommerce plugin update (with safety net)', branch: null, by: 'Assistant', via: 'Safe update', started: '2 days ago', duration: '1m 31s' },
    { id: 'd-1038', svc: 'automations', status: 'live', commit: null, msg: 'Restart after health check failed 3 times', branch: null, by: 'Assistant', via: 'Auto-heal', started: 'Today 09:42', duration: '0m 06s' },
    { id: 'd-1031', svc: 'bakery-shop-stg', status: 'live', commit: null, msg: 'Clone of production for theme testing', branch: null, by: 'Kingsley', via: 'Clone', started: '9 days ago', duration: '0m 52s' },
    { id: 'd-1029', svc: 'status-page', status: 'live', commit: '1c9e4aa', msg: 'Add incident history', branch: 'main', by: 'Kingsley', via: 'GitHub push', started: '3 weeks ago', duration: '0m 21s' },
  ],

  issues: [
    { id: 'iss-1', sev: 'action', kind: 'Backup failing', target: 'bakery-shop', title: 'Uploads for Bakery Shop have not been backed up for 9 days', what: 'The nightly backup of the uploads volume fails because the Backblaze bucket hit its 100 GB quota on 27 Oct. The database backup still works.', matters: 'If main-01 failed today, up to 9 days of product photos could be lost.', todo: 'Prune 2 snapshots that are past the retention policy (4.2 GB), then re-run the backup.', since: '9 days', tech: 'restic: Fatal: unable to save snapshot: storage quota exceeded (b2:hp-backups 100.0/100 GB)', autoFixable: true },
    { id: 'iss-2', sev: 'action', kind: 'Disk filling up', target: 'edge-01', title: 'edge-01 disk is 81% full', what: 'Disk use grew 9% in two weeks, mostly build cache and unused images left by deployments.', matters: 'At this rate the disk is full in about 21 days. Full disks stop deploys and can crash databases.', todo: 'Clear 15.7 GB of build cache, unused images and old logs. Nothing in use is touched.', since: '2 days', tech: '/dev/vda1 160G 129G 31G 81% / | docker system df: build cache 11.2 GB, dangling images 3.4 GB', autoFixable: false, approval: 'apr-1' },
    { id: 'iss-3', sev: 'advisory', kind: 'Slow responses', target: 'booking-api', title: 'Booking API is answering slowly (p95 1.8 s)', what: 'Since 09:10, 95% of requests finish within 1.8 s instead of the usual 0.4 s. CPU sits near its 1-core limit and memory at 91%.', matters: 'Booking pages feel slow and 1.7% of requests time out.', todo: 'Raise the limits to 2 CPU and 1.5 GB, or add a second replica. The assistant has prepared a change for review.', since: '1 h 20 min', tech: 'p95 1840ms (baseline 410ms); cpu throttled 38% of periods; mem 930/1024 MiB', autoFixable: false, approval: 'apr-2' },
    { id: 'iss-4', sev: 'action', kind: 'Deploy failed', target: 'analytics', title: 'Scheduled update of Web analytics failed', what: 'The new image started, but a database migration took longer than the 60 s health-check window.', matters: 'Nothing is broken: the previous version is still serving. The update is not applied.', todo: 'Retry with a 5-minute health-check window, or stay on the current version.', since: '6 h', tech: 'health check /api/health: timeout after 60s (migration add_goal_props running)', autoFixable: false },
    { id: 'iss-5', sev: 'advisory', kind: 'DNS not pointing here', target: 'booking.harbourpine.example', title: 'booking.harbourpine.example does not point to edge-01 yet', what: 'The domain was added yesterday, but its A record still points to the old host (104.21.7.88).', matters: 'Visitors still reach the old site, and HTTPS cannot be issued until DNS is updated.', todo: 'Change the A record to 178.62.40.117, or connect Cloudflare and let Stackstead do it.', since: '1 day', tech: 'dig A booking.harbourpine.example -> 104.21.7.88 (expected 178.62.40.117)', autoFixable: false },
  ],

  approvals: [
    { id: 'apr-1', title: 'Clean up edge-01 disk', by: 'Assistant', when: '14 min ago', risk: 'low', reason: 'edge-01 is 81% full and will fill in about 21 days.', steps: ['docker builder prune --filter until=168h (11.2 GB)', 'docker image prune (3.4 GB, 9 images not used by any container)', 'journalctl --vacuum-time=30d (1.1 GB)'], effect: 'Frees about 15.7 GB. No running app, database, volume or backup is touched.', undo: 'Not needed. Removed items are rebuilt automatically on the next deploy if required.' },
    { id: 'apr-2', title: 'Give Booking API more room', by: 'Assistant', when: '9 min ago', risk: 'medium', reason: 'p95 latency is 4.5× normal. CPU is throttled 38% of the time and memory is at 91%.', diff: [['CPU limit', '1 core', '2 cores'], ['Memory limit', '1024 MB', '1536 MB'], ['Replicas', '1', '2']], effect: 'Rolling restart with no downtime. edge-01 has room: after the change it would be at about 58% CPU and 79% memory.', undo: 'One click: roll back to deployment d-1049 settings.' },
    { id: 'apr-3', title: 'Run "php artisan migrate --force" on Booking API', by: 'Claude Code (MCP)', when: '3 min ago', risk: 'high', reason: 'Requested by an MCP client while preparing deployment d-1050.', steps: ['Snapshot orders-db first', 'php artisan migrate --force (2 pending migrations: add_sms_reminders, add_reminder_index)'], effect: 'Changes the structure of orders-db. Writes are briefly locked on the bookings table.', undo: 'Restore the snapshot taken in step 1 (about 2 minutes).', secret: 'DB_PASSWORD=•••••• (hidden from the assistant and MCP client)' },
  ],

  activity: [
    { t: '10:31', day: 'Today', actor: 'mcp', who: 'Claude Code (MCP)', what: 'asked to run a database migration on booking-api', target: 'booking-api', tag: 'Needs approval' },
    { t: '10:29', day: 'Today', actor: 'github', who: 'GitHub', what: 'started deployment d-1050 "Add SMS booking reminders"', target: 'booking-api' },
    { t: '10:22', day: 'Today', actor: 'assistant', who: 'Assistant', what: 'prepared a resource change for review (CPU, memory, replicas)', target: 'booking-api', tag: 'Needs approval' },
    { t: '09:42', day: 'Today', actor: 'assistant', who: 'Assistant', what: 'restarted automations after its health check failed 3 times. Back in 6 s', target: 'automations', tag: 'Auto-fixed' },
    { t: '09:08', day: 'Today', actor: 'github', who: 'GitHub', what: 'deployed d-1049 "Cache availability lookups". Health check passed', target: 'booking-api' },
    { t: '08:15', day: 'Today', actor: 'github', who: 'GitHub', what: 'deployed d-1047 "Fix login button on Safari"', target: 'portal-web' },
    { t: '04:01', day: 'Today', actor: 'system', who: 'Scheduler', what: 'update of analytics failed at the health check and was rolled back automatically', target: 'analytics', tag: 'Failed' },
    { t: '02:31', day: 'Today', actor: 'system', who: 'Scheduler', what: 'nightly backups: 11 succeeded, 1 failed (bakery-uploads, storage quota)', target: 'backups' },
    { t: '17:40', day: 'Yesterday', actor: 'github', who: 'GitHub', what: 'created preview environment pr-142 for "Add dark mode toggle"', target: 'portal-web-pr142' },
    { t: '16:31', day: 'Yesterday', actor: 'user', who: 'Kingsley', what: 'added domain booking.harbourpine.example', target: 'booking-api' },
    { t: '11:05', day: 'Yesterday', actor: 'assistant', who: 'Assistant', what: 'renewed 3 HTTPS certificates ahead of expiry', target: 'certificates', tag: 'Auto-fixed' },
    { t: '03:00', day: 'Sunday', actor: 'system', who: 'Restore drill', what: 'restored status-page and orders-db into hidden test copies. Both passed', target: 'backups', tag: 'Passed' },
  ],

  backups: {
    destinations: [
      { id: 'b2', name: 'Backblaze B2 (primary)', type: 'S3-compatible', bucket: 'hp-backups', region: 'eu-central-003', usedGb: 99.6, quotaGb: 100, encrypted: true, status: 'warn', note: 'Quota almost full' },
      { id: 'r2', name: 'Cloudflare R2 (offsite copy)', type: 'S3-compatible', bucket: 'hp-offsite', region: 'auto', usedGb: 41.0, quotaGb: null, encrypted: true, status: 'ok', note: 'Copy of every snapshot, 24 h delay' },
    ],
    policies: [
      { id: 'std', name: 'Standard nightly', schedule: 'Every day at 02:00', keep: '7 daily, 4 weekly, 6 monthly', what: 'Databases, volumes and settings', dest: 'b2 + r2', applied: 7 },
      { id: 'db-hourly', name: 'Databases hourly', schedule: 'Every hour', keep: '48 hourly, 14 daily, 3 monthly', what: 'Database dumps', dest: 'b2', applied: 2 },
      { id: 'pitr', name: 'Point-in-time (PostgreSQL)', schedule: 'Continuous WAL archiving + daily base backup', keep: 'Restore to any second in the last 7 days', what: 'orders-db', dest: 'b2', applied: 1 },
      { id: 'control', name: 'Control server', schedule: 'Every hour', keep: '72 hourly, 30 daily', what: 'Stackstead database and encrypted secrets', dest: 'r2', applied: 1 },
    ],
    runs: [
      { id: 'r-9081', target: 'orders-db', kind: 'Database', policy: 'Databases hourly', started: 'Today 10:00', duration: '41 s', size: '212 MB', status: 'ok', dest: 'b2' },
      { id: 'r-9080', target: 'bakery-db', kind: 'Database', policy: 'Databases hourly', started: 'Today 10:00', duration: '18 s', size: '96 MB', status: 'ok', dest: 'b2' },
      { id: 'r-9079', target: 'control-01', kind: 'Control server', policy: 'Control server', started: 'Today 10:00', duration: '6 s', size: '14 MB', status: 'ok', dest: 'r2' },
      { id: 'r-9061', target: 'bakery-uploads', kind: 'Volume', policy: 'Standard nightly', started: 'Today 02:12', duration: '9 s', size: 'n/a', status: 'fail', dest: 'b2', error: 'storage quota exceeded' },
      { id: 'r-9060', target: 'n8n-data', kind: 'Volume', policy: 'Standard nightly', started: 'Today 02:09', duration: '22 s', size: '31 MB added', status: 'ok', dest: 'b2' },
      { id: 'r-9059', target: 'booking-storage', kind: 'Volume', policy: 'Standard nightly', started: 'Today 02:06', duration: '35 s', size: '58 MB added', status: 'ok', dest: 'b2' },
      { id: 'r-9058', target: 'plausible-events', kind: 'Volume', policy: 'Standard nightly', started: 'Today 02:03', duration: '1 m 12 s', size: '140 MB added', status: 'ok', dest: 'b2' },
      { id: 'r-9057', target: 'All app settings', kind: 'Settings', policy: 'Standard nightly', started: 'Today 02:00', duration: '3 s', size: '2 MB', status: 'ok', dest: 'b2' },
    ],
    drills: [
      { when: 'Sunday 03:00', target: 'orders-db', result: 'pass', detail: 'Restored to drill-orders-db, 41,882 rows in bookings, query check passed in 2.3 s' },
      { when: 'Sunday 03:00', target: 'status-page', result: 'pass', detail: 'Restored to drill-status-page, HTTP 200 in 0.4 s' },
      { when: 'Last Sunday 03:00', target: 'bakery-shop', result: 'pass', detail: 'Restored database + uploads, home page and /shop returned 200' },
      { when: '2 Sundays ago', target: 'automations', result: 'pass', detail: '23 workflows present, credentials decrypted' },
    ],
  },

  domains: [
    { host: 'shop.cornerbakery.example', svc: 'bakery-shop', dns: 'ok', cert: "Let's Encrypt", expires: 61, redirect: null },
    { host: 'www.cornerbakery.example', svc: 'bakery-shop', dns: 'ok', cert: "Let's Encrypt", expires: 61, redirect: '301 to shop.cornerbakery.example' },
    { host: 'portal.example.com', svc: 'portal-web', dns: 'ok', cert: "Let's Encrypt", expires: 44, redirect: null },
    { host: 'api.portal.example.com', svc: 'booking-api', dns: 'ok', cert: "Let's Encrypt", expires: 44, redirect: null },
    { host: 'booking.harbourpine.example', svc: 'booking-api', dns: 'wrong', cert: 'Waiting for DNS', expires: null, redirect: null },
    { host: 'pr-142.portal.preview.example', svc: 'portal-web-pr142', dns: 'ok', cert: 'Wildcard *.portal.preview.example', expires: 80, redirect: null },
    { host: 'flows.harbourpine.example', svc: 'automations', dns: 'ok', cert: "Let's Encrypt", expires: 23, redirect: null },
    { host: 'status.harbourpine.example', svc: 'status-page', dns: 'ok', cert: "Let's Encrypt", expires: 75, redirect: null },
    { host: 'stats.harbourpine.example', svc: 'analytics', dns: 'ok', cert: "Let's Encrypt", expires: 75, redirect: null },
  ],

  monitors: [
    { name: 'Bakery Shop', url: 'https://shop.cornerbakery.example', every: '30 s', regions: 'London, Frankfurt, Lagos', up: 99.94, avg: 412, status: 'ok', incidents: [62] },
    { name: 'Customer Portal', url: 'https://portal.example.com', every: '30 s', regions: 'London, Frankfurt, Virginia', up: 99.98, avg: 188, status: 'ok', incidents: [] },
    { name: 'Booking API', url: 'https://api.portal.example.com/health', every: '30 s', regions: 'London, Frankfurt, Virginia', up: 99.97, avg: 1210, status: 'warn', incidents: [89] },
    { name: 'Automations', url: 'https://flows.harbourpine.example/healthz', every: '60 s', regions: 'Frankfurt', up: 99.81, avg: 140, status: 'ok', incidents: [89, 31] },
    { name: 'Status page', url: 'https://status.harbourpine.example', every: '60 s', regions: 'Frankfurt', up: 100, avg: 38, status: 'ok', incidents: [] },
    { name: 'Daily invoice job', url: 'Check-in (cron heartbeat)', every: 'Daily 06:00', regions: 'n/a', up: 100, avg: null, status: 'ok', incidents: [] },
  ],

  alertRules: [
    { name: 'App is down', when: 'Uptime check fails from 2 regions for 1 min', scope: 'All public apps', notify: 'Email, Telegram', sev: 'outage', on: true },
    { name: 'Slow responses', when: 'p95 latency > 3× its 7-day baseline for 10 min', scope: 'All apps', notify: 'Telegram', sev: 'advisory', on: true },
    { name: 'Error spike', when: '5xx rate > 2% for 5 min', scope: 'All apps', notify: 'Email, Telegram', sev: 'action', on: true },
    { name: 'Disk filling up', when: 'Disk forecast to be full within 30 days, or > 85%', scope: 'All servers', notify: 'Email', sev: 'action', on: true },
    { name: 'Backup failed', when: 'Any backup run fails, or no successful backup in 26 h', scope: 'All policies', notify: 'Email, Telegram', sev: 'action', on: true },
    { name: 'Certificate expiring', when: 'Less than 14 days left and renewal failing', scope: 'All domains', notify: 'Email', sev: 'action', on: true },
    { name: 'Server unreachable', when: 'Helper has not checked in for 2 min', scope: 'All servers', notify: 'Email, Telegram, WhatsApp', sev: 'outage', on: true },
  ],

  channels: [
    { name: 'Email', target: 'ops@harbourpine.example', events: 'All', on: true },
    { name: 'Telegram', target: '@hp_ops_bot to "HP Ops"', events: 'Outage, Action needed', on: true },
    { name: 'WhatsApp', target: '+234 803 ••• 4471', events: 'Outage only', on: true },
    { name: 'Slack', target: 'Not connected', events: 'n/a', on: false },
    { name: 'Webhook', target: 'https://hooks.harbourpine.example/stackstead (signed)', events: 'All', on: true },
  ],

  members: [
    { name: 'Kingsley', email: 'owner@harbourpine.example', role: 'Owner', twofa: true, scope: 'Everything', last: 'Now' },
    { name: 'Adaeze Nwosu', email: 'adaeze@harbourpine.example', role: 'Developer', twofa: true, scope: 'Customer Portal, Internal tools', last: '12 min ago' },
    { name: 'Tomasz Wiśniewski', email: 'tomasz@harbourpine.example', role: 'Developer', twofa: false, scope: 'Customer Portal', last: 'Yesterday' },
    { name: 'Funmi Adeyemi', email: 'funmi@cornerbakery.example', role: 'Viewer', twofa: true, scope: 'Corner Bakery (read only)', last: '3 days ago' },
  ],

  tokens: [
    { name: 'GitHub Actions deploy', scope: 'Deploy: Customer Portal', created: '2 months ago', last: 'Today 08:14', expires: 'In 10 months' },
    { name: 'Claude Code (MCP)', scope: 'MCP: read + safe actions', created: '3 weeks ago', last: '3 min ago', expires: 'In 60 days' },
    { name: 'Cursor (MCP)', scope: 'MCP: read only', created: '1 week ago', last: 'Yesterday', expires: 'In 83 days' },
  ],

  mcpCalls: [
    { t: '10:31:12', client: 'Claude Code', user: 'Adaeze', tool: 'run_command', target: 'booking-api', result: 'Waiting for approval' },
    { t: '10:30:58', client: 'Claude Code', user: 'Adaeze', tool: 'get_deployment', target: 'd-1050', result: 'Answered' },
    { t: '10:30:41', client: 'Claude Code', user: 'Adaeze', tool: 'list_migrations', target: 'booking-api', result: 'Answered' },
    { t: '10:12:03', client: 'Cursor', user: 'Tomasz', tool: 'get_logs', target: 'portal-web (15 min)', result: 'Answered' },
    { t: 'Yesterday', client: 'Cursor', user: 'Tomasz', tool: 'set_env_var', target: 'portal-web', result: 'Refused (token is read only)' },
  ],

  templates: [
    ['WordPress', 'CMS', 'ph-globe'], ['WooCommerce', 'Commerce', 'ph-storefront'], ['Ghost', 'CMS', 'ph-article'], ['Laravel', 'Framework', 'ph-code'], ['Next.js', 'Framework', 'ph-browser'], ['Node.js', 'Framework', 'ph-hexagon'],
    ['PostgreSQL', 'Database', 'ph-database'], ['MySQL', 'Database', 'ph-database'], ['MariaDB', 'Database', 'ph-database'], ['Redis', 'Database', 'ph-lightning'], ['MongoDB', 'Database', 'ph-leaf'], ['ClickHouse', 'Database', 'ph-chart-bar'],
    ['n8n', 'Automation', 'ph-flow-arrow'], ['Uptime Kuma', 'Monitoring', 'ph-heartbeat'], ['Plausible', 'Analytics', 'ph-chart-line-up'], ['Umami', 'Analytics', 'ph-chart-line-up'], ['Metabase', 'Analytics', 'ph-chart-pie-slice'], ['Grafana', 'Monitoring', 'ph-gauge'],
    ['MinIO', 'Storage', 'ph-hard-drives'], ['Nextcloud', 'Productivity', 'ph-cloud'], ['Gitea', 'Developer tools', 'ph-git-branch'], ['Listmonk', 'Email', 'ph-envelope'], ['Directus', 'CMS', 'ph-squares-four'], ['Supabase', 'Backend', 'ph-database'],
  ],
};

/* ---------- Okafor Bakeries (small client workspace) ---------- */
B.data.ok = {
  control: B.data.hp.control,
  servers: [{ id: 'ok-01', name: 'ok-01', label: 'Okafor apps', provider: 'Hetzner', region: 'Helsinki (hel1)', plan: 'CPX21', vcpu: 3, ram: 4, diskGb: 80, os: 'Ubuntu 24.04 LTS', docker: '29.9', ip: '95.217.10.4', ipv6: '2a01:4f9:c012::1', role: 'Apps', cpu: 11, mem: 44, disk: 36, load: [0.3, 0.4, 0.3], uptime: '88 days', agent: '0.1.0', seen: '2 s ago', status: 'ok', containers: 4, net: '3 Mbit/s' }],
  projects: [{ id: 'okweb', name: 'Okafor website', desc: 'Company site and recipes blog', envs: ['production'], color: 'emerald', tags: ['client'] }],
  services: [
    { id: 'ok-site', name: 'okafor-site', title: 'Okafor Bakeries website', project: 'okweb', env: 'production', kind: 'app', type: 'wordpress', status: 'healthy', url: 'okaforbakeries.example', urls: ['okaforbakeries.example'], server: 'ok-01', source: { type: 'image', image: 'wordpress:php8.3-fpm-alpine' }, builder: 'Docker image', port: 80, replicas: 1, cpu: 5, memMb: 280, memLimitMb: 1024, cpuLimit: 1, p95: 520, rps: 1.1, errRate: 0, uptime30: 99.99, backup: { db: 'ok', files: 'ok', settings: 'ok' }, volumes: [{ name: 'ok-uploads', mount: '/var/www/html/wp-content/uploads', size: '2.2 GB' }], lastDeploy: null },
    { id: 'ok-db', name: 'okafor-db', title: 'Website database', project: 'okweb', env: 'production', kind: 'database', type: 'mariadb', engine: 'MariaDB 11.4', status: 'healthy', url: 'okafor-db:3306 (private)', server: 'ok-01', cpu: 2, memMb: 300, memLimitMb: 512, cpuLimit: 0.5, sizeGb: 0.4, conns: 3, maxConns: 151, backup: { db: 'ok', files: 'na', settings: 'ok' }, lastDeploy: null },
  ],
  deployments: [], issues: [], approvals: [],
  activity: [{ t: '01:41', day: 'Today', actor: 'system', who: 'Scheduler', what: 'nightly backups finished for both services', target: 'backups' }],
  backups: { destinations: [{ id: 'b2', name: 'Backblaze B2', type: 'S3-compatible', bucket: 'okafor-backups', region: 'eu-central-003', usedGb: 6.2, quotaGb: 50, encrypted: true, status: 'ok', note: '' }], policies: [{ id: 'std', name: 'Standard nightly', schedule: 'Every day at 01:30', keep: '7 daily, 4 weekly, 6 monthly', what: 'Databases, volumes and settings', dest: 'b2', applied: 2 }], runs: [], drills: [] },
  domains: [{ host: 'okaforbakeries.example', svc: 'ok-site', dns: 'ok', cert: "Let's Encrypt", expires: 52, redirect: null }],
  monitors: [{ name: 'Okafor website', url: 'https://okaforbakeries.example', every: '60 s', regions: 'London, Lagos', up: 99.99, avg: 380, status: 'ok', incidents: [] }],
  alertRules: [], channels: [], members: [{ name: 'Kingsley', email: 'owner@harbourpine.example', role: 'Owner', twofa: true, scope: 'Everything', last: 'Now' }, { name: 'Chidi Okafor', email: 'chidi@okaforbakeries.example', role: 'Viewer', twofa: true, scope: 'Everything (read only)', last: '5 days ago' }],
  tokens: [], mcpCalls: [], templates: B.data.hp.templates,
};

/* ---------- Type metadata ---------- */
B.TYPES = {
  wordpress: { label: 'WordPress', icon: 'ph-globe' },
  next: { label: 'Next.js', icon: 'ph-browser' },
  laravel: { label: 'Laravel', icon: 'ph-code' },
  n8n: { label: 'n8n', icon: 'ph-flow-arrow' },
  static: { label: 'Static site', icon: 'ph-file-html' },
  plausible: { label: 'Plausible', icon: 'ph-chart-line-up' },
  mariadb: { label: 'MariaDB', icon: 'ph-database' },
  postgres: { label: 'PostgreSQL', icon: 'ph-database' },
  redis: { label: 'Redis', icon: 'ph-lightning' },
};
