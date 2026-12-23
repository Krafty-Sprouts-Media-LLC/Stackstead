// Changes waiting for a deploy, second version (2026-11-29, after the real
// test #878). The first version (drawPending in app.js) is a large dark block
// over the bottom of every page with a long second line, it counted Add an
// app's own set-up as changes ("15 not deployed"), and Review never said which
// parts a deploy restarts. This version: one slim line the page leaves room
// for; a mark on each tab with changes; only the person's changes count, and
// an app never deployed says so instead; Review lists changes by part with
// before and after and Undo, says what deploying does to each part, warns
// first; while a deploy runs, these wait. Opens at #/app/<app>/changes-2 with
// a row of drawing links on top to step through its states. From the study of
// all 25 references in redesign/README.md ("changes waiting for a deploy").

;(() => {
	const css = document.createElement('style')
	css.textContent = `
	body.c2-on #pending-root { display: none; }
	body.c2-on .main { padding-bottom: 76px; }
	.c2nav { display: flex; flex-wrap: wrap; gap: 4px 12px; font-size: 12.5px; color: var(--ink-3); padding: 0 0 12px; margin-bottom: 14px; border-bottom: 1px dashed var(--line-2); }
	.c2nav a.on { color: var(--ink); font-weight: 500; }
	.c2bar { position: fixed; z-index: 50; left: calc(248px + 50%); transform: translateX(calc(-50% - 124px)); bottom: 16px; display: flex; align-items: center; gap: 10px; height: 44px; padding: 0 6px 0 14px; max-width: min(680px, calc(100vw - 290px)); border-radius: 12px; background: var(--bg); box-shadow: 0 0 0 1px var(--line-2), 0 10px 28px -12px rgb(18 21 28 / .35); font-size: 13px; }
	body.ai-open .c2bar { left: calc(248px + (100% - 668px) / 2); }
	.c2bar .w { min-width: 0; display: flex; gap: 6px; align-items: baseline; white-space: nowrap; overflow: hidden; }
	.c2bar .w b { font-weight: 600; }
	.c2bar .w span { color: var(--ink-3); overflow: hidden; text-overflow: ellipsis; }
	.c2bar .dot { flex: none; }
	.c2mark { display: inline-block; width: 6px; height: 6px; border-radius: 50%; background: var(--warn); margin-left: 5px; vertical-align: 2px; }
	.c2sheet { position: fixed; z-index: 60; top: 0; right: 0; bottom: 0; width: min(460px, 100vw); background: var(--bg); box-shadow: -1px 0 0 var(--line), var(--shadow); display: flex; flex-direction: column; animation: slide .24s var(--ease); }
	.c2sheet .hd { padding: 18px 20px 12px; border-bottom: 1px solid var(--line); }
	.c2sheet .bd { padding: 6px 20px 20px; overflow: auto; flex: 1; }
	.c2sheet .ft { padding: 12px 20px; border-top: 1px solid var(--line); display: flex; gap: 8px; align-items: center; }
	.c2part { margin-top: 16px; }
	.c2part > p { font-size: 11.5px; font-weight: 500; color: var(--ink-3); margin-bottom: 2px; }
	.c2ch { display: grid; grid-template-columns: minmax(0, 1fr) auto; gap: 2px 10px; padding: 9px 0; border-top: 1px solid var(--line); align-items: center; }
	.c2ch .k { font-family: var(--mono); font-weight: 500; font-size: 12.5px; }
	.c2ch .ba { grid-column: 1; font-size: 12.5px; color: var(--ink-3); overflow-wrap: anywhere; }
	.c2ch .ba s { color: var(--ink-3); } .c2ch .ba b { color: var(--ink); font-weight: 500; }
	.c2ch button { grid-row: 1 / span 2; grid-column: 2; }
	.c2does { margin-top: 18px; border-radius: 12px; padding: 4px 14px; box-shadow: inset 0 0 0 1px var(--line); }
	.c2warn { margin-top: 14px; display: flex; gap: 8px; padding: 10px 12px; border-radius: 10px; background: var(--warn-soft); font-size: 12.5px; }
	.c2fresh { margin-top: 12px; display: flex; gap: 8px; padding: 10px 12px; border-radius: 10px; background: var(--brand-soft); font-size: 12.5px; }
	@media (max-width: 720px) {
		.c2bar { left: 12px; right: 12px; transform: none; max-width: none; }
		.c2bar .w span { display: none; }
		.c2bar .deploy { display: none; }
		.c2sheet { width: 100vw; }
	}`
	document.head.appendChild(css)
	// The old bar is hidden only while this drawing is open.
	const sync = () => document.body.classList.toggle('c2-on', location.hash.includes('/changes-2'))
	addEventListener('hashchange', sync)
	sync()
})()

