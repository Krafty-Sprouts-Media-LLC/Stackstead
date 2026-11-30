// An app's Variables, second version (#900, 2026-11-29). The first version
// (tabVars in views/apps.js) lists one set "given to every part"; the real
// test (#878) needed a variable only one part gets, and the live page then
// repeated the shared ones under every part. This version: one list, each
// variable once, each saying where it applies; a part picker shows what one
// part really gets; the databases' own settings live on their pages.
// Opens at #/app/<app>/variables-2. From the study of all 25 references in
// redesign/README.md ("an app's variables, when the app has several parts").

;(() => {
	const css = document.createElement('style')
	css.textContent = `
	.v2row { display: grid; grid-template-columns: minmax(0, 230px) minmax(0, 1fr) auto; gap: 8px 16px; align-items: center; padding: 10px 0; }
	.v2row + .v2row { border-top: 1px solid var(--line); }
	.v2row .nm { display: block; font-family: var(--mono); font-weight: 500; overflow-wrap: anywhere; }
	.v2row .val { font-family: var(--mono); min-width: 0; overflow-wrap: anywhere; color: var(--ink); }
	.v2row .acts { display: flex; gap: 4px; align-items: center; justify-content: flex-end; flex-wrap: nowrap; }
	.v2row { position: relative; }
	.v2row.staged::before { content: ''; position: absolute; left: -12px; top: 10px; bottom: 10px; width: 3px; border-radius: 2px; background: var(--warn); }
	.v2row.gone .nm, .v2row.gone .val { text-decoration: line-through; color: var(--ink-3); }
	.v2where { display: flex; gap: 4px; flex-wrap: wrap; margin-top: 4px; }
	.v2where span { font-size: 11.5px; padding: 1px 7px; border-radius: 999px; background: var(--sunken); color: var(--ink-2); }
	.v2where span.one { background: var(--brand-soft); color: var(--brand); }
	.v2note { display: block; margin-top: 3px; font-size: 12px; color: var(--ink-3); }
	.v2warn { grid-column: 1 / -1; display: flex; gap: 8px; align-items: flex-start; font-size: 12.5px; padding: 8px 10px; border-radius: 9px; background: var(--warn-soft); }
	.v2add { display: grid; grid-template-columns: minmax(0, 230px) minmax(0, 1fr) 150px auto; gap: 8px; align-items: start; margin-top: 10px; }
	@media (max-width: 720px) {
		.v2row { grid-template-columns: minmax(0, 1fr) auto; }
		.v2row .val { grid-column: 1 / -1; grid-row: 2; }
		.v2add { grid-template-columns: 1fr; }
	}`
	document.head.appendChild(css)
})()

/** The parts that run code, the ones variables go to. */
const v2Runs = (a) => partsOf2(a).filter((p) => isCompute(p))

