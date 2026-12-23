// One deploy, the whole of it (#811, 2026-11-28): the Deployments row opened
// wide. On top, the row's own words and the one action that fits; a failure
// says the step, that the version before is still live, and its fix; then
// the steps with their parts and what each waited for, and the log of the
// chosen step, with search, follow, timestamps, copy and download.
// Reached from each deploy row ("The whole deploy") at #/deploy/<id>.

/** The steps of a deploy, each with its parts, built from the app (a drawing's stand-in for the server's steps). */
function deploySteps(d) {
	const a = appOf(d.app)
	const built = a.parts.filter((p) => isCompute(p) && p.kind !== 'proxy')
	const managedDb = a.parts.find((p) => p.managed && p.kind === 'db')
	const web = a.parts.find((p) => p.kind === 'web')
	// Seconds each part took, and what it waited for first: steady numbers for the drawing.
	const s = [
		{ key: 'code', name: 'Get the code', took: 3, parts: [] },
		{ key: 'build', name: 'Build', took: 0, parts: [{ name: 'web, worker share one image', took: 74, waited: 40, wait: 'for a build slot: another app was building' }] },
		{ key: 'checks', name: 'GitHub checks', took: 0, parts: [{ name: 'test', took: 52 }, { name: 'lint', took: 18 }] },
		managedDb ? { key: 'release', name: 'Release step', took: 6, parts: [], note: 'Snapshot of ' + managedDb.name + ' taken first' } : null,
		{ key: 'start', name: 'Start and check', took: 0, parts: built.map((p, i) => ({ name: p.name + (p.copies > 1 ? ', ' + p.copies + ' copies' : ''), took: 14 + i * 4, note: p.kind === 'web' ? 'Answered /healthz 3 times' : 'Ran 10 s without stopping' })) },
		{ key: 'live', name: 'Go live', took: 1, parts: [], note: web ? 'Visitors moved to ' + d.commit + '; the old version kept for rolling back' : 'The old version stopped, kept for rolling back' },
	].filter(Boolean)
	if (!built.some((p) => p.kind === 'worker')) s[1].parts[0].name = 'web'
	for (const x of s) if (x.parts.length) x.took = Math.max(...x.parts.map((p) => (p.waited || 0) + p.took))
	// Where the deploy is: done, at, failed or not reached.
	const at = d.status === 'running' ? Math.min(d.step, s.length - 1) : d.status === 'failed' ? s.findIndex((x) => x.name === (d.failedAt || 'Build')) : s.length
	return s.map((x, i) => ({ ...x, state: i < at ? 'done' : i === at ? (d.status === 'failed' ? 'bad' : d.status === 'cancelled' ? 'off' : 'at') : 'todo' }))
}

/** The lines of one step (or all), from v6's log, with a time on each. */
function deployLogFor(d, key) {
	// Every line v6 writes for a deploy, by step; a failed one keeps its own lines.
	const a = appOf(d.app)
	const base = d.status === 'failed' ? fakeOldLog(d) : deployLines(a, d).flatMap((ls, s) => ls.map((text) => ({ s, text })))
	// The checks are lines of their own, between the build and the release step.
	const done = d.status !== 'running' || d.step > 1
	const checks = d.status === 'failed' ? [] : [
		{ s: 'checks', text: 'Waiting for the checks of ' + d.commit + ' on GitHub: test, lint' },
		{ s: 'checks', text: done ? 'lint passed in 18 s' : 'lint passed in 18 s' },
		...(done ? [{ s: 'checks', text: 'test passed in 52 s' }, { s: 'checks', text: 'Every check passed' }] : [{ s: 'checks', text: 'test is still running' }]),
	]
	let lines = [...base.filter((l) => l.s <= 1), ...checks, ...base.filter((l) => l.s > 1)]
	if (d.status === 'running') lines = lines.filter((l) => l.s === 'checks' ? d.step >= 1 : l.s <= d.step)
	lines = lines.map((l, i) => ({ ...l, at: d.at + i * 4000 }))
	const step = { code: [0], build: [1], checks: ['checks'], release: [2], start: [3, 4], live: [5] }[key]
	return key ? lines.filter((l) => step.includes(l.s)) : lines
}

ACT.depStep = (k) => { S.ui.depStep = S.ui.depStep === k ? null : k; render() }
ACT.depFollow = () => { S.ui.depFollow = !S.ui.depFollow; render() }
ACT.depTimes = () => { S.ui.depTimes = !S.ui.depTimes; render() }
ACT.depCopy = () => toast('Log copied', 'Secrets are hidden in what is copied.')
ACT.depDownload = (id) => toast('Downloading ' + id + '.log', 'The whole log, secrets hidden.')
ACT.depRaw = () => { S.ui.depRaw = !S.ui.depRaw; render() }
INPUT.depFind = (v) => { S.ui.depFind = v; render() }