const C2_STATES = [['waiting', 'Changes waiting'], ['review', 'Review open'], ['fresh', 'Changed since you looked'], ['running', 'A deploy is running'], ['never', 'Never deployed (Bingegy)']]

/** Telema's changes waiting, by part: [part, what, before, after]. */
function c2List(a) {
	S.c2 = S.c2 || {}
	if (!S.c2[a.id]) S.c2[a.id] = [
		['all', 'S3_BUCKET', 'telema-local', 'telema-files', 'var'],
		['web', 'Memory', '512 MB', '768 MB', 'size'],
		['worker', 'TELEMA_PROCESS', '(not set)', 'worker', 'var'],
	]
	return S.c2[a.id]
}
const c2Name = (a, id) => id === 'all' ? 'Every part' : (a.parts.find((p) => p.id === id)?.name || id)

ACT.c2Review = () => { S.ui.c2open = true; render() }
ACT.c2Close = () => { S.ui.c2open = false; render() }
ACT.c2Undo = (i) => { const a = appOf(R.id), L = c2List(a), [, k] = L[+i]; L.splice(+i, 1); toast('Undone', k + ' is back to what is live.'); render() }
ACT.c2UndoAll = () => { const a = appOf(R.id); S.c2[a.id] = []; S.ui.c2open = false; toast('Every change undone', a.name + ' stays as it is live.'); render() }
// Deploy hands the changes to the deploy: they leave "waiting", the bar follows that deploy
// (restarting, then live), then goes. A deploy already running only makes them wait (state "running").
ACT.c2Deploy = () => {
	const a = appOf(R.id), L = c2List(a)
	S.ui.c2open = false
	if (!L.length || S.ui.c2go) return render()
	S.ui.c2go = { app: a.id, n: L.length, step: 'going' }
	S.c2[a.id] = []
	render()
	clearTimeout(S.ui.c2t)
	S.ui.c2t = setTimeout(() => { if (S.ui.c2go) { S.ui.c2go.step = 'live'; render() }
		S.ui.c2t = setTimeout(() => { S.ui.c2go = null; render() }, 4000) }, 5000)
}
/** The drawing's reset: puts the three sample changes back. */
ACT.c2Again = () => { const a = appOf(R.id); clearTimeout(S.ui.c2t); S.ui.c2go = null; delete S.c2[a.id]; S.ui.c2state = 'waiting'; render() }

