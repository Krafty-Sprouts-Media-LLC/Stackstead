// An app's Deployments, second version (#901, 2026-11-29). The first version
// (tabDeploys in views/apps.js) is one list; the live page then repeated the
// list, the progress and the trigger log once per part. This version: one
// list for the app, each deploy once, with a chip per part it covered and how
// that part did; the live deploy pinned first; a running one in place with
// each part's progress; a rollback as its own entry; a filter instead of
// repeated sections; one trigger log. Opens at #/app/<app>/deployments-2.
// From the study of all 25 references in redesign/README.md ("an app's
// deployments, when the app has several parts"). Telema's rows are its real
// deploys from the test (#878), plus a partly failed one and a rollback.

;(() => {
	const css = document.createElement('style')
	css.textContent = `
	.d2row { display: grid; grid-template-columns: 22px minmax(0, 1fr) auto; gap: 4px 12px; padding: 14px 0; align-items: start; }
	.d2row + .d2row { border-top: 1px solid var(--line); }
	.d2row .ttl { font-weight: 600; overflow-wrap: anywhere; }
	.d2row .ttl .mono { font-weight: 500; }
	.d2row .meta { font-size: 12.5px; color: var(--ink-3); margin-top: 2px; }
	.d2row .acts { display: flex; gap: 6px; align-items: center; justify-content: flex-end; flex-wrap: wrap; }
	.d2chips { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 8px; }
	.d2chip { display: inline-flex; align-items: center; gap: 5px; font-size: 12px; padding: 2px 8px; border-radius: 999px; background: var(--sunken); color: var(--ink-2); white-space: nowrap; }
	.d2chip.ok { background: var(--ok-soft); color: var(--ok-t); }
	.d2chip.bad { background: var(--bad-soft); color: var(--bad-t); }
	.d2chip.run { background: var(--brand-soft); color: var(--brand); }
	.d2chip.wait { background: var(--sunken); color: var(--ink-3); }
	.d2why { margin-top: 8px; font-size: 12.5px; padding: 8px 10px; border-radius: 9px; background: var(--bad-soft); color: var(--ink); }
	.d2why .mono { display: block; margin-top: 4px; color: var(--ink-2); overflow-wrap: anywhere; white-space: pre-wrap; }
	.d2live { border-radius: 12px; padding: 4px 14px; box-shadow: inset 0 0 0 1px var(--line); margin-top: 14px; }
	.d2confirm { grid-column: 2 / -1; margin-top: 10px; padding: 12px 14px; border-radius: 10px; background: var(--sunken); font-size: 13px; }
	.d2confirm .kv { padding: 6px 0; }
	.d2steps { display: flex; gap: 6px; flex-wrap: wrap; margin-top: 8px; font-size: 12px; color: var(--ink-3); align-items: center; }
	.d2steps b { font-weight: 500; color: var(--ink); }
	.d2tl { width: 100%; border-collapse: collapse; font-size: 13px; margin-top: 8px; }
	.d2tl th { text-align: left; font-weight: 500; color: var(--ink-3); padding: 6px 10px 6px 0; border-bottom: 1px solid var(--line); }
	.d2tl td { padding: 8px 10px 8px 0; border-bottom: 1px solid var(--line); vertical-align: top; }
	@media (max-width: 720px) {
		.d2row { grid-template-columns: 22px minmax(0, 1fr); }
		.d2row .acts { grid-column: 2; justify-content: flex-start; }
		.d2tl .hide-s { display: none; }
	}`
	document.head.appendChild(css)
})()

/** A version in words: the tag and a short digest, the full one on hover. */
const d2Ver = (v) => v.commit
	? `<span class="mono">${esc(v.commit)}</span> ${esc(v.msg)}`
	: `<span class="mono" title="${esc(v.digest)}">${esc(v.tag)} · ${esc(v.digest.slice(7, 14))}</span>`

/** A version's short form: the digest's first 7, or the commit. */
const d2Short = (v) => v.commit || v.digest.slice(7, 14)

