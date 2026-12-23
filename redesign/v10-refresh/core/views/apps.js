// Apps: the list, and one app's page. An app is the unit: it owns its parts
// (web, workers, databases, files). The page shows them as a live map of what
// reaches what; a part opens in place under it.

// ================================================================ the list
ACT.appFilter = (f) => { S.ui.appFilter = f; render() }
INPUT.appQ = (v) => { S.ui.appQ = v; render() }
BIND.arpm = (id) => fmtNum(appOf(id).rps * 60)
BIND.amem = (id) => { const a = appOf(id); return fmtMb(appMem(a)) }

VIEWS.apps = () => {
	const q = S.ui.appQ.trim().toLowerCase()
	const needs = S.apps.filter((a) => appState(a).tone === 'warn' || openProblems().some((p) => p.app === a.id))
	const exc = S.apps.filter((a) => a.exceptions.length)
	let list = S.ui.appFilter === 'needs' ? needs : S.ui.appFilter === 'exc' ? exc : S.apps
	if (q) list = list.filter((a) => (a.name + ' ' + a.what + ' ' + a.parts.map((p) => p.name).join(' ') + ' ' + a.server).toLowerCase().includes(q))
	list = list.slice().sort((x, y) => (needs.includes(y) - needs.includes(x)) || y.rps - x.rps)
	return `
	<header class="row-flex" style="justify-content:space-between;align-items:flex-end">
		<div><h1 class="h1">Apps</h1><p class="lead">${S.apps.length} apps, ${sum(S.apps, (a) => a.parts.length)} parts. Each app is everything it needs to run.</p></div>
		<a class="btn primary" href="#/new/app">${ic('plus')}Add an app</a>
	</header>
	<div class="row-flex" style="margin-top:22px;gap:12px 18px">
		<label class="searchbox" style="width:min(280px,100%)">${ic('search', 'sm')}<input id="appq" class="input" placeholder="Find an app or a part" value="${esc(S.ui.appQ)}" data-in="appQ"></label>
		${segHTML('appFilter', [['all', 'All'], ['needs', 'Needs you', ` <span class="tag bad num" style="height:17px">${needs.length}</span>`], ['exc', 'Exceptions', ` <span class="tag warn num" style="height:17px">${exc.length}</span>`]], S.ui.appFilter)}
	</div>
	<div class="lines" style="margin-top:14px">
		${list.map((a) => {
			const st = appState(a), d = depsOf(a.id)[0]
			return `<a class="line" href="#/app/${a.id}" style="align-items:center">
				${monoTile(a)}
				<span style="flex:1;min-width:0">
					<span class="row-flex" style="gap:10px"><b style="font-weight:600">${esc(a.name)}</b>${stateHTML(st)}${a.exceptions.length ? `<span class="tag warn" data-tip="${esc(a.exceptions[0].t)}">${ic('flag', 'sm')}Exception</span>` : ''}</span>
					<span class="row-flex small muted" style="gap:4px 12px;margin-top:3px">${a.parts.map((p) => `<span class="row-flex" style="gap:5px;flex-wrap:nowrap;${p.status === 'failing' ? 'color:var(--bad)' : ''}">${ic(partIcon(p), 'sm')}${esc(p.name)}</span>`).join('')}</span>
				</span>
				<span class="hide-s small" style="width:110px"><span class="muted">${ic('server', 'sm')} ${esc(a.server)}</span></span>
				<span class="hide-s small num" style="width:100px;text-align:right"><b>${live('arpm', a.id)}</b><span class="muted"> a min</span></span>
				<span class="hide-s small num" style="width:120px;text-align:right">${live('amem', a.id)} <span class="muted">of ${fmtMb(appLimit(a))}</span></span>
				<span class="hide-s small muted" style="width:90px;text-align:right">${d ? agoText(d.at) : ''}</span>
				${ic('right', 'muted')}
			</a>`
		}).join('') || `<p class="empty">No app matches. <a class="link" href="#/new/app">Add one</a></p>`}
	</div>`
}

// ================================================================ one app
const APP_TABS = [['overview', 'Overview'], ['deployments', 'Deployments'], ['environments', 'Environments'], ['metrics', 'Metrics'], ['logs', 'Logs'], ['terminal', 'Terminal'], ['files', 'Files'], ['database', 'Database'], ['variables', 'Variables'], ['domains', 'Addresses'], ['settings', 'Settings'], ['way', 'Stackstead way']]

VIEWS.app = (r) => {
	const a = appOf(r.id)
	if (!a) return VIEWS.notfound()
	// variables-2, deployments-2, logs-2, settings-2: second versions (#900, #901, #904; settings 2026-11-29), in views/vars2.js, deploys2.js, logs2.js, settings2.js.
	const tab = APP_TABS.some((t) => t[0] === r.tab) || ['variables-2', 'deployments-2', 'logs-2', 'overview-2', 'changes-2', 'settings-2', 'overview-3', 'way-2', 'overview-7a', 'overview-7b', 'settings-1', 'deployments-1', 'logs-1', 'variables-1', 'variables-7a', 'metrics-1', 'domains-1', 'domains-7a', 'environments-1', 'environments-7a', 'terminal-1', 'files-1'].includes(r.tab) ? r.tab : 'overview'
	const st = envSt(a, appState(a)), ld = envLd(a, liveDep(a.id)), web = a.parts.find((p) => p.public)
	const todo = a.todo.filter((t) => !t.done).length
	const probs = S.problems.filter((p) => p.app === a.id && curEnv(a) === 'production' && (!S.fixed[p.id] || tab === 'overview' || tab === 'overview-2'))
	const body = { overview: tabOverview, 'overview-7a': tabOverview7a, 'overview-7b': tabOverview7b, 'overview-2': tabOverview2, 'changes-2': tabChanges2, deployments: tabDeploys7, 'deployments-1': tabDeploys, 'deployments-2': tabDeploys2, environments: tabEnvs7b, 'environments-7a': tabEnvs7, 'environments-1': tabEnvs, metrics: tabMetrics7, 'metrics-1': tabMetrics, logs: tabLogs7, 'logs-1': tabLogs, 'logs-2': tabLogs2, terminal: tabTerminal7, 'terminal-1': tabTerminal, files: tabFiles7, database: databaseView10, 'files-1': tabFiles, variables: tabVars7b, 'variables-7a': tabVars7, 'variables-1': tabVars, 'variables-2': tabVars2, domains: tabDomains7b, 'domains-7a': tabDomains7, 'domains-1': tabDomains, settings: tabSettings7, 'settings-1': tabSettings, 'settings-2': tabSettings2, way: tabWay, 'overview-3': tabOverview3, 'way-2': tabWay2 }[tab](a, r)
	return `
	<header class="app-head">
		<div class="app-id">${monoTile(a, 'lg')}<div style="min-width:0">
			<h1 class="h1">${esc(a.name)} ${envSwitch(a)} ${stateHTML(st)}</h1>
			<p class="app-meta">
				${web ? `<button class="link" data-act="openSite" data-a="${esc(envAddress(a))}">${esc(envAddress(a))} ${ic('external', 'sm')}</button>` : ''}
				<span>${esc(a.what)}</span>
				<a href="#/server/${envServer(a)}">${ic('server', 'sm')} ${esc(envServer(a))}</a>
				${ld ? `<span>Live ${esc(ld.commit)}, ${agoText(ld.at)}</span>` : ''}
			</p>
		</div></div>
		<div class="row-flex" style="gap:8px">
			<button class="btn icon" data-act="appPin10" data-a="${a.id}" aria-label="${esc(pinLabel10(a))}" data-tip="${esc(pinLabel10(a))}" aria-pressed="${W.pins.includes(a.id)}">${ic("pin")}</button>
            <button class="btn ghost ai" data-act="ask" data-a="How is ${esc(a.name)} doing?" data-tip="Ask the assistant about ${esc(a.name)}">${ic('sparkle')}<span class="lbl-s">Ask</span></button>
			<button class="btn" data-act="deploy" data-a="${a.id}" ${running().some((d) => d.app === a.id) ? 'disabled' : ''}>${ic('rocket')}Deploy</button>
			<div class="rel"><button class="btn icon" data-act="menu" data-a="app" aria-label="More" data-tip="More">${ic('more')}</button>
				${S.ui.menu === 'app' ? `<div class="menu" style="right:0;top:42px">
					<button data-act="restartAll" data-a="${a.id}">${ic('refresh')}Restart every part</button>
					<button data-act="env7AddGo" data-a="${a.id}">${ic("copy")}Add a copy, like staging</button>
					<a href="#/app/${a.id}/terminal">${ic('terminal')}Open a terminal</a>
					<a href="#/app/${a.id}/logs">${ic('logs')}Logs</a>
					<div class="sep"></div><p class="tiny muted" style="padding:4px 10px">Move to</p>
					${hosts().filter((h) => h.id !== a.server).map((h) => { const fits = freeMb(h) >= appLimit(a); return `<button class="${fits ? '' : 'dim'}" data-act="moveApp" data-a="${a.id}|${h.id}">${ic('arrow')}<span>${h.name}<small>${fits ? fmtMb(freeMb(h)) + ' free, fits' : 'Needs ' + fmtMb(appLimit(a)) + ', has ' + fmtMb(freeMb(h))}</small></span></button>` }).join('')}
					<div class="sep"></div>
					<a href="#/app/${a.id}/settings/danger" class="bad-t">${ic('trash')}Stop or delete</a>
				</div>` : ''}
			</div>
		</div>
	</header>
	${envBanner(a)}
	${(tab === 'overview-2') && probs.length ? `<div style="margin-top:18px">${probs.map(problemHTML).join('')}</div>` : ''}
	<nav class="tabs" aria-label="${esc(a.name)}">${APP_TABS.filter(([k]) => (k!=="database" || a.parts.some(canBrowse10)) && k !== "environments" && k !== "way" && !(k === "way" && typeof WAY2_TABS !== 'undefined' && WAY2_TABS.includes(tab))).map(([k, l]) => `<a href="#/app/${a.id}${k === 'overview' ? "" : '/' + k}" class="${tab === k || tab === k + '-2' || (k === 'overview' && (tab === 'changes-2' || WAY2_TABS.includes(tab))) ? 'on' : ''}">${l}${tab === 'changes-2' && typeof C2_MARKS !== 'undefined' && C2_MARKS[k] ? '<i class="c2mark" aria-label="has changes waiting"></i>' : ''}${k === 'deployments' && running().some((d) => d.app === a.id) ? dotFor('live') : ''}${k === 'way' && todo ? `<span class="cnt num">${todo}</span>` : ''}${k === 'way' && a.exceptions.length ? ic('flag', 'sm warn-t') : ''}</a>`).join('')}</nav>
	<div class="tab-body">${body}</div>`
}
ACT.openSite = (u) => toast('This would open https://' + u, 'Links to live sites are switched off in the demo.', 'brand')
ACT.restartAll = (id) => { const a = appOf(id); S.ui.menu = null; a.parts.forEach((p) => { if (!p.external) p.status = 'restarting' }); toast('Restarting every part of ' + a.name, 'One at a time, so Web keeps answering.'); setTimeout(() => { a.parts.forEach((p) => { if (p.status === 'restarting') p.status = 'running' }); render() }, 2800); render() }
ACT.moveApp = (v) => {
	const [id, to] = v.split('|'), a = appOf(id)
	S.ui.menu = null
	confirmBox({ title: 'Move ' + a.name + ' to ' + to + '?', body: 'Its parts start on ' + to + ' and copy their data over; visitors move once the new parts answer. About ' + Math.round(appLimit(a) / 300 + 2) + ' minutes; the databases are read-only for the last few seconds.', cta: 'Move ' + a.name, run: () => { a.server = to; toast(a.name + ' moved to ' + to, 'Its old parts on the other server were removed.'); render() } })
}

