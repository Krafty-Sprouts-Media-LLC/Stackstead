// Stackstead demo v6: the engine. State, routing, rendering, live numbers,
// deploys that stream, and the shared pieces every screen uses.
//
// How a screen is drawn: each file in views/ adds a function to VIEWS that
// returns HTML for a route. render() draws the current one. Clicks go through
// one listener: an element with data-act="name" runs ACT.name(arg, el).
// Live numbers never redraw the page: an element with data-b="key:arg" has its
// text refreshed from BIND.key(arg) every second, and a [data-chart] redraws
// its own line. So typing, hovering and scrolling are never interrupted.

const S = makeData()
// ?many: 30 apps on the same servers, to see the lists at scale (design run
// "apps at scale", 2026-12-20). Copies of the sample apps, renamed.
if (location.search.includes('many')) {
	const base = S.apps.slice()
	const names = ['Almanac', 'Bramble', 'Cobalt', 'Dovetail', 'Ember', 'Fernway', 'Glint', 'Harbor', 'Inkwell', 'Juniper', 'Kestrel', 'Lantern', 'Meadow', 'Nimbus', 'Orchard', 'Pebble', 'Quill', 'Rookery']
	names.forEach((n, i) => {
		const a = JSON.parse(JSON.stringify(base[i % base.length]))
		a.id = n.toLowerCase(); a.name = n; a.mono = n[0]; a.hue = (a.hue + 40 * (i + 1)) % 360
		a.server = 'apps-01'
		a.exceptions = []
		a.parts.forEach((pt) => { pt.status = 'running'; pt.restarts = 0; if (pt.memLimit) { pt.memLimit = 64; pt.mem = 30 } })
		a.parts = a.parts.slice(0, 2)
		S.apps.push(a)
	})
}
// ?v8: the proposals of that run.
const V8 = location.search.includes('v8')
const VIEWS = {}, ACT = {}, BIND = {}, INPUT = {}, CHARTS = {}
S.ui = {
	theme: 'light', navOpen: false, palette: false, pq: '', pi: 0, menu: null, confirm: null,
	range: 'live', selPart: {}, openDep: null, logPart: 'all', logLvl: 'all', logQ: '', logPaused: false,
	termPart: {}, terms: {}, sFind: '', sOnly: false, flash: null, varShow: {}, appFilter: 'all', appQ: '',
	homeLens: 'memory', fixPick: {}, srvChart: 'cpu', openHostApp: null, metricPart: 'all',
}
S.pending = {}
S.logs = {}
S.traffic = wander(22.7, 1.6, 90)
S.fixed = {}
let HOVER = null

// ============================================================ small helpers
const $ = (s, el = document) => el.querySelector(s)
const $$ = (s, el = document) => [...el.querySelectorAll(s)]
const esc = (s) => String(s ?? '').replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]))
const ic = (n, c = '') => `<svg class="i ${c}" viewBox="0 0 24 24" aria-hidden="true">${ICONS[n] || ''}</svg>`
const last = (a) => a[a.length - 1]
const sum = (a, f = (x) => x) => a.reduce((t, x) => t + f(x), 0)
const plural = (n, one, many) => n + ' ' + (n === 1 ? one : many || one + 's')