/** Telema's deploys, newest first. */
function d2Deploys(a) {
	S.d2 = S.d2 || {}
	if (S.d2[a.id]) return S.d2[a.id]
	const img = (d) => ({ tag: 'latest', digest: 'sha256:' + d + '4e1f0c9a2b7d3e8f5a6c1b0d9e2f7a3c8b4d5e6f1a2b3c4d5e6f7a8b9c0d' })
	S.d2[a.id] = [
		{ id: 'd7', state: 'running', ver: img('7c41f02'), from: 'Registry', when: 'Started 40 s ago', step: 2,
			parts: [['web', 'run', 'starting'], ['worker', 'wait', 'waits for web']] },
		{ id: 'd6', state: 'live', rollback: 'the 9:07 PM deploy', ver: img('3a9d0b1'), from: 'You', when: '9:20 PM', took: '6 s',
			parts: [['web', 'ok', 'back to 3a9d0b1'], ['worker', 'ok', 'already on it']] },
		{ id: 'd5', state: 'partial', ver: img('9f2e7aa'), from: 'Registry', when: '9:15 PM', took: '38 s',
			parts: [['web', 'ok', 'live'], ['worker', 'bad', 'failed its health check']],
			why: { part: 'worker', text: 'Worker kept the 9:07 PM version. Its last lines:', out: 'Error: connect ECONNREFUSED 127.0.0.1:6379\n    at TCPConnectWrap.afterConnect (node:net:2083)' } },
		{ id: 'd4', state: 'done', ver: img('3a9d0b1'), from: 'You', when: '9:07 PM', took: '42 s',
			parts: [['pg', 'ok', 'started'], ['redis', 'ok', 'started'], ['web', 'ok', 'live'], ['worker', 'ok', 'live']] },
		{ id: 'd3', state: 'failed', ver: img('3a9d0b1'), from: 'You', when: '8:42 PM', took: '37 s',
			parts: [['web', 'bad', 'stopped before it was ready'], ['worker', 'ok', 'live']],
			why: { part: 'web', text: 'Nothing was live for Web before, so it is not running. Its last lines:', out: 'Error: P1001: Can’t reach database server at localhost:5432\n[telema] migrate failed, exiting' } },
		{ id: 'd2', state: 'failed', ver: { commit: 'bd2b4b5', msg: 'feat(wptsn): auto-link ignores the year (0.1.5)' }, from: 'You', when: '8:05 PM', took: '6 min 30 s', built: true,
			parts: [['web', 'bad', 'stopped before it was ready']],
			why: { part: 'web', text: 'Built here from Git. Its last lines:', out: 'Error: Environment variable not found: DATABASE_URL' } },
	]
	return S.d2[a.id]
}

const D2_STATE = {
	running: ['run', 'Deploying'], live: ['ok', 'Live now'], done: ['ok', 'Replaced'],
	partial: ['warn', 'Partly failed'], failed: ['bad', 'Failed'],
}
const d2Name = (a, id) => a.parts.find((p) => p.id === id)?.name || id

function d2Row(a, d) {
	const [tone, word] = D2_STATE[d.state]
	const icon = d.state === 'running' ? `<span class="spin" style="color:var(--brand)">${ic('spin')}</span>`
		: d.state === 'failed' ? ic('badc', 'bad-t') : d.state === 'partial' ? ic('alert', 'warn-t') : ic('okc', d.state === 'live' ? 'ok-t' : 'muted')
	const chips = d.parts.map(([id, t, what]) => `<span class="d2chip ${t}">${t === 'ok' ? ic('check', 'sm') : t === 'bad' ? ic('x', 'sm') : t === 'run' ? ic('spin', 'sm') : ''}${esc(d2Name(a, id))} <span style="opacity:.8">${esc(what)}</span></span>`).join('')
	const title = d.rollback ? `Rolled back to ${esc(d.rollback)} <span class="muted" style="font-weight:400">· ${d2Ver(d.ver)}</span>` : d2Ver(d.ver)
	const confirm = S.ui.d2Back === d.id ? `<div class="d2confirm">
			<b>Roll Telema back to the ${esc(d.when)} deploy?</b>
			<div class="lines" style="margin-top:6px">
				<div class="kv"><span>Web</span><span>3a9d0b1 (live now) → ${esc(d2Short(d.ver))}</span></div>
				<div class="kv"><span>Worker</span><span>3a9d0b1 (live now) → ${esc(d2Short(d.ver))}</span></div>
				<div class="kv"><span>PostgreSQL 18, Redis 8</span><span style="font-weight:400" class="muted">Not touched. Data is never rolled back.</span></div>
				<div class="kv"><span>Variables</span><span style="font-weight:400" class="muted">Keep their current values</span></div>
			</div>
			<div class="row-flex" style="margin-top:10px;gap:8px"><button class="btn primary sm" data-act="d2BackGo" data-a="${d.id}">Roll back</button><button class="btn ghost sm" data-act="d2BackNo">Cancel</button></div>
		</div>` : ''
	// The version live now can't be rolled back to; a row with it says so.
	const liveNow = d2Deploys(a).find((x) => x.state === 'live')
	const isLive = d.state !== 'live' && liveNow && d2Short(liveNow.ver) === d2Short(d.ver)
	const canBack = ['done', 'partial'].includes(d.state) && !d.built && !isLive
	return `<div class="d2row">
		<div style="padding-top:2px">${icon}</div>
		<div style="min-width:0">
			<div class="ttl">${title}</div>
			<div class="meta"><span class="${tone}-t" style="font-weight:500">${word}</span> · ${esc(d.from)}${d.built ? ', built here from Git' : ''} · ${esc(d.when)}${d.took ? ' · took ' + esc(d.took) : ''}</div>
			<div class="d2chips">${chips}</div>
			${d.state === 'running' ? `<div class="d2steps">${['Pull', 'Release step', 'Start Web', 'Start Worker', 'Go live'].map((s, i) => `<span>${i < d.step ? ic('check', 'sm ok-t') : i === d.step ? `<b>${esc(s)}</b>` : esc(s)}${i < d.step ? ' ' + esc(s) : ''}</span>`).join('<span>›</span>')}</div>` : ''}
			${d.why ? `<div class="d2why">${esc(d.why.text)}<span class="mono">${esc(d.why.out)}</span></div>` : ''}
		</div>
		<div class="acts">
			${d.state === 'running' ? `<button class="btn ghost sm">Cancel</button>` : ''}
			${d.why ? `<button class="btn ghost sm" data-act="d2Explain">${ic('sparkle', 'sm')}Explain</button>` : ''}
			${canBack ? `<button class="btn ghost sm" data-act="d2Back" data-a="${d.id}">${ic('undo', 'sm')}Roll back to this</button>` : isLive ? `<span class="small muted">This version is live</span>` : ''}
			<a class="link small" href="#/deploy/telema">The whole deploy</a>
		</div>
		${confirm}
	</div>`
}

