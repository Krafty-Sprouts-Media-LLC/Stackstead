// An app's Variables, V7 (#1039). The content is variables-2's, approved
// 2026-11-29 (one list, each variable once, saying where it applies; a part
// picker shows what one part gets; what Stackstead sets is read-only). V7
// changes how it uses the screen:
//   - what blocks a deploy (variables with no value) leads, in one strip with
//     a box to fill each, not a section among the others;
//   - the rest is one table with lined-up columns, Name, Value, Goes to, and
//     its buttons beside the value instead of 1,000px away; a find box;
//   - adding sits beside the table on a wide screen, always in reach, with
//     the databases' note under it; below the table on a narrow one.
// Opens at #/app/<app>/variables. The second version stays at variables-2,
// the first at variables-1.

INPUT.v7q = (v) => { S.ui.v7q = v; render() }
ACT.v7Add = () => { const el = $('#v2-k'); if (el) { el.scrollIntoView({ block: 'center', behavior: keyboardMotion82() }); el.focus() } }
ACT.v7Fill = (k) => {
	const a = appOf(k.split('|')[0]), x = v2List(a).find((y) => v2Key(a, y) === k)
	const el = document.getElementById('v7n-' + x.k)
	if (!el.value.trim()) { el.focus(); return }
	x.v = el.value.trim(); x.from = 'you'; x.staged = 'new'; x.was = ''
	stage(a.id, 'v2.' + k, x.k, x.secret ? 'a new value' : x.v)
	toast(x.k + ' set', 'It goes live with the next deploy.')
	render()
}

function v7Row(a, x, view) {
	const list = v2List(a), key = v2Key(a, x)
	const ui = S.ui.v2
	const shown = !x.secret || ui.show[key]
	const editing = ui.edit === key
	const locked = x.from === 'stackstead'
	const own = x.applies !== 'all' && list.some((y) => y !== x && y.k === x.k && y.applies === 'all')
	const overridden = x.applies === 'all' && list.filter((y) => y.k === x.k && y.applies !== 'all')
	const notes = []
	if (x.note) notes.push(esc(x.note))
	if (locked) notes.push(x.srcPart ? `From <a class="link" href="#/app/${a.id}/settings/${x.srcPart}">${esc(x.src)}</a>` : esc(x.src))
	if (own) notes.push('Its own, over the shared value')
	if (overridden && overridden.length && view === 'all') notes.push(overridden.map((y) => y.applies.map((id) => a.parts.find((p) => p.id === id)?.name).join(', ')).join(', ') + ' has its own')
	const stagedNote = x.staged === 'changed' ? `Changed, not live yet${x.was && x.was !== 'the old value' ? ` (was <span class="mono">${esc(x.was)}</span>)` : ''}` : x.staged === 'new' ? 'New, not live yet' : x.staged === 'gone' ? 'Removed, not live yet' : ''
	const where = x.applies === 'all' ? '<span class="v7-to">Every part</span>' : x.applies.map((id) => `<span class="v7-to one">${esc(a.parts.find((p) => p.id === id)?.name || id)} only</span>`).join('')
	const value = x.v === '' ? '<span class="muted">Empty</span>' : esc(shown ? x.v : '••••••••••••')
	const others = x.applies === 'all' ? v2Runs(a).map((p) => p.name).join(' and ') : ''
	const acts = `${x.secret && x.v ? `<button class="btn ghost icon sm" data-act="v2Show" data-a="${esc(key)}" aria-label="${shown ? 'Hide' : 'Show'}" data-tip="${shown ? 'Hide' : 'Show the value. It is recorded in Activity.'}">${ic(shown ? 'eyeoff' : 'eye')}</button>` : ''}
		${x.v && shown ? `<button class="btn ghost icon sm" data-act="copy" data-what="${esc(x.k)}" data-a="${esc(x.secret ? '' : x.v)}" aria-label="Copy" data-tip="Copy the value">${ic('copy', 'sm')}</button>` : ''}
		${locked ? `<span class="v7-lock" data-tip="Set by Stackstead from ${esc(x.src)}. It follows by itself.">${ic('lock', 'sm')}</span>`
			: x.staged ? `<button class="btn ghost sm" data-act="v2Undo" data-a="${esc(key)}">Undo</button>`
			: `<button class="btn ghost sm" data-act="v2Edit" data-a="${esc(key)}">Change</button>`}`
	return `<div class="v7-row${x.staged ? ' is-staged' : ''}${x.staged === 'gone' ? ' is-gone' : ''}">
		<div class="v7-n"><span class="nm">${esc(x.k)}</span>${notes.length ? `<span class="note">${notes.join(' · ')}</span>` : ''}${stagedNote ? `<span class="note warn-t">${stagedNote}</span>` : ''}</div>
		${editing ? `<div class="v7-edit"><input id="v2edit" aria-label="New variable value" class="input mono" value="${esc(x.secret ? '' : x.v)}" placeholder="${x.secret ? 'Paste the new value' : ''}" data-enter="v2edit"><button class="btn sm primary" data-act="v2Save">Save</button><button class="btn sm ghost" data-act="v2Cancel">Cancel</button>${others ? `<span class="note">Changes it for ${esc(others)}, at the next deploy.</span>` : ''}</div>`
			: `<div class="v7-v">${value}</div><div class="v7-w">${where}</div><div class="v7-a">${acts}</div>`}
		${x.warn ? `<div class="v7-warn">${ic('alert', 'sm warn-t')}<span>${x.warn}</span></div>` : ''}
	</div>`
}