// ---------------------------------------------------------------- the parts map
function layers(a) {
	const proxy = a.parts.some((p) => p.kind === 'proxy')
	const L = (p) => (p.kind === 'proxy' ? 1 : p.kind === 'web' ? (proxy ? 2 : 1) : p.kind === 'worker' || p.kind === 'job' ? 1 : proxy ? 3 : 2)
	const cols = {}
	for (const p of a.parts) (cols[L(p)] = cols[L(p)] || []).push(p)
	return { cols, L }
}
BIND.pnode = (k) => {
	const [aid, pid] = k.split('|'), a = appOf(aid), p = partOf(a, pid)
	if (!p) return ''
	if (p.external) return esc(p.tech)
	if (p.status === 'stopped') return 'Stopped'
	return `<b>${fmtMb(p.mem)}</b> of ${fmtMb(p.memLimit)}${p.diskGb ? ', ' + fmtGb(p.diskGb) : ', ' + Math.round(p.cpu) + '% CPU'}`
}
BIND.vrate = (id) => { const a = appOf(id); return a.rps.toFixed(1) + ' a second' }
function partsMap(a) {
	const { cols, L } = layers(a)
	const maxL = Math.max(...Object.keys(cols).map(Number))
	const X = { 1: [10, 55], 2: [9, 40, 77], 3: [8, 32, 58, 85] }[maxL] || [9, 40, 77]
	const most = Math.max(1, ...Object.values(cols).map((c) => c.length))
	const H = Math.max(250, most * 66 + 60)
	const pos = {}
	const hasPublic = a.parts.some((p) => p.public)
	if (hasPublic) pos.visitors = { x: X[0], y: H / 2 + 10 }
	for (const [l, ps] of Object.entries(cols)) ps.forEach((p, i) => (pos[p.id] = { x: X[+l], y: 44 + ((i + 0.5) * (H - 56)) / ps.length }))
	const sel = S.ui.selPart[a.id]
	const near = new Set()
	if (sel) { near.add(sel); const sp = partOf(a, sel); (sp?.reaches || []).forEach((x) => near.add(x)); a.parts.forEach((p) => p.reaches.includes(sel) && near.add(p.id)); if (sp?.public) near.add('visitors') }
	const wires = []
	const wire = (from, to, opts = {}) => {
		const f = pos[from], t = pos[to]
		if (!f || !t) return
		const x1 = f.x * 10, x2 = t.x * 10, xm = (x1 + x2) / 2
		const d = x1 === x2 ? `M${x1},${f.y} C${x1 + 90},${f.y} ${x2 + 90},${t.y} ${x2},${t.y}` : `M${x1},${f.y} C${xm},${f.y} ${xm},${t.y} ${x2},${t.y}`
		const dim = sel && !(near.has(from) && near.has(to)) ? 'dim' : ''
		const hot = sel && near.has(from) && near.has(to) ? 'hot' : ''
		wires.push(`<path class="wire ${opts.bad ? 'bad' : ''} ${dim} ${hot}" d="${d}"/>`)
		if (!opts.bad && opts.flow) wires.push(`<path class="flow ${dim}" d="${d}" style="--dur:${opts.flow}s"/>`)
	}
	const deploying = running().some((d) => d.app === a.id)
	for (const p of a.parts) {
		if (p.public && hasPublic) wire('visitors', p.id, { flow: clamp(4 / Math.max(0.2, a.rps), 0.5, 6).toFixed(2) })
		for (const t of p.reaches) wire(p.id, t, { bad: p.status === 'failing', flow: p.status === 'stopped' ? 0 : p.kind === 'worker' ? 3.2 : 2.2 })
	}
	const node = (p) => {
		const P = pos[p.id], st = partState(p)
		const copies = !p.external && p.kind === 'web' ? `<span class="cps" aria-label="${p.running} of ${p.copies} copies">${Array.from({ length: p.copies }, (_, i) => `<i class="${p.status === 'restarting' || deploying ? 'live' : i < p.running ? '' : 'warn'}"></i>`).join('')}</span>` : `<span style="margin-left:auto">${dotFor(p.external ? 'mute' : st.tone)}</span>`
		const exc = a.exceptions.length && (p.kind === 'proxy' || (p.kind === 'job' && p.id === 'cron'))
		const cls = [sel === p.id ? 'on' : '', sel && !near.has(p.id) ? 'dim' : '', p.status === 'failing' ? 'bad' : '', p.external ? 'ext' : ''].join(' ')
		return `<button class="node ${cls}" style="left:${P.x}%;top:${P.y}px" data-act="selPart" data-a="${a.id}|${p.id}" aria-pressed="${sel === p.id}" data-tip="${esc(st.word + (p.public ? '. Reached from the internet.' : p.external ? '. Outside the server.' : '. Private, found by name.'))}">
			<span class="nt">${ic(partIcon(p))}${esc(p.name)}${exc ? `<span class="tag warn" style="height:17px;padding:0 5px">${ic('flag', 'sm')}</span>` : ''}${copies}</span>
			<span class="nd" data-b="pnode:${a.id}|${p.id}">${BIND.pnode(a.id + '|' + p.id)}</span>
		</button>`
	}
	const zname = (ps) => (ps.some((p) => p.kind === 'proxy') ? 'Its own proxy' : ps.every((p) => ['db', 'cache', 'search', 'files'].includes(p.kind)) ? 'Keeps its data' : 'Runs its code')
	const zones = [hasPublic ? [X[0], 'Internet'] : null, ...Object.entries(cols).map(([l, ps]) => [X[+l], zname(ps)])].filter(Boolean)
	return `<div class="pmap" style="height:${H}px" aria-label="${esc(a.name)}'s parts and what reaches what">
		<svg class="wires" viewBox="0 0 1000 ${H}" preserveAspectRatio="none" aria-hidden="true">${wires.join('')}</svg>
		${zones.map(([x, t]) => `<span class="zone" style="left:${x}%">${t}</span>`).join('')}
		${hasPublic ? `<div class="node ghost" style="left:${X[0]}%;top:${pos.visitors.y}px"><span class="nt">${ic('visitors')}Visitors</span><span class="nd" data-b="vrate:${a.id}">${BIND.vrate(a.id)}</span></div>` : ''}
		${a.parts.map(node).join('')}
	</div>
	<div class="plist lines">${a.parts.map((p) => { const st = partState(p); return `<button class="line hit" style="width:calc(100% + 24px);text-align:left" data-act="selPart" data-a="${a.id}|${p.id}"><span class="mono-tile sm" style="--h:${a.hue}">${ic(partIcon(p), 'sm')}</span><span style="flex:1;min-width:0"><b style="font-weight:600">${esc(p.name)}</b> <span class="small muted">${esc(p.tech)}</span><span class="block small muted" style="display:block">${p.reaches.length ? 'Reaches ' + p.reaches.map((x) => partOf(a, x)?.name).join(', ') : p.public ? 'Reached by visitors' : 'Reached by ' + a.parts.filter((q) => q.reaches.includes(p.id)).map((q) => q.name).join(', ')}</span></span>${stateHTML(st)}</button>` }).join('')}</div>
	<p class="map-key">${a.parts.some((p) => p.status === 'failing') ? `<span class="bad-t">${esc(a.parts.find((p) => p.status === 'failing').name)} keeps stopping, so its lines are red.</span>` : ''}<span>${hasPublic ? 'Only ' + a.parts.filter((p) => p.public).map((p) => p.name).join(' and ') + ' can be reached from the internet; the rest are private and found by name.' : 'Nothing here is reached from the internet.'}</span><span>Click a part to open it.</span></p>`
}
ACT.selPart = (v) => { const [aid, pid] = v.split('|'); S.ui.selPart[aid] = S.ui.selPart[aid] === pid ? null : pid; if (R.name === 'app' && R.id === aid && (R.tab || 'overview').startsWith('overview')) render(); else go('app/' + aid) }

BIND.pcpu = (k) => { const [a, p] = k.split('|'); return Math.round(partOf(appOf(a), p).cpu) + '%' }
BIND.pmem = (k) => { const [a, p] = k.split('|'), x = partOf(appOf(a), p); return fmtMb(x.mem) + ' <span class="small muted" style="font-weight:400">of ' + fmtMb(x.memLimit) + '</span>' }
BIND.ptail = (k) => {
	const [aid, pid] = k.split('|')
	const L = (S.logs[aid] || []).filter((l) => l.part === pid).slice(-4)
	return L.map((l) => logLine(aid, l, true)).join('') || '<span class="t">Nothing printed yet.</span>'
}
function partDetail(a, p) {
	const st = partState(p)
	const k = a.id + '|' + p.id
	const pr = openProblems().find((x) => x.app === a.id && x.part === p.id)
	let third = ''
	if (p.kind === 'web' && !p.external) third = `<div><p class="lbl">Copies ${hint('Each copy shares the visitors. Changing it applies at once, no deploy. The most offered is what fits on ' + a.server + '.')}</p><div class="row-flex" style="gap:6px;margin-top:2px">${sControl('app', a, SETTINGS.app[1].lines(a).find((l) => l.k === p.id + '.copies'))}</div></div>`
	else if (p.diskGb) third = `<div><p class="lbl">Disk</p><p class="v num">${fmtGb(p.diskGb)}</p><p class="small muted">${p.managed ? 'Backed up last night at ' + clock(S.backups.lastAt) : 'Its folder is backed up nightly'}</p></div>`
	else if (p.status === 'failing') third = `<div><p class="lbl">Restarts today</p><p class="v num bad-t">${p.restarts + 1}</p><p class="small muted">Each at its memory limit</p></div>`
	else third = `<div><p class="lbl">Running since</p><p class="v">${when(Date.now() - 2.2 * HOUR)}</p></div>`
	const connect = p.managed ? `<div class="row-flex small" style="margin-top:14px;gap:8px 16px"><span class="muted">From ${esc(a.name)}’s parts</span><button class="mono ulink" data-act="copy" data-what="Address" data-a="${a.id}-${p.id}:${p.port}">${a.id}-${p.id}:${p.port} ${ic('copy', 'sm')}</button><span class="muted">${p.kind === 'db' ? 'DATABASE_URL' : 'REDIS_URL'} is set for you</span><span class="muted">From the internet: closed</span></div>` : ''
	const ext = p.external ? `<p style="margin-top:12px;color:var(--ink-2);max-width:620px">Not on ${esc(a.server)}: ${esc(a.name)} writes its files to ${esc(p.tech.split(',')[0])} with the <code>S3_*</code> variables. Stackstead does not back them up; the bucket keeps its own versions.</p>` : ''
	const exception = p.kind === 'proxy' || (p.kind === 'job' && a.exceptions.length) ? `<div class="sugg" style="margin-top:14px;background:var(--warn-soft)">${ic('flag', 'warn-t')}<div class="w"><b>Kept as an exception</b><span>${esc(a.exceptions[0]?.standard || '')}</span></div><a class="btn sm" href="#/app/${a.id}/way-2">The Stackstead way</a></div>` : ''
	const cells = (rows) => `<div class="pgrid" style="grid-template-columns:repeat(4,minmax(0,1fr));margin-top:18px">${rows.map(([l, v, n]) => `<div><p class="lbl">${l}</p><p class="v num">${v}</p>${n ? `<p class="small muted">${n}</p>` : ''}</div>`).join('')}</div>`
	const timeRows = [['SELECT * FROM keywords WHERE project_id = $1 ORDER BY …', '42% of time', '18 ms each'], ['SELECT count(*) FROM tasks WHERE status = $1', '21%', 'reads the whole table'], ['UPDATE tasks SET updated_at = $1 WHERE id = $2', '9%', '2 ms each']]
	const nums = p.kind === 'db' && p.managed
		? cells([['Connections', '12 <span class="small muted">of 100</span>'], ['Queries a second', '41'], ['Size', '2.4 GB', '+60 MB this week'], ['Answered from memory', '99%']]) + `<p class="lbl" style="margin-top:16px">Where its time goes, last 24 hours</p>` + timeRows.map(([q, pc, note], i) => `<div class="row-flex small" style="justify-content:space-between;gap:12px;padding:7px 0;border-top:1px solid var(--line);flex-wrap:nowrap"><code class="mono" style="min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap">${q}</code><span style="white-space:nowrap">${pc}</span><span class="${i === 1 ? 'warn-t' : 'muted'}" style="white-space:nowrap">${note}</span></div>`).join('')
		: p.kind === 'cache' ? cells([['Keys', '48,120'], ['Memory used', '48 <span class="small muted">of 128 MB</span>'], ['Found when asked', '96%'], ['Pushed out today', '0']]) : ''
	const usr = p.kind === 'db' && p.managed ? `<p class="small muted" style="margin-top:12px">${esc(a.name)} signs in as <code class="mono">${esc(a.id)}_web</code>, its own user · <span class="ok-t">signed in 2 minutes ago</span></p>` : ''
	return `<div class="pdetail" aria-label="${esc(p.name)}">
		<div class="pdetail-h">${ic(partIcon(p))}<b>${esc(p.name)}</b><span class="muted small">${esc(p.tech)}</span>${p.external ? '' : stateHTML(st)}<span class="spacer"></span>
			${p.external ? `<a class="btn ghost xs" href="#/app/${a.id}/variables">${ic('braces')}Its keys</a>` : `${p.kind === 'db' && p.managed ? `<button class="btn ghost xs" data-act="lookInside">${ic('database')}Look inside</button>` : ''}<a class="btn ghost xs" href="#/app/${a.id}/logs" data-act="logPartGo" data-a="${p.id}">${ic('logs')}Logs</a><a class="btn ghost xs" href="#/app/${a.id}/terminal" data-act="termPartGo" data-a="${p.id}">${ic('terminal')}Terminal</a><a class="btn ghost xs" href="#/app/${a.id}/settings/${p.id}">${ic('sliders')}Settings</a><button class="btn ghost xs" data-act="restartPart" data-a="${k}">${ic('refresh')}Restart</button>`}
			<button class="btn ghost icon sm" data-act="selPart" data-a="${k}" aria-label="Close" data-tip="Close">${ic('x')}</button></div>
		${pr ? `<p class="small bad-t" style="margin-top:8px">${ic('alert','sm')} ${esc(pr.title)}. Its fix is at the top of the page.</p>` : ''}
		${p.external ? ext : `<div class="pgrid">
			<div><p class="lbl">CPU</p><p class="v num" data-b="pcpu:${k}">${BIND.pcpu(k)}</p>${chart('pc-' + k, () => p.hist.cpu.slice(-40), { h: 30, color: 'var(--ink-3)', fill: false, fmt: (v) => v.toFixed(0) + '%' })}</div>
			<div><p class="lbl">Memory</p><p class="v num" data-b="pmem:${k}">${BIND.pmem(k)}</p>${chart('pm-' + k, () => p.hist.mem.slice(-40), { h: 30, color: p.status === 'failing' ? 'var(--bad)' : 'var(--ink-3)', fill: false, max: p.memLimit * 1.05, limit: p.memLimit, fmt: (v) => fmtMb(v) })}</div>
			${third}
		</div>
		${nums}${connect}${usr}${exception}
		<div class="term" style="margin-top:14px;padding:8px 14px" data-b="ptail:${k}">${BIND.ptail(k)}</div>`}
	</div>`
}
ACT.restartPart = (k) => { const [aid, pid] = k.split('|'), p = partOf(appOf(aid), pid); p.status = 'restarting'; toast('Restarting ' + p.name, p.kind === 'web' && p.copies > 1 ? 'One copy at a time, so it keeps answering.' : 'Back in a few seconds.'); setTimeout(() => { if (p.status === 'restarting') p.status = 'running'; render() }, 2400); render() }
// Logs opens its second version (chosen) on this part (#904).
ACT.logPartGo = (pid) => { S.ui.logPart = pid; l2ui().part = pid }
ACT.lookInside = () => toast('Look inside opens beside the page', 'Tables, largest first, and a question in SQL that only reads.', 'brand')
ACT.termPartGo = (pid) => { S.ui.termPart[R.id] = pid }

