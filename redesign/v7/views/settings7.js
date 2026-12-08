// An app's Settings, V7 (#1039). The structure is settings-2's, approved
// 2026-11-29 (one home per setting, the app and each part with their own
// groups); V7 changes only how it uses the screen:
//   - one rail holds the app and its parts, and the groups of the open one:
//     the part picker and the group list were two navigations, now one;
//   - every group of the open thing is on one page, so nothing hides behind
//     a click; the rail follows the scroll;
//   - each group is a heading and one line on the left, its rows on a card on
//     the right, so a wide screen is used instead of a 700px column.
// The second version stays at #/app/<app>/settings-2, the first at settings-1.
// Opens at #/app/<app>/settings, a part at settings/<part>, a group at
// settings/<part>:<group> or settings/<group> for the app's own.

const S7_SAYS = {
	app2: { general: 'What everyone sees, and where it runs.', code: 'Where its code comes from. One build serves every part.', deploys: 'What happens each time it deploys, and when it goes back.', backups: 'The plan it follows. Plans are made on Backups.', notify: 'Who hears when it goes down.', parts: 'Each part keeps its own settings.', danger: 'Stop or delete the whole app.' },
	pcode: { run: 'How it starts and stops.', health: 'How Stackstead knows it is working.', size: 'What it may use on its server.', visitors: 'How the internet reaches it.', danger: 'Stop or delete this part only.' },
	pdb: { engine: 'What runs, and moving to a newer version.', size: 'What it may use on its server.', users: 'The parts that reach it, each as its own user, and who may connect from a computer.', backups: 'Copied with the rest of the app.', danger: 'Protected by default: its data goes with it.' },
	pdata: { image: 'What runs.', size: 'What it may use on its server.', backups: 'Copied with the rest of the app.', danger: 'Its data goes with it.' },
	pext: { where: 'Not on the server; reached with its keys.', danger: 'Removes it from the app, not the service itself.' },
}

ACT.s7Go = (sec) => { const el = document.getElementById('s7-' + sec); if (el) el.scrollIntoView({ behavior: 'smooth', block: 'start' }) }

/** The rail follows the scroll: the group whose heading is nearest the top is marked. */
function s7Spy() {
	const secs = $$('.s7-sec')
	if (!secs.length) return
	let cur = secs[0]
	const sc = $(".scroll"), end = sc && sc.scrollTop + sc.clientHeight >= sc.scrollHeight - 4
	for (const s of secs) if (s.getBoundingClientRect().top < innerHeight * 0.35) cur = s
	if (end) cur = secs[secs.length - 1]
	$$('.s7-rail [data-sec]').forEach((x) => x.classList.toggle('on', x.dataset.sec === cur.dataset.sec))
}
document.addEventListener('scroll', s7Spy, true)