function tabVars7(a) {
	S.ui.v2 = S.ui.v2 || { show: {}, edit: null, part: {} }
	const list = v2List(a)
	const runs = v2Runs(a)
	const view = S.ui.v2.part[a.id] && runs.some((p) => p.id === S.ui.v2.part[a.id]) ? S.ui.v2.part[a.id] : 'all'
	const q = (S.ui.v7q || '').trim().toLowerCase()
	const dbs = a.parts.filter((p) => p.managed)
	const vName = view === 'all' ? '' : a.parts.find((p) => p.id === view).name
	// One part: what it really gets, each name once, its own over a shared one.
	const gets = view === 'all' ? list : list.filter((x) => v2Gets(x, view) && !(x.applies === 'all' && list.some((y) => y.k === x.k && y.applies !== 'all' && y.applies.includes(view))))
	const match = gets.filter((x) => !q || x.k.toLowerCase().includes(q) || (!x.secret && String(x.v).toLowerCase().includes(q)))
	const needs = match.filter((x) => x.from === 'needs')

	const strip = needs.length ? `<section class="v7-needs" aria-label="Needs a value">
		<div class="v7-needs-h">${ic('alert', 'warn-t')}<div><p class="t">${needs.length === 1 ? 'One variable needs' : needs.length + ' variables need'} a value before ${esc(a.name)} can deploy</p><p class="c">Leave one empty only if ${esc(a.name)} runs without it.</p></div></div>
		${needs.map((x) => { const key = v2Key(a, x); return `<div class="v7-need"><div class="v7-n"><span class="nm">${esc(x.k)}</span>${x.note ? `<span class="note">${esc(x.note)}</span>` : ''}</div>
			<div class="v7-fill"><input id="v7n-${esc(x.k)}" aria-label="Value for ${esc(x.k)}" class="input mono${x.secret ? " is-secret" : ""}" type="text" placeholder="${x.secret ? 'Paste the secret' : 'Paste the value'}" autocomplete="off" spellcheck="false" data-lpignore="true" data-1p-ignore data-bwignore data-form-type="other">
			<button class="btn sm" data-act="v7Fill" data-a="${esc(key)}">Set</button></div></div>` }).join('')}
	</section>` : ''

	const GROUPS = V2_GROUPS.filter(([g]) => g !== 'needs')
	const table = S.ui.v2.text ? (() => {
		const lines = list.filter((x) => x.from !== 'stackstead' && (view === 'all' ? x.applies === 'all' : v2Gets(x, view)))
		const txt = lines.map((x) => (x.secret ? `# ${x.k} is a secret: change it in the list` : `${x.k}=${x.v}`)).join('\n')
		return `<div class="v7-text"><p class="small muted">${view === 'all' ? 'Every part' : esc(vName)}, as a .env. Secrets and what Stackstead sets are left out. Saving stages every changed line; nothing changes until the next deploy.</p>
			<textarea class="input mono">${esc(txt)}</textarea>
			<div class="row-flex" style="gap:8px;margin-top:10px"><button class="btn primary" data-act="v2Text">Save the changes</button><button class="btn ghost" data-act="v2Text">Cancel</button></div></div>`
	})() : `<div class="v7-table">
		<div class="v7-head" aria-hidden="true"><span>Name</span><span>Value</span><span>Goes to</span><span></span></div>
		${GROUPS.map(([g, name, note]) => {
			const rows = match.filter((x) => x.from === g)
			return rows.length ? `<div class="v7-group"><b>${name}</b><span class="num">${rows.length}</span>${note ? `<span class="gn">${esc(note)}</span>` : ''}</div>${rows.map((x) => v7Row(a, x, view)).join('')}` : ''
		}).join('') || `<p class="empty" style="padding:18px">No variable called that.</p>`}
	</div>`

	return `<div class="v7v">
		<div class="v7-bar">
			${partPick(runs, view, 'v2Part')}
			<label class="searchbox v7-find">${ic('search', 'sm')}<input id="v7q" class="input" placeholder="Find a variable" value="${esc(S.ui.v7q || '')}" data-in="v7q" aria-label="Find a variable"></label>
			<span class="spacer"></span>
			<button class="btn ghost sm" data-act="v2Text">${S.ui.v2.text ? 'Back to the list' : 'Edit as .env'}</button>
			<button class="btn sm" data-act="v7Add">${ic('plus', 'sm')}Add</button>
		</div>
		<p class="v7-say">${view === 'all'
			? `${list.filter((x) => x.staged !== 'gone').length} variables for ${esc(a.name)}’s ${runs.length} part${runs.length === 1 ? '' : 's'} that run code. Secrets are sealed and never shown to the assistant. A change waits for the next deploy.`
			: `What <b>${esc(vName)}</b> gets: the shared variables and its own. Its own wins over a shared one with the same name.`}</p>
		<div class="v7v-grid">
			<div class="v7v-main">${strip}${table}</div>
			<aside class="v7v-side">
				<section class="v7-addbox">
					<h2 class="h2">Add a variable</h2>
					<label><span class="lbl">Name</span><textarea id="v2-k" aria-label="Variable name" class="input mono" rows="1" placeholder="NAME, or paste a whole .env" data-enter="v2-k"></textarea></label>
					<label><span class="lbl">Value</span><input id="v2-v" aria-label="Variable value" class="input mono" placeholder="value"></label>
					<label><span class="lbl">Goes to</span><select id="v2-where" class="input"><option value="all">Every part</option>${runs.map((p) => `<option value="${p.id}" ${view === p.id ? 'selected' : ''}>${esc(p.name)} only</option>`).join('')}</select></label>
					<button class="btn primary" data-act="v2Add" data-a="${a.id}">${ic('plus', 'sm')}Add</button>
					<p class="small muted">Paste a whole .env into Name to add every line at once. Lines starting with # are skipped. Added ones wait for the next deploy.</p>
				</section>
				${dbs.length ? `<section class="v7-dbs"><h2 class="h2">From its databases</h2>
					${dbs.map((d) => `<a href="#/app/${a.id}/settings/${d.id}">${ic(partIcon(d), 'sm')}<span>${esc(d.name)}</span><span class="small muted">${d.kind === 'db' ? 'DATABASE_URL' : 'REDIS_URL'}</span>${ic('right', 'sm muted')}</a>`).join('')}
					<p class="small muted">Their user, password and memory are on their own pages. Here is only what ${esc(a.name)} gets from them.</p></section>` : ''}
			</aside>
		</div>
	</div>`
}

