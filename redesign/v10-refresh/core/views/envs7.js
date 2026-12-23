// An app's Environments, V7 (#1039). The content is v6's (copies, promoting
// with a plan, adding a copy, previews and their rules). V7 changes the layout:
//   - the copies stand side by side as cards, other copies on the left and
//     production on the right, with what separates them on the arrow between:
//     changes ahead, a migration, a variable only one has, and Promote;
//   - previews are a table, a fork waiting for you on top, with the preview
//     rules in a card beside it on a wide screen, under it on a narrow one.
// Promoting and adding a copy open under the cards, as before.
// Opens at #/app/<app>/environments; the first version stays at environments-1.

function env7Card(a, e) {
	const srv = srvOf(e.server), prod = e.id === 'production', cur = curEnv(a) === e.id
	const commit = envCommit(a, e)
	const at = prod ? liveDep(a.id)?.at : e.at
	const st = e.waiting ? { tone: 'warn', word: 'Waiting for ' + plural(e.waiting.length, 'secret') } : !at && !prod ? { tone: 'mute', word: 'Not deployed yet' } : { tone: 'ok', word: 'Running' }
	const addr = prod ? a.address : e.address || envAddr(a, e.name)
	return `<article class="e7-card ${prod ? 'is-prod' : ''} ${cur ? 'is-cur' : ''}">
		<header>
			<span class="mono-tile sm" style="--h:${a.hue}">${ic(prod ? 'globe' : 'branch')}</span>
			<div style="min-width:0"><p class="nm">${esc(e.name)}${prod ? `<span class="tag" data-tip="Promoting into it asks once more. It cannot be deleted while the app exists.">${ic('lock', 'sm')}Guarded</span>` : ''}</p>${stateHTML(st)}</div>
			${cur && envsOf(a).length > 1 ? '<span class="tag brand" style="margin-left:auto">On this page</span>' : ''}
		</header>
		<button class="e7-addr link" data-act="openSite" data-a="${esc(addr)}">${esc(addr)} ${ic('external', 'sm')}</button>
		<dl>
			<div><dt>Follows</dt><dd><code>${esc(e.branch)}</code></dd></div>
			<div><dt>Runs</dt><dd>${commit && commit !== '—' ? `<span class="mono">${esc(commit)}</span>${at ? ', ' + agoText(at) : ''}` : '<span class="muted">Nothing yet</span>'}</dd></div>
			<div><dt>On</dt><dd>${esc(srv.name)}, <span class="num">${fmtMb(envMem(a, e))}</span> held</dd></div>
		</dl>
		<footer>
			${e.waiting ? `<a class="btn sm" href="#/app/${a.id}/variables" data-act="pickEnv" data-a="${a.id}|${e.id}">${ic('key', 'sm')}Give it ${plural(e.waiting.length, 'value')}</a>` : ''}
			${cur ? '' : `<button class="btn ghost sm" data-act="pickEnv" data-a="${a.id}|${e.id}">Look at this copy</button>`}
			<span class="spacer"></span>
			${prod ? '' : `<button class="btn ghost icon sm" data-act="delEnv" data-a="${a.id}|${e.id}" aria-label="Delete ${esc(e.name)}" data-tip="Delete ${esc(e.name)}">${ic('trash', 'sm')}</button>`}
		</footer>
	</article>`
}