// ---------------------------------------------------------------- overview
function tabOverview7a(a) {
	// V7 (#1039): the page uses the width it is given. "Is it OK now" first, as answers;
	// what needs you sits inside the page, never stacked above it; then how it is doing
	// over time and its parts in the wide column; deploys and what it is made of beside them.
	const sel = partOf(a, S.ui.selPart[a.id])
	const deps = depsOf(a.id).slice(0, 4)
	const vars = varsOf(a)
	const empty = vars.filter((v) => v.from === 'empty')
	const todo = a.todo.filter((t) => !t.done)
	const r = S.ui.range
	const own = a.parts.filter((p) => !p.external)
	const up = own.filter((p) => p.status === 'running').length
	const ld = envLd(a, liveDep(a.id))
	const web = a.parts.some((p) => p.public)
	const probs = S.problems.filter((p) => p.app === a.id && curEnv(a) === 'production' && !S.fixed[p.id])
	const failing = a.id === 'telema' && !S.fixed['p-oom']
	const keeps = a.parts.filter((p) => p.managed || p.diskGb)
	const tile = (cls, label, value, note, extra = '') => `<div class="ov-tile ${cls}"><p class="lbl">${label}</p><p class="v num">${value}</p><p class="n">${note}</p>${extra}</div>`
	return `<div class="ov">
		<div class="ov-tiles">
			${tile(up === own.length ? '' : 'warn', 'Running', `${up}<small> of ${own.length} parts</small>`, up === own.length ? 'Every part answers its health check' : esc(own.filter((p) => p.status !== 'running').map((p) => p.name).join(', ')) + ' not answering')}
			${web ? tile(failing ? 'warn' : '', 'Visitors', `${live('arpm', a.id)}<small> a minute</small>`, failing ? '1.0% failed, all on /api/clusters' : '0.1% failed in the last hour') : ''}
			${ld ? tile('', 'Live version', `<span class="mono">${esc(ld.commit)}</span>`, `Deployed ${agoText(ld.at)} by ${ld.by === 'you' ? 'you' : ld.by === 'push' ? 'a push to ' + esc(a.branch) : esc(ld.by)}`) : ''}
			${keeps.length ? tile('', 'Backups', `${clock(S.backups.lastAt)}<small> last night</small>`, `${keeps.length} ${keeps.length === 1 ? 'part' : 'parts'}, kept 14 nights`, `<button class="link small" data-act="backupNow" data-a="${a.id}">Back up now</button>`) : ''}
			${tile(probs.length ? 'bad' : 'ok', 'Needs you', probs.length ? `${probs.length}<small> ${probs.length === 1 ? 'thing' : 'things'}</small>` : 'Nothing', probs.length ? esc(probs[0].title) : 'Stackstead is watching it for you')}
		</div>

		<div class="ov-grid">
			<div class="ov-main">
				${probs.length ? `<section class="ov-sec">
					<div class="sec-h"><h2 class="h2">Needs you <span class="sub num">${probs.length}</span></h2>${probs.length > 3 ? `<a class="more-link" href="#/alerts">All ${probs.length} ${ic('arrow', 'sm')}</a>` : ''}</div>
					<div class="ov-probs">${probs.slice(0, 3).map(problemHTML).join('')}</div>
				</section>` : ''}

				${web ? `<section class="ov-sec">
					<div class="sec-h"><h2 class="h2">How it is doing</h2>${segHTML('homeRange', [['live', 'Live'], ['24h', '24 hours'], ['7d', '7 days']], r, 'sm')}</div>
					<div class="ov-charts">
						<div class="ov-chart"><p class="small muted row-flex" style="justify-content:space-between">Requests a minute <b class="num" style="color:var(--ink)">${live('arpm', a.id)}</b></p>${chart('o7-req-' + a.id, r === 'live' ? () => a._rh || wander(a.rps, a.rps * 0.08) : () => history('a-' + a.id, a.rps, a.rps * 0.15, r), { h: 96, axis: rangeAxis(r), fmt: (v) => fmtNum(v * 60) + ' a minute', at: rangeAt(r) })}</div>
						<div class="ov-chart"><p class="small muted row-flex" style="justify-content:space-between">Half answer within <b class="num" style="color:var(--ink)">${40 + a.name.length * 6} ms</b></p>${chart('o7-ms-' + a.id, () => history('ms-' + a.id, 60 + a.name.length * 4, 7, r), { h: 96, axis: rangeAxis(r), color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => Math.round(v) + ' ms', at: rangeAt(r) })}</div>
					</div>
					<div class="ov-mem">${own.map((p) => `<div class="ov-memrow">
						<span class="row-flex" style="gap:7px;font-weight:500;flex-wrap:nowrap">${ic(partIcon(p), 'sm')}${esc(p.name)}</span>
						<span class="bar"><i style="width:${Math.min(100, Math.round((p.mem / p.memLimit) * 100))}%;background:${p.status === 'failing' ? 'var(--bad)' : p.mem / p.memLimit > 0.8 ? 'var(--warn)' : 'var(--brand)'}"></i></span>
						<span class="small muted num">${fmtMb(p.mem)} of ${fmtMb(p.memLimit)}</span>
					</div>`).join('')}</div>
					<a class="more-link" href="#/app/${a.id}/metrics" style="margin-top:12px">Every chart, by part ${ic('arrow', 'sm')}</a>
				</section>` : ''}

				<section class="ov-sec">
					<div class="sec-h"><h2 class="h2">Its parts <span class="sub num">${a.parts.length}</span> ${hint('Everything ' + a.name + ' needs to run, and which part reaches which. Lines move with live traffic.')}</h2>
						<a class="more-link" href="#/app/${a.id}/settings/parts">Sizes and copies ${ic('arrow', 'sm')}</a></div>
					${partsMap(a)}
					${sel ? partDetail(a, sel) : ''}
				</section>
			</div>

			<aside class="ov-side">
				<section class="ov-sec">
					<div class="sec-h"><h2 class="h2">Deploys</h2><a class="more-link" href="#/app/${a.id}/deployments">All ${ic('arrow', 'sm')}</a></div>
					<div>${deps.map((d) => depRow(d, false)).join('')}</div>
				</section>

				<section class="ov-sec">
					<h2 class="h2">What it is made of</h2>
					<div class="ov-facts">
						<div class="blk"><p class="lbl">Address</p>${web ? `<p class="val">${esc(envAddress(a))}</p><p class="note">HTTPS, renewed by itself</p><a class="link small" href="#/app/${a.id}/domains">Add your own domain</a>` : '<p class="val">None, kept private</p>'}</div>
						${a.source === 'image'
							? `<div class="blk"><p class="lbl">Image</p><p class="val mono" style="overflow-wrap:anywhere">${esc(a.image)}:${esc(a.tag)}</p><a class="link small" href="#/app/${a.id}/settings/code">Change</a></div>`
							: `<div class="blk"><p class="lbl">Code</p><p class="val row-flex" style="gap:6px">${ic('github', 'sm')}<span style="min-width:0;overflow-wrap:anywhere">${esc(a.repo)}</span></p><p class="note">Deploys on every push to <code>${esc(a.branch)}</code></p></div>`}
						<div class="blk"><p class="lbl">Server</p><a class="val" href="#/server/${envServer(a)}">${esc(envServer(a))}</a><p class="note">Sets aside ${fmtMb(envHeldNow(a))} of ${fmtMb(srvOf(envServer(a)).ramMb)}</p></div>
						<div class="blk"><p class="lbl">Variables</p><p class="val">${vars.length}, ${empty.length ? empty.length + ' empty' : 'all set'}</p><a class="link small" href="#/app/${a.id}/variables">Open</a></div>
						<div class="blk"><p class="lbl">The Stackstead way</p><div class="row-flex" style="gap:10px;flex-wrap:nowrap">${ring(a.todo.length - todo.length, a.todo.length).replace('class="ring"', 'class="ring" style="width:30px;height:30px"')}<p class="val">${todo.length ? plural(todo.length, 'To do', 'To do') + ' left' : 'Follows it'}</p></div><a class="link small" href="#/app/${a.id}/way">Open</a></div>
					</div>
				</section>
			</aside>
		</div>
	</div>`
}
function tabOverview7b(a) {
	// V7, version b (#1039): one composed page. A verdict says in a sentence whether the
	// app is all right, with the fix for what needs you inside it; vital signs carry their
	// trend; the parts map is the centrepiece; one timeline tells what happened.
	const sel = partOf(a, S.ui.selPart[a.id])
	const r = S.ui.range
	const own = a.parts.filter((p) => !p.external)
	const up = own.filter((p) => p.status === 'running').length
	const web = a.parts.some((p) => p.public)
	const probs = S.problems.filter((p) => p.app === a.id && curEnv(a) === 'production' && !S.fixed[p.id])
	const failing = a.id === 'telema' && !S.fixed['p-oom']
	const ld = envLd(a, liveDep(a.id))
	const vars = varsOf(a)
	const empty = vars.filter((v) => v.from === 'empty')
	const todo = a.todo.filter((t) => !t.done)
	const memUsed = own.reduce((n, p) => n + p.mem, 0), memLim = own.reduce((n, p) => n + p.memLimit, 0)
	const spark = (id, get, color) => chart(id, get, { h: 38, color: color || 'var(--brand)', fill: 'transparent' })

	const verdict = probs.length
		? `<section class="v7-verdict is-${probs[0].tone === 'bad' ? 'bad' : 'warn'}">
				<div class="v7-verdict-h"><p class="v7-say">${esc(a.name)} is up. <span>${probs.length === 1 ? 'One thing needs you.' : probs.length + ' things need you.'}</span></p>
					${probs.length > 1 ? `<a class="more-link" href="#/alerts">All ${probs.length} ${ic('arrow', 'sm')}</a>` : ''}</div>
				${problemHTML(probs[0])}
			</section>`
		: `<section class="v7-verdict is-ok">
				<div class="v7-verdict-h"><p class="v7-say">${esc(a.name)} is healthy. <span>Nothing needs you.</span></p></div>
				<p class="v7-why">${up} of ${own.length} parts answer their health checks${ld ? `, live on <span class="mono">${esc(ld.commit)}</span> since ${agoText(ld.at)}` : ''}, backed up at ${clock(S.backups.lastAt)} last night.</p>
			</section>`

	const vitals = `<section class="v7-vitals" aria-label="Vital signs">
		${web ? `<div class="v7-vital">
			<p class="k">Requests</p><p class="v num">${live('arpm', a.id)}<small>a minute</small></p>
			${spark('v7-rq-' + a.id, () => (r === 'live' ? a._rh || wander(a.rps, a.rps * 0.08) : history('a-' + a.id, a.rps, a.rps * 0.15, r)))}
		</div>
		<div class="v7-vital ${failing ? 'is-bad' : ''}">
			<p class="k">Failed</p><p class="v num">${failing ? '1.0' : '0.1'}<small>%</small></p>
			${spark('v7-err-' + a.id, () => history('err-' + a.id, failing ? 1 : 0.1, failing ? 0.6 : 0.05, r === 'live' ? '24h' : r), failing ? 'var(--bad)' : 'var(--ink-3)')}
			${failing ? '<p class="n">All on /api/clusters, since the worker restarts</p>' : ''}
		</div>
		<div class="v7-vital">
			<p class="k">Half answer within</p><p class="v num">${40 + a.name.length * 6}<small>ms</small></p>
			${spark('v7-ms-' + a.id, () => history('ms-' + a.id, 60 + a.name.length * 4, 7, r === 'live' ? '24h' : r), 'var(--ink-2)')}
		</div>` : ''}
		<div class="v7-vital">
			<p class="k">Memory</p><p class="v num">${fmtMb(memUsed)}<small>of ${fmtMb(memLim)}</small></p>
			<div class="v7-stack" aria-label="Memory by part">${own.map((p) => `<i title="${esc(p.name)}: ${fmtMb(p.mem)} of ${fmtMb(p.memLimit)}" style="flex:${p.memLimit};--f:${Math.min(100, Math.round((p.mem / p.memLimit) * 100))}%;--c:${p.status === 'failing' ? 'var(--bad)' : p.mem / p.memLimit > 0.8 ? 'var(--warn)' : 'var(--brand)'}"></i>`).join('')}</div>
			<p class="n">${own.map((p) => esc(p.name)).join(', ')}</p>
		</div>
		<div class="v7-range">${segHTML('homeRange', [['live', 'Live'], ['24h', '24 h'], ['7d', '7 d']], r, 'sm')}<a class="more-link" href="#/app/${a.id}/metrics">Metrics ${ic('arrow', 'sm')}</a></div>
	</section>`

	// What happened: deploys, backups and what went wrong, in one line of time.
	const events = [
		...depsOf(a.id).slice(0, 5).map((d) => ({ at: d.at, icon: depIcon(d), t: esc(d.msg), m: `${{ running: 'Deploying', failed: 'Failed at ' + (d.failedAt || 'Build'), live: 'Live', done: 'Replaced', cancelled: 'Cancelled' }[d.status]} <span class="mono">${esc(d.commit)}</span>`, href: '#/deploy/' + d.id })),
		...probs.map((p) => ({ at: p.at, icon: ic(p.tone === 'bad' ? 'alert' : 'warn', p.tone === 'bad' ? 'bad-t' : 'warn-t'), t: esc(p.title), m: 'Still open', href: '#/alerts' })),
		...(a.parts.some((p) => p.managed || p.diskGb) ? [{ at: S.backups.lastAt, icon: ic('okc', 'ok-t'), t: 'Backed up', m: a.parts.filter((p) => p.managed || p.diskGb).map((p) => esc(p.name)).join(', '), href: '#/backups' }] : []),
	].sort((x, y) => y.at - x.at).slice(0, 7)

	return `<div class="v7">
		${verdict}
		${vitals}
		<div class="v7-grid">
			<section class="v7-map">
				<div class="sec-h"><h2 class="h2">Its parts <span class="sub num">${up} of ${own.length} running</span></h2>
					<a class="more-link" href="#/app/${a.id}/settings/parts">Sizes and copies ${ic('arrow', 'sm')}</a></div>
				${partsMap(a)}
				${sel ? partDetail(a, sel) : '<p class="v7-hint">Choose a part to see its log, what it uses and what to do.</p>'}
			</section>
			<aside class="v7-side">
				<section>
					<div class="sec-h"><h2 class="h2">What happened</h2><a class="more-link" href="#/app/${a.id}/deployments">Deploys ${ic('arrow', 'sm')}</a></div>
					<ol class="v7-time">${events.map((e) => `<li><span class="ic">${e.icon}</span><a href="${e.href}"><b>${e.t}</b><span>${e.m}</span></a><time>${agoText(e.at)}</time></li>`).join('')}</ol>
				</section>
				<section>
					<h2 class="h2">Made of</h2>
					<dl class="v7-facts">
						${web ? `<div><dt>Address</dt><dd>${esc(envAddress(a))}<a class="link small" href="#/app/${a.id}/domains">Add your own domain</a></dd></div>` : ''}
						<div><dt>${a.source === 'image' ? 'Image' : 'Code'}</dt><dd class="${a.source === 'image' ? 'mono' : ''}">${a.source === 'image' ? esc(a.image) + ':' + esc(a.tag) : `${esc(a.repo)}<span class="note">Deploys on every push to <code>${esc(a.branch)}</code></span>`}</dd></div>
						<div><dt>Server</dt><dd><a href="#/server/${envServer(a)}">${esc(envServer(a))}</a><span class="note">${fmtMb(envHeldNow(a))} of ${fmtMb(srvOf(envServer(a)).ramMb)} set aside</span></dd></div>
						<div><dt>Variables</dt><dd><a href="#/app/${a.id}/variables">${vars.length}, ${empty.length ? empty.length + ' empty' : 'all set'}</a></dd></div>
						<div><dt>The Stackstead way</dt><dd><a href="#/app/${a.id}/way">${todo.length ? plural(todo.length, 'To do', 'To do') + ' left' : 'Follows it'}</a></dd></div>
					</dl>
				</section>
			</aside>
		</div>
	</div>`
}

