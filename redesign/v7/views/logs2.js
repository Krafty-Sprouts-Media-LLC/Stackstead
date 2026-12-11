// An app's Logs, second version (#904, 2026-11-29). The live page had one
// layout for Every part and an older one when a part was picked, views that
// disagreed, part names cut short, and no copy, download, line count or sort.
// This version: one layout, the part is a filter; Live is a time choice; one
// stream with Time, Part, Level, Message; lines of a failed or replaced copy
// stay, marked; lines around one, a link to one; copy, download, ask.
// Opens at #/app/<app>/logs-2. From the study of all 25 references in
// redesign/README.md ("an app's logs, when the app has several parts").
// Telema's lines are its real ones from the test (#878).

;(() => {
	const css = document.createElement('style')
	css.textContent = `
	.l2bar { display: flex; flex-wrap: wrap; gap: 8px 10px; align-items: center; }
	.l2bar .input { height: 32px; }
	.l2chip { display: inline-flex; gap: 6px; align-items: center; height: 28px; padding: 0 10px; border-radius: 999px; font-size: 12.5px; background: var(--sunken); color: var(--ink-2); border: 0; cursor: pointer; }
	.l2chip.on { background: var(--ink); color: var(--bg); }
	.l2chip b { font-weight: 600; }
	.l2chip.err b { color: var(--bad-t); } .l2chip.on.err b { color: inherit; }
	.l2chart { display: flex; gap: 2px; align-items: flex-end; height: 56px; margin-top: 14px; }
	.l2chart button { flex: 1; border: 0; padding: 0; border-radius: 3px 3px 0 0; background: var(--line-2); cursor: pointer; min-height: 2px; }
	.l2chart button.err { background: var(--bad); opacity: .75; }
	.l2axis { display: flex; justify-content: space-between; font-size: 11.5px; color: var(--ink-3); margin-top: 4px; }
	.l2parts { display: flex; gap: 6px 16px; flex-wrap: wrap; margin-top: 10px; font-size: 12.5px; }
	.l2parts button { border: 0; background: none; padding: 0; cursor: pointer; color: var(--ink-2); }
	.l2tools { display: flex; flex-wrap: wrap; gap: 6px 8px; align-items: center; justify-content: space-between; margin-top: 16px; }
	.l2box { margin-top: 8px; border-radius: 12px; background: var(--term-bg, #0f1218); color: #d6dbe4; font-family: var(--mono); font-size: 12.5px; overflow: hidden; }
	.l2line { display: grid; grid-template-columns: 70px 132px 46px minmax(0, 1fr) auto; gap: 10px; padding: 3px 12px; align-items: baseline; }
	.l2line:hover { background: rgba(255,255,255,.04); }
	.l2line.old { box-shadow: inset 3px 0 0 rgba(255, 138, 138, .55); }
	.l2line.old .m, .l2line.old .p { opacity: .82; }
	.l2line.hit { background: rgba(255, 196, 0, .12); }
	.l2line .t { color: #8b93a1; }
	.l2line .p { display: flex; gap: 6px; align-items: center; min-width: 0; color: #c5cbd6; }
	.l2line .p i { width: 7px; height: 7px; border-radius: 50%; flex: none; }
	.l2line .lv { font-size: 11px; color: #8b93a1; }
	.l2line .lv.error { color: #ff8a8a; } .l2line .lv.warn { color: #f5c46b; }
	.l2line .m { white-space: pre; overflow: hidden; text-overflow: ellipsis; }
	.l2box.wrap .l2line .m { white-space: pre-wrap; overflow-wrap: anywhere; }
	.l2line .a { display: flex; gap: 4px; opacity: 0; }
	.l2line:hover .a, .l2line:focus-within .a { opacity: 1; }
	.l2line .a button { border: 0; background: rgba(255,255,255,.08); color: #d6dbe4; font-size: 11px; padding: 1px 7px; border-radius: 6px; cursor: pointer; }
	.l2sep { padding: 6px 12px; font-family: var(--sans); font-size: 12px; background: rgba(255, 138, 138, .1); color: #ffb4b4; border-top: 1px solid rgba(255,255,255,.06); border-bottom: 1px solid rgba(255,255,255,.06); }
	.l2box.not-t .l2line { grid-template-columns: 132px 46px minmax(0, 1fr) auto; } .l2box.not-t .l2line .t { display: none; }
	.l2ctx { display: flex; justify-content: space-between; gap: 10px; align-items: center; padding: 8px 12px; font-family: var(--sans); font-size: 12.5px; background: rgba(255,255,255,.06); }
	.l2ctx a { color: #9db8ff; }
	@media (max-width: 720px) {
		.l2line { grid-template-columns: auto minmax(0, 1fr) auto; }
		.l2line .m { grid-column: 1 / -1; white-space: pre-wrap; overflow-wrap: anywhere; }
		.l2line .a { opacity: 1; grid-row: 1; grid-column: 3; }
		.l2line .lv { display: none; }
		.l2axis { flex-wrap: wrap; } .l2axis span:nth-child(2) { order: 3; width: 100%; text-align: left; margin-top: 2px; }
	}`
	document.head.appendChild(css)
})()

