/* Stackstead demo v2: Home and Activity. */
(function () {
  const { esc, K, icon, dot, status, svcStatus, depStatus, sevStatus, badge, card, table, facts, verdict, pageHeader, meter, spark, chart } = UI;

  /** One attention item: what happened / does it matter / what to do (the message style guide). */
  B.issueItem = function (x, compact = false) {
    const target = B.svc(x.target) ? `<a class="${K.link}" href="#/${B.svc(x.target).kind === 'database' ? 'database' : 'service'}/${x.target}">${esc(x.target)}</a>` : B.server(x.target) ? `<a class="${K.link}" href="#/server/${x.target}">${esc(x.target)}</a>` : `<span class="font-medium">${esc(x.target)}</span>`;
    const primary = x.autoFixable ? `<button data-action="issue-fix" data-id="${x.id}" class="${K.btnPrimary}">Fix it</button>`
      : x.approval ? `<button data-action="approval-open" data-id="${x.approval}" class="${K.btnPrimary}">Review proposed fix</button>`
      : x.kind === 'Deploy failed' ? `<button data-action="retry-deploy" class="${K.btnPrimary}">Retry with 5 min window</button>`
      : `<button data-action="dns-help" data-host="${esc(x.target)}" class="${K.btnPrimary}">Show DNS record</button>`;
    return `<li class="px-4 py-3.5">
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">${sevStatus(x.sev)}${badge(esc(x.kind))}<span class="text-[12px] ${K.muted}">${target}, for ${esc(x.since)}</span></div>
      <p class="mt-1.5 font-medium">${esc(x.title)}</p>
      ${compact ? '' : `<div class="mt-1.5 grid gap-1 text-[13px] text-zinc-600 dark:text-zinc-400">
        <p><span class="font-medium text-zinc-800 dark:text-zinc-200">What happened:</span> ${esc(x.what)}</p>
        <p><span class="font-medium text-zinc-800 dark:text-zinc-200">Does it matter:</span> ${esc(x.matters)}</p>
        <p><span class="font-medium text-zinc-800 dark:text-zinc-200">What to do:</span> ${esc(x.todo)}</p>
        <p class="font-mono text-[11px] text-zinc-500">${esc(x.tech)}</p></div>`}
      <div class="mt-2.5 flex flex-wrap gap-1.5">${primary}<button data-action="ask" data-q="${esc('Investigate: ' + x.title)}" class="${K.btn}">${icon('ph-sparkle')}Investigate with AI</button><button data-action="issue-snooze" data-id="${x.id}" class="${K.btnGhost}">Snooze 24 h</button></div>
    </li>`;
  };

  B.views.home = function () {
    const w = B.ws(), svcs = w.services, healthy = svcs.filter(s => s.status === 'healthy').length;
    const degraded = svcs.filter(s => s.status === 'degraded'), building = w.deployments.filter(d => d.status === 'building');
    const action = w.issues.filter(i => i.sev !== 'advisory').length, adv = w.issues.filter(i => i.sev === 'advisory').length;
    const covered = svcs.filter(s => !Object.values(s.backup).includes('fail')).length;
    const hour = new Date().getHours(), greet = hour < 12 ? 'Good morning' : hour < 18 ? 'Good afternoon' : 'Good evening';
    const tone = w.issues.some(i => i.sev === 'outage') ? 'err' : w.issues.length ? 'warn' : 'ok';
    const vText = w.issues.length
      ? `<b>${healthy} of ${svcs.length} services are healthy.</b> ${degraded.length ? `${degraded.map(s => `<a class="${K.link}" href="#/service/${s.id}">${esc(s.name)}</a>`).join(', ')} is degraded. ` : ''}${action} thing${action === 1 ? '' : 's'} need${action === 1 ? 's' : ''} action and ${adv} advisor${adv === 1 ? 'y' : 'ies'} are open. ${w.approvals.length ? `${w.approvals.length} proposed fix${w.approvals.length > 1 ? 'es are' : ' is'} waiting for your approval.` : ''}`
      : `<b>All ${svcs.length} services are healthy.</b> Backups are current and nothing needs you right now.`;
    const reqs = B.series('req-all', B.state.range, 30, 14, 6, { min: 2 });
    const errs = B.series('err-all', B.state.range, 0.4, 0.2, 0.3, { min: 0, spike: { withinMin: 85, add: 1.1 }, dp: 2 });
    const labels = B.labels(B.state.range);
    const cost = w.servers.reduce((a, s) => a + ({ 'CPX41': 28.1, 's-4vcpu-8gb': 48, 'CPX21': 8.9 }[s.plan] || 8.9), 0) + 4.5;

    return `<div class="${K.page}">
      ${pageHeader({ title: `${greet}, Kingsley`, actions: `<a href="#/projects" class="${K.btn}">${icon('ph-folders')}Projects</a><button data-action="new-service" class="${K.btnPrimary}">${icon('ph-plus')}New</button>` })}
      ${verdict(tone, vText, w.approvals.length ? `<a href="#/assistant" class="${K.btn}">Review approvals</a>` : '')}
      ${facts([
        ['Services healthy', `${healthy} / ${svcs.length}`],
        ['Requests, 24 h', '1.21 M'],
        ['Error rate, 24 h', '0.42 %', '5xx responses across all apps'],
        ['Deploys today', `${w.deployments.filter(d => /Today|min ago/.test(d.started)).length}`],
        ['Backups covered', `${covered} / ${svcs.length}`],
        ['Servers', `${w.servers.length} online, ~$${cost.toFixed(0)}/mo`],
      ])}

      <div class="mt-5 grid gap-5 xl:grid-cols-3">
        <div class="xl:col-span-2">${card(`Needs attention <span class="ml-1 font-normal ${K.muted}">${w.issues.length}</span>`, w.issues.length ? `<ul class="divide-y divide-zinc-100 dark:divide-zinc-800">${w.issues.slice(0, 3).map(x => B.issueItem(x)).join('')}</ul>${w.issues.length > 3 ? `<a href="#/alerts" class="block border-t border-zinc-100 px-4 py-2.5 text-[13px] font-medium hover:bg-zinc-50 dark:border-zinc-800 dark:hover:bg-zinc-800/40">See ${w.issues.length - 3} more in Alerts ${icon('ph-arrow-right')}</a>` : ''}` : UI.empty('ph-check-circle', 'Nothing needs you', 'Your assistant keeps watching and will tell you if anything changes.'), { pad: false, hint: 'Each item says what happened, whether it matters, and what to do.', actions: `<a href="#/alerts" class="${K.btnGhost}">All alerts</a>` })}</div>
        <div class="space-y-5">
          ${card('Waiting for your approval', w.approvals.length ? `<ul class="divide-y divide-zinc-100 dark:divide-zinc-800">${w.approvals.map(a => `<li class="flex items-start gap-3 px-4 py-3"><span class="mt-0.5">${icon(a.by.includes('MCP') ? 'ph-plugs-connected' : 'ph-sparkle', 'text-accent-600 dark:text-accent-300')}</span><div class="min-w-0 flex-1"><p class="text-[13px] font-medium">${esc(a.title)}</p><p class="text-[12px] ${K.muted}">${esc(a.by)}, ${esc(a.when)}. Risk: ${esc(a.risk)}</p></div><button data-action="approval-open" data-id="${a.id}" class="${K.btn}">Review</button></li>`).join('')}</ul>` : `<p class="px-4 py-6 text-center text-[13px] ${K.muted}">Nothing waiting.</p>`, { pad: false, hint: 'Risky actions from the assistant or MCP tools wait here.' })}
          ${card('Deploying now', building.length ? building.map(d => `<div class="px-4 py-3"><div class="flex items-center justify-between gap-2"><a class="${K.link}" href="#/service/${d.svc}/deployments/${d.id}">${esc(d.svc)}</a>${depStatus('building')}</div><p class="mt-1 truncate text-[13px]">${esc(d.msg)}</p><p class="text-[12px] ${K.muted}"><span class="font-mono">${d.commit}</span> by ${esc(d.by)}, started ${esc(d.started)}</p><div class="mt-2 h-1 overflow-hidden rounded bg-zinc-100 text-accent-500 dark:bg-zinc-800"><div class="progress-indeterminate h-full rounded"></div></div><p class="mt-1 text-[12px] ${K.muted}">Stage 3 of 6: building image</p></div>`).join('') : `<p class="px-4 py-6 text-center text-[13px] ${K.muted}">No deploys running.</p>`, { pad: false })}
        </div>
      </div>

      <div class="mt-5">${card('Traffic and errors, all apps', chart({ series: [{ name: 'Requests / s', values: reqs }, { name: '5xx %', values: errs.map(v => v * 10), color: '#e11d48' }], labels, fmt: v => v.toFixed(1), height: 160 }), { actions: UI.ranges(B.state.range), hint: '5xx % is scaled ×10 so both lines fit. The bump in the last 90 minutes is Booking API timeouts.' })}</div>

      <div class="mt-5">${card('Servers', table([
        { h: 'Server', v: s => `<a class="${K.link}" href="#/server/${s.id}">${esc(s.name)}</a><div class="text-[12px] ${K.muted}">${esc(s.provider)}, ${esc(s.region)}</div>` },
        { h: 'Status', v: s => status(s.status, s.status === 'ok' ? 'Online' : 'Attention') },
        { h: 'CPU', cls: 'w-[14%]', v: s => `<div class="flex items-center gap-2"><span class="w-9 text-right tabular-nums">${s.cpu}%</span><div class="flex-1">${meter(s.cpu)}</div></div>` },
        { h: 'Memory', cls: 'w-[14%]', v: s => `<div class="flex items-center gap-2"><span class="w-9 text-right tabular-nums">${s.mem}%</span><div class="flex-1">${meter(s.mem, 85)}</div></div>` },
        { h: 'Disk', cls: 'w-[14%]', v: s => `<div class="flex items-center gap-2"><span class="w-9 text-right tabular-nums">${s.disk}%</span><div class="flex-1">${meter(s.disk)}</div></div>` },
        { h: 'CPU, 24 h', cls: 'w-[14%] hidden md:table-cell', v: s => spark(B.series('cpu' + s.id, '24h', s.cpu, 12, 8), s.status === 'warn' ? 'warn' : 'zinc') },
        { h: 'Services', v: s => w.services.filter(x => x.server === s.id).length },
        { h: 'Helper', v: s => `<span class="text-[12px] ${K.muted}">v${s.agent}, seen ${s.seen}</span>` },
      ], w.servers), { pad: false, actions: `<button data-action="add-server" class="${K.btn}">${icon('ph-plus')}Add server</button>` })}</div>

      <div class="mt-5 grid gap-5 xl:grid-cols-3">
        <div class="xl:col-span-2">${card('Recent deployments', table([
          { h: 'Status', v: d => depStatus(d.status) },
          { h: 'Service', v: d => `<a class="${K.link}" href="#/service/${d.svc}/deployments/${d.id}">${esc(d.svc)}</a>` },
          { h: 'Change', v: d => `<span class="block max-w-[280px] truncate">${esc(d.msg)}</span><span class="text-[12px] ${K.muted}">${d.commit ? `<span class="font-mono">${d.commit}</span> on ${esc(d.branch)}` : esc(d.via)}</span>` },
          { h: 'By', v: d => esc(d.by) },
          { h: 'When', v: d => `<span class="whitespace-nowrap">${esc(d.started)}</span>` },
          { h: 'Took', v: d => d.duration || '<span class="text-zinc-400">running</span>' },
        ], w.deployments.slice(0, 6)), { pad: false, actions: `<a href="#/deployments" class="${K.btnGhost}">All deployments</a>` })}</div>
        ${card('Backups', `<div class="space-y-3 text-[13px]">
          <div class="flex items-center justify-between"><span>Coverage</span><b>${covered} of ${svcs.length} services</b></div>
          <div class="flex items-center justify-between"><span>Last successful run</span><b>Today 10:00</b></div>
          <div class="flex items-center justify-between"><span>Failing</span>${w.backups.runs.some(r => r.status === 'fail') ? status('err', '1 volume (quota)') : status('ok', 'None')}</div>
          <div class="flex items-center justify-between"><span>Last restore drill</span>${status('ok', 'Passed Sunday')}</div>
          <div class="flex items-center justify-between"><span>Control server backup</span>${status('ok', '12 min ago')}</div>
          ${w.backups.destinations.map(d => `<div><div class="mb-1 flex justify-between text-[12px]"><span>${esc(d.name)}</span><span class="${K.muted}">${d.usedGb} GB${d.quotaGb ? ` of ${d.quotaGb}` : ''}</span></div>${meter(d.quotaGb ? d.usedGb / d.quotaGb * 100 : 30)}</div>`).join('')}
        </div>`, { actions: `<a href="#/backups" class="${K.btnGhost}">Open</a>` })}
      </div>
    </div>`;
  };

  B.views.activity = function (r) {
    const w = B.ws(), f = r.q.who || 'all';
    const list = w.activity.filter(a => f === 'all' || a.actor === f);
    const chips = [['all', 'Everything'], ['user', 'People'], ['assistant', 'Assistant'], ['mcp', 'MCP clients'], ['github', 'GitHub'], ['system', 'Scheduled']];
    const actorIcon = { user: 'ph-user', assistant: 'ph-sparkle', mcp: 'ph-plugs-connected', github: 'ph-github-logo', system: 'ph-clock' };
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Activity', desc: 'Every change, who or what made it, and when. Actions by the assistant and by MCP clients are recorded here exactly like a person\'s, so nothing happens behind your back.', actions: `<button data-action="toast" data-msg="Exported activity.csv (demo)" class="${K.btn}">${icon('ph-download-simple')}Export</button>` })}
      <div class="mb-3 flex flex-wrap gap-1.5">${chips.map(([k, l]) => `<a href="#/activity?who=${k}" class="rounded-md px-2.5 py-1 text-[13px] font-medium ${f === k ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900' : 'border border-zinc-200 text-zinc-600 hover:bg-zinc-50 dark:border-zinc-800 dark:text-zinc-300 dark:hover:bg-zinc-800'}">${l}</a>`).join('')}</div>
      ${card('', table([
        { h: 'When', cls: 'w-32', v: a => `<span class="whitespace-nowrap">${esc(a.day)} ${esc(a.t)}</span>` },
        { h: 'Who', v: a => `<span class="inline-flex items-center gap-1.5 whitespace-nowrap">${icon(actorIcon[a.actor], 'text-zinc-500')}${esc(a.who)}</span>` },
        { h: 'What', v: a => esc(a.what) },
        { h: 'Target', v: a => `<span class="font-mono text-[12px]">${esc(a.target)}</span>` },
        { h: '', v: a => a.tag ? badge(esc(a.tag)) : '' },
      ], list, { empty: 'No activity matches this filter.' }), { pad: false })}
    </div>`;
  };

  /* ---------- Actions ---------- */
  Object.assign(B.actions, {
    async 'issue-fix'(el) {
      const x = B.ws().issues.find(i => i.id === el.dataset.id);
      UI.sheet(`${UI.overlayHead('Fix: ' + esc(x.title), 'This is a safe action: nothing current is deleted. It is recorded in Activity.')}<div class="flex-1 overflow-y-auto p-5"><div id="fix-steps"></div></div><div id="fix-foot" class="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"></div>`);
      await UI.runSteps(UI.$('#fix-steps'), ['Checking Backblaze bucket usage (99.6 of 100 GB)', 'Pruning 2 snapshots past the retention policy (4.2 GB freed)', 'Backing up bakery-uploads: 1,284 files, 3.1 GB new data', 'Verifying the snapshot can be read back (restic check)', 'Raising an advisory: bucket will fill again in about 5 weeks, consider a higher quota']);
      B.ws().issues = B.ws().issues.filter(i => i.id !== x.id);
      B.svc('bakery-shop').backup.files = 'ok';
      B.ws().backups.runs.unshift({ id: 'r-9082', target: 'bakery-uploads', kind: 'Volume', policy: 'Manual (fix)', started: 'Just now', duration: '2 m 04 s', size: '3.1 GB added', status: 'ok', dest: 'b2' });
      B.ws().activity.unshift({ t: 'now', day: 'Today', actor: 'user', who: 'Kingsley', what: 'fixed the failing uploads backup (pruned 2 expired snapshots, re-ran backup)', target: 'bakery-shop' });
      UI.$('#fix-foot').innerHTML = `<button data-action="overlay-close-render" class="${K.btnPrimary}">Done</button>`;
      UI.toast('Bakery Shop uploads are backed up again.');
    },
    'overlay-close-render'() { UI.closeOverlay(); B.render(); },
    'issue-snooze'(el) { B.ws().issues = B.ws().issues.filter(i => i.id !== el.dataset.id); B.render(); UI.toast('Snoozed for 24 hours. It comes back if it gets worse.', 'idle'); },
    'retry-deploy'() { UI.toast('Retrying the analytics update with a 5-minute health-check window. Follow it in Deployments.', 'run'); },
    'dns-help'(el) {
      UI.modal(`${UI.overlayHead('Point ' + esc(el.dataset.host) + ' here', 'Add or change this record at your domain provider. HTTPS is issued automatically once it resolves.')}
        <div class="p-5">${table([{ h: 'Type', v: r => r[0] }, { h: 'Name', v: r => `<span class="font-mono">${r[1]}</span>` }, { h: 'Value', v: r => `<span class="font-mono">${r[2]}</span>` }, { h: 'TTL', v: r => r[3] }, { h: '', v: r => `<button data-action="copy" data-text="${r[2]}" class="${K.btnGhost}">${icon('ph-copy')}</button>` }], [['A', 'booking', '178.62.40.117', '300'], ['AAAA', 'booking', '2a03:b0c0:1:d0::e1:7001', '300']])}
        ${UI.hint('Using Cloudflare? Connect it under Settings, DNS providers and Stackstead will create these records for you.')}
        <p class="mt-3 text-[13px]">Current answer: <span class="font-mono">104.21.7.88</span> ${status('err', 'not pointing here')}</p></div>
        <div class="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"><button data-action="toast" data-msg="Checked again: still 104.21.7.88. DNS changes can take up to an hour." class="${K.btn}">Check again</button><button data-action="overlay-close" class="${K.btnPrimary}">Done</button></div>`);
    },
  });
})();