/** Telema as the real test left it; other apps from the first version's list. */
function v2List(a) {
	S.v2 = S.v2 || {}
	if (S.v2[a.id]) return S.v2[a.id]
	const pg = a.parts.find((p) => p.kind === 'db' && p.managed), rd = a.parts.find((p) => p.kind === 'cache')
	const all = 'all'
	let v
	if (a.id === 'telema') {
		v = [
			{ k: 'GOOGLE_CLIENT_ID', from: 'needs', v: '', applies: all, note: 'Telema refuses to start without it (its Compose file marks it required).' },
			{ k: 'GOOGLE_CLIENT_SECRET', from: 'needs', v: '', applies: all, secret: true, note: 'From Google Cloud, Credentials, the OAuth client.' },
			{ k: 'BETTER_AUTH_SECRET', from: 'you', v: 'k2Jx9…', applies: all, secret: true },
			{ k: 'BETTER_AUTH_URL', from: 'you', v: 'https://telema.kraftysprouts.app', applies: all },
			{ k: 'S3_ENDPOINT', from: 'you', v: 'https://4f1a….r2.cloudflarestorage.com', applies: all },
			{ k: 'S3_BUCKET', from: 'you', v: 'telema-files', applies: all, staged: 'changed', was: 'telema-local' },
			{ k: 'S3_ACCESS_KEY_ID', from: 'you', v: 'b81c…', applies: all, secret: true },
			{ k: 'S3_SECRET_ACCESS_KEY', from: 'you', v: '••••', applies: all, secret: true },
			{ k: 'LOG_LEVEL', from: 'you', v: 'info', applies: all },
			{ k: 'LOG_LEVEL', from: 'you', v: 'debug', applies: ['worker'], note: 'While the worker’s jobs are looked into.' },
			{ k: 'TELEMA_PROCESS', from: 'you', v: 'worker', applies: ['worker'], note: 'Runs the queue instead of the website.' },
			{ k: 'S3_REGION', from: 'default', v: 'auto', applies: all },
			{ k: 'ZEPTOMAIL_SMTP_PORT', from: 'default', v: '587', applies: all },
			{ k: 'ZEPTOMAIL_FROM_NAME', from: 'default', v: 'Telema', applies: all },
		]
	} else {
		v = (typeof varsOf === 'function' ? varsOf(a) : []).filter((x) => x.from !== 'stackstead').map((x) => ({ ...x, from: x.from === 'empty' ? 'needs' : x.from, applies: all }))
	}
	// What Stackstead sets: read-only, each saying where it comes from.
	const st = []
	if (pg) st.push({ k: 'DATABASE_URL', from: 'stackstead', src: pg.name, srcPart: pg.id, v: 'postgresql://' + a.id + '_web:••••@' + a.id + '-' + pg.id + ':' + (pg.port || 5432) + '/app', secret: true, applies: all })
	if (rd) st.push({ k: 'REDIS_URL', from: 'stackstead', src: rd.name, srcPart: rd.id, v: 'redis://:••••@' + a.id + '-redis:6379/0', secret: true, applies: all })
	if (a.parts.some((p) => p.public)) st.push({ k: 'PUBLIC_URL', from: 'stackstead', src: 'From its address', v: 'https://' + a.address, applies: all })
	const ported = v2Runs(a).filter((p) => p.port).map((p) => p.id)
	if (ported.length) st.push({ k: 'PORT', from: 'stackstead', src: 'Each part with a port', v: '3000', applies: ported })
	st.push({ k: 'STACKSTEAD_APP', from: 'stackstead', src: 'The app’s name', v: a.id, applies: all })
	S.v2[a.id] = [...v, ...st]
	return S.v2[a.id]
}

const V2_GROUPS = [
	['needs', 'Needs a value', 'Deploy waits for these. Leave one empty only if the app runs without it.'],
	['you', 'Yours', ''],
	['stackstead', 'Set by Stackstead', 'Made from its parts and its address. They follow by themselves: move the database and DATABASE_URL follows. Read-only.'],
	['default', 'Kept from .env.example', 'The value the app’s example file gave. Change one if it is wrong for this server.'],
]

/** Where a variable applies, in words: "Every part", or the parts by name. */
function v2Where(a, x) {
	if (x.applies === 'all') return '' // said once above the list; only the exceptions are labelled
	return x.applies.map((id) => `<span class="one">${esc(a.parts.find((p) => p.id === id)?.name || id)} only</span>`).join('')
}
const v2Key = (a, x) => a.id + '|' + x.k + '|' + (x.applies === 'all' ? 'all' : x.applies.join(','))
const v2Gets = (x, part) => x.applies === 'all' || x.applies.includes(part)
const v2Local = (val) => /(^|[/@=\s])(localhost|127(\.\d{1,3}){3}|\[?::1\]?)([:/\s?]|$)/i.test(val)

