/* Stackstead demo v2: Projects, project/environment page, Deployments, Templates, New service wizard. */
(function () {
  const { esc, K, icon, dot, status, svcStatus, svcTone, depStatus, badge, card, table, facts, verdict, pageHeader, tabs, segmented, svcIcon, spark } = UI;
  const svcHref = s => `#/${s.kind === 'database' ? 'database' : 'service'}/${s.id}`;

  B.views.projects = function () {
    const w = B.ws();
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Projects', desc: 'A project groups the services that work together, for example a website, its database and its cache. Each project has environments such as production, staging and pull-request previews.', actions: `<button data-action="toast" data-msg="Create project: name, description, environments (demo)" class="${K.btn}">${icon('ph-folder-plus')}New project</button><button data-action="new-service" class="${K.btnPrimary}">${icon('ph-plus')}New service</button>` })}
      <div class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
        ${w.projects.map(p => {
          const svcs = w.services.filter(s => s.project === p.id), prod = svcs.filter(s => s.env === p.envs[0]);
          const worst = svcs.some(s => s.status === 'failed') ? 'err' : svcs.some(s => s.status === 'degraded') ? 'warn' : 'ok';
          return `<a href="#/project/${p.id}" class="${K.card} block p-4 transition hover:border-zinc-400 dark:hover:border-zinc-600">
            <div class="flex items-start justify-between gap-2"><div><p class="font-semibold">${esc(p.name)}</p><p class="mt-0.5 text-[13px] ${K.muted}">${esc(p.desc)}</p></div>${status(worst, worst === 'ok' ? 'Healthy' : worst === 'warn' ? 'Degraded' : 'Failing')}</div>
            <div class="mt-4 flex flex-wrap gap-1.5">${prod.map(s => `<span class="inline-flex items-center gap-1.5 rounded border border-zinc-200 px-1.5 py-0.5 text-[12px] dark:border-zinc-700">${dot(svcTone(s.status))}${esc(s.name)}</span>`).join('')}</div>
            <div class="mt-4 flex items-center justify-between border-t border-zinc-100 pt-3 text-[12px] ${K.muted} dark:border-zinc-800"><span>${p.envs.length} environment${p.envs.length > 1 ? 's' : ''}: ${p.envs.map(esc).join(', ')}</span><span>${svcs.length} services</span></div>
          </a>`;
        }).join('')}
      </div>
    </div>`;
  };

  B.views.project = function (r) {
    const p = B.project(r.parts[1]); if (!p) return `<div class="${K.page}">${UI.empty('ph-folder-dashed', 'Project not found', 'It may belong to another workspace.')}</div>`;
    const env = r.q.env || p.envs[0], tab = r.q.tab || 'services';
    const svcs = B.ws().services.filter(s => s.project === p.id && s.env === env);
    const isPreview = env.startsWith('pr-');
    const envTabs = p.envs.map(e => `<a href="#/project/${p.id}?env=${e}" class="inline-flex items-center gap-1.5 rounded-md px-2.5 py-1 text-[13px] font-medium ${e === env ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900' : 'text-zinc-600 hover:bg-zinc-100 dark:text-zinc-300 dark:hover:bg-zinc-800'}">${icon(e.startsWith('pr-') ? 'ph-git-pull-request' : e === 'production' ? 'ph-broadcast' : 'ph-flask')}${esc(e)}</a>`).join('');
    const tabItems = [['services', 'Services', 'ph-stack', svcs.length], ['variables', 'Shared variables', 'ph-brackets-curly'], ['previews', 'Preview rules', 'ph-git-pull-request'], ['settings', 'Settings', 'ph-gear']];
    let body = '';
    if (tab === 'services') body = `
      <div class="mb-3 flex flex-wrap items-center gap-2"><div class="relative w-64">${icon('ph-magnifying-glass', 'absolute left-2.5 top-1/2 -translate-y-1/2 text-zinc-400')}<input class="${K.input} pl-8" placeholder="Filter services"></div>
        <div id="bulk" class="hidden items-center gap-1.5 rounded-md border border-zinc-200 bg-zinc-50 px-2 py-1 text-[13px] dark:border-zinc-800 dark:bg-zinc-900"><span id="bulk-n">0</span> selected<button data-action="bulk" data-op="Deployed" class="${K.btnGhost} h-7">Deploy</button><button data-action="bulk" data-op="Restarted" class="${K.btnGhost} h-7">Restart</button><button data-action="bulk" data-op="Stopped" class="${K.btnGhost} h-7">Stop</button></div>
        <div class="ml-auto flex gap-2"><button data-action="toast" data-msg="Clone environment: copies services, settings and optionally volume data into a new environment (demo)." class="${K.btn}">${icon('ph-copy')}Clone environment</button><button data-action="new-service" class="${K.btnPrimary}">${icon('ph-plus')}Add service</button></div></div>
      ${card('', table([
        { h: '<input type="checkbox" data-change="bulk-all" aria-label="Select all">', cls: 'w-8', v: s => `<input type="checkbox" class="bulk-cb" data-change="bulk-one" aria-label="Select ${esc(s.name)}">` },
        { h: 'Service', v: s => `<div class="flex items-center gap-2.5">${svcIcon(s, 'h-7 w-7 text-base')}<div><a class="${K.link}" href="${svcHref(s)}">${esc(s.name)}</a><div class="text-[12px] ${K.muted}">${esc(B.TYPES[s.type].label)}${s.engine ? ', ' + esc(s.engine) : ''}</div></div></div>` },
        { h: 'Status', v: s => svcStatus(s.status) },
        { h: 'Address', v: s => `<span class="font-mono text-[12px]">${esc(s.url)}</span>` },
        { h: 'Server', v: s => `<a class="${K.link}" href="#/server/${s.server}">${esc(s.server)}</a>` },
        { h: 'CPU / memory', v: s => `<span class="tabular-nums">${s.cpu}%</span> <span class="${K.muted}">/</span> <span class="tabular-nums">${s.memMb} MB</span>` },
        { h: 'Last deploy', v: s => { const d = B.ws().deployments.find(x => x.id === s.lastDeploy); return d ? `<span class="text-[12px]">${esc(d.started)}</span>` : `<span class="text-[12px] ${K.muted}">n/a</span>`; } },
      ], svcs, { empty: 'No services in this environment yet.' }), { pad: false })}
      ${svcs.some(s => s.depends) ? card('How these services connect', `<div class="flex flex-wrap items-center gap-2 text-[13px]">${svcs.filter(s => s.depends).map(s => `<span class="inline-flex flex-wrap items-center gap-2"><span class="rounded border border-zinc-300 px-2 py-1 font-mono text-[12px] dark:border-zinc-700">${esc(s.name)}</span>${icon('ph-arrow-right', 'text-zinc-400')}${s.depends.map(d => `<span class="rounded border border-zinc-300 px-2 py-1 font-mono text-[12px] dark:border-zinc-700">${esc(d)}</span>`).join('')}</span>`).join('<span class="mx-2 text-zinc-300">|</span>')}</div>${UI.hint('Services in the same environment reach each other by name on a private network. Databases are never exposed to the internet unless you turn on public access.')}`, { hint: '' }).replace('<section', '<section style="margin-top:1rem"') : ''}`;
    if (tab === 'variables') body = card('Shared variables for ' + esc(env), `${table([{ h: 'Key', v: v => `<span class="font-mono text-[12px]">${v[0]}</span>` }, { h: 'Value', v: v => `<span class="font-mono text-[12px] ${K.muted}">${v[1]}</span>` }, { h: 'Used by', v: v => v[2] }, { h: 'Scope', v: v => badge(v[3]) }], [['APP_ENV', env, 'All services', 'Environment'], ['MAIL_FROM', 'hello@harbourpine.example', '3 services', 'Project'], ['SENTRY_DSN', '••••••••••••', 'portal-web, booking-api', 'Environment'], ['TZ', 'Africa/Lagos', 'All services', 'Workspace']])}${UI.hint('Precedence, highest first: service value, environment, project, workspace. A service always shows where each value came from.')}`, { actions: `<button data-action="toast" data-msg="Add shared variable (demo)" class="${K.btn}">${icon('ph-plus')}Add</button>` });
    if (tab === 'previews') body = card('Preview environments for pull requests', [
      UI.field('Create a preview for each pull request', UI.toggle(true), 'Every PR to main gets its own copy at its own address.'),
      UI.field('Address pattern', `<input class="${K.input} font-mono" value="pr-{number}.portal.preview.example">`, 'A wildcard certificate covers all preview addresses.'),
      UI.field('What to copy', UI.segmented([['web', 'Web services only'], ['all', 'All services'], ['pick', 'Choose']], 'web', 'noop'), 'Databases in previews start from a nightly anonymised copy of production.'),
      UI.field('Put to sleep when idle', `<div class="flex items-center gap-3">${UI.toggle(true)}<select class="${K.input} w-40"><option>after 30 minutes</option><option>after 2 hours</option></select></div>`, 'A sleeping preview wakes up on the next visit in a few seconds.'),
      UI.field('Delete after', `<select class="${K.input} w-56"><option>3 days after the PR closes</option><option>when the PR closes</option><option>never</option></select>`),
      UI.field('Protect with a password', UI.toggle(true), 'Stops search engines and strangers from finding previews.'),
      UI.field('Maximum previews at once', `<input class="${K.input} w-24" value="5">`),
    ].join('<div class="border-t border-zinc-100 dark:border-zinc-800"></div>'));
    if (tab === 'settings') body = card('Project settings', [UI.field('Name', `<input class="${K.input}" value="${esc(p.name)}">`), UI.field('Description', `<input class="${K.input}" value="${esc(p.desc)}">`), UI.field('Tags', p.tags.map(t => badge(esc(t))).join(' ')), UI.field('Members with access', `<span class="text-[13px]">Inherited from workspace roles. ${B.ws().members.filter(m => m.scope === 'Everything' || m.scope.includes(p.name)).length} people.</span>`)].join('<div class="border-t border-zinc-100 dark:border-zinc-800"></div>'));
    return `<div class="${K.page}">
      ${pageHeader({ title: esc(p.name), desc: esc(p.desc), actions: `<div class="flex flex-wrap gap-1 rounded-lg border border-zinc-200 p-1 dark:border-zinc-800">${envTabs}<button data-action="toast" data-msg="New environment: copy from production or start empty (demo)." class="${K.btnGhost} h-7">${icon('ph-plus')}</button></div>` })}
      ${isPreview ? verdict('run', `This is a <b>preview environment</b> for pull request #142 "Add dark mode toggle". It sleeps after 30 minutes idle and is deleted 3 days after the PR closes.`, `<a class="${K.btn}" href="#/service/portal-web-pr142">Open preview</a>`) : ''}
      <div class="mb-4 border-b border-zinc-200 dark:border-zinc-800">${tabs(tabItems, tab, k => `#/project/${p.id}?env=${env}&tab=${k}`)}</div>
      ${body}
    </div>`;
  };

  B.views.deployments = function (r) {
    const w = B.ws(), f = r.q.s || 'all';
    const list = w.deployments.filter(d => f === 'all' || d.status === f);
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Deployments', desc: 'Every release of every service. Each deployment keeps a snapshot of its code and settings, so rolling back restores exactly what ran.', actions: `<button data-action="toast" data-msg="Build queue: 1 building on build-01, 0 queued. Concurrency 2 (Settings, Platform)." class="${K.btn}">${icon('ph-queue')}Queue (1)</button>` })}
      <div class="mb-3">${UI.segmented([['all', 'All'], ['building', 'Running'], ['live', 'Live'], ['failed', 'Failed'], ['superseded', 'Superseded'], ['cancelled', 'Cancelled']], f, 'dep-filter')}</div>
      ${card('', table([
        { h: 'Status', v: d => depStatus(d.status) },
        { h: 'Deployment', v: d => `<a class="${K.link} font-mono text-[12px]" href="#/service/${d.svc}/deployments/${d.id}">${d.id}</a>` },
        { h: 'Service', v: d => { const s = B.svc(d.svc); return `<a class="${K.link}" href="#/service/${d.svc}">${esc(s.name)}</a> ${badge(esc(s.env))}`; } },
        { h: 'Change', v: d => `<span class="block max-w-[320px] truncate">${esc(d.msg)}</span><span class="text-[12px] ${K.muted}">${d.commit ? `${icon('ph-git-commit')} <span class="font-mono">${d.commit}</span> ${esc(d.branch)}` : esc(d.via)}</span>` },
        { h: 'Trigger', v: d => `<span class="text-[12px]">${esc(d.via)}</span><div class="text-[12px] ${K.muted}">${esc(d.by)}</div>` },
        { h: 'Started', v: d => `<span class="whitespace-nowrap">${esc(d.started)}</span>` },
        { h: 'Duration', v: d => d.duration || `<span class="${K.muted}">running</span>` },
      ], list, { empty: 'No deployments match.' }), { pad: false })}
    </div>`;
  };

  B.views.templates = function (r) {
    const cat = r.q.c || 'All', cats = ['All', ...new Set(B.ws().templates.map(t => t[1]))];
    const list = B.ws().templates.filter(t => cat === 'All' || t[1] === cat);
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Templates', desc: 'Ready-made services with sensible defaults: backups, health checks, HTTPS and resource limits are set up for you. Smart templates also know their app, for example WordPress gets caching and safe updates.' })}
      <div class="mb-4 flex flex-wrap gap-1.5">${cats.map(c => `<a href="#/templates?c=${encodeURIComponent(c)}" class="rounded-md px-2.5 py-1 text-[13px] font-medium ${c === cat ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900' : 'border border-zinc-200 text-zinc-600 hover:bg-zinc-50 dark:border-zinc-800 dark:text-zinc-300'}">${c}</a>`).join('')}</div>
      <div class="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">${list.map(([n, c, ic]) => `<button data-action="new-service" data-tpl="${esc(n)}" class="${K.card} flex items-start gap-3 p-4 text-left transition hover:border-zinc-400 dark:hover:border-zinc-600"><span class="grid h-9 w-9 place-items-center rounded-md bg-zinc-100 text-lg dark:bg-zinc-800">${icon(ic)}</span><span class="min-w-0"><span class="block font-medium">${esc(n)}</span><span class="text-[12px] ${K.muted}">${esc(c)}</span></span></button>`).join('')}</div>
    </div>`;
  };

  /* ---------- New service wizard ---------- */
  function wizard(step, data = {}) {
    const steps = ['Source', 'Configure', 'Review'];
    const head = `<div class="flex items-center gap-2 border-b border-zinc-200 px-5 py-3 text-[13px] dark:border-zinc-800">${steps.map((s, i) => `<span class="inline-flex items-center gap-1.5 ${i === step ? 'font-semibold' : K.muted}"><span class="grid h-5 w-5 place-items-center rounded-full text-[11px] ${i < step ? 'bg-emerald-500 text-white' : i === step ? 'bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900' : 'bg-zinc-200 dark:bg-zinc-700'}">${i < step ? icon('ph-check') : i + 1}</span>${s}</span>${i < 2 ? icon('ph-caret-right', 'text-zinc-300') : ''}`).join('')}<button data-action="overlay-close" class="${K.btnGhost} ml-auto h-7 w-7 px-0">${icon('ph-x')}</button></div>`;
    let body = '';
    if (step === 0) body = `<div class="grid gap-2 p-5 sm:grid-cols-2">${[['git', 'Git repository', 'GitHub, GitLab, Gitea or any Git URL. Builds on every push.', 'ph-git-branch'], ['image', 'Docker image', 'Any public or private registry image.', 'ph-cube'], ['compose', 'Docker Compose', 'Paste or point to a compose file. Each part becomes a service.', 'ph-stack'], ['template', 'Template', 'WordPress, n8n, Ghost and 20+ more.', 'ph-squares-four'], ['database', 'Database', 'PostgreSQL, MySQL, MariaDB, Redis, MongoDB, ClickHouse.', 'ph-database'], ['import', 'Import from another platform', 'Dokploy, Coolify, CapRover, or a server over SSH.', 'ph-arrow-square-in']].map(([k, t, d, ic]) => `<button data-action="wiz" data-step="1" data-src="${k}" class="flex items-start gap-3 rounded-lg border border-zinc-200 p-3 text-left hover:border-zinc-400 dark:border-zinc-700 dark:hover:border-zinc-500">${icon(ic, 'mt-0.5 text-xl text-zinc-500')}<span><span class="block text-[13px] font-semibold">${t}</span><span class="text-[12px] ${K.muted}">${d}</span></span></button>`).join('')}</div>`;
    if (step === 1) body = `<div class="grid gap-4 p-5 sm:grid-cols-2">
      <div class="sm:col-span-2"><label class="${K.label}">Repository</label><select class="${K.input}"><option>harbourpine/customer-portal</option><option>harbourpine/booking-api</option><option>harbourpine/status</option></select>${UI.hint('Connected through the Harbour & Pine GitHub App. Only repositories you granted are listed.')}</div>
      <div><label class="${K.label}">Branch</label><select class="${K.input}"><option>main</option><option>develop</option></select></div>
      <div><label class="${K.label}">Root directory</label><input class="${K.input} font-mono" value="/"></div>
      <div><label class="${K.label}">How to build</label><select class="${K.input}"><option>Detect automatically (Railpack)</option><option>Dockerfile</option><option>Static files</option></select><p class="mt-1 text-[12px] text-emerald-700 dark:text-emerald-400">${icon('ph-check-circle')} Detected Next.js 16, Node 24, pnpm</p></div>
      <div><label class="${K.label}">Port the app listens on</label><input class="${K.input}" value="3000"></div>
      <div><label class="${K.label}">Project / environment</label><select class="${K.input}"><option>Customer Portal / production</option><option>Internal tools / production</option></select></div>
      <div><label class="${K.label}">Server</label><select class="${K.input}"><option>Choose automatically (edge-01 has most room)</option><option>main-01</option><option>edge-01</option></select></div>
      <div class="sm:col-span-2"><label class="${K.label}">Address</label><input class="${K.input}" placeholder="app.yourdomain.com (optional, a free *.stackstead.example address is used otherwise)"></div>
      <div class="sm:col-span-2"><label class="${K.label}">Environment variables</label><textarea rows="3" class="${K.input} h-auto py-2 font-mono" placeholder="Paste a .env file or KEY=value lines"></textarea></div></div>`;
    if (step === 2) body = `<div class="p-5"><p class="text-[13px]">Here is what will happen. Nothing is created until you press Deploy.</p>
      <ul class="mt-3 space-y-1.5 text-[13px]">${['Clone harbourpine/customer-portal at main', 'Build with Railpack on build-01 (detected Next.js)', 'Run on edge-01 with 1 CPU and 1 GB memory limits', 'Health check GET / every 30 s, roll back automatically if it fails', 'HTTPS for the address, renewed automatically', 'Nightly settings backup (no volumes to back up)', 'Deploy automatically on every push to main', 'Preview environment for each pull request'].map(t => `<li class="flex gap-2">${icon('ph-check', 'mt-0.5 text-emerald-600')}${t}</li>`).join('')}</ul>
      <div id="wiz-run" class="mt-4"></div></div>`;
    const foot = `<div class="flex justify-between gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800">${step > 0 ? `<button data-action="wiz" data-step="${step - 1}" class="${K.btnGhost}">Back</button>` : '<span></span>'}${step === 1 ? `<button data-action="wiz" data-step="2" class="${K.btnPrimary}">Review</button>` : step === 2 ? `<button id="wiz-go" data-action="wiz-deploy" class="${K.btnPrimary}">${icon('ph-rocket-launch')}Deploy</button>` : ''}</div>`;
    UI.modal(head + body + foot, { wide: true });
  }

  Object.assign(B.actions, {
    'new-service'(el) { wizard(el && el.dataset && el.dataset.tpl ? 1 : 0); },
    wiz(el) { wizard(+el.dataset.step); },
    async 'wiz-deploy'() { UI.$('#wiz-go').disabled = true; await UI.runSteps(UI.$('#wiz-run'), ['Cloning repository', 'Building image (cache hit 82%)', 'Starting container on edge-01', 'Health check passed', 'Issuing HTTPS certificate']); UI.$('#wiz-go').outerHTML = `<button data-action="overlay-close" class="${K.btnPrimary}">Done</button>`; UI.toast('New service is live (demo).'); },
    'dep-filter'(el) { B.go('#/deployments?s=' + el.dataset.v); },
    'bulk-all'(el) { UI.$$('.bulk-cb').forEach(c => { c.checked = el.checked; }); B.actions['bulk-one'](); },
    'bulk-one'() { const n = UI.$$('.bulk-cb').filter(c => c.checked).length; const b = UI.$('#bulk'); b.classList.toggle('hidden', !n); b.classList.toggle('flex', !!n); UI.$('#bulk-n').textContent = n; },
    bulk(el) { UI.toast(`${el.dataset.op} ${UI.$('#bulk-n').textContent} service(s) (demo).`, 'run'); },
    noop() {},
  });
})();
