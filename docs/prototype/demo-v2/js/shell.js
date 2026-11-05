/* =========================================================================
 * Stackstead demo v2: app shell (state, router, sidebar, topbar, palette,
 * staged-changes bar, assistant dock, event delegation).
 * ========================================================================= */
(function () {
  const { $, $$, esc, K, icon, dot, status, svcStatus, svcTone, badge, kbd } = UI;

  /* ---------- State ---------- */
  B.state = {
    ws: 'hp',
    dark: matchMedia('(prefers-color-scheme: dark)').matches,
    hints: true,
    range: '24h',
    pending: [],            // staged setting changes: { svc, field, from, to }
    chat: [],
    dockOpen: false,
    autonomy: 'balanced',
    logQuery: '',
    logFacets: {},
  };
  B.ws = () => B.data[B.state.ws];
  B.svc = id => B.ws().services.find(s => s.id === id);
  B.server = id => B.ws().servers.find(s => s.id === id);
  B.project = id => B.ws().projects.find(p => p.id === id);
  B.views = {};
  B.actions = {};
  B.after = [];             // hooks that run after each render (scroll-spy, terminal focus...)

  /* ---------- Router ---------- */
  B.route = () => {
    const h = location.hash.replace(/^#\/?/, '');
    const [path, qs] = h.split('?');
    const parts = path.split('/').filter(Boolean);
    return { parts, page: parts[0] || 'home', q: Object.fromEntries(new URLSearchParams(qs || '')) };
  };
  B.go = h => { location.hash = h; };

  B.render = function () {
    const r = B.route();
    const view = B.views[r.page] || B.views.home;
    let html;
    try { html = view(r); } catch (err) { console.error(err); html = `<div class="${K.page}">${UI.empty('ph-warning', 'This screen hit a problem', esc(err.message))}</div>`; }
    $('#main').innerHTML = `<div class="fade-in">${html}</div>`;
    renderSidebar(r); renderTopbar(r); renderPending();
    document.documentElement.classList.toggle('dark', B.state.dark);
    document.body.classList.toggle('no-hints', !B.state.hints);
    B.after.forEach(fn => fn(r));
    closeNav();
  };

  /* ---------- Sidebar ---------- */
  const NAV = [
    ['Overview', [['home', 'Home', 'ph-house'], ['activity', 'Activity', 'ph-list-checks']]],
    ['Ship', [['projects', 'Projects', 'ph-folders'], ['deployments', 'Deployments', 'ph-rocket-launch'], ['templates', 'Templates', 'ph-squares-four']]],
    ['Data', [['databases', 'Databases', 'ph-database'], ['backups', 'Backups', 'ph-shield-check']]],
    ['Infrastructure', [['servers', 'Servers', 'ph-hard-drives'], ['domains', 'Domains & HTTPS', 'ph-globe-hemisphere-west']]],
    ['Observe', [['metrics', 'Metrics', 'ph-chart-line'], ['logs', 'Logs', 'ph-scroll'], ['uptime', 'Uptime', 'ph-heartbeat'], ['alerts', 'Alerts', 'ph-bell-ringing']]],
    ['Assistant', [['assistant', 'Approvals & AI', 'ph-sparkle']]],
  ];
  function navCounts() {
    const w = B.ws();
    return { alerts: w.issues.length, assistant: w.approvals.length, deployments: w.deployments.filter(d => d.status === 'building').length };
  }
  function renderSidebar(r) {
    const w = B.ws(), meta = B.data.workspaces[B.state.ws], counts = navCounts();
    const activePage = { service: 'projects', project: 'projects', database: 'databases', server: 'servers' }[r.page] || r.page;
    // Context block: when inside a project/service, list that environment's services.
    let ctx = '';
    const ctxSvc = (r.page === 'service' || r.page === 'database') ? B.svc(r.parts[1]) : null;
    const ctxProj = ctxSvc ? B.project(ctxSvc.project) : r.page === 'project' ? B.project(r.parts[1]) : null;
    if (ctxProj) {
      const env = ctxSvc ? ctxSvc.env : (r.q.env || ctxProj.envs[0]);
      const list = w.services.filter(s => s.project === ctxProj.id && s.env === env);
      ctx = `<div class="mb-3 rounded-md border border-zinc-200 bg-white p-2 dark:border-zinc-800 dark:bg-zinc-950">
        <a href="#/project/${ctxProj.id}?env=${env}" class="flex items-center justify-between px-1.5 py-1 text-[12px] font-semibold hover:underline"><span class="truncate">${esc(ctxProj.name)}</span>${badge(esc(env))}</a>
        <div class="mt-1 space-y-px">${list.map(s => `<a href="#/${s.kind === 'database' ? 'database' : 'service'}/${s.id}" class="flex items-center gap-2 rounded px-1.5 py-1 text-[13px] ${ctxSvc && ctxSvc.id === s.id ? 'bg-zinc-100 font-medium dark:bg-zinc-800' : 'text-zinc-600 hover:bg-zinc-100 dark:text-zinc-300 dark:hover:bg-zinc-800'}">${dot(svcTone(s.status))}<span class="truncate">${esc(s.name)}</span></a>`).join('')}</div></div>`;
    }
    $('#sidebar').innerHTML = `
      <div class="relative border-b border-zinc-200 p-2 dark:border-zinc-800">
        <button data-action="ws-menu" class="flex w-full items-center gap-2.5 rounded-md p-1.5 text-left hover:bg-zinc-200/60 dark:hover:bg-zinc-800">
          <span class="grid h-7 w-7 place-items-center rounded-md bg-zinc-900 text-[11px] font-semibold text-white dark:bg-zinc-100 dark:text-zinc-900">${meta.initials}</span>
          <span class="min-w-0 flex-1"><span class="block truncate text-[13px] font-semibold">${esc(meta.name)}</span><span class="block text-[11px] ${K.muted}">${esc(meta.plan)}</span></span>${icon('ph-caret-up-down', 'text-zinc-400')}
        </button>
        <div id="ws-pop" class="absolute inset-x-2 top-[52px] z-50 hidden rounded-lg border border-zinc-200 bg-white p-1 shadow-lg dark:border-zinc-700 dark:bg-zinc-900">
          <div class="px-2 py-1 text-[11px] font-medium ${K.muted}">Workspaces</div>
          ${Object.values(B.data.workspaces).map(x => `<button data-action="ws-switch" data-ws="${x.id}" class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px] hover:bg-zinc-100 dark:hover:bg-zinc-800"><span class="grid h-5 w-5 place-items-center rounded bg-zinc-200 text-[9px] font-semibold dark:bg-zinc-700">${x.initials}</span><span class="flex-1 truncate">${esc(x.name)}</span>${x.id === B.state.ws ? icon('ph-check') : ''}</button>`).join('')}
          <div class="my-1 border-t border-zinc-100 dark:border-zinc-800"></div>
          <button data-action="toast" data-msg="Each client workspace has its own apps, servers, members, backups and bill. Nobody sees across workspaces." class="flex w-full items-center gap-2 rounded px-2 py-1.5 text-left text-[13px] hover:bg-zinc-100 dark:hover:bg-zinc-800">${icon('ph-plus')}New workspace</button>
        </div>
      </div>
      <button data-action="palette" class="mx-2 mt-2 flex items-center gap-2 rounded-md border border-zinc-200 bg-white px-2 py-1.5 text-[13px] text-zinc-500 hover:border-zinc-300 dark:border-zinc-800 dark:bg-zinc-950">${icon('ph-magnifying-glass')}<span class="flex-1 text-left">Find anything</span>${kbd('Ctrl')}${kbd('K')}</button>
      <nav class="scroll-thin flex-1 overflow-y-auto p-2">
        ${ctx}
        ${NAV.map(([group, items]) => `<div class="mb-3"><div class="px-2 pb-1 text-[11px] font-medium uppercase tracking-wide text-zinc-400">${group}</div>
          ${items.map(([k, l, ic]) => { const c = counts[k]; return `<a href="#/${k}" class="flex items-center gap-2.5 rounded-md px-2 py-1.5 text-[13px] ${activePage === k ? 'bg-white font-medium text-zinc-900 shadow-xs ring-1 ring-zinc-200 dark:bg-zinc-800 dark:text-zinc-100 dark:ring-zinc-700' : 'text-zinc-600 hover:bg-zinc-200/60 dark:text-zinc-300 dark:hover:bg-zinc-800'}">${icon(ic, 'text-[16px]')}<span class="flex-1">${l}</span>${c ? `<span class="rounded px-1 text-[11px] font-medium ${k === 'deployments' ? 'bg-accent-100 text-accent-700 dark:bg-accent-900/50 dark:text-accent-200' : 'bg-amber-100 text-amber-800 dark:bg-amber-500/15 dark:text-amber-300'}">${c}</span>` : ''}</a>`; }).join('')}</div>`).join('')}
      </nav>
      <div class="space-y-px border-t border-zinc-200 p-2 dark:border-zinc-800">
        <a href="#/settings" class="flex items-center gap-2.5 rounded-md px-2 py-1.5 text-[13px] ${activePage === 'settings' ? 'bg-white font-medium shadow-xs ring-1 ring-zinc-200 dark:bg-zinc-800 dark:ring-zinc-700' : 'text-zinc-600 hover:bg-zinc-200/60 dark:text-zinc-300 dark:hover:bg-zinc-800'}">${icon('ph-gear', 'text-[16px]')}Settings</a>
        <button data-action="hints" class="flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-[13px] text-zinc-600 hover:bg-zinc-200/60 dark:text-zinc-300 dark:hover:bg-zinc-800">${icon('ph-lightbulb', 'text-[16px]')}<span class="flex-1 text-left">Guidance hints</span><span class="relative inline-flex h-4 w-7 shrink-0 items-center rounded-full ${B.state.hints ? 'bg-zinc-900 dark:bg-zinc-100' : 'bg-zinc-300 dark:bg-zinc-700'}"><span class="inline-block h-3 w-3 rounded-full bg-white dark:bg-zinc-900 ${B.state.hints ? 'translate-x-[14px]' : 'translate-x-0.5'}"></span></span></button>
        <button data-action="theme" class="flex w-full items-center gap-2.5 rounded-md px-2 py-1.5 text-[13px] text-zinc-600 hover:bg-zinc-200/60 dark:text-zinc-300 dark:hover:bg-zinc-800">${icon(B.state.dark ? 'ph-sun' : 'ph-moon', 'text-[16px]')}<span class="flex-1 text-left">${B.state.dark ? 'Light' : 'Dark'} mode</span></button>
        <div class="flex items-center gap-2 px-2 pt-1.5 text-[11px] text-zinc-400">${dot('ok')}control-01 healthy</div>
      </div>`;
  }

  /* ---------- Topbar ---------- */
  function crumbs(r) {
    const sep = `<span class="text-zinc-300 dark:text-zinc-600">/</span>`;
    const ws = `<span class="font-medium">${esc(B.data.workspaces[B.state.ws].name)}</span>`;
    const map = { home: 'Home', activity: 'Activity', projects: 'Projects', deployments: 'Deployments', templates: 'Templates', databases: 'Databases', backups: 'Backups', servers: 'Servers', domains: 'Domains & HTTPS', metrics: 'Metrics', logs: 'Logs', uptime: 'Uptime', alerts: 'Alerts', assistant: 'Approvals & AI', settings: 'Settings' };
    if (r.page === 'service' || r.page === 'database') {
      const s = B.svc(r.parts[1]); if (!s) return ws;
      const p = B.project(s.project);
      return `${ws}${sep}<a class="hover:underline" href="#/project/${p.id}?env=${s.env}">${esc(p.name)}</a>${sep}<button data-action="env-pop" data-p="${p.id}" class="inline-flex items-center gap-1 rounded px-1 hover:bg-zinc-100 dark:hover:bg-zinc-800">${esc(s.env)}${icon('ph-caret-down', 'text-[11px]')}</button>${sep}<span class="font-medium">${esc(s.name)}</span>`;
    }
    if (r.page === 'project') { const p = B.project(r.parts[1]); return `${ws}${sep}<a class="hover:underline" href="#/projects">Projects</a>${sep}<span class="font-medium">${esc(p ? p.name : '')}</span>`; }
    if (r.page === 'server') return `${ws}${sep}<a class="hover:underline" href="#/servers">Servers</a>${sep}<span class="font-medium">${esc(r.parts[1])}</span>`;
    return `${ws}${sep}<span>${map[r.page] || 'Home'}</span>`;
  }
  function renderTopbar(r) {
    const building = B.ws().deployments.filter(d => d.status === 'building');
    $('#topbar').innerHTML = `
      <button data-action="nav-open" class="${K.btnGhost} w-8 px-0 lg:hidden" aria-label="Open menu">${icon('ph-list', 'text-lg')}</button>
      <div class="flex min-w-0 items-center gap-1.5 truncate text-[13px] text-zinc-600 dark:text-zinc-300">${crumbs(r)}</div>
      <div class="ml-auto flex items-center gap-1.5">
        <span class="hidden text-[11px] text-zinc-400 xl:inline">Demo. Sample data, nothing is sent anywhere.</span>
        ${building.length ? `<a href="#/deployments" class="hidden h-7 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-md border border-accent-200 bg-accent-50 px-2 text-[12px] font-medium text-accent-700 sm:inline-flex dark:border-accent-900 dark:bg-accent-950/40 dark:text-accent-200">${dot('run')}${building.length} deploying</a>` : ''}
        <button data-action="palette" class="${K.btnGhost} w-8 px-0 sm:hidden" aria-label="Search">${icon('ph-magnifying-glass', 'text-lg')}</button>
        <a href="#/alerts" class="${K.btnGhost} relative w-8 px-0" aria-label="Alerts">${icon('ph-bell', 'text-lg')}${B.ws().issues.length ? '<span class="absolute right-1.5 top-1.5 h-2 w-2 rounded-full bg-amber-500"></span>' : ''}</a>
        <button data-action="ask" class="${K.btnPrimary}">${icon('ph-sparkle')}<span class="hidden sm:inline">Assistant</span></button>
        <span class="ml-1 grid h-7 w-7 place-items-center rounded-full bg-zinc-200 text-[11px] font-semibold dark:bg-zinc-700" title="Kingsley (Owner)">K</span>
      </div>`;
  }

  /* ---------- Staged changes bar (ZaneOps-style) ---------- */
  function renderPending() {
    const p = B.state.pending;
    $('#pending-bar').innerHTML = p.length ? `<div class="flex flex-wrap items-center gap-3 border-b border-amber-200 bg-amber-50 px-4 py-2 text-[13px] md:px-8 dark:border-amber-900/60 dark:bg-amber-950/40">
      ${icon('ph-stack', 'text-amber-600')}<span class="flex-1"><b>${p.length} change${p.length > 1 ? 's' : ''} not applied yet</b> on ${esc([...new Set(p.map(x => x.svc))].join(', '))}. <span class="hint ${K.muted}">Nothing changes on the server until you deploy them.</span></span>
      <button data-action="pending-review" class="${K.btn}">Review</button><button data-action="pending-discard" class="${K.btnGhost}">Discard all</button><button data-action="pending-apply" class="${K.btnPrimary}">${icon('ph-rocket-launch')}Deploy changes</button></div>` : '';
  }
  B.stage = (svc, field, from, to) => {
    const ex = B.state.pending.find(x => x.svc === svc && x.field === field);
    if (ex) { ex.to = to; if (ex.from === to) B.state.pending = B.state.pending.filter(x => x !== ex); }
    else if (from !== to) B.state.pending.push({ svc, field, from, to });
    renderPending();
  };

  /* ---------- Command palette ---------- */
  let palIdx = 0;
  function paletteItems(q) {
    const w = B.ws(), out = [];
    const actionMode = q.startsWith('>');
    const term = (actionMode ? q.slice(1) : q).trim().toLowerCase();
    const add = (group, label, sub, ic, run) => out.push({ group, label, sub, ic, run });
    if (actionMode) {
      [['Deploy booking-api', 'ph-rocket-launch', () => B.actions['deploy-svc']({ dataset: { id: 'booking-api' } })],
       ['New app from GitHub', 'ph-plus', () => B.actions['new-service']()],
       ['Add a server', 'ph-hard-drives', () => B.actions['add-server']()],
       ['Run all backups now', 'ph-shield-check', () => UI.toast('Started 12 backup jobs. Follow them in Backups, Runs.', 'run')],
       ['Toggle dark mode', 'ph-moon', () => B.actions.theme()],
       ['Toggle guidance hints', 'ph-lightbulb', () => B.actions.hints()],
       ['Switch workspace to Okafor Bakeries', 'ph-arrows-left-right', () => B.actions['ws-switch']({ dataset: { ws: 'ok' } })],
       ['Ask the assistant', 'ph-sparkle', () => B.actions.ask({ dataset: {} })]].forEach(([l, ic, run]) => add('Actions', l, '', ic, run));
    } else {
      w.services.forEach(s => add(s.kind === 'database' ? 'Databases' : 'Apps', s.name, `${B.project(s.project).name} / ${s.env}`, (B.TYPES[s.type] || {}).icon, () => B.go(`#/${s.kind === 'database' ? 'database' : 'service'}/${s.id}`)));
      w.servers.forEach(s => add('Servers', s.name, `${s.provider}, ${s.region}`, 'ph-hard-drives', () => B.go(`#/server/${s.id}`)));
      NAV.flatMap(g => g[1]).forEach(([k, l, ic]) => add('Pages', l, '', ic, () => B.go('#/' + k)));
      [['Environment variables', 'service/booking-api/settings', 'Booking API settings'], ['Health check', 'service/booking-api/settings', 'Booking API settings'], ['Backup destinations', 'backups/destinations', 'Backups'], ['MCP server', 'settings/mcp', 'Settings, Integrations'], ['AI provider', 'settings/ai', 'Settings, Integrations'], ['Members & roles', 'settings/members', 'Settings, Workspace'], ['Notification channels', 'settings/notifications', 'Settings, Integrations'], ['Firewall', 'server/edge-01/security', 'edge-01 security']].forEach(([l, h, sub]) => add('Settings', l, sub, 'ph-gear-six', () => B.go('#/' + h)));
    }
    return term ? out.filter(i => (i.label + ' ' + i.sub).toLowerCase().includes(term)) : out.slice(0, actionMode ? 20 : 14);
  }
  function renderPalette(q = '') {
    const items = paletteItems(q);
    palIdx = Math.min(palIdx, Math.max(0, items.length - 1));
    let lastGroup = '';
    const list = items.map((it, i) => { const g = it.group !== lastGroup ? `<div class="px-3 pb-1 pt-2 text-[11px] font-medium ${K.muted}">${it.group}</div>` : ''; lastGroup = it.group; return `${g}<button data-pal="${i}" class="flex w-full items-center gap-2.5 px-3 py-2 text-left text-[13px] ${i === palIdx ? 'bg-zinc-100 dark:bg-zinc-800' : ''}">${icon(it.ic || 'ph-circle', 'text-zinc-500')}<span class="flex-1 truncate">${esc(it.label)}</span><span class="truncate text-[12px] ${K.muted}">${esc(it.sub)}</span></button>`; }).join('');
    $('#pal-list').innerHTML = list || `<div class="px-3 py-8 text-center text-[13px] ${K.muted}">No matches. Try ">" to search actions.</div>`;
    $('#pal-list')._items = items;
  }
  B.openPalette = () => {
    palIdx = 0;
    $('#overlay-root').innerHTML = `<div class="fixed inset-0 z-[60] flex items-start justify-center bg-zinc-950/40 px-4 pt-[12vh]" data-action="overlay-bg">
      <div class="fade-in w-full max-w-xl overflow-hidden rounded-xl border border-zinc-200 bg-white shadow-2xl dark:border-zinc-700 dark:bg-zinc-900" role="dialog" aria-label="Command palette">
        <div class="flex items-center gap-2 border-b border-zinc-200 px-3 dark:border-zinc-800">${icon('ph-magnifying-glass', 'text-zinc-400')}<input id="pal-input" autocomplete="off" placeholder="Search apps, servers, settings. Type > for actions" class="h-11 flex-1 bg-transparent text-[14px] outline-none"></div>
        <div id="pal-list" class="scroll-thin max-h-[52vh] overflow-y-auto pb-2"></div>
        <div class="flex gap-3 border-t border-zinc-200 px-3 py-2 text-[11px] ${K.muted} dark:border-zinc-800"><span>${kbd('↑')} ${kbd('↓')} move</span><span>${kbd('Enter')} open</span><span>${kbd('>')} actions</span><span>${kbd('Esc')} close</span></div>
      </div></div>`;
    renderPalette('');
    $('#pal-input').focus();
  };
  document.addEventListener('input', e => { if (e.target.id === 'pal-input') { palIdx = 0; renderPalette(e.target.value); } });
  document.addEventListener('keydown', e => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 'k') { e.preventDefault(); B.openPalette(); return; }
    if (e.key === 'Escape') { if ($('#overlay-root').innerHTML) UI.closeOverlay(); else if (B.state.dockOpen) B.actions['dock-close'](); return; }
    const inp = $('#pal-input'); if (!inp || document.activeElement !== inp) return;
    const items = $('#pal-list')._items || [];
    if (e.key === 'ArrowDown') { e.preventDefault(); palIdx = Math.min(items.length - 1, palIdx + 1); renderPalette(inp.value); }
    if (e.key === 'ArrowUp') { e.preventDefault(); palIdx = Math.max(0, palIdx - 1); renderPalette(inp.value); }
    if (e.key === 'Enter' && items[palIdx]) { e.preventDefault(); const it = items[palIdx]; UI.closeOverlay(); it.run(); }
  });
  document.addEventListener('click', e => { const b = e.target.closest('[data-pal]'); if (!b) return; const it = $('#pal-list')._items[+b.dataset.pal]; UI.closeOverlay(); it.run(); });

  /* ---------- Nav helpers ---------- */
  function closeNav() { const s = $('#sidebar'); s.classList.add('-translate-x-full'); s.classList.remove('translate-x-0'); $('#nav-scrim').classList.add('hidden'); }

  /* ---------- Core actions ---------- */
  Object.assign(B.actions, {
    'nav-open'() { const s = $('#sidebar'); s.classList.remove('-translate-x-full'); s.classList.add('translate-x-0'); $('#nav-scrim').classList.remove('hidden'); },
    'nav-close': closeNav,
    theme() { B.state.dark = !B.state.dark; B.render(); },
    hints() { B.state.hints = !B.state.hints; B.render(); UI.toast(B.state.hints ? 'Guidance hints are on. Every screen explains itself.' : 'Guidance hints are off. Compact expert view.', 'idle'); },
    palette() { B.openPalette(); },
    'ws-menu'() { $('#ws-pop').classList.toggle('hidden'); },
    'ws-switch'(el) { B.state.ws = el.dataset.ws; B.state.pending = []; B.state.chat = []; B.go('#/home'); B.render(); UI.toast(`Switched to ${esc(B.data.workspaces[B.state.ws].name)}. You only see this workspace's resources.`, 'idle'); },
    'env-pop'(el) { const p = B.project(el.dataset.p); UI.toast(`Environments in ${esc(p.name)}: ${p.envs.map(esc).join(', ')}. Open the project to switch.`, 'idle'); },
    toast(el) { UI.toast(esc(el.dataset.msg), el.dataset.tone || 'idle'); },
    'overlay-bg'(el, e) { if (e.target === el) UI.closeOverlay(); },
    'overlay-close'() { UI.closeOverlay(); },
    range(el) { B.state.range = el.dataset.v; B.render(); },
    copy(el) { navigator.clipboard?.writeText(el.dataset.text).catch(() => {}); UI.toast('Copied to clipboard.', 'idle'); },
    'pending-discard'() { B.state.pending = []; B.render(); UI.toast('Discarded. Settings are back to what is running.', 'idle'); },
    'pending-review'() {
      UI.modal(`${UI.overlayHead('Review changes before deploying', 'These settings are saved but not live yet. Deploying applies them together and records a snapshot you can roll back to.')}
        <div class="p-5">${UI.table([{ h: 'Service', v: r => `<span class="${K.mono}">${esc(r.svc)}</span>` }, { h: 'Setting', v: r => esc(r.field) }, { h: 'Running now', v: r => `<span class="font-mono text-[12px] text-rose-700 line-through dark:text-rose-400">${esc(r.from)}</span>` }, { h: 'After deploy', v: r => `<span class="font-mono text-[12px] text-emerald-700 dark:text-emerald-400">${esc(r.to)}</span>` }], B.state.pending)}</div>
        <div class="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"><button data-action="overlay-close" class="${K.btnGhost}">Close</button><button data-action="pending-apply" class="${K.btnPrimary}">Deploy changes</button></div>`, { wide: true });
    },
    async 'pending-apply'() {
      const p = B.state.pending.slice(); if (!p.length) return;
      UI.modal(`${UI.overlayHead('Deploying your changes')}<div class="p-5"><div id="apply-steps"></div></div><div id="apply-foot" class="flex justify-end border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"></div>`);
      await UI.runSteps($('#apply-steps'), ['Saving a snapshot of the current settings', `Applying ${p.length} change${p.length > 1 ? 's' : ''}`, 'Starting the new version next to the old one', 'Health check passed', 'Switching traffic. Old version kept for instant rollback']);
      B.state.pending = [];
      B.ws().activity.unshift({ t: new Date().toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' }), day: 'Today', actor: 'user', who: 'Kingsley', what: `deployed ${p.length} setting change(s)`, target: p[0].svc });
      $('#apply-foot').innerHTML = `<button data-action="overlay-close" class="${K.btnPrimary}">Done</button>`;
      renderPending(); UI.toast('Changes are live. A snapshot was saved for rollback.');
    },
  });

  /* ---------- Global event delegation ---------- */
  document.addEventListener('click', e => {
    const pop = $('#ws-pop'); if (pop && !pop.classList.contains('hidden') && !e.target.closest('#ws-pop') && !e.target.closest('[data-action="ws-menu"]')) pop.classList.add('hidden');
    const el = e.target.closest('[data-action]'); if (!el) return;
    const fn = B.actions[el.dataset.action]; if (!fn) return;
    if (el.tagName === 'A' || el.type === 'submit') e.preventDefault();
    e.stopPropagation();
    fn(el, e);
  });
  document.addEventListener('submit', e => { const f = e.target.dataset.form; if (f && B.actions['form:' + f]) { e.preventDefault(); B.actions['form:' + f](e.target, e); } });
  document.addEventListener('change', e => { const a = e.target.dataset.change; if (a && B.actions[a]) B.actions[a](e.target, e); });
  document.addEventListener('input', e => { const a = e.target.dataset.input; if (a && B.actions[a]) B.actions[a](e.target, e); });
  window.addEventListener('hashchange', () => { B.render(); window.scrollTo(0, 0); });
})();
