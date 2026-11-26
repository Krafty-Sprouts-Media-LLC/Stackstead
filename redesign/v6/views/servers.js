// Servers: the list, one server's page, the control server, and adding one.

BIND.scpu = (id) => Math.round(srvOf(id).cpu) + '%'
BIND.snet = (id) => srvOf(id).net.toFixed(1) + ' <small>MB/s</small>'
BIND.smem = (id) => { const s = srvOf(id); return fmtMb(usedMb(s)) }

VIEWS.servers = () => `
	<header class="row-flex" style="justify-content:space-between;align-items:flex-end">
		<div><h1 class="h1">Servers</h1><p class="lead">The control server runs Stackstead; your apps run on the others.</p></div>
		<a class="btn primary" href="#/new/server">${ic('plus')}Add a server</a>
	</header>
	<div class="lines" style="margin-top:22px">
		${S.servers.map((s) => `<a class="line" href="#/server/${s.id}">
			${s.role === 'control' ? `<span class="logo" style="width:34px;height:34px">${LOGO}</span>` : `<span class="mono-tile" style="--h:220">${ic('server', 'sm')}</span>`}
			<span style="flex:1;min-width:0"><span class="row-flex" style="gap:10px"><b>${s.name}</b>${srvUnreachable(s) ? stateHTML({ tone: 'bad', word: 'Running, but visitors cannot reach it' }) : stateHTML({ tone: s.status, word: s.status === 'warn' ? 'Disk ' + diskPct(s) + '% full' : 'Healthy' })}</span>
				<span class="small muted">${s.role === 'control' ? 'Control server, Stackstead ' + esc(s.version) : plural(appsOn(s.id).length, 'app')}, ${s.provider} ${s.plan}, ${s.region}, ${s.vcpu} vCPU, ${fmtMb(s.ramMb)}</span></span>
			<span class="hide-s" style="width:120px"><span class="small muted">CPU <b data-b="scpu:${s.id}" style="color:var(--ink)">${BIND.scpu(s.id)}</b></span></span>
			<span class="hide-s" style="width:150px"><span class="small muted">Memory</span>${meter(memPct(s))}</span>
			<span class="hide-s" style="width:150px"><span class="small muted">Disk</span>${meter(diskPct(s))}</span>
			${ic('right', 'muted')}
		</a>`).join('')}
	</div>`

