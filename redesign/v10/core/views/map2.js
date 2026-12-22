// An app's parts map, second version (#906, 2026-11-29). The first version
// (partsMap in views/apps.js) pins each box at a percentage across, so a
// narrower page (the assistant open) piles the boxes on each other; it turns
// into a list only at a phone-sized window. This version: lanes laid out by
// the page (Internet, Runs its code, Keeps its data), boxes in the flow of
// their lane so they never overlap, lines drawn after the boxes are placed;
// a list, grouped the same way, when the map itself is too narrow or the
// app has more than ten parts; a Map/List switch that is remembered; each
// line says what it is. Opens at #/app/<app>/overview-2. From the study of
// all 25 references in redesign/README.md ("an app's parts map").

;(() => {
	const css = document.createElement('style')
	css.textContent = `
	.m2wrap { container-type: inline-size; }
	.m2map { position: relative; display: grid; gap: 14px 44px; padding: 40px 22px 22px; border-radius: 16px; background-color: var(--part); background-image: radial-gradient(var(--line-2) 1px, transparent 1px); background-size: 18px 18px; background-position: -9px -9px; }
	.m2lane { display: flex; flex-direction: column; gap: 12px; justify-content: center; position: relative; z-index: 1; min-width: 0; }
	.m2lane > .lbl { position: absolute; top: -28px; left: 0; font-size: 11.5px; font-weight: 500; color: var(--ink-3); white-space: nowrap; }
	.m2map .node { position: relative; transform: none; left: auto; top: auto; width: 100%; max-width: 210px; }
	.m2map .node .prob { display: block; margin-top: 3px; font-size: 11.5px; color: var(--bad-t); font-weight: 500; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
	.m2map > svg.m2lines { position: absolute; inset: 0; width: 100%; height: 100%; z-index: 0; overflow: visible; }
	.m2map > svg.m2lines path { fill: none; stroke: var(--line-2); stroke-width: 1.6; pointer-events: stroke; cursor: help; }
	.m2map > svg.m2lines path.bad { stroke: var(--bad); stroke-dasharray: 5 5; }
	.m2map > svg.m2lines path:hover { stroke: var(--brand); stroke-width: 2.4; }
	.m2list { display: none; }
	.m2narrow { display: none; margin: 0 0 6px; }
	.m2wrap.list .m2map { display: none; } .m2wrap.list .m2list { display: block; }
	@container (max-width: 620px) { .m2wrap.auto .m2map { display: none; } .m2wrap.auto .m2list, .m2wrap.auto .m2narrow { display: block; } }
	.m2group + .m2group { margin-top: 14px; }
	.m2group > .lbl { font-size: 11.5px; font-weight: 500; color: var(--ink-3); margin-bottom: 4px; }
	.m2row { display: block; width: 100%; padding: 9px 0; border-top: 1px solid var(--line); text-align: left; background: none; }
	.m2row .m2top { display: flex; gap: 10px; align-items: baseline; }
	.m2row .m2nm { font-weight: 600; } .m2row .m2fig { margin-left: auto; font-size: 12.5px; color: var(--ink-3); white-space: nowrap; }
	.m2row .m2links, .m2row .m2prob { display: block; margin: 3px 0 0 26px; font-size: 12.5px; color: var(--ink-3); }
	.m2row .m2prob { color: var(--bad-t); font-weight: 500; }`
	document.head.appendChild(css)
})()

const M2_MAX_MAP = 10
const m2Code = (p) => ['web', 'worker', 'job', 'proxy'].includes(p.kind)
const m2Prob = (p) => p.status === 'failing' ? 'Keeps stopping: its lines are red' : p.status === 'stopped' ? 'Stopped' : p.problem || ''

/** Bingegy as the real app has it (#722): its three worker roles too. */
function m2Parts(a) {
	// Every part, including one off the server (Telema's files on R2), drawn dashed as in the first map.
	const ps = [...partsOf2(a), ...a.parts.filter((p) => p.external)].map((p) => ({ reaches: [], ...p }))
	if (a.id === 'bingegy') for (const p of ps) if (p.kind === 'worker' && !p.reaches.length) Object.assign(p, { reaches: ['pg', 'redis', ...(p.id === 'worker-media' ? ['files'] : ['search'])], mem: 180 + p.id.length * 9, memLimit: 512, cpu: 2 })
	return ps
}

ACT.m2View = (v) => { const [aid, how] = v.split('|'); S.ui.m2 = S.ui.m2 || {}; S.ui.m2[aid] = how; render() }

/** Draws the lines once the boxes are placed, and again when the map's size changes. */
function m2Wire() {
	for (const map of document.querySelectorAll('.m2map')) {
		const svg = map.querySelector('svg.m2lines'), box = map.getBoundingClientRect()
		if (!svg || !box.width) continue
		const at = (id) => { const el = map.querySelector(`[data-m2="${id}"]`); if (!el) return null; const r = el.getBoundingClientRect(); return { l: r.left - box.left, r: r.right - box.left, y: r.top - box.top + r.height / 2 } }
		const paths = JSON.parse(map.dataset.wires || '[]').map(([f, t, bad, label]) => {
			const A = at(f), B = at(t)
			if (!A || !B) return ''
			const x1 = A.r, x2 = B.l, xm = (x1 + x2) / 2
			return `<path class="${bad ? 'bad' : ''}" d="M${x1},${A.y} C${xm},${A.y} ${xm},${B.y} ${x2},${B.y}"><title>${esc(label)}</title></path>`
		})
		svg.setAttribute('viewBox', `0 0 ${box.width} ${box.height}`)
		svg.innerHTML = paths.join('')
	}
}
;(() => {
	let raf = 0
	const again = () => { cancelAnimationFrame(raf); raf = requestAnimationFrame(m2Wire) }
	new MutationObserver(again).observe(document.body, { childList: true, subtree: true })
	addEventListener('resize', again)
	new ResizeObserver(again).observe(document.body)
})()

