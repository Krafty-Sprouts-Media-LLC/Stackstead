/* Stackstead demo v2: Service (app) page with all tabs. */
(function () {
  const { esc, K, icon, dot, status, svcStatus, depStatus, badge, card, table, facts, verdict, pageHeader, tabs, metricPanel, chart, field, toggle, hint, explain, svcIcon, meter } = UI;
  const R = () => B.state.range;

  /* ---------- Shared generators (also used by Logs explorer) ---------- */
  B.genLogs = function (svc, n = 40) {
    const r = B.rng('logs' + svc.id), lines = [], now = Date.now();
    const paths = svc.type === 'wordpress' ? ['/shop/', '/product/agege-bread/', '/checkout/', '/wp-json/wc/store/cart', '/', '/product/coconut-buns/'] : svc.type === 'laravel' ? ['/api/availability', '/api/bookings', '/api/bookings/8812', '/api/health', '/api/slots?day=2026-11-07'] : ['/', '/dashboard', '/api/session', '/orders', '/_next/static/chunks/app.js'];
    for (let i = n - 1; i >= 0; i--) {
      const t = new Date(now - i * (9000 + r() * 20000));
      const ts = t.toLocaleTimeString([], { hour12: false });
      const x = r(), path = paths[Math.floor(r() * paths.length)];
      let level = 'info', msg;
      if (svc.id === 'booking-api' && x > 0.82) { level = x > 0.95 ? 'error' : 'warn'; msg = level === 'error' ? `upstream timed out (30 s) while reading /api/availability. SQLSTATE[HY000]: General error: 2006 server has gone away` : `slow request ${path} took ${(1.4 + r() * 1.6).toFixed(2)}s (query: select * from slots where day = ?)`; }
      else if (svc.type === 'wordpress' && x > 0.9) { level = 'warn'; msg = x > 0.96 ? 'blocked: 31 login attempts to /wp-login.php from 185.220.101.4 in 60 s' : 'PHP Warning: Undefined array key "variation" in wp-content/plugins/woo-extra/cart.php on line 88'; }
      else if (x > 0.97) { level = 'debug'; msg = 'cache miss: availability:2026-11-07 (rebuilding)'; }
      else { const ms = Math.round((svc.p95 || 200) * (0.15 + r() * 0.7)); msg = `${['GET', 'GET', 'GET', 'POST'][Math.floor(r() * 4)]} ${path} ${r() > 0.97 ? 404 : 200} ${ms}ms`; }
      lines.push({ ts, level, msg, svc: svc.name, replica: svc.replicas > 1 ? `${svc.name}-${1 + Math.floor(r() * svc.replicas)}` : `${svc.name}-1` });
    }
    return lines;
  };
  const LV = { error: 'log-err', warn: 'log-warn', info: 'log-info', debug: 'log-debug' };
  B.logView = (lines, h = 'h-[420px]') => `<div class="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950"><div class="scroll-thin ${h} overflow-y-auto p-3 font-mono text-[12px] leading-5">${lines.map(l => `<div class="flex gap-3 whitespace-pre-wrap"><span class="log-dim shrink-0">${l.ts}</span><span class="w-12 shrink-0 uppercase ${LV[l.level]}">${l.level}</span><span class="log-dim hidden shrink-0 md:inline">${esc(l.replica)}</span><span class="${LV[l.level]}">${esc(l.msg)}</span></div>`).join('')}</div></div>`;

  /* ---------- Page ---------- */
  B.views.service = function (r) {
    const s = B.svc(r.parts[1]);
    if (!s) return `<div class="${K.page}">${UI.empty('ph-cube', 'Service not found', 'It may belong to another workspace.', `<a class="${K.btn}" href="#/projects">Projects</a>`)}</div>`;
    const tab = r.parts[2] || 'overview';
    const deps = B.ws().deployments.filter(d => d.svc === s.id);
    const last = B.ws().deployments.find(d => d.id === s.lastDeploy);
    const issue = B.ws().issues.find(i => i.target === s.id);
    const tabItems = [['overview', 'Overview', 'ph-gauge'], ['deployments', 'Deployments', 'ph-rocket-launch', deps.length], ['logs', 'Logs', 'ph-scroll'], ['metrics', 'Metrics', 'ph-chart-line'], ['terminal', 'Terminal', 'ph-terminal-window'], ['backups', 'Backups', 'ph-shield-check'], ['settings', 'Settings', 'ph-gear']];
    const vt = s.status === 'degraded' ? 'warn' : s.status === 'sleeping' ? 'idle' : issue ? 'warn' : 'ok';
    const vtext = s.status === 'degraded' ? `<b>Responding slowly.</b> 95% of requests finish within ${(s.p95 / 1000).toFixed(1)} s (normally 0.4 s) and ${s.errRate}% fail. CPU is at its 1-core limit and memory at ${Math.round(s.memMb / s.memLimitMb * 100)}%. A fix is waiting for your approval.`
      : s.status === 'sleeping' ? `<b>Sleeping to save resources.</b> It wakes up automatically on the next visit, in about 4 seconds.`
      : issue ? `<b>Running normally,</b> but ${esc(issue.title.toLowerCase())}.`
      : `<b>Healthy.</b> ${s.p95 ? `95% of requests finish within ${s.p95} ms, ` : ''}${s.errRate ? `${s.errRate}% errors, ` : 'no errors, '}up ${s.uptime30}% over 30 days.`;
    const vAction = s.status === 'degraded' ? `<button data-action="approval-open" data-id="apr-2" class="${K.btn}">Review fix</button>` : issue && issue.autoFixable ? `<button data-action="issue-fix" data-id="${issue.id}" class="${K.btn}">Fix it</button>` : '';
    const src = s.source.type === 'git' ? `${icon('ph-github-logo')} ${esc(s.source.repo)} <span class="${K.muted}">@</span> ${esc(s.source.branch)}` : `${icon('ph-cube')} <span class="font-mono text-[12px]">${esc(s.source.image)}</span>`;
    const views = { overview, deployments, logs, metrics, terminal, backups, settings };
    return `<div class="${K.page}">
      <div class="mb-4 flex flex-wrap items-start gap-3">
        ${svcIcon(s, 'h-11 w-11 text-2xl')}
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-2"><h1 class="${K.h1}">${esc(s.name)}</h1>${svcStatus(s.status)}${badge(esc(s.env))}</div>
          <p class="mt-0.5 text-[13px] ${K.muted}">${esc(s.title)}. ${esc(B.TYPES[s.type].label)}, built with ${esc(s.builder)}</p>
        </div>
        <div class="flex flex-wrap items-center gap-1.5">
          <a href="#" data-action="toast" data-msg="Opens https://${esc(s.url)} in a new tab." class="${K.btn}">${icon('ph-arrow-up-right')}Open</a>
          <a href="#/service/${s.id}/terminal" class="${K.btn}">${icon('ph-terminal-window')}Terminal</a>
          <div class="relative inline-flex"><button data-action="deploy-svc" data-id="${s.id}" class="${K.btnPrimary} rounded-r-none">${icon('ph-rocket-launch')}Deploy</button><button data-action="svc-menu" class="${K.btnPrimary} rounded-l-none border-l border-zinc-700 px-2 dark:border-zinc-300" aria-label="More deploy actions">${icon('ph-caret-down')}</button>
            <div id="svc-menu" class="absolute right-0 top-9 z-30 hidden w-60 rounded-lg border border-zinc-200 bg-white p-1 shadow-lg dark:border-zinc-700 dark:bg-zinc-900">
              ${[['ph-arrows-clockwise', 'Redeploy current version'], ['ph-broom', 'Rebuild without cache'], ['ph-arrow-clockwise', 'Restart (no rebuild)'], ['ph-moon', 'Put to sleep'], ['ph-stop', 'Stop'], ['', ''], ['ph-copy', 'Clone to another environment'], ['ph-arrows-left-right', 'Move to another server'], ['ph-export', 'Export as compose file']].map(([ic, l]) => l ? `<button data-action="toast" data-msg="${l}: you will see what changes before it runs (demo)." class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px] hover:bg-zinc-100 dark:hover:bg-zinc-800">${icon(ic, 'text-zinc-500')}${l}</button>` : '<div class="my-1 border-t border-zinc-100 dark:border-zinc-800"></div>').join('')}
            </div></div>
        </div>
      </div>
      ${facts([
        ['Address', `<span class="font-mono text-[12px]">${esc(s.url)}</span>${s.urls && s.urls.length > 1 ? ` <span class="${K.muted}">+${s.urls.length - 1}</span>` : ''}`],
        ['Source', src],
        ['Server', `<a class="${K.link}" href="#/server/${s.server}">${esc(s.server)}</a> <span class="${K.muted}">× ${s.replicas}</span>`],
        ['Last deploy', last ? `${depStatus(last.status)} <span class="${K.muted}">${esc(last.started)}</span>` : 'n/a'],
        ['Resources', `${s.cpuLimit} CPU, ${s.memLimitMb >= 1024 ? s.memLimitMb / 1024 + ' GB' : s.memLimitMb + ' MB'}`],
        ['Backups', Object.values(s.backup).includes('fail') ? status('err', 'Uploads failing') : status('ok', 'All covered')],
      ])}
      <div class="mt-4">${verdict(vt, vtext, vAction)}</div>
      <div class="mb-5 border-b border-zinc-200 dark:border-zinc-800">${tabs(tabItems, tab, k => `#/service/${s.id}/${k}`)}</div>
      ${(views[tab] || overview)(s, r)}
    </div>`;
  };

  /* ---------- Overview ---------- */
  function overview(s) {
    const L = B.labels(R());
    const rps = B.series('rps' + s.id, R(), s.rps, s.rps * 0.5, s.rps * 0.3, { min: 0 });
    const p95 = B.series('p95' + s.id, R(), s.p95 * (s.status === 'degraded' ? 0.45 : 1), s.p95 * 0.15, s.p95 * 0.2, { min: 10, dp: 0, spike: s.status === 'degraded' ? { withinMin: 85, add: s.p95 * 0.6 } : null });
    const cpu = B.series('cpu' + s.id, R(), s.cpu * (s.status === 'degraded' ? 0.6 : 1), Math.max(2, s.cpu * 0.3), Math.max(2, s.cpu * 0.3), { min: 0, max: 100, spike: s.status === 'degraded' ? { withinMin: 85, add: 35 } : null });
    const mem = B.series('mem' + s.id, R(), s.memMb, s.memMb * 0.05, s.memMb * 0.05, { min: 0, dp: 0 });
    const deps = B.ws().deployments.filter(d => d.svc === s.id).slice(0, 4);
    return `<div class="mb-3 flex items-center justify-between"><h2 class="${K.h2}">Health</h2>${UI.ranges(R())}</div>
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        ${metricPanel({ title: 'Requests per second', value: `${s.rps}`, sub: 'Across all replicas', series: [{ name: 'req/s', values: rps }], labels: L, fmt: v => v.toFixed(1) })}
        ${metricPanel({ title: 'Response time (p95)', value: `${s.p95} ms`, sub: s.status === 'degraded' ? '4.5× slower than usual' : 'Normal', series: [{ name: 'p95', values: p95 }], labels: L, unit: ' ms', threshold: { value: 1000, label: 'alert at 1 s' }, explainQ: `Why is ${s.name} slow?` })}
        ${metricPanel({ title: 'CPU, % of limit', value: `${s.cpu}%`, sub: `Limit: ${s.cpuLimit} core${s.cpuLimit > 1 ? 's' : ''}`, series: [{ name: 'CPU', values: cpu }], labels: L, unit: '%', max: 100 })}
        ${metricPanel({ title: 'Memory', value: `${s.memMb} MB`, sub: `${Math.round(s.memMb / s.memLimitMb * 100)}% of ${s.memLimitMb} MB limit`, series: [{ name: 'Memory', values: mem }], labels: L, unit: ' MB', max: s.memLimitMb })}
      </div>
      <div class="mt-5 grid gap-5 xl:grid-cols-3">
        <div class="space-y-5 xl:col-span-2">
          ${card('Recent deployments', table([{ h: 'Status', v: d => depStatus(d.status) }, { h: 'Change', v: d => `<a class="${K.link}" href="#/service/${s.id}/deployments/${d.id}">${esc(d.msg)}</a>` }, { h: 'By', v: d => esc(d.by) }, { h: 'When', v: d => esc(d.started) }], deps, { empty: 'No deployments yet.' }), { pad: false, actions: `<a href="#/service/${s.id}/deployments" class="${K.btnGhost}">All</a>` })}
          ${card('Latest log lines', B.logView(B.genLogs(s, 12), 'h-[240px]'), { actions: `${explain(`Summarise the last hour of ${s.name} logs`, 'Explain logs')}<a href="#/service/${s.id}/logs" class="${K.btnGhost}">Open logs</a>` })}
        </div>
        <div class="space-y-5">
          ${card('Replicas', table([{ h: 'Name', v: x => `<span class="font-mono text-[12px]">${x.n}</span>` }, { h: 'Status', v: x => status(x.t, x.l) }, { h: 'CPU', v: x => x.c }, { h: 'Up', v: x => x.u }], Array.from({ length: s.replicas }, (_, i) => ({ n: `${s.name}-${i + 1}`, t: s.status === 'sleeping' ? 'idle' : s.status === 'degraded' ? 'warn' : 'ok', l: s.status === 'sleeping' ? 'Sleeping' : s.status === 'degraded' ? 'Throttled' : 'Running', c: `${s.cpu}%`, u: '1 h 22 m' }))), { pad: false })}
          ${s.workers ? card('Workers', table([{ h: 'Process', v: x => `<b>${x.name}</b><div class="font-mono text-[11px] ${K.muted}">${esc(x.cmd)}</div>` }, { h: 'Status', v: x => status('ok', 'Running') }], s.workers), { pad: false, hint: 'Background processes that share this service\'s code and settings.' }) : ''}
          ${card('Storage', s.volumes.length ? table([{ h: 'Volume', v: v => `<span class="font-mono text-[12px]">${esc(v.name)}</span><div class="font-mono text-[11px] ${K.muted}">${esc(v.mount)}</div>` }, { h: 'Size', v: v => v.size }], s.volumes) : `<p class="px-4 py-4 text-[13px] ${K.muted}">No persistent storage. The service keeps no files between deploys.</p>`, { pad: false })}
          ${s.depends ? card('Connects to', `<div class="space-y-1.5">${s.depends.map(d => { const x = B.svc(d); return `<a href="#/${x.kind === 'database' ? 'database' : 'service'}/${d}" class="flex items-center gap-2 text-[13px] hover:underline">${dot(UI.svcTone(x.status))}<span class="font-mono">${esc(d)}</span><span class="${K.muted}">${esc(x.engine || B.TYPES[x.type].label)}</span></a>`; }).join('')}</div>`) : ''}
        </div>
      </div>`;
  }

  /* ---------- Deployments ---------- */
  const STAGES = [['Queued', 'Waiting for a build slot'], ['Clone', 'Fetching the code'], ['Build', 'Building the image'], ['Release', 'Running release command'], ['Start & check', 'Starting next to the old version and checking health'], ['Switch traffic', 'Sending visitors to the new version']];
  function deployments(s, r) {
    const deps = B.ws().deployments.filter(d => d.svc === s.id);
    const id = r.parts[3];
    if (id) return deploymentDetail(s, deps.find(d => d.id === id));
    return `${s.source.type === 'git' ? verdict('idle', `Deploys automatically on every push to <b>${esc(s.source.branch)}</b> of ${esc(s.source.repo)} after GitHub checks pass. Pull requests get preview environments.`, `<a href="#/service/${s.id}/settings" class="${K.btn}">Deploy settings</a>`) : ''}
    ${card('', table([
      { h: 'Status', v: d => depStatus(d.status) },
      { h: 'ID', v: d => `<a class="${K.link} font-mono text-[12px]" href="#/service/${s.id}/deployments/${d.id}">${d.id}</a>` },
      { h: 'Change', v: d => `<span class="block max-w-[340px] truncate">${esc(d.msg)}</span><span class="text-[12px] ${K.muted}">${d.commit ? `<span class="font-mono">${d.commit}</span> on ${esc(d.branch)}` : esc(d.via)}</span>` },
      { h: 'By', v: d => `${esc(d.by)}<div class="text-[12px] ${K.muted}">${esc(d.via)}</div>` },
      { h: 'Started', v: d => esc(d.started) },
      { h: 'Duration', v: d => d.duration || `<span class="${K.muted}">running</span>` },
      { h: '', cls: 'text-right', v: d => d.status === 'superseded' ? `<button data-action="rollback" data-id="${d.id}" class="${K.btn}">${icon('ph-arrow-counter-clockwise')}Roll back</button>` : d.status === 'building' ? `<button data-action="toast" data-msg="Cancelled ${d.id}. The live version was not touched (demo)." class="${K.btnGhost}">Cancel</button>` : '' },
    ], deps, { empty: 'No deployments yet.' }), { pad: false })}`;
  }
  function deploymentDetail(s, d) {
    if (!d) return UI.empty('ph-rocket', 'Deployment not found', '');
    const stageState = i => d.status === 'failed' ? (i < d.failedStage ? 'ok' : i === d.failedStage ? 'err' : 'idle') : d.status === 'building' ? (i < d.stage ? 'ok' : i === d.stage ? 'run' : 'idle') : d.status === 'cancelled' ? (i < 2 ? 'ok' : i === 2 ? 'idle' : 'idle') : 'ok';
    const dur = ['2 s', '4 s', '1 m 38 s', '9 s', '22 s', '1 s'];
    const build = [
      ['log-dim', `#1 [internal] load build definition from Dockerfile`],
      ['log-dim', `#2 [internal] load metadata for docker.io/library/php:8.4-fpm-alpine`],
      ['log-info', `#5 [deps 2/4] RUN composer install --no-dev --optimize-autoloader`],
      ['log-info', `#5 Installing dependencies from lock file (98 packages)`],
      ['log-ok', `#5 DONE 41.2s`],
      ['log-info', `#7 [assets 3/4] RUN npm ci && npm run build`],
      ['log-ok', `#7 DONE 33.9s`],
      ['log-info', `#9 exporting to image, pushing registry.local/${s.name}:${d.commit || 'latest'}`],
      ...(d.status === 'building' ? [['log-info', `#7 [assets 3/4] vite v8.3.6 building for production...`]] : [['log-ok', `#9 DONE 6.1s`], ['log-info', `release: php artisan config:cache && php artisan route:cache`], ['log-ok', `release: done in 2.8s`]]),
      ...(d.status === 'failed' ? [['log-info', 'start: container analytics-2 started'], ['log-warn', 'health: GET /api/health -> timeout (attempt 3/3)'], ['log-err', 'health: failed after 60s. Rolling back: traffic stays on the previous version.']] : d.status === 'live' || d.status === 'superseded' ? [['log-ok', 'health: GET /api/health 200 in 41ms (3/3)'], ['log-ok', 'traffic: switched 100% to new version, old version kept for 24 h']] : []),
    ];
    return `<div class="mb-4"><a href="#/service/${s.id}/deployments" class="text-[13px] ${K.muted} hover:underline">${icon('ph-arrow-left')} All deployments</a></div>
      <div class="mb-4 flex flex-wrap items-start justify-between gap-3"><div><div class="flex flex-wrap items-center gap-2"><h2 class="text-lg font-semibold">${esc(d.msg)}</h2>${depStatus(d.status)}</div>
        <p class="mt-1 text-[13px] ${K.muted}"><span class="font-mono">${d.id}</span>${d.commit ? `, commit <span class="font-mono">${d.commit}</span> on ${esc(d.branch)}` : ''}, ${esc(d.via)} by ${esc(d.by)}, ${esc(d.started)}${d.duration ? `, took ${d.duration}` : ''}</p></div>
        <div class="flex gap-1.5">${d.status === 'failed' ? `<button data-action="ask" data-q="Debug the failed deployment ${d.id} of ${s.name}" class="${K.btn}">${icon('ph-sparkle')}Debug with AI</button><button data-action="retry-deploy" class="${K.btnPrimary}">Retry</button>` : d.status === 'building' ? `<button data-action="toast" data-msg="Cancelled (demo)." class="${K.btn}">Cancel</button>` : d.status === 'superseded' ? `<button data-action="rollback" data-id="${d.id}" class="${K.btnPrimary}">${icon('ph-arrow-counter-clockwise')}Roll back to this</button>` : `<button data-action="deploy-svc" data-id="${s.id}" class="${K.btn}">Redeploy</button>`}</div></div>
      ${d.status === 'failed' ? verdict('err', `<b>What happened:</b> ${esc(d.failReason)}`) : ''}
      ${card('Pipeline', `<ol class="grid gap-2 md:grid-cols-6">${STAGES.map(([n, desc], i) => { const st = stageState(i); return `<li class="rounded-md border p-2.5 ${st === 'err' ? 'border-rose-300 bg-rose-50 dark:border-rose-900 dark:bg-rose-950/30' : st === 'run' ? 'border-accent-300 bg-accent-50 dark:border-accent-800 dark:bg-accent-950/30' : 'border-zinc-200 dark:border-zinc-800'}"><div class="flex items-center justify-between">${UI.dot(st)}<span class="text-[11px] ${K.muted}">${st === 'ok' ? dur[i] : st === 'run' ? 'running' : st === 'err' ? '60 s' : ''}</span></div><p class="mt-1.5 text-[13px] font-medium">${n}</p><p class="hint text-[11px] ${K.muted}">${desc}</p></li>`; }).join('')}</ol>`)}
      <div class="mt-5 grid gap-5 xl:grid-cols-3">
        <div class="xl:col-span-2">${card('Build and release log', `<div class="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950"><pre class="scroll-thin max-h-[380px] overflow-auto p-3 font-mono text-[12px] leading-5">${build.map(([c, l]) => `<span class="${c}">${esc(l)}</span>`).join('\n')}</pre></div>`, { actions: `<button data-action="toast" data-msg="Downloaded ${d.id}.log with secrets removed (demo)." class="${K.btnGhost}">${icon('ph-download-simple')}Download</button>` })}</div>
        ${card('Settings snapshot', `<p class="text-[13px] ${K.muted}">What this deployment ran with. Rolling back restores code <i>and</i> these settings.</p>
          <dl class="mt-3 space-y-1.5 text-[13px]">${[['Image', `${s.name}:${d.commit || 'image'}`], ['CPU limit', s.cpuLimit + ' core'], ['Memory limit', s.memLimitMb + ' MB'], ['Replicas', s.replicas], ['Health check', 'GET /api/health, 30 s'], ['Env vars', '14 (3 secret)']].map(([k, v]) => `<div class="flex justify-between gap-2"><dt class="${K.muted}">${k}</dt><dd class="font-mono text-[12px]">${esc(v)}</dd></div>`).join('')}</dl>
          <p class="mt-3 text-[12px] font-medium">Changed in this deployment</p><p class="font-mono text-[12px] text-emerald-700 dark:text-emerald-400">+ CACHE_DRIVER=redis</p><p class="font-mono text-[12px] text-rose-700 line-through dark:text-rose-400">- CACHE_DRIVER=file</p>`)}
      </div>`;
  }

  /* ---------- Logs ---------- */
  function logs(s, r) {
    const lv = r.q.lv || 'all', q = (r.q.q || '').toLowerCase();
    const lines = B.genLogs(s, 60).filter(l => (lv === 'all' || l.level === lv || (lv === 'warn+' && (l.level === 'warn' || l.level === 'error'))) && (!q || l.msg.toLowerCase().includes(q)));
    return `<div class="mb-3 flex flex-wrap items-center gap-2">
      <form data-form="svc-log-search" data-id="${s.id}" class="relative w-72">${icon('ph-magnifying-glass', 'absolute left-2.5 top-1/2 -translate-y-1/2 text-zinc-400')}<input name="q" value="${esc(r.q.q || '')}" class="${K.input} pl-8" placeholder="Search log lines"></form>
      ${UI.segmented([['all', 'All levels'], ['warn+', 'Warnings + errors'], ['error', 'Errors']], lv, 'svc-log-level')}
      <select class="${K.input} w-auto"><option>All replicas</option>${Array.from({ length: s.replicas }, (_, i) => `<option>${s.name}-${i + 1}</option>`).join('')}${(s.workers || []).map(w => `<option>worker: ${w.name}</option>`).join('')}</select>
      <select class="${K.input} w-auto"><option>Last 15 minutes</option><option>Last hour</option><option>Last 24 hours</option><option>Last 7 days</option></select>
      <span class="ml-auto inline-flex items-center gap-1.5 text-[12px] ${K.muted}">${UI.dot('run')}Live</span>
      ${explain(`Summarise the last hour of ${s.name} logs`, 'Explain these logs')}
      <button data-action="toast" data-msg="Downloaded ${esc(s.name)}-logs.txt (demo)." class="${K.btnGhost}">${icon('ph-download-simple')}</button>
    </div>
    ${B.logView(lines, 'h-[560px]')}
    <p class="hint mt-2 text-[12px] ${K.muted}">Logs are kept for 14 days on the server (Settings, Platform). For longer history, add a log drain.</p>`;
  }

  /* ---------- Metrics ---------- */
  function metrics(s) {
    const L = B.labels(R());
    const g = (k, b, a, n, o) => B.series(k + s.id, R(), b, a, n, o);
    return `<div class="mb-3 flex items-center justify-between"><p class="hint text-[13px] ${K.muted}">Collected every 15 seconds by the helper on ${esc(s.server)}. Kept for 30 days.</p>${UI.ranges(R())}</div>
    <div class="grid gap-4 lg:grid-cols-2">
      ${metricPanel({ title: 'CPU, % of limit', value: s.cpu + '%', series: [{ name: 'CPU', values: g('cpu', s.cpu, s.cpu * .3 + 2, 6, { max: 100 }) }], labels: L, unit: '%', max: 100, threshold: { value: 90, label: 'throttling' } })}
      ${metricPanel({ title: 'Memory', value: s.memMb + ' MB', series: [{ name: 'Memory', values: g('mem', s.memMb, s.memMb * .05, s.memMb * .04, { dp: 0 }) }], labels: L, unit: ' MB', max: s.memLimitMb, threshold: { value: s.memLimitMb * 0.9, label: '90% of limit' } })}
      ${metricPanel({ title: 'Response time', value: `p50 ${Math.round(s.p95 * .35)} / p95 ${s.p95} / p99 ${Math.round(s.p95 * 1.7)} ms`, series: [{ name: 'p50', values: g('p50', s.p95 * .35, 20, 30, { dp: 0 }) }, { name: 'p95', values: g('p95', s.p95, s.p95 * .1, s.p95 * .2, { dp: 0 }) }, { name: 'p99', values: g('p99', s.p95 * 1.7, s.p95 * .2, s.p95 * .3, { dp: 0 }) }], labels: L, unit: ' ms' })}
      ${metricPanel({ title: 'Requests by result', value: `${s.rps} req/s`, series: [{ name: '2xx', values: g('2xx', s.rps * .95, s.rps * .4, s.rps * .2) }, { name: '4xx', values: g('4xx', s.rps * .03, .05, .05), color: '#d97706' }, { name: '5xx', values: g('5xx', s.rps * s.errRate / 100, .05, .05), color: '#e11d48' }], labels: L, fmt: v => v.toFixed(2) })}
      ${metricPanel({ title: 'Network', value: 'in 1.2 / out 8.4 Mbit/s', series: [{ name: 'In', values: g('nin', 1.2, .6, .4) }, { name: 'Out', values: g('nout', 8.4, 4, 2) }], labels: L, unit: ' Mb/s' })}
      ${metricPanel({ title: 'Disk I/O', value: 'read 0.4 / write 1.1 MB/s', series: [{ name: 'Read', values: g('dr', .4, .2, .3) }, { name: 'Write', values: g('dw', 1.1, .5, .5) }], labels: L, unit: ' MB/s' })}
    </div>`;
  }

  /* ---------- Terminal ---------- */
  const TERM = {};
  function term(s) { return TERM[s.id] || (TERM[s.id] = [{ k: 'sys', t: `Connected to ${s.name}-1 (${s.server}) as www-data with /bin/sh. Commands run inside this container only.` }, { k: 'sys', t: 'Type a command, or ask in plain English, for example "which plugins are installed".' }]); }
  function terminal(s) {
    const lines = term(s);
    const kc = { in: 'text-zinc-100', out: 'text-zinc-300', sys: 'text-zinc-500', err: 'text-rose-300' };
    return `<div class="mb-3 flex flex-wrap items-center gap-2"><select class="${K.input} w-auto">${Array.from({ length: s.replicas }, (_, i) => `<option>${s.name}-${i + 1}</option>`).join('')}${(s.workers || []).map(w => `<option>worker: ${w.name}</option>`).join('')}</select><select class="${K.input} w-auto"><option>/bin/sh</option><option>/bin/bash</option></select><select class="${K.input} w-auto"><option>as www-data</option><option>as root (owners only)</option></select><span class="hint ml-auto text-[12px] ${K.muted}">Every command is saved to Activity. Dangerous commands are stopped before they run.</span></div>
    <div class="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950">
      <div id="term-out" class="scroll-thin h-[460px] overflow-y-auto p-3 font-mono text-[12.5px] leading-6">${lines.map(l => l.k === 'ai' ? `<div class="my-2 rounded-md border border-accent-500/30 bg-accent-500/10 p-2.5 font-sans text-[13px] text-zinc-200"><div class="mb-1 text-[11px] font-medium text-accent-200">${icon('ph-sparkle')} Assistant</div>${l.t}${l.cmd ? `<div class="mt-2 flex items-center gap-2"><code class="rounded bg-zinc-900 px-2 py-0.5 font-mono text-[12px]">${esc(l.cmd)}</code><button data-action="term-run" data-id="${s.id}" data-cmd="${esc(l.cmd)}" class="rounded bg-accent-600 px-2 py-0.5 text-[12px] font-medium text-white hover:bg-accent-500">Run it</button><span class="text-[11px] text-zinc-400">read-only, changes nothing</span></div>` : ''}</div>` : l.k === 'danger' ? `<div class="my-2 rounded-md border border-rose-500/40 bg-rose-500/10 p-2.5 font-sans text-[13px] text-zinc-200"><div class="mb-1 text-[11px] font-medium text-rose-300">${icon('ph-hand')} Stopped before running</div>${l.t}</div>` : `<div class="whitespace-pre-wrap ${kc[l.k]}">${l.k === 'in' ? '<span class="text-emerald-400">$</span> ' : ''}${esc(l.t)}</div>`).join('')}</div>
      <form data-form="term" data-id="${s.id}" class="flex items-center gap-2 border-t border-zinc-800 px-3 py-2"><span class="font-mono text-emerald-400">$</span><input id="term-in" name="cmd" autocomplete="off" spellcheck="false" placeholder="help, ls, df -h, php -v, or a question" class="h-7 flex-1 bg-transparent font-mono text-[12.5px] text-zinc-100 placeholder:text-zinc-600 focus:outline-none"></form>
    </div>`;
  }
  function termExec(s, c) {
    const L = term(s), out = t => L.push({ k: 'out', t }), wp = s.type === 'wordpress';
    c = c.trim(); if (!c) return; L.push({ k: 'in', t: c });
    if (/^(rm\s+-rf|drop\s+database|mkfs|dd\s+if=|shutdown|reboot|chmod\s+-R\s+777)/i.test(c)) L.push({ k: 'danger', t: 'This would <b>permanently delete or break things</b> and cannot be undone. If you are trying to free space or reset something, ask the assistant: it takes a snapshot first and shows you exactly what changes.' });
    else if (c === 'clear') L.length = 0;
    else if (c === 'help') out('ls  df -h  free -m  ps  php -v  env | grep APP' + (wp ? '  wp plugin list' : '  php artisan about') + '\nOr ask a question in plain English.');
    else if (c === 'ls') out(wp ? 'index.php  wp-admin  wp-config.php  wp-content  wp-includes' : 'app  artisan  bootstrap  config  database  public  routes  storage  vendor');
    else if (c === 'df -h') { out('Filesystem  Size  Used Avail Use% Mounted on\noverlay     160G  129G   31G  81% /\n/dev/vdb1    20G  1.2G   19G   6% /app/storage/app'); L.push({ k: 'ai', t: 'The container itself is fine (6% of its volume). The <b>server disk</b> is 81% full, which is the open alert on edge-01.' }); }
    else if (c === 'free -m') out('        total  used  free\nMem:     1024   930    94');
    else if (c === 'ps') out('PID USER     CMD\n  1 www-data php-fpm: master process\n 23 www-data php-fpm: pool www\n 24 www-data php-fpm: pool www');
    else if (c === 'php -v') out('PHP 8.4.14 (cli) (NTS)');
    else if (wp && c === 'wp plugin list') { out('name           status    update\nwoocommerce    active    none\nwoo-extra      active    available\nredis-cache    active    none\nwordfence      active    none'); L.push({ k: 'ai', t: '"woo-extra" has an update and is the source of the PHP warning in your logs.' }); }
    else if (/plugin/i.test(c) && wp) L.push({ k: 'ai', t: 'This lists installed WordPress plugins and pending updates.', cmd: 'wp plugin list' });
    else if (/\b(space|disk|full)\b/i.test(c)) L.push({ k: 'ai', t: 'This shows disk space for the container and its volumes.', cmd: 'df -h' });
    else if (/\b(memory|ram)\b/i.test(c)) L.push({ k: 'ai', t: 'This shows memory use inside the container.', cmd: 'free -m' });
    else if (/\b(process|running)\b/i.test(c)) L.push({ k: 'ai', t: 'This lists running processes.', cmd: 'ps' });
    else if (/\s/.test(c)) L.push({ k: 'ai', t: 'I am not sure which command fits. Try asking about disk, memory, processes or plugins, or type <b>help</b>.' });
    else L.push({ k: 'err', t: `sh: ${c}: not available in this demo` });
    B.ws().activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: `ran "${c}" in the terminal`, target: s.name });
  }
  B.after.push(r => { if (r.page === 'service' && r.parts[2] === 'terminal') { const o = UI.$('#term-out'); if (o) o.scrollTop = o.scrollHeight; const i = UI.$('#term-in'); if (i) i.focus(); } });

  /* ---------- Backups ---------- */
  B.coverageTiles = function (s) {
    const T = [['db', 'Database', 'ph-database', 'Data stored in the database.'], ['files', 'Volumes and files', 'ph-folder-simple', 'Uploads and anything written to disk.'], ['settings', 'Settings', 'ph-sliders', 'Addresses, environment variables, limits.']];
    const st = { ok: ['ok', 'Backed up'], fail: ['err', 'Failing for 9 days'], na: ['idle', 'Nothing to back up'] };
    return `<div class="grid gap-4 md:grid-cols-3">${T.map(([k, l, ic, d]) => `<div class="${K.card} p-4"><div class="flex items-center gap-2">${icon(ic, 'text-zinc-500')}<span class="font-medium">${l}</span></div><p class="hint mt-0.5 text-[12px] ${K.muted}">${d}</p><div class="mt-2">${status(...st[s.backup[k]])}</div></div>`).join('')}</div>`;
  };
  B.restorePoints = function (s) {
    return ['Today 02:04', 'Yesterday 02:03', 'Monday 02:05', 'Sunday 02:04', 'Saturday 02:02', '1 week ago', '2 weeks ago', '1 month ago'].map((w, i) => ({ when: w, id: ['51aa0e', '4c2a1f', '9b1e27', '0f3d88', 'c1e004', '7aa912', '33b1d0', 'e09a7c'][i], size: (2.1 + i * 0.07).toFixed(2) + ' GB', kind: i < 7 ? (i === 6 ? 'Weekly' : 'Daily') : 'Monthly' }));
  };
  function backups(s) {
    return `${B.coverageTiles(s)}
    <div class="mt-5 grid gap-5 xl:grid-cols-3">
      <div class="xl:col-span-2">${card('Restore points', table([{ h: 'Taken', v: p => esc(p.when) }, { h: 'Type', v: p => badge(p.kind) }, { h: 'Snapshot', v: p => `<span class="font-mono text-[12px]">${p.id}</span>` }, { h: 'Size', v: p => p.size }, { h: '', cls: 'text-right', v: p => `<button data-action="restore-open" data-svc="${s.id}" data-when="${esc(p.when)}" class="${K.btn}">Restore</button>` }], B.restorePoints(s)), { pad: false, actions: `<button data-action="backup-now" data-svc="${s.id}" class="${K.btn}">${icon('ph-cloud-arrow-up')}Back up now</button>` })}</div>
      ${card('Policy', `<dl class="space-y-2 text-[13px]">${[['Policy', 'Standard nightly'], ['Schedule', 'Every day at 02:00'], ['Keep', '7 daily, 4 weekly, 6 monthly'], ['Stored in', 'Backblaze B2 + R2 copy'], ['Encryption', 'restic, key held by you'], ['Before each deploy', 'Snapshot automatically'], ['Last drill', 'Passed, last Sunday']].map(([k, v]) => `<div class="flex justify-between gap-3"><dt class="${K.muted}">${k}</dt><dd class="text-right">${v}</dd></div>`).join('')}</dl>`, { actions: `<a href="#/backups/policies" class="${K.btnGhost}">Change</a>` })}
    </div>`;
  }

  /* ---------- Settings (one page, scroll-spy table of contents, staged changes) ---------- */
  function stageInput(s, label, value, extra = '') { return `<input data-change="stage" data-svc="${s.id}" data-field="${esc(label)}" data-from="${esc(value)}" value="${esc(value)}" class="${K.input} ${extra}">`; }
  function settings(s) {
    const sections = [['source', 'Source & build'], ['domains', 'Domains & routing'], ['env', 'Environment variables'], ['storage', 'Storage'], ['health', 'Health check'], ['resources', 'Resources & scaling'], ['jobs', 'Workers & scheduled jobs'], ['network', 'Networking'], ['deploy', 'Deploy behaviour'], ['notify', 'Notifications'], ['danger', 'Danger zone']];
    const sep = '<div class="border-t border-zinc-100 dark:border-zinc-800"></div>';
    const envs = [['APP_ENV', 'production', 'Environment', false, ''], ['APP_KEY', 'base64:Zk9…', 'Service', true, ''], ['DB_HOST', 'orders-db', 'Service', false, 'Linked to orders-db'], ['DB_PASSWORD', '••••••••', 'Service', true, 'Linked to orders-db'], ['CACHE_DRIVER', 'redis', 'Service', false, ''], ['STRIPE_SECRET_KEY', 'sk_••••', 'Service', true, 'check'], ['MAIL_FROM', 'hello@harbourpine.example', 'Project', false, ''], ['TZ', 'Africa/Lagos', 'Workspace', false, '']];
    const sec = (id, title, body, hintText = '') => card(title, body, { id: 'set-' + id, hint: hintText });
    return `<div class="grid gap-6 lg:grid-cols-[200px_1fr]">
      <nav id="toc" class="hidden lg:block"><div class="sticky top-28 space-y-0.5">${sections.map(([id, l]) => `<a href="#" data-action="toc" data-id="${id}" data-toc="${id}" class="block rounded px-2 py-1 text-[13px] text-zinc-500 hover:text-zinc-900 dark:hover:text-zinc-100">${l}</a>`).join('')}<p class="hint px-2 pt-3 text-[11px] ${K.muted}">Changes are staged. Nothing goes live until you deploy them from the yellow bar.</p></div></nav>
      <div class="min-w-0 space-y-5">
        ${sec('source', 'Source & build', [
          field('Source', s.source.type === 'git' ? `<div class="flex flex-wrap gap-2"><select class="${K.input} w-auto"><option>GitHub: ${esc(s.source.repo)}</option></select><select class="${K.input} w-32"><option>${esc(s.source.branch)}</option></select></div>` : stageInput(s, 'Image', s.source.image, 'font-mono'), 'Where the code or image comes from.'),
          field('Build method', `<select data-change="stage-select" data-svc="${s.id}" data-field="Build method" data-from="${esc(s.builder)}" class="${K.input} w-60"><option>${esc(s.builder)}</option><option>Railpack (auto-detect)</option><option>Dockerfile</option><option>Static files</option><option>Docker image</option></select>`, 'Railpack detects the language and builds without a Dockerfile.'),
          field('Build command', stageInput(s, 'Build command', s.type === 'laravel' ? 'composer install --no-dev && npm run build' : 'npm run build', 'font-mono'), 'Leave empty to use the detected default.'),
          field('Release command', stageInput(s, 'Release command', s.type === 'laravel' ? 'php artisan migrate --force' : '', 'font-mono'), 'Runs once per deploy, before traffic switches. If it fails, the old version keeps running.'),
          field('Watch paths', stageInput(s, 'Watch paths', s.type === 'laravel' ? 'app/**, routes/**, composer.lock' : '**', 'font-mono'), 'Only deploy when files matching these change.'),
          field('Build server', `<select class="${K.input} w-60"><option>build-01 (dedicated)</option><option>Same server as the app</option></select>`, 'Building elsewhere keeps the app server fast during deploys.'),
        ].join(sep), 'How the service is built.')}
        ${sec('domains', 'Domains & routing', `${table([{ h: 'Address', v: d => `<span class="font-mono text-[12px]">${esc(d.host)}</span>` }, { h: 'DNS', v: d => d.dns === 'ok' ? status('ok', 'Points here') : status('err', 'Wrong IP') }, { h: 'HTTPS', v: d => d.expires ? `${esc(d.cert)}, ${d.expires} days` : status('idle', 'Waiting for DNS') }, { h: 'Redirect', v: d => d.redirect ? `<span class="text-[12px]">${esc(d.redirect)}</span>` : '' }], B.ws().domains.filter(d => d.svc === s.id))}
          <div class="mt-3 flex flex-wrap gap-2"><input class="${K.input} w-72" placeholder="add.yourdomain.com"><button data-action="toast" data-msg="Added. Point its DNS to ${esc(B.server(s.server).ip)} and HTTPS is issued automatically." class="${K.btn}">Add domain</button></div>
          <div class="mt-3 grid gap-x-6 md:grid-cols-2">${field('Force HTTPS', toggle(true))}${field('Compress responses (gzip, zstd)', toggle(true))}${field('Password protect', toggle(false), 'Basic auth in front of the app.')}${field('Path prefix', stageInput(s, 'Path prefix', '/', 'font-mono w-40'))}</div>`, 'Addresses that reach this service. Certificates renew automatically.')}
        ${sec('env', 'Environment variables', `<div class="mb-3 flex flex-wrap gap-2"><button data-action="toast" data-msg="Add variable (demo)" class="${K.btn}">${icon('ph-plus')}Add</button><button data-action="toast" data-msg="Opens a raw .env editor with all values (demo)." class="${K.btn}">${icon('ph-file-text')}Edit as .env</button><button data-action="toast" data-msg="Compare production vs staging: 3 keys differ, 1 missing in staging (demo)." class="${K.btn}">${icon('ph-git-diff')}Compare environments</button></div>
          ${table([{ h: 'Key', v: e => `<span class="font-mono text-[12px]">${e[0]}</span>` }, { h: 'Value', v: e => `<span class="font-mono text-[12px] ${e[3] ? K.muted : ''}">${esc(e[1])}</span>${e[3] ? ` <button data-action="toast" data-msg="Revealing secrets is logged in Activity (demo)." class="text-[12px] ${K.muted} hover:underline">reveal</button>` : ''}` }, { h: 'From', v: e => badge(e[2]) }, { h: '', v: e => e[4] === 'check' ? status('ok', 'Key valid, checked 2 h ago') : e[4] ? `<span class="text-[12px] ${K.muted}">${esc(e[4])}</span>` : '' }], envs, { dense: true })}
          ${hint('A service value overrides environment, project and workspace values with the same key. Secrets are encrypted, never shown in logs, and hidden from the assistant and MCP clients.')}`)}
        ${sec('storage', 'Storage', s.volumes.length ? table([{ h: 'Volume', v: v => `<span class="font-mono text-[12px]">${esc(v.name)}</span>` }, { h: 'Mounted at', v: v => `<span class="font-mono text-[12px]">${esc(v.mount)}</span>` }, { h: 'Size', v: v => v.size }, { h: 'Backed up', v: () => s.backup.files === 'fail' ? status('err', 'Failing') : status('ok', 'Nightly') }], s.volumes) + `<button data-action="toast" data-msg="Add volume, bind mount or config file (demo)." class="${K.btn} mt-3">${icon('ph-plus')}Add storage</button>` : `<p class="text-[13px] ${K.muted}">No persistent storage. Files written inside the container are lost on redeploy, which is normal for stateless apps.</p><button data-action="toast" data-msg="Add volume (demo)." class="${K.btn} mt-3">${icon('ph-plus')}Add storage</button>`, 'Volumes keep files between deploys. Each is backed up with the service.')}
        ${sec('health', 'Health check', [field('Check', `<div class="flex gap-2"><select class="${K.input} w-28"><option>HTTP GET</option><option>Command</option><option>TCP port</option></select>${stageInput(s, 'Health check path', s.type === 'laravel' ? '/api/health' : '/', 'font-mono')}</div>`, 'Used to decide when a new version is ready, and to restart it if it stops answering.'), field('Every / timeout / retries', `<div class="flex gap-2">${stageInput(s, 'Health interval', '30s', 'w-20')}${stageInput(s, 'Health timeout', '5s', 'w-20')}${stageInput(s, 'Health retries', '3', 'w-16')}</div>`), field('Grace period on deploy', stageInput(s, 'Start grace period', '60s', 'w-24'), 'How long a new version may take to start. Raise it for slow migrations.'), field('Auto-heal', toggle(true), 'Restart automatically when the check fails 3 times. The assistant reports it in Activity.')].join(sep))}
        ${sec('resources', 'Resources & scaling', [field('CPU limit', `<div class="flex items-center gap-2">${stageInput(s, 'CPU limit', String(s.cpuLimit), 'w-20')}<span class="text-[13px] ${K.muted}">cores</span></div>`, `Currently using ${s.cpu}% of this.`), field('Memory limit', `<div class="flex items-center gap-2">${stageInput(s, 'Memory limit', String(s.memLimitMb), 'w-24')}<span class="text-[13px] ${K.muted}">MB</span></div>`, `Currently ${s.memMb} MB. If an app hits its memory limit it is restarted.`), field('Replicas', stageInput(s, 'Replicas', String(s.replicas), 'w-20'), 'More replicas share traffic and keep the app up during restarts.'), field('Autoscale', `<div class="flex flex-wrap items-center gap-2">${toggle(false)}<span class="text-[13px] ${K.muted}">between</span><input class="${K.input} w-14" value="1"><span class="text-[13px] ${K.muted}">and</span><input class="${K.input} w-14" value="3"><span class="text-[13px] ${K.muted}">replicas at 70% CPU</span></div>`), field('Sleep when idle', toggle(s.status === 'sleeping'), 'Good for staging and rarely used tools.')].join(sep), 'Limits stop one service from slowing down everything else on the server.')}
        ${sec('jobs', 'Workers & scheduled jobs', `${s.workers ? table([{ h: 'Worker', v: w => `<b>${w.name}</b>` }, { h: 'Command', v: w => `<span class="font-mono text-[12px]">${esc(w.cmd)}</span>` }, { h: 'Replicas', v: w => w.replicas }, { h: 'Status', v: () => status('ok', 'Running') }], s.workers) : `<p class="text-[13px] ${K.muted}">No workers.</p>`}
          <p class="mt-4 text-[13px] font-medium">Scheduled jobs</p>${table([{ h: 'Name', v: j => j[0] }, { h: 'Schedule', v: j => `<span class="font-mono text-[12px]">${j[1]}</span> <span class="text-[12px] ${K.muted}">${j[2]}</span>` }, { h: 'Command', v: j => `<span class="font-mono text-[12px]">${j[3]}</span>` }, { h: 'Last run', v: j => status(j[4], j[5]) }], s.type === 'laravel' ? [['Prune old tokens', '0 3 * * *', 'daily 03:00', 'php artisan sanctum:prune-expired', 'ok', 'OK, 7 h ago'], ['Send reminders', '*/5 * * * *', 'every 5 min', 'php artisan reminders:send', 'ok', 'OK, 2 min ago']] : s.type === 'wordpress' ? [['WP-Cron', '*/5 * * * *', 'every 5 min', 'wp cron event run --due-now', 'ok', 'OK, 1 min ago']] : [], { empty: 'No scheduled jobs.' })}
          <button data-action="toast" data-msg="New job: name, schedule (or plain words like 'every Monday at 9'), command, timeout (demo)." class="${K.btn} mt-3">${icon('ph-plus')}Add job</button>`)}
        ${sec('network', 'Networking', [field('Internal address', `<span class="font-mono text-[13px]">${esc(s.name)}:${s.port}</span> <button data-action="copy" data-text="${esc(s.name)}:${s.port}" class="${K.btnGhost} h-6">${icon('ph-copy')}</button>`, 'Other services in this environment reach it here.'), field('Port the app listens on', stageInput(s, 'Port', String(s.port), 'w-24')), field('Expose a TCP port publicly', toggle(false), 'Off by default. Only for non-HTTP traffic.')].join(sep))}
        ${sec('deploy', 'Deploy behaviour', [field('Deploy on push', toggle(s.source.type === 'git'), 'Every push to the branch deploys after checks pass.'), field('Wait for GitHub checks', toggle(true)), field('Zero-downtime', toggle(true), 'Start the new version next to the old one and switch only when healthy.'), field('Snapshot data before each deploy', toggle(true), 'A database snapshot is taken so a bad migration can be undone.'), field('Keep previous versions', `<input class="${K.input} w-20" value="5">`, 'How many old images to keep for instant rollback.'), field('Deploy webhook', `<div class="flex gap-2"><input readonly class="${K.input} font-mono text-[12px]" value="https://control.harbourpine.example/hooks/deploy/${s.id}?t=••••"><button data-action="toast" data-msg="Webhook token rotated (demo)." class="${K.btn}">Rotate</button></div>`)].join(sep))}
        ${sec('notify', 'Notifications', [field('Use workspace rules', toggle(true), 'Alerts for this service follow Settings, Alerts. Add overrides below.'), field('Also notify', `<select class="${K.input} w-60"><option>Nobody extra</option><option>Adaeze (Telegram)</option></select>`)].join(sep))}
        <section id="set-danger" class="scroll-mt-28 rounded-lg border border-rose-200 dark:border-rose-900/60"><div class="border-b border-rose-200 px-4 py-2.5 dark:border-rose-900/60"><h2 class="text-sm font-semibold text-rose-700 dark:text-rose-400">Danger zone</h2></div>
          <div class="divide-y divide-rose-100 dark:divide-rose-900/40">${[['Transfer to another server', 'Copies volumes, then switches. Downtime under a minute.', 'Transfer'], ['Rename service', 'Changes its internal address. Linked services are updated.', 'Rename'], ['Delete service', 'Stops it and removes containers. A final backup is kept for 30 days. Volumes are kept unless you choose otherwise.', 'Delete']].map(([t, d, b]) => `<div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3"><div><p class="text-[13px] font-medium">${t}</p><p class="text-[12px] ${K.muted}">${d}</p></div><button data-action="${b === 'Delete' ? 'svc-delete' : 'toast'}" data-msg="${t} (demo)" data-name="${esc(s.name)}" class="${b === 'Delete' ? K.btnDanger : K.btn}">${b}</button></div>`).join('')}</div></section>
      </div></div>`;
  }
  B.after.push(r => {
    if (!(r.page === 'service' && r.parts[2] === 'settings')) return;
    const links = UI.$$('[data-toc]');
    const obs = new IntersectionObserver(es => es.forEach(e => { if (e.isIntersecting) { links.forEach(l => l.classList.remove('font-medium', 'text-zinc-900', 'dark:text-zinc-100', 'bg-zinc-100', 'dark:bg-zinc-800')); const a = UI.$(`[data-toc="${e.target.id.slice(4)}"]`); if (a) a.classList.add('font-medium', 'text-zinc-900', 'dark:text-zinc-100', 'bg-zinc-100', 'dark:bg-zinc-800'); } }), { rootMargin: '-30% 0px -60% 0px' });
    UI.$$('[id^="set-"]').forEach(s => obs.observe(s));
  });

  /* ---------- Actions ---------- */
  Object.assign(B.actions, {
    'svc-menu'() { UI.$('#svc-menu').classList.toggle('hidden'); },
    toc(el) { const t = UI.$('#set-' + el.dataset.id); if (t) t.scrollIntoView({ behavior: 'smooth', block: 'start' }); },
    stage(el) { B.stage(el.dataset.svc, el.dataset.field, el.dataset.from, el.value.trim()); },
    'stage-select'(el) { B.stage(el.dataset.svc, el.dataset.field, el.dataset.from, el.value); },
    async 'deploy-svc'(el) {
      const s = B.svc(el.dataset.id);
      UI.modal(`${UI.overlayHead('Deploy ' + esc(s.name), s.source.type === 'git' ? `Latest commit on ${esc(s.source.branch)}: <span class="font-mono">8c41f0e</span> "Add SMS booking reminders"` : `Pull the latest <span class="font-mono">${esc(s.source.image)}</span>`)}
        <div class="p-5"><ul class="space-y-1.5 text-[13px]">${['A database snapshot is taken first', 'The new version starts next to the current one', 'Visitors switch only after the health check passes', 'If anything fails, the current version keeps running'].map(t => `<li class="flex gap-2">${icon('ph-check', 'mt-0.5 text-emerald-600')}${t}</li>`).join('')}</ul><div id="dep-run" class="mt-4"></div></div>
        <div class="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"><button data-action="overlay-close" class="${K.btnGhost}">Cancel</button><button id="dep-go" data-action="deploy-go" class="${K.btnPrimary}">${icon('ph-rocket-launch')}Deploy now</button></div>`);
    },
    async 'deploy-go'() { UI.$('#dep-go').disabled = true; await UI.runSteps(UI.$('#dep-run'), ['Snapshot taken (orders-db, 212 MB)', 'Built on build-01 (cache hit 91%)', 'Started next to the current version', 'Health check passed 3 of 3', 'Traffic switched, old version kept for rollback']); UI.$('#dep-go').outerHTML = `<button data-action="overlay-close" class="${K.btnPrimary}">Done</button>`; UI.toast('Deployed with zero downtime (demo).'); },
    rollback(el) { UI.modal(`${UI.overlayHead('Roll back to ' + esc(el.dataset.id) + '?', 'Restores that deployment\'s image and settings. Your data is not changed.')}<div class="p-5"><div id="rb-run"></div></div><div class="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"><button data-action="overlay-close" class="${K.btnGhost}">Cancel</button><button id="rb-go" data-action="rollback-go" class="${K.btnPrimary}">Roll back</button></div>`); },
    async 'rollback-go'() { UI.$('#rb-go').disabled = true; await UI.runSteps(UI.$('#rb-run'), ['Using the kept image (no rebuild needed)', 'Restoring settings snapshot', 'Health check passed', 'Traffic switched']); UI.$('#rb-go').outerHTML = `<button data-action="overlay-close" class="${K.btnPrimary}">Done</button>`; UI.toast('Rolled back in 9 seconds (demo).'); },
    'svc-log-level'(el) { const r = B.route(); B.go(`#/service/${r.parts[1]}/logs?lv=${el.dataset.v}`); },
    'form:svc-log-search'(f) { B.go(`#/service/${f.dataset.id}/logs?q=${encodeURIComponent(f.q.value)}`); },
    'form:term'(f) { termExec(B.svc(f.dataset.id), f.cmd.value); B.render(); },
    'term-run'(el) { termExec(B.svc(el.dataset.id), el.dataset.cmd); B.render(); },
    'backup-now'(el) { el.disabled = true; el.innerHTML = `${icon('ph-circle-notch', 'animate-spin')}Backing up`; setTimeout(() => { UI.toast('Backup finished and verified (demo).'); el.disabled = false; el.innerHTML = `${icon('ph-cloud-arrow-up')}Back up now`; }, 1800); },
    'svc-delete'(el) { const n = el.dataset.name; UI.modal(`${UI.overlayHead('Delete ' + esc(n) + '?', 'It stops and its containers are removed. A final backup is kept for 30 days.')}<div class="p-5"><label class="${K.label}">Type <b>${esc(n)}</b> to confirm</label><input data-input="del-check" data-name="${esc(n)}" class="${K.input}"><label class="mt-3 flex items-center gap-2 text-[13px]"><input type="checkbox"> Also delete its volumes (cannot be undone)</label></div><div class="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"><button data-action="overlay-close" class="${K.btnGhost}">Keep it</button><button id="del-go" disabled data-action="toast" data-msg="Nothing is deleted in the demo." class="${K.btnDanger}">Delete</button></div>`); },
    'del-check'(el) { UI.$('#del-go').disabled = el.value.trim() !== el.dataset.name; },
  });
})();