const L2_HUE = { web: '#7aa2ff', worker: '#c79bff', 'worker-ed': '#e7a0d6', 'worker-media': '#9bd0ff', pg: '#5ec9b8', redis: '#ff8f7a', search: '#f2c46d', files: '#a6d58a' }

/** Telema's lines from the test, oldest first; `copy` marks lines of a copy that is gone. */
function l2Lines(a) {
	S.l2 = S.l2 || {}
	if (S.l2[a.id]) return S.l2[a.id]
	const L = []
	const add = (t, p, lv, m, copy) => L.push({ t, p, lv, m, copy })
	if (a.id !== 'telema') {
		// Any other app: a few plain lines from each of its parts.
		const ps = partsOf2(a)
		ps.forEach((p, i) => {
			const mm = String(40 + i * 2).padStart(2, '0')
			add(`20:${mm}:0${i}`, p.id, '', isCompute(p) ? `[${p.id}] started` : `${p.name} ready to accept connections`)
			if (p.id === 'worker-media') add(`20:${mm}:3${i}`, p.id, 'error', '[media] job failed queue=posters: timeout after 300s')
			add(`21:0${i}:1${i}`, p.id, '', isCompute(p) ? `[${p.id}] job done` : 'checkpoint complete')
		})
		S.l2[a.id] = L.sort((x, y) => x.t.localeCompare(y.t))
		return S.l2[a.id]
	}
	const fail842 = 'From the copy of the failed deploy at 8:42 PM, stopped at 20:43:13'
	add('20:43:09', 'web', '', '[telema] entrypoint: starting (TELEMA_PROCESS=web)', fail842)
	add('20:43:09', 'web', '', '[telema] entrypoint: web path, migrate then Next.js', fail842)
	add('20:43:12', 'web', 'error', 'Error: P1001: Can’t reach database server at localhost:5432', fail842)
	add('20:43:13', 'web', 'error', '[telema] migrate failed, exiting', fail842)
	// Stackstead's own line where a copy stopped (#1785, the owner's OK 2026-12-11): no Around or Link.
	L.push({ t: '20:43:13', p: 'web', lv: 'error', m: 'Stackstead: Web\'s copy stopped on its own (exit code 1).', copy: fail842, mark: true })
	for (const [s, q] of [['20:43:33', 'task-trash-purge'], ['20:43:33', 'notification-email'], ['20:43:49', 'wp-status-sync'], ['20:44:05', 'notification-email']]) {
		add(s, 'worker', 'error', `[worker] error queue=${q}: Error: connect ECONNREFUSED 127.0.0.1:6379`, 'From Worker’s copy of the 8:42 PM deploy, replaced at 21:06')
	}
	add('20:46:42', 'redis', '', 'Starting Redis Server')
	add('20:46:42', 'redis', 'warn', 'WARNING Memory overcommit must be enabled! Without it, a background save or replication may fail under low memory condition.')
	add('20:46:42', 'redis', '', 'Ready to accept connections tcp')
	add('20:46:50', 'pg', '', 'The files belonging to this database system will be owned by user "postgres".')
	add('20:46:52', 'pg', 'error', 'cp: cannot create regular file ‘/var/lib/stackstead/walspool/01a2239b…/.000000010000000000000001.part’: No such file or directory')
	add('20:46:52', 'pg', 'warn', 'archive command failed with exit code 1')
	add('20:46:53', 'pg', '', 'database system is ready to accept connections')
	L.push({ t: '21:06:00', p: 'worker', lv: '', m: 'Stackstead: Worker\'s copy was stopped by Stackstead to be replaced.', mark: true })
	add('21:06:35', 'worker', '', '[telema] entrypoint: starting (TELEMA_PROCESS=worker)')
	add('21:06:35', 'worker', '', '[telema] entrypoint: starting BullMQ worker (no migrate)')
	add('21:06:36', 'web', '', '[telema] entrypoint: web path, migrate then Next.js')
	add('21:06:39', 'web', '', 'Prisma: 14 migrations found, all applied')
	add('21:06:41', 'web', '', '▲ Next.js 16.1.0, ready on http://0.0.0.0:3000')
	add('21:07:02', 'web', '', 'GET /sign-in 200 in 41ms')
	add('21:07:05', 'worker', '', '[worker] job done queue=notification-email id=1873')
	add('21:07:18', 'web', 'warn', 'GOOGLE_CLIENT_ID is empty: Google sign-in is off')
	add('21:07:31', 'web', '', 'GET /api/health 200 in 3ms')
	S.l2[a.id] = L
	return L
}