function partsMap2(a) {
	const ps = m2Parts(a)
	S.ui.m2 = S.ui.m2 || {}
	const how = S.ui.m2[a.id] || (ps.length > M2_MAX_MAP ? 'list' : 'auto')
	const name = (id) => ps.find((p) => p.id === id)?.name || id
	const hasPublic = ps.some((p) => p.public)
	const code = ps.filter(m2Code), data = ps.filter((p) => !m2Code(p))
	const envOf = (p, t) => { const tp = ps.find((x) => x.id === t); return tp?.kind === 'db' ? ' (DATABASE_URL)' : tp?.kind === 'cache' ? ' (REDIS_URL)' : '' }
	const wires = []
	for (const p of ps) {
		if (p.public && hasPublic) wires.push(['visitors', p.id, false, `Visitors reach ${p.name} at its address`])
		for (const t of p.reaches || []) if (ps.some((x) => x.id === t)) wires.push([p.id, t, p.status === 'failing', `${p.name} reaches ${name(t)}${envOf(p, t)}${p.status === 'failing' ? ', but keeps stopping' : ''}`])
	}
	const node = (p) => {
		const st = partState(p), prob = m2Prob(p)
		return `<button class="node ${p.status === 'failing' ? 'bad' : ''} ${p.external ? 'ext' : ''}" data-m2="${p.id}" data-act="selPart" data-a="${a.id}|${p.id}" data-tip="${esc(st.word)}">
			<span class="nt">${ic(partIcon(p))}${esc(p.name)}${p.external ? '' : `<i class="dot ${st.tone || ''}" style="margin-left:auto"></i>`}</span>
			<span class="nd">${p.external ? esc(p.tech) : p.mem != null ? `<b>${fmtMb(p.mem)}</b> of ${fmtMb(p.memLimit)}${p.diskGb ? ', ' + fmtGb(p.diskGb) : ', ' + Math.round(p.cpu || 0) + '% CPU'}` : esc(p.tech || '')}</span>
			${prob ? `<span class="prob">${esc(prob)}</span>` : ''}
		</button>`
	}
	const lane = (title, items) => `<div class="m2lane"><span class="lbl">${title}</span>${items}</div>`
	const cols = (hasPublic ? '120px ' : '') + 'minmax(0, 1fr) minmax(0, 1fr)'
	const reachedBy = (p) => ps.filter((x) => (x.reaches || []).includes(p.id)).map((x) => x.name)
	const row = (p) => {
		const st = partState(p), prob = m2Prob(p), out = (p.reaches || []).filter((t) => ps.some((x) => x.id === t)).map(name), inn = reachedBy(p)
		return `<button class="m2row" data-act="selPart" data-a="${a.id}|${p.id}">
			<span class="m2top"><span>${ic(partIcon(p), 'sm')}</span><span><span class="m2nm">${esc(p.name)}</span> <span class="small muted">${p.external ? esc(p.tech) : esc(st.word)}</span></span><span class="m2fig">${p.external ? '' : p.mem != null ? `${fmtMb(p.mem)} of ${fmtMb(p.memLimit)}` : ''}</span></span>
			${out.length || inn.length || p.public ? `<span class="m2links">${[p.public ? 'Reached from the internet' : '', out.length ? 'Reaches ' + out.join(', ') : '', inn.length ? 'Used by ' + inn.join(', ') : ''].filter(Boolean).join(' · ')}</span>` : ''}
			${prob ? `<span class="m2prob">${esc(prob.split(':')[0])}</span>` : ''}
		</button>`
	}
	return `<div class="row-flex" style="justify-content:space-between;margin:-4px 0 10px">
			<span class="small muted">${ps.length > M2_MAX_MAP ? `${ps.length} parts: a list reads better than a map at this size.` : 'Point at a line to see what it is.'}</span>
			<div class="seg sm" role="group" aria-label="Show as">
				<button class="${how !== 'list' ? 'on' : ''}" data-act="m2View" data-a="${a.id}|auto">Map</button>
				<button class="${how === 'list' ? 'on' : ''}" data-act="m2View" data-a="${a.id}|list">List</button>
			</div>
		</div>
		<div class="m2wrap ${how === 'list' ? 'list' : 'auto'}">
			<div class="m2map" style="grid-template-columns:${cols}" data-wires="${esc(JSON.stringify(wires))}" aria-label="${esc(a.name)}'s parts and what reaches what">
				<svg class="m2lines" role="img" aria-label="Lines: what reaches what"></svg>
				${hasPublic ? lane('Internet', `<div class="node ghost" data-m2="visitors"><span class="nt">${ic('visitors')}Visitors</span><span class="nd">${BIND.vrate(a.id)}</span></div>`) : ''}
				${lane('Runs its code', code.map(node).join(''))}
				${lane('Keeps its data', data.map(node).join(''))}
			</div>
			<p class="m2narrow small muted">The map needs more room here, so this is the list. It comes back when there is room.</p>
			<div class="m2list">
				${[['Runs its code', code], ['Keeps its data', data]].filter(([, g]) => g.length).map(([t, g]) => `<div class="m2group"><p class="lbl">${t}</p>${g.map(row).join('')}</div>`).join('')}
			</div>
		</div>`
}

/** The Overview with the second map in place of the first; everything else as it is. */
function tabOverview2(a, r) {
	const first = partsMap
	partsMap = partsMap2
	try { return tabOverview(a, r).replace(/(Its parts <span class="sub num">)\d+/,`$1${m2Parts(a).length}`) } finally { partsMap = first }
}