/** The sample server whose ports 80 and 443 cannot be reached from outside. */
function srvUnreachable(s) { return s.id === 'apps-02' }
/** The problem row under apps-02's head: visitors cannot reach it. */
function reachProblem(s) {
	return `<div class="prob">${ic('alert', 'bad-t')}<div style="min-width:0">
		<p class="t">Visitors cannot reach ${esc(s.name)} on ports 80 and 443</p>
		<p class="c">Likely cause: the provider’s firewall. 1. Your provider’s firewall: allow incoming TCP 80 and 443 (and UDP 443). 2. The server’s own firewall: Stackstead opens ufw by itself; another firewall needs 80 and 443 allowed. 3. Stackstead’s web proxy: restart it.</p></div>
		<div class="acts"><button class="btn primary sm" data-act="restartProxy">${ic('refresh')}Restart it</button><button class="btn ghost sm ai" data-act="ask" data-a="Why can visitors not reach ${esc(s.name)}?">${ic('sparkle')}Ask why</button></div>
	</div>`
}
const SRV_TABS =[['overview', 'Overview'], ['terminal', 'Terminal'], ['settings', 'Settings']]
VIEWS.server = (r) => {
	const s = srvOf(r.id)
	if (!s) return VIEWS.notfound()
	const tab = SRV_TABS.some((t) => t[0] === r.tab) ? r.tab : 'overview'
	const isCtl = s.role === 'control'
		const noReach = srvUnreachable(s)
	const parts = [
		['Helper', 'ok', isCtl ? 'Stackstead ' + s.version : 'Connected, ' + s.latency + ' ms'],
		['Docker', 'ok', '28.1'],
		['Proxy', noReach ? 'bad' : 'ok', noReach ? 'Visitors cannot reach ports 80 and 443' : 'Answers from outside'],
		['Firewall', 'ok', 'ufw: 22, 80 and 443 open'],
		['Updates', 'ok', 'Installed last night'],
	]
	const body = tab === 'terminal' ? srvTerminal(s) : tab === 'settings' ? settingsPane(isCtl ? 'control' : 'server', s, 'server/' + s.id + '/settings', r.sub) : isCtl ? ctlOverview(s) : srvOverview(s)
	return `
	<header class="app-head">
		<div class="app-id">${isCtl ? `<span class="logo" style="width:46px;height:46px;border-radius:13px">${LOGO}</span>` : `<span class="mono-tile lg" style="--h:220">${ic('server')}</span>`}<div>
			<h1 class="h1">${s.name} ${srvUnreachable(s) ? stateHTML({ tone: 'bad', word: 'Running, but visitors cannot reach it' }) : stateHTML({ tone: s.status, word: s.status === 'warn' ? 'Running, disk ' + diskPct(s) + '% full' : 'Healthy' })}</h1>
			<p class="app-meta"><span>${isCtl ? 'Control server' : plural(appsOn(s.id).length, 'app')}</span><span>${s.provider} ${s.plan}, ${s.region}</span><span>${s.vcpu} vCPU, ${fmtMb(s.ramMb)}, ${s.diskGb} GB, ${s.arch}</span><button class="mono" data-act="copy" data-what="Address" data-a="${s.ip}">${s.ip} ${ic('copy', 'sm')}</button></p>
		</div></div>
		<div class="row-flex" style="gap:8px">
			<button class="btn ghost ai" data-act="ask" data-a="${isCtl ? 'Is the control server healthy?' : 'What fills the disk on ' + s.name + '?'}">${ic('sparkle')}<span class="lbl-s">Ask</span></button>
			<a class="btn" href="#/server/${s.id}/terminal">${ic('terminal')}Terminal</a>
		</div>
	</header>
	<p class="row-flex small" style="margin-top:14px;gap:6px 18px">${parts.map(([n, t, w]) => `<span class="row-flex" style="gap:6px;flex-wrap:nowrap">${dotFor(t)}<b style="font-weight:500">${n}</b><span class="muted">${w}</span></span>`).join('')}</p>
	${!isCtl && tab === 'overview' ? S.problems.filter((p) => p.server === s.id).map(problemHTML).join('') : ''}
	${!isCtl && tab === 'overview' && noReach ? reachProblem(s) : ''}
	<nav class="tabs">${SRV_TABS.map(([k, l]) => `<a href="#/server/${s.id}${k === 'overview' ? '' : '/' + k}" class="${tab === k ? 'on' : ''}">${l}</a>`).join('')}</nav>
	<div class="tab-body">${body}</div>`
}
ACT.srvChart = (k) => { S.ui.srvChart = k; render() }
ACT.restartProxy = () => toast('Restarting the web proxy', 'Certificates are kept. Back in a few seconds.', 'brand')
ACT.endSrvTerm = (key) => { const T = term(key); T.lines = [{ t: 'The session ended. Open a new one.', c: 't' }]; T.ended = true; render() }
ACT.hostApp = (id) => { S.ui.openHostApp = S.ui.openHostApp === id ? null : id; render() }
function srvFigs(s) {
	const fullIn = s.id === 'apps-01' ? (S.fixed['p-disk'] ? 'about 9 weeks' : 'about 21 days') : 'months'
	return `<div class="figs">
		<div class="fig"><p class="lbl">CPU <span class="muted">of ${s.vcpu}</span></p><p class="v num" data-b="scpu:${s.id}">${BIND.scpu(s.id)}</p></div>
		<div class="fig"><p class="lbl">Memory in use ${hint('What its parts use right now. Set aside for them: ' + fmtMb(reservedMb(s)) + ', so ' + fmtMb(freeMb(s)) + ' is free for new apps.')}</p><p class="v num" data-b="smem:${s.id}">${BIND.smem(s.id)}</p><p class="n">of ${fmtMb(s.ramMb)}; ${fmtMb(freeMb(s))} free to set aside</p></div>
		<div class="fig"><p class="lbl">Disk</p><p class="v num">${diskPct(s)}<small>%</small></p><p class="n ${diskPct(s) >= 80 ? 'warn-t' : ''}">${fmtGb(s.diskUsed)} of ${s.diskGb} GB, full in ${fullIn}</p></div>
		<div class="fig"><p class="lbl">Network</p><p class="v num" data-b="snet:${s.id}">${BIND.snet(s.id)}</p></div>
	</div>`
}
function srvOverview(s) {
	const apps = appsOn(s.id).slice().sort((x, y) => appLimit(y) - appLimit(x))
	const k = S.ui.srvChart
	const get = k === 'cpu' ? () => history('scpu' + s.id, s.cpu, 3, 'live') : k === 'mem' ? () => history('smem' + s.id, memPct(s), 1, 'live') : () => history('snet' + s.id, s.net, 0.6, 'live')
	const disk = s.id === 'apps-01' ? [['Apps’ data', 61, 'var(--brand)'], ['Images kept for rolling back', 22, 'hsl(222 50% 70%)'], ['Logs', 6, 'var(--ink-3)'], ['Old images nothing uses', s.oldImagesGb, 'var(--warn)'], ['What Dokploy left', 11.6, 'var(--line-2)'], ['System', s.diskUsed - 61 - 22 - 6 - s.oldImagesGb - 11.6, 'var(--fill-2)']] : [['Apps’ data', s.diskUsed * 0.6, 'var(--brand)'], ['Images kept for rolling back', s.diskUsed * 0.2, 'hsl(222 50% 70%)'], ['Old images nothing uses', s.oldImagesGb, 'var(--warn)'], ['System', s.diskUsed * 0.2 - s.oldImagesGb, 'var(--fill-2)']]
	return `<div class="cols"><div style="min-width:0">
		${srvFigs(s)}
		<div style="margin-top:18px"><div class="row-flex" style="justify-content:flex-end;margin-bottom:6px">${segHTML('srvChart', [['cpu', 'CPU'], ['mem', 'Memory'], ['net', 'Network']], k, 'sm')}</div>
			${chart('srv-' + s.id + k, get, { h: 74, axis: rangeAxis('live'), fmt: (v) => (k === 'net' ? v.toFixed(1) + ' MB/s' : Math.round(v) + '%'), at: rangeAt('live') })}</div>

		<section class="sec"><div class="sec-h"><h2 class="h2">What runs here <span class="sub num">${apps.length}</span> ${hint('Each app with what its parts use now, against the memory set aside for it. Open one to see its parts or move it; a server it does not fit on is not offered.')}</h2></div>
			<div class="lines">${apps.map((a) => {
				const open = S.ui.openHostApp === a.id
				return `<div><button class="line hit" style="width:calc(100% + 24px);text-align:left" data-act="hostApp" data-a="${a.id}" aria-expanded="${open}">${monoTile(a, 'sm')}
					<span style="flex:1;min-width:0"><b>${esc(a.name)}</b> <span class="small muted">${plural(a.parts.length, 'part')}</span>${srvUnreachable(s) ? ' <span class="small bad-t">Running, but visitors cannot reach it</span>' : ''}</span>
					<span class="hide-s small muted num" style="width:130px;text-align:right">${fmtMb(appMem(a))} of ${fmtMb(appLimit(a))}</span>
					<span class="hide-s" style="width:120px">${meter((appLimit(a) / s.ramMb) * 100, 'brand')}</span>
					<span class="small num" style="width:40px;text-align:right">${Math.round((appLimit(a) / s.ramMb) * 100)}%</span>
					${ic(open ? 'down' : 'right', 'muted')}</button>
					${open ? `<div style="padding:4px 0 14px 40px">${a.parts.filter((p) => !p.external).map((p) => `<div class="row-flex small" style="padding:5px 0;flex-wrap:nowrap">${ic(partIcon(p), 'sm muted')}<span style="flex:1">${esc(p.name)}</span><span class="muted num">${fmtMb(p.mem)} of ${fmtMb(partMem(p))}</span></div>`).join('')}
						<div class="row-flex" style="margin-top:8px;gap:6px"><a class="btn sm" href="#/app/${a.id}">Open</a><a class="btn sm ghost" href="#/app/${a.id}/logs">${ic('logs')}Logs</a>
						${hosts().filter((h) => h.id !== s.id).map((h) => freeMb(h) >= appLimit(a) ? `<button class="btn sm ghost" data-act="moveApp" data-a="${a.id}|${h.id}">${ic('arrow')}Move to ${h.name}</button>` : `<span class="small muted" style="margin-left:6px">Not ${h.name}: needs ${fmtMb(appLimit(a))}, has ${fmtMb(freeMb(h))}</span>`).join('')}</div></div>` : ''}
				</div>`
			}).join('') || `<p class="empty">Nothing runs here yet. <button class="link" data-act="addTo" data-a="${s.id}">Add its first app</button></p>`}</div>
			<p class="small muted" style="margin-top:8px">${fmtMb(reservedMb(s) - s.sysMb)} set aside for apps, ${fmtMb(s.sysMb)} for the system, ${fmtMb(freeMb(s))} free. Every part has a limit, so one app cannot starve the rest.</p>
		</section>

		<section class="sec"><div class="sec-h"><h2 class="h2">What fills the disk</h2>${s.oldImagesGb ? `<button class="btn sm" data-act="cleanDisk" data-a="${s.id}">${ic('broom')}Clear ${s.oldImagesGb} GB</button>` : ''}</div>
			<div style="display:flex;height:14px;border-radius:7px;overflow:hidden;background:var(--fill);gap:2px">${disk.filter((d) => d[1] > 0).map(([n, g, c]) => `<i style="flex:0 0 ${(g / s.diskGb) * 100}%;background:${c}" data-tip="${esc(n)}: ${fmtGb(g)}"></i>`).join('')}</div>
			<div class="row-flex small" style="margin-top:10px;gap:6px 18px">${disk.filter((d) => d[1] > 0).map(([n, g, c]) => `<span class="row-flex" style="gap:6px;flex-wrap:nowrap"><i style="width:9px;height:9px;border-radius:3px;background:${c};display:inline-block"></i>${esc(n)} <span class="muted num">${fmtGb(g)}</span></span>`).join('')}</div>
			<p class="small muted" style="margin-top:8px">The clean-up never touches data, volumes or the images kept for rolling back. What Dokploy left is not Stackstead’s to delete.</p>
		</section>
	</div>
	<aside class="side-col">
		<div class="blk"><p class="lbl">Provider</p><p class="val">${s.provider} ${s.plan}, ${s.region}</p><p class="note">Joined ${when(s.since)}</p></div>
		<div class="blk"><p class="lbl">System</p><p class="val">${s.os}, ${s.arch}</p><p class="note">Security updates install by themselves at 03:00 your time</p></div>
		<div class="blk"><p class="lbl">Security</p><p class="val">Firewall on, SSH keys only</p><a class="link small" href="#/server/${s.id}/settings/security">Change</a></div>
		<div class="blk"><p class="lbl">Builds</p><p class="val">${sVal('server', s, SETTINGS.server[3].lines[0]) ? 'Run here, ' + fmtMb(s.buildMb) + ' each' : 'Run on apps-01'}</p><p class="note">${s.vcpu === 1 ? 'One CPU: building here would starve its apps' : 'At most ' + Math.min(2, s.vcpu) + ' at a time'}</p><a class="link small" href="#/server/${s.id}/settings/builds">Change</a></div>
		<div class="blk"><p class="lbl">Backups</p><p class="val">The server itself needs none</p><p class="note">Its apps’ databases and folders are backed up to R2 every night</p></div>
	</aside></div>`
}
function ctlOverview(s) {
	return `<div class="cols"><div style="min-width:0">
		${srvFigs(s)}
		<section class="sec"><h2 class="h2">Stackstead</h2>
			${S.updating ? `<p style="margin-top:8px">Updating to ${esc(s.latest)}, ${Math.round(S.updating)}%</p><div style="margin-top:8px;max-width:420px">${meter(S.updating, 'brand')}</div><p class="small muted" style="margin-top:6px">Apps keep running; the dashboard reconnects by itself.</p>`
				: s.version !== s.latest ? `<div class="sugg" style="margin-top:10px">${ic('refresh')}<div class="w"><b>${esc(s.latest)} is ready</b><span>You run ${esc(s.version)}. About a minute; apps keep running.</span></div><button class="btn ghost sm ai" data-act="ask" data-a="Should I update Stackstead now?">${ic('sparkle')}What changes?</button><button class="btn brand sm" data-act="updateNow">Update now</button></div>` : `<p style="margin-top:8px">${ic('okc', 'ok-t')} Up to date, ${esc(s.version)}</p>`}
			<div class="lines" style="margin-top:16px">
				<div class="kv"><span>Its database</span><span>PostgreSQL 18, 1.4 GB</span></div>
				<div class="kv"><span>Its own backup</span><span>Last night at 03:30 your time, to R2</span></div>
				<div class="kv"><span>Address</span><span class="mono">control.kraftysprouts.app</span></div>
			</div>
		</section>
		<section class="sec"><h2 class="h2">Servers it talks to</h2>
			<div class="lines">${hosts().map((h) => `<a class="line" href="#/server/${h.id}">${dotFor(h.status)}<b style="flex:1">${h.name}</b><span class="small muted">${h.latency} ms, helper ${esc(s.version)}</span>${ic('right', 'muted')}</a>`).join('')}</div>
		</section>
	</div>
	<aside class="side-col">
		<div class="blk"><p class="lbl">Provider</p><p class="val">${s.provider} ${s.plan}, ${s.region}</p></div>
		<div class="blk"><p class="lbl">Runs only Stackstead</p><p class="note">No apps run here, so a busy app can never slow the dashboard.</p></div>
	</aside></div>`
}
function srvTerminal(s) {
	const key = 'srv/' + s.id, T = term(key)
	if (!T.lines.length) T.lines.push({ c: 't', t: 'A shell on ' + s.name + ' as the stackstead user. Type help.' })
	afterRender.push(() => { const el = $('#term-in'); if (el) { el.focus({ preventScroll: true }); const b = $('#termbox'); b.scrollTop = b.scrollHeight } })
	const bar = T.ended ? '<div class="row-flex small muted" style="padding:0 0 8px">○ Session ended</div>' : '<div class="row-flex small" style="justify-content:space-between;gap:10px;padding:0 0 8px;color:var(--term-ink)"><span><span class="g">●</span> Connected · closes after 15 minutes without input</span><button class="btn ghost xs" style="color:var(--term-ink)" data-act="endSrvTerm" data-a="' + key + '">End</button></div>'
	return `<div class="sugg" style="background:var(--warn-soft);margin-bottom:12px"><div class="w"><span style="color:var(--ink)">⚠ This is the server itself, under every app on it. What you do here goes around Stackstead, and nothing undoes it. Owners only.</span></div></div><div class="term term-box" id="termbox" data-act="focusTerm">${bar}${T.lines.map((l) => `<div class="${l.c || ''}" style="white-space:pre-wrap">${esc(l.t)}</div>`).join('')}<div style="display:flex"><span class="g" style="white-space:pre">stackstead@${s.name}:~$ </span><input id="term-in" data-enter="srvterm" data-key="${key}" autocomplete="off" spellcheck="false" aria-label="Command"></div></div>
		<p class="small muted" style="margin-top:8px">Everything typed here is written to Activity.</p>`
}
ENTER.srvterm = (v, el) => {
	const key = el.dataset.key, s = srvOf(key.split('/')[1]), T = term(key)
	T.lines.push({ t: 'stackstead@' + s.name + ':~$ ' + v })
	if (v.trim()) { T.hist.push(v); T.hi = T.hist.length }
	const c = v.trim()
	const out = {
		help: 'uptime, df -h, free -m, docker ps, clear',
		uptime: ' up 17 days,  load average: 0.84, 0.77, 0.71',
		'df -h': 'Filesystem  Size  Used Avail Use% Mounted on\n/dev/sda1   ' + s.diskGb + 'G  ' + Math.round(s.diskUsed) + 'G  ' + Math.round(s.diskGb - s.diskUsed) + 'G  ' + diskPct(s) + '% /',
		'free -m': '       total   used   free\nMem:   ' + s.ramMb + '  ' + Math.round(usedMb(s)) + '  ' + Math.round(s.ramMb - usedMb(s)),
		'docker ps': appsOn(s.id).flatMap((a) => a.parts.filter((p) => !p.external).map((p) => a.id + '-' + p.id + '-1   Up 2 hours')).join('\n') || 'No containers',
	}[c]
	if (c === 'clear') T.lines = []
	else if (c) T.lines.push(out !== undefined ? { t: out } : { t: c.split(' ')[0] + ': not in the demo (try help)', c: 'w' })
	render()
}