ACT.d2Part = (p) => { S.ui.d2Part = p; render() }
ACT.d2State = () => { S.ui.d2State = $('#d2-state').value; render() }
ACT.d2Back = (id) => { S.ui.d2Back = S.ui.d2Back === id ? null : id; render() }
ACT.d2BackNo = () => { S.ui.d2Back = null; render() }
ACT.d2BackGo = () => { S.ui.d2Back = null; toast('Rolling back', 'A new entry is added: "Rolled back to the 9:07 PM deploy". Only Web changes.'); render() }
ACT.d2Explain = () => toast('Explain', 'The assistant reads the failed copy’s last lines and says what went wrong.', 'brand')

function tabDeploys2(a) {
	const all = d2Deploys(a)
	const part = S.ui.d2Part || 'all', state = S.ui.d2State || 'all'
	const covers = (d) => part === 'all' || d.parts.some(([id]) => id === part)
	const list = all.filter((d) => covers(d) && (state === 'all' || (state === 'failed' ? ['failed', 'partial'].includes(d.state) : d.state === state)))
	const running = list.filter((d) => d.state === 'running'), live = list.find((d) => d.state === 'live')
	const rest = list.filter((d) => d !== live && d.state !== 'running')
	const parts = partsOf2(a)
	const trig = [
		['9:24 PM', 'Web, Worker', 'Registry', 'Started: a new latest (7c41f02)'],
		['9:20 PM', 'Web, Worker', 'You', 'Rolled back to the 9:07 PM deploy'],
		['9:15 PM', 'Web, Worker', 'Registry', 'Deployed latest (9f2e7aa); Worker failed'],
		['9:07 PM', 'Everything', 'You', 'Deployed, with the new databases'],
	]
	return `<div class="row-flex" style="justify-content:space-between;gap:12px;align-items:flex-start">
			<p class="muted" style="max-width:640px">New versions come from the registry: <span class="mono" style="color:var(--ink-2)">ghcr.io/krafty-sprouts-media-llc/telema</span>, tag <span class="mono" style="color:var(--ink-2)">latest</span>, checked every minute. Times in your time zone (${tzOffset()}).</p>
			<button class="btn primary" disabled data-tip="A deploy is running; another waits until it ends">${ic('rocket')}Deploy</button>
		</div>
		<div class="row-flex" style="margin-top:16px;gap:10px;justify-content:space-between">
			${partPick(parts, part, "d2Part")}
			<select id="d2-state" class="input" style="width:auto;height:32px" data-act="d2State" onchange="ACT.d2State()" aria-label="State">
				${[['all', 'Every state'], ['failed', 'Failed or partly'], ['done', 'Replaced']].map(([v, l]) => `<option value="${v}" ${state === v ? 'selected' : ''}>${l}</option>`).join('')}
			</select>
		</div>
		${running.length ? `<div style="margin-top:14px">${running.map((d) => d2Row(a, d)).join('')}</div>` : ''}
		${live ? `<div class="d2live">${d2Row(a, live)}</div>` : ''}
		<div style="margin-top:6px">${rest.map((d) => d2Row(a, d)).join('') || (live || running.length ? '' : '<p class="empty">No deploys of this part yet.</p>')}</div>

		<section class="sec" style="margin-top:30px"><h2 class="h2">What asked for a deploy ${hint('Every request to deploy, from you, CI or the registry, and what happened. Checks that found nothing new are one line.')}</h2>
			<table class="d2tl"><thead><tr><th>At</th><th class="hide-s">Parts</th><th>From</th><th>What happened</th></tr></thead><tbody>
				${trig.map(([at, p, f, w]) => `<tr><td class="num">${at}</td><td class="hide-s">${esc(p)}</td><td>${esc(f)}</td><td>${esc(w)}</td></tr>`).join('')}
			</tbody></table>
			<p class="small muted" style="margin-top:8px">Registry: last checked 9:24 PM. Checks that found nothing new are not listed.</p>
		</section>`
}