function tabOverview(a) {
	// V7, version c (#1039). Four layers, each answering one question, nothing boxed twice:
	// 1. Does it need me? One flat strip with the fix in it, or one quiet line when it is fine.
	// 2. How is it doing? Four real charts; the big number is now, the line is the period.
	// 3. What is it and what happened? The parts map beside one line of time.
	// 4. What is it made of? One strip of facts across the width.
	const sel = partOf(a, S.ui.selPart[a.id])
	const r = S.ui.range
	const own = a.parts.filter((p) => !p.external)
	const up = own.filter((p) => p.status === 'running').length
	const web = a.parts.some((p) => p.public)
	const probs = S.problems.filter((p) => p.app === a.id && curEnv(a) === 'production')
	const open = probs.filter((p) => !S.fixed[p.id])
	const failing = a.id === 'telema' && !S.fixed['p-oom']
	const ld = envLd(a, liveDep(a.id))
	const vars = varsOf(a)
	const empty = vars.filter((v) => v.from === 'empty')
	const todo = a.todo.filter((t) => !t.done)
	const keeps = a.parts.filter((p) => p.managed || p.diskGb)
	const memUsed = own.reduce((n, p) => n + p.mem, 0), memLim = own.reduce((n, p) => n + p.memLimit, 0)
	// The change against the same hours yesterday, said in words: a percentage of a noisy line says little.
	const trend = (text, dir, bad) => `<span class="v7c-d ${bad ? 'is-bad' : ''}">${dir ? ic(dir === 'up' ? 'trendUp' : 'trendDown', 'sm') : ''}${text}</span>`
	const series = {
		req: () => (r === 'live' ? a._rh || wander(a.rps, a.rps * 0.08) : history('a-' + a.id, a.rps, a.rps * 0.15, r)),
		err: () => history('err-' + a.id, failing ? 1 : 0.1, failing ? 0.6 : 0.05, r),
		ms: () => history('ms-' + a.id, 60 + a.name.length * 4, 7, r),
		mem: () => history('mem-' + a.id, memUsed, memUsed * 0.05, r),
	}
	const card = (o) => `<article class="v7c-card ${o.bad ? 'is-bad' : ''}">
		<p class="k">${o.k}</p>
		<p class="v num">${o.v}</p>
		${o.d}
		${o.n ? `<p class="n">${o.n}</p>` : ''}
		${chart(o.id, o.get, { h: 64, at: rangeAt(r), fill: o.bad ? 'var(--bad-soft)' : 'var(--brand-soft)', ...o.c })}
	</article>`

	const strip = probs.length
		? probs.map((p) => `<section class="v7c-alert is-${S.fixed[p.id] ? 'done' : p.tone === 'bad' ? 'bad' : 'warn'}" aria-label="Needs you">${problemHTML(p)}</section>`).join('')
		: `<p class="v7c-fine">${dotFor('ok')}<b>${esc(a.name)} is healthy.</b><span>Every part answers its health check${ld ? `, live on <span class="mono">${esc(ld.commit)}</span> since ${agoText(ld.at)}` : ''}.</span></p>`

	const charts = `<section class="v7c-how">
		<div class="sec-h"><h2 class="h2">How it is doing</h2>
			<div class="row-flex" style="gap:14px">${segHTML('homeRange', [['live', 'Live'], ['24h', '24 hours'], ['7d', '7 days']], r, 'sm')}<a class="more-link" href="#/app/${a.id}/metrics">Every chart ${ic('arrow', 'sm')}</a></div></div>
		<div class="v7c-charts">
			${web ? card({ k: 'Requests a minute', v: live('arpm', a.id), d: trend('Up 8% on yesterday', 'up'), id: 'v7c-rq-' + a.id, get: series.req, c: { fmt: (v) => fmtNum(v * 60) + ' a minute' } }) : ''}
			${web ? card({ k: 'Failed', v: `${failing ? '1.0' : '0.1'}<small>%</small>`, d: failing ? trend('Up from 0.1% yesterday', 'up', true) : trend('Same as yesterday'), id: 'v7c-err-' + a.id, get: series.err, bad: failing, c: { color: failing ? 'var(--bad)' : 'var(--ink-3)', fmt: (v) => v.toFixed(2) + '% failed' }, n: failing ? 'All on /api/clusters, since Worker started stopping' : '' }) : ''}
			${web ? card({ k: 'Half answer within', v: `${40 + a.name.length * 6}<small>ms</small>`, d: trend('4 ms quicker than yesterday', 'down'), id: 'v7c-ms-' + a.id, get: series.ms, c: { color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => Math.round(v) + ' ms' } }) : ''}
			${card({ k: 'Memory', v: `${fmtMb(memUsed)}<small>of ${fmtMb(memLim)}</small>`, d: failing ? trend('Worker hit its limit 3 times today', 'up', true) : trend('Same as yesterday'), id: 'v7c-mem-' + a.id, get: series.mem, c: { color: 'var(--ink-2)', fill: 'var(--fill)', max: memLim * 1.08, limit: memLim, fmt: fmtMb } })}
		</div>
	</section>`

	const events = [
		...depsOf(a.id).slice(0, 5).map((d) => ({ at: d.at, icon: depIcon(d), t: esc(d.msg), m: `${{ running: 'Deploying', failed: 'Failed at ' + (d.failedAt || 'Build'), live: 'Live', done: 'Replaced', cancelled: 'Cancelled' }[d.status]} <span class="mono">${esc(d.commit)}</span>`, href: '#/deploy/' + d.id })),
		...open.map((p) => ({ at: p.at, icon: ic(p.tone === 'bad' ? 'alert' : 'warn', p.tone === 'bad' ? 'bad-t' : 'warn-t'), t: esc(p.title), m: 'Still open', href: '#/alerts' })),
		...(keeps.length ? [{ at: S.backups.lastAt, icon: ic('okc', 'ok-t'), t: 'Backed up', m: keeps.map((p) => esc(p.name)).join(', '), href: '#/backups' }] : []),
	].sort((x, y) => y.at - x.at).slice(0, 7)

	const fact = (k, v, n = '') => `<div><dt>${k}</dt><dd>${v}</dd>${n ? `<dd class="n">${n}</dd>` : ''}</div>`
	const facts = `<dl class="v7c-facts" aria-label="What ${esc(a.name)} is made of">
		${fact('Address', web ? esc(envAddress(a)) : 'None, kept private', web ? `HTTPS, renewed by itself · <a class="link" href="#/app/${a.id}/domains">Add a domain</a>` : '')}
		${a.source === 'image'
			? fact('Image', `<span class="mono">${esc(a.image)}:${esc(a.tag)}</span>`, `<a class="link" href="#/app/${a.id}/settings/code">Change</a>`)
			: fact('Code', esc(a.repo), `Deploys on every push to <code>${esc(a.branch)}</code>`)}
		${fact('Server', `<a href="#/server/${envServer(a)}">${esc(envServer(a))}</a>`, `${fmtMb(envHeldNow(a))} of ${fmtMb(srvOf(envServer(a)).ramMb)} set aside`)}
		${keeps.length ? fact('Backups', `Last night, ${clock(S.backups.lastAt)}`, `Kept 14 nights · <button class="link" data-act="backupNow" data-a="${a.id}">Back up now</button>`) : ''}
		${fact('Variables', `<a href="#/app/${a.id}/variables">${vars.length} set</a>`, empty.length ? `<span class="warn-t">${empty.length} empty</span>` : 'None empty')}
		${fact(`The Stackstead way ${hint('How ' + a.name + ' fits what Stackstead expects of an app, and what Stackstead does for it. Something to finish once, not to watch, so it is here and not a tab.')}`, `<a href="#/app/${a.id}/way-2">${todo.length ? plural(todo.length, 'To do', 'To do') + ' left' : 'Follows it'}${a.exceptions.length ? ', ' + plural(a.exceptions.length, 'exception') : ''}</a>`, todo[0] ? `Next: ${esc(todo[0].t)}` : a.exceptions.length ? `Kept on purpose: ${esc(a.exceptions[0].t)}` : `${a.todo.length} of ${a.todo.length} done`)}
	</dl>`

	return `<div class="v7c">
		${strip}
		${typeof env7Overview === "function" ? env7Overview(a) : ""}
		${charts}
		<div class="v7-grid v7c-grid">
			<section class="v7-map">
				<div class="sec-h"><h2 class="h2">Its parts <span class="sub num">${up} of ${own.length} running</span></h2>
					<a class="more-link" href="#/app/${a.id}/settings/parts">Sizes and copies ${ic('arrow', 'sm')}</a></div>
				${partsMap(a)}
				${sel ? partDetail(a, sel) : ''}
			</section>
			<section class="v7c-time">
				<div class="sec-h"><h2 class="h2">What happened</h2><a class="more-link" href="#/app/${a.id}/deployments">Every deploy ${ic('arrow', 'sm')}</a></div>
				<ol class="v7-time">${events.map((e) => `<li><span class="ic">${e.icon}</span><a href="${e.href}"><b>${e.t}</b><span>${e.m}</span></a><time>${agoText(e.at)}</time></li>`).join('')}</ol>
			</section>
		</div>
		<section class="v7c-made"><h2 class="h2">What it is made of</h2>${facts}</section>
	</div>`
}
ACT.backupNow = (id) => { const a = appOf(id); toast('Backing up ' + a.name, 'About a minute. It lands in R2 beside last night’s.', 'brand'); setTimeout(() => toast(a.name + ' backed up', 'Kept 14 nights, like the nightly ones.'), 3200) }

