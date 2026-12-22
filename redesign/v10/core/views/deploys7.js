// An app's Deployments, V7 (#1039). The content is deployments-2's, approved
// 2026-11-29 (one list for the app, each deploy once with how each part did, a
// rollback as its own entry, one trigger log). V7 changes how it uses the screen:
//   - what is live now leads, in one line with where new versions come from;
//   - the list is one line per deploy, columns that line up, so twenty fit;
//   - the chosen deploy opens beside the list: its steps, each part, the last
//     lines when it failed, and what can be done, next to the row, not 1,500px
//     away from it. On a narrow screen it opens under its row instead.
// Opens at #/app/<app>/deployments. The second version stays at deployments-2,
// the first at deployments-1.

const D7_TAIL = {
	d7: 'Web   pulled latest (7c41f02), 2 copies\nWeb   copy 1 starting, waiting for /healthz\nWeb   copy 1: GET /healthz 200 in 41 ms',
	d6: 'Web   switched back to 3a9d0b1\nWeb   2 of 2 copies answer /healthz\nproxy visitors moved to 3a9d0b1',
	d4: 'pg    PostgreSQL 18 ready, 2.1 GB\nredis Redis 8 ready\nWeb   2 of 2 copies answer /healthz\nproxy visitors moved to 3a9d0b1',
}

/** The steps a deploy went through, each with how it did. */
function d7Steps(a, d) {
	if (d.rollback) return [...d.parts.map(([id, t, what]) => [d2Name(a, id) + ' ' + what, t]), ['Visitors moved', 'ok']]
	const bad = d.parts.some(([, t]) => t === 'bad')
	const allBad = d.parts.every(([, t]) => t === 'bad')
	return [
		[d.built ? 'Built from Git' : 'Pulled the image', 'ok'],
		['Backed up the databases', 'ok'],
		['Release step', 'ok'],
		...d.parts.map(([id, t]) => ['Started ' + d2Name(a, id), t]),
		['Visitors moved', d.state === 'running' ? 'wait' : allBad ? 'skip' : bad ? 'ok' : 'ok'],
	]
}
const D7_MARK = { ok: ['check', 'ok-t'], bad: ['x', 'bad-t'], run: ['spin', 'brand-t spin'], wait: ['clock', 'muted'], skip: ['minus', 'muted'] }

ACT.d7Sel = (id) => { S.ui.d7Sel = id; S.ui.d2Back = null; render() }

function d7Icon(d) {
	return d.state === 'running' ? `<span class="spin" style="color:var(--brand);display:inline-flex">${ic('spin')}</span>`
		: d.state === 'failed' ? ic('badc', 'bad-t') : d.state === 'partial' ? ic('alert', 'warn-t') : ic('okc', d.state === 'live' ? 'ok-t' : 'muted')
}

function d7Row(a, d, on) {
	const [tone, word] = D2_STATE[d.state]
	const parts = d.parts.map(([id, t, what]) => `<span class="d7-p is-${t}" data-tip="${esc(d2Name(a, id) + ': ' + what)}"><i></i>${esc(d2Name(a, id))}</span>`).join('')
	return `<button class="d7-row ${on ? 'on' : ''}" data-act="d7Sel" data-a="${d.id}" aria-pressed="${on}">
		<span class="d7-ic">${d7Icon(d)}</span>
		<span class="d7-ver">${d.rollback ? `<b>Rolled back</b> <span class="mono">to ${esc(d2Short(d.ver))}</span>` : d.ver.commit ? `<span class="mono">${esc(d.ver.commit)}</span> <span class="msg">${esc(d.ver.msg)}</span>` : `<span class="mono">${esc(d.ver.tag)} · ${esc(d2Short(d.ver))}</span>`}</span>
		<span class="d7-st ${tone}-t">${d.state === 'live' ? '<span class="tag ok">Live now</span>' : esc(word)}</span>
		<span class="d7-ps">${parts}</span>
		<span class="d7-by">${esc(d.from)}</span>
		<span class="d7-at num">${esc(d.when.replace('Started ', ''))}</span>
		<span class="d7-took num">${d.took ? esc(d.took) : '<span class="muted">…</span>'}</span>
	</button>`
}

