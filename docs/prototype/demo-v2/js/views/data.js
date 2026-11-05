/* Stackstead demo v2: Databases, database detail, Backups hub, restore wizard. */
(function () {
  const { esc, K, icon, dot, status, svcStatus, badge, card, table, facts, verdict, pageHeader, tabs, metricPanel, field, toggle, hint, explain, meter, svcIcon } = UI;
  const R = () => B.state.range;

  B.views.databases = function () {
    const dbs = B.ws().services.filter(s => s.kind === 'database');
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Databases', desc: 'Managed databases with backups, monitoring and a query console built in. They are private to their environment unless you turn on public access.', actions: `<button data-action="new-service" class="${K.btnPrimary}">${icon('ph-plus')}New database</button>` })}
      ${card('', table([
        { h: 'Database', v: d => `<div class="flex items-center gap-2.5">${svcIcon(d, 'h-7 w-7 text-base')}<div><a class="${K.link}" href="#/database/${d.id}">${esc(d.name)}</a><div class="text-[12px] ${K.muted}">${esc(d.engine)}</div></div></div>` },
        { h: 'Project', v: d => `${esc(B.project(d.project).name)} ${badge(esc(d.env))}` },
        { h: 'Status', v: d => svcStatus(d.status) },
        { h: 'Size', v: d => d.sizeGb + ' GB' },
        { h: 'Connections', cls: 'w-36', v: d => `<div class="tabular-nums">${d.conns} / ${d.maxConns}</div>${meter(d.conns / d.maxConns * 100)}` },
        { h: 'Backups', v: d => d.backup.db === 'ok' ? status('ok', d.pitr ? 'Point-in-time' : 'Hourly') : status('idle', 'Not needed (cache)') },
        { h: 'Server', v: d => `<a class="${K.link}" href="#/server/${d.server}">${esc(d.server)}</a>` },
      ], dbs), { pad: false })}
    </div>`;
  };

  B.views.database = function (r) {
    const d = B.svc(r.parts[1]);
    if (!d) return `<div class="${K.page}">${UI.empty('ph-database', 'Database not found', '')}</div>`;
    const tab = r.parts[2] || 'overview';
    const items = [['overview', 'Overview', 'ph-gauge'], ['data', 'Data', 'ph-table'], ['backups', 'Backups', 'ph-shield-check'], ['metrics', 'Metrics', 'ph-chart-line'], ['logs', 'Logs', 'ph-scroll'], ['users', 'Users & access', 'ph-users'], ['settings', 'Settings', 'ph-gear']];
    const usedBy = B.ws().services.filter(s => (s.depends || []).includes(d.id));
    const body = { overview, data, backups, metrics, logs, users, settings }[tab] || overview;
    return `<div class="${K.page}">
      <div class="mb-4 flex flex-wrap items-start gap-3">${svcIcon(d, 'h-11 w-11 text-2xl')}<div class="min-w-0 flex-1"><div class="flex flex-wrap items-center gap-2"><h1 class="${K.h1}">${esc(d.name)}</h1>${svcStatus(d.status)}${badge(esc(d.env))}</div><p class="mt-0.5 text-[13px] ${K.muted}">${esc(d.title)}. ${esc(d.engine)}</p></div>
        <div class="flex gap-1.5"><a href="#/database/${d.id}/data" class="${K.btn}">${icon('ph-table')}Open data</a><button data-action="backup-now" data-svc="${d.id}" class="${K.btn}">${icon('ph-cloud-arrow-up')}Back up now</button></div></div>
      ${facts([['Engine', esc(d.engine)], ['Size', d.sizeGb + ' GB'], ['Connections', `${d.conns} of ${d.maxConns}`], ['Used by', usedBy.length ? usedBy.map(s => `<a class="${K.link}" href="#/service/${s.id}">${esc(s.name)}</a>`).join(', ') : 'n/a'], ['Backups', d.pitr ? 'Any second, last 7 days' : d.backup.db === 'ok' ? 'Hourly' : 'Not needed'], ['Server', `<a class="${K.link}" href="#/server/${d.server}">${esc(d.server)}</a>`]])}
      <div class="mt-4">${verdict('ok', d.type === 'redis' ? `<b>Healthy.</b> This is a cache: its contents can be rebuilt, so only its settings are backed up.` : `<b>Healthy.</b> ${d.conns} active connections out of ${d.maxConns}. ${d.pitr ? 'You can restore to any second in the last 7 days.' : 'Backed up every hour, last at 10:00.'} No slow queries in the last hour${d.id === 'orders-db' ? ' except 2 from booking-api (see below)' : ''}.`)}</div>
      <div class="mb-5 border-b border-zinc-200 dark:border-zinc-800">${tabs(items, tab, k => `#/database/${d.id}/${k}`)}</div>
      ${body(d)}
    </div>`;
  };

  function connStrings(d) {
    const scheme = { postgres: 'postgresql', mariadb: 'mysql', redis: 'redis' }[d.type];
    const port = { postgres: 5432, mariadb: 3306, redis: 6379 }[d.type];
    const internal = `${scheme}://app:••••••••@${d.name}:${port}/${d.type === 'redis' ? '0' : 'app'}`;
    return table([{ h: 'Connection', v: c => c[0] }, { h: 'Address', v: c => `<span class="font-mono text-[12px]">${esc(c[1])}</span>` }, { h: '', cls: 'text-right', v: c => c[2] ? `<button data-action="copy" data-text="${esc(c[1])}" class="${K.btnGhost} h-7">${icon('ph-copy')}</button>` : `<button data-action="toast" data-msg="Public access is off. Turn it on in Settings, or connect through an SSH tunnel." class="${K.btn} h-7">Enable</button>` }], [['From your services', internal, true], ['From the internet', 'Off (recommended)', false]]);
  }
  function overview(d) {
    const L = B.labels(R()), g = (k, b, a, n, o) => B.series(k + d.id, R(), b, a, n, o);
    return `<div class="grid gap-5 xl:grid-cols-3">
      <div class="space-y-5 xl:col-span-2">
        ${card('Connect', connStrings(d) + hint('Services in the same environment already have these values as environment variables (DB_HOST, DB_PASSWORD), linked automatically.'), { pad: false })}
        <div class="grid gap-4 md:grid-cols-2">
          ${metricPanel({ title: 'Connections', value: `${d.conns} of ${d.maxConns}`, series: [{ name: 'Connections', values: g('conn', d.conns, d.conns * .3, d.conns * .2, { dp: 0 }) }], labels: L, max: d.maxConns > 1000 ? undefined : d.maxConns })}
          ${metricPanel({ title: 'Queries per second', value: d.type === 'redis' ? '840' : '212', series: [{ name: 'QPS', values: g('qps', d.type === 'redis' ? 840 : 212, 90, 60, { dp: 0 }) }], labels: L })}
        </div>
        ${d.type !== 'redis' ? card('Slowest queries, last hour', table([{ h: 'Query', v: q => `<span class="font-mono text-[12px]">${esc(q[0])}</span>` }, { h: 'Calls', v: q => q[1] }, { h: 'Avg', v: q => q[2] }, { h: 'From', v: q => esc(q[3]) }], d.id === 'orders-db' ? [['SELECT * FROM slots WHERE day = $1 ORDER BY starts_at', '4,812', '1.42 s', 'booking-api'], ['SELECT count(*) FROM bookings WHERE status = $1', '388', '0.61 s', 'booking-api'], ['UPDATE sessions SET last_seen = $1 WHERE id = $2', '9,120', '4 ms', 'portal-web']] : [['SELECT option_value FROM wp_options WHERE autoload = $1', '2,201', '38 ms', 'bakery-shop']]), { pad: false, actions: explain(`How can I speed up the slow queries on ${d.name}?`, 'Suggest fixes') }) : ''}
      </div>
      <div class="space-y-5">
        ${card('Storage', `<div class="text-[13px]"><div class="mb-1 flex justify-between"><span>${d.sizeGb} GB used</span><span class="${K.muted}">of 20 GB volume</span></div>${meter(d.sizeGb / 20 * 100)}<p class="hint mt-2 text-[12px] ${K.muted}">Grows about 60 MB a week. No action needed this year.</p></div>`)}
        ${card('Largest tables', table([{ h: 'Table', v: t => `<span class="font-mono text-[12px]">${t[0]}</span>` }, { h: 'Rows', v: t => t[1] }, { h: 'Size', v: t => t[2] }], d.type === 'postgres' ? [['bookings', '41,882', '1.9 GB'], ['slots', '220,410', '1.1 GB'], ['customers', '9,204', '310 MB'], ['audit_log', '1.2 M', '980 MB']] : d.type === 'mariadb' ? [['wp_posts', '3,912', '410 MB'], ['wp_postmeta', '88,120', '690 MB'], ['wp_wc_orders', '6,201', '220 MB']] : [['(keys)', '18,400', '52 MB']], { dense: true }), { pad: false })}
      </div></div>`;
  }
  function data(d) {
    if (d.type === 'redis') return card('Keys', `<p class="text-[13px] ${K.muted}">Browse keys by pattern. Read-only by default.</p><input class="${K.input} mt-3 w-72 font-mono" value="availability:*">`);
    return `<div class="grid gap-5 lg:grid-cols-[220px_1fr]">
      ${card('Tables', `<ul class="space-y-0.5 text-[13px]">${(d.type === 'postgres' ? ['bookings', 'slots', 'customers', 'audit_log', 'reminders', 'migrations'] : ['wp_posts', 'wp_postmeta', 'wp_options', 'wp_users', 'wp_wc_orders']).map((t, i) => `<li class="rounded px-2 py-1 font-mono text-[12px] ${i === 0 ? 'bg-zinc-100 dark:bg-zinc-800' : 'hover:bg-zinc-50 dark:hover:bg-zinc-800/50'}">${t}</li>`).join('')}</ul>`)}
      <div class="space-y-4">
        ${card('Query', `<textarea rows="4" class="${K.input} h-auto py-2 font-mono">${d.type === 'postgres' ? 'SELECT id, customer_id, starts_at, status\nFROM bookings\nORDER BY starts_at DESC\nLIMIT 5;' : 'SELECT ID, post_title, post_status FROM wp_posts\nWHERE post_type = \'product\' LIMIT 5;'}</textarea>
          <div class="mt-2 flex flex-wrap items-center gap-2"><button data-action="toast" data-msg="Ran in 4 ms (read-only transaction)." class="${K.btnPrimary}">${icon('ph-play')}Run</button>${UI.segmented([['ro', 'Read-only'], ['rw', 'Allow changes']], 'ro', 'noop')}${explain('Write a query that shows bookings per day for the last 14 days', 'Write a query for me')}<span class="hint ml-auto text-[12px] ${K.muted}">Read-only mode cannot change data. Changes ask for confirmation and take a snapshot first.</span></div>`)}
        ${card('Result: 5 rows, 4 ms', table(d.type === 'postgres' ? [{ h: 'id', v: x => x[0] }, { h: 'customer_id', v: x => x[1] }, { h: 'starts_at', v: x => x[2] }, { h: 'status', v: x => x[3] }] : [{ h: 'ID', v: x => x[0] }, { h: 'post_title', v: x => x[1] }, { h: 'post_status', v: x => x[2] }],
          d.type === 'postgres' ? [[41882, 9113, '2026-11-07 10:30', 'confirmed'], [41881, 2207, '2026-11-07 10:00', 'confirmed'], [41880, 8840, '2026-11-07 09:30', 'pending'], [41879, 1022, '2026-11-06 17:00', 'cancelled'], [41878, 9113, '2026-11-06 16:30', 'confirmed']] : [[3911, 'Agege bread (large)', 'publish'], [3907, 'Coconut buns (6)', 'publish'], [3899, 'Meat pie', 'publish'], [3890, 'Chin chin (500 g)', 'draft'], [3884, 'Puff puff (12)', 'publish']], { dense: true }), { pad: false, actions: `<button data-action="toast" data-msg="Exported result.csv (demo)." class="${K.btnGhost}">${icon('ph-download-simple')}CSV</button>` })}
      </div></div>`;
  }
  function backups(d) {
    return `${d.pitr ? card('Restore to a point in time', `<div class="flex flex-wrap items-end gap-3"><div><label class="${K.label}">Date and time</label><input type="datetime-local" class="${K.input} w-60" value="2026-11-05T09:05"></div><button data-action="restore-open" data-svc="${d.id}" data-when="5 Nov 2026, 09:05:00" class="${K.btnPrimary}">Restore to this moment</button></div>${hint('Continuous archiving means you can go back to any second in the last 7 days, for example just before a bad migration.')}`) + '<div class="h-5"></div>' : ''}
      ${card('Backup runs', table([{ h: 'Taken', v: p => esc(p.when) }, { h: 'Type', v: p => badge(p.kind) }, { h: 'Snapshot', v: p => `<span class="font-mono text-[12px]">${p.id}</span>` }, { h: 'Size', v: p => p.size }, { h: '', cls: 'text-right', v: p => `<button data-action="restore-open" data-svc="${d.id}" data-when="${esc(p.when)}" class="${K.btn}">Restore</button> <button data-action="toast" data-msg="Downloading ${p.id}.sql.zst (demo)." class="${K.btnGhost}">${icon('ph-download-simple')}</button>` }], B.restorePoints(d).map(p => ({ ...p, size: (d.sizeGb * 0.11).toFixed(2) + ' GB', kind: 'Hourly' })).slice(0, 6)), { pad: false, actions: `<a class="${K.btnGhost}" href="#/backups/policies">Policy</a>` })}`;
  }
  function metrics(d) {
    const L = B.labels(R()), g = (k, b, a, n, o) => B.series(k + d.id, R(), b, a, n, o);
    return `<div class="mb-3 flex justify-end">${UI.ranges(R())}</div><div class="grid gap-4 lg:grid-cols-2">
      ${metricPanel({ title: 'CPU', value: d.cpu + '%', series: [{ name: 'CPU', values: g('dcpu', d.cpu, 8, 6, { max: 100 }) }], labels: L, unit: '%', max: 100 })}
      ${metricPanel({ title: 'Memory', value: d.memMb + ' MB', series: [{ name: 'Memory', values: g('dmem', d.memMb, 40, 30, { dp: 0 }) }], labels: L, unit: ' MB', max: d.memLimitMb })}
      ${metricPanel({ title: 'Cache hit ratio', value: '99.2%', sub: 'Above 99% is healthy', series: [{ name: 'Hit %', values: g('dhit', 99.2, .3, .4, { max: 100 }) }], labels: L, unit: '%' })}
      ${metricPanel({ title: 'Transactions per second', value: '64', series: [{ name: 'Commits', values: g('dtps', 64, 30, 15) }, { name: 'Rollbacks', values: g('drb', 0.4, .2, .3), color: '#e11d48' }], labels: L })}
    </div>`;
  }
  function logs(d) { return B.logView(Array.from({ length: 18 }, (_, i) => ({ ts: `10:${String(10 + i).padStart(2, '0')}:0${i % 10}`, level: i === 7 ? 'warn' : 'info', replica: d.name + '-1', msg: i === 7 ? 'duration: 1421.882 ms  statement: SELECT * FROM slots WHERE day = $1 ORDER BY starts_at' : i % 5 === 0 ? 'checkpoint complete: wrote 412 buffers (2.5%); write=0.9 s' : 'connection authorized: user=app database=app application_name=booking-api' }))); }
  function users(d) {
    return card('Database users', table([{ h: 'User', v: u => `<span class="font-mono text-[12px]">${u[0]}</span>` }, { h: 'Can', v: u => u[1] }, { h: 'Used by', v: u => u[2] }, { h: '', cls: 'text-right', v: () => `<button data-action="toast" data-msg="Password rotated. Linked services were updated and restarted one at a time (demo)." class="${K.btn}">Rotate password</button>` }], [['app', 'Read and write app tables', 'booking-api'], ['readonly', 'Read only', 'Query console, analytics'], ['backup', 'Read all, for backups', 'Backup jobs']]), { pad: false, hint: 'Rotating a password updates every linked service automatically.' });
  }
  function settings(d) {
    const sep = '<div class="border-t border-zinc-100 dark:border-zinc-800"></div>';
    return card('Settings', [field('Version', `<div class="flex items-center gap-2"><span class="text-[13px]">${esc(d.engine)}</span><button data-action="toast" data-msg="Upgrade wizard: takes a backup, upgrades a copy, runs checks, then switches (demo)." class="${K.btn}">Check upgrades</button></div>`), field('Public access', toggle(false), 'Off: only services in this environment can connect.'), field('Memory limit', `<input class="${K.input} w-24" value="${d.memLimitMb}"> MB`), field('Custom configuration', `<textarea rows="3" class="${K.input} h-auto py-2 font-mono">${d.type === 'postgres' ? 'shared_buffers = 512MB\nwork_mem = 16MB' : d.type === 'redis' ? 'maxmemory-policy allkeys-lru' : 'innodb_buffer_pool_size = 512M'}</textarea>`), field('Backups', `<a class="${K.link}" href="#/backups/policies">${d.pitr ? 'Point-in-time + Databases hourly' : d.type === 'redis' ? 'Settings only' : 'Databases hourly'}</a>`)].join(sep));
  }

  /* ---------- Backups hub ---------- */
  B.views.backups = function (r) {
    const w = B.ws(), b = w.backups, tab = r.parts[1] || 'overview';
    const items = [['overview', 'Coverage', 'ph-shield-check'], ['runs', 'Runs', 'ph-list-checks', b.runs.length], ['policies', 'Policies', 'ph-calendar'], ['destinations', 'Storage', 'ph-cloud'], ['drills', 'Restore drills', 'ph-seal-check']];
    const svcs = w.services, failing = svcs.filter(s => Object.values(s.backup).includes('fail'));
    const c = v => v === 'ok' ? `<span title="Backed up">${icon('ph-check-circle', 'text-lg text-emerald-500')}</span>` : v === 'fail' ? `<span title="Failing">${icon('ph-x-circle', 'text-lg text-rose-500')}</span>` : `<span title="Nothing to back up">${icon('ph-minus', 'text-zinc-300 dark:text-zinc-600')}</span>`;
    let body = '';
    if (tab === 'overview') body = `
      ${card('', table([
        { h: 'Service', v: s => `<a class="${K.link}" href="#/${s.kind === 'database' ? 'database' : 'service'}/${s.id}/backups">${esc(s.name)}</a> ${badge(esc(s.env))}` },
        { h: 'Project', v: s => esc(B.project(s.project).name) },
        { h: 'Database', cls: 'text-center', v: s => c(s.backup.db) }, { h: 'Volumes', cls: 'text-center', v: s => c(s.backup.files) }, { h: 'Settings', cls: 'text-center', v: s => c(s.backup.settings) },
        { h: 'Policy', v: s => `<span class="text-[12px]">${s.pitr ? 'Point-in-time' : s.kind === 'database' && s.type !== 'redis' ? 'Databases hourly' : 'Standard nightly'}</span>` },
        { h: 'Last good', v: s => `<span class="text-[12px]">${s.backup.files === 'fail' ? 'Volumes: 9 days ago' : s.kind === 'database' ? 'Today 10:00' : 'Today 02:00'}</span>` },
      ], svcs).replace('<table', '<table') + `<div class="flex items-center justify-between border-t border-zinc-200 px-3 py-2.5 text-[13px] dark:border-zinc-800"><span class="inline-flex items-center gap-2">${icon('ph-brain')}<b>control-01</b> <span class="${K.muted}">the platform itself: all settings, secrets (encrypted), users and history</span></span>${status('ok', 'Hourly, 12 min ago')}</div>`, { pad: false })}`;
    if (tab === 'runs') body = card('', table([
      { h: 'Status', v: x => x.status === 'ok' ? status('ok', 'Succeeded') : status('err', 'Failed') },
      { h: 'Target', v: x => `<span class="font-mono text-[12px]">${esc(x.target)}</span>` }, { h: 'Kind', v: x => badge(x.kind) }, { h: 'Policy', v: x => esc(x.policy) },
      { h: 'Started', v: x => esc(x.started) }, { h: 'Took', v: x => x.duration }, { h: 'Size', v: x => x.size },
      { h: 'Detail', v: x => x.error ? `<span class="text-[12px] text-rose-600 dark:text-rose-400">${esc(x.error)}</span>` : `<span class="text-[12px] ${K.muted}">verified</span>` },
    ], b.runs, { empty: 'No runs yet.' }), { pad: false });
    if (tab === 'policies') body = `<div class="grid gap-4 lg:grid-cols-2">${b.policies.map(p => `<div class="${K.card} p-4"><div class="flex items-start justify-between gap-2"><div><p class="font-semibold">${esc(p.name)}</p><p class="text-[13px] ${K.muted}">${esc(p.what)}</p></div>${badge(p.applied + ' attached')}</div>
      <dl class="mt-3 space-y-1.5 text-[13px]">${[['Schedule', p.schedule], ['Keep', p.keep], ['Stored in', p.dest.split(' + ').map(x => b.destinations.find(d => d.id === x)?.name || x).join(' + ')], ['Before each deploy', 'Snapshot'], ['Alert if', 'A run fails, or nothing succeeded in 26 h']].map(([k, v]) => `<div class="flex justify-between gap-3"><dt class="${K.muted}">${k}</dt><dd class="text-right">${esc(v)}</dd></div>`).join('')}</dl>
      <div class="mt-3 flex gap-1.5"><button data-action="toast" data-msg="Edit policy: schedule in plain words or cron, retention (hourly/daily/weekly/monthly), destinations, hooks, compression (demo)." class="${K.btn}">Edit</button><button data-action="toast" data-msg="Started a run for every service on this policy (demo)." class="${K.btnGhost}">Run now</button></div></div>`).join('')}</div>${hint('Retention example: "7 daily, 4 weekly, 6 monthly" keeps one backup per day for a week, one per week for a month, and one per month for half a year.')}`;
    if (tab === 'destinations') body = `<div class="grid gap-4 lg:grid-cols-2">${b.destinations.map(d => `<div class="${K.card} p-4"><div class="flex items-start justify-between gap-2"><div><p class="font-semibold">${esc(d.name)}</p><p class="text-[13px] ${K.muted}">${esc(d.type)}, bucket <span class="font-mono">${esc(d.bucket)}</span>, ${esc(d.region)}</p></div>${status(d.status, d.status === 'ok' ? 'Connected' : 'Nearly full')}</div>
      <div class="mt-3 text-[13px]"><div class="mb-1 flex justify-between"><span>${d.usedGb} GB used</span><span class="${K.muted}">${d.quotaGb ? `quota ${d.quotaGb} GB` : 'no quota'}</span></div>${meter(d.quotaGb ? d.usedGb / d.quotaGb * 100 : 20)}</div>
      <p class="mt-2 text-[12px] ${K.muted}">${icon('ph-lock-simple')} Encrypted before upload with your key. ${esc(d.note)}</p>
      <div class="mt-3 flex gap-1.5"><button data-action="toast" data-msg="Connection test passed: write, read, delete in 1.2 s (demo)." class="${K.btn}">Test</button><button data-action="toast" data-msg="Edit destination (demo)." class="${K.btnGhost}">Edit</button></div></div>`).join('')}
      <button data-action="toast" data-msg="Add storage: S3, Backblaze B2, Cloudflare R2, Wasabi, MinIO, SFTP or another server (demo)." class="${K.card} flex min-h-[150px] items-center justify-center gap-2 border-dashed text-[13px] font-medium text-zinc-500 hover:border-zinc-400">${icon('ph-plus')}Add storage</button></div>
      <div class="mt-4">${card('Your encryption key', `<p class="text-[13px]">Backups are locked with a key that only you hold. Without it, nobody can read them, including us. <b>Store it somewhere safe outside Stackstead.</b></p><div class="mt-3 flex gap-2"><button data-action="toast" data-msg="Key shown once, then hidden again. This is logged (demo)." class="${K.btn}">Show recovery key</button><button data-action="toast" data-msg="Downloaded stackstead-recovery-kit.pdf (demo)." class="${K.btn}">Download recovery kit</button></div>`)}</div>`;
    if (tab === 'drills') body = `${verdict('ok', '<b>Your backups are proven to work.</b> Every Sunday at 03:00, two services are restored into hidden test copies and checked. Results land here and in Activity.')}
      ${card('', table([{ h: 'When', v: x => esc(x.when) }, { h: 'Service', v: x => `<span class="font-mono text-[12px]">${esc(x.target)}</span>` }, { h: 'Result', v: x => status(x.result === 'pass' ? 'ok' : 'err', x.result === 'pass' ? 'Passed' : 'Failed') }, { h: 'What was checked', v: x => `<span class="text-[12px]">${esc(x.detail)}</span>` }], b.drills, { empty: 'No drills yet.' }), { pad: false, actions: `<button data-action="toast" data-msg="Drill started for bakery-shop. Results in about 3 minutes (demo)." class="${K.btn}">Run a drill now</button>` })}`;
    const full = svcs.length - failing.length;
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Backups', desc: 'One place for every backup: databases, volumes, settings and the platform itself. Each service\'s backup covers all its parts, so a restore brings back the whole service.', actions: `<button data-action="toast" data-msg="Started 12 backup jobs (demo)." class="${K.btn}">${icon('ph-play')}Run all now</button><button data-action="restore-open" data-svc="bakery-shop" data-when="Today 02:04" class="${K.btnPrimary}">${icon('ph-clock-counter-clockwise')}Restore</button>` })}
      ${verdict(failing.length ? 'warn' : 'ok', failing.length ? `<b>${full} of ${svcs.length} services are fully backed up.</b> ${failing.map(s => esc(s.name)).join(', ')}: volume backups have been failing for 9 days because Backblaze storage is full.` : `<b>All ${svcs.length} services are fully backed up.</b> The last restore drill passed on Sunday.`, failing.length && w.issues.find(i => i.id === 'iss-1') ? `<button data-action="issue-fix" data-id="iss-1" class="${K.btn}">Fix it</button>` : '')}
      ${facts([['Fully covered', `${full} / ${svcs.length}`], ['Last run', 'Today 10:00'], ['Failed, 7 days', failing.length ? '9' : '0'], ['Stored', `${b.destinations.reduce((a, d) => a + d.usedGb, 0).toFixed(1)} GB`], ['Last drill', 'Passed Sunday'], ['Platform backup', '12 min ago']])}
      <div class="mb-5 mt-5 border-b border-zinc-200 dark:border-zinc-800">${tabs(items, tab, k => `#/backups/${k}`)}</div>
      ${body}
    </div>`;
  };

  /* ---------- Restore wizard (a state machine: choose, prepare, check, apply) ---------- */
  function restoreStep(svcId, when, step) {
    const s = B.svc(svcId);
    const steps = ['Choose', 'Prepare', 'Check', 'Apply'];
    const head = `<div class="flex items-center gap-2 border-b border-zinc-200 px-5 py-3 text-[13px] dark:border-zinc-800">${steps.map((x, i) => `<span class="inline-flex items-center gap-1.5 ${i === step ? 'font-semibold' : K.muted}"><span class="grid h-5 w-5 place-items-center rounded-full text-[11px] ${i < step ? 'bg-emerald-500 text-white' : i === step ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900' : 'bg-zinc-200 dark:bg-zinc-700'}">${i < step ? icon('ph-check') : i + 1}</span>${x}</span>${i < 3 ? icon('ph-caret-right', 'text-zinc-300') : ''}`).join('')}<button data-action="overlay-close" class="${K.btnGhost} ml-auto h-7 w-7 px-0">${icon('ph-x')}</button></div>`;
    let body = '', foot = '';
    if (step === 0) {
      body = `<div class="space-y-3 p-5"><p class="text-[13px]">Restore <b>${esc(s.name)}</b> to <b>${esc(when)}</b>.</p>
        <label class="flex cursor-pointer gap-3 rounded-lg border border-zinc-900 p-3 dark:border-zinc-100"><input type="radio" name="rm" checked class="mt-1"><span><span class="block text-[13px] font-semibold">Into a test copy first (recommended)</span><span class="text-[12px] ${K.muted}">A separate copy at restore-${esc(s.name)}.preview.example. Check it, then swap it in. The live service is not touched.</span></span></label>
        <label class="flex cursor-pointer gap-3 rounded-lg border border-zinc-200 p-3 dark:border-zinc-700"><input type="radio" name="rm" class="mt-1"><span><span class="block text-[13px] font-semibold">Replace the live service</span><span class="text-[12px] ${K.muted}">Changes made after ${esc(when)} are lost. A snapshot of the current state is taken first so this can be undone.</span></span></label>
        <div class="grid gap-2 pt-1 text-[13px] sm:grid-cols-3">${[['Database', s.backup.db !== 'na'], ['Volumes', s.backup.files !== 'na'], ['Settings', true]].map(([l, on]) => `<label class="flex items-center gap-2 rounded-md border border-zinc-200 px-3 py-2 dark:border-zinc-700"><input type="checkbox" ${on ? 'checked' : 'disabled'}>${l}</label>`).join('')}</div></div>`;
      foot = `<button data-action="overlay-close" class="${K.btnGhost}">Cancel</button><button data-action="restore-step" data-svc="${svcId}" data-when="${esc(when)}" data-step="1" class="${K.btnPrimary}">Prepare restore</button>`;
    }
    if (step === 1) { body = `<div class="p-5"><div id="rs-run"></div></div>`; foot = `<button id="rs-next" disabled data-action="restore-step" data-svc="${svcId}" data-when="${esc(when)}" data-step="2" class="${K.btnPrimary}">Continue</button>`; }
    if (step === 2) { body = `<div class="space-y-3 p-5">${verdict('ok', `<b>The test copy works.</b> Home page answered 200 in 0.4 s, admin login page loads, 3,912 products and 6,201 orders found.`)}<p class="text-[13px]">Test copy: <span class="font-mono">restore-${esc(s.name)}.preview.example</span> ${badge('password protected')}</p><p class="text-[13px] ${K.muted}">Look around before deciding. The copy is deleted automatically after 24 hours if you do nothing.</p></div>`; foot = `<button data-action="overlay-close" class="${K.btnGhost}">Keep live as is</button><button data-action="restore-step" data-svc="${svcId}" data-when="${esc(when)}" data-step="3" class="${K.btnDanger}">Swap the copy in</button>`; }
    if (step === 3) { body = `<div class="p-5"><div id="rs-run"></div></div>`; foot = `<button id="rs-next" disabled data-action="overlay-close" class="${K.btnPrimary}">Done</button>`; }
    UI.modal(head + body + `<div class="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800">${foot}</div>`, { wide: true });
    if (step === 1) UI.runSteps(UI.$('#rs-run'), ['Downloading snapshot 51aa0e (2.1 GB) from Backblaze', 'Decrypting with your key', 'Creating test copy restore-' + s.name, 'Restoring database and volumes', 'Starting and running checks']).then(() => { UI.$('#rs-next').disabled = false; });
    if (step === 3) UI.runSteps(UI.$('#rs-run'), ['Snapshot of the current live state (undo point)', 'Switching traffic to the restored copy', 'Health check passed', 'Old version kept for 24 h in case you want it back']).then(() => { UI.$('#rs-next').disabled = false; UI.toast('Restore complete. Recorded in Activity with an undo point.'); });
  }
  Object.assign(B.actions, {
    'restore-open'(el) { restoreStep(el.dataset.svc, el.dataset.when, 0); },
    'restore-step'(el) { restoreStep(el.dataset.svc, el.dataset.when, +el.dataset.step); },
  });
})();