function v2Row(a, x, view) {
	const list = v2List(a), key = v2Key(a, x)
	const ui = (S.ui.v2 = S.ui.v2 || { show: {}, edit: null, part: {} })
	const shown = !x.secret || ui.show[key]
	const editing = ui.edit === key
	const locked = x.from === 'stackstead'
	// In one part's view, a part's own value over a shared one says so; in
	// Every part, the shared one says which part has its own instead.
	const own = x.applies !== 'all' && list.some((y) => y !== x && y.k === x.k && y.applies === 'all')
	const overridden = x.applies === 'all' && list.filter((y) => y.k === x.k && y.applies !== 'all')
	let note = x.note ? `<span class="v2note">${esc(x.note)}</span>` : ''
	if (locked) note = `<span class="v2note">${x.srcPart ? `From <a class="link" href="#/app/${a.id}">${esc(x.src)}</a>` : esc(x.src)}</span>`
	if (own) note += `<span class="v2note">Its own, over the shared value</span>`
	if (overridden && overridden.length && view === 'all') note += `<span class="v2note">${overridden.map((y) => y.applies.map((id) => a.parts.find((p) => p.id === id)?.name).join(', ')).join(', ')} has its own</span>`
	if (x.staged === 'changed') note += `<span class="v2note" style="color: var(--warn-t)">Changed, not live yet (was <span class="mono">${esc(x.was)}</span>)</span>`
	if (x.staged === 'new') note += `<span class="v2note" style="color: var(--warn-t)">New, not live yet</span>`
	if (x.staged === 'gone') note += `<span class="v2note" style="color: var(--warn-t)">Removed, not live yet</span>`
	const value = x.v === '' ? '<span class="muted">Empty</span>' : esc(shown ? x.v : '••••••••••••')
	const others = x.applies === 'all' ? v2Runs(a).map((p) => p.name).join(' and ') : ''
	const acts = editing ? ''
		: `${x.secret && x.v ? `<button class="btn ghost icon sm" data-act="v2Show" data-a="${esc(key)}" aria-label="${shown ? 'Hide' : 'Show'}" data-tip="${shown ? 'Hide' : 'Show the value. It is recorded in Activity.'}">${ic(shown ? 'eyeoff' : 'eye')}</button>` : ''}
			${locked ? `<span class="btn ghost icon sm" data-tip="Set by Stackstead from ${esc(x.src)}. It follows by itself.">${ic('lock')}</span>`
				: x.staged ? `<button class="btn ghost sm" data-act="v2Undo" data-a="${esc(key)}">Undo</button>`
				: `<button class="btn ghost sm" data-act="v2Edit" data-a="${esc(key)}">${x.from === 'needs' ? 'Set' : 'Change'}</button>`}`
	return `<div class="v2row${x.staged ? ' staged' : ''}${x.staged === 'gone' ? ' gone' : ''}">
		<div><span class="nm">${esc(x.k)}</span>${view === 'all' && x.applies !== 'all' ? `<div class="v2where">${v2Where(a, x)}</div>` : ''}${note}</div>
		${editing ? `<div style="grid-column:2 / -1"><div class="row-flex" style="flex-wrap:nowrap;gap:8px"><input id="v2edit" class="input mono" style="height:34px" value="${esc(x.secret ? '' : x.v)}" placeholder="${x.secret ? 'Paste the new value' : ''}" data-enter="v2edit"><button class="btn sm primary" data-act="v2Save">Save</button><button class="btn sm ghost" data-act="v2Cancel">Cancel</button></div>${others ? `<p class="v2note">Changes it for ${esc(others)}, at the next deploy.</p>` : ''}</div>`
			: `<div class="val">${value}</div><div class="acts">${acts}</div>`}
		${x.warn ? `<div class="v2warn">${ic('alert', 'warn-t')}<span>${x.warn}</span></div>` : ''}
	</div>`
}