/** What separates a copy from production, on the arrow between their cards. */
function env7Gap(a, e) {
	const same = envCommit(a, e) === prodCommit(a)
	const ahead = e.ahead || []
	const vars = (e.onlyVars || []).filter((x) => !S.ui.varDone[a.id + '|' + x.k])
	const open = S.ui.promote === a.id + '|' + e.id
	let body
	if (e.waiting) body = `<p class="t muted">Nothing to promote until it has run</p>`
	else if (!e.at) body = `<p class="t muted">Not deployed yet</p>`
	else if (same) body = `<p class="t">${ic('check', 'sm ok-t')}Same as production</p>`
	else body = `<p class="t"><b>${plural(ahead.length || 1, 'change')}</b> ahead of production</p>
		<ul>${ahead.slice(0, 3).map((c) => `<li><span class="mono">${esc(c[0])}</span>${esc(c[1])}</li>`).join('')}</ul>
		${e.migration ? `<p class="m">${ic('database', 'sm')}1 migration runs on promote</p>` : ''}
		${vars.length ? `<p class="m warn-t">${ic('warn', 'sm')}${plural(vars.length, 'variable')} only ${esc(e.name)} has</p>` : ''}
		<button class="btn ${open ? '' : 'primary'} sm" data-act="promote" data-a="${a.id}|${e.id}">${open ? 'Close the plan' : `Promote to production ${ic('arrow', 'sm')}`}</button>`
	return `<div class="e7-gap"><div class="e7-arrow" aria-hidden="true"></div><div class="e7-gapc">${body}</div></div>`
}

function tabEnvs7(a) {
	const E = envsOf(a), P = a.previews || []
	const prod = E.find((e) => e.id === 'production'), others = E.filter((e) => e.id !== 'production')
	const promoting = others.find((e) => S.ui.promote === a.id + '|' + e.id)
	const lane = others.length
		? `<div class="e7-lane" style="--rows:${others.length}">
			${others.map((e, i) => `<div class="e7-l" style="grid-row:${i + 1}">${env7Card(a, e)}</div><div class="e7-m" style="grid-row:${i + 1}">${env7Gap(a, e)}</div>`).join('')}
			<div class="e7-r" style="grid-row:1 / span ${others.length}">${env7Card(a, prod)}</div>
		</div>`
		: `<div class="e7-lane" style="--rows:1">
			<div class="e7-l"><button class="e7-empty" data-act="addEnv" data-a="${a.id}">${ic('copy')}<b>Add a copy</b><span>Try changes on a copy of ${esc(a.name)} before visitors see them. It has its own parts, data and address.</span></button></div>
			<div class="e7-m"><div class="e7-gap"><div class="e7-arrow" aria-hidden="true"></div></div></div>
			<div class="e7-r">${env7Card(a, prod)}</div>
		</div>`

	const sec = SETTINGS.app.find((s) => s.id === 'previews')
	const f = a.forkWait, on = pvOn(a)
	const per = P[0]?.memMb || Math.ceil(appLimit(a) / 3)
	const srv = srvOf(P[0]?.server || a.server)
	const previews = `<section class="e7-pv">
		<div class="e7-pvmain">
			<div class="sec-h"><h2 class="h2">Previews <span class="sub num">${P.length}</span></h2>${on ? `<span class="small muted">Room on ${esc(srv.name)} for ${Math.max(0, Math.floor(roomOn(srv) / per))} more at ${fmtMb(per)} each</span>` : ''}</div>
			${on && f ? `<div class="e7-fork">${ic('warn', 'warn-t')}<div><p class="t">#${f.pr} from a fork waits for you</p><p class="c">“${esc(f.title)}” by ${esc(f.by)}, from ${esc(f.fork)}, ${plural(f.files, 'file')} changed, ${agoText(f.at)}. Allowing it runs their code on ${esc(srv.name)} behind a password, with no production secrets.</p>
				<div class="row-flex" style="gap:8px;margin-top:10px"><button class="btn primary sm" data-act="forkAllow" data-a="${a.id}">Allow this once</button><button class="btn ghost sm" data-act="forkDecline" data-a="${a.id}">Decline</button><button class="btn ghost sm" data-act="openSite" data-a="github.com/${esc(a.repo)}/pull/${f.pr}/files">${ic('external', 'sm')}See the changes</button></div></div></div>` : ''}
			${on ? `<div class="e7-table">
				<div class="e7-head" aria-hidden="true"><span>Pull request</span><span>Address</span><span>State</span><span>Memory</span><span></span></div>
				${P.map((p) => {
					const st = p.state === 'asleep' ? { tone: 'mute', word: 'Asleep' } : p.state === 'building' ? { tone: 'live', word: 'Building' } : { tone: 'ok', word: 'Running' }
					return `<div class="e7-row">
						<div class="e7-pr"><b>#${p.pr} ${esc(p.title)}</b><span>${esc(p.by)} · <span class="mono">${esc(p.commit)}</span> · opened ${agoText(p.at)}</span></div>
						<div><button class="link mono small" data-act="openSite" data-a="pr-${p.pr}-${esc(a.id)}.${esc(S.workspace.domain)}">pr-${p.pr}-${esc(a.id)}.${esc(S.workspace.domain)}</button></div>
						<div>${stateHTML(st)}</div>
						<div class="num small">${p.state === 'asleep' ? '0 MB now<span class="muted">, ' + fmtMb(p.memMb) + ' awake</span>' : fmtMb(p.memMb)}</div>
						<div class="e7-acts"><button class="btn ghost sm" data-act="pickEnv" data-a="${a.id}|${p.id}">Look</button><button class="btn ghost icon sm" data-act="pvDel" data-a="${a.id}|${p.id}" aria-label="Delete preview #${p.pr}" data-tip="Delete this preview">${ic('trash', 'sm')}</button></div>
					</div>`
				}).join('') || `<p class="empty" style="padding:16px 18px">No pull request is open. The next one gets a preview by itself.</p>`}
			</div>
			<p class="small muted" style="margin-top:10px">Each pull request gets one comment, kept up to date: its address, its state and a link to the log.</p>` : `<p class="e7-off">Off: pull requests deploy nothing. Switch on “A preview for each pull request” to give each one its own copy.</p>`}
		</div>
		<aside class="e7-rules"><h3>How previews work</h3>${sLines('app', a, sec).map((l) => sLine('app', a, sec, l)).join('')}</aside>
	</section>`

	return `<div class="e7">
		<div class="sec-h"><h2 class="h2">Copies <span class="sub num">${E.length}</span></h2>
			<button class="btn sm" data-act="addEnv" data-a="${a.id}" ${S.ui.addEnv === a.id ? 'disabled' : ''}>${ic('copy', 'sm')}Add a copy</button></div>
		${lane}
		${S.ui.addEnv === a.id ? addEnvPanel(a) : ''}
		${promoting ? promotePlan(a, promoting) : ''}
		${previews}
	</div>`
}

