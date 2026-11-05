/* Stackstead demo v2: Servers, server detail, Domains & HTTPS. */
(function () {
  const { esc, K, icon, dot, status, svcStatus, badge, card, table, facts, verdict, pageHeader, tabs, metricPanel, field, toggle, hint, explain, meter, spark } = UI;
  const R = () => B.state.range;

  B.views.servers = function () {
    const w = B.ws(), c = w.control;
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Servers', desc: 'The machines your services run on. Each has a small helper that connects out to the control server, so no ports or SSH passwords need to be shared.', actions: `<button data-action="add-server" class="${K.btnPrimary}">${icon('ph-plus')}Add server</button>` })}
      <div class="${K.card} mb-5 flex flex-wrap items-center gap-4 p-4">
        <span class="grid h-10 w-10 place-items-center rounded-md bg-zinc-900 text-white dark:bg-zinc-100 dark:text-zinc-900">${icon('ph-brain', 'text-xl')}</span>
        <div class="min-w-0 flex-1"><div class="flex flex-wrap items-center gap-2"><p class="font-semibold">${esc(c.name)}</p>${badge('Control server')}${status('ok', 'Healthy')}</div><p class="text-[13px] ${K.muted}">${esc(c.provider)} ${esc(c.region)}, ${esc(c.spec)}. Runs the dashboard, API, assistant and MCP server. Separate from your apps so it can warn you when an app server is down.</p></div>
        <dl class="grid grid-cols-3 gap-4 text-[13px]"><div><dt class="${K.muted}">CPU</dt><dd class="font-medium">${c.cpu}%</dd></div><div><dt class="${K.muted}">Memory</dt><dd class="font-medium">${c.mem}%</dd></div><div><dt class="${K.muted}">Backup</dt><dd class="font-medium">12 min ago</dd></div></dl>
      </div>
      ${card('', table([
        { h: 'Server', v: s => `<a class="${K.link}" href="#/server/${s.id}">${esc(s.name)}</a><div class="text-[12px] ${K.muted}">${esc(s.label)}</div>` },
        { h: 'Status', v: s => status(s.status, s.status === 'ok' ? 'Online' : 'Attention') },
        { h: 'Provider', v: s => `${esc(s.provider)}<div class="text-[12px] ${K.muted}">${esc(s.region)}, ${esc(s.plan)}</div>` },
        { h: 'Size', v: s => `${s.vcpu} vCPU, ${s.ram} GB, ${s.diskGb} GB` },
        { h: 'CPU', cls: 'w-28', v: s => `<div class="tabular-nums">${s.cpu}%</div>${meter(s.cpu)}` },
        { h: 'Memory', cls: 'w-28', v: s => `<div class="tabular-nums">${s.mem}%</div>${meter(s.mem, 85)}` },
        { h: 'Disk', cls: 'w-28', v: s => `<div class="tabular-nums">${s.disk}%</div>${meter(s.disk)}` },
        { h: 'Role', v: s => badge(esc(s.role)) },
        { h: 'IP', v: s => `<span class="font-mono text-[12px]">${esc(s.ip)}</span>` },
      ], w.servers), { pad: false })}
    </div>`;
  };

  B.views.server = function (r) {
    const s = B.server(r.parts[1]);
    if (!s) return `<div class="${K.page}">${UI.empty('ph-hard-drives', 'Server not found', '')}</div>`;
    const tab = r.parts[2] || 'overview';
    const svcs = B.ws().services.filter(x => x.server === s.id);
    const items = [['overview', 'Overview', 'ph-gauge'], ['services', 'Services', 'ph-stack', svcs.length], ['docker', 'Docker', 'ph-cube'], ['proxy', 'Proxy & certificates', 'ph-globe-hemisphere-west'], ['security', 'Security', 'ph-shield'], ['maintenance', 'Maintenance', 'ph-wrench'], ['terminal', 'Terminal', 'ph-terminal-window'], ['settings', 'Settings', 'ph-gear']];
    const vt = s.status === 'warn' ? 'warn' : 'ok';
    const vtext = s.disk >= 80 ? `<b>Running normally, but the disk is ${s.disk}% full</b> and will be full in about 21 days at the current rate. Most of it is build cache. A clean-up is waiting for approval.` : `<b>Healthy.</b> ${s.cpu}% CPU, ${s.mem}% memory and ${s.disk}% disk used. The helper checked in ${esc(s.seen)}.`;
    const body = { overview, services, docker, proxy, security, maintenance, terminal, settings }[tab] || overview;
    return `<div class="${K.page}">
      <div class="mb-4 flex flex-wrap items-start gap-3"><span class="grid h-11 w-11 place-items-center rounded-md border border-zinc-200 bg-white text-2xl dark:border-zinc-700 dark:bg-zinc-800">${icon('ph-hard-drives')}</span>
        <div class="min-w-0 flex-1"><div class="flex flex-wrap items-center gap-2"><h1 class="${K.h1}">${esc(s.name)}</h1>${status(s.status, s.status === 'ok' ? 'Online' : 'Attention')}${badge(esc(s.role))}</div><p class="mt-0.5 text-[13px] ${K.muted}">${esc(s.label)}. ${esc(s.provider)} ${esc(s.plan)} in ${esc(s.region)}</p></div>
        <div class="flex gap-1.5"><a href="#/server/${s.id}/terminal" class="${K.btn}">${icon('ph-terminal-window')}Terminal</a><button data-action="toast" data-msg="Reboot is scheduled for the next maintenance window (Sun 04:00). Services restart automatically (demo)." class="${K.btn}">${icon('ph-power')}Reboot</button></div></div>
      ${facts([['IP address', `<span class="font-mono text-[12px]">${esc(s.ip)}</span>`], ['System', `${esc(s.os)}, Docker ${esc(s.docker)}`], ['Size', `${s.vcpu} vCPU, ${s.ram} GB, ${s.diskGb} GB`], ['Uptime', esc(s.uptime)], ['Load (1, 5, 15 min)', s.load.join(', ')], ['Helper', `v${esc(s.agent)}, ${esc(s.seen)}`]])}
      <div class="mt-4">${verdict(vt, vtext, s.disk >= 80 ? `<button data-action="approval-open" data-id="apr-1" class="${K.btn}">Review clean-up</button>` : '')}</div>
      <div class="mb-5 border-b border-zinc-200 dark:border-zinc-800">${tabs(items, tab, k => `#/server/${s.id}/${k}`)}</div>
      ${body(s, svcs)}
    </div>`;
  };

  function overview(s) {
    const L = B.labels(R()), g = (k, b, a, n, o) => B.series(k + s.id, R(), b, a, n, o);
    return `<div class="mb-3 flex items-center justify-between"><p class="hint text-[13px] ${K.muted}">Hover any chart to see exact values. Data is kept for 30 days on the control server.</p>${UI.ranges(R())}</div>
    <div class="grid gap-4 lg:grid-cols-2">
      ${metricPanel({ title: 'CPU', value: s.cpu + '%', sub: `${s.vcpu} cores`, series: [{ name: 'CPU', values: g('scpu', s.cpu, s.cpu * .35, 10, { max: 100 }) }], labels: L, unit: '%', max: 100, height: 140 })}
      ${metricPanel({ title: 'Memory', value: `${(s.ram * s.mem / 100).toFixed(1)} of ${s.ram} GB`, series: [{ name: 'Used', values: g('smem', s.mem, 4, 3, { max: 100 }) }], labels: L, unit: '%', max: 100, height: 140 })}
      ${metricPanel({ title: 'Disk', value: `${Math.round(s.diskGb * s.disk / 100)} of ${s.diskGb} GB`, sub: s.disk >= 80 ? 'Forecast: full in about 21 days' : 'Forecast: no concern this year', series: [{ name: 'Used', values: g('sdisk', s.disk - 4, 0.3, 0.3, { trend: s.disk >= 80 ? 0.6 : 0.05, max: 100 }) }], labels: L, unit: '%', max: 100, threshold: { value: 85, label: 'alert at 85%' }, height: 140, explainQ: `Why is ${s.name}'s disk growing?` })}
      ${metricPanel({ title: 'Network', value: esc(s.net), series: [{ name: 'In', values: g('snin', 6, 3, 3) }, { name: 'Out', values: g('snout', 22, 12, 8) }], labels: L, unit: ' Mb/s', height: 140 })}
      ${metricPanel({ title: 'Load average', value: s.load[0], sub: `${s.vcpu} cores. Below ${s.vcpu} is comfortable.`, series: [{ name: 'Load', values: g('sload', s.load[0], .6, .5) }], labels: L, height: 140 })}
      ${metricPanel({ title: 'Disk I/O', value: 'read 2.1 / write 4.8 MB/s', series: [{ name: 'Read', values: g('sdr', 2.1, 1, 1.5) }, { name: 'Write', values: g('sdw', 4.8, 2, 2) }], labels: L, unit: ' MB/s', height: 140 })}
    </div>`;
  }
  function services(s, svcs) {
    return card('', table([{ h: 'Service', v: x => `<a class="${K.link}" href="#/${x.kind === 'database' ? 'database' : 'service'}/${x.id}">${esc(x.name)}</a> ${badge(esc(x.env))}` }, { h: 'Project', v: x => esc(B.project(x.project).name) }, { h: 'Status', v: x => svcStatus(x.status) }, { h: 'CPU', v: x => x.cpu + '%' }, { h: 'Memory', v: x => `${x.memMb} / ${x.memLimitMb} MB` }, { h: 'Share of server memory', cls: 'w-40', v: x => meter(x.memMb / (s.ram * 1024) * 100, 30, 50) }], svcs), { pad: false });
  }
  function docker(s, svcs) {
    const ctrs = svcs.flatMap(x => Array.from({ length: x.replicas || 1 }, (_, i) => ({ n: `${x.name}-${i + 1}`, img: x.source ? (x.source.image || `registry.local/${x.name}`) : x.engine, st: x.status, cpu: x.cpu, mem: x.memMb, up: '1 h 22 m' }))).concat([{ n: 'stackstead-helper', img: 'stackstead/helper:0.1.0', st: 'healthy', cpu: 1, mem: 38, up: s.uptime }, { n: 'caddy', img: 'caddy:2.11', st: 'healthy', cpu: 1, mem: 44, up: s.uptime }]);
    return `<div class="mb-4 grid gap-4 md:grid-cols-4">${[['Containers', ctrs.length + ' running'], ['Images', '23, 9 unused (3.4 GB)'], ['Volumes', `${svcs.reduce((a, x) => a + (x.volumes || []).length, 0) + svcs.filter(x => x.kind === 'database').length} in use`], ['Build cache', s.id === 'edge-01' ? '11.2 GB' : '1.4 GB']].map(([k, v]) => `<div class="${K.card} p-3.5"><div class="text-[12px] ${K.muted}">${k}</div><div class="mt-0.5 font-semibold">${v}</div></div>`).join('')}</div>
    ${card('Containers', table([{ h: 'Name', v: c => `<span class="font-mono text-[12px]">${esc(c.n)}</span>` }, { h: 'Image', v: c => `<span class="font-mono text-[12px] ${K.muted}">${esc(c.img)}</span>` }, { h: 'State', v: c => svcStatus(c.st) }, { h: 'CPU', v: c => c.cpu + '%' }, { h: 'Memory', v: c => c.mem + ' MB' }, { h: 'Up', v: c => esc(c.up) }, { h: '', cls: 'text-right', v: c => `<button data-action="toast" data-msg="Logs, restart, inspect and file browser for ${esc(c.n)} (demo)." class="${K.btnGhost} h-7">${icon('ph-dots-three')}</button>` }], ctrs, { dense: true }), { pad: false, hint: 'Raw Docker view for experts. Day to day, manage services from their own pages.' })}`;
  }
  function proxy(s) {
    const doms = B.ws().domains.filter(d => B.svc(d.svc) && B.svc(d.svc).server === s.id);
    return `${facts([['Proxy', 'Caddy 2.11, embedded'], ['Status', status('ok', 'Running')], ['Routes', doms.length], ['Certificates', `${doms.filter(d => d.expires).length} valid`], ['Next renewal', 'In 23 days (auto)'], ['HTTP/3', 'On']])}
    <div class="mt-5">${card('Routes', table([{ h: 'Address', v: d => `<span class="font-mono text-[12px]">${esc(d.host)}</span>` }, { h: 'Goes to', v: d => `<span class="font-mono text-[12px]">${esc(B.svc(d.svc).name)}:${B.svc(d.svc).port}</span>` }, { h: 'Certificate', v: d => d.expires ? `${esc(d.cert)}, ${d.expires} days left` : status('idle', 'Waiting for DNS') }, { h: 'Redirect', v: d => d.redirect ? esc(d.redirect) : '' }], doms), { pad: false, actions: `<button data-action="toast" data-msg="Shows the generated Caddy configuration, read-only, with an 'advanced overrides' file (demo)." class="${K.btn}">${icon('ph-file-code')}View config</button>` })}</div>`;
  }
  function security(s) {
    const sep = '<div class="border-t border-zinc-100 dark:border-zinc-800"></div>';
    return `<div class="grid gap-5 xl:grid-cols-2">
      ${card('Firewall', `${table([{ h: 'Port', v: f => `<span class="font-mono">${f[0]}</span>` }, { h: 'Allows', v: f => f[1] }, { h: 'From', v: f => f[2] }, { h: 'Why', v: f => `<span class="text-[12px] ${K.muted}">${f[3]}</span>` }], [['22', 'SSH', 'Your IPs only (2)', 'Emergency access'], ['80', 'HTTP', 'Anywhere', 'Redirects to HTTPS, certificate checks'], ['443', 'HTTPS', 'Anywhere', 'Your websites and APIs']])}${hint('Everything else is closed. The helper connects out to the control server, so no extra port is opened for it.')}`, { actions: `<button data-action="toast" data-msg="Add firewall rule (demo)." class="${K.btn}">${icon('ph-plus')}Add rule</button>` })}
      ${card('SSH and logins', [field('Password logins', toggle(false), 'Off: only SSH keys can log in.'), field('Root login', toggle(false)), field('Block repeated failed logins', toggle(true), '312 addresses blocked in the last 7 days.'), field('Authorised keys', `<span class="text-[13px]">2 keys: kingsley@laptop, adaeze@workstation</span>`)].join(sep))}
      ${card('System updates', `${table([{ h: 'Package', v: p => `<span class="font-mono text-[12px]">${p[0]}</span>` }, { h: 'Update', v: p => `<span class="font-mono text-[12px]">${p[1]}</span>` }, { h: 'Type', v: p => p[2] === 'Security' ? status('warn', 'Security') : badge(p[2]) }], [['openssl', '3.0.13-0ubuntu3.6', 'Security'], ['linux-image-generic', '6.8.0-88', 'Security'], ['curl', '8.5.0-2ubuntu10.7', 'Regular']])}${hint('Security updates install automatically every night. Updates that need a reboot wait for the maintenance window.')}`, { actions: `<button data-action="toast" data-msg="Installing 3 updates. No reboot needed for 2 of them (demo)." class="${K.btn}">Install now</button>` })}
      ${card('Maintenance window', [field('When', `<select class="${K.input} w-60"><option>Sundays 04:00 to 05:00 (WAT)</option><option>Daily 03:00 to 04:00</option></select>`, 'Reboots and risky maintenance only happen in this window.'), field('Pending reboot', status('warn', 'Yes, kernel update')), field('Notify before', toggle(true), '24 hours before, by email')].join(sep))}
    </div>`;
  }
  function maintenance(s) {
    return `<div class="grid gap-5 xl:grid-cols-2">
      ${card('Automatic clean-up', [field('Remove unused images', toggle(true), 'Keeps the 5 most recent per service for rollback.'), field('Clear build cache older than', `<select class="${K.input} w-40"><option>7 days</option><option>30 days</option></select>`), field('Trim logs older than', `<select class="${K.input} w-40"><option>14 days</option><option>30 days</option></select>`), field('Run', `<select class="${K.input} w-60"><option>Daily at 03:30</option><option>When disk is over 80%</option></select>`), field('Last run', s.id === 'edge-01' ? status('warn', 'Skipped: build cache rule was off') : status('ok', 'Today 03:30, freed 1.2 GB'))].join('<div class="border-t border-zinc-100 dark:border-zinc-800"></div>'))}
      ${card('Disk usage breakdown', `<div class="space-y-3 text-[13px]">${[['Volumes (your data)', 38.4], ['Images', 24.1], ['Build cache', s.id === 'edge-01' ? 11.2 : 1.4], ['Databases', 9.6], ['Logs', 3.1], ['System', 12.0]].map(([k, v]) => `<div><div class="mb-1 flex justify-between"><span>${k}</span><span class="tabular-nums ${K.muted}">${v} GB</span></div>${meter(v / s.diskGb * 100 * 3, 200, 300)}</div>`).join('')}</div>`, { actions: explain(`What is using disk on ${s.name}?`) })}
    </div>`;
  }
  function terminal(s) {
    return `${verdict('warn', `<b>Server shell.</b> This is root access to ${esc(s.name)} itself, not to a single app. It is limited to owners, every command is recorded in Activity, and the assistant warns before dangerous commands.`)}
      <div class="overflow-hidden rounded-lg border border-zinc-800 bg-zinc-950"><pre class="h-[380px] p-3 font-mono text-[12.5px] leading-6 text-zinc-300"><span class="text-zinc-500">Connected to ${esc(s.name)} (${esc(s.ip)}) through the helper. No SSH port needed.</span>
<span class="text-emerald-400">root@${esc(s.name)}:~#</span> uptime
 ${new Date().toLocaleTimeString([], { hour12: false })} up ${esc(s.uptime)},  load average: ${s.load.join(', ')}
<span class="text-emerald-400">root@${esc(s.name)}:~#</span> df -h /
Filesystem      Size  Used Avail Use% Mounted on
/dev/vda1       ${s.diskGb}G  ${Math.round(s.diskGb * s.disk / 100)}G   ${Math.round(s.diskGb * (100 - s.disk) / 100)}G  ${s.disk}% /
<span class="text-emerald-400">root@${esc(s.name)}:~#</span> <span class="animate-pulse">▌</span></pre></div>`;
  }
  function settings(s) {
    const sep = '<div class="border-t border-zinc-100 dark:border-zinc-800"></div>';
    return `<div class="space-y-5">${card('General', [field('Name', `<input class="${K.input}" value="${esc(s.name)}">`), field('Label', `<input class="${K.input}" value="${esc(s.label)}">`), field('Role', UI.segmented([['Apps', 'Runs apps'], ['Builds', 'Builds only'], ['Both', 'Both']], s.role === 'Builds' ? 'Builds' : 'Apps', 'noop'), 'A builds-only server keeps heavy builds away from live apps.'), field('Concurrent builds', `<input class="${K.input} w-20" value="2">`), field('Wildcard domain', `<input class="${K.input}" value="*.${esc(s.name)}.stackstead.example">`, 'Free addresses for new services on this server.')].join(sep))}
      ${card('Connection', [field('Helper', `${status('ok', 'Connected')} <span class="text-[12px] ${K.muted}">v${esc(s.agent)}, outbound TLS to control-01, last check-in ${esc(s.seen)}</span>`), field('Update helper', `<button data-action="toast" data-msg="Helper is up to date (demo)." class="${K.btn}">Check for update</button>`), field('Re-install command', `<button data-action="add-server" class="${K.btn}">Show</button>`)].join(sep))}
      <section class="rounded-lg border border-rose-200 dark:border-rose-900/60"><div class="flex flex-wrap items-center justify-between gap-3 px-4 py-3"><div><p class="text-[13px] font-medium text-rose-700 dark:text-rose-400">Remove server</p><p class="text-[12px] ${K.muted}">Move its ${B.ws().services.filter(x => x.server === s.id).length} services to another server first. The server itself is not deleted at the provider.</p></div><button data-action="toast" data-msg="Move services away first (demo)." class="${K.btnDanger}">Remove</button></div></section></div>`;
  }

  B.views.domains = function () {
    const d = B.ws().domains;
    return `<div class="${K.page}">
      ${pageHeader({ title: 'Domains & HTTPS', desc: 'Every address that reaches your services. Certificates are issued and renewed automatically; this page tells you when DNS needs your help.', actions: `<button data-action="toast" data-msg="Connect Cloudflare, Route 53, Porkbun or others under Settings, DNS providers, and records are created for you." class="${K.btn}">${icon('ph-plugs')}Connect DNS provider</button><button data-action="toast" data-msg="Add domain: pick a service, enter the address, get the exact DNS record (demo)." class="${K.btnPrimary}">${icon('ph-plus')}Add domain</button>` })}
      ${facts([['Domains', d.length], ['DNS correct', `${d.filter(x => x.dns === 'ok').length} / ${d.length}`], ['Certificates valid', d.filter(x => x.expires).length], ['Renewing soonest', `${Math.min(...d.filter(x => x.expires).map(x => x.expires))} days (auto)`]])}
      <div class="mt-5">${card('', table([
        { h: 'Address', v: x => `<span class="font-mono text-[12px]">${esc(x.host)}</span>` },
        { h: 'Service', v: x => `<a class="${K.link}" href="#/service/${x.svc}">${esc(B.svc(x.svc).name)}</a>` },
        { h: 'DNS', v: x => x.dns === 'ok' ? status('ok', 'Points here') : status('err', 'Points elsewhere') },
        { h: 'Certificate', v: x => x.expires ? `${esc(x.cert)}<div class="text-[12px] ${K.muted}">renews automatically, ${x.expires} days left</div>` : status('idle', 'Waiting for DNS') },
        { h: 'Redirect', v: x => x.redirect ? `<span class="text-[12px]">${esc(x.redirect)}</span>` : '' },
        { h: '', cls: 'text-right', v: x => x.dns !== 'ok' ? `<button data-action="dns-help" data-host="${esc(x.host)}" class="${K.btn}">Fix DNS</button>` : '' },
      ], d), { pad: false })}</div>
    </div>`;
  };

  Object.assign(B.actions, {
    'add-server'() {
      const cmd = 'curl -fsSL https://control.harbourpine.example/install | sudo sh -s -- --join hp-7KQ2-M4XP';
      UI.modal(`${UI.overlayHead('Add a server', 'Any Ubuntu or Debian server works, from any provider or your own hardware.')}
        <div class="space-y-5 p-5">
          <div><p class="text-[13px] font-medium">Option 1: connect a server you already have</p><p class="hint text-[12px] ${K.muted}">Log in as root and paste this. It installs Docker (if missing) and the helper, then the server appears here by itself.</p>
            <div class="relative mt-2"><pre class="scroll-thin overflow-x-auto rounded-md bg-zinc-950 p-3 pr-16 font-mono text-[12px] text-zinc-200">${esc(cmd)}</pre><button data-action="copy" data-text="${esc(cmd)}" class="absolute right-2 top-2 rounded bg-zinc-800 px-2 py-1 text-[11px] text-zinc-200">${icon('ph-copy')} Copy</button></div>
            <div class="mt-2 flex items-center gap-2 text-[13px] ${K.muted}">${icon('ph-circle-notch', 'animate-spin text-accent-500')}Waiting for the server to call in. The join code expires in 1 hour.</div></div>
          <div class="border-t border-zinc-100 pt-5 dark:border-zinc-800"><p class="text-[13px] font-medium">Option 2: create a new server with your provider account</p><p class="hint text-[12px] ${K.muted}">Uses the provider API key you added in Settings. The server is created in your account and billed by the provider.</p>
            <div class="mt-2 grid gap-2 sm:grid-cols-3"><select class="${K.input}"><option>Hetzner Cloud</option><option>DigitalOcean</option><option>Vultr</option></select><select class="${K.input}"><option>Falkenstein</option><option>Helsinki</option><option>Ashburn</option></select><select class="${K.input}"><option>CPX21: 3 vCPU, 4 GB</option><option>CPX31: 4 vCPU, 8 GB</option><option>CPX41: 8 vCPU, 16 GB</option></select></div></div>
        </div>
        <div class="flex justify-end gap-2 border-t border-zinc-200 px-5 py-3 dark:border-zinc-800"><button data-action="overlay-close" class="${K.btnGhost}">Close</button><button data-action="toast" data-msg="Creating server at Hetzner... ready in about 90 seconds (demo)." class="${K.btnPrimary}">Create server</button></div>`, { wide: true });
    },
  });
})();