/** The new bar, for this app and state. */
function c2Bar(a, state) {
	const L = c2List(a), go = S.ui.c2go
	if (go && go.app === a.id) {
		const n = `${go.n} change${go.n === 1 ? '' : 's'}`
		return go.step === 'going'
			? `<div class="c2bar" role="status"><span class="spin" style="color:var(--brand)">${ic('spin', 'sm')}</span><div class="w"><b>Deploying your ${n}</b><span>· Web and Worker restarting, 1 of 2</span></div>
				<a class="btn ghost sm" href="#/app/${a.id}/deployments-2">Watch</a></div>`
			: `<div class="c2bar" role="status"><i class="dot ok"></i><div class="w"><b>Your ${n} are live</b><span>· deployed in 38 s</span></div>
				<a class="btn ghost sm" href="#/app/${a.id}/deployments-2">See the deploy</a></div>`
	}
	if (state === 'never') {
		return `<div class="c2bar" role="status"><i class="dot"></i><div class="w"><b>${esc(a.name)} has not been deployed yet</b><span>· 8 parts, set up by Add an app</span></div>
			<button class="btn ghost sm" data-act="c2Review">Review</button><button class="btn brand sm deploy" data-act="c2Deploy">${ic('rocket')}Deploy for the first time</button></div>`
	}
	if (!L.length) return ''
	const kinds = [...new Set(L.map((c) => c[4] === 'var' ? 'Variables' : 'Settings'))].join(', ')
	if (state === 'running') {
		return `<div class="c2bar" role="status"><span class="spin" style="color:var(--brand)">${ic('spin', 'sm')}</span><div class="w"><b>A deploy is running</b><span>· your ${L.length} change${L.length === 1 ? '' : 's'} wait for it</span></div>
			<button class="btn ghost sm" data-act="c2Review">Review</button><button class="btn brand sm deploy" disabled data-tip="It starts once the running deploy ends">${ic('rocket')}Deploy</button></div>`
	}
	return `<div class="c2bar" role="status"><i class="dot warn"></i><div class="w"><b>${L.length} change${L.length === 1 ? '' : 's'} waiting</b><span>· ${kinds}</span></div>
		<button class="btn ghost sm" data-act="c2Review">Review</button><button class="btn brand sm deploy" data-act="c2Deploy">${ic('rocket')}Deploy</button></div>`
}