// ---------------------------------------------------------------- version b
// The owner on version a (2026-11-30): "nope, too disorganised and confusingly
// displayed". So, the pattern of Variables b and Addresses b:
//   - one table of copies, production first; a copy that differs says so in
//     one line inside its row, and Promote is the row's own button;
//   - previews in the same kind of table under it;
//   - the nine preview rules become one line saying how previews work, with
//     Change opening them in place.
// Version a stays at #/app/<app>/environments-7a.

ACT.e7Rules = () => { S.ui.e7rules = !S.ui.e7rules; render() }

function tabEnvs7b(a) {
	const E = envsOf(a), P = a.previews || []
	const ordered = [E.find((e) => e.id === 'production'), ...E.filter((e) => e.id !== 'production')]
	const promoting = E.find((e) => S.ui.promote === a.id + '|' + e.id)
	const cols = codeParts(a).map((p) => p.name).join(' and ')

	const row = (e) => {
		const prod = e.id === 'production', cur = curEnv(a) === e.id
		const commit = envCommit(a, e), at = prod ? liveDep(a.id)?.at : e.at
		const st = e.waiting ? { tone: 'warn', word: 'Waiting for ' + plural(e.waiting.length, 'secret') } : !at && !prod ? { tone: 'mute', word: 'Not deployed yet' } : { tone: 'ok', word: 'Running' }
		const addr = prod ? a.address : e.address || envAddr(a, e.name)
		const same = !prod && commit === prodCommit(a)
		const ahead = e.ahead || [], vars = (e.onlyVars || []).filter((x) => !S.ui.varDone[a.id + '|' + x.k])
		const diff = prod ? '' : e.waiting ? '' : !e.at ? '' : same ? `<p class="e7b-diff">${ic('check', 'sm ok-t')}Runs the same version as production</p>`
			: `<p class="e7b-diff"><b>${plural(ahead.length || 1, 'change')} ahead of production</b>${ahead[0] ? ` <span class="muted">· ${esc(ahead[0][1])}${ahead.length > 1 ? ' and ' + (ahead.length - 1) + ' more' : ''}</span>` : ''}${e.migration ? ` <span class="muted">· 1 migration</span>` : ''}${vars.length ? ` <span class="warn-t">· ${plural(vars.length, 'variable')} only ${esc(e.name)} has</span>` : ''}</p>`
		const open = S.ui.promote === a.id + '|' + e.id
		const acts = [
			e.waiting ? `<a class="btn sm" href="#/app/${a.id}/variables" data-act="pickEnv" data-a="${a.id}|${e.id}">${ic('key', 'sm')}Give it ${plural(e.waiting.length, 'value')}</a>` : '',
			!prod && e.at && !same && !e.waiting ? `<button class="btn ${open ? '' : 'primary'} sm" data-act="promote" data-a="${a.id}|${e.id}">${open ? 'Close the plan' : 'Promote'}</button>` : '',
			cur ? '' : `<button class="btn ghost sm" data-act="pickEnv" data-a="${a.id}|${e.id}" data-tip="Show this copy across the app's pages">Look</button>`,
			prod ? '' : `<div class="rel"><button class="btn ghost icon sm" data-act="menu" data-a="env7-${e.id}" aria-label="More">${ic('more')}</button>${S.ui.menu === 'env7-' + e.id ? `<div class="menu" style="right:0;top:34px"><button class="bad-t" data-act="delEnv" data-a="${a.id}|${e.id}">${ic('trash')}Delete ${esc(e.name)}</button></div>` : ''}</div>`,
		].join('')
		return `<div class="e7b-row ${prod ? 'is-prod' : ''}">
			<div class="e7b-n">${ic(prod ? 'globe' : 'branch', 'sm')}<span><b>${esc(e.name)}</b>${prod ? `<span class="e7b-lock" data-tip="Guarded: promoting into it asks once more, and it cannot be deleted while the app exists.">${ic("lock", "sm")}</span>` : ""}</span></div>
			<div class="e7b-c">${stateHTML(st)}</div>
			<div class="e7b-c"><code>${esc(e.branch)}</code></div>
			<div class="e7b-c">${commit && commit !== '—' ? `<span class="mono">${esc(commit)}</span><span class="muted">${at ? ', ' + agoText(at) : ''}</span>` : '<span class="muted">Nothing yet</span>'}</div>
			<div class="e7b-c"><button class="link small" data-act="openSite" data-a="${esc(addr)}">${esc(addr)}</button></div>
			<div class="e7b-c num">${esc(e.server)}, ${fmtMb(envMem(a, e))}</div>
			<div class="e7b-acts">${acts}</div>
			${diff ? `<div class="e7b-sub">${diff}</div>` : ''}
		</div>${open ? `<div class="e7b-plan">${promotePlan(a, e)}</div>` : ''}`
	}

	const sec = SETTINGS.app.find((s) => s.id === 'previews')
	const v = (k, d) => (a.set && k in a.set ? a.set[k] : d)
	const on = pvOn(a), f = a.forkWait
	const from = envsOf(a).find((e) => e.id === v('pv.from', (envsOf(a)[1] || envsOf(a)[0]).id))?.name || 'production'
	const sleep = v('pv.sleep', 30)
	const rules = on
		? `Each pull request gets its own copy of ${esc(from)}, behind a password, with new empty databases and no production secrets. It sleeps after ${sleep ? sleep + ' min' : 'never'} without visitors and goes when the pull request closes. At most ${v('pv.max', 3)} at once; a fork waits for you.`
		: 'Off: pull requests deploy nothing.'
	const pv = `<section class="e7b-sec">
		<div class="sec-h"><h2 class="h2">Previews <span class="sub num">${P.length}</span></h2></div>
		<div class="e7b-rules"><p>${ic('branch', 'sm')}<span>${rules}</span></p><button class="btn ghost sm" data-act="e7Rules">${S.ui.e7rules ? 'Done' : 'Change'}</button></div>
		${S.ui.e7rules ? `<div class="e7b-rulebox">${sLines('app', a, sec).map((l) => sLine('app', a, sec, l)).join('')}</div>` : ''}
		${on ? `<div class="e7b-table">
			<div class="e7b-head e7b-p" aria-hidden="true"><span>Pull request</span><span>State</span><span>By</span><span>Runs</span><span>Address</span><span>Memory</span><span></span></div>
			${f ? `<div class="e7b-row e7b-p is-wait">
				<div class="e7b-n">${ic('warn', 'sm warn-t')}<span><b>#${f.pr} ${esc(f.title)}</b></span></div>
				<div class="e7b-c"><span class="state warn">${dotFor('warn')}Waits for you</span></div>
				<div class="e7b-c">${esc(f.by)}</div>
				<div class="e7b-c muted">From a fork</div>
				<div class="e7b-c muted">None until allowed</div>
				<div class="e7b-c"></div>
				<div class="e7b-acts"><button class="btn primary sm" data-act="forkAllow" data-a="${a.id}">Allow once</button><button class="btn ghost sm" data-act="forkDecline" data-a="${a.id}">Decline</button><button class="btn ghost icon sm" data-act="openSite" data-a="github.com/${esc(a.repo)}/pull/${f.pr}/files" aria-label="See the changes" data-tip="See the changes on GitHub">${ic('external', 'sm')}</button></div>
				<div class="e7b-sub"><p class="e7b-diff muted">From ${esc(f.fork)}, ${plural(f.files, 'file')} changed, ${agoText(f.at)}. A fork’s code could read its preview’s variables, so it runs only once someone has looked.</p></div>
			</div>` : ''}
			${P.map((p) => {
				const st = p.state === 'asleep' ? { tone: 'mute', word: 'Asleep' } : p.state === 'building' ? { tone: 'live', word: 'Building' } : { tone: 'ok', word: 'Running' }
				const addr = 'pr-' + p.pr + '-' + a.id + '.' + S.workspace.domain
				return `<div class="e7b-row e7b-p">
					<div class="e7b-n">${ic('branch', 'sm')}<span><b>#${p.pr} ${esc(p.title)}</b></span></div>
					<div class="e7b-c">${stateHTML(st)}</div>
					<div class="e7b-c">${esc(p.by)}</div>
					<div class="e7b-c"><span class="mono">${esc(p.commit)}</span><span class="muted">, ${agoText(p.at)}</span></div>
					<div class="e7b-c"><button class="link small" data-act="openSite" data-a="${esc(addr)}">${esc(addr)}</button></div>
					<div class="e7b-c num">${p.state === 'asleep' ? '0 MB, ' + fmtMb(p.memMb) + ' awake' : fmtMb(p.memMb)}</div>
					<div class="e7b-acts"><button class="btn ghost sm" data-act="pickEnv" data-a="${a.id}|${p.id}">Look</button><button class="btn ghost icon sm" data-act="pvDel" data-a="${a.id}|${p.id}" aria-label="Delete preview #${p.pr}" data-tip="Delete this preview">${ic('trash', 'sm')}</button></div>
				</div>`
			}).join('')}
			${!f && !P.length ? '<p class="empty" style="padding:16px 18px">No pull request is open.</p>' : ''}
		</div>` : ''}
	</section>`

	return `<div class="e7b">
		<section class="e7b-sec">
			<div class="sec-h"><h2 class="h2">Copies <span class="sub num">${E.length}</span></h2><span class="small muted">Each has its own parts, data, variables and address. ${esc(cols)} run in each.</span><span class="spacer"></span>
				<button class="btn sm" data-act="addEnv" data-a="${a.id}" ${S.ui.addEnv === a.id ? 'disabled' : ''}>${ic('copy', 'sm')}Add a copy</button></div>
			${S.ui.addEnv === a.id ? addEnvPanel(a) : ''}
			<div class="e7b-table">
				<div class="e7b-head" aria-hidden="true"><span>Copy</span><span>State</span><span>Follows</span><span>Runs</span><span>Address</span><span>Server</span><span></span></div>
				${ordered.map(row).join('')}
			</div>
			${E.length === 1 ? `<p class="small muted" style="margin-top:10px">Add a copy, like staging, to try changes before visitors see them, then promote what works.</p>` : ''}
		</section>
		${pv}
	</div>`
}