function d7Detail(a, d) {
	const [tone, word] = D2_STATE[d.state]
	const liveNow = d2Deploys(a).find((x) => x.state === 'live')
	const isLive = d.state !== 'live' && liveNow && d2Short(liveNow.ver) === d2Short(d.ver)
	const canBack = ['done', 'partial'].includes(d.state) && !d.built && !isLive
	const steps = d7Steps(a, d)
	const tail = d.why ? d.why.out : D7_TAIL[d.id]
	const confirm = S.ui.d2Back === d.id ? `<div class="d7-confirm">
			<p><b>Roll ${esc(a.name)} back to the ${esc(d.when)} deploy?</b></p>
			<dl>
				<div><dt>Web, Worker</dt><dd><span class="mono">${esc(d2Short(liveNow.ver))}</span> → <span class="mono">${esc(d2Short(d.ver))}</span></dd></div>
				<div><dt>PostgreSQL 18, Redis 8</dt><dd class="muted">Not touched: data is never rolled back</dd></div>
				<div><dt>Variables</dt><dd class="muted">Keep their current values</dd></div>
			</dl>
			<div class="row-flex" style="gap:8px;margin-top:12px"><button class="btn primary sm" data-act="d2BackGo" data-a="${d.id}">Roll back</button><button class="btn ghost sm" data-act="d2BackNo">Cancel</button></div>
		</div>` : ''
	return `<div class="d7-detail">
		<div class="d7-dh">
			<span class="d7-ic">${d7Icon(d)}</span>
			<div style="min-width:0">
				<p class="d7-dt">${d.rollback ? 'Rolled back to ' + esc(d.rollback) : d.ver.commit ? esc(d.ver.msg) : `<span class="mono">${esc(d.ver.tag)} · ${esc(d2Short(d.ver))}</span>`}</p>
				<p class="d7-dm"><span class="${tone}-t" style="font-weight:500">${esc(word)}</span> · ${esc(d.from)}${d.built ? ', built here from Git' : ''} · ${esc(d.when)}${d.took ? ' · took ' + esc(d.took) : ''}</p>
			</div>
		</div>
		${d.why ? `<p class="d7-why">${ic('alert', 'sm bad-t')}<span>${esc(d.why.text.replace(/ Its last lines:$/, ''))}</span></p>` : ''}
		<ol class="d7-steps">${steps.map(([s, t]) => { const [i, c] = D7_MARK[t] || D7_MARK.ok; return `<li class="is-${t}"><span class="m">${ic(i, 'sm ' + c)}</span>${esc(s)}</li>` }).join('')}</ol>
		${tail ? `<div class="d7-tail"><p class="lbl">${d.why ? 'Its last lines' : 'The last lines'}</p><pre class="term">${esc(tail)}</pre></div>` : ''}
		<div class="d7-acts">
			${d.state === 'running' ? `<button class="btn sm">${ic('x', 'sm')}Cancel</button>` : ''}
			${d.why ? `<button class="btn ghost sm ai" data-act="d2Explain">${ic('sparkle', 'sm')}Explain</button>` : ''}
			${canBack ? `<button class="btn sm" data-act="d2Back" data-a="${d.id}">${ic('undo', 'sm')}Roll back to this</button>` : isLive ? '<span class="small muted">This version is live</span>' : ''}
			<a class="btn ghost sm" href="#/deploy/telema" style="margin-left:auto">Every step and log ${ic('arrow', 'sm')}</a>
		</div>
		${confirm}
	</div>`
}

