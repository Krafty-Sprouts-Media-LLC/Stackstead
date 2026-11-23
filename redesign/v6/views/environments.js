// An app's environments and previews (v6 gap 1, 2026-11-23).
// Which copy you look at sits beside the app's name; the Environments tab
// lists every copy, makes a new one in place, promotes with a plan, and holds
// the preview rules as setting lines. Comparison and rulings: redesign/README.md,
// "What the references do for a project as a whole, its environments and its previews".

S.ui.env = S.ui.env || {}
S.ui.promote = null
S.ui.addEnv = null
S.ui.ne = null
S.ui.varDone = {}

// ---------------------------------------------------------------- sample data
;(function seed() {
	const t = appOf('telema')
	t.envs = [
		{ id: 'production', name: 'production', branch: 'main', server: 'apps-01', guarded: true },
		{ id: 'staging', name: 'staging', branch: 'develop', server: 'apps-01', commit: 'b7d20f4', at: ago(40 * MIN), memMb: 1088,
			address: 'staging-telema.kraftysprouts.app',
			ahead: [['b7d20f4', 'Keyword clusters v2'], ['5e1a0d3', 'Cluster by search intent'], ['0f92c7b', 'Faster clustering job']],
			migration: '20261121_keyword_clusters_v2', onlyVars: [{ k: 'CLUSTER_MODEL', v: 'intent-v2', why: 'The new code reads it to choose how keywords are clustered.' }] },
	]
	t.previews = [
		{ id: 'pr-58', pr: 58, title: 'Bulk move keywords', by: 'Tamuno Briggs', commit: 'c81d0a2', at: ago(2 * DAY), state: 'asleep', memMb: 640, server: 'apps-01' },
	]
	t.forkWait = { pr: 61, title: 'Fix CSV export for long keywords', by: 'jdoe-dev', fork: 'jdoe-dev/Telema', files: 3, at: ago(25 * MIN) }
	t.set = Object.assign(t.set || {}, { 'pv.on': true })
})()

function envsOf(a) {
	if (!a.envs) a.envs = [{ id: 'production', name: 'production', branch: a.branch, server: a.server, guarded: true }]
	return a.envs
}
const prodCommit = (a) => liveDep(a.id)?.commit || '—'
const envMem = (a, e) => (e.id === 'production' ? appLimit(a) : e.memMb)
const envCommit = (a, e) => (e.id === 'production' ? prodCommit(a) : e.commit)
const curEnv = (a) => S.ui.env[a.id] || 'production'
const codeParts = (a) => a.parts.filter((p) => isCompute(p) && p.kind !== 'proxy')
const envAddr = (a, name) => name + '-' + a.address.replace(/^www\./, '').split('.')[0] + '.' + S.workspace.domain
/** What other copies already hold on a server, beyond what freeMb counts. */
const envHeld = (sid) => sum(S.apps, (a) => sum((a.envs || []).filter((e) => e.id !== 'production' && e.server === sid), (e) => e.memMb || 0))
const roomOn = (s) => freeMb(s) - envHeld(s.id)

/** What the header shows for the copy being looked at. */
function envPick(a) { const c = curEnv(a); return envsOf(a).find((e) => e.id === c) || (a.previews || []).find((p) => p.id === c) }
function envAddress(a) { const c = curEnv(a), x = envPick(a); if (c === 'production' || !x) return a.address; return x.pr ? 'pr-' + x.pr + '-' + a.id + '.' + S.workspace.domain : x.address || envAddr(a, x.name) }
function envServer(a) { const x = envPick(a); return curEnv(a) === 'production' || !x ? a.server : x.server }
function envLd(a, ld) { const x = envPick(a); if (curEnv(a) === 'production' || !x) return ld; return x.commit && x.at ? { commit: x.commit, at: x.at } : null }
function envHeldNow(a) { const x = envPick(a); return curEnv(a) === 'production' || !x ? appLimit(a) : x.memMb }
function envSt(a, st) { const x = envPick(a); if (curEnv(a) === 'production' || !x) return st; return x.state === 'asleep' ? { tone: 'mute', word: 'Asleep' } : x.waiting ? { tone: 'warn', word: 'Waiting for its secrets' } : { tone: 'ok', word: 'Running' } }