// ---------------------------------------------------------------- deployments
function depIcon(d) {
	return d.status === 'running' ? ic('spin', 'spin brand-t') : d.status === 'failed' ? ic('badc', 'bad-t') : d.status === 'cancelled' ? ic('ban', 'muted') : d.status === 'live' ? ic('okc', 'ok-t') : ic('okc', 'muted')
}
function depRow(d, open, withApp) {
	const a = appOf(d.app)
	const word = { running: '<span class="brand-t">Deploying</span>', failed: `<span class="bad-t">Failed at ${d.failedAt || 'Build'}</span>`, live: '<span class="ok-t">Live</span>', done: 'Replaced', cancelled: 'Cancelled' }[d.status]
	const isOpen = open || S.ui.openDep === d.id || d.status === 'running'
	return `<div class="dep">
		<div class="dep-top">${depIcon(d)}
			<button style="flex:1;min-width:0;text-align:left" data-act="openDep" data-a="${d.id}" aria-expanded="${isOpen}">
				<p class="dep-t">${withApp ? `<span class="muted" style="font-weight:500">${esc(a.name)}</span> ` : ''}${esc(d.msg)}</p>
				<p class="dep-m">${word}<span class="mono">${esc(d.commit)}</span><span>${d.by === 'you' ? 'you' : d.by === 'push' ? 'a push to ' + esc(a.branch) : esc(d.by)}, ${when(d.at)}</span>${d.took ? `<span>took ${dur(d.took)}</span>` : d.status === 'running' ? `<span class="mono">${live('elapsed', d.id)}</span>` : ''}</p>
			</button>
			<span class="row-flex" style="gap:6px">
				${d.status === 'running' ? `<button class="btn sm" data-act="cancelDep" data-a="${d.id}">Cancel</button>` : ''}
				${d.status === 'failed' ? `<button class="btn ghost sm ai" data-act="explainDep" data-a="${d.id}">${ic('sparkle')}Explain</button>${d.app === 'beleteye' && !S.fixed['p-build'] && d === depsOf('beleteye')[0] ? `<button class="btn sm primary" data-act="fixBuild">Give builds 2 GB and retry</button>` : ''}` : ''}
				${d.status === 'done' ? `<button class="btn ghost sm" data-act="rollback" data-a="${d.id}">${ic('undo')}Roll back to this</button>` : ''}
				<a class="btn ghost sm" href="#/deploy/${d.id}" title="Every step, every part, and the whole log">The whole deploy${ic('right')}</a>
			</span>
		</div>
		${isOpen ? `<div data-dep="${d.id}">${depBody(d, true)}</div>` : ''}
	</div>`
}
function tabDeploys(a) {
	const deps = depsOf(a.id)
	return `<div class="row-flex" style="justify-content:space-between">
			<p class="muted">${a.source === 'image' ? 'Runs ' + esc(a.image) + ':' + esc(a.tag) + '. ' + esc(sLabel(a, sLines('app', a, SETTINGS.app[0]).find((l) => l.k === 'newer'), sVal('app', a, sLines('app', a, SETTINGS.app[0]).find((l) => l.k === 'newer')))) + '.' : sVal('app', a, sLines('app', a, SETTINGS.app[0]).find((l) => l.k === 'auto')) ? 'Every push to <code>' + esc(a.branch) + '</code> deploys by itself, once GitHub’s checks pass.' : 'Deploys only when you press Deploy.'} Times in ${tzOffset()}.</p>
			<button class="btn primary" data-act="deploy" data-a="${a.id}" ${running().some((d) => d.app === a.id) ? 'disabled' : ''}>${ic('rocket')}Deploy ${esc(a.branch)}</button>
		</div>
		<div style="margin-top:8px">${deps.map((d) => depRow(d)).join('') || '<p class="empty">No deploys yet.</p>'}</div>`
}

// ---------------------------------------------------------------- metrics
ACT.metricPart = (p) => { S.ui.metricPart = p; render() }
ACT.metricCmp = (v) => { S.ui.cmp = v; render() }
ACT.suggestAlert = () => toast('Add a limit', 'Tell me when requests go above 580 a minute for 5 minutes.', 'brand')
function tabMetrics(a) {
	const r = S.ui.range
	const ps = a.parts.filter((p) => !p.external)
	const web = a.parts.some((p) => p.public)
	const ser = (key, p, kind) => (r === 'live' ? () => p.hist[kind] : () => history(key, kind === 'cpu' ? p.cpu : p.mem, kind === 'cpu' ? Math.max(0.5, p.cpu * 0.15) : p.mem * 0.04, r))
		// Compare with the period before: a dashed line on the Requests chart, and a box when a point doubled the median.
		const cmp = S.ui.cmp || 'just', on = r !== 'live' && cmp === 'against'
		const pair = r === '7d' ? [['just', 'Just this week'], ['against', 'Against the week before']] : [['just', 'Just today'], ['against', 'Against yesterday']]
		const reqNow = r === 'live' ? a._rh || [] : history('a-' + a.id, a.rps, a.rps * 0.15, r)
		// The drawing always shows one spike on Telema, so Suggest an alert can be seen.
		if (a.id === 'telema' && r !== 'live' && reqNow.length > 4) { const m0 = [...reqNow].sort((x, y) => x - y)[Math.floor(reqNow.length / 2)]; reqNow[Math.floor(reqNow.length * 0.6)] = m0 * 2.4 }
		const prev = on ? history('p-' + a.id, a.rps, a.rps * 0.15, r) : null
		const mx = prev ? Math.max(...reqNow, ...prev) * 1.18 : null
		const dashed = (ys, max, h) => `<svg viewBox="0 0 100 ${h}" preserveAspectRatio="none" style="position:absolute;left:0;top:0;width:100%;height:${h}px;pointer-events:none"><polyline points="${ys.map((v, i) => `${((i / (ys.length - 1)) * 100).toFixed(2)},${(h - (v / max) * (h - 4) - 1).toFixed(2)}`).join(' ')}" fill="none" stroke="var(--ink-3)" stroke-width="1.5" stroke-dasharray="4 4" vector-effect="non-scaling-stroke"/></svg>`
		const sorted = [...reqNow].sort((x, y) => x - y), med = sorted[Math.floor(sorted.length / 2)] || 0
		let pk = 0
		reqNow.forEach((v, i) => { if (v > reqNow[pk]) pk = i })
		const stepMs = r === 'live' ? 2000 : (r === '24h' ? 86400000 : 7 * 86400000) / Math.max(1, reqNow.length - 1)
		const spike = med > 0 && reqNow[pk] >= 2 * med ? `<div class="sugg" style="margin-top:14px">${ic('sparkle')}<div class="w"><b>Requests more than doubled at ${clock(Date.now() - (reqNow.length - 1 - pk) * stepMs)}</b>, to ${fmtNum(reqNow[pk] * 60)} a minute, then went back.</div><button class="btn sm" data-act="suggestAlert">Suggest an alert</button></div>` : ''
		const legend = `<p class="small muted" style="margin-top:8px"><i style="display:inline-block;width:14px;border-top:2px solid var(--brand);vertical-align:middle;margin-right:5px"></i>Today &nbsp;·&nbsp; <i style="display:inline-block;width:14px;border-top:2px dashed var(--ink-3);vertical-align:middle;margin:0 5px 0 0"></i>${r === '7d' ? 'The week before' : 'Yesterday'}, same hours</p>`
	return `<div class="row-flex" style="justify-content:space-between">
			<div class="row-flex" style="gap:10px">${segHTML('homeRange', [['live', 'Live'], ['24h', '24 hours'], ['7d', '7 days']], r)}${r === 'live' ? '' : segHTML('metricCmp', pair, cmp, 'sm')}</div>
			<span class="small muted">Point at a line for its value. Times in ${tzOffset()}.</span>
		</div>
		${web ? `<div class="cols-2" style="margin-top:26px">
			<div><p class="h2">Requests <span class="sub">a minute</span></p><div style="margin-top:10px;position:relative">${chart('m-req-' + a.id, r === 'live' ? () => a._rh || [] : () => history('a-' + a.id, a.rps, a.rps * 0.15, r), { h: 90, axis: rangeAxis(r), fmt: (v) => fmtNum(v * 60), at: rangeAt(r), max: mx })}${on ? dashed(prev, mx, 90) : ''}</div>${on ? legend : ''}${spike}</div>
			<div><p class="h2">Half answer within <span class="sub">ms</span></p><div style="margin-top:10px">${chart('m-ms-' + a.id, () => history('ms-' + a.id, 60 + a.name.length * 4, 7, r), { h: 90, axis: rangeAxis(r), color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => Math.round(v) + ' ms', at: rangeAt(r) })}</div></div>
		</div>` : ''}
		<div class="sec">
			<div class="lines">${ps.map((p) => `<div style="display:grid;grid-template-columns:170px minmax(0,1fr) minmax(0,1fr);gap:28px;padding:16px 0;align-items:center" class="mrow">
				<div><p class="row-flex" style="gap:7px;font-weight:600;flex-wrap:nowrap">${ic(partIcon(p), 'sm')}${esc(p.name)}</p><p class="small muted">${esc(p.tech)}</p></div>
				<div><p class="small muted row-flex" style="justify-content:space-between">CPU <b class="num" style="color:var(--ink)" data-b="pcpu:${a.id}|${p.id}">${BIND.pcpu(a.id + '|' + p.id)}</b></p>${chart('mc-' + a.id + p.id + r, ser('c' + a.id + p.id, p, 'cpu'), { h: 44, color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => v.toFixed(0) + '%', at: rangeAt(r) })}</div>
				<div><p class="small muted row-flex" style="justify-content:space-between">Memory, of ${fmtMb(p.memLimit)} <b class="num" style="color:var(--ink)">${live('pmemv', a.id + '|' + p.id)}</b></p>${chart('mm-' + a.id + p.id + r, ser('m' + a.id + p.id, p, 'mem'), { h: 44, color: p.status === 'failing' ? 'var(--bad)' : 'var(--ink-2)', fill: 'var(--fill)', max: p.memLimit * 1.08, limit: p.memLimit, fmt: (v) => fmtMb(v), at: rangeAt(r) })}</div>
			</div>`).join('')}</div>
		</div>`
}
BIND.pmemv = (k) => { const [a, p] = k.split('|'); return fmtMb(partOf(appOf(a), p).mem) }