// ---------------------------------------------------------------- version b
// The owner on version a (2026-11-30): "THIS IS A NO, AND THE ADD IS AT THE
// BOTTOM THE EDIT .env is also very poorly done and positioned and what is
// this 'From its databases' at the bottom??". So:
//   - adding is the table's first row, its boxes under the columns they fill;
//   - List and .env are two views of the same variables, switched beside the
//     part picker; the .env view is an editor with line numbers, copy,
//     download, and what is left out of the file said under it;
//   - "From its databases" is gone: the Stackstead rows already say where
//     DATABASE_URL and REDIS_URL come from, with a link.
// Version a stays at #/app/<app>/variables-7a.

ACT.v7Mode = (m) => { S.ui.v7mode = m; S.ui.v2.text = false; render() }
const v7Nums = (txt) => txt.split('\n').map((_, i) => `<span>${i + 1}</span>`).join('')
INPUT.v7env = (v, t) => {
	t.previousElementSibling.innerHTML = v7Nums(v)
	t.rows = Math.max(12, v.split('\n').length + 1)
	const n = $('#v7env-n')
	if (n) n.textContent = v.split('\n').filter((l) => l.trim() && !l.trim().startsWith('#')).length + ' lines'
}
ACT.v7EnvSave = () => { S.ui.v7mode = 'list'; toast('Changes staged', 'Each changed line waits for the next deploy, in the changes bar.'); render() }
ACT.v7EnvCopy = () => toast('Copied', 'The file as shown. Secrets are not in it.')
ACT.v7EnvDown = () => toast('Downloading telema.env', 'The file as shown. Secrets are not in it.')