VIEWS.deploy = (r) => {
	const d = S.deployments.find((x) => x.id === r.id)
	if (!d) return VIEWS.notfound()
	const a = appOf(d.app)
	const steps = deploySteps(d)
	const failed = steps.find((x) => x.state === 'bad')
	const sel = S.ui.depStep !== undefined ? S.ui.depStep : (steps.find((x) => x.state === 'at' || x.state === 'bad') || {}).key || null
	const liveNow = depsOf(d.app).find((x) => x.status === 'live')
	const word = { running: '<span class="tag brand">Deploying</span>', failed: '<span class="tag bad">Failed at ' + esc(d.failedAt || 'Build') + '</span>', live: '<span class="tag ok">Live</span>', done: '<span class="tag">Replaced</span>', cancelled: '<span class="tag">Cancelled</span>' }[d.status]
	const by = d.by === 'you' ? S.me.name : d.by === 'push' ? 'a push to ' + esc(a.branch) : esc(d.by)
	// The header's time is the steps' times added up, so the two always agree.
	const spent = steps.filter((x) => x.state === 'done' || x.state === 'bad').reduce((n, x) => n + x.took, 0)
	const total = d.status === 'running' ? dur(spent + 26) + ' so far' : 'took ' + dur(spent)
	const action = d.status === 'running'
		? `<button class="btn" data-act="cancelDep" data-a="${d.id}">Cancel</button>`
		: d.status === 'done'
			? `<button class="btn" data-act="rollback" data-a="${d.id}">${ic('undo')}Roll back to this</button>`
			: d.status === 'live'
				? `<button class="btn" data-act="deploy" data-a="${a.id}">${ic('rocket')}Deploy again</button>`
				: ''

	// The one banner that fits, never more than one.
	let banner = ''
	if (failed) {
		const oom = d.app === 'beleteye'
		banner = `<div class="dp-banner bad">
			<div style="flex:1 1 280px;min-width:0">
				<p><b>It stopped at ${esc(failed.name.toLowerCase())}. The version before${liveNow ? ' (' + esc(liveNow.commit) + ')' : ''} is still live.</b></p>
				<p class="muted" style="margin-top:2px">${oom ? 'The build ran out of memory: Next.js needs more than the 1 GB builds get on apps-01.' : 'A type error in the build: see the highlighted line.'}</p>
				<button class="ulink small" style="margin-top:6px" data-act="depRaw">${S.ui.depRaw ? 'Hide the error' : 'Show the error'}</button>
				${S.ui.depRaw ? `<pre class="dp-raw">${esc((fakeOldLog(d).find((l) => l.bad) || {}).text || '')}</pre>` : ''}
			</div>
			<div class="row-flex" style="gap:6px">
				<button class="btn ghost sm ai" data-act="explainDep" data-a="${d.id}">${ic('sparkle')}Explain</button>
				${oom ? `<button class="btn sm primary" data-act="fixBuild">Give builds 2 GB and retry</button>` : `<button class="btn sm primary" data-act="deploy" data-a="${a.id}">Retry from the build</button>`}
			</div>
		</div>`
	} else if (d.status === 'done' && liveNow) {
		banner = `<div class="dp-banner"><p style="flex:1">This version is no longer live. <a class="ulink" href="#/deploy/${liveNow.id}">${esc(liveNow.commit)}, ${esc(liveNow.msg)}</a> is, since ${when(liveNow.at)}.</p></div>`
	} else if (d.status === 'running' && steps.some((x) => x.state === 'at' && x.key === 'checks')) {
		banner = `<div class="dp-banner brand"><p style="flex:1"><b>The images are built and waiting for GitHub's checks.</b> They go live only when every check passes; the version before keeps serving until then.</p></div>`
	}

	const stepRows = steps.map((x) => {
		const icon = { done: ic('okc', 'ok-t'), at: ic('spin', 'spin brand-t'), bad: ic('badc', 'bad-t'), off: ic('ban', 'muted'), todo: ic('minus', 'muted') }[x.state]
		const open = sel === x.key
		const time = x.state === 'todo' ? '' : dur(x.took)
		return `<div class="dp-step st-${x.state} ${open ? 'on' : ''}">
			${x.state === 'todo' ? `<div class="dp-row off">${icon}<span class="n">${esc(x.name)}</span><time></time></div>` : `<button class="dp-row" data-act="depStep" data-a="${x.key}" aria-pressed="${open}">${icon}<span class="n">${esc(x.name)}</span><time>${time}</time></button>`}
			${x.state !== 'todo' && (x.parts.length || x.note) ? `<div class="dp-parts">
				${x.parts.map((p) => `<div class="dp-part"><span class="n">${esc(p.name)}</span><time>${x.state === 'done' || x.state === 'bad' ? dur(p.took) : ''}</time>${p.waited ? `<span class="w">waited ${dur(p.waited)} ${esc(p.wait)}</span>` : ''}${p.note && x.state === 'done' ? `<span class="w">${esc(p.note)}</span>` : ''}</div>`).join('')}
				${x.note && x.state === 'done' ? `<div class="dp-part"><span class="w" style="margin:0">${esc(x.note)}</span></div>` : ''}
			</div>` : ''}
		</div>`
	}).join('')

	const q = (S.ui.depFind || '').toLowerCase()
	const all = deployLogFor(d, sel)
	const shown = q ? all.filter((l) => l.text.toLowerCase().includes(q)) : all
	const selName = sel ? steps.find((x) => x.key === sel).name : 'Every step'
	const t = (ms) => new Date(ms).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })

	return `<header class="dp-head">
		<div style="flex:1;min-width:0">
			<p class="small muted"><a class="ulink" href="#/app/${a.id}/deployments">${esc(a.name)}</a> · production</p>
			<h1 class="h1 row-flex" style="gap:12px;margin-top:4px">${esc(d.msg)} ${word}</h1>
			<p class="dep-m" style="margin-top:6px"><span class="mono">${esc(d.commit)}</span><span>${by}, ${when(d.at)}</span><span>${total}</span><span>on ${esc(a.server)}</span></p>
		</div>
		${action}
	</header>
	${banner}
	<div class="dp-grid">
		<section>
			<h2 class="h2">Steps <span class="muted sub">${steps.filter((x) => x.state === 'done').length} of ${steps.length}</span></h2>
			<div class="dp-steps">${stepRows}</div>
			<p class="small muted" style="margin-top:10px">Click a step to read its lines. Times in ${tzOffset()}.</p>
		</section>
		<section style="min-width:0">
			<div class="dp-logbar">
				<h2 class="h2" style="flex:1 1 220px;min-width:0">${esc(selName)}${sel ? ` <span class="muted sub">·</span> <button class="ulink small" style="font-weight:400;white-space:nowrap" data-act="depStep" data-a="${sel}">Show every step</button>` : ''}</h2>
				<div class="dp-find">${ic('search', 'muted')}<input id="dep-find" data-in="depFind" placeholder="Find in this log" value="${esc(S.ui.depFind || '')}">${q ? `<span class="small muted">${shown.length} found</span>` : ''}</div>
			</div>
			<div class="term dp-term">${shown.map((l) => `<div class="ln ${l.bad ? 'hl' : ''}">${S.ui.depTimes ? `<span class="t">${t(l.at)}</span>` : ''}<span class="t">${esc(l.s === 'checks' ? 'checks' : STEP_NAMES[l.s] ? STEP_NAMES[l.s].split(' ')[0].toLowerCase() : '')}</span><span class="${l.bad ? 'e' : ''}">${esc(l.text)}</span>${l.bad ? `<button class="x" data-act="explainDep" data-a="${d.id}">${ic('sparkle', 'sm')} Explain</button>` : ''}</div>`).join('') || `<div class="ln"><span class="t">${q ? 'Nothing matches.' : 'No lines yet.'}</span></div>`}
				${d.status === 'running' && S.ui.depFollow !== false ? '<div class="ln"><span class="g">● following</span></div>' : ''}</div>
			<div class="row-flex" style="gap:4px;margin-top:8px">
				${d.status === 'running' ? `<button class="btn ghost xs" data-act="depFollow">${ic(S.ui.depFollow === false ? 'play' : 'pause')}${S.ui.depFollow === false ? 'Follow' : 'Stop following'}</button>` : ''}
				<button class="btn ghost xs" data-act="depTimes">${ic('clock')}${S.ui.depTimes ? 'Hide times' : 'Show times'}</button>
				<button class="btn ghost xs" data-act="depCopy">${ic('copy')}Copy</button>
				<button class="btn ghost xs" data-act="depDownload" data-a="${d.id}">${ic('download')}Download the whole log</button>
			</div>
		</section>
	</div>`
}