ACT.v2Part = (p) => { S.ui.v2.part[R.id] = p; render() }
ACT.v2Show = (k) => { S.ui.v2.show[k] = !S.ui.v2.show[k]; render() }
ACT.v2Edit = (k) => { S.ui.v2.edit = k; render(); setTimeout(() => $('#v2edit')?.focus(), 20) }
ACT.v2Cancel = () => { S.ui.v2.edit = null; render() }
ACT.v2Save = () => {
	const k = S.ui.v2.edit, a = appOf(k.split('|')[0]), x = v2List(a).find((y) => v2Key(a, y) === k)
	const val = $('#v2edit').value
	if (!val && x.from === 'needs') { $('#v2edit').focus(); return }
	x.was = x.secret ? 'the old value' : x.v
	x.v = val
	if (x.from === 'needs') x.from = 'you'
	x.staged = x.staged || 'changed'
	x.warn = v2Local(val) ? `<b>${esc(x.k)}</b> points at <span class="mono">localhost</span>. Inside a part, that is only the part itself, not this server or your computer. If it means a database, link the database instead.` : ''
	S.ui.v2.edit = null
	stage(a.id, 'v2.' + k, x.k, x.secret ? 'a new value' : val)
	render()
}
ENTER.v2edit = () => ACT.v2Save()
ACT.v2Undo = (k) => {
	const a = appOf(k.split('|')[0]), list = v2List(a), x = list.find((y) => v2Key(a, y) === k)
	if (x.staged === 'new') list.splice(list.indexOf(x), 1)
	else { if (x.staged === 'changed' && x.was !== 'the old value') x.v = x.was; x.staged = null; x.warn = '' }
	toast('Undone', x.k + ' is as it was.')
	render()
}
/** Adds one variable, or many when a whole .env is pasted into the name box. */
ACT.v2Add = (aid) => {
	const a = appOf(aid), list = v2List(a)
	const where = $('#v2-where').value
	const applies = where === 'all' ? 'all' : [where]
	let pairs = []
	const raw = $('#v2-k').value
	if (/\n|=/.test(raw)) pairs = raw.split('\n').map((l) => l.trim()).filter((l) => l && !l.startsWith('#') && l.includes('=')).map((l) => [l.slice(0, l.indexOf('=')).replace(/^export\s+/, '').trim(), l.slice(l.indexOf('=') + 1).trim().replace(/^["']|["']$/g, '')])
	else pairs = [[raw.trim(), $('#v2-v').value]]
	pairs = pairs.map(([k, v]) => [k.toUpperCase().replace(/[^A-Z0-9_]/g, '_'), v]).filter(([k]) => k)
	if (!pairs.length) { $('#v2-k').focus(); return }
	let added = 0, skipped = []
	for (const [k, v] of pairs) {
		// One of yours with the same name and reach is a duplicate; one Stackstead
		// sets is not: yours is added, with what replacing it means.
		if (list.some((y) => y.k === k && y.from !== 'stackstead' && JSON.stringify(y.applies) === JSON.stringify(applies))) { skipped.push(k); continue }
		const set = list.find((y) => y.k === k && y.from === 'stackstead')
		list.splice(list.findIndex((y) => y.from === 'stackstead'), 0, { k, v, from: 'you', applies, staged: 'new', warn: set ? `Stackstead already sets <b>${esc(k)}</b> from ${esc(set.src)}. Yours would replace it for ${where === 'all' ? 'every part' : 'this part'}, and stop following ${esc(set.src)}.` : v2Local(v) ? `<b>${esc(k)}</b> points at <span class="mono">localhost</span>. Inside a part, that is only the part itself.` : '' })
		stage(aid, 'v2.add.' + k + where, k, 'added')
		added++
	}
	toast(added === 1 ? pairs[0][0] + ' added' : added + ' variables added', (skipped.length ? 'Already there: ' + skipped.join(', ') + '. ' : '') + 'It waits for the next deploy.')
	render()
}
ENTER['v2-k'] = () => ACT.v2Add(R.id)
ACT.v2Text = () => { S.ui.v2.text = !S.ui.v2.text; render() }

function tabVars2(a) {
	const list = v2List(a)
	S.ui.v2 = S.ui.v2 || { show: {}, edit: null, part: {} }
	const runs = v2Runs(a)
	const view = S.ui.v2.part[a.id] && runs.some((p) => p.id === S.ui.v2.part[a.id]) ? S.ui.v2.part[a.id] : 'all'
	const dbs = a.parts.filter((p) => p.managed)
	const head = `<div class="row-flex" style="justify-content:space-between;gap:12px">
			${partPick(runs, view, "v2Part")}
			<button class="btn ghost sm" data-act="v2Text">${S.ui.v2.text ? 'Back to the list' : 'Edit as .env'}</button>
		</div>
		<p class="muted" style="margin-top:12px;max-width:640px">${view === 'all'
			? `${list.filter((x) => x.staged !== 'gone').length} variables for ${esc(a.name)}’s ${runs.length} part${runs.length === 1 ? '' : 's'} that run code. Each one goes to every part unless its line says otherwise. Secrets are sealed and never shown to the assistant. A change waits for the next deploy.`
			: `What <b style="color:var(--ink)">${esc(a.parts.find((p) => p.id === view).name)}</b> gets: the shared variables and its own. Its own wins over a shared one with the same name.`}</p>`

	if (S.ui.v2.text) {
		const lines = list.filter((x) => x.from !== 'stackstead' && v2Gets(x, view === 'all' ? '' : view) || (view === 'all' && x.from !== 'stackstead' && x.applies === 'all'))
		const txt = lines.map((x) => x.secret ? `# ${x.k} is a secret: change it in the list` : `${x.k}=${x.v}`).join('\n')
		return `${head}
			<section class="sec" style="margin-top:20px"><h2 class="h2">${view === 'all' ? 'Every part' : esc(a.parts.find((p) => p.id === view).name)}, as a .env ${hint('Secrets and what Stackstead sets are left out. Saving stages every changed line; nothing changes until the next deploy.')}</h2>
				<textarea class="input mono" style="margin-top:10px;width:100%;min-height:260px;padding:12px;line-height:1.6">${esc(txt)}</textarea>
				<div class="row-flex" style="margin-top:10px;gap:8px"><button class="btn primary" data-act="v2Text">Save the changes</button><button class="btn ghost" data-act="v2Text">Cancel</button></div>
			</section>`
	}

	let body
	if (view === 'all') {
		body = V2_GROUPS.map(([g, name, note]) => {
			const rows = list.filter((x) => x.from === g)
			return rows.length ? `<section class="sec" style="margin-top:26px"><h2 class="h2">${name} <span class="sub num">${rows.length}</span>${note ? hint(note) : ''}</h2>${g === 'needs' ? `<p class="small" style="color: var(--warn-t);margin-top:4px">Deploy waits until these have a value.</p>` : ''}<div style="margin-top:4px">${rows.map((x) => v2Row(a, x, 'all')).join('')}</div></section>` : ''
		}).join('')
	} else {
		// One part: what it really gets, each name once, its own over a shared one.
		const gets = list.filter((x) => v2Gets(x, view) && !(x.applies === 'all' && list.some((y) => y.k === x.k && y.applies !== 'all' && y.applies.includes(view))))
		body = V2_GROUPS.map(([g, name]) => {
			const rows = gets.filter((x) => x.from === g)
			return rows.length ? `<section class="sec" style="margin-top:26px"><h2 class="h2">${name} <span class="sub num">${rows.length}</span></h2><div style="margin-top:4px">${rows.map((x) => v2Row(a, x, view)).join('')}</div></section>` : ''
		}).join('')
	}

	return `${head}${body}
		${dbs.length ? `<p class="small muted" style="margin-top:22px;max-width:640px">${dbs.map((d) => `<a class="link" href="#/app/${a.id}/settings/${d.id}">${esc(d.name)}</a>`).join(' and ')} keep${dbs.length === 1 ? 's its' : ' their'} own settings (user, password, memory) on ${dbs.length === 1 ? 'its' : 'their'} own page${dbs.length === 1 ? '' : 's'}. Here is only what ${esc(a.name)} gets from ${dbs.length === 1 ? 'it' : 'them'}.</p>` : ''}
		<section class="sec" style="margin-top:26px"><h2 class="h2">Add one ${hint('Paste a whole .env into the name box to add every line at once. Lines starting with # are skipped.')}</h2>
			<div class="v2add">
				<textarea id="v2-k" class="input mono" rows="1" style="min-height:36px;resize:vertical;padding-top:8px" placeholder="NAME, or paste a .env" data-enter="v2-k"></textarea>
				<input id="v2-v" class="input mono" placeholder="value">
				<select id="v2-where" class="input" aria-label="Applies to"><option value="all">Every part</option>${runs.map((p) => `<option value="${p.id}" ${view === p.id ? 'selected' : ''}>${esc(p.name)} only</option>`).join('')}</select>
				<button class="btn" data-act="v2Add" data-a="${a.id}">${ic('plus')}Add</button>
			</div>
		</section>`
}