function fmtMb(mb) { return mb >= 1000 ? +(mb / 1024).toFixed(1) + ' GB' : Math.round(mb) + ' MB' }
function fmtGb(g) { return (g >= 100 ? Math.round(g) : +g.toFixed(1)) + ' GB' }
function fmtNum(n) { return Math.round(n).toLocaleString('en-US') }
function dur(s) { s = Math.round(s); return s < 60 ? s + ' s' : Math.floor(s / 60) + ' min ' + String(s % 60).padStart(2, '0') + ' s' }
/** A time of day in the viewer's own time zone. */
function clock(t) { return new Date(t).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', hour12: false }) }
function agoText(t) {
	const s = (Date.now() - t) / 1000
	if (s < 45) return 'just now'
	if (s < 3600) return Math.round(s / 60) + ' min ago'
	if (s < 86400) return Math.round(s / 3600) + ' h ago'
	return Math.round(s / 86400) + ' d ago'
}
/** "Today 09:40", "Yesterday 16:20", "Tue 11:02", in the viewer's time zone. */
function when(t) {
	const d = new Date(t), n = new Date()
	const day = (x) => new Date(x.getFullYear(), x.getMonth(), x.getDate()).getTime()
	const diff = Math.round((day(n) - day(d)) / 86400000)
	const c = clock(t)
	if (diff === 0) return 'today ' + c
	if (diff === 1) return 'yesterday ' + c
	if (diff < 7) return d.toLocaleDateString([], { weekday: 'short' }) + ' ' + c
	return d.toLocaleDateString([], { day: 'numeric', month: 'short' }) + ' ' + c
}
function tzName() { try { return Intl.DateTimeFormat().resolvedOptions().timeZone } catch (e) { return 'your time zone' } }
function tzOffset() { const m = -new Date().getTimezoneOffset(); const h = m / 60; return 'UTC' + (m >= 0 ? '+' : '−') + (Number.isInteger(h) ? Math.abs(h) : Math.abs(h).toFixed(1)) }

// ============================================================ lookups
const appOf = (id) => S.apps.find((a) => a.id === id)
const srvOf = (id) => S.servers.find((s) => s.id === id)
const partOf = (a, pid) => a && a.parts.find((p) => p.id === pid)
const hosts = () => S.servers.filter((s) => s.role === 'server')
const control = () => S.servers[0]
const appsOn = (sid) => S.apps.filter((a) => a.server === sid)
const depsOf = (id) => S.deployments.filter((d) => d.app === id)
const running = () => S.deployments.filter((d) => d.status === 'running')
const liveDep = (id) => S.deployments.find((d) => d.app === id && d.status === 'live')
const openProblems = () => S.problems.filter((p) => !S.fixed[p.id])
const partIcon = (p) => ({ web: 'globe', worker: 'cog', db: 'database', cache: 'zap', search: 'search', files: p.external ? 'cloud' : 'files', job: 'clock', proxy: 'proxy' }[p.kind] || 'box')
const isCompute = (p) => ['web', 'worker', 'job', 'proxy'].includes(p.kind)
const partMem = (p) => (p.external ? 0 : p.memLimit * (p.kind === 'web' ? p.copies : 1))
const appLimit = (a) => sum(a.parts, partMem)
const appMem = (a) => sum(a.parts, (p) => p.mem * (p.kind === 'web' ? p.running : 1))

// ?v9 (#2034, sizes follow use): each part has what it is expected to use
// (its highest use over 7 days and 30% more, in 64 MB steps, at least 128 MB)
// and a cap (its limit). A server's room is counted from expected, not caps.
const V9 = location.search.includes('v9')
const partExpected = (p) => (p.external ? 0 : Math.min(p.memLimit, Math.max(128, Math.ceil((p.mem * 1.3) / 64) * 64)) * (p.kind === 'web' ? p.running : 1))
const appExpected = (a) => sum(a.parts, partExpected)
function reservedMb(s) { return s.sysMb + sum(appsOn(s.id), V9 ? appExpected : appLimit) }
function usedMb(s) { return s.sysMb + sum(appsOn(s.id), appMem) }
function freeMb(s) { return s.ramMb - reservedMb(s) }
function memPct(s) { return Math.round((usedMb(s) / s.ramMb) * 100) }
function diskUsed(s) { return s.diskUsed }
function diskPct(s) { return Math.round((s.diskUsed / s.diskGb) * 100) }
function toneOf(pct) { return pct >= 90 ? 'bad' : pct >= 80 ? 'warn' : 'ok' }

/** How an app is, in one word and a tone. Parts decide it. */
function appState(a) {
	if (running().some((d) => d.app === a.id)) return { tone: 'live', word: 'Deploying' }
	const bad = a.parts.filter((p) => p.status === 'failing')
	if (bad.length) return { tone: 'warn', word: bad.length === 1 ? 'Running, 1 part needs you' : 'Running, ' + bad.length + ' parts need you' }
	if (a.parts.every((p) => p.status === 'stopped')) return { tone: 'mute', word: 'Stopped' }
	if (a.parts.some((p) => p.status === 'restarting')) return { tone: 'live', word: 'Restarting a part' }
	const f = depsOf(a.id)[0]
	if (f && f.status === 'failed') return { tone: 'warn', word: 'Running, last deploy failed' }
	return { tone: 'ok', word: 'Running' }
}
function partState(p) {
	return {
		running: { tone: 'ok', word: p.copies > 1 ? p.running + ' of ' + p.copies + ' running' : 'Running' },
		failing: { tone: 'bad', word: 'Restarting, out of memory' },
		restarting: { tone: 'live', word: 'Restarting' },
		deploying: { tone: 'live', word: 'Starting the new version' },
		stopped: { tone: 'mute', word: 'Stopped' },
	}[p.status] || { tone: 'ok', word: 'Running' }
}
function needsYou(a) {
	return openProblems().filter((p) => p.app === a.id).length + (depsOf(a.id)[0]?.status === 'failed' && !openProblems().some((p) => p.app === a.id && p.kind === 'build') ? 1 : 0)
}

// ============================================================ shared pieces of HTML
const dotFor = (tone) => `<span class="dot ${tone === 'mute' ? 'off' : tone}"></span>`
const stateHTML = (st) => `<span class="state ${st.tone}">${dotFor(st.tone)}${esc(st.word)}</span>`
const monoTile = (a, cls = '') => `<span class="mono-tile ${cls}" style="--h:${a.hue}">${esc(a.mono)}</span>`
/** An ⓘ with a hover card. Lines after the first are shown smaller. */
const hint = (...lines) => `<span class="hint" tabindex="0" role="note" aria-label="${esc(lines.join('. '))}" data-tip="${esc(lines.filter(Boolean).join('\n'))}">${ic('info')}</span>`
function segHTML(act, opts, cur, cls = '') {
	return `<div class="seg ${cls}" role="group">${opts.map(([v, l, extra]) => `<button data-act="${act}" data-a="${esc(v)}" class="${String(v) === String(cur) ? 'on' : ''}" aria-pressed="${String(v) === String(cur)}">${l}${extra || ''}</button>`).join('')}</div>`
}
const sw = (on, act, arg, label) => `<button class="sw ${on ? 'on' : ''}" role="switch" aria-checked="${!!on}" aria-label="${esc(label || '')}" data-act="${act}" data-a="${esc(arg)}"></button>`
const live = (key, arg = '') => `<span data-b="${key}:${esc(arg)}">${BIND[key] ? BIND[key](arg) : ''}</span>`
function meter(pct, tone) { return `<div class="meter"><i class="${tone || (pct >= 90 ? 'bad' : pct >= 80 ? 'warn' : '')}" style="width:${Math.max(2, Math.min(100, pct))}%"></i></div>` }

/** A small line chart. Redrawn by the tick; points under the pointer are read out. */
function chart(id, get, o = {}) {
	CHARTS[id] = { get, o }
	return `<div class="chart" data-chart="${id}">${chartInner(id)}</div>`
}
function chartInner(id) {
	const c = CHARTS[id]
	if (!c) return ''
	const data = c.get(), o = c.o, h = o.h || 64, n = data.length
	const max = o.max || Math.max(...data, o.limit || 0) * 1.18 || 1
	const X = (i) => (i / (n - 1)) * 100, Y = (v) => h - (v / max) * (h - 4) - 1
	const pts = data.map((v, i) => X(i).toFixed(2) + ',' + Y(v).toFixed(2))
	const line = 'M' + pts.join(' L')
	const color = o.color || 'var(--brand)'
	const fill = o.fill === false ? '' : `<path d="${line} L100,${h} L0,${h} Z" fill="${o.fill || 'var(--brand-soft)'}" opacity="${o.fillOp || 1}"/>`
	const lim = o.limit ? `<line x1="0" x2="100" y1="${Y(o.limit)}" y2="${Y(o.limit)}" stroke="var(--bad)" stroke-dasharray="3 3" stroke-width="1" vector-effect="non-scaling-stroke" opacity=".7"/>` : ''
	let read = ''
	if (HOVER && HOVER.id === id && HOVER.i < n) {
		const x = X(HOVER.i)
		const label = (o.fmt || ((v) => v.toFixed(1)))(data[HOVER.i]) + (o.at ? ', ' + o.at(HOVER.i, n) : '')
		read = `<span class="hair" style="left:${x}%"></span><span class="read" style="left:${Math.min(88, Math.max(12, x))}%">${esc(label)}</span>`
	}
	const axis = o.axis ? `<div class="axis"><span>${o.axis[0]}</span><span>${o.axis[1] || ''}</span><span>${o.axis[2]}</span></div>` : ''
	return `<svg viewBox="0 0 100 ${h}" preserveAspectRatio="none" style="height:${h}px">${fill}${lim}<path d="${line}" fill="none" stroke="${color}" stroke-width="1.6" vector-effect="non-scaling-stroke" stroke-linejoin="round"/></svg>${read}${axis}`
}
function spark(data, color = 'var(--ink-2)', max) {
	const n = data.length, m = max || Math.max(...data) * 1.2 || 1
	const d = 'M' + data.map((v, i) => ((i / (n - 1)) * 100).toFixed(1) + ',' + (23 - (v / m) * 21).toFixed(1)).join(' L')
	return `<svg class="spark" viewBox="0 0 100 24" preserveAspectRatio="none"><path d="${d}" fill="none" stroke="${color}" stroke-width="1.4" vector-effect="non-scaling-stroke"/></svg>`
}
function rangeAt(range) {
	return (i, n) => {
		if (range === 'live') { const s = Math.round((n - 1 - i) * 2); return s ? s + ' s ago' : 'now' }
		const span = range === '24h' ? 86400000 : 7 * 86400000
		return when(Date.now() - ((n - 1 - i) / (n - 1)) * span)
	}
}
const rangeAxis = (r) => (r === 'live' ? ['2 min ago', '1 min', 'now'] : r === '24h' ? ['24 h ago', '12 h', 'now'] : ['7 days ago', '3 days', 'now'])
function history(seriesKey, base, spread, range) {
	S._hist = S._hist || {}
	const k = seriesKey + '|' + range
	if (!S._hist[k]) S._hist[k] = wander(base, spread, range === 'live' ? 60 : 96)
	return S._hist[k]
}

// ============================================================ routing
function route() {
	const p = location.hash.replace(/^#\/?/, '').split('?')[0].split('/').filter(Boolean)
	return { name: p[0] || 'home', id: p[1] || null, tab: p[2] || null, sub: p[3] || null }
}
let R = route()
function go(path) { location.hash = '#/' + path }
function area() {
	const n = R.name
	if (n === 'app' || (n === 'new' && R.id === 'app')) return 'apps'
	if (n === 'server' || (n === 'new' && R.id === 'server')) return 'servers'
	if (n === 'deploy') return 'deployments'
	if (n === 'home-empty') return 'home'
	if (n === 'restore') return 'backups'
	if (n === 'moves' || n === 'move') return 'apps'
	if (n === 'github') return 'settings'
	return n
}
function crumbs() {
	const names = { home: 'Home', apps: 'Apps', deployments: 'Deployments', servers: 'Servers', backups: 'Backups', alerts: 'Alerts', addresses: 'Addresses', activity: 'Activity', settings: 'Settings', 'home-empty': 'Home' }
	if (R.name === 'app') { const a = appOf(R.id); return [['Apps', 'apps'], [a ? a.name : 'Not found']] }
	if (R.name === 'server') return [['Servers', 'servers'], [R.id]]
	if (R.name === 'deploy') { const d = S.deployments.find((x) => x.id === R.id); return [['Deployments', 'deployments'], [d ? d.commit : 'Not found']] }
	if (R.name === 'restore') { const a = appOf(R.id); return [['Backups', 'backups'], [a ? 'Restore ' + a.name : 'Not found']] }
	if (R.name === 'moves') return [['Apps', 'apps'], ['Moving in']]
	if (R.name === 'github') return [['Settings', 'settings'], ['Back from GitHub']]
	if (R.name === 'move') { const m = movesData().find((x) => x.id === R.id); return [['Apps', 'apps'], ['Moving in', 'moves'], [m ? m.name + ' from Dokploy' : 'Not found']] }
	if (R.name === 'new') return R.id === 'server' ? [['Servers', 'servers'], ['Add a server']] : [['Apps', 'apps'], ['Add an app']]
	return [[names[R.name] || 'Not found']]
}

// ============================================================ drawing
function render(opts = {}) {
	const page = $('#page')
	const active = document.activeElement
	const keep = active && active.id && page.contains(active) ? { id: active.id, s: active.selectionStart, e: active.selectionEnd, v: active.value } : null
	if (typeof emptyWorkspace === 'function') emptyWorkspace()
	const v = VIEWS[R.name] || VIEWS.notfound
	let html
	try { html = v(R) } catch (err) { console.error(err); html = `<div class="empty"><p>This screen could not be drawn.</p><p class="small">${esc(err.message)}</p><p style="margin-top:12px"><a class="link" href="#/">Back to Home</a></p></div>` }
	page.className = 'page' + (v.narrow ? ' narrow' : '') + (opts.top || !render.done ? ' enter' : '')
	render.done = true
	if (opts.top) { clearTimeout(render.t); render.t = setTimeout(() => page.classList.remove('enter'), 500) }
	page.innerHTML = html
	if (opts.top) $('#scroll').scrollTop = 0
	if (keep) {
		const el = document.getElementById(keep.id)
		if (el) { if (keep.v !== undefined && 'value' in el) el.value = keep.v; el.focus({ preventScroll: true }); try { el.setSelectionRange(keep.s, keep.e) } catch (e) {} }
	}
	chrome()
	if (S.ui.flash) {
		const el = document.getElementById('set-' + S.ui.flash)
		if (el) { el.classList.add('flash'); el.scrollIntoView({ block: 'center' }) }
		S.ui.flash = null
	}
	afterRender.forEach((f) => f())
	afterRender.length = 0
}
const afterRender = []

/** The sidebar, the top bar and everything floating: drawn apart from the page. */
function chrome() {
	const probs = openProblems().length + S.suggestions.length * 0
	const runs = running()
	const navA = (to, icon, label, extra = '') => `<a href="#/${to}" class="${area() === (to || 'home') ? 'on' : ''}">${ic(icon)}<span>${label}</span>${extra}</a>`
	const c = control()
	// V7 (#1039): the sidebar is sideV7 in views/side7.js; ?side=6 shows this first one.
	const side6 = `
		<div class="ws"><span class="logo">${LOGO}</span><span style="min-width:0"><b>${esc(S.workspace.name)}</b><span>Stackstead, self-hosted</span></span></div>
		<button class="find" data-act="palette">${ic('search', 'sm')}<span class="fl">Find anything</span><span class="kbd">Ctrl K</span></button>
		<div class="rel">
			<button class="btn primary newbtn" data-act="menu" data-a="new">${ic('plus')}New</button>
			${S.ui.menu === 'new' ? `<div class="menu" style="left:0;right:0;top:44px">
				<a href="#/new/app" data-act="closeMenu">${ic('apps')}<span>App<small>From a GitHub repository</small></span></a>
				<a href="#/new/server" data-act="closeMenu">${ic('server')}<span>Server<small>Join one with a single command</small></span></a>
				<button data-act="newDb">${ic('database')}<span>Database for an app<small>PostgreSQL, Redis, Valkey</small></span></button>
			</div>` : ''}
		</div>
		<nav class="nav" aria-label="Main">
			${navA('', 'home', 'Home')}
			${navA('apps', 'apps', 'Apps', `<span class="count num">${S.apps.length}</span>`)}
			${navA('deployments', 'rocket', 'Deployments', runs.length ? `<span class="count brand num">${runs.length}</span>` : '')}
			<div class="nav-h">Infrastructure</div>
			${navA('servers', 'server', 'Servers', `<span class="count num">${hosts().length}</span>`)}
			${navA('backups', 'shield', 'Backups')}
			<div class="nav-h">Watching</div>
			${navA('alerts', 'bell', 'Alerts', probs ? `<span class="count bad num">${probs}</span>` : '')}
			${navA('addresses', 'globe', 'Addresses')}
			${navA('activity', 'list', 'Activity')}
			<div class="nav-h">Help</div>
			<button class="${S.ai.open ? 'on' : ''}" data-act="ai">${ic('sparkle')}<span>Assistant</span>${S.suggestions.length ? `<span class="count brand num" data-tip="Waiting for your OK">${S.suggestions.length}</span>` : '<span class="count kbd" style="background:none;box-shadow:none">Ctrl J</span>'}</button>
		</nav>
		<div class="side-foot nav">
			<a class="cs" href="#/server/control-01">${dotFor(S.updating ? 'live' : 'ok')}<span style="flex:1;min-width:0"><b>control-01</b><span>${S.updating ? 'Updating, ' + Math.round(S.updating) + '%' : 'Healthy, ' + c.version}</span></span>${c.version !== c.latest && !S.updating ? '<span class="tag brand">Update</span>' : ''}</a>
			${navA('settings', 'gear', 'Settings')}
			<div class="me"><span class="avatar">${S.me.initials}</span><span style="min-width:0;flex:1"><b style="font-weight:500;font-size:13px;display:block">${esc(S.me.name)}</b><span class="tiny muted">${S.me.role}</span></span></div>
		</div>`
	$('#side').innerHTML = typeof sideV7 === 'function' && !location.search.includes('side=6') ? sideV7() : side6
	$('#side').classList.toggle('open', S.ui.navOpen)
	$('#navveil').hidden = !S.ui.navOpen

	const cr = crumbs()
	$('#top').innerHTML = `
		<button class="btn ghost icon sm menu-btn" data-act="nav" aria-label="Open the menu" data-tip="Menu">${ic('menu')}</button>
		<nav class="crumbs" aria-label="You are here">${cr.map((c, i) => (i ? ic('right') : '') + (c[1] ? `<a href="#/${c[1]}">${esc(c[0])}</a>` : `<b>${esc(c[0])}</b>`)).join('')}</nav>
		<span class="grow"></span>
		${runs.length ? `<a class="livepill hide-s" href="#/app/${runs[0].app}/deployments" data-tip="Watch it">${dotFor('live')}${runs.length === 1 ? esc(appOf(runs[0].app).name) + ' deploying' : runs.length + ' deploying'}</a>` : ''}
		<a class="btn ghost icon sm bellbtn" href="#/alerts" aria-label="Alerts" data-tip="Alerts">${ic('bell')}${probs ? `<span class="n num">${probs}</span>` : ''}</a>
		<button class="btn ghost icon sm" data-act="theme" aria-label="${S.ui.theme === 'dark' ? 'Use light colours' : 'Use dark colours'}" data-tip="${S.ui.theme === 'dark' ? 'Light colours' : 'Dark colours'}">${ic(S.ui.theme === 'dark' ? 'sun' : 'moon')}</button>
		<button class="btn sm ai" data-act="ai" data-tip="Ask about anything on this page (Ctrl J)">${ic('sparkle')}<span class="hide-s">Assistant</span></button>
		${runs.length ? '<span class="busy" aria-hidden="true"></span>' : ''}`

	document.body.classList.toggle('ai-open', !!(S.ai && S.ai.open))
	drawPending()
	drawLayer()
	if (window.drawAI) drawAI()
}

const LOGO = '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round"><path d="M5 7.5h14"/><path d="M5 12h14" opacity=".72"/><path d="M5 16.5h8" opacity=".45"/><circle cx="18" cy="16.5" r="1.6" fill="currentColor" stroke="none"/></svg>'

// ============================================================ the changes bar
function drawPending() {
	const ids = Object.keys(S.pending).filter((k) => S.pending[k].length)
	const root = $('#pending-root')
	if (!ids.length) { root.innerHTML = ''; return }
	const id = R.name === 'app' && ids.includes(R.id) ? R.id : ids[0]
	const a = appOf(id), list = S.pending[id]
	const sig = id + list.map((c) => c.label + c.to).join()
	if (root.dataset.sig === sig && root.innerHTML) return
	root.dataset.sig = sig
	root.innerHTML = `<div class="pending" role="status">
		${ic('clock')}
		<div class="w"><b>${plural(list.length, 'change')} to ${esc(a.name)} need${list.length === 1 ? 's' : ''} a deploy</b><span>${list.map((c) => esc(c.label + ': ' + c.to)).join(', ')}</span></div>
		<button class="btn ghost sm" data-act="discardPending" data-a="${id}">Discard</button>
		<button class="btn brand sm" data-act="deployPending" data-a="${id}">${ic('rocket')}Deploy now</button>
	</div>`
}
function stage(appId, key, label, to) {
	const list = (S.pending[appId] = S.pending[appId] || [])
	const at = list.findIndex((c) => c.key === key)
	if (at >= 0) list[at] = { key, label, to }
	else list.push({ key, label, to })
	$('#pending-root').dataset.sig = ''
	chrome()
}
ACT.discardPending = (id) => {
	const a = appOf(id)
	for (const c of S.pending[id] || []) if (c.undo) c.undo()
	S.pending[id] = []
	if (a._setUndo) { Object.assign(a.set, a._setUndo); a._setUndo = null }
	toast('Changes discarded', a.name + ' keeps running as it is.')
	render()
}
ACT.deployPending = (id) => {
	const list = S.pending[id], n = list.length
	const fns = list.map((c) => c.onDeploy).filter(Boolean)
	S.pending[id] = []
	appOf(id)._setUndo = null
	const d = startDeploy(id, { msg: 'Apply ' + plural(n, 'change') + ': ' + list.map((c) => c.label).join(', '), by: 'you' })
	d.onLive = () => fns.forEach((f) => f())
	go('app/' + id + '/deployments')
}

// ============================================================ floating things: menus, dialogs, palette, toasts
function drawLayer() {
	let h = ''
	if (S.ui.confirm) {
		const c = S.ui.confirm
		h += `<div class="veil" data-act="closeConfirm"></div><div class="dlg" role="dialog" aria-modal="true" aria-label="${esc(c.title)}">
			<h2>${esc(c.title)}</h2><p>${c.body}</p>${c.extra || ''}
			<div class="acts"><button class="btn ghost" data-act="closeConfirm">Cancel</button><button class="btn ${c.tone === 'bad' ? 'danger' : 'primary'}" data-act="runConfirm" id="confirm-go">${esc(c.cta)}</button></div></div>`
	}
	if (S.ui.palette) h += paletteHTML()
	const L = $('#layer')
	if (L.innerHTML !== h) {
		const hadPal = !!$('#pal-input')
		L.innerHTML = h
		const pi = $('#pal-input')
		if (pi && !hadPal) pi.focus()
		if (pi && hadPal) { pi.focus(); const n = pi.value.length; pi.setSelectionRange(n, n) }
	}
}
function confirmBox(c) { S.ui.confirm = c; drawLayer(); setTimeout(() => $('#confirm-go')?.focus(), 30) }
ACT.closeConfirm = () => { S.ui.confirm = null; drawLayer() }
ACT.runConfirm = () => { const c = S.ui.confirm; S.ui.confirm = null; drawLayer(); c.run() }

function toast(text, sub = '', tone = 'ok', undo) {
	const id = 't' + Math.random().toString(36).slice(2, 8)
	const el = document.createElement('div')
	el.className = 'toast'
	el.id = id
	el.innerHTML = `${ic(tone === 'ok' ? 'okc' : tone === 'warn' ? 'warn' : tone === 'brand' ? 'sparkle' : 'alert', tone === 'ok' ? 'ok-t' : tone === 'warn' ? 'warn-t' : tone === 'brand' ? 'brand-t' : 'bad-t')}<div style="min-width:0"><b>${esc(text)}</b>${sub ? `<span>${esc(sub)}</span>` : ''}</div>${undo ? `<button class="btn xs act" data-act="undoToast" data-a="${id}">Undo</button>` : ''}`
	if (undo) UNDO[id] = undo
	$('#toasts').appendChild(el)
	setTimeout(() => el.remove(), undo ? 7000 : 4200)
}
const UNDO = {}
ACT.undoToast = (id) => { UNDO[id] && UNDO[id](); delete UNDO[id]; $('#' + id)?.remove() }
function copy(text, what) {
	try { navigator.clipboard && navigator.clipboard.writeText(text) } catch (e) {}
	toast(what + ' copied', text.length > 60 ? text.slice(0, 57) + '…' : text)
}
ACT.copy = (v, el) => copy(v, el.dataset.what || 'Copied')
function log(who, what, thing, note) { S.activity.unshift({ who, what, thing, at: Date.now(), note }) }

// ---- the command palette: pages, apps, parts, servers, things to do, settings
function paletteItems() {
	const q = S.ui.pq.trim().toLowerCase()
	const out = []
	const add = (g, icon, t, s, run) => { if (!q || (t + ' ' + s).toLowerCase().includes(q)) out.push({ g, icon, t, s, run }) }
	for (const a of S.apps) add('Apps', 'apps', a.name, a.parts.map((p) => p.name).join(', '), () => go('app/' + a.id))
	if (q) for (const a of S.apps) for (const p of a.parts) add('Parts', partIcon(p), a.name + ', ' + p.name, p.tech, () => { S.ui.selPart[a.id] = p.id; go('app/' + a.id) })
	for (const s of S.servers) add('Servers', 'server', s.name, s.role === 'control' ? 'Control server' : s.region + ', ' + s.vcpu + ' vCPU, ' + fmtMb(s.ramMb), () => go('server/' + s.id))
	const pages = [['Home', '', 'home'], ['Apps', 'apps', 'apps'], ['Deployments', 'deployments', 'rocket'], ['Servers', 'servers', 'server'], ['Backups', 'backups', 'shield'], ['Alerts', 'alerts', 'bell'], ['Addresses', 'addresses', 'globe'], ['Activity', 'activity', 'list'], ['Settings', 'settings', 'gear']]
	for (const [t, to, icon] of pages) add('Go to', icon, t, '', () => go(to))
	add('Do', 'plus', 'Add an app', 'From a GitHub repository', () => go('new/app'))
	add('Do', 'server', 'Add a server', 'One command', () => go('new/server'))
	for (const a of S.apps) if (q) add('Do', 'rocket', 'Deploy ' + a.name, 'From ' + a.branch, () => { startDeploy(a.id, { by: 'you' }); go('app/' + a.id + '/deployments') })
	add('Do', S.ui.theme === 'dark' ? 'sun' : 'moon', S.ui.theme === 'dark' ? 'Use light colours' : 'Use dark colours', '', () => ACT.theme())
	add('Do', 'sparkle', 'Ask the assistant', 'Ctrl J', () => ACT.ai())
	if (q.length > 1 && window.settingHits) for (const h of settingHits(q)) out.push(h)
	if (q && out.length < 3) out.push({ g: 'Ask', icon: 'sparkle', t: 'Ask the assistant: "' + S.ui.pq + '"', s: '', run: () => openAI(S.ui.pq) })
	const typed = S.ui.pq.trim()
	if (typed.length >= 3) {
		const logs = [{ g: 'Logs', icon: 'logs', t: 'Search logs in every app for "' + typed + '"', s: 'Last 24 hours', run: () => toast('Searching every app’s logs', 'Matches show here by app and part, with Open.', 'brand') }]
		for (const [aid, pid, label, sub] of [['telema', 'worker', 'Telema, Worker: 14 lines', 'newest 3 minutes ago'], ['bingegy', 'web', 'Bingegy, Web: 2 lines', 'newest 5 hours ago']]) {
			logs.push({ g: 'Logs', icon: 'logs', t: label, s: sub, run: () => { S.ui.logQ = typed; S.ui.logPart = pid; go('app/' + aid + '/logs') } })
		}
		out.unshift(...logs)
	}
	return out.slice(0, 40)
}
function paletteHTML() {
	const items = paletteItems()
	S.ui.pi = Math.min(S.ui.pi, Math.max(0, items.length - 1))
	let g = ''
	const rows = items.map((r, i) => {
		const head = r.g !== g ? `<div class="pal-g">${esc(r.g)}</div>` : ''
		g = r.g
		return head + `<button class="pal-item ${i === S.ui.pi ? 'on' : ''}" data-act="palRun" data-a="${i}">${ic(r.icon)}<span>${esc(r.t)}</span><span class="s">${esc(r.s)}</span></button>`
	}).join('')
	return `<div class="veil" data-act="closePalette"></div><div class="pal" role="dialog" aria-modal="true" aria-label="Find anything">
		<div class="pal-in">${ic('search')}<input id="pal-input" data-in="pal" value="${esc(S.ui.pq)}" placeholder="An app, a part, a server, a setting, or something to do" autocomplete="off"><span class="kbd">Esc</span></div>
		<div class="pal-list">${rows || '<p class="empty">Nothing called that.</p>'}</div></div>`
}
ACT.palette = () => { S.ui.palette = true; S.ui.pq = ''; S.ui.pi = 0; S.ui.navOpen = false; chrome() }
ACT.closePalette = () => { S.ui.palette = false; drawLayer() }
ACT.palRun = (i) => { const it = paletteItems()[+i]; S.ui.palette = false; drawLayer(); it && it.run() }
INPUT.pal = (v) => { S.ui.pq = v; S.ui.pi = 0; drawLayer() }

// ---- small chrome actions
ACT.theme = () => {
	S.ui.theme = S.ui.theme === 'dark' ? 'light' : 'dark'
	document.documentElement.dataset.theme = S.ui.theme
	try { localStorage.setItem('ss6-theme', S.ui.theme) } catch (e) {}
	chrome()
}
ACT.nav = () => { S.ui.navOpen = !S.ui.navOpen; chrome() }
ACT.menu = (m, el, ev) => { ev && ev.stopPropagation(); S.ui.menu = S.ui.menu === m ? null : m; render() }
ACT.closeMenu = () => { S.ui.menu = null }
ACT.go = (to) => go(to)
ACT.newDb = () => { S.ui.menu = null; chrome(); toast('A database belongs to an app', 'Open the app, then Settings, Parts: "Add PostgreSQL or Redis".', 'brand'); go('app/telema/settings/parts') }

// ============================================================ live: numbers that move, deploys that stream, logs that arrive
let tickN = 0
function tick() {
	tickN++
	// every half second: deploys and the things that follow them
	advanceDeploys()
	if (S.updating) {
		S.updating = Math.min(100, S.updating + rnd(3, 7))
		if (S.updating >= 100) { S.updating = 0; control().version = control().latest; toast('Stackstead is up to date', 'control-01 now runs ' + control().version + '. Nothing stopped.'); log(S.me.name, 'updated Stackstead to', control().version, 'from 0.6.0-rc.3'); render() }
	}
	if (tickN % 2) return
	// every second: the numbers
	for (const a of S.apps) {
		a.rps = clamp(a.rps + rnd(-0.25, 0.25) * Math.max(0.3, a.rps * 0.1), 0.05, 40)
		a._rh = a._rh || wander(a.rps, a.rps * 0.08)
		a._rh.push(a.rps); a._rh.shift()
		for (const p of a.parts) {
			if (p.external || p.status === 'stopped') continue
			p.cpu = clamp(p.cpu + rnd(-0.6, 0.6), 0.2, 95)
			const cap = p.memLimit * (p.status === 'failing' ? 0.995 : 0.92)
			p.mem = clamp(p.mem + rnd(-4, 4) + (p.status === 'failing' ? 6 : 0), p.memLimit * 0.15, cap)
			if (p.status === 'failing' && p.mem >= cap - 2) p.mem = p.memLimit * 0.55
			p.hist.cpu.push(+p.cpu.toFixed(1)); p.hist.cpu.shift()
			p.hist.mem.push(Math.round(p.mem)); p.hist.mem.shift()
		}
	}
	S.traffic.push(sum(S.apps, (a) => a.rps)); S.traffic.shift()
	for (const s of S.servers) { s.cpu = clamp(s.cpu + rnd(-1.5, 1.5), 1, 90); s.net = clamp(s.net + rnd(-0.4, 0.4), 0.05, 40) }
	// logs: a line or two for the app on screen, now and then for the rest
	for (const a of S.apps) if ((R.name === 'app' && R.id === a.id) || Math.random() < 0.08) addLog(a)
	refreshLive()
}
function refreshLive() {
	for (const el of $$('[data-b]')) {
		const [k, ...rest] = el.dataset.b.split(':')
		const f = BIND[k]
		if (!f) continue
		const v = f(rest.join(':'))
		if (el.innerHTML !== v) {
			const box = el.closest('.term')
			const atEnd = box && box.scrollHeight - box.scrollTop - box.clientHeight < 30
			el.innerHTML = v
			if (box && atEnd) box.scrollTop = box.scrollHeight
		}
	}
	for (const el of $$('[data-chart]')) el.innerHTML = chartInner(el.dataset.chart)
}

// ---- deploys
const STEP_NAMES = ['Get the code', 'Build', 'Release command', 'Start', 'Check health', 'Go live']
function deployLines(a, d) {
	const built = a.parts.filter((p) => isCompute(p) && p.kind !== 'proxy')
	const node = a.fw === 'Laravel' ? 'php:8.4-fpm' : 'node:22-alpine'
	const web = a.parts.find((p) => p.kind === 'web')
	return [
		a.source === 'image' ? ['Pulling ' + a.image + ':' + a.tag, 'Pulled ' + a.image + ':' + a.tag + ' from Docker Hub'] : ['Cloning ' + a.repo + ' at ' + a.branch, 'Checked out ' + d.commit + ': ' + d.msg],
		['#1 load build definition from Dockerfile', '#4 FROM ' + node, a.fw === 'Laravel' ? '#7 RUN composer install --no-dev' : '#7 RUN npm ci', a.fw === 'Laravel' ? 'Installed 96 packages' : 'added 812 packages in 11s', a.fw === 'Laravel' ? '#9 RUN npm run build (admin)' : '#9 RUN npm run build', '✓ Compiled successfully in 41s', 'Image ' + a.id + ':' + d.commit + ' stored, ' + (180 + a.name.length * 7) + ' MB'],
		a.parts.some((p) => p.managed && p.kind === 'db') ? ['Snapshot of ' + a.parts.find((p) => p.kind === 'db').name + ' taken', a.fw === 'Laravel' ? 'php artisan migrate --force' : 'npm run migrate', 'Nothing to migrate'] : ['No release command; nothing to run'],
		built.map((p) => 'Starting ' + p.name.toLowerCase() + (p.copies > 1 ? ' (' + p.copies + ' copies)' : '') + ' beside the old version').concat(web ? ['Listening on port ' + (web.port || 3000)] : []),
		web ? ['GET /healthz 200 in 12 ms', 'GET /healthz 200 in 9 ms', 'Healthy 3 times in a row'] : ['Running for 10 seconds without stopping'],
		[web ? 'Visitors moved to ' + d.commit : 'New version running', 'Old version stopped, kept for rolling back'],
	]
}
function startDeploy(appId, o = {}) {
	const a = appOf(appId)
	const prev = running().find((d) => d.app === appId)
	if (prev) { prev.status = 'cancelled'; prev.took = (Date.now() - prev.at) / 1000 }
	const d = {
		id: 'd-' + Math.floor(3200 + Math.random() * 700), app: appId, status: 'running', commit: o.commit || Math.random().toString(16).slice(2, 9),
		msg: o.msg || 'Deploy ' + a.branch + ' again', at: Date.now(), took: 0, by: o.by || 'you', step: 0, shown: 0, stepAt: [Date.now()], log: [], fail: o.fail,
	}
	d.lines = deployLines(a, d)
	S.deployments.unshift(d)
	S.ui.openDep = d.id
	log(o.by === 'push' ? 'GitHub' : S.me.name, 'started a deploy of', a.name, d.msg)
	render()
	return d
}
function advanceDeploys() {
	let changed = false
	for (const d of S.deployments) {
		if (d.status !== 'running') continue
		if (d.pace && tickN % d.pace) continue
		if (!d.lines) { d.lines = deployLines(appOf(d.app), d); d.stepAt = Array.from({ length: d.step + 1 }, (_, i) => d.at + i * 21000); d.shown = 0; d.log = d.lines.slice(0, d.step).flatMap((ls, s) => ls.map((text) => ({ s, text }))) }
		const lines = d.lines[d.step]
		if (d.fail && d.step === d.fail.step && d.shown >= d.fail.after) {
			d.log.push({ s: d.step, text: d.fail.line, bad: true })
			d.log.push({ s: d.step, text: 'The build stopped. The version before is still live.', bad: true })
			d.status = 'failed'; d.failedAt = STEP_NAMES[d.step]; d.took = (Date.now() - d.at) / 1000
			toast(appOf(d.app).name + ' did not deploy', 'It stopped at ' + d.failedAt + '. The version before is still live.', 'bad')
			changed = true
			continue
		}
		if (d.shown < lines.length) { d.log.push({ s: d.step, text: lines[d.shown] }); d.shown++ }
		else if (d.step < STEP_NAMES.length - 1) { d.step++; d.shown = 0; d.stepAt[d.step] = Date.now(); changed = true }
		else finishDeploy(d), changed = true
	}
	if (changed) render()
	else for (const el of $$('[data-dep]')) el.innerHTML = depBody(S.deployments.find((x) => x.id === el.dataset.dep))
}
function finishDeploy(d) {
	const a = appOf(d.app)
	d.status = 'live'
	d.took = (Date.now() - d.at) / 1000
	for (const x of S.deployments) if (x !== d && x.app === d.app && x.status === 'live') x.status = 'done'
	for (const p of a.parts) if (p.status === 'deploying') p.status = 'running'
	if (a.id === 'beleteye') S.fixed['p-build'] = true
	log('Stackstead', 'made live', a.name, d.commit + ', took ' + dur(d.took))
	toast(a.name + ' is live', d.commit + ', in ' + dur(d.took) + '. The version before is kept for rolling back.')
	if (d.onLive) d.onLive()
}
/** A deployment's steps and its last lines, redrawn in place as it streams. */
function depBody(d, full) {
	if (!d) return ''
	const n = STEP_NAMES.length
	const rows = STEP_NAMES.map((name, i) => {
		let cls = '', icon = ic('minus', 'muted'), t = ''
		const done = d.status === 'live' || d.status === 'done' || i < d.step
		if (d.status === 'failed' && i === d.step) { cls = 'bad'; icon = ic('badc') }
		else if (done && (d.stepAt ? d.stepAt[i] : true)) { cls = 'done'; icon = ic('okc', 'ok-t'); if (d.stepAt && d.stepAt[i + 1]) t = dur((d.stepAt[i + 1] - d.stepAt[i]) / 1000) }
		else if (d.status === 'running' && i === d.step) { cls = 'at'; icon = ic('spin', 'spin brand-t'); t = d.stepAt ? dur((Date.now() - d.stepAt[i]) / 1000) : '' }
		else if (d.status === 'cancelled' && i === d.step) { cls = 'bad'; icon = ic('ban') }
		return `<div class="dstep ${cls}">${icon}<span>${name}</span><time>${t}</time></div>`
	}).join('')
	const logLines = (d.log.length ? d.log : fakeOldLog(d)).slice(full ? -40 : -6)
	return `<div class="dsteps">${rows}</div>
		<div class="dlog"><div class="term" style="max-height:${full ? 320 : 190}px">${logLines.map((l) => `<div class="ln ${l.bad ? 'hl' : ''}"><span class="t">${esc(STEP_NAMES[l.s] ? STEP_NAMES[l.s].split(' ')[0].toLowerCase() : '')}</span><span class="${l.bad ? 'e' : ''}">${esc(l.text)}</span>${l.bad ? `<button class="x" data-act="explainDep" data-a="${d.id}">${ic('sparkle', 'sm')} Explain</button>` : ''}</div>`).join('')}</div></div>`
}
function fakeOldLog(d) {
	const a = appOf(d.app)
	if (d.status === 'failed' && d.app === 'beleteye') return [
		{ s: 0, text: 'Checked out ' + d.commit + ': ' + d.msg }, { s: 1, text: '#9 RUN npm run build' }, { s: 1, text: 'Creating an optimized production build ...' },
		{ s: 1, text: '<--- Last few GCs ---> [41:0x6a3e0] 61204 ms: Mark-Compact 1011.2 (1046.5) -> 1009.8 (1046.5) MB' },
		{ s: 1, text: 'FATAL ERROR: Reached heap limit Allocation failed - JavaScript heap out of memory', bad: true },
		{ s: 1, text: 'The build stopped. The version before (9be03f1) is still live.', bad: true },
	]
	if (d.status === 'failed') return [{ s: 1, text: '#9 RUN npm run build' }, { s: 1, text: "Type error: Property 'cluster' does not exist on type 'Keyword'.", bad: true }]
	const L = deployLines(a, d)
	return [L[3][0], L[4][L[4].length - 1], L[5][0], L[5][1]].map((text, i) => ({ s: [3, 4, 5, 5][i], text }))
}
ACT.openDep = (id) => { S.ui.openDep = S.ui.openDep === id ? null : id; render() }
ACT.cancelDep = (id) => {
	const d = S.deployments.find((x) => x.id === id)
	if (!d || d.status !== 'running') return
	d.status = 'cancelled'; d.took = (Date.now() - d.at) / 1000
	toast('Deploy cancelled', appOf(d.app).name + ' keeps running the version before.')
	render()
}
ACT.deploy = (id) => { startDeploy(id, { by: 'you' }); if (!(R.name === 'app' && R.tab === 'deployments')) go('app/' + id + '/deployments') }
ACT.rollback = (id) => {
	const d = S.deployments.find((x) => x.id === id), a = appOf(d.app)
	confirmBox({ title: 'Roll ' + a.name + ' back to ' + d.commit + '?', body: `“${esc(d.msg)}”, ${when(d.at)}. Its image is kept, so nothing is built: the old version starts, is checked, then takes the visitors. <b>Variables and databases are not rolled back.</b>`, cta: 'Roll back', run: () => { startDeploy(a.id, { commit: d.commit, msg: 'Roll back to ' + d.commit, by: 'you' }) } })
}

// ---- logs
const LOGT = {
	web: [['info', 'GET /api/lists 200 12ms'], ['info', 'GET /healthz 200 1ms'], ['info', 'POST /api/tasks 201 34ms'], ['info', 'GET /_next/static/chunks/app.js 304 2ms'], ['info', 'GET /api/projects/7/tasks?status=ready 200 28ms'], ['warn', 'slow query 812ms: select * from tasks where list_id = $1'], ['info', 'PATCH /api/tasks/9131 200 19ms']],
	worker: [['info', 'job sync.publish finished in 412ms'], ['info', 'job keywords.import finished in 1.9s'], ['info', 'queue: 3 waiting, 1 active']],
	db: [['info', 'checkpoint complete: wrote 312 buffers (1.9%)'], ['info', 'connection authorized: user=app database=app'], ['info', 'automatic vacuum of table "public.tasks"']],
	cache: [['info', 'DB saved on disk'], ['info', '1 changes in 60 seconds. Saving...']],
	search: [['info', 'indexed 42 documents in 81ms']],
	job: [['info', 'schedule:run ran 2 commands']],
	proxy: [['info', '"GET / HTTP/1.1" 200 5123']],
}
function addLog(a) {
	const L = (S.logs[a.id] = S.logs[a.id] || [])
	const parts = a.parts.filter((p) => !p.external && p.status !== 'stopped')
	if (!parts.length) return
	const p = parts[Math.random() < 0.55 ? 0 : Math.floor(Math.random() * parts.length)]
	let ln = (LOGT[p.kind] || LOGT.web)[Math.floor(Math.random() * (LOGT[p.kind] || LOGT.web).length)]
	if (p.status === 'failing') ln = Math.random() < 0.5 ? ['warn', 'heap ' + Math.round(p.mem) + ' MB of ' + p.memLimit + ' MB while clustering list 2207'] : ['info', 'job keywords.cluster started for list 2207 (24,118 keywords)']
	if (p.status === 'failing' && Math.random() < 0.18) { L.push({ t: Date.now(), part: p.id, lvl: 'error', text: 'Killed: out of memory at the 512 MB limit' }); L.push({ t: Date.now(), part: p.id, lvl: 'info', text: 'Stackstead restarted the worker (4th time today)' }) }
	else L.push({ t: Date.now(), part: p.id, lvl: ln[0], text: ln[1] })
	if (L.length > 300) L.splice(0, L.length - 300)
}
function seedLogs() {
	for (const a of S.apps) {
		const L = (S.logs[a.id] = [])
		for (let i = 0; i < 40; i++) addLog(a)
		L.forEach((l, i) => (l.t = Date.now() - (L.length - i) * 9000))
	}
}

// ============================================================ events
document.addEventListener('click', (e) => {
	const t = e.target.closest('[data-act]')
	if (S.ui.menu && !e.target.closest('.menu') && !(t && t.dataset.act === 'menu')) { S.ui.menu = null; render() }
	if (!t) return
	const f = ACT[t.dataset.act]
	if (!f) return
	const isLink = t.tagName === 'A' && t.getAttribute('href')
	if (!isLink) e.preventDefault()
	f(t.dataset.a, t, e)
})
document.addEventListener('change', (e) => { const t = e.target.closest('[data-ch]'); if (t && INPUT[t.dataset.ch]) INPUT[t.dataset.ch](t.value, t, e) })
document.addEventListener('input', (e) => { const t = e.target.closest('[data-in]'); if (t && INPUT[t.dataset.in]) INPUT[t.dataset.in](t.value, t, e) })
document.addEventListener('keydown', (e) => {
	const k = e.key.toLowerCase()
	if ((e.ctrlKey || e.metaKey) && k === 'k') { e.preventDefault(); S.ui.palette ? ACT.closePalette() : ACT.palette() }
	if ((e.ctrlKey || e.metaKey) && k === 'j') { e.preventDefault(); ACT.ai() }
	if (e.key === 'Escape') {
		if (S.ui.palette) ACT.closePalette()
		else if (S.ui.confirm) ACT.closeConfirm()
		else if (S.ui.menu) { S.ui.menu = null; render() }
		else if (S.ai.open) { S.ai.open = false; chrome() }
		else if (S.ui.navOpen) ACT.nav()
	}
	if (S.ui.palette && e.target.id === 'pal-input') {
		const n = paletteItems().length
		if (e.key === 'ArrowDown') { e.preventDefault(); S.ui.pi = Math.min(S.ui.pi + 1, n - 1); drawLayer(); $('.pal-item.on')?.scrollIntoView({ block: 'nearest' }) }
		if (e.key === 'ArrowUp') { e.preventDefault(); S.ui.pi = Math.max(S.ui.pi - 1, 0); drawLayer(); $('.pal-item.on')?.scrollIntoView({ block: 'nearest' }) }
		if (e.key === 'Enter') { e.preventDefault(); ACT.palRun(S.ui.pi) }
	}
	const enter = e.target.closest && e.target.closest('[data-enter]')
	if (enter && e.key === 'Enter' && ENTER[enter.dataset.enter]) { e.preventDefault(); ENTER[enter.dataset.enter](enter.value, enter, e) }
	if (enter && (e.key === 'ArrowUp' || e.key === 'ArrowDown') && enter.dataset.enter === 'term') termHistory(enter, e.key === 'ArrowUp' ? -1 : 1, e)
})
const ENTER = {}

// one tooltip for the whole page, placed where it does not cover what it explains
const tipEl = () => $('#tip')
function showTip(el) {
	const text = el.dataset.tip
	if (!text) return
	const tip = tipEl()
	const lines = text.split('\n')
	tip.className = lines.length === 1 && text.length < 42 ? 'short' : ''
	tip.innerHTML = lines.map((l) => `<p>${esc(l)}</p>`).join('')
	const r = el.getBoundingClientRect()
	tip.style.left = '0px'; tip.style.top = '0px'
	const w = tip.offsetWidth, h = tip.offsetHeight
	let x = r.left + r.width / 2 - w / 2
	x = Math.max(8, Math.min(innerWidth - w - 8, x))
	let y = r.top - h - 8
	if (y < 8) y = r.bottom + 8
	tip.style.left = x + 'px'; tip.style.top = y + 'px'
	tip.classList.add('show')
}
function hideTip() { tipEl().classList.remove('show') }
document.addEventListener('mouseover', (e) => {
	const t = e.target.closest('[data-tip]')
	if (t) showTip(t); else hideTip()
	const f = e.target.closest('[data-float]')
	if (f) showFloat(f, e); else hideFloat()
})
document.addEventListener('focusin', (e) => { const t = e.target.closest && e.target.closest('[data-tip]'); if (t) showTip(t) })
document.addEventListener('focusout', hideTip)
document.addEventListener('scroll', hideTip, true)
document.addEventListener('mousemove', (e) => {
	const c = e.target.closest('[data-chart]')
	if (c) {
		const r = c.getBoundingClientRect(), d = CHARTS[c.dataset.chart]
		if (!d) return
		const n = d.get().length
		const i = Math.round(((e.clientX - r.left) / r.width) * (n - 1))
		if (!HOVER || HOVER.id !== c.dataset.chart || HOVER.i !== i) { HOVER = { id: c.dataset.chart, i: clamp(i, 0, n - 1) }; c.innerHTML = chartInner(c.dataset.chart) }
	} else if (HOVER) { const el = $(`[data-chart="${HOVER.id}"]`); HOVER = null; if (el) el.innerHTML = chartInner(el.dataset.chart) }
	const f = e.target.closest('[data-float]')
	if (f) placeFloat(e)
})
function showFloat(el, e) {
	const [kind, id] = el.dataset.float.split('|')
	const fl = $('#float')
	if (fl.dataset.k !== el.dataset.float) { fl.innerHTML = FLOAT[kind] ? FLOAT[kind](id) : ''; fl.dataset.k = el.dataset.float }
	fl.classList.add('show')
	placeFloat(e)
}
function placeFloat(e) {
	const fl = $('#float'), w = fl.offsetWidth, h = fl.offsetHeight
	let x = e.clientX + 14, y = e.clientY - h - 14
	if (x + w > innerWidth - 8) x = e.clientX - w - 14
	if (y < 8) y = e.clientY + 18
	fl.style.left = x + 'px'; fl.style.top = y + 'px'
}
function hideFloat() { const fl = $('#float'); fl.classList.remove('show'); fl.dataset.k = '' }
const FLOAT = {}

window.addEventListener('hashchange', () => {
	const old = R
	R = route()
	S.ui.navOpen = false; S.ui.menu = null; HOVER = null
	if (R.name !== old.name || R.id !== old.id) { S.ui.sFind = ''; S.ui.sOnly = false }
	if (R.name === 'new' && R.id === 'app' && !(old.name === 'new' && old.id === 'app')) resetAdd && resetAdd()
	if (R.name === 'new' && R.id === 'server' && !(old.name === 'new' && old.id === 'server')) resetJoin && resetJoin()
	hideTip(); hideFloat()
	render({ top: !(R.name === old.name && R.id === old.id && R.tab === old.tab) })
})

// ============================================================ start
function boot() {
	let theme = null
	try { theme = localStorage.getItem('ss6-theme') } catch (e) {}
	if (!theme) theme = matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light'
	const q = new URLSearchParams(location.search)
	if (q.get('theme')) theme = q.get('theme')
	S.ui.theme = theme
	document.documentElement.dataset.theme = theme
	seedLogs()
	S.activity.sort((x, y) => y.at - x.at)
	R = route()
	if (R.name === 'new' && R.id === 'app') resetAdd()
	if (R.name === 'new' && R.id === 'server') resetJoin()
	render()
	setInterval(tick, 500)
}