function tabDeploys7(a) {
	const all = d2Deploys(a)
	const part = S.ui.d2Part || 'all', state = S.ui.d2State || 'all'
	const covers = (d) => part === 'all' || d.parts.some(([id]) => id === part)
	const list = all.filter((d) => covers(d) && (state === 'all' || (state === 'failed' ? ['failed', 'partial'].includes(d.state) : d.state === state)))
	const sel = list.find((d) => d.id === S.ui.d7Sel) || list[0]
	const live = all.find((d) => d.state === 'live')
	const running = all.find((d) => d.state === 'running')
	const failed = all.filter((d) => ['failed', 'partial'].includes(d.state)).length
	const trig = [
		['9:24 PM', 'Web, Worker', 'Registry', 'Started: a new latest (7c41f02)'],
		['9:20 PM', 'Web, Worker', 'You', 'Rolled back to the 9:07 PM deploy'],
		['9:15 PM', 'Web, Worker', 'Registry', 'Deployed latest (9f2e7aa); Worker failed'],
		['9:07 PM', 'Everything', 'You', 'Deployed, with the new databases'],
	]
	return `<div class="d7">
		<header class="d7-top">
			<div class="d7-now">
				<p class="k">Live now</p>
				<p class="v"><span class="mono">${esc(live.ver.tag)} · ${esc(d2Short(live.ver))}</span><span class="d7-since">since ${esc(live.when)}${live.rollback ? ', rolled back' : ''}</span></p>
				<p class="src">New versions come from <span class="mono">ghcr.io/krafty-sprouts-media-llc/telema</span>, tag <span class="mono">latest</span>, checked every minute.</p>
			</div>
			<dl class="d7-sum">
				<div><dt>Today</dt><dd class="num">${all.length} deploys</dd></div>
				<div><dt>Failed</dt><dd class="num ${failed ? 'bad-t' : ''}">${failed}</dd></div>
				<div><dt>Usually takes</dt><dd class="num">38 s</dd></div>
			</dl>
			<button class="btn primary" ${running ? 'disabled data-tip="A deploy is running; another waits until it ends"' : ''}>${ic('rocket')}Deploy</button>
		</header>

		<div class="d7-grid">
			<section class="d7-list" aria-label="Deploys">
				<div class="d7-bar">
					${partPick(partsOf2(a), part, 'd2Part')}
					<select id="d2-state" class="input" style="width:auto;height:32px" onchange="ACT.d2State()" aria-label="State">
						${[['all', 'Every state'], ['failed', 'Failed or partly'], ['done', 'Replaced']].map(([v, l]) => `<option value="${v}" ${state === v ? 'selected' : ''}>${l}</option>`).join('')}
					</select>
				</div>
				<div class="d7-table">
					<div class="d7-head" aria-hidden="true"><span></span><span>Version</span><span>State</span><span>Parts</span><span>By</span><span>At</span><span>Took</span></div>
					${list.map((d) => d7Row(a, d, d === sel) + (d === sel ? `<div class="d7-inline">${d7Detail(a, d)}</div>` : '')).join('') || '<p class="empty">No deploys of this part yet.</p>'}
				</div>
				<p class="small muted" style="margin-top:10px">Times in your time zone (${tzOffset()}).</p>
			</section>
			<aside class="d7-side">${sel ? d7Detail(a, sel) : ''}</aside>
		</div>

		<section class="d7-trig">
			<div class="sec-h"><h2 class="h2">What asked for a deploy</h2><span class="small muted">Registry last checked 9:24 PM. Checks that found nothing new are not listed.</span></div>
			<table class="d2tl"><thead><tr><th>At</th><th>Parts</th><th>From</th><th>What happened</th></tr></thead><tbody>
				${trig.map(([at, p, f, w]) => `<tr><td class="num">${at}</td><td>${esc(p)}</td><td>${esc(f)}</td><td>${esc(w)}</td></tr>`).join('')}
			</tbody></table>
		</section>
	</div>`
}