// ---------------------------------------------------------------- no tab (owner, 2026-11-30, "ok")
// Asked what the page is for, the owner agreed it should not be a tab: one
// copy, production, is what most apps have, so the page was mostly empty. Now:
//   - copies live in the menu beside the app's name: switch, see what a copy
//     has that production lacks, Promote, Add a copy;
//   - the app's ⋯ menu offers Add a copy when there is only production;
//   - Overview says in one line when a copy is ahead of production, with
//     Promote; the plan and Add a copy open there;
//   - the preview rules are a group in Settings, The app.
// The pages stay reachable by address: environments (version b) and environments-7a.

ACT.env7AddGo = (aid) => { S.ui.menu = null; go('app/' + aid); setTimeout(() => ACT.addEnv(aid), 0) }
ACT.env7Promote = (v) => { const [aid] = v.split('|'); S.ui.menu = null; S.ui.promote = v; S.ui.addEnv = null; if (R.name === 'app' && R.id === aid && (R.tab || 'overview') === 'overview') render(); else go('app/' + aid) }

function envSwitch(a) {
	const E = envsOf(a), P = a.previews || []
	if (E.length + P.length <= 1) return ''
	const cur = curEnv(a)
	const curName = E.find((e) => e.id === cur)?.name || '#' + (P.find((p) => p.id === cur)?.pr || '')
	const open = S.ui.menu === 'env-' + a.id
	const ahead = (e) => e.id !== 'production' && e.at && !e.waiting && envCommit(a, e) !== prodCommit(a)
	return `<span class="rel" style="display:inline-block;vertical-align:middle">
		<button class="envsw" data-act="menu" data-a="env-${a.id}" aria-expanded="${open}" aria-label="Which copy: ${esc(curName)}" data-tip="Which copy of ${esc(a.name)} these pages show">${ic(cur === 'production' ? 'globe' : 'branch', 'sm')}${esc(curName)}${ic('down', 'sm')}</button>
		${open ? `<div class="menu envmenu e7menu">
			<p class="lb">Copies</p>
			${E.map((e) => `<div class="e7mi ${cur === e.id ? 'on' : ''}">
				<button class="e7mi-b" data-act="pickEnv" data-a="${a.id}|${e.id}">${ic(e.id === 'production' ? 'globe' : 'branch')}<span><b>${esc(e.name)}</b><small>Follows <code>${esc(e.branch)}</code> · <span class="mono">${esc(envCommit(a, e) || '—')}</span>${e.waiting ? ' · waiting for secrets' : ''}</small></span>${cur === e.id ? ic('check', 'brand-t') : ''}</button>
				${ahead(e) ? `<div class="e7mi-x"><span>${plural((e.ahead || []).length || 1, 'change')} ahead of production</span><button class="btn primary xs" data-act="env7Promote" data-a="${a.id}|${e.id}">Promote</button></div>` : ''}
			</div>`).join('')}
			${P.length ? `<p class="lb">Previews</p>${P.map((p) => `<button data-act="pickEnv" data-a="${a.id}|${p.id}">${ic('branch')}<span style="flex:1"><b style="font-weight:500">#${p.pr} ${esc(p.title)}</b><small>${p.state === 'asleep' ? 'Asleep, wakes on the next visit' : 'Running'}</small></span>${cur === p.id ? ic('check', 'brand-t') : ''}</button>`).join('')}` : ''}
			${a.forkWait ? `<button data-act="env7Promote" data-a="${a.id}|fork">${ic('warn', 'warn-t')}<span style="flex:1"><b style="font-weight:500">#${a.forkWait.pr} from a fork waits for you</b><small>Allow or decline it on Overview</small></span></button>` : ''}
			<div class="sep"></div>
			<button data-act="env7AddGo" data-a="${a.id}">${ic('copy')}Add a copy</button>
			<a href="#/app/${a.id}/settings/previews">${ic('sliders')}How previews work</a>
		</div>` : ''}
	</span>`
}

/** Overview's line about copies: what is ahead of production, a fork waiting, and the panels. */
function env7Overview(a) {
	const E = envsOf(a)
	const ahead = E.filter((e) => e.id !== 'production' && e.at && !e.waiting && envCommit(a, e) !== prodCommit(a))
	const promoting = E.find((e) => S.ui.promote === a.id + '|' + e.id)
	const f = a.forkWait
	const lines = ahead.map((e) => {
		const vars = (e.onlyVars || []).filter((x) => !S.ui.varDone[a.id + '|' + x.k])
		const open = S.ui.promote === a.id + '|' + e.id
		return `<div class="e7o">${ic('branch', 'sm')}<p><b>${esc(e.name)} is ${plural((e.ahead || []).length || 1, 'change')} ahead of production</b><span class="muted">${e.ahead?.[0] ? ' · ' + esc(e.ahead[0][1]) + (e.ahead.length > 1 ? ' and ' + (e.ahead.length - 1) + ' more' : '') : ''}${e.migration ? ' · 1 migration' : ''}</span>${vars.length ? `<span class="warn-t"> · ${plural(vars.length, 'variable')} only ${esc(e.name)} has</span>` : ''}</p>
			<button class="btn ghost sm" data-act="pickEnv" data-a="${a.id}|${e.id}">Look</button><button class="btn ${open ? '' : 'primary'} sm" data-act="promote" data-a="${a.id}|${e.id}">${open ? 'Close the plan' : 'Promote'}</button></div>`
	}).join('')
	const fork = f ? `<div class="e7o is-warn">${ic('warn', 'sm warn-t')}<p><b>Pull request #${f.pr} from a fork waits for you</b><span class="muted"> · “${esc(f.title)}” by ${esc(f.by)}. Allowing it runs their code as a preview, behind a password, with no production secrets.</span></p>
		<button class="btn ghost sm" data-act="openSite" data-a="github.com/${esc(a.repo)}/pull/${f.pr}/files">See the changes</button><button class="btn ghost sm" data-act="forkDecline" data-a="${a.id}">Decline</button><button class="btn primary sm" data-act="forkAllow" data-a="${a.id}">Allow once</button></div>` : ''
	if (!lines && !fork && S.ui.addEnv !== a.id) return ''
	return `<div class="e7os">${lines}${fork}${promoting ? promotePlan(a, promoting) : ''}${S.ui.addEnv === a.id ? addEnvPanel(a) : ''}</div>`
}

// The preview rules, as a group of The app in Settings.
;(function previewsInSettings() {
	const sec = SETTINGS.app.find((s) => s.id === 'previews')
	if (!sec || SETTINGS.app2.some((s) => s.id === 'previews')) return
	const at = SETTINGS.app2.findIndex((s) => s.id === 'code')
	SETTINGS.app2.splice(at + 1, 0, { id: 'previews', name: 'Copies & previews', icon: 'branch', lines: (a) => [
		{ k: 'copies', label: 'Copies', type: 'action', cta: 'Add a copy', hint: plural(envsOf(a).length, 'copy', 'copies') + ': ' + envsOf(a).map((e) => e.name).join(', '), run: (x) => ACT.env7AddGo(x.id), tip: 'A copy, like staging, follows its own branch with its own parts, data and address. Switch between them beside the app’s name.' },
		...sec.lines,
	] })
	if (typeof S7_SAYS !== 'undefined') S7_SAYS.app2.previews = 'Other copies of the app, and a preview for each pull request.'
})()
