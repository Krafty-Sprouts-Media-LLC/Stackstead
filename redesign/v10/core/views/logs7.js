// An app's Logs, V7 (#1039). The content is logs-2's, approved 2026-11-29 (one
// stream, the part a filter, lines of a gone copy kept and marked, lines around
// one, copy, download, ask). V7 changes how it uses the screen:
//   - the part picker, the error legend and the level chips were three rows
//     saying overlapping things; they are one rail of filters, with counts;
//   - the lines fill the screen's height and scroll inside their panel, so the
//     first line is where the page starts, not 480px down;
//   - error and warning are a mark on the line, not a column most lines leave empty.
// Opens at #/app/<app>/logs. The second version stays at logs-2, the first at logs-1.

function tabLogs7(a) {
	// Stackstead's stop lines go by the time chosen, as live: Live reads the last 15 minutes
	// (to 21:25 here), so the two stops of the 8:42 PM deploy are not in it (#1785). The
	// sample's own lines stay, as the test serves them whatever the time.
	const u = l2ui(), all = l2Lines(a).filter((l) => !(l.mark && u.time === 'live' && l.t < '21:10'))
	const parts = partsOf2(a)
	const name = (id) => parts.find((p) => p.id === id)?.name || id
	// A stop line stays whatever the text found: a stop explains the lines around it (#1785).
	const byQ = (ls) => ls.filter((l) => l.mark || !u.q || l.m.toLowerCase().includes(u.q.toLowerCase()))
	const inPart = byQ(all.filter((l) => u.part === 'all' || l.p === u.part))
	let shown = inPart.filter((l) => u.level === 'all' || l.lv === u.level)
	let ctxNote = ''
	if (u.ctx != null) {
		const hit = all[u.ctx], at = all.indexOf(hit)
		shown = all.filter((l, i) => l.p === hit.p && Math.abs(i - at) <= 8)
		ctxNote = `<div class="l7-ctx"><span>Lines around ${esc(hit.t)} in ${esc(name(hit.p))}</span><button class="link" data-act="l2CtxOff">Back to all lines</button></div>`
	}
	if (u.newest) shown = [...shown].reverse()

	// The chart: lines over the hour in two-minute steps, the errors in red on top.
	const buckets = Array.from({ length: 30 }, () => ({ n: 0, e: 0 }))
	for (const l of inPart) { const [h, m] = l.t.split(':').map(Number); const b = Math.min(29, Math.max(0, Math.floor(((h - 20) * 60 + m - 30) / 2))); buckets[b].n++; if (l.lv === 'error') buckets[b].e++ }
	const mx = Math.max(1, ...buckets.map((b) => b.n))

	const rows = []
	let lastCopy = null
	for (const l of shown) {
		if (l.copy && l.copy !== lastCopy) rows.push(`<div class="l7-sep">${ic('clock', 'sm')}${esc(l.copy)}</div>`)
		lastCopy = l.copy || null
		const i = all.indexOf(l)
		rows.push(`<div class="l7-line${u.ctx === i ? ' hit' : ''}${l.copy ? ' old' : ''}${l.lv ? ' is-' + l.lv : ''}">
			<span class="t num">${esc(l.t)}</span>
			<span class="p"><i style="background:${L2_HUE[l.p] || '#999'}"></i>${esc(name(l.p))}</span>
			<span class="m">${l.lv ? `<b class="lv">${l.lv === 'error' ? 'Error' : 'Warn'}</b>` : ''}${esc(l.m)}</span>
			<span class="a">${l.mark ? '' : `<button data-act="l2Ctx" data-a="${i}" title="The lines just before and after, from the same part">Around</button><button data-act="l2Link" data-a="${i}" title="Copy a link to this line">Link</button>`}</span>
		</div>`)
	}

	const count = (ls, lv) => ls.filter((l) => l.lv === lv).length
	const facet = (on, act, label, n, err, dot) => `<button class="l7-f ${on ? 'on' : ''}" data-act="l2Set" data-a="${act}">${dot ? `<i style="background:${dot}"></i>` : ''}<span class="nm">${label}</span>${err ? `<span class="e">${err}</span>` : ''}<span class="n num">${n}</span></button>`
	// The part counts: a stop line shows whatever the text found, but is no match unless it holds the text (#1786).
	const hits = (ls) => byQ(ls).filter((l) => !l.mark || !u.q || l.m.toLowerCase().includes(u.q.toLowerCase()))
	const pl = (id) => hits(all.filter((l) => l.p === id))
	return `<div class="l7">
		<aside class="l7-rail" aria-label="Filters">
			<select class="input" aria-label="When" onchange="ACT.l2Set('time=' + this.value)">
				${[['live', 'Live'], ['1h', 'The last hour'], ['24h', 'The last 24 hours'], ['7d', 'The last 7 days'], ['custom', 'Pick a range…']].map(([v, l]) => `<option value="${v}" ${u.time === v ? 'selected' : ''}>${l}</option>`).join('')}
			</select>
			<div class="l7-fs">
				<p class="l7-cap">Parts</p>
				${facet(u.part === 'all', 'part=all', 'Every part', hits(all).length, count(hits(all), 'error'))}
				${parts.map((p) => facet(u.part === p.id, 'part=' + p.id, esc(p.name), pl(p.id).length, count(pl(p.id), 'error'), L2_HUE[p.id] || '#999')).join('')}
			</div>
			<div class="l7-fs">
				<p class="l7-cap">Level</p>
				${facet(u.level === 'all', 'level=all', 'Every line', inPart.length)}
				${facet(u.level === 'error', 'level=error', 'Errors', count(inPart, 'error'), 0, 'var(--bad)')}
				${facet(u.level === 'warn', 'level=warn', 'Warnings', count(inPart, 'warn'), 0, 'var(--warn)')}
			</div>
			<p class="l7-note">Times in your time zone (${tzOffset()}). Secrets are replaced with •••• before lines leave the server. Lines of a copy that stopped stay 7 days.</p>
		</aside>

		<section class="l7-panel" aria-label="Lines">
			<div class="l7-top">
				<label class="searchbox l7-q">${ic('search', 'sm')}<input class="input" placeholder="Find text, as it is written, then Enter" value="${esc(u.q)}" data-ch="l2q" aria-label="Find text"></label>
				${u.time === 'live' ? `<button class="btn ghost sm" data-act="l2Toggle" data-a="paused">${u.paused ? `${ic('play', 'sm')}Follow <span class="tag brand">3 new</span>` : `${ic('pause', 'sm')}Pause`}</button>` : ''}
				<button class="btn ghost sm ai" data-act="l2Ask">${ic('sparkle', 'sm')}Ask about these</button>
				<span class="l7-div"></span>
				<button class="btn ghost icon sm" data-act="l2Copy" data-tip="Copy the lines shown" aria-label="Copy">${ic('copy', 'sm')}</button>
				<button class="btn ghost sm" data-act="l2Down" data-a="log">${ic('download', 'sm')}.log</button>
				<button class="btn ghost sm" data-act="l2Down" data-a="csv">${ic('download', 'sm')}.csv</button>
			</div>
			${u.time === 'live' ? '' : `<div class="l7-chart" aria-label="Lines over the last hour">
				${buckets.map((b) => `<button style="--h:${Math.round((b.n / mx) * 100)}%;--e:${b.n ? Math.round((b.e / b.n) * 100) : 0}%" data-tip="${b.n} lines${b.e ? ', ' + b.e + ' errors' : ''}" aria-label="${b.n} lines" data-act="l2Set" data-a="time=custom"></button>`).join('')}
			</div>
			<div class="l7-axis"><span>20:30</span><span>21:00</span><span>21:30</span></div>`}
			<div class="l7-box${u.wrap ? ' wrap' : ''}${u.ts ? '' : ' not-t'}">
				${ctxNote}
				${rows.join('') || '<p class="l7-none">No lines match.</p>'}
			</div>
			<div class="l7-foot">
				<span class="num">${shown.length} ${shown.length === 1 ? 'line' : 'lines'}</span>
				<select class="input" aria-label="How many lines" onchange="ACT.l2Set('n=' + this.value)">${['100', '500', '1000', '5000'].map((n) => `<option ${u.n === n ? 'selected' : ''} value="${n}">At most ${n}</option>`).join('')}</select>
				<span class="spacer"></span>
				<button class="l7-tg" data-act="l2Toggle" data-a="newest">${u.newest ? 'Newest first' : 'Oldest first'}</button>
				<button class="l7-tg ${u.wrap ? 'on' : ''}" data-act="l2Toggle" data-a="wrap" aria-pressed="${!!u.wrap}">Wrap long lines</button>
				<button class="l7-tg ${u.ts ? 'on' : ''}" data-act="l2Toggle" data-a="ts" aria-pressed="${!!u.ts}">Times</button>
			</div>
		</section>
	</div>`
}