// ---------------------------------------------------------------- the switcher
function envSwitch(a) {
	const E = envsOf(a), P = a.previews || []
	if (E.length + P.length <= 1) return ''
	const cur = curEnv(a)
	const curName = E.find((e) => e.id === cur)?.name || '#' + (P.find((p) => p.id === cur)?.pr || '')
	const open = S.ui.menu === 'env-' + a.id
	return `<span class="rel" style="display:inline-block;vertical-align:middle">
		<button class="envsw" data-act="menu" data-a="env-${a.id}" aria-expanded="${open}" aria-label="Which copy: ${esc(curName)}" data-tip="Which copy of ${esc(a.name)} this page shows">${ic(cur === 'production' ? 'globe' : 'branch', 'sm')}${esc(curName)}${ic('down', 'sm')}</button>
		${open ? `<div class="menu envmenu">
			<p class="lb">Environments</p>
			${E.map((e) => `<button data-act="pickEnv" data-a="${a.id}|${e.id}">${ic(e.id === 'production' ? 'globe' : 'branch')}<span style="flex:1"><b style="font-weight:500">${esc(e.name)}</b><small>Follows ${esc(e.branch)}, on ${esc(e.server)}</small></span>${cur === e.id ? ic('check', 'brand-t') : ''}</button>`).join('')}
			${P.length ? `<p class="lb">Previews</p>${P.map((p) => `<button data-act="pickEnv" data-a="${a.id}|${p.id}">${ic('branch')}<span style="flex:1"><b style="font-weight:500">#${p.pr} ${esc(p.title)}</b><small>${p.state === 'asleep' ? 'Asleep, wakes on the next visit' : 'Running'}</small></span>${cur === p.id ? ic('check', 'brand-t') : ''}</button>`).join('')}` : ''}
			<div class="sep"></div><a href="#/app/${a.id}/environments">${ic('layers')}All copies and previews</a>
		</div>` : ''}
	</span>`
}
ACT.pickEnv = (v) => { const [aid, eid] = v.split('|'); S.ui.env[aid] = eid; S.ui.menu = null; render() }

/** Under the header when the page shows a copy other than production. */
function envBanner(a) {
	const cur = curEnv(a)
	if (cur === 'production') return ''
	const e = envsOf(a).find((x) => x.id === cur), p = (a.previews || []).find((x) => x.id === cur)
	if (!e && !p) return ''
	const body = e
		? `Follows <code>${esc(e.branch)}</code> on ${esc(e.server)}, at ${esc(e.address || envAddr(a, e.name))}. Its parts, data and variables are its own: nothing you do here touches production.`
		: `Pull request #${p.pr} by ${esc(p.by)}, at pr-${p.pr}-${esc(a.id)}.${esc(S.workspace.domain)}, behind a password. Its data is its own and started empty.`
	return `<div class="sugg" style="margin-top:18px">${ic('branch')}<div class="w"><b>You are looking at ${e ? esc(e.name) : 'preview #' + p.pr}</b><span>${body}</span></div><button class="btn sm" data-act="pickEnv" data-a="${a.id}|production">Back to production</button></div>`
}

// ---------------------------------------------------------------- the tab
function tabEnvs(a) {
	const E = envsOf(a), P = a.previews || []
	const lead = E.length === 1
		? `${esc(a.name)} runs as one copy, production. Add a copy to try changes before visitors see them.`
		: `${plural(E.length, 'copy', 'copies')} of ${esc(a.name)}${P.length ? ' and ' + plural(P.length, 'preview') : ''}. Each has its own parts, data, variables and address.`
	return `<div class="row-flex" style="justify-content:space-between;align-items:flex-end">
			<p class="muted" style="max-width:620px">${lead}</p>
			<button class="btn" data-act="addEnv" data-a="${a.id}" ${S.ui.addEnv === a.id ? 'disabled' : ''}>${ic('copy')}Add a copy</button>
		</div>
		${S.ui.addEnv === a.id ? addEnvPanel(a) : ''}
		<div class="lines" style="margin-top:10px">${E.map((e) => `<div>${envLine(a, e)}${S.ui.promote === a.id + '|' + e.id ? promotePlan(a, e) : ''}</div>`).join('')}</div>
		${previewsSection(a)}`
}

function envLine(a, e) {
	const srv = srvOf(e.server), prod = e.id === 'production', cur = curEnv(a) === e.id
	const commit = envCommit(a, e)
	const same = !prod && commit === prodCommit(a)
	const st = e.waiting ? { tone: 'warn', word: 'Waiting for ' + plural(e.waiting.length, 'secret') } : !e.at && !prod ? { tone: 'mute', word: 'Not deployed yet' } : { tone: 'ok', word: 'Running' }
	const at = prod ? liveDep(a.id)?.at : e.at
	let acts = ''
	if (e.waiting) acts = `<a class="btn sm" href="#/app/${a.id}/variables" data-act="pickEnv" data-a="${a.id}|${e.id}">${ic('key')}Give it ${plural(e.waiting.length, 'value')}</a><button class="btn ghost sm off" data-tip="Waits until its secrets have values">${ic('rocket')}Deploy</button>`
	else if (!prod && !same && e.at) acts = `<button class="btn sm ${S.ui.promote === a.id + '|' + e.id ? 'on' : ''}" data-act="promote" data-a="${a.id}|${e.id}">${ic('arrow')}Promote to production</button>`
	if (!cur) acts += `<button class="btn ghost sm" data-act="pickEnv" data-a="${a.id}|${e.id}">Open</button>`
	if (!prod) acts += `<button class="btn ghost icon sm" data-act="delEnv" data-a="${a.id}|${e.id}" aria-label="Delete ${esc(e.name)}" data-tip="Delete ${esc(e.name)}">${ic('trash')}</button>`
	return `<div class="line envl" style="align-items:flex-start;padding:14px 0">
		<span class="mono-tile sm" style="--h:${a.hue}">${ic(prod ? 'globe' : 'branch')}</span>
		<span style="flex:1;min-width:0">
			<span class="row-flex" style="gap:8px"><b style="font-weight:600">${esc(e.name)}</b>${stateHTML(st)}
				${prod ? `<span class="tag" data-tip="Promoting into it asks once more. It cannot be deleted while the app exists.">${ic('lock', 'sm')}Guarded</span>` : ''}
				${same ? '<span class="tag ok">Same as production</span>' : ''}
				${cur && envsOf(a).length > 1 ? '<span class="tag brand">On this page</span>' : ''}</span>
			<span class="row-flex small muted" style="gap:4px 14px;margin-top:4px">
				<span>${ic('branch', 'sm')} Follows <code>${esc(e.branch)}</code></span>
				<span>${ic('server', 'sm')} ${esc(srv.name)}</span>
				${commit && commit !== '—' ? `<span>${esc(codeParts(a).map((p) => p.name).join(' and '))} at <span class="mono">${esc(commit)}</span></span>` : ''}
				<span>${at ? 'Deployed ' + agoText(at) : 'Nothing runs yet'}</span>
				<span class="num">${fmtMb(envMem(a, e))} held</span>
			</span>
		</span>
		<span class="row-flex envacts" style="gap:6px;justify-content:flex-end">${acts}</span>
	</div>`
}

// ---------------------------------------------------------------- promoting
ACT.promote = (v) => { S.ui.promote = S.ui.promote === v ? null : v; render() }
function promotePlan(a, e) {
	const from = prodCommit(a)
	const waiting = (e.onlyVars || []).filter((x) => !S.ui.varDone[a.id + '|' + x.k])
	const ahead = e.ahead || []
	const web = a.parts.find((p) => p.kind === 'web')
	const rows = a.parts.map((p) => {
		let what
		if (isCompute(p)) what = `<span class="mono">${esc(from)} ${ic('arrow', 'sm')} ${esc(e.commit)}</span><span class="small muted" style="display:block;margin-top:2px">${ahead.map((c) => esc(c[1])).join(' · ')}</span>`
		else if (p.kind === 'db' && p.managed && e.migration) what = `Its release command runs 1 new migration, <code>${esc(e.migration)}</code>, after a snapshot.<span class="small muted" style="display:block;margin-top:2px">Production's data stays production's: nothing comes over from ${esc(e.name)}.</span>`
		else what = `<span class="muted">Unchanged${p.external ? ', off the server' : ''}</span>`
		return `<div class="plan-row"><span class="pn">${ic(partIcon(p), 'sm')}${esc(p.name)}</span><span>${what}</span></div>`
	}).join('')
	const vars = waiting.length
		? waiting.map((x) => `<div class="prob" style="padding:12px 0">${ic('warn', 'warn-t')}<div><p class="t">Only ${esc(e.name)} has <code>${esc(x.k)}</code></p><p class="c">${esc(x.why)} Production would start without it.</p></div>
			<div class="acts"><button class="btn primary sm" data-act="envVarCopy" data-a="${a.id}|${x.k}">Give production ${esc(e.name)}'s value</button><button class="btn ghost sm" data-act="envVarSkip" data-a="${a.id}|${x.k}">It starts fine without it</button></div></div>`).join('')
		: `<p class="small" style="margin-top:6px">${ic('okc', 'ok-t')} Both have the same variable names. Values stay each copy's own.</p>`
	return `<div class="pdetail" style="margin-bottom:14px" aria-label="Promote ${esc(e.name)} to production">
		<div class="pdetail-h">${ic('arrow')}<b>Promote ${esc(e.name)} to production</b><span class="muted small">The build ${esc(e.name)} runs now. Nothing is built again.</span><span class="spacer"></span>
			<button class="btn ghost icon sm" data-act="promote" data-a="${a.id}|${e.id}" aria-label="Close" data-tip="Close">${ic('x')}</button></div>
		<div style="margin-top:12px">${rows}</div>
		<p class="lbl" style="margin-top:16px">Variables</p>${vars}
		<p class="lbl" style="margin-top:14px">What visitors notice</p>
		<p class="small" style="margin-top:4px;max-width:620px">Nothing. The new version takes visitors only once it answers its health check${web && web.copies > 1 ? ', one copy of ' + esc(web.name) + ' at a time' : ''}; the old one is kept for rolling back.</p>
		<div class="row-flex" style="margin-top:16px;gap:12px">
			<button class="btn primary" data-act="promoteGo" data-a="${a.id}|${e.id}" ${waiting.length ? 'disabled' : ''}>${ic('rocket')}Promote to production</button>
			<span class="small muted">${waiting.length ? 'Waits for the variable above.' : 'It asks once more, because it goes into production.'}</span>
		</div>
	</div>`
}
ACT.envVarCopy = (v) => {
	const [aid, k] = v.split('|'), e = envsOf(appOf(aid)).find((x) => (x.onlyVars || []).some((y) => y.k === k)), x = e.onlyVars.find((y) => y.k === k)
	S.ui.varDone[v] = true
	toast(k + ' added to production', x.v + ', the same as ' + e.name + '. It arrives with the promotion.', 'ok', () => { delete S.ui.varDone[v]; render() })
	render()
}
ACT.envVarSkip = (v) => { S.ui.varDone[v] = true; toast('Production starts without ' + v.split('|')[1], 'Noted on the promotion, in Activity.', 'ok', () => { delete S.ui.varDone[v]; render() }); render() }
ACT.promoteGo = (v) => {
	const [aid, eid] = v.split('|'), a = appOf(aid), e = envsOf(a).find((x) => x.id === eid)
	const db = a.parts.find((p) => p.kind === 'db' && p.managed)
	confirmBox({
		title: 'Promote ' + e.name + ' into production?',
		body: esc(a.name) + ' moves from <span class="mono">' + esc(prodCommit(a)) + '</span> to <span class="mono">' + esc(e.commit) + '</span>.' +
			(db && e.migration ? ' A snapshot of ' + esc(db.name) + ' is taken, then 1 migration runs.' : '') +
			' Visitors move once the new version answers; the old one stays, so Roll back on Deployments takes you back in about a minute.' +
			(db && e.migration ? ' A roll back does not undo the migration; the snapshot does.' : ''),
		cta: 'Promote into production',
		run: () => {
			S.ui.promote = null
			const d = startDeploy(a.id, { commit: e.commit, msg: 'Promoted from ' + e.name + ': ' + (e.ahead?.[0]?.[1] || e.commit) })
			d.lines[0] = ['Using the image ' + e.name + ' runs: ' + a.id + ':' + e.commit, 'Nothing is built again']
			d.lines[1] = ['Skipped: built and tested on ' + e.name]
			d.onLive = () => { e.ahead = []; e.onlyVars = []; e.migration = null }
			go('app/' + a.id + '/deployments')
		},
	})
}

// ---------------------------------------------------------------- adding a copy
ACT.addEnv = (aid) => {
	const a = appOf(aid), E = envsOf(a)
	const taken = (n) => E.some((e) => e.name === n)
	const name = ['staging', 'qa', 'test'].find((n) => !taken(n)) || 'copy-' + E.length
	const fits = hosts().filter((h) => roomOn(h) >= Math.ceil(appLimit(a) / 2))
	S.ui.ne = { name, from: E[0].id, branch: name === 'staging' ? 'develop' : name, size: 'half', server: (fits.find((h) => h.id !== a.server) || fits[0] || hosts()[0]).id }
	S.ui.addEnv = aid
	S.ui.promote = null
	render()
	setTimeout(() => $('#ne-name')?.focus(), 30)
}
ACT.neClose = () => { S.ui.addEnv = null; render() }
INPUT.neName = (v) => { S.ui.ne.name = v.toLowerCase().replace(/[^a-z0-9-]/g, '-'); render() }
INPUT.neBranch = (v) => { S.ui.ne.branch = v.trim(); render() }
ACT.neFrom = (v) => { S.ui.ne.from = v; render() }
ACT.neSize = (v) => { S.ui.ne.size = v; render() }
ACT.neServer = (v) => { S.ui.ne.server = v; render() }
function neNeed(a) { const full = envMem(a, envsOf(a).find((e) => e.id === S.ui.ne.from)); return S.ui.ne.size === 'half' ? Math.ceil(full / 2) : full }
function neSecrets(a) { return varsOf(a).filter((v) => v.secret && v.from !== 'stackstead').map((v) => v.k) }

function addEnvPanel(a) {
	const n = S.ui.ne, E = envsOf(a)
	const taken = E.some((e) => e.name === n.name)
	const base = E.find((e) => e.id === n.from)
	const need = neNeed(a), full = envMem(a, base)
	const srv = srvOf(n.server), fits = roomOn(srv) >= need
	const secrets = neSecrets(a)
	const ok = n.name && !taken && n.branch && fits
	const db = a.parts.filter((p) => p.managed).map((p) => p.name.split(' ')[0])
	return `<div class="pdetail" aria-label="Add a copy of ${esc(a.name)}">
		<div class="pdetail-h">${ic('copy')}<b>Add a copy of ${esc(a.name)}</b><span class="spacer"></span><button class="btn ghost icon sm" data-act="neClose" aria-label="Close" data-tip="Close">${ic('x')}</button></div>
		<div class="ne-grid">
			<label><p class="lbl">Name</p><input id="ne-name" class="input mono ${taken ? 'need' : ''}" value="${esc(n.name)}" data-in="neName" aria-label="Name" style="margin-top:6px">
				<span class="small ${taken ? 'warn-t' : 'muted'}" style="display:block;margin-top:5px">${taken ? 'There is already a copy called ' + esc(n.name) + '.' : 'Its address: ' + esc(envAddr(a, n.name || '…'))}</span></label>
			<label><p class="lbl">Follows the branch</p><input id="ne-branch" class="input mono" value="${esc(n.branch)}" data-in="neBranch" aria-label="Branch" style="margin-top:6px">
				<span class="small muted" style="display:block;margin-top:5px">Pushes to <code>${esc(n.branch || '…')}</code> deploy it.</span></label>
			<div><p class="lbl">Copy</p><div style="margin-top:6px">${segHTML('neFrom', E.map((e) => [e.id, e.name]), n.from, 'sm')}</div>
				<span class="small muted" style="display:block;margin-top:5px">Its parts, settings and variable names.</span></div>
			<div><p class="lbl">Size</p><div style="margin-top:6px">${segHTML('neSize', [['half', 'Half, ' + fmtMb(Math.ceil(full / 2))], ['same', 'The same, ' + fmtMb(full)]], n.size, 'sm')}</div>
				<span class="small muted" style="display:block;margin-top:5px">Memory for each part, halved or as ${esc(base.name)} has it.</span></div>
			<div class="full"><p class="lbl">Runs on</p><div class="row-flex" style="gap:8px;margin-top:6px">${hosts().map((h) => {
				const room = roomOn(h), f = room >= need
				return `<button class="srvpick ${h.id === n.server ? 'on' : ''} ${f ? '' : 'no'}" data-act="neServer" data-a="${h.id}" aria-pressed="${h.id === n.server}"><b style="font-weight:500">${ic('server', 'sm')} ${esc(h.name)}</b><span class="small ${f ? 'muted' : 'warn-t'}">${f ? fmtMb(Math.max(0, room)) + ' free, fits' : 'Needs ' + fmtMb(need) + ', has ' + fmtMb(Math.max(0, room))}</span></button>`
			}).join('')}</div></div>
		</div>
		<p class="lbl" style="margin-top:18px">Not copied</p>
		<div class="lines" style="margin-top:2px">
			<div class="line" style="min-height:44px">${ic('key', 'muted')}<span><b style="font-weight:500">Secret values.</b> <span class="muted">${secrets.length ? 'The names come over empty: ' + secrets.slice(0, 2).map((k) => '<code>' + esc(k) + '</code>').join(', ') + (secrets.length > 2 ? ' and ' + (secrets.length - 2) + ' more' : '') + '. It deploys once they have values.' : 'It has none of its own; the ones Stackstead makes are made new.'}</span></span></div>
			<div class="line" style="min-height:44px">${ic('database', 'muted')}<span><b style="font-weight:500">Data.</b> <span class="muted">${db.length ? db.join(' and ') + ' start new and empty. Bring data in later from a backup, on the database part.' : 'It keeps none on the server.'}</span></span></div>
			<div class="line" style="min-height:44px">${ic('globe', 'muted')}<span><b style="font-weight:500">Addresses.</b> <span class="muted">It gets ${esc(envAddr(a, n.name || '…'))}. Your own domains stay with production.</span></span></div>
		</div>
		<div class="row-flex" style="margin-top:16px;gap:12px">
			<button class="btn primary" data-act="neMake" data-a="${a.id}" ${ok ? '' : 'disabled'}>Make the copy</button>
			<span class="small muted">${!fits ? 'Choose a server it fits on, or the smaller size.' : 'Nothing runs until its first deploy.'}</span>
		</div>
	</div>`
}
ACT.neMake = (aid) => {
	const a = appOf(aid), n = S.ui.ne, secrets = neSecrets(a)
	const e = { id: n.name, name: n.name, branch: n.branch, server: n.server, memMb: neNeed(a), address: envAddr(a, n.name), at: null, commit: null, waiting: secrets.length ? secrets : null }
	a.envs.push(e)
	S.ui.addEnv = null
	log(S.me.name, 'made a copy of', a.name, n.name + ', from ' + n.from + ', on ' + n.server)
	toast(n.name + ' is made', secrets.length ? 'Give it its ' + plural(secrets.length, 'secret value') + ', then it deploys.' : 'Deploy it when you are ready.', 'ok', () => { a.envs = a.envs.filter((x) => x !== e); render() })
	render()
}
ACT.delEnv = (v) => {
	const [aid, eid] = v.split('|'), a = appOf(aid), e = envsOf(a).find((x) => x.id === eid)
	confirmBox({
		title: 'Delete ' + e.name + '?', tone: 'bad', cta: 'Delete ' + e.name,
		body: 'Its parts stop and its address goes. Its data is kept for 7 days, then removed. Production is not touched.',
		run: () => { a.envs = a.envs.filter((x) => x !== e); if (curEnv(a) === eid) S.ui.env[aid] = 'production'; log(S.me.name, 'deleted the copy', a.name + ' ' + e.name, 'data kept 7 days'); toast(e.name + ' deleted', 'Its data is kept until ' + new Date(Date.now() + 7 * DAY).toLocaleDateString([], { day: 'numeric', month: 'short' }) + '.'); render() },
	})
}

// ---------------------------------------------------------------- previews
const pvOn = (a) => !!(a.set && a.set['pv.on'])
;(function previewSettings() {
	const when = pvOn
	const sec = { id: 'previews', name: 'Previews', icon: 'branch', lines: [
		{ k: 'pv.on', label: 'A preview for each pull request', type: 'switch', apply: 'now', tip: 'Each pull request gets its own copy at its own address, kept up to date as it changes. The pull request gets one comment with its address and state.' },
		{ k: 'pv.from', label: 'Copied from', type: 'pick', apply: 'now', when, def: (a) => (envsOf(a)[1] || envsOf(a)[0]).id, opts: (a) => envsOf(a).map((e) => [e.id, e.name]), tip: 'Its parts, settings and variable names come from this copy.' },
		{ k: 'pv.parts', label: 'Which parts', type: 'pick', apply: 'now', when, def: 'all', opts: () => [['all', 'Every part'], ['code', 'Only its code']], tip: 'Every part: its databases start new and empty, never a copy of production. Only its code: it uses the copied-from databases, so a migration in the pull request changes them.' },
		{ k: 'pv.sleep', label: 'Sleep when nobody visits for', type: 'pick', apply: 'now', when, def: 30, opts: () => [[0, 'Never'], [30, '30 min'], [120, '2 h']], tip: 'An asleep preview frees its memory and wakes on the next visit, in about 10 seconds.' },
		{ k: 'pv.end', label: 'Delete it', type: 'pick', apply: 'now', when, def: 'close', opts: () => [['close', 'When the pull request closes'], ['3d', '3 days after it closes']], tip: 'Its parts, data and address go. Nothing of production is touched.' },
		{ k: 'pv.lock', label: 'Password on every preview', type: 'switch', apply: 'now', when, def: true, tip: 'Visitors see a password prompt first. Previews are never shown to search engines either way.' },
		{ k: 'pv.max', label: 'At most at once', type: 'number', apply: 'now', when, def: 3, min: 1, max: 6, tip: 'A pull request over the limit waits, and its comment says so and why.' },
		{ k: 'pv.forks', label: 'From a fork', type: 'pick', apply: 'now', when, def: 'ask', opts: () => [['ask', 'Ask an owner or admin first'], ['never', 'Never']], tip: "A fork's code can read its preview's variables, so it waits until someone has looked." },
		{ k: 'pv.secrets', label: "Production's secret values", type: 'info', when, value: 'Never reach a preview', tip: 'Previews get the values you set for previews on Variables, or none.' },
	] }
	const at = SETTINGS.app.findIndex((s) => s.id === 'addresses')
	SETTINGS.app.splice(at + 1, 0, sec)
})()

function previewsSection(a) {
	const sec = SETTINGS.app.find((s) => s.id === 'previews')
	const P = a.previews || [], f = a.forkWait
	const on = pvOn(a)
	const per = P[0]?.memMb || Math.ceil(appLimit(a) / 3)
	const srv = srvOf(P[0]?.server || a.server)
	const told = `What the pull request is told, in one comment kept up to date: its address, its state (building, ready, failed with the reason, waiting for room) and a link to the log.`
	return `<section class="sec"><div class="sec-h"><h2 class="h2">Previews ${hint(told)}</h2>${on ? `<span class="small muted">Room on ${esc(srv.name)} for ${Math.max(0, Math.floor(roomOn(srv) / per))} more at ${fmtMb(per)} each</span>` : ''}</div>
		${on && f ? `<div class="prob" style="padding-top:6px">${ic('warn', 'warn-t')}<div style="min-width:0"><p class="t">#${f.pr} from a fork waits for you</p>
				<p class="c">“${esc(f.title)}” by ${esc(f.by)}, from ${esc(f.fork)}, ${plural(f.files, 'file')} changed, ${agoText(f.at)}. Allowing it builds and runs their code on ${esc(srv.name)} as a preview, behind its password, with no production secrets.</p></div>
			<div class="acts"><button class="btn primary sm" data-act="forkAllow" data-a="${a.id}">Allow this once</button><button class="btn ghost sm" data-act="forkDecline" data-a="${a.id}">Decline</button><button class="btn ghost sm" data-act="openSite" data-a="github.com/${esc(a.repo)}/pull/${f.pr}/files">${ic('external', 'sm')}See the changes</button></div></div>` : ''}
		${on && P.length ? `<div class="lines" style="margin-bottom:8px">${P.map((p) => {
			const st = p.state === 'asleep' ? { tone: 'mute', word: 'Asleep' } : p.state === 'building' ? { tone: 'live', word: 'Building' } : { tone: 'ok', word: 'Running' }
			return `<div class="line envl" style="align-items:flex-start;padding:12px 0">
				<span class="mono-tile sm" style="--h:${a.hue}">${ic('branch')}</span>
				<span style="flex:1;min-width:0"><span class="row-flex" style="gap:8px"><b style="font-weight:500">#${p.pr} ${esc(p.title)}</b>${stateHTML(st)}</span>
					<span class="row-flex small muted" style="gap:4px 14px;margin-top:3px"><span>${esc(p.by)}</span><span class="mono">pr-${p.pr}-${esc(a.id)}.${esc(S.workspace.domain)}</span><span class="mono">${esc(p.commit)}</span><span>Opened ${agoText(p.at)}</span>
					<span class="num">${p.state === 'asleep' ? '0 MB now, ' + fmtMb(p.memMb) + ' awake' : fmtMb(p.memMb)}</span></span></span>
				<span class="row-flex envacts" style="gap:6px"><button class="btn ghost sm" data-act="pickEnv" data-a="${a.id}|${p.id}">Open</button><button class="btn ghost icon sm" data-act="pvDel" data-a="${a.id}|${p.id}" aria-label="Delete preview #${p.pr}" data-tip="Delete this preview">${ic('trash')}</button></span>
			</div>`
		}).join('')}</div>` : ''}
		<div>${sLines('app', a, sec).map((l) => sLine('app', a, sec, l)).join('')}</div>
		${on ? '' : `<p class="small muted" style="margin-top:8px">Off: pull requests deploy nothing.</p>`}
	</section>`
}
ACT.forkAllow = (aid) => {
	const a = appOf(aid), f = a.forkWait
	a.forkWait = null
	const p = { id: 'pr-' + f.pr, pr: f.pr, title: f.title, by: f.by, commit: 'e40b9d1', at: f.at, state: 'building', memMb: 640, server: a.previews[0]?.server || a.server }
	a.previews.unshift(p)
	log(S.me.name, 'allowed a preview of', a.name, '#' + f.pr + ' from ' + f.fork)
	toast('Building #' + f.pr, 'This once only. Its next push from the fork waits for you again.')
	setTimeout(() => { p.state = 'running'; render() }, 3500)
	render()
}
ACT.forkDecline = (aid) => {
	const a = appOf(aid), f = a.forkWait
	a.forkWait = null
	toast('#' + f.pr + ' declined', 'The pull request is told an owner declined a preview. Its code never ran.', 'ok', () => { a.forkWait = f; render() })
	render()
}
ACT.pvDel = (v) => {
	const [aid, pid] = v.split('|'), a = appOf(aid), p = a.previews.find((x) => x.id === pid)
	a.previews = a.previews.filter((x) => x !== p)
	if (curEnv(a) === pid) S.ui.env[aid] = 'production'
	toast('Preview #' + p.pr + ' deleted', 'Its parts and data are gone. The pull request is told; a new push makes a new one.', 'ok', () => { a.previews.push(p); render() })
	render()
}