// ---------------------------------------------------------------- logs
function logLine(aid, l, compact) {
	const a = appOf(aid), p = partOf(a, l.part)
	const t = new Date(l.t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit', hour12: false })
	const cls = l.lvl === 'error' ? 'e' : l.lvl === 'warn' ? 'w' : ''
	return `<div class="ln"><span class="t">${t}</span>${compact ? '' : `<span class="b" style="min-width:86px">${esc(p ? p.name.split(' ')[0].toLowerCase() : l.part)}</span>`}<span class="${cls}">${esc(l.text)}</span>${l.lvl !== 'info' && !compact ? `<button class="x" data-act="explainLog" data-a="${esc(l.text)}">${ic('sparkle', 'sm')} Explain</button>` : ''}</div>`
}
BIND.logs = (aid) => {
	let L = S.ui.logPaused && S.ui.logFrozen ? S.ui.logFrozen : S.logs[aid] || []
	if (S.ui.logPart !== 'all') L = L.filter((l) => l.part === S.ui.logPart)
	if (S.ui.logLvl === 'warn') L = L.filter((l) => l.lvl !== 'info')
	if (S.ui.logLvl === 'error') L = L.filter((l) => l.lvl === 'error')
	const q = S.ui.logQ.trim().toLowerCase()
	if (q) L = L.filter((l) => l.text.toLowerCase().includes(q))
	return L.slice(-160).map((l) => logLine(aid, l)).join('') || '<span class="t">No lines match.</span>'
}
ACT.logPart = (p) => { S.ui.logPart = p; render(); scrollLogs() }
ACT.logLvl = (l) => { S.ui.logLvl = l; render(); scrollLogs() }
ACT.logCount = (v) => { const [pid, lvl] = v.split('|'); S.ui.logPart = pid; S.ui.logLvl = lvl; render(); scrollLogs() }
INPUT.logQ = (v) => { S.ui.logQ = v; refreshLive() }
ACT.logPause = () => { S.ui.logPaused = !S.ui.logPaused; S.ui.logFrozen = S.ui.logPaused ? (S.logs[R.id] || []).slice() : null; render() }
function scrollLogs() { const el = $('#logbox'); if (el) el.scrollTop = el.scrollHeight }
// The sample hour for the bar: matches a 2-minute slot, and the errors among them. Made up, the same each time.
const LOG_HOUR_ALL = [2, 1, 3, 2, 4, 3, 2, 5, 3, 2, 2, 4, 6, 9, 6, 3, 2, 2, 3, 2, 4, 3, 2, 2, 3, 3, 4, 3, 2, 2]
const LOG_HOUR_ERR = [0, 0, 0, 0, 1, 0, 0, 1, 0, 0, 0, 0, 2, 5, 1, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 2, 0, 0, 0, 0]
function logHourHTML(ps) {
	const mx = Math.max(...LOG_HOUR_ALL)
	const bars = LOG_HOUR_ALL.map((v, i) => `<i style="flex:1;height:${(v / mx) * 100}%;border-radius:2px 2px 0 0;background:${LOG_HOUR_ERR[i] > v / 2 ? 'var(--bad)' : 'var(--line-2)'}"></i>`).join('')
	const counts = ps.map((p) => {
		const e = p.kind === 'worker' ? 12 : p.status === 'failing' ? 9 : 0, w = p.kind === 'cache' ? 3 : p.kind === 'db' ? 2 : 0
		const label = e ? `${e} errors in ${esc(p.name)}` : w ? `${w} warnings in ${esc(p.name)}` : `0 in ${esc(p.name)}`
		return `<button class="btn ghost xs" data-act="logCount" data-a="${p.id}|${e ? 'error' : w ? 'warn' : 'all'}">${label}</button>`
	}).join('')
	return `<div style="margin-top:14px">
			<div style="display:flex;align-items:flex-end;gap:3px;height:54px">${bars}</div>
			<p class="small muted" style="margin-top:4px">13:00 · Matches over the last hour, red where most are errors · now</p>
			<div class="row-flex" style="gap:8px;flex-wrap:wrap;margin-top:8px">${counts}</div>
		</div>`
}
function tabLogs(a) {
	const ps = a.parts.filter((p) => !p.external)
	if (S.ui.logPart !== 'all' && !partOf(a, S.ui.logPart)) S.ui.logPart = 'all'
	afterRender.push(scrollLogs)
	return `<div class="row-flex" style="gap:10px 14px">
			${segHTML('logPart', [['all', 'Every part'], ...ps.map((p) => [p.id, esc(p.name)])], S.ui.logPart, 'sm')}
			${segHTML('logLvl', [['all', 'All'], ['warn', 'Warnings'], ['error', 'Errors']], S.ui.logLvl, 'sm')}
			<label class="searchbox" style="flex:1;min-width:160px">${ic('search', 'sm')}<input id="logq" class="input" style="height:32px" placeholder="Find in the logs" value="${esc(S.ui.logQ)}" data-in="logQ"></label>
			<button class="btn sm" data-act="logPause">${ic(S.ui.logPaused ? 'play' : 'pause')}${S.ui.logPaused ? 'Follow' : 'Pause'}</button>
		</div>
		${S.ui.logPart === 'all' ? logHourHTML(ps) : ''}
			<div class="term logs-box" id="logbox" style="margin-top:12px" data-b="logs:${a.id}">${BIND.logs(a.id)}</div>
		<p class="small muted" style="margin-top:8px">${S.ui.logPaused ? 'Paused. New lines wait until you press Follow.' : 'Live.'} Kept 14 days. Times in ${tzOffset()}. Point at a warning for Explain.</p>`
}

// ---------------------------------------------------------------- terminal
ACT.termPart = (p) => { S.ui.termPart[R.id] = p; render() }
function term(key) { return (S.ui.terms[key] = S.ui.terms[key] || { lines: [], hist: [], hi: 0 }) }
function termPrompt(a, p) { return p.kind === 'db' ? a.id + '=# ' : p.kind === 'cache' ? '127.0.0.1:6379> ' : 'root@' + a.id + '-' + p.id + '-1:/app# ' }
function tabTerminal(a) {
	const ps = a.parts.filter((p) => !p.external && p.status !== 'stopped')
	const pid = partOf(a, S.ui.termPart[a.id]) ? S.ui.termPart[a.id] : ps[0].id
	const p = partOf(a, pid), key = a.id + '/' + pid, T = term(key)
	if (!T.lines.length) T.lines.push({ c: 't', t: p.kind === 'db' ? 'psql (18.1). Connected to ' + a.id + ' as app. Type help.' : p.kind === 'cache' ? 'redis-cli 8.2. Type help.' : 'A shell inside ' + p.name.toLowerCase() + ' (copy 1 of ' + p.copies + '). Type help.' })
	afterRender.push(() => { const el = $('#term-in'); if (el) { el.focus({ preventScroll: true }); const b = $('#termbox'); b.scrollTop = b.scrollHeight } })
	return `<div class="row-flex" style="justify-content:space-between;gap:10px">
			${segHTML('termPart', ps.map((x) => [x.id, esc(x.name)]), pid, 'sm')}
			<span class="small muted">Opens inside the running part, on ${esc(a.server)}. Everything typed is in Activity.${p.kind === 'db' || p.kind === 'cache' ? '' : ' Files changed here go at the next deploy.'}</span>
		</div>
		<div class="term term-box" id="termbox" style="margin-top:12px" data-act="focusTerm">
				<div style="display:flex;justify-content:space-between;align-items:center;gap:10px;font:12.5px/1.4 Geist, system-ui, sans-serif;color:#9aa3b8;border-bottom:1px solid rgb(255 255 255 / .08);margin:-12px -16px 10px;padding:8px 16px"><span>${T.ended ? '○ Session ended' : '<span style="color:#7fd4a0">●</span> Connected · closes after 15 minutes without input'}</span>${T.ended ? '' : `<button class="btn ghost xs" data-act="termEnd" data-a="${key}" style="color:#eef">End</button>`}</div>
			${T.lines.map((l) => (l.stop ? stopBlock(l, key) : `<div class="${l.c || ''}" style="white-space:pre-wrap">${esc(l.t)}</div>`)).join('')}
			<div style="display:flex"><span class="g" style="white-space:pre">${esc(termPrompt(a, p))}</span><input id="term-in" data-enter="term" data-key="${key}" autocomplete="off" spellcheck="false" aria-label="Command"></div>
		</div>`
}
ACT.focusTerm = () => $('#term-in')?.focus()
// Commands that delete data, stopped before they run. Returns what they do, or '' for an ordinary command.
function dangerOf(c) {
	if (/^rm\s+-rf\s+\/app\/storage(\/|\s|$)/i.test(c)) return 'this deletes files in /app/storage, the files volume (1.2 GB)'
	if (/^rm\s+-rf\s+\/(\s|$)/i.test(c)) return 'this deletes every file in the part, the files volume (1.2 GB) included'
	if (/^drop\s+database\b/i.test(c)) return 'this drops a whole database, every table and row in it'
	if (/^drop\s+table\b/i.test(c)) return 'this drops a table, its rows included'
	if (/^truncate\b/i.test(c)) return 'this empties a table of every row'
	if (/^flushall\b/i.test(c)) return 'this deletes every key in every Redis database'
	return ''
}
function stopLine(T, danger, cmd) {
	T.n = (T.n || 0) + 1
	return { t: 'Stopped before it ran: ' + danger + ', and nothing undoes it from here.', stop: true, id: T.n, cmd }
}
function stopBlock(l, key) {
	const btn = 'margin-top:8px;margin-right:6px;color:#eef'
	return `<div style="margin:8px 0;border:1px solid #7a2c2c;background:rgb(255 80 80 / .08);border-radius:9px;padding:9px 11px;color:#ffd2d2;white-space:normal;font-family:Geist,system-ui,sans-serif;font-size:13px">${esc(l.t)}<br>
		<button class="btn ghost xs" style="${btn}" data-act="termStop" data-a="${key}|${l.id}|run">Run it anyway</button><button class="btn ghost xs" style="${btn}" data-act="termStop" data-a="${key}|${l.id}|leave">Leave it</button></div>`
}
ACT.termEnd = (key) => { const T = term(key); T.lines = [{ t: 'The session ended. Open a new one.', c: 't' }]; T.ended = true; render() }
ACT.termStop = (v) => {
	const [key, id, how] = v.split('|'), T = term(key), l = T.lines.find((x) => x.id === +id)
	if (!l || !l.stop) return
	l.stop = false
	const [aid, pid] = key.split('/'), a = appOf(aid), p = partOf(a, pid)
	if (how === 'run') {
		l.t += ' (ran after the warning; it is in Activity)'
		log(S.me.name, 'ran', l.cmd, a.name + ', ' + p.name)
		const out = termRun(a, p, l.cmd)
		if (out && out !== '__clear') T.lines.push({ t: out.text ?? out, c: out.c || '' })
	} else l.t += ' (left)'
	render()
}
ENTER.term = (v, el) => {
	const key = el.dataset.key, [aid, pid] = key.split('/'), a = appOf(aid), p = partOf(a, pid), T = term(key)
	if (T.ended) { T.ended = false; T.lines = [] }
		T.lines.push({ t: termPrompt(a, p) + v, c: '' })
	if (v.trim()) { T.hist.push(v); T.hi = T.hist.length }
	const danger = dangerOf(v.trim())
		const out = danger ? '' : termRun(a, p, v.trim())
	if (danger) T.lines.push(stopLine(T, danger, v.trim()))
		else if (out === '__clear') T.lines = []
	else if (out) T.lines.push({ t: out.text ?? out, c: out.c || '' })
	if (T.lines.length > 200) T.lines.splice(0, T.lines.length - 200)
	render()
}
function termHistory(el, dir, e) {
	const T = term(el.dataset.key)
	if (!T.hist.length) return
	e.preventDefault()
	T.hi = clamp(T.hi + dir, 0, T.hist.length)
	el.value = T.hist[T.hi] || ''
}
function termRun(a, p, c) {
	if (!c) return ''
	if (c === 'clear' || c === 'cls') return '__clear'
	if (p.kind === 'db') {
		if (c === 'help') return '\\dt  list tables     \\l  databases     select ...;  run a query     \\q  quit'
		if (c === '\\dt') return ' Schema |   Name    | Type  | Owner\n--------+-----------+-------+-------\n public | keywords  | table | app\n public | lists     | table | app\n public | projects  | table | app\n public | tasks     | table | app\n(4 rows)'
		if (c === '\\l') return ' ' + a.id + ' | app | UTF8 | en_US.utf8\n(1 row)'
		if (/^select count/i.test(c)) return ' count\n---------\n 1204331\n(1 row)'
		if (/^select/i.test(c)) return { text: 'This demo answers select count(*) only. The real terminal runs anything.', c: 't' }
		if (c === '\\q') return { text: 'This terminal stays in psql. Pick another part above for a shell.', c: 't' }
		return { text: 'ERROR:  syntax error at or near "' + c.split(' ')[0] + '"', c: 'e' }
	}
	if (p.kind === 'cache') {
		if (c.toLowerCase() === 'ping') return 'PONG'
		if (/^info/i.test(c)) return '# Memory\nused_memory_human:' + fmtMb(p.mem) + '\nmaxmemory_human:' + fmtMb(p.memLimit)
		if (/^keys/i.test(c)) return '1) "bull:keywords:wait"\n2) "bull:keywords:active"\n3) "session:18"'
		return c === 'help' ? 'ping, info memory, keys *' : { text: "(error) ERR unknown command '" + c + "'", c: 'e' }
	}
	const env = varsOf(a).map((v) => v.k + '=' + (v.secret ? '••••••' : v.v)).join('\n')
	const cmds = {
		help: 'ls, pwd, whoami, env, node -v, ps, df -h, free -m, uptime, cat package.json, curl localhost:' + (p.port || 3000) + '/healthz, clear',
		ls: 'Dockerfile  node_modules  package.json  public  .next  prisma  src',
		pwd: '/app', whoami: 'node', env, 'printenv': env,
		'node -v': 'v22.11.0',
		ps: '  PID USER  TIME  COMMAND\n    1 node  2:14  node ' + (p.kind === 'worker' ? 'dist/worker.js' : 'server.js'),
		'df -h': 'Filesystem  Size  Used Avail Use% Mounted on\noverlay     160G  ' + Math.round(srvOf(a.server).diskUsed) + 'G   ' + Math.round(srvOf(a.server).diskGb - srvOf(a.server).diskUsed) + 'G  ' + diskPct(srvOf(a.server)) + '% /',
		'free -m': '       total   used   free\nMem:   ' + p.memLimit + '   ' + Math.round(p.mem) + '   ' + Math.round(p.memLimit - p.mem) + '   (its limit, not the server’s)',
		uptime: ' up 2:13,  load average: 0.21, 0.18, 0.16',
		'cat package.json': '{\n  "name": "' + a.id + '",\n  "scripts": { "build": "next build", "start": "next start" }\n}',
	}
	if (cmds[c] !== undefined) return cmds[c]
	if (/^curl .*healthz/.test(c)) return p.kind === 'web' ? '{"ok":true}' : { text: 'curl: (7) Failed to connect: ' + p.name + ' has no port', c: 'e' }
	if (/^(rm|shutdown|reboot)/.test(c)) return { text: 'Not in the demo. In the real terminal this runs, and is written to Activity.', c: 'w' }
	return { text: 'sh: ' + c.split(' ')[0] + ': not found (the demo knows: help)', c: 'w' }
}

// ---------------------------------------------------------------- variables
function varsOf(a) {
	if (S.vars[a.id]) return S.vars[a.id]
	const v = []
	const pg = a.parts.find((p) => p.kind === 'db' && p.managed), rd = a.parts.find((p) => p.kind === 'cache')
	if (pg) v.push({ k: 'DATABASE_URL', from: 'stackstead', note: 'From ' + pg.name, secret: true, v: 'postgres://app:••••@' + a.id + '-pg:5432/' + a.id })
	if (rd) v.push({ k: 'REDIS_URL', from: 'stackstead', note: 'From ' + rd.name, secret: true, v: 'redis://' + a.id + '-' + rd.id + ':6379' })
	if (a.parts.some((p) => p.public)) v.push({ k: 'PUBLIC_URL', from: 'stackstead', note: 'Its address', v: 'https://' + a.address })
	v.push({ k: 'PORT', from: 'stackstead', note: 'Each part with a port', v: String(a.parts.find((p) => p.port && isCompute(p))?.port || 3000) })
	v.push({ k: 'STACKSTEAD_APP', from: 'stackstead', note: 'Who it is', v: a.id }, { k: 'STACKSTEAD_PART', from: 'stackstead', note: 'Per part', v: a.parts[0].id }, { k: 'STACKSTEAD_ENVIRONMENT', from: 'stackstead', note: 'Which copy', v: 'production' })
	v.push({ k: 'LOG_LEVEL', from: 'default', v: 'info' })
	if (a.id === 'pinney' || a.id === 'biobele') v.push({ k: 'ANTHROPIC_API_KEY', from: 'you', secret: true, v: 'sk-ant-••••••••' })
	S.vars[a.id] = v
	return v
}
ACT.varShow = (k) => { S.ui.varShow[k] = !S.ui.varShow[k]; render() }
ACT.varEdit = (k) => { S.ui.varEdit = k; render(); setTimeout(() => $('#varedit')?.focus(), 20) }
ACT.varCancel = () => { S.ui.varEdit = null; render() }
ACT.varSave = () => {
	const [aid, k] = S.ui.varEdit.split('|'), a = appOf(aid), v = varsOf(a).find((x) => x.k === k)
	const val = $('#varedit').value
	const old = { v: v.v, from: v.from }
	v.v = val
	if (v.from === 'empty' && val) v.from = 'you'
	S.ui.varEdit = null
	stage(aid, 'var.' + k, k, v.secret ? 'a new value' : val)
	S.pending[aid][S.pending[aid].length - 1].undo = () => Object.assign(v, old)
	render()
}
ENTER.varedit = () => ACT.varSave()
ACT.varAdd = (aid) => {
	const k = ($('#newvar-k').value || '').trim().toUpperCase().replace(/[^A-Z0-9_]/g, '_'), val = $('#newvar-v').value
	if (!k) { $('#newvar-k').focus(); return }
	const a = appOf(aid), list = varsOf(a)
	if (list.some((x) => x.k === k)) { toast(k + ' is already set', 'Change it in its line.', 'warn'); return }
	list.push({ k, from: 'you', v: val, fresh: true })
	stage(aid, 'var.' + k, k, 'added')
	S.pending[aid][S.pending[aid].length - 1].undo = () => S.vars[aid].splice(S.vars[aid].findIndex((x) => x.k === k), 1)
	render()
}
ENTER.newvar = () => ACT.varAdd(R.id)
function tabVars(a) {
	const list = varsOf(a)
	const groups = [
		['stackstead', 'Set by Stackstead', 'Made from its parts and its address. They follow by themselves: move the database and DATABASE_URL follows.'],
		['you', 'Yours', ''],
		['default', 'Keep their defaults', 'From .env.example.'],
		['empty', 'Empty', 'Left empty on purpose; the app runs without them.'],
	]
	const row = (v) => {
		const key = a.id + '|' + v.k
		const shown = !v.secret || S.ui.varShow[key]
		const editing = S.ui.varEdit === key
		const val = v.v === '' ? '<span class="muted">Empty</span>' : `<span class="mono" style="overflow-wrap:anywhere">${esc(shown ? v.v : '••••••••••••')}</span>`
		return `<div class="vrow">
			<div><span class="mono" style="font-weight:500">${esc(v.k)}</span>${v.note ? `<span class="block tiny muted" style="display:block">${esc(v.note)}</span>` : ''}</div>
			<div class="row-flex" style="justify-content:space-between;flex-wrap:nowrap;gap:10px">${editing ? `<input id="varedit" class="input mono" style="height:32px" value="${esc(v.v)}" data-enter="varedit" placeholder="${v.from === 'empty' ? 'Paste it here' : ''}"><button class="btn sm primary" data-act="varSave">Save</button><button class="btn sm ghost" data-act="varCancel">Cancel</button>`
				: `<span style="min-width:0">${val}</span><span class="row-flex" style="gap:2px;flex-wrap:nowrap">${v.secret && v.v ? `<button class="btn ghost icon sm" data-act="varShow" data-a="${key}" aria-label="${shown ? 'Hide' : 'Show'}" data-tip="${shown ? 'Hide' : 'Show the value'}">${ic(shown ? 'eyeoff' : 'eye')}</button>` : ''}${v.from === 'stackstead' ? `<span class="btn ghost icon sm" data-tip="Set by Stackstead; it follows its part">${ic('lock')}</span>` : `<button class="btn ghost sm" data-act="varEdit" data-a="${key}">${v.from === 'empty' ? 'Set' : 'Change'}</button>`}</span>`}
			</div>
		</div>`
	}
	return `<div class="row-flex" style="justify-content:space-between">
			<p class="muted" style="max-width:620px">${list.length} variables, given to every part. Secrets are sealed, and never shown to the assistant. A change waits for the next deploy.</p>
		</div>
		${groups.map(([k, name, note]) => { const g = list.filter((v) => v.from === k); return g.length ? `<section class="sec" style="margin-top:28px"><h2 class="h2">${name} <span class="sub num">${g.length}</span>${note ? hint(note) : ''}</h2><div style="margin-top:4px">${g.map(row).join('')}</div></section>` : '' }).join('')}
		<section class="sec" style="margin-top:28px"><h2 class="h2">Add one</h2>
			<div class="row-flex" style="margin-top:10px;flex-wrap:wrap"><input id="newvar-k" class="input mono" style="width:220px" placeholder="NAME" data-enter="newvar"><input id="newvar-v" class="input mono" style="flex:1;min-width:180px" placeholder="value" data-enter="newvar"><button class="btn" data-act="varAdd" data-a="${a.id}">${ic('plus')}Add</button></div>
		</section>`
}

// ---------------------------------------------------------------- domains
ACT.domUpload = (v) => { const [aid, i, mb] = v.split('|'); const d = domainsOf(appOf(aid))[+i]; d.upload = +mb; toast('Uploads up to ' + (+mb ? fmtMb(+mb) : 'any size') + ' on ' + d.name, "Stackstead's proxy applies it at once. No deploy."); render() }
function domainsOf(a) {
	if (a._domains) return a._domains
	a._domains = a.parts.some((p) => p.public) ? [{ name: a.address, own: !a.address.endsWith('kraftysprouts.app'), renews: 20 + a.name.length * 4, upload: 100 }] : []
	if (a.id === 'telema') a._domains.push({ name: 'www.telema.app', own: true, renews: 58, upload: 100, redirect: true })
	return a._domains
}
ACT.domAdd = (aid) => {
	const v = ($('#newdom').value || '').trim().toLowerCase()
	if (!/^[a-z0-9.-]+\.[a-z]{2,}$/.test(v)) { toast('That does not look like a domain', 'Like app.example.com', 'warn'); return }
	S.ui.domCheck = { aid, name: v, state: 'wait' }
	render()
	setTimeout(() => { if (S.ui.domCheck?.name === v) { S.ui.domCheck.state = 'found'; render() } }, 3200)
	setTimeout(() => { if (S.ui.domCheck?.name === v) { domainsOf(appOf(aid)).push({ name: v, own: true, renews: 89, upload: 100 }); S.ui.domCheck = null; toast(v + ' is live', 'Certificate issued. It reaches Web.'); log(S.me.name, 'added the address', v, 'to ' + appOf(aid).name); render() } }, 5200)
}
ENTER.newdom = () => ACT.domAdd(R.id)
function tabDomains(a) {
	const ds = domainsOf(a)
	const web = a.parts.find((p) => p.public)
	if (!web) return `<p class="empty">${esc(a.name)} has no part reached from the internet, so it has no address.</p>`
	const dc = S.ui.domCheck && S.ui.domCheck.aid === a.id ? S.ui.domCheck : null
	return `<p class="muted">Each address reaches ${esc(web.name)} over HTTPS. Certificates are issued and renewed by themselves. The upload limit is per address, enforced by Stackstead’s proxy.</p>
		<div class="lines" style="margin-top:14px">${ds.map((d, i) => `<div class="line" style="flex-wrap:wrap">
			${ic('lock', 'ok-t')}
			<div style="flex:1;min-width:200px"><b>${esc(d.name)}</b><p class="small muted">${d.own ? 'Your domain' : 'Its Stackstead address'}${d.redirect ? ', sends visitors to ' + esc(a.address) : ''}. Certificate renews in ${d.renews} days.</p></div>
			${d.redirect ? '' : `<span class="small muted">Uploads up to ${hint('The largest request a visitor can send to this address. Happy’s nginx used to set 40 MB; now it is set here.')}</span>${segHTML('domUpload', [[a.id + '|' + i + '|10', '10 MB'], [a.id + '|' + i + '|40', '40 MB'], [a.id + '|' + i + '|100', '100 MB'], [a.id + '|' + i + '|1024', '1 GB']], a.id + '|' + i + '|' + d.upload, 'sm')}`}
		</div>`).join('')}</div>
		<section class="sec" style="margin-top:30px"><h2 class="h2">Add your own domain</h2>
			${dc ? `<div style="margin-top:12px"><p>Add this record where <b>${esc(dc.name)}</b>’s DNS is kept:</p>
				<div class="cmd"><span>${esc(dc.name)}  CNAME  ${esc(a.address)}</span><button class="btn xs" data-act="copy" data-what="DNS record" data-a="${esc(a.address)}">${ic('copy')}Copy</button></div>
				<p class="wait">${dc.state === 'wait' ? '<span class="radar"></span>Checking every few seconds. It usually takes a minute or two.' : ic('okc', 'ok-t') + 'Found it. Issuing the certificate…'}</p></div>`
			: `<div class="row-flex" style="margin-top:10px"><input id="newdom" class="input" style="max-width:340px" placeholder="app.example.com" data-enter="newdom"><button class="btn" data-act="domAdd" data-a="${a.id}">Add</button></div>`}
		</section>`
}

// ---------------------------------------------------------------- settings
function tabSettings(a, r) {
	const sug = a.parts.find((p) => p.status === 'failing')
	return (sug && !S.fixed['p-oom'] ? `<div class="sugg" style="margin-bottom:18px">${ic('sparkle')}<div class="w"><b>Suggested: ${esc(sug.name)} memory 1 GB</b><span>It stopped 3 times today at its ${fmtMb(sug.memLimit)} limit. ${esc(a.server)} has ${fmtMb(freeMb(srvOf(a.server)))} free.</span></div><button class="btn brand sm" data-act="fixOOM">Apply</button></div>` : '') +
		settingsPane('app', a, 'app/' + a.id + '/settings', r.sub)
}

// ---------------------------------------------------------------- the Stackstead way
ACT.tick = (v) => { const [aid, i] = v.split('|'), t = appOf(aid).todo[+i]; t.done = !t.done; if (t.done) toast('Ticked off', t.t); render() }
ACT.addTodo = (aid) => { const el = $('#newtodo'); if (!el.value.trim()) return el.focus(); appOf(aid).todo.push({ t: el.value.trim(), done: false }); render() }
ENTER.newtodo = () => ACT.addTodo(R.id)
ACT.keepExc = (v) => {
	const [aid, eid] = v.split('|'), a = appOf(aid), e = a.exceptions.find((x) => x.id === eid)
	if (!e || e.leaving) return
	const what = eid === 'nginx' ? 'nginx is removed and the proxy takes over its jobs' : 'ofelia is removed and schedule:run becomes a Scheduled part, every minute'
	confirmBox({
		title: 'Move ' + a.name + ' to the Stackstead way?', body: esc(what) + '. ' + (a.todo.some((t) => !t.done) ? 'Do its To do first, or something nginx did may stop: ' + esc(a.todo.find((t) => !t.done).t) + '.' : '') + ' It happens at the next deploy, so you can still discard it.', cta: 'Stage it',
		run: () => {
			e.leaving = true
			stage(aid, 'exc.' + eid, eid === 'nginx' ? 'Remove nginx' : 'Remove ofelia', 'the Stackstead way')
			const c = S.pending[aid][S.pending[aid].length - 1]
			c.undo = () => (e.leaving = false)
			c.onDeploy = () => {
				a.exceptions = a.exceptions.filter((x) => x !== e)
				if (eid === 'nginx') {
					a.parts = a.parts.filter((p) => p.kind !== 'proxy')
					const app = a.parts.find((p) => p.kind === 'web'); app.public = true
					a.todo = a.todo.map((t) => (t.t.startsWith('Then switch off') ? { ...t, done: true } : t))
				} else {
					const cron = partOf(a, 'cron')
					Object.assign(cron, { name: 'Scheduled', kind: 'job', tech: 'schedule:run every minute, by Stackstead', memLimit: 128, mem: 40 })
					a.todo = a.todo.map((t) => (t.t.startsWith('Move schedule:run') ? { ...t, done: true } : t))
				}
				toast(a.name + ' follows the Stackstead way', eid === 'nginx' ? 'nginx is gone; the proxy does its jobs.' : 'ofelia is gone; schedule:run is a Scheduled part.')
			}
			render()
		},
	})
}
function tabWay(a) {
	const done = a.todo.filter((t) => t.done).length
	const vars = ['PORT', 'PUBLIC_URL', 'STACKSTEAD_APP', 'STACKSTEAD_PART', 'STACKSTEAD_ENVIRONMENT'].concat(a.parts.some((p) => p.kind === 'db' && p.managed) ? ['DATABASE_URL'] : []).concat(a.parts.some((p) => p.kind === 'cache') ? ['REDIS_URL'] : [])
	const jobs = [
		['Address, HTTPS, routing', "Stackstead's proxy, certificates by themselves"],
		['Compression, security headers', 'The proxy: zstd and gzip; headers unless the app sends its own'],
		['Upload size', (domainsOf(a)[0]?.upload || 100) + ' MB, on its Addresses'],
		['Health', 'Checked before going live and every minute after'],
		['Copies, deploys, rollback', 'One switch at a time; any of the last 5 versions'],
		['Scheduled jobs', a.exceptions.some((e) => e.id === 'ofelia') ? 'Not yet: ofelia does it (an exception)' : 'Scheduled parts, alerted when one fails or is missed'],
		['Databases and backups', a.parts.some((p) => p.managed) ? 'Run by Stackstead, backed up nightly to R2' : 'No database'],
		['Logs and usage', 'Kept 14 days, with alerts'],
	]
	return `<div class="cols">
		<div style="min-width:0">
			<div class="way-score">${ring(done, a.todo.length)}<div><p class="h2" style="font-size:16px">${done} of ${a.todo.length} done</p><p class="muted" style="max-width:520px">What only ${esc(a.name)} can change to run the Stackstead way. Tick each as you reshape it.</p></div></div>
			<section class="sec" style="margin-top:22px"><h2 class="h2">To do</h2>
				<div style="margin-top:4px">${a.todo.map((t, i) => `<div class="todo ${t.done ? 'done' : ''}"><button class="tick ${t.done ? 'on' : ''}" data-act="tick" data-a="${a.id}|${i}" role="checkbox" aria-checked="${t.done}" aria-label="${esc(t.t)}">${ic('check')}</button><div style="flex:1;min-width:0"><p class="tt">${esc(t.t)}</p>${t.why && !t.done ? `<p class="small muted">${esc(t.why)}</p>` : ''}</div>${t.done ? '' : `<button class="btn ghost xs ai" data-act="ask" data-a="How do I finish ${esc(a.name)}'s To do?">${ic('sparkle')}How</button>`}</div>`).join('')}</div>
				<div class="row-flex" style="margin-top:10px"><input id="newtodo" aria-label="New setup task" class="input" style="flex:1" placeholder="Add a To do" data-enter="newtodo"><button class="btn" data-act="addTodo" data-a="${a.id}">Add</button></div>
			</section>
			<section class="sec"><h2 class="h2">Exceptions <span class="sub num">${a.exceptions.length}</span> ${hint('Something non-standard kept on purpose. It is marked here and counted on Home, so it is never the quiet default.')}</h2>
				${a.exceptions.length ? a.exceptions.map((e) => `<div class="todo">${ic('flag', 'warn-t')}<div style="flex:1;min-width:0"><p style="font-weight:500">${esc(e.t)}</p><p class="small muted">The Stackstead way: ${esc(e.standard)}</p></div>${e.leaving ? '<span class="tag brand">Goes at the next deploy</span>' : `<span class="row-flex small" style="gap:8px;flex-wrap:nowrap">Keep it ${sw(true, 'keepExc', a.id + '|' + e.id, 'Keep it')}</span>`}</div>`).join('') : `<p class="muted" style="margin-top:8px">None. ${esc(a.name)} does nothing Stackstead already does.</p>`}
			</section>
			<section class="sec"><h2 class="h2">What Stackstead does for ${esc(a.name)}</h2>
				<div class="jobs" style="margin-top:8px">${jobs.map(([j, h]) => `<div>${esc(j)}</div><div>${esc(h)}</div>`).join('')}</div>
			</section>
		</div>
		<aside class="side-col">
			<div class="blk"><p class="lbl">What ${esc(a.name)} gets</p><div class="row-flex" style="gap:6px;margin-top:4px">${vars.map((v) => `<code>${v}</code>`).join('')}</div><a class="link small" href="#/app/${a.id}/variables" style="display:inline-block;margin-top:8px">All its variables</a></div>
			<div class="blk"><p class="lbl">What every app does itself</p><p class="small" style="color:var(--ink-2);line-height:1.7">Listens on PORT. Answers /healthz quickly. Logs to its output. Stops cleanly on SIGTERM. Reads settings from variables. Keeps state only in its volumes. One process per part. Database changes as the release command. Sets its own cache headers.</p></div>
			<div class="blk"><button class="btn ghost sm ai" data-act="ask" data-a="What is the Stackstead way?">${ic('sparkle')}Ask about the standard</button></div>
		</aside>
	</div>`
}