// ================================================================ add a server
function resetJoin() { S.join = { phase: 'name', name: 'apps-03', role: 'apps', t0: Date.now(), shown: 0 } }
resetJoin()
const JOIN_STEPS = [
	['It called in', 'From 203.0.113.91, 3 seconds after the command ran'],
	['What it is', 'Ubuntu 24.04, 2 vCPU, 4 GB, 80 GB, x86. Hetzner CPX21 in Nuremberg'],
	['System brought up to date', '38 packages, 12 of them security fixes'],
	['Docker and the proxy', 'Docker 28.1 and Stackstead’s proxy installed'],
	['Checked from outside', 'Answers on 80 and 443; SSH only with keys'],
]
INPUT.joinName = (v) => { S.join.name = v.trim().toLowerCase().replace(/[^a-z0-9-]/g, '-') || 'apps-03'; const c = $('#joincmd'); if (c) c.textContent = joinCmd() }
ACT.joinRole = (r) => { S.join.role = r; render() }
const joinCmd = () => 'curl -fsSL https://control.kraftysprouts.app/join/K7QD-M2XA-91RF | sudo sh -s ' + S.join.name
ACT.joinCopy = () => {
	copy(joinCmd(), 'Command')
	if (S.join.phase !== 'name') return
	S.join.phase = 'wait'; S.join.t0 = Date.now()
	render()
	setTimeout(() => { if (S.join.phase === 'wait') { S.join.phase = 'joining'; S.join.shown = 0; render(); joinStep() } }, 4200)
}
function joinStep() {
	if (S.join.phase !== 'joining') return
	S.join.shown++
	if (S.join.shown >= JOIN_STEPS.length) {
		S.join.phase = 'ready'
		const id = S.join.name
		if (!srvOf(id)) S.servers.push({ id, name: id, role: 'server', provider: 'Hetzner', plan: 'CPX21', region: 'Nuremberg', arch: 'x86', vcpu: 2, ramMb: 4096, diskGb: 80, sysMb: 520, diskUsed: 6.2, cpu: 3, net: 0.2, os: 'Ubuntu 24.04', ip: '203.0.113.91', since: Date.now(), status: 'ok', oldImagesGb: 0, buildMb: 1024, latency: 18 })
		log(S.me.name, 'added the server', id, 'Hetzner CPX21, Nuremberg')
		toast(id + ' is ready', '2 vCPU, 4 GB. Nothing runs on it yet.')
	}
	render()
	if (S.join.phase === 'joining') setTimeout(joinStep, 900)
}
BIND.joinwait = () => dur((Date.now() - S.join.t0) / 1000)
BIND.joinleft = () => { const s = Math.max(0, 3600 - (Date.now() - S.join.t0) / 1000); return Math.floor(s / 60) + ':' + String(Math.floor(s % 60)).padStart(2, '0') }
VIEWS.joinServer = () => {
	const J = S.join
	const roles = [['apps', 'Run apps and build them'], ['run', 'Run apps only'], ['build', 'Builds only']]
	const steps = J.phase === 'joining' || J.phase === 'ready' ? `<section class="sec"><h2 class="h2">${J.phase === 'ready' ? ic('okc', 'ok-t') + esc(J.name) + ' is ready' : ic('spin', 'spin brand-t') + esc(J.name) + ' is joining'}</h2>
		<div class="dsteps" style="margin-left:0">${JOIN_STEPS.map(([t, d], i) => i < J.shown ? `<div class="dstep done" style="align-items:start">${ic('okc', 'ok-t')}<span><b style="font-weight:500;color:var(--ink)">${t}</b><span class="small muted" style="display:block">${d}</span></span><time></time></div>` : i === J.shown && J.phase === 'joining' ? `<div class="dstep at">${ic('spin', 'spin brand-t')}<span>${t}</span><time></time></div>` : `<div class="dstep">${ic('minus')}<span>${t}</span><time></time></div>`).join('')}</div></section>` : ''
	const fits = ['Happy', 'SISE', 'ImagePressor', 'almanica']
	const ready = J.phase === 'ready' ? `<section class="sec"><h2 class="h2">Decided for it</h2>
			<div style="margin-top:4px">
				<div class="sline" style="border-top:0"><div class="sl"><span>Builds run here</span><span class="sh">2 vCPU and 4 GB are enough to build while its apps run.</span></div>${sw(J.role !== 'run', 'joinRole', J.role === 'run' ? 'apps' : 'run')}</div>
				<div class="sline"><div class="sl"><span>Security updates install by themselves at 03:00</span><span class="sh">Your time (${tzOffset()}). A restart, when one is needed, waits for you.</span></div>${sw(true, 'noop')}</div>
				<div class="sline"><div class="sl"><span>Firewall on</span><span class="sh">22, 80 and 443 open; everything else closed.</span></div>${sw(true, 'noop')}</div>
			</div></section>
		<section class="sec"><h2 class="h2">What fits on it</h2><p class="muted" style="margin-top:6px">${fits.join(', ')} would each fit with room to spare. Telema would too (2.2 GB); biobele would not (3 GB of workers).</p>
			<div class="row-flex" style="margin-top:14px"><button class="btn primary" data-act="addTo" data-a="${J.name}">${ic('plus')}Add its first app</button><a class="btn ghost" href="#/server/${J.name}">Open ${esc(J.name)}</a></div></section>` : ''
	return `<header><h1 class="h1">Add a server</h1><p class="lead">Any machine with Ubuntu or Debian and a public address. One command joins it.</p></header>
	<div style="max-width:720px;margin-top:26px">
		<section><h2 class="h2">Name it, and what it will do</h2>
			<div class="row-flex" style="margin-top:12px;gap:12px"><input class="input mono" id="joinname" style="width:200px" value="${esc(J.name)}" data-in="joinName" ${J.phase !== 'name' ? 'disabled' : ''} aria-label="Server name">${segHTML('joinRole', roles, J.role, 'sm')}</div>
			<p class="small muted" style="margin-top:8px">Not sure? Keep the usual choice. Once Stackstead sees how big the machine is, it says if another would suit it better.</p>
		</section>
		<section class="sec"><h2 class="h2">Run this on it, as root</h2>
			<div class="cmd"><span id="joincmd">${esc(joinCmd())}</span><button class="btn xs" data-act="joinCopy">${ic('copy')}Copy</button></div>
			<p class="small muted" style="margin-top:8px">The code in it works once, for an hour (${live('joinleft')} left). It installs Docker, Stackstead’s helper and the proxy, and brings the system up to date. <button class="ulink" data-act="openSite" data-a="hetzner.com">Or have Stackstead create one at Hetzner</button></p>
			${J.phase === 'wait' ? `<p class="wait"><span class="radar"></span>Waiting for ${esc(J.name)} to call in… <span class="mono muted">${live('joinwait')}</span></p>` : J.phase === 'name' ? `<p class="small muted" style="margin-top:14px">${ic('info', 'sm')} Copy the command; this page moves on by itself when the server calls in.</p>` : ''}
		</section>
		${steps}${ready}
	</div>`
}
ACT.noop = () => toast('Kept on', 'Change it later in the server’s Settings.')
