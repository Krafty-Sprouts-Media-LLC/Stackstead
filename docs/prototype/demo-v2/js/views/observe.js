/* Stackstead demo v2: Metrics explorer, Logs explorer, Uptime, Alerts. */
(function () {
  const { esc, K, icon, dot, status, sevStatus, badge, card, table, facts, verdict, pageHeader, tabs, chart, field, toggle, hint, explain, meter } = UI;
  const R = () => B.state.range;

  /* ---------- Metrics explorer ---------- */
  B.views.metrics = function (r) {
    const w = B.ws(), metric = r.q.m || 'cpu', apps = w.services.filter(s => s.kind === 'app' && s.status !== 'sleeping');
    const picked = (r.q.s ? r.q.s.split(',') : apps.slice(0, 4).map(s => s.id)).map(B.svc).filter(Boolean);
    const M = { cpu: ['CPU % of limit', '%', s => [s.cpu, s.cpu * .3 + 2, 6]], mem: ['Memory MB', ' MB', s => [s.memMb, s.memMb * .05, s.memMb * .05]], p95: ['Response time p95', ' ms', s => [s.p95, s.p95 * .15, s.p95 * .2]], rps: ['Requests / s', '', s => [s.rps, s.rps * .5, s.rps * .3]], err: ['Error rate %', '%', s => [s.errRate, s.errRate * .5 + .05, .2]] };
    const [title, unit, base] = M[metric];
    const L = B.labels(R());
    const series = picked.map(s => { const [b, a, n] = base(s); return { name: s.name, values: B.series(metric + 'x' + s.id, R(), b, a, n, { min: 0, spike: s.status === 'degraded' && metric !== 'mem' ? { withinMin: 85, add: b * .8 } : null }) }; });
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Metrics', desc: 'Compare any metric across services and servers. Hover the chart for exact values. Collected every 15 seconds, kept for 30 days.', actions: `<button data-action="toast" data-msg="Saved as dashboard 'Portal performance' (demo)." class="${K.btn}">${icon('ph-floppy-disk')}Save as dashboard</button>` })}
      <div class="mb-4 flex flex-wrap items-center gap-2">
        ${UI.segmented(Object.entries(M).map(([k, v]) => [k, v[0]]), metric, 'metric-pick')}
        <div class="ml-auto">${UI.ranges(R())}</div>
      </div>
      <div class="mb-4 flex flex-wrap gap-1.5">${apps.map(s => { const on = picked.some(p => p.id === s.id); return `<button data-action="metric-svc" data-id="${s.id}" class="inline-flex items-center gap-1.5 rounded-md border px-2 py-1 text-[12px] font-medium ${on ? 'border-zinc-900 bg-zinc-900 text-white dark:border-zinc-100 dark:bg-zinc-100 dark:text-zinc-900' : 'border-zinc-200 text-zinc-600 hover:bg-zinc-50 dark:border-zinc-800 dark:text-zinc-300'}">${on ? icon('ph-check') : icon('ph-plus')}${esc(s.name)}</button>`; }).join('')}</div>
      ${card(esc(title) + ` <span class="font-normal ${K.muted}">${esc(B.RANGES[R()].label.toLowerCase())}</span>`, picked.length ? chart({ series, labels: L, unit, height: 300, fmt: v => `${v}${unit}` }) : UI.empty('ph-chart-line', 'Pick at least one service', 'Click the services above to compare them.'), { actions: `${explain(`What stands out in ${title} for ${picked.map(p => p.name).join(', ')}?`, 'What stands out?')}<button data-action="toast" data-msg="Suggested alert: booking-api p95 above 1 s for 10 min. Added to Alerts as a draft (demo)." class="${K.btnGhost}">${icon('ph-bell-simple-ringing')}Suggest alerts</button>` })}
      <div class="mt-5">${card('Summary', table([{ h: 'Service', v: x => `<a class="${K.link}" href="#/service/${x.s.id}/metrics">${esc(x.s.name)}</a>` }, { h: 'Now', v: x => `${x.v[x.v.length - 1]}${unit}` }, { h: 'Average', v: x => `${(x.v.reduce((a, b) => a + b, 0) / x.v.length).toFixed(1)}${unit}` }, { h: 'Peak', v: x => `${Math.max(...x.v)}${unit}` }, { h: 'Trend', cls: 'w-40', v: x => UI.spark(x.v, x.s.status === 'degraded' ? 'warn' : 'zinc') }], series.map((s, i) => ({ s: picked[i], v: s.values }))), { pad: false })}</div>
    </div>`;
  };

  /* ---------- Logs explorer ---------- */
  B.views.logs = function (r) {
    const w = B.ws(), q = (r.q.q || '').trim(), lvF = r.q.lv || '', svcF = r.q.svc || '';
    let all = w.services.filter(s => s.kind === 'app' && s.status !== 'sleeping').flatMap(s => B.genLogs(s, 30)).sort((a, b) => a.ts < b.ts ? 1 : -1);
    const tokens = q.split(/\s+/).filter(Boolean);
    const kv = Object.fromEntries(tokens.filter(t => t.includes(':')).map(t => t.split(':')));
    const free = tokens.filter(t => !t.includes(':')).join(' ').toLowerCase();
    const lines = all.filter(l => (!lvF || l.level === lvF) && (!svcF || l.svc === svcF) && (!kv.level || l.level === kv.level) && (!kv.service || l.svc === kv.service) && (!free || l.msg.toLowerCase().includes(free)));
    const count = (k, v) => all.filter(l => l[k] === v).length;
    const levels = ['error', 'warn', 'info', 'debug'], svcs = [...new Set(all.map(l => l.svc))];
    const bins = 40, hist = Array.from({ length: bins }, (_, i) => lines.filter((_, j) => Math.floor(j / Math.max(1, lines.length) * bins) === i).length + Math.round(B.rng('h' + i + q)() * 3));
    const errBins = hist.map((h, i) => i > 30 ? Math.round(h * .3) : 0);
    const maxH = Math.max(...hist, 1);
    const facet = (key, v, label, n, active) => `<a href="#/logs?${new URLSearchParams({ ...r.q, [key]: active ? '' : v })}" class="flex items-center justify-between rounded px-2 py-1 text-[13px] ${active ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900' : 'hover:bg-zinc-100 dark:hover:bg-zinc-800'}"><span class="truncate">${label}</span><span class="tabular-nums ${active ? '' : K.muted}">${n}</span></a>`;
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Logs', desc: 'Search every service\'s logs in one place. Type words to search, or filters like level:error service:booking-api. Click a line to see the lines around it.', actions: `${explain('Summarise errors across all services in the last hour', 'Summarise errors')}` })}
      <form data-form="log-q" class="mb-3 flex flex-wrap gap-2"><div class="relative min-w-[280px] flex-1">${icon('ph-magnifying-glass', 'absolute left-2.5 top-1/2 -translate-y-1/2 text-zinc-400')}<input name="q" value="${esc(q)}" class="${K.input} pl-8 font-mono" placeholder="timeout level:error service:booking-api"></div><select class="${K.input} w-auto"><option>Last 15 minutes</option><option>Last hour</option><option>Last 24 hours</option><option>Last 7 days</option></select><button class="${K.btnPrimary}">Search</button><span class="inline-flex items-center gap-1.5 text-[12px] ${K.muted}">${dot('run')}Live</span></form>
      <div class="grid gap-5 lg:grid-cols-[220px_1fr]">
        <aside class="space-y-4">
          <div><p class="mb-1 px-2 text-[11px] font-medium uppercase tracking-wide text-zinc-400">Level</p>${levels.map(l => facet('lv', l, l, count('level', l), lvF === l)).join('')}</div>
          <div><p class="mb-1 px-2 text-[11px] font-medium uppercase tracking-wide text-zinc-400">Service</p>${svcs.map(s => facet('svc', s, s, count('svc', s), svcF === s)).join('')}</div>
          <div><p class="mb-1 px-2 text-[11px] font-medium uppercase tracking-wide text-zinc-400">Saved searches</p>${[['Errors everywhere', 'level:error'], ['Booking timeouts', 'timed out service:booking-api'], ['Login attacks', 'blocked']].map(([l, v]) => `<a href="#/logs?q=${encodeURIComponent(v)}" class="block rounded px-2 py-1 text-[13px] hover:bg-zinc-100 dark:hover:bg-zinc-800">${l}</a>`).join('')}</div>
        </aside>
        <div class="min-w-0">
          <div class="${K.card} mb-3 p-3"><div class="mb-1 flex justify-between text-[12px] ${K.muted}"><span>${lines.length} matching lines</span><span>errors in red</span></div><div class="flex h-14 items-end gap-px">${hist.map((h, i) => `<div class="relative flex-1 rounded-t-sm bg-zinc-300 dark:bg-zinc-700" style="height:${h / maxH * 100}%">${errBins[i] ? `<div class="absolute inset-x-0 bottom-0 rounded-t-sm bg-rose-500" style="height:${errBins[i] / h * 100}%"></div>` : ''}</div>`).join('')}</div></div>
          <div class="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950"><div class="scroll-thin h-[560px] overflow-y-auto py-1 font-mono text-[12px] leading-5">${lines.length ? lines.map((l, i) => `<button data-action="log-line" data-i="${i}" class="flex w-full gap-3 px-3 text-left hover:bg-zinc-900"><span class="log-dim shrink-0">${l.ts}</span><span class="w-12 shrink-0 uppercase ${{ error: 'log-err', warn: 'log-warn', info: 'log-info', debug: 'log-debug' }[l.level]}">${l.level}</span><span class="w-28 shrink-0 truncate text-accent-300">${esc(l.svc)}</span><span class="truncate ${{ error: 'log-err', warn: 'log-warn', info: 'log-info', debug: 'log-debug' }[l.level]}">${esc(l.msg)}</span></button>`).join('') : `<p class="p-6 text-center text-zinc-500">No lines match. Clear a filter or widen the time range.</p>`}</div></div>
        </div>
      </div>
    </div>`;
  };
  B.after.push(r => { if (r.page === 'logs') B._logLines = (function () { const w = B.ws(); return w.services.filter(s => s.kind === 'app' && s.status !== 'sleeping').flatMap(s => B.genLogs(s, 30)).sort((a, b) => a.ts < b.ts ? 1 : -1); })(); });

  /* ---------- Uptime ---------- */
  B.views.uptime = function () {
    const m = B.ws().monitors;
    const bars = mon => Array.from({ length: 90 }, (_, i) => mon.incidents.includes(i) ? (mon.status === 'warn' && i === 89 ? 'bg-amber-400' : 'bg-rose-400') : 'bg-emerald-400');
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Uptime', desc: 'Checks your public addresses from several places in the world, like a visitor would. Separate from the server helper, so it still works if a whole server is down.', actions: `<button data-action="toast" data-msg="Status page: status.harbourpine.example shows these monitors to your customers (demo)." class="${K.btn}">${icon('ph-broadcast')}Status page</button><button data-action="toast" data-msg="New monitor: URL, keyword, TCP port, or a cron check-in (demo)." class="${K.btnPrimary}">${icon('ph-plus')}New monitor</button>` })}
      <div class="space-y-3">${m.map(x => `<div class="${K.card} p-4"><div class="flex flex-wrap items-center gap-x-4 gap-y-1">${status(x.status, x.status === 'ok' ? 'Up' : 'Slow')}<span class="font-semibold">${esc(x.name)}</span><span class="font-mono text-[12px] ${K.muted}">${esc(x.url)}</span><span class="ml-auto text-[12px] ${K.muted}">every ${esc(x.every)}, from ${esc(x.regions)}</span></div>
        <div class="mt-3 flex gap-px">${bars(x).map((c, i) => `<div class="uptime-bar ${c}" title="${90 - i} days ago"></div>`).join('')}</div>
        <div class="mt-2 flex flex-wrap justify-between gap-2 text-[12px] ${K.muted}"><span>90 days ago</span><span><b class="text-zinc-800 dark:text-zinc-200">${x.up}%</b> up${x.avg ? `, average response <b class="text-zinc-800 dark:text-zinc-200">${x.avg} ms</b>` : ''}</span><span>Today</span></div></div>`).join('')}</div>
    </div>`;
  };

  /* ---------- Alerts ---------- */
  B.views.alerts = function (r) {
    const w = B.ws(), tab = r.parts[1] || 'open';
    const items = [['open', 'Open', 'ph-warning-circle', w.issues.length], ['rules', 'Rules', 'ph-sliders-horizontal', w.alertRules.length], ['channels', 'Where alerts go', 'ph-paper-plane-tilt'], ['history', 'History', 'ph-clock-counter-clockwise']];
    let body = '';
    if (tab === 'open') body = w.issues.length ? `<div class="mb-3 flex flex-wrap gap-2 text-[13px]">${['outage', 'action', 'advisory'].map(s => `<span class="inline-flex items-center gap-2 rounded-md border border-zinc-200 px-2.5 py-1 dark:border-zinc-800">${sevStatus(s)}<b>${w.issues.filter(i => i.sev === s).length}</b></span>`).join('')}</div>${card('', `<ul class="divide-y divide-zinc-100 dark:divide-zinc-800">${w.issues.map(x => B.issueItem(x)).join('')}</ul>`, { pad: false })}` : card('', UI.empty('ph-check-circle', 'No open alerts', 'Everything is within its rules. New problems appear here and in your notification channels.'));
    if (tab === 'rules') body = card('', table([{ h: 'On', v: x => toggle(x.on) }, { h: 'Rule', v: x => `<b>${esc(x.name)}</b>` }, { h: 'Fires when', v: x => esc(x.when) }, { h: 'Applies to', v: x => esc(x.scope) }, { h: 'Severity', v: x => sevStatus(x.sev) }, { h: 'Notify', v: x => esc(x.notify) }], w.alertRules), { pad: false, actions: `<button data-action="toast" data-msg="New rule: pick a metric, condition and duration, or describe it in words and the assistant drafts it (demo)." class="${K.btn}">${icon('ph-plus')}New rule</button>` }) + hint('Rules use baselines where possible ("3× slower than its usual"), so they adapt to each service instead of needing fixed numbers.');
    if (tab === 'channels') body = card('', table([{ h: 'Channel', v: x => `<b>${esc(x.name)}</b>` }, { h: 'Sends to', v: x => `<span class="text-[13px]">${esc(x.target)}</span>` }, { h: 'Which alerts', v: x => esc(x.events) }, { h: 'Status', v: x => x.on ? status('ok', 'Active') : status('idle', 'Not connected') }, { h: '', cls: 'text-right', v: x => `<button data-action="toast" data-msg="Test message sent to ${esc(x.name)} (demo)." class="${K.btn}">${x.on ? 'Send test' : 'Connect'}</button>` }], w.channels), { pad: false });
    if (tab === 'history') body = card('', table([{ h: 'When', v: x => x[0] }, { h: 'Alert', v: x => x[1] }, { h: 'Severity', v: x => sevStatus(x[2]) }, { h: 'Resolved by', v: x => x[3] }, { h: 'Lasted', v: x => x[4] }], [['Today 09:39', 'automations health check failing', 'outage', 'Assistant (auto-restart)', '3 min'], ['Yesterday 11:05', '3 certificates expiring in 14 days', 'action', 'Assistant (renewed)', '2 min'], ['Mon 22:14', 'main-01 CPU above 90% for 10 min', 'advisory', 'Ended by itself', '14 min'], ['Last Thu 10:51', 'booking-api deployment failed', 'action', 'Adaeze (cancelled)', '6 min']]), { pad: false });
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Alerts', desc: 'Problems, grouped by how urgent they are. Outage means visitors are affected now. Action needed means it will become a problem. Advisory is worth knowing.' })}
      <div class="mb-5 border-b border-zinc-200 dark:border-zinc-800">${tabs(items, tab, k => `#/alerts/${k}`)}</div>
      ${body}
    </div>`;
  };

  Object.assign(B.actions, {
    'metric-pick'(el) { const r = B.route(); B.go('#/metrics?' + new URLSearchParams({ ...r.q, m: el.dataset.v })); },
    'metric-svc'(el) { const r = B.route(); const w = B.ws(); const cur = r.q.s ? r.q.s.split(',') : w.services.filter(s => s.kind === 'app' && s.status !== 'sleeping').slice(0, 4).map(s => s.id); const id = el.dataset.id; const next = cur.includes(id) ? cur.filter(x => x !== id) : [...cur, id]; B.go('#/metrics?' + new URLSearchParams({ ...r.q, s: next.join(',') })); },
    'form:log-q'(f) { const r = B.route(); B.go('#/logs?' + new URLSearchParams({ ...r.q, q: f.q.value })); },
    'log-line'(el) {
      const r = B.route(), q = (r.q.q || '').trim();
      const all = B._logLines || [];
      const tokens = q.split(/\s+/).filter(Boolean), kv = Object.fromEntries(tokens.filter(t => t.includes(':')).map(t => t.split(':'))), free = tokens.filter(t => !t.includes(':')).join(' ').toLowerCase();
      const lines = all.filter(l => (!r.q.lv || l.level === r.q.lv) && (!r.q.svc || l.svc === r.q.svc) && (!kv.level || l.level === kv.level) && (!kv.service || l.svc === kv.service) && (!free || l.msg.toLowerCase().includes(free)));
      const l = lines[+el.dataset.i]; if (!l) return;
      const around = all.filter(x => x.svc === l.svc).slice(0, 9);
      UI.sheet(`${UI.overlayHead('Log line', `${esc(l.svc)}, ${l.ts}`)}
        <div class="flex-1 space-y-4 overflow-y-auto p-5">
          <div class="rounded-md bg-zinc-950 p-3 font-mono text-[12px] text-zinc-200">${esc(l.msg)}</div>
          <dl class="grid grid-cols-2 gap-2 text-[13px]">${[['Level', l.level], ['Service', l.svc], ['Replica', l.replica], ['Time', l.ts]].map(([k, v]) => `<div><dt class="${K.muted}">${k}</dt><dd class="font-mono">${esc(v)}</dd></div>`).join('')}</dl>
          <div class="flex flex-wrap gap-2"><button data-action="ask" data-q="${esc('Explain this log line from ' + l.svc + ': ' + l.msg)}" class="${K.btnPrimary}">${icon('ph-sparkle')}Explain this</button><a href="#/logs?q=${encodeURIComponent('service:' + l.svc)}" data-action="overlay-close-nav" class="${K.btn}">Only ${esc(l.svc)}</a></div>
          <div><p class="mb-1 text-[13px] font-medium">Lines around it</p>${B.logView(around, 'h-[260px]')}</div>
        </div>`);
    },
    'overlay-close-nav'(el) { UI.closeOverlay(); B.go(el.getAttribute('href')); },
  });
})();