function tabSettings7(a, r) {
	const targets = s2Targets(a)
	const [first, second] = (r.sub || '').split(':')
	const asPart = first && targets.find((t) => t.thing.part?.id === first)
	const cur = asPart || targets[0]
	const focus = asPart ? second : first
	const q = S.ui.sFind.trim().toLowerCase()
	const wide = !!q || S.ui.sOnly
	const total = sum(targets, s2Changed)
	const link = (t) => 'app/' + a.id + '/settings' + (t.scope === 'app2' ? '' : '/' + t.thing.part.id)

	// Scroll to the group asked for, once per address (not on every redraw).
	const key = a.id + '|' + (r.sub || '')
	if (S.ui.s7At !== key) {
		S.ui.s7At = key
		afterRender.push(() => { const el = focus && document.getElementById('s7-' + focus); if (el) el.scrollIntoView({ block: 'start' }); else $('.scroll')?.scrollTo({ top: 0 }); s7Spy() })
	} else afterRender.push(s7Spy)

	const section = (tg, s, many) => {
		let body
		if (s.custom) {
			if (wide) return ''
			body = s7Parts(a)
		} else {
			let ls = sLines(tg.scope, tg.thing, s)
			if (q) ls = ls.filter((l) => (l.label + ' ' + (l.tip || '') + ' ' + s.name + ' ' + tg.name).toLowerCase().includes(q))
			if (S.ui.sOnly) ls = ls.filter((l) => sChanged(tg.scope, tg.thing, l))
			if (!ls.length) return ''
			body = ls.map((l) => sLine(tg.scope, tg.thing, s, l)).join('')
		}
		const says = many ? '' : S7_SAYS[tg.scope]?.[s.id] || ''
		return `<section class="s7-sec ${s.id === 'danger' ? 'is-danger' : ''}" id="s7-${many ? tg.name.replace(/\W/g, '') + '-' : ''}${s.id}" data-sec="${s.id}">
			<div class="s7-head"><h2 class="h2">${many ? `<span class="muted">${esc(tg.name)} · </span>` : ''}${esc(s.name)}</h2>${says ? `<p>${esc(says)}</p>` : ''}</div>
			<div class="s7-card">${body}</div>
		</section>`
	}
	let body = wide
		? targets.map((tg) => SETTINGS[tg.scope].map((s) => section(tg, s, true)).join('')).join('')
		: SETTINGS[cur.scope].map((s) => section(cur, s, false)).join('')
	if (!body) body = `<p class="empty">${S.ui.sOnly && !q ? 'Everything in ' + esc(a.name) + ' is still on its default.' : 'No setting called that.'}${q ? ` <button class="link" data-act="askSetting" data-a="${esc(q)}">Ask the assistant</button>` : ''}</p>`

	const groups = (t) => SETTINGS[t.scope].map((s) => {
		const chg = !s.custom && sLines(t.scope, t.thing, s).some((l) => sChanged(t.scope, t.thing, l))
		return `<button class="s7-g ${s.id === 'danger' ? 'danger' : ''}" data-act="s7Go" data-a="${s.id}" data-sec="${s.id}">${esc(s.name)}${chg ? '<span class="chg" aria-label="changed"></span>' : ''}</button>`
	}).join('')
	const thing = (t) => {
		const on = t === cur && !wide
		const n = s2Changed(t)
		const p = t.thing.part
		const dot = p ? dotFor(p.external ? 'mute' : partState(p).tone) : monoTile(a, 'xs')
		return `<a class="s7-t ${on ? 'on' : ''}" href="#/${link(t)}" aria-current="${on ? 'page' : 'false'}">${dot}<span class="nm">${esc(t.scope === 'app2' ? 'The app' : t.name)}</span>${n ? `<span class="tag brand num" data-tip="${n} changed">${n}</span>` : ''}</a>
			${on ? `<div class="s7-gs">${groups(t)}</div>` : ''}`
	}

	const p = cur.thing.part
	const title = wide
		? `<h2 class="s7-title">${q ? 'Settings matching “' + esc(S.ui.sFind.trim()) + '”' : 'What you changed'}</h2><p class="s7-sub">In ${esc(a.name)} and all its parts.</p>`
		: cur.scope === 'app2'
			? `<h2 class="s7-title">The app</h2><p class="s7-sub">What every part of ${esc(a.name)} shares. Each part’s own settings are under its name.</p>`
			: `<h2 class="s7-title">${ic(partIcon(p))}${esc(cur.name)}${p.external ? '' : stateHTML(partState(p))}</h2><p class="s7-sub">${esc(p.tech || '')}. Only its own settings; what the whole app shares is under <a class="link" href="#/${link(targets[0])}">The app</a>.</p>`

	return `<div class="s7">
		<aside class="s7-rail" aria-label="Settings">
			<label class="searchbox">${ic('search', 'sm')}<input id="sfind" class="input" placeholder="Find a setting" value="${esc(S.ui.sFind)}" data-in="sFind" aria-label="Find a setting"></label>
			<button class="s7-only" data-act="sOnly" aria-pressed="${!!S.ui.sOnly}"><span class="sw ${S.ui.sOnly ? 'on' : ''}" aria-hidden="true"></span>Only what I changed${total ? `<span class="tag brand num">${total}</span>` : ''}</button>
			<nav class="s7-things ${wide ? 'is-dim' : ''}">
				${thing(targets[0])}
				<p class="s7-cap">Its parts</p>
				${targets.slice(1).map(thing).join('')}
			</nav>
		</aside>
		<div class="s7-main">
			<header class="s7-top">${title}</header>
			${body}
		</div>
	</div>`
}

/** The app's parts, each opening its own settings. */
function s7Parts(a) {
	return partsOf2(a).map((p0) => {
		const p = s2Thing(a, p0).part, st = partState(p)
		return `<a class="sline s7-part" href="#/app/${a.id}/settings/${p.id}">
			<div class="sl"><span>${ic(partIcon(p), 'sm')}${esc(p.name)}</span><span class="sh">${esc(p.tech || '')}</span></div>
			<div class="sv">${p.external ? '<span class="small muted">Off the server</span>' : `<span class="small muted num">${fmtMb(p.memLimit)}</span>${stateHTML(st)}`}${ic('right', 'sm muted')}</div></a>`
	}).join('') + `<div class="s7-add"><button class="btn sm" data-act="s2AddPart">${ic('plus')}Add a part</button></div>`
}