const l2ui = () => (S.ui.l2 = S.ui.l2 || { part: 'all', time: '1h', level: 'all', q: '', n: '500', newest: false, wrap: false, ts: true, paused: false, ctx: null })
ACT.l2Set = (kv) => { const [k, v] = kv.split('='); const u = l2ui(); u[k] = v === 'true' ? true : v === 'false' ? false : v; u.ctx = null; render() }
ACT.l2Toggle = (k) => { const u = l2ui(); u[k] = !u[k]; render() }
ACT.l2Ctx = (i) => { l2ui().ctx = +i; render() }
ACT.l2CtxOff = () => { l2ui().ctx = null; render() }
ACT.l2Link = (i) => toast('Link copied', 'It opens these logs at this line, with the lines around it.')
ACT.l2Copy = () => toast('Copied', 'The lines shown, as text.')
ACT.l2Down = (f) => toast('Downloading telema-logs-2026-11-28.' + f, 'The lines that match, up to the count chosen.')
ACT.l2Ask = () => toast('Ask', 'The assistant reads the lines shown (secrets masked) and says what they mean: here, the worker is pointed at localhost instead of telema-redis.', 'brand')
INPUT.l2q = (v) => { l2ui().q = v; render() }

function tabLogs2(a) {
	const u = l2ui(), all = l2Lines(a)
	const parts = partsOf2(a)
	const name = (id) => parts.find((p) => p.id === id)?.name || id
	const byPart = all.filter((l) => u.part === 'all' || l.p === u.part)
	const byQ = byPart.filter((l) => !u.q || l.m.toLowerCase().includes(u.q.toLowerCase()))
	const counts = { error: byQ.filter((l) => l.lv === 'error').length, warn: byQ.filter((l) => l.lv === 'warn').length }
	let shown = byQ.filter((l) => u.level === 'all' || l.lv === u.level)
	let ctxNote = ''
	if (u.ctx != null) {
		const hit = all[u.ctx], at = all.indexOf(hit)
		shown = all.filter((l, i) => l.p === hit.p && Math.abs(i - at) <= 8)
		ctxNote = `<div class="l2ctx"><span>Lines around ${esc(hit.t)} in ${esc(name(hit.p))}</span><a href="javascript:void 0" data-act="l2CtxOff">Back to all lines</a></div>`
	}
	if (u.newest) shown = [...shown].reverse()
	// The chart: matches over the hour, red where most are errors.
	const buckets = Array.from({ length: 30 }, (_, i) => ({ n: 0, e: 0, i }))
	for (const l of byQ) { const [h, m] = l.t.split(':').map(Number); const b = Math.min(29, Math.max(0, Math.floor(((h - 20) * 60 + m - 30) / 2))); buckets[b].n++; if (l.lv === 'error') buckets[b].e++ }
	const mx = Math.max(1, ...buckets.map((b) => b.n))
	const perPart = parts.map((p) => [p, all.filter((l) => l.p === p.id && l.lv === 'error').length])
	const rows = []
	let lastCopy = null
	for (const l of shown) {
		if (l.copy && l.copy !== lastCopy) rows.push(`<div class="l2sep">${esc(l.copy)}</div>`)
		lastCopy = l.copy || null
		const i = all.indexOf(l)
		rows.push(`<div class="l2line${u.ctx === i ? ' hit' : ''}${l.copy ? ' old' : ''}" ${l.copy ? `title="${esc(l.copy)}"` : ''}>
			<span class="t num">${esc(l.t)}</span>
			<span class="p"><i style="background:${L2_HUE[l.p] || '#999'}"></i>${esc(name(l.p))}</span>
			<span class="lv ${l.lv}">${l.lv === 'error' ? 'error' : l.lv === 'warn' ? 'warn' : ''}</span>
			<span class="m">${esc(l.m)}</span>
			<span class="a">${l.mark ? '' : `<button data-act="l2Ctx" data-a="${i}" title="The lines just before and after, from the same part">Around</button><button data-act="l2Link" data-a="${i}" title="Copy a link to this line">Link</button>`}</span>
		</div>`)
	}
	return `<div class="l2bar">
			${partPick(parts, u.part, 'l2Set', Object.fromEntries(perPart.filter(([, n]) => n).map(([p, n]) => [p.id, n + ' error' + (n === 1 ? '' : 's')])), 'part=')}
			<select class="input" style="width:auto" aria-label="When" onchange="ACT.l2Set('time=' + this.value)">
				${[['live', 'Live'], ['1h', 'The last hour'], ['24h', 'The last 24 hours'], ['7d', 'The last 7 days'], ['custom', 'Pick a range…']].map(([v, l]) => `<option value="${v}" ${u.time === v ? 'selected' : ''}>${l}</option>`).join('')}
			</select>
			<input class="input" style="flex:1;min-width:180px" placeholder="Find text, as it is written, then Enter" value="${esc(u.q)}" data-ch="l2q" aria-label="Find text">
		</div>
		<div class="l2bar" style="margin-top:10px">
			<button class="l2chip ${u.level === 'all' ? 'on' : ''}" data-act="l2Set" data-a="level=all">All <b>${byQ.length}</b></button>
			<button class="l2chip err ${u.level === 'error' ? 'on' : ''}" data-act="l2Set" data-a="level=error">Errors <b>${counts.error}</b></button>
			<button class="l2chip ${u.level === 'warn' ? 'on' : ''}" data-act="l2Set" data-a="level=warn">Warnings <b>${counts.warn}</b></button>
		</div>
		${u.time === 'live' ? '' : `<div class="l2chart" aria-label="Lines over the last hour">${buckets.map((b) => `<button class="${b.e && b.e * 2 >= b.n ? 'err' : ''}" style="height:${Math.round((b.n / mx) * 100)}%" title="${b.n} lines, ${b.e} errors" aria-label="${b.n} lines" data-act="l2Set" data-a="time=custom"></button>`).join('')}</div>
		<div class="l2axis"><span>20:30</span><span>Lines over the last hour, red where most are errors. Click a bar to see only its minutes.</span><span>21:30</span></div>`}
		<div class="l2parts">${(() => {
			// Up to five parts: each one. More: only those with errors, then the rest in one phrase.
			const many = perPart.length > 5, bad = perPart.filter(([, n]) => n), quiet = perPart.length - bad.length
			const one = ([p, n]) => `<button data-act="l2Set" data-a="part=${p.id}"><i style="display:inline-block;width:7px;height:7px;border-radius:50%;background:${L2_HUE[p.id] || '#999'};margin-right:6px"></i>${esc(p.name)}: ${n ? `<b style="color: var(--bad-t)">${n} error${n === 1 ? '' : 's'}</b>` : 'no errors'}</button>`
			return many ? bad.map(one).join('') + `<span class="muted">${bad.length ? `The other ${quiet}` : `All ${quiet} parts`}: no errors</span>` : perPart.map(one).join('')
		})()}</div>
		<div class="l2tools">
			<div class="row-flex" style="gap:8px">
				<select class="input" style="width:auto;height:30px" aria-label="How many lines" onchange="ACT.l2Set('n=' + this.value)">${['100', '500', '1000', '5000'].map((n) => `<option ${u.n === n ? 'selected' : ''} value="${n}">${n} lines</option>`).join('')}</select>
				<button class="btn ghost sm" data-act="l2Toggle" data-a="newest">${u.newest ? 'Newest first' : 'Oldest first'}</button>
				<button class="btn ghost sm" data-act="l2Toggle" data-a="wrap">${u.wrap ? 'Wrap: on' : 'Wrap: off'}</button>
				<button class="btn ghost sm" data-act="l2Toggle" data-a="ts">${u.ts ? 'Times: on' : 'Times: off'}</button>
			</div>
			<div class="row-flex" style="gap:6px">
				${u.time === 'live' ? `<button class="btn ghost sm" data-act="l2Toggle" data-a="paused">${u.paused ? `${ic('play', 'sm')}Follow <span class="tag brand">3 new</span>` : `${ic('pause', 'sm')}Pause`}</button>` : ''}
				<button class="btn ghost sm" data-act="l2Copy">${ic('copy', 'sm')}Copy</button>
				<button class="btn ghost sm" data-act="l2Down" data-a="log">${ic('download', 'sm')}.log</button>
				<button class="btn ghost sm" data-act="l2Down" data-a="csv">${ic('download', 'sm')}.csv</button>
				<button class="btn ghost sm" data-act="l2Ask">${ic('sparkle', 'sm')}Ask</button>
			</div>
		</div>
		<div class="l2box${u.wrap ? ' wrap' : ''}${u.ts ? '' : ' not-t'}">
			${ctxNote}
			${rows.join('') || `<p style="padding:14px 12px;font-family:var(--sans);color:#8b93a1">No lines match.</p>`}
		</div>
		<p class="small muted" style="margin-top:8px">Times in your time zone (${tzOffset()}). Secrets are replaced with •••• before lines leave the server. Lines of a copy that stopped stay for 7 days.</p>`
}
