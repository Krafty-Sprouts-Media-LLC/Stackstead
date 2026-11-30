// An app's Metrics, V7 (#1039). Overview's charts say how it is doing at a
// glance; this page is where "Every chart" leads, so it holds more, laid out
// to be read across the screen:
//   - what visitors feel, three charts side by side: requests, failed, and how
//     long answers take (half within, and the slow 5% as a second line);
//   - every deploy marked on every chart, so a change in a line can be put
//     beside what changed in the app; "against yesterday" adds a dashed line;
//   - what each part uses, one row per part in one table: CPU and memory with
//     its limit drawn, and restarts today.
// The first version's Requests chart drew nothing on Live until the first
// tick; here it starts from a line. Opens at #/app/<app>/metrics; the first
// version stays at metrics-1.

function tabMetrics7(a) {
	const r = S.ui.range
	const ps = a.parts.filter((p) => !p.external)
	const web = a.parts.some((p) => p.public)
	const failing = a.id === 'telema' && !S.fixed['p-oom']
	const cmp = S.ui.cmp || 'just', on = r !== 'live' && cmp === 'against'
	const pair = r === '7d' ? [['just', 'Just this week'], ['against', 'Against the week before']] : [['just', 'Just today'], ['against', 'Against yesterday']]
	const span = r === 'live' ? 120000 : r === '24h' ? 86400000 : 7 * 86400000

	const req = () => (r === 'live' ? (a._rh && a._rh.length > 1 ? a._rh : wander(a.rps, a.rps * 0.08)) : history('a-' + a.id, a.rps, a.rps * 0.15, r))
	const err = () => history('err-' + a.id, failing ? 1 : 0.1, failing ? 0.6 : 0.05, r)
	const p50 = () => history('ms-' + a.id, 60 + a.name.length * 4, 7, r)
	const p95 = () => history('p95-' + a.id, 210 + a.name.length * 9, 30, r)
	const reqNow = req()
	// The drawing always shows one spike on Telema, so Suggest an alert can be seen.
	if (a.id === 'telema' && r !== 'live' && reqNow.length > 4 && !reqNow._spiked) { const m0 = [...reqNow].sort((x, y) => x - y)[Math.floor(reqNow.length / 2)]; reqNow[Math.floor(reqNow.length * 0.6)] = m0 * 2.4; reqNow._spiked = true }
	const sorted = [...reqNow].sort((x, y) => x - y), med = sorted[Math.floor(sorted.length / 2)] || 0
	let pk = 0
	reqNow.forEach((v, i) => { if (v > reqNow[pk]) pk = i })
	const stepMs = span / Math.max(1, reqNow.length - 1)
	const spike = med > 0 && reqNow[pk] >= 2 * med ? `<div class="m7-spike">${ic('sparkle', 'sm')}<span><b>Requests more than doubled at ${clock(Date.now() - (reqNow.length - 1 - pk) * stepMs)}</b>, to ${fmtNum(reqNow[pk] * 60)} a minute, then went back.</span><button class="btn sm" data-act="suggestAlert">Suggest an alert</button></div>` : ''

	// Deploys inside the range, as marks across every chart.
	const marks = depsOf(a.id).filter((d) => Date.now() - d.at < span).map((d) => ({ x: (1 - (Date.now() - d.at) / span) * 100, t: `${d.status === 'failed' ? 'Failed deploy' : 'Deploy'} ${d.commit}, ${clock(d.at)}`, bad: d.status === 'failed' }))
	const markHTML = marks.map((m) => `<i class="${m.bad ? 'bad' : ''}" style="left:${m.x.toFixed(2)}%" data-tip="${esc(m.t)}"></i>`).join('')
	const dashed = (ys, max, h) => `<svg class="m7-prev" viewBox="0 0 100 ${h}" preserveAspectRatio="none" style="height:${h}px"><polyline points="${ys.map((v, i) => `${((i / (ys.length - 1)) * 100).toFixed(2)},${(h - (v / max) * (h - 4) - 1).toFixed(2)}`).join(' ')}" fill="none" stroke="var(--ink-3)" stroke-width="1.4" stroke-dasharray="4 4" vector-effect="non-scaling-stroke"/></svg>`
	const H = 132

	const card = (o) => {
		const data = o.get(), prev = o.prev ? o.prev() : null
		const max = Math.max(...data, ...(prev || []), o.floor || 0) * 1.18 || 1
		return `<article class="m7-card ${o.bad ? 'is-bad' : ''}">
			<header><p class="k">${o.k}</p><p class="v num">${o.v}</p>${o.n ? `<p class="n">${o.n}</p>` : ''}</header>
			<div class="m7-plot">${chart(o.id, o.get, { h: H, axis: rangeAxis(r), at: rangeAt(r), fmt: o.fmt, color: o.color, fill: o.fill, max })}${prev ? dashed(prev, max, H) : ''}<div class="m7-marks" style="height:${H}px">${markHTML}</div></div>
			${o.legend || ''}
		</article>`
	}
	const legend = (a1, b1) => `<p class="m7-legend"><span><i class="solid"></i>${a1}</span><span><i class="dash"></i>${b1}</span>${marks.length ? '<span><i class="mark"></i>A deploy</span>' : ''}</p>`

	const visitors = web ? `<section class="m7-sec">
		<div class="sec-h"><h2 class="h2">What visitors feel</h2></div>
		<div class="m7-cards">
			${card({ k: 'Requests a minute', v: live('arpm', a.id), id: 'm7-req-' + a.id + r, get: () => reqNow, prev: on ? () => history('p-' + a.id, a.rps, a.rps * 0.15, r) : null, fmt: (v) => fmtNum(v * 60) + ' a minute', legend: legend(r === '7d' ? 'This week' : r === 'live' ? 'Now' : 'Today', on ? (r === '7d' ? 'The week before' : 'Yesterday, same hours') : 'Point at the line for a value') })}
			${card({ k: 'Failed', v: `${failing ? '1.0' : '0.1'}<small>%</small>`, n: failing ? 'All on /api/clusters, since Worker started stopping' : 'Of requests, answered 5xx', bad: failing, id: 'm7-err-' + a.id + r, get: err, color: failing ? 'var(--bad)' : 'var(--ink-3)', fill: failing ? 'var(--bad-soft)' : 'var(--fill)', fmt: (v) => v.toFixed(2) + '% failed', floor: 1.2 })}
			${card({ k: 'How long answers take', v: `${40 + a.name.length * 6}<small>ms for half</small>`, n: `The slowest 5% wait over ${Math.round(p95().at(-1))} ms`, id: 'm7-ms-' + a.id + r, get: p50, prev: p95, color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => Math.round(v) + ' ms for half', legend: legend('Half answer within', 'The slowest 5%') })}
		</div>
		${spike}
	</section>` : ''

	const ser = (key, p, kind) => (r === 'live' ? () => p.hist[kind] : () => history(key, kind === 'cpu' ? p.cpu : p.mem, kind === 'cpu' ? Math.max(0.5, p.cpu * 0.15) : p.mem * 0.04, r))
	const uses = `<section class="m7-sec">
		<div class="sec-h"><h2 class="h2">What each part uses</h2><a class="more-link" href="#/app/${a.id}/settings">Sizes in Settings ${ic('arrow', 'sm')}</a></div>
		<div class="m7-table">
			<div class="m7-head" aria-hidden="true"><span>Part</span><span>CPU</span><span>Memory, against its limit</span><span>Restarts today</span></div>
			${ps.map((p) => {
				const k = a.id + '|' + p.id, near = p.mem / p.memLimit > 0.85
				return `<div class="m7-row">
					<div class="m7-part"><span class="nm">${ic(partIcon(p), 'sm')}${esc(p.name)}</span><span class="tech">${esc(p.tech)}</span>${stateHTML(partState(p))}</div>
					<div class="m7-m"><p><b class="num" data-b="pcpu:${k}">${BIND.pcpu(k)}</b><span>of ${plural(srvOf(a.server).vcpu, 'CPU')}</span></p>${chart('m7c-' + a.id + p.id + r, ser('c' + a.id + p.id, p, 'cpu'), { h: 46, color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => v.toFixed(0) + '% CPU', at: rangeAt(r) })}</div>
					<div class="m7-m"><p><b class="num ${p.status === 'failing' ? 'bad-t' : near ? 'warn-t' : ''}">${live('pmemv', k)}</b><span>of ${fmtMb(p.memLimit)}</span></p>${chart('m7m-' + a.id + p.id + r, ser('m' + a.id + p.id, p, 'mem'), { h: 46, color: p.status === 'failing' ? 'var(--bad)' : 'var(--ink-2)', fill: p.status === 'failing' ? 'var(--bad-soft)' : 'var(--fill)', max: p.memLimit * 1.08, limit: p.memLimit, fmt: (v) => fmtMb(v), at: rangeAt(r) })}</div>
					<div class="m7-rs"><b class="num ${p.status === 'failing' ? 'bad-t' : ''}">${p.status === 'failing' ? (p.restarts || 0) + 3 : 0}</b>${p.status === 'failing' ? `<a class="link small" href="#/app/${a.id}/logs" data-act="logPartGo" data-a="${p.id}">Its logs</a>` : ''}</div>
				</div>`
			}).join('')}
		</div>
		<p class="small muted" style="margin-top:10px">The dashed red line is the part's memory limit: above it, the part is restarted. Kept 30 days at one point a minute, then a year at one an hour.</p>
	</section>`

	return `<div class="m7">
		<div class="m7-bar">
			${segHTML('homeRange', [['live', 'Live'], ['24h', '24 hours'], ['7d', '7 days']], r)}
			${r === 'live' ? '' : segHTML('metricCmp', pair, cmp, 'sm')}
			<span class="spacer"></span>
			<button class="btn ghost sm ai" data-act="ask" data-a="What changed in ${esc(a.name)}’s charts over the ${r === "live" ? "last two minutes" : r === "24h" ? "last 24 hours" : "last 7 days"}, and why?" data-tip="The assistant reads these charts, the deploys marked on them and the logs from the same minutes">${ic("sparkle", "sm")}Ask about these charts</button>
			<span class="small muted">Point at a line for its value. Times in ${tzOffset()}.</span>
		</div>
		${visitors}
		${uses}
	</div>`
}