/** Review: the changes by part, before and after, and what deploying does. */
function c2Sheet(a, state) {
	if (state === 'never') {
		return `<aside class="c2sheet" role="dialog" aria-label="Before the first deploy">
			<div class="hd"><div class="row-flex" style="justify-content:space-between"><b style="font-size:15px">${esc(a.name)}'s first deploy</b><button class="btn ghost icon sm" data-act="c2Close" aria-label="Close">${ic('x')}</button></div>
				<p class="small muted" style="margin-top:4px">Add an app set these up. Nothing runs until this deploy; none of it is a change to undo.</p></div>
			<div class="bd">
				<div class="c2does lines">
					<div class="kv"><span>Starts first</span><span style="font-weight:400">PostgreSQL 18, Redis 8, Meilisearch, Files, each waited for until ready</span></div>
					<div class="kv"><span>Then</span><span style="font-weight:400">Web, Worker, Worker editorial, Worker media, from the image</span></div>
					<div class="kv"><span>Variables</span><span style="font-weight:400">30 set; <b style="color:var(--warn-t)">14 still need a value</b></span></div>
				</div>
				<div class="c2warn">${ic('alert', 'warn-t')}<span>14 variables still need a value, so this deploy cannot start yet. <a class="link" href="#/app/${a.id}/variables-2">Set them</a></span></div>
			</div>
			<div class="ft"><button class="btn brand" disabled>${ic('rocket')}Deploy for the first time</button><span class="small muted">Waits for the 14 variables</span></div>
		</aside>`
	}
	const L = c2List(a)
	const parts = [...new Set(L.map((c) => c[0]))]
	const touched = new Set(L.some((c) => c[0] === 'all') ? ['web', 'worker'] : L.map((c) => c[0]))
	return `<aside class="c2sheet" role="dialog" aria-label="Changes waiting">
		<div class="hd"><div class="row-flex" style="justify-content:space-between"><b style="font-size:15px">${L.length} change${L.length === 1 ? '' : 's'} waiting in ${esc(a.name)}</b><button class="btn ghost icon sm" data-act="c2Close" aria-label="Close">${ic('x')}</button></div>
			<p class="small muted" style="margin-top:4px">Saved, not live. Kept until you deploy or undo them, on any device.</p></div>
		<div class="bd">
			${state === 'fresh' ? `<div class="c2fresh">${ic('info', 'brand-t')}<span>Something changed since you opened this: Ada set Web's memory to 768 MB. The list below is up to date.</span></div>` : ''}
			${parts.map((pid) => `<div class="c2part"><p>${esc(c2Name(a, pid))}</p>${L.map((c, i) => c[0] === pid ? `<div class="c2ch"><span class="k" style="${c[4] === 'var' ? '' : 'font-family:inherit'}">${esc(c[1])}</span><span class="ba"><s>${esc(c[2])}</s> → <b>${esc(c[3])}</b></span><button class="btn ghost sm" data-act="c2Undo" data-a="${i}">Undo</button></div>` : '').join('')}</div>`).join('')}
			<p class="small muted" style="margin-top:18px;font-weight:500;color:var(--ink-2)">What deploying does</p>
			<div class="c2does lines">
				${a.parts.filter((p) => !p.external).map((p) => `<div class="kv"><span>${esc(p.name)}</span><span style="font-weight:400" class="${touched.has(p.id) ? '' : 'muted'}">${touched.has(p.id) ? (p.id === 'web' ? 'Restarts with 768 MB and the new S3_BUCKET' : 'Restarts with the new variables') : 'Not touched'}</span></div>`).join('')}
				<div class="kv"><span>Building</span><span style="font-weight:400" class="muted">Nothing is built: the image stays the same</span></div>
			</div>
			<div class="c2warn">${ic('alert', 'warn-t')}<span>Before you deploy: <b>S3_BUCKET</b> changes where Telema keeps files. Files already in <span class="mono">telema-local</span> stay there; Telema won't see them.</span></div>
			<p class="small muted" style="margin-top:14px">A deploy from CI or the registry takes only the new image; these changes wait for a deploy from here.</p>
		</div>
		<div class="ft">
			${state === 'running' ? `<button class="btn brand" disabled>${ic('rocket')}Deploy</button><span class="small muted">A deploy is running; these wait for it.</span>`
				: `<button class="btn brand" data-act="c2Deploy">${ic('rocket')}Deploy</button><button class="btn ghost" data-act="c2UndoAll">Undo all</button>`}
		</div>
	</aside>`
}

function tabChanges2(a, r) {
	const state = S.ui.c2state || 'waiting'
	const app = a
	const open = !!S.ui.c2open
	setTimeout(() => {
		// The bar and Review live outside the page, as the real ones would.
		let root = $('#c2-root')
		if (!root) { root = document.createElement('div'); root.id = 'c2-root'; document.body.appendChild(root) }
		root.innerHTML = (open ? '' : c2Bar(app, state)) + (open ? c2Sheet(app, state) : '')
	}, 0)
	return `<nav class="c2nav" aria-label="Drawing: the states of changes waiting"><span>Drawing:</span>${C2_STATES.map(([k, n]) => `<a href="javascript:void 0" class="${state === k ? 'on' : ''}" data-act="c2State" data-a="${k}">${n}</a>`).join('')}<a href="javascript:void 0" data-act="c2Again">Start again</a></nav>
		${tabOverview2(app, r)}`
}
ACT.c2State = (k) => {
	S.ui.c2state = k
	clearTimeout(S.ui.c2t); S.ui.c2go = null
	if (k !== 'never') delete S.c2?.telema
	S.ui.c2open = ['review', 'fresh'].includes(k)
	// Never deployed is drawn on Bingegy; the other states on Telema.
	const want = k === 'never' ? 'bingegy' : 'telema'
	if (R.id !== want) location.hash = '#/app/' + want + '/changes-2'
	else render()
}
// Leaving the drawing removes its bar.
addEventListener('hashchange', () => { if (!location.hash.includes('/changes-2')) $('#c2-root')?.remove() })

/** Tab marks: a small dot on each tab with changes waiting (Variables, Settings). */
const C2_MARKS = new Proxy({ variables: true, settings: true }, { get: (t, k) => (S.ui.c2state === 'never' ? false : t[k]) })