function tabVars7b(a) {
	S.ui.v2 = S.ui.v2 || { show: {}, edit: null, part: {} }
	const list = v2List(a)
	const runs = v2Runs(a)
	const view = S.ui.v2.part[a.id] && runs.some((p) => p.id === S.ui.v2.part[a.id]) ? S.ui.v2.part[a.id] : 'all'
	const mode = S.ui.v7mode || 'list'
	const q = (S.ui.v7q || '').trim().toLowerCase()
	const vName = view === 'all' ? 'Every part' : a.parts.find((p) => p.id === view).name
	const gets = view === 'all' ? list : list.filter((x) => v2Gets(x, view) && !(x.applies === 'all' && list.some((y) => y.k === x.k && y.applies !== 'all' && y.applies.includes(view))))
	const match = gets.filter((x) => !q || x.k.toLowerCase().includes(q) || (!x.secret && String(x.v).toLowerCase().includes(q)))
	const needs = match.filter((x) => x.from === 'needs')

	const bar = `<div class="v7-bar">
		${partPick(runs, view, 'v2Part')}
		${segHTML('v7Mode', [['list', ic('list', 'sm') + 'List'], ['env', ic('logs', 'sm') + '.env file']], mode, 'sm')}
		${mode === 'list' ? `<label class="searchbox v7-find">${ic('search', 'sm')}<input id="v7q" class="input" placeholder="Find a variable" value="${esc(S.ui.v7q || '')}" data-in="v7q" aria-label="Find a variable"></label>` : ''}
	</div>
	<p class="v7-say">${view === 'all'
		? `${list.filter((x) => x.staged !== 'gone').length} variables for ${esc(a.name)}’s ${runs.length} part${runs.length === 1 ? '' : 's'} that run code. Secrets are sealed and never shown to the assistant. A change waits for the next deploy.`
		: `What <b>${esc(vName)}</b> gets: the shared variables and its own. Its own wins over a shared one with the same name.`}</p>`

	if (mode === 'env') {
		const inFile = list.filter((x) => x.from !== 'stackstead' && !x.secret && x.from !== 'needs' && (view === 'all' ? x.applies === 'all' : v2Gets(x, view)))
		const secrets = list.filter((x) => x.secret && x.from !== 'stackstead' && x.from !== 'needs' && (view === 'all' ? x.applies === 'all' : v2Gets(x, view)))
		const set = list.filter((x) => x.from === 'stackstead' && (view === 'all' || v2Gets(x, view)))
		const empty = list.filter((x) => x.from === 'needs')
		// On Every part, what goes to some parts only is in no file here (#1982).
		const partOnly = view === 'all' ? [...new Set(list.filter((x) => x.from !== 'stackstead' && x.from !== 'needs' && x.applies !== 'all').map((x) => x.k))].filter((k) => !inFile.some((f) => f.k === k)) : []
		const txt = inFile.map((x) => `${x.k}=${x.v}`).join('\n')
		const names = (xs) => xs.map((x) => `<span class="mono">${esc(x.k)}</span>`).join(', ')
		return `<div class="v7v">${bar}
			<section class="v7-env" aria-label=".env file">
				<header class="v7-env-h">
					<span class="nm">${ic('logs', 'sm')}<b>${esc(vName)}</b><span class="mono muted">.env</span></span>
					<span class="small muted" id="v7env-n">${inFile.length} lines</span>
					<span class="spacer"></span>
					<button class="btn ghost sm" data-act="v7EnvCopy">${ic('copy', 'sm')}Copy</button>
					<button class="btn ghost sm" data-act="v7EnvDown">${ic('download', 'sm')}Download</button>
				</header>
				<div class="v7-ed"><div class="g" aria-hidden="true">${v7Nums(txt)}</div><textarea class="mono" spellcheck="false" rows="${Math.max(12, inFile.length + 1)}" data-in="v7env" aria-label="The .env file">${esc(txt)}</textarea></div>
				<footer class="v7-env-f">
					<div class="left">
						<p><b>Not in the file</b>, so a paste cannot overwrite them by mistake:</p>
						<ul>
							${secrets.length ? `<li>${secrets.length} secrets: ${names(secrets)}. Change them in the list.</li>` : ''}
							${empty.length ? `<li>${empty.length} with no value yet: ${names(empty)}. Add a line for each to set it.</li>` : ''}
							${partOnly.length ? `<li>${partOnly.length} go to only some parts: ${partOnly.map((k) => `<span class="mono">${esc(k)}</span>`).join(', ')}. Choose a part above to see them in its file.</li>` : ''}
							${set.length ? `<li>${set.length} set by Stackstead: ${names(set)}. They follow by themselves.</li>` : ''}
						</ul>
					</div>
					<div class="right"><button class="btn ghost" data-act="v7Mode" data-a="list">Cancel</button><button class="btn primary" data-act="v7EnvSave">Save changes</button></div>
				</footer>
			</section>
			<p class="small muted" style="margin-top:10px">Saving stages each changed, added or removed line; nothing changes until the next deploy.</p>
		</div>`
	}

	const strip = needs.length ? `<section class="v7-needs" aria-label="Needs a value">
		<div class="v7-needs-h">${ic('alert', 'warn-t')}<div><p class="t">${needs.length === 1 ? 'One variable needs' : needs.length + ' variables need'} a value before ${esc(a.name)} can deploy</p><p class="c">Leave one empty only if ${esc(a.name)} runs without it.</p></div></div>
		${needs.map((x) => { const key = v2Key(a, x); return `<div class="v7-need"><div class="v7-n"><span class="nm">${esc(x.k)}</span>${x.note ? `<span class="note">${esc(x.note)}</span>` : ''}</div>
			<div class="v7-fill"><input id="v7n-${esc(x.k)}" aria-label="Value for ${esc(x.k)}" class="input mono${x.secret ? ' is-secret' : ''}" type="text" placeholder="${x.secret ? 'Paste the secret' : 'Paste the value'}" autocomplete="off" spellcheck="false" data-lpignore="true" data-1p-ignore data-bwignore data-form-type="other">
			<button class="btn sm" data-act="v7Fill" data-a="${esc(key)}">Set</button></div></div>` }).join('')}
	</section>` : ''

	const GROUPS = V2_GROUPS.filter(([g]) => g !== 'needs')
	const addRow = `<div class="v7-addrow" aria-label="Add a variable">
		<textarea id="v2-k" aria-label="Variable name" class="input mono" rows="1" placeholder="NEW_NAME, or paste a .env" data-enter="v2-k" spellcheck="false" autocomplete="off" data-lpignore="true" data-1p-ignore data-bwignore></textarea>
		<input id="v2-v" aria-label="Variable value" class="input mono" placeholder="Its value" autocomplete="off" spellcheck="false" data-lpignore="true" data-1p-ignore data-bwignore>
		<select id="v2-where" class="input" aria-label="Goes to"><option value="all">Every part</option>${runs.map((p) => `<option value="${p.id}" ${view === p.id ? 'selected' : ''}>${esc(p.name)} only</option>`).join('')}</select>
		<button class="btn primary sm" data-act="v2Add" data-a="${a.id}">${ic('plus', 'sm')}Add</button>
	</div>`
	return `<div class="v7v">${bar}
		<div class="v7v-main" style="margin-top:18px">
			${strip}
			<div class="v7-table">
				<div class="v7-head" aria-hidden="true"><span>Name</span><span>Value</span><span>Goes to</span><span></span></div>
				${addRow}
				${GROUPS.map(([g, name, note]) => {
					const rows = match.filter((x) => x.from === g)
					return rows.length ? `<div class="v7-group"><b>${name}</b><span class="num">${rows.length}</span>${note ? `<span class="gn">${esc(note)}</span>` : ''}</div>${rows.map((x) => v7Row(a, x, view)).join('')}` : ''
				}).join('') || '<p class="empty" style="padding:18px">No variable called that.</p>'}
			</div>
		</div>
	</div>`
}
