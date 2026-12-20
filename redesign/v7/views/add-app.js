// Add an app: one page, not a wizard. Pick a repository; Stackstead reads it and
// fills in the rest the Stackstead way: the parts, what was left out and why
// (and where each of its jobs goes now), the server it fits, its address, the
// variables. One Deploy, which streams on the same page, then "Open it".

function resetAdd() {
	S.add = { q: '', repo: null, shown: 0, reading: false, server: null, from: null, keep: {}, managed: {}, mem: {}, vals: {}, addr: 'stackstead', own: '', auto: true, gate: true, where: 'github', backup: null, showAll: false, phase: 'pick', dep: null, code: 'gh', img: '', yaml: '', srcName: '', mounts: {} }
}
resetAdd()
INPUT.addQ = (v) => { S.add.q = v; render() }
INPUT.addVal = (v, el) => { S.add.vals[el.dataset.k] = v; drawSummary() }
INPUT.addOwn = (v) => { S.add.own = v; drawSummary() }

function chosenRead() { return S.add.repo ? READS[S.add.repo] : null }
function addParts() {
	const rd = chosenRead()
	if (!rd) return []
	const out = rd.parts.map((p) => ({ ...p, mem: S.add.mem[p.id] || p.mem }))
	for (const lo of rd.leftOut) if (S.add.keep[lo.id]) out.push({ id: lo.id, name: lo.name, kind: 'proxy', line: 'Kept anyway: an exception', mem: lo.mem, kept: true })
	return out
}
const addTotal = () => sum(addParts(), (p) => p.mem)
// What a new part books until it has run a day (#1619): half its ceiling, at least 128 MB, at most its ceiling.
const bookOf = (p) => Math.min(p.mem, Math.max(Math.floor(p.mem / 2), 128))
const addBooked = () => sum(addParts(), bookOf)
function bestServer() {
	const need = addBooked()
	const fits = hosts().filter((h) => freeMb(h) >= need)
	if (!fits.length) return null
	return fits.find((h) => h.id === 'test-01' && need <= 512) || fits.sort((x, y) => freeMb(y) - freeMb(x))[0]
}
ACT.pickRepo = (id) => {
	const r = S.repos.find((x) => x.id === id)
	if (r.added) { go('app/' + r.added); return }
	S.add.repo = id; S.add.shown = 0; S.add.phase = 'reading'; S.add.keep = {}; S.add.mem = {}; S.add.vals = {}; S.add.showAll = false
	render()
	const step = () => {
		if (S.add.repo !== id || S.add.phase !== 'reading') return
		S.add.shown++
		if (S.add.shown >= READS[id].found.length) {
			S.add.phase = 'ready'
			const fit = bestServer()
			S.add.server = S.add.from && freeMb(srvOf(S.add.from)) >= addBooked() ? S.add.from : fit ? fit.id : null
			S.add.backup = READS[id].data
			render()
			setTimeout(() => $('#add-proposal')?.scrollIntoView({ behavior: 'smooth', block: 'start' }), 60)
			return
		}
		render()
		setTimeout(step, 420)
	}
	setTimeout(step, 420)
}
ACT.addAnother = () => { resetAdd(); render({ top: true }) }
ACT.addKeep = (id) => { S.add.keep[id] = !S.add.keep[id]; const best = bestServer(); if (S.add.server && freeMb(srvOf(S.add.server)) < addBooked()) S.add.server = best ? best.id : null; render() }
ACT.addServer = (id) => { if (freeMb(srvOf(id)) < addBooked()) return; S.add.server = id; render() }
ACT.addAddr = (v) => { S.add.addr = v; render() }
ACT.addMem = (v) => { const [pid, mb] = v.split(':'); S.add.mem[pid] = +mb; render() }
ACT.addFlag = (k) => { S.add[k] = !S.add[k]; render() }
ACT.addSetUp = (m) => toast(m, 'In the full build', 'brand')
ACT.addWhere = (v) => { S.add.where = v; render() }
ACT.addShowAll = () => { S.add.showAll = !S.add.showAll; render() }
ACT.addFocusNeed = () => { const el = $$('[data-in="addVal"]').find((x) => !x.value.trim()); if (el) { el.focus(); el.scrollIntoView({ block: 'center', behavior: 'smooth' }) } }

function nameOf() { if (window.SOURCES && SOURCES[S.add.repo]) return S.add.srcName.trim() || SOURCES[S.add.repo].name; const r = S.repos.find((x) => x.id === S.add.repo); return r ? r.name : '' }
function missing() { const rd = chosenRead(); return rd ? rd.vars.filter((v) => v.to === 'need' && !(S.add.vals[v.k] || '').trim()) : [] }

function drawSummary() {
	const el = $('#add-sum')
	if (el) el.innerHTML = summaryHTML()
}
function summaryHTML() {
	const rd = chosenRead(), name = nameOf(), parts = addParts(), srv = S.add.server ? srvOf(S.add.server) : null
	const miss = missing()
	const managed = parts.filter((p) => p.managed).length
	const mountsLeft = (rd.mounts || []).filter(([f]) => !(S.add.mounts[f] || '').trim())
	const todos = rd.leftOut.filter((lo) => lo.todo && !S.add.keep[lo.id]).length
	const exc = rd.leftOut.filter((lo) => S.add.keep[lo.id]).length
	const addr = S.add.addr === 'stackstead' ? S.add.repo + '.' + S.workspace.domain : S.add.addr === 'own' ? S.add.own || 'your domain' : 'None'
	const rows = [
		['Parts', parts.length + (managed ? ', ' + managed + ' run by Stackstead' : '') + (rd.leftOut.length && !exc ? ', ' + rd.leftOut.map((l) => l.name).join(', ') + ' left out' : '')],
		['Server', srv ? srv.name + ' · ' + fmtMb(freeMb(srv) - addBooked()) + ' left after' : 'None fits'],
		['Memory', fmtMb(addTotal()) + ' limits · sets aside about ' + fmtMb(addBooked())],
		['Address', addr],
		['Variables', miss.length ? miss.length + ' still need you' : 'All set'],
		...(rd.mounts ? [['Files', mountsLeft.length ? mountsLeft.length + ' still to paste' : 'All pasted']] : []),
	]
	if (todos) rows.push(['To do', plural(todos, 'item') + ' for ' + name])
	if (exc) rows.push(['Exceptions', String(exc)])
	const ready = !miss.length && !mountsLeft.length && srv && !(S.add.addr === 'own' && !S.add.own.trim())
	return `<h2 class="h2">Summary</h2>
		<div style="margin-top:6px">${rows.map(([k, v]) => `<div class="kv" style="border-top:1px solid var(--line)"><span>${k}</span><span>${esc(v)}</span></div>`).join('')}</div>
		${ready ? `<button class="btn primary go-btn" data-act="addDeploy">${ic('rocket')}${S.add.where === 'github' ? 'Add' : 'Deploy'} ${esc(name)}</button><p class="small muted" style="text-align:center;margin-top:8px">Everything else is ready.</p>`
			: `<button class="btn go-btn" data-act="addFocusNeed">${!srv ? 'No server has room' : mountsLeft.length ? esc(mountsLeft[0][0].split('/').pop()) + ' still needs pasting' : miss.length ? esc(miss[0].k) + ' still needs a value' : 'Type your domain'}</button><p class="small muted" style="text-align:center;margin-top:8px">${!srv ? 'Add a server, or leave out a part.' : 'Everything else is ready.'}</p>`}`
}

function memSeg(p, srv) {
	const free = srv ? freeMb(srv) + p.mem - 0 : 99999
	const room = srv ? freeMb(srv) - (addBooked() - bookOf(p)) : 99999
	const opts = [128, 256, 384, 512, 768, 1024].filter((m) => m <= room || m === p.mem)
	return segHTML('addMem', opts.map((m) => [p.id + ':' + m, fmtMb(m)]), p.id + ':' + p.mem, 'sm')
}

VIEWS.new = (r) => (r.id === 'server' ? VIEWS.joinServer() : addAppView())
function addAppView() {
	const A = S.add, rd = chosenRead(), name = nameOf()
	if (A.phase === 'made') return addMadeView()
	if (A.phase === 'deploying' || A.phase === 'live') return addDeployView()
	const q = A.q.trim().toLowerCase()
	const repos = S.repos.filter((r) => !q || (r.name + ' ' + r.full).toLowerCase().includes(q)).sort((x, y) => !!x.added - !!y.added || y.pushed - x.pushed)
	const fromSrv = A.from ? srvOf(A.from) : null

	const pick = isSrc() ? sourcePickHTML() : `<section>
		<h2 class="h2">Where its code is</h2>
		<div style="margin-top:10px">${srcSeg()}</div>
		${A.repo ? `<div class="line" style="margin-top:12px;border-radius:12px;background:var(--fill);padding:10px 14px">${ic('github')}<span style="flex:1;min-width:0"><b>${esc(name)}</b> <span class="mono small muted">${esc(S.repos.find((x) => x.id === A.repo).full)}, main</span></span><button class="ulink small" data-act="addAnother">Choose another</button></div>`
			: `<label class="searchbox" style="margin-top:14px;display:block;max-width:420px">${ic('search', 'sm')}<input id="addq" class="input" placeholder="Type to find a repository (try hap)" value="${esc(A.q)}" data-in="addQ" autocomplete="off"></label>
			<div class="lines repo-list">${repos.map((r) => `<a class="line repo" href="#/new/app" data-act="pickRepo" data-a="${r.id}">${ic('github', 'muted')}<span style="flex:1;min-width:0"><b>${esc(r.name)}</b> <span class="mono small muted">${esc(r.full)}</span><span class="small muted" style="display:block">${r.added ? 'Already here' : esc(r.what)}</span></span>${r.added ? `<span class="tag ok">Added</span>` : `<span class="small muted hide-s">pushed ${agoText(r.pushed)}</span>`}${ic('right', 'muted')}</a>`).join('') || '<p class="empty">No repository called that. <button class="link" data-act="openSite" data-a="github.com/apps/stackstead">Share more on GitHub</button></p>'}</div>`}
	</section>`

	if (!rd) return `<header><h1 class="h1">Add an app</h1><p class="lead">Say where its code is. Stackstead reads it and fills in the rest; you change only what you want different.</p>${fromSrv ? `<p class="small" style="margin-top:8px">${ic('server', 'sm brand-t')} For <b>${esc(fromSrv.name)}</b>: ${fromSrv.vcpu} vCPU, ${fmtMb(fromSrv.ramMb)}, ${fmtMb(freeMb(fromSrv))} free.</p>` : ''}</header><div style="margin-top:28px;max-width:760px">${pick}</div>`

	const found = `<section class="sec" style="margin-top:30px"><h2 class="h2">${A.phase === 'reading' ? ic('spin', 'spin brand-t') + 'Reading ' + esc(name) : 'Read just now'}</h2>
		<div class="found">${rd.found.slice(0, A.phase === 'reading' ? A.shown : 99).map(([t]) => `<div>${ic('check')}<span>${t}</span></div>`).join('')}</div></section>`
	if (A.phase === 'reading') return `<header><h1 class="h1">Add an app</h1><p class="lead">Reading the repository.</p></header><div style="margin-top:28px;max-width:760px">${pick}${found}</div>`

	const srv = A.server ? srvOf(A.server) : null
	const parts = addParts()
	const counts = {}
	for (const v of rd.vars) counts[v.to] = (counts[v.to] || 0) + 1
	const toWord = { need: 'need you', set: 'set by Stackstead', default: 'keep their defaults', empty: 'left empty', out: 'left out' }
	const goesIcon = { proxy: ['shield', 'ok-t', "Stackstead's proxy"], address: ['globe', 'ok-t', 'Its address'], todo: ['list', 'brand-t', 'Its To do'], none: ['check', 'muted', 'Not needed'], stackstead: ['shield', 'ok-t', 'Stackstead'] }
	const fitTxt = (h) => { const need = addBooked(), free = freeMb(h); return free >= need ? (V9 ? `<span class="ok-t">Fits.</span> It should use about ${fmtMb(need)}, like your other sites of its kind; ${fmtMb(free - need)} room left after` : `<span class="ok-t">Fits.</span> ${fmtMb(free - need)} left after`) : `<span class="warn-t">Does not fit: ${esc(name)} needs about ${fmtMb(need)}${V9 ? '' : ' set aside'}.</span>` }

	return `<header><h1 class="h1">Add ${esc(name)}</h1><p class="lead">What Stackstead found, and what it would do the Stackstead way. Everything is chosen; change a line only if it is wrong.</p></header>
	<div class="a-grid" style="margin-top:28px">
		<div style="min-width:0">
			${pick}${found}
			<div id="add-proposal">
			<section class="sec"><h2 class="h2">What it is <span class="sub num">${parts.length} ${parts.length === 1 ? 'part' : 'parts'}</span></h2>
				${parts.map((p) => `<div class="a-part"><span class="pi">${ic(partIcon({ kind: p.kind }))}</span>
					<div style="flex:1;min-width:0"><p><b>${esc(p.name)}</b> ${p.public ? '<span class="tag">Public</span>' : p.managed ? '<span class="tag ok">Run by Stackstead</span>' : p.kept ? '<span class="tag warn">Exception</span>' : '<span class="tag">Private</span>'}</p><p class="small muted" style="margin-top:2px">${p.line}</p>
						<div class="row-flex small" style="margin-top:8px;gap:8px"><span class="muted">Memory</span>${memSeg(p, srv)}${p.mem === (rd.parts.find((x) => x.id === p.id) || {}).mem ? '<span class="tag brand" style="height:18px">suggested</span>' : ''}</div><p class="small muted" style="margin-top:4px">${V9 ? `Expected to use about ${fmtMb(bookOf(p))}; it can grow to ${fmtMb(p.mem)} while the server has memory spare. After a few days Stackstead sizes it from what it really uses, without a restart.` : `Set aside on the server: about ${fmtMb(bookOf(p))}. Stackstead keeps this much of the server's memory free for it, so other apps can't take it. Until it has run for a day, that's half of its ${fmtMb(p.mem)} limit; then it follows what it really uses.`}</p></div></div>`).join('')}
			</section>

			${mountsHTML(rd)}

			${rd.leftOut.length ? `<section class="sec"><h2 class="h2">Left out, the Stackstead way ${hint('A part whose only job Stackstead already does, once, for every app, is left out. Each thing it did is shown with where it goes now. Keeping it is allowed; it is then an exception, marked on the app and counted on Home.')}</h2>
				${rd.leftOut.map((lo) => `<div class="a-part" style="border-top:0;padding-bottom:4px"><span class="pi" style="background:var(--warn-soft);color:var(--warn)">${ic('ban')}</span>
					<div style="flex:1;min-width:0"><div class="row-flex" style="justify-content:space-between"><p><b>${esc(lo.name)}</b> <span class="muted">${S.add.keep[lo.id] ? 'kept anyway, as an exception' : 'left out'}</span></p><span class="row-flex small" style="gap:8px">Keep it anyway ${sw(S.add.keep[lo.id], 'addKeep', lo.id, 'Keep ' + lo.name + ' anyway')}</span></div>
						<p class="small muted">${esc(lo.why)}</p>
						${S.add.keep[lo.id] ? '' : `<div class="out-box">${lo.lines.map(([cfg, job, to, where]) => { const g = goesIcon[to]; return `<div class="out-row"><span><code>${esc(cfg)}</code><span class="small muted" style="display:block;margin-top:2px">${esc(job)}</span></span>${ic('arrow', 'muted')}<span class="row-flex" style="gap:7px;flex-wrap:nowrap">${ic(g[0], 'sm ' + g[1])}<span>${esc(where)}</span></span></div>` }).join('')}</div>`}
					</div></div>`).join('')}
			</section>` : ''}

			<section class="sec"><h2 class="h2">Where it runs</h2>
				${fromSrv && freeMb(fromSrv) < addBooked() ? `<p class="small warn-t" style="margin-top:6px">${esc(fromSrv.name)} was chosen from Home, but ${esc(name)} needs about ${fmtMb(addBooked())} set aside and it has ${fmtMb(freeMb(fromSrv))} free. ${srv ? esc(srv.name) + ' is chosen instead.' : ''}</p>` : ''}
				<div class="srv-pick">${hosts().map((h) => { const fits = freeMb(h) >= addBooked(); return `<button class="srv ${S.add.server === h.id ? 'on' : ''} ${fits ? '' : 'no'}" data-act="addServer" data-a="${h.id}" ${fits ? '' : 'aria-disabled="true"'}><b>${h.name}</b><span class="small muted" style="display:block">${h.vcpu} vCPU, ${fmtMb(h.ramMb)}, ${fmtMb(freeMb(h))} ${V9 ? 'room, by real use' : 'free'}</span><span class="small" style="display:block;margin-top:4px">${fitTxt(h)}</span></button>` }).join('')}</div>
				${srv && srv.vcpu === 1 && !isSrc() ? `<p class="small muted" style="margin-top:8px">${esc(srv.name)} has one CPU, so ${esc(name)} is built on apps-01 and only runs here. No CPU limit is offered.</p>` : ''}
			</section>

			<section class="sec"><h2 class="h2">Its address</h2>
				<div style="margin-top:10px">${segHTML('addAddr', [['stackstead', 'A Stackstead address'], ['own', 'My own domain'], ['none', 'None, keep it private']], S.add.addr, 'sm')}</div>
				${S.add.addr === 'stackstead' ? `<p class="row-flex" style="margin-top:12px;gap:8px">${ic('lock', 'ok-t')}<span class="mono">https://${esc(S.add.repo)}.${esc(S.workspace.domain)}</span><span class="muted small">ready the moment it is live, with HTTPS</span></p>`
					: S.add.addr === 'own' ? `<div style="margin-top:12px;max-width:460px"><input id="addown" class="input" placeholder="app.example.com" value="${esc(S.add.own)}" data-in="addOwn"><p class="small muted" style="margin-top:6px">After Deploy you get the one DNS record to add; the certificate follows by itself.</p></div>`
					: `<p class="small muted" style="margin-top:12px">No address: it is reached only by its own parts.</p>`}
				${rd.leftOut.some((lo) => lo.lines.some((l) => l[2] === 'address')) && !Object.values(S.add.keep).some(Boolean) ? `<p class="small" style="margin-top:8px">${ic('check', 'sm ok-t')} Uploads up to 40 MB on this address, as nginx allowed.</p>` : ''}
			</section>

			<section class="sec"><h2 class="h2">What it needs <span class="sub">${isSrc() ? (rd.vars.length ? rd.vars.length + ' variables in the file' : 'none') : rd.vars.length + ' variables in .env.example'}</span></h2>
				<p class="small" style="margin-top:6px;display:flex;flex-wrap:wrap;gap:4px 16px">${Object.entries(counts).map(([k, n]) => `<span><b class="${k === 'need' ? 'warn-t' : ''}">${n}</b> ${toWord[k]}</span>`).join('')}</p>
				<div class="vgroup">${rd.vars.filter((v) => v.to === 'need').map((v) => `<div class="vrow"><div><span class="mono" style="font-weight:500">${esc(v.k)}</span><span class="tiny muted" style="display:block">${esc(v.note)}</span></div><input class="input mono ${(S.add.vals[v.k] || '').trim() ? '' : 'need'}" id="v-${v.k}" data-in="addVal" data-k="${v.k}" value="${esc(S.add.vals[v.k] || '')}" placeholder="Paste it here" autocomplete="off"></div>`).join('')}</div>
				${S.add.showAll ? `<div class="vgroup">${rd.vars.filter((v) => v.to !== 'need').map((v) => `<div class="vrow"><span class="mono small">${esc(v.k)}</span><span class="small"><span class="tag ${v.to === 'set' ? 'ok' : v.to === 'out' ? 'warn' : ''}">${toWord[v.to]}</span> <span class="muted">${esc(v.note)}</span></span></div>`).join('')}</div>` : ''}
				<p style="margin-top:10px"><button class="ulink small" data-act="addShowAll">${S.add.showAll ? 'Show only what needs you' : 'Show all ' + rd.vars.length}</button></p>
			</section>

			${isSrc() ? '' : `<section class="sec"><h2 class="h2">Where it builds <span class="sub">Settings, Code &amp; build changes it later.</span></h2>
				<div class="where-pick" role="radiogroup" aria-label="Where it builds" style="display:grid;gap:8px;margin-top:12px">${[['github', 'On GitHub', 'GitHub builds it and your server only runs it. No building on the server.'], ['server', 'On this server', 'Stackstead builds it here on every push.']].map(([v, t, n]) => `<label style="display:flex;gap:10px;align-items:flex-start;cursor:pointer"><input type="radio" name="build-where" aria-label="${t}" ${S.add.where === v ? 'checked' : ''} data-act="addWhere" data-a="${v}" style="margin-top:4px"><span><b style="font-weight:500">${t}</b><span class="small muted" style="display:block">${n}</span></span></label>`).join('')}</div>
			</section>`}

			<section class="sec"><h2 class="h2">Decided for you</h2>
				<div style="margin-top:4px">
					<div class="sline" style="border-top:0"><div class="sl">${S.add.code === 'image' ? '<span>Deploys a new 1.x version when the image gets one</span><span class="sh">Stackstead watches the registry for <code>:1</code>. Off means it changes only when you press Deploy.</span>' : S.add.code === 'compose' ? '<span>Watches its images for new versions</span><span class="sh">It says when one is out; you deploy it. Changes to the file come in with Import a Compose file again.</span>' : '<span>Deploys again on every push to <code>main</code></span><span class="sh">Off means it changes only when you press Deploy.</span>'}</div>${sw(S.add.auto, 'addFlag', 'auto')}</div>
					<div class="sline"><div class="sl"><span>Goes live only once it answers</span><span class="sh">The version before keeps serving until the new one does.</span></div>${sw(S.add.gate, 'addFlag', 'gate')}</div>
					<div class="sline"><div class="sl"><span>${rd.data ? 'Backed up every night at ' + S.backups.at : 'No backup'}</span><span class="sh">${rd.data ? 'Its databases and folders, kept 14 nights in R2.' : esc(name) + ' keeps no data on the server.'}</span></div>${sw(S.add.backup, 'addFlag', 'backup')}</div>
				</div>
			</section>
			</div>
		</div>
		<aside class="a-sum" id="add-sum">${summaryHTML()}</aside>
	</div>`
}
ACT.codeFrom = (v) => { if (v === 'dokploy') return go('moves'); if (v !== 'gh') toast('Drawn later', 'An image and a Compose file use the same page after the first step.', 'brand') }

// ---------------------------------------------------------------- deploying, on the same page
ACT.addDeploy = () => {
	const rd = chosenRead(), name = nameOf(), srv = srvOf(S.add.server)
	// On GitHub nothing is deployed yet: its parts have no image until the workflow has run.
	if (S.add.where === 'github') { S.add.phase = 'made'; render(); return }
	const steps = [
		[isSrc() ? 'Pull the ' + (rd.parts.length > 1 ? 'images' : 'image') : 'Build the image' + (rd.parts[0].line.includes('app/Dockerfile') ? ' from app/Dockerfile' : ''), isSrc() ? (S.add.repo === 'plausible' ? ['Pulled ghcr.io/plausible/community-edition:v3.0.1 (sha256:9c1e…)', 'Pulled clickhouse/clickhouse-server:24.12-alpine (sha256:41ab…)', 'Wrote the 3 pasted files into its config volume'] : ['Pulled louislam/uptime-kuma:1 (1.23.16, sha256:7d4f…)', 'Kept the digest: this exact image runs until a new one is deployed']) : ['#1 load build definition from ' + (rd.parts[0].line.includes('app/') ? 'app/Dockerfile' : 'Dockerfile'), '#4 FROM node:22-alpine', '#7 RUN npm ci --omit=dev', 'added 68 packages in 4s', '#9 exporting to image done']],
	]
	for (const p of rd.parts.filter((p) => p.managed)) steps.push(['Create ' + p.name, [p.name + ' started on ' + srv.name, 'Its URL is set on ' + name]])
	steps.push(['Start ' + name, ['Started ' + S.add.repo + '-' + rd.parts[0].id + '-1 on ' + srv.name, 'Listening on port ' + (rd.port ? rd.port : S.add.repo === 'imagepressor' ? 8080 : 3000)]])
	steps.push(['Wait until it answers', ['GET /healthz 200 in 8 ms', 'Healthy 3 times in a row']])
	if (S.add.addr !== 'none') steps.push(['Give it its address and HTTPS', ['Certificate issued for ' + (S.add.addr === 'own' ? S.add.own : S.add.repo + '.' + S.workspace.domain), 'Visitors can reach it']])
	S.add.phase = 'deploying'
	S.add.dep = { steps, step: 0, shown: 0, log: [], at: Date.now(), stepAt: [Date.now()] }
	render({ top: true })
	const run = () => {
		const D = S.add.dep
		if (!D || S.add.phase !== 'deploying') return
		const cur = D.steps[D.step]
		if (D.shown < cur[1].length) { D.log.push(cur[1][D.shown]); D.shown++ }
		else if (D.step < D.steps.length - 1) { D.step++; D.shown = 0; D.stepAt[D.step] = Date.now() }
		else { addFinish(); return }
		render()
		setTimeout(run, 650)
	}
	setTimeout(run, 400)
}
ACT.addCancel = () => { S.add.phase = 'ready'; S.add.dep = null; toast('Stopped', 'Nothing was created.'); render() }
function addFinish() {
	const rd = chosenRead(), name = nameOf(), id = S.add.repo
	const keptOut = rd.leftOut.filter((lo) => S.add.keep[lo.id])
	const app = {
		id, name, what: (S.repos.find((r) => r.id === id) || SOURCES[id]).what, fw: 'Express', mono: name.slice(0, name.length > 5 ? 1 : 2), hue: 300 + (id.length * 13) % 60,
		repo: (S.repos.find((r) => r.id === id) || SOURCES[id]).full, branch: 'main', server: S.add.server, address: S.add.addr === 'own' ? S.add.own : id + '.' + S.workspace.domain, rps: 0.4,
		parts: addParts().map((p) => part(p.id, p.name, p.kind, { tech: p.managed ? 'Run by Stackstead' : p.kept ? 'Kept as an exception' : p.line.replace(/<[^>]+>/g, '').split(',')[0], memLimit: p.mem, mem: Math.round(p.mem * 0.4), cpu: 1, public: !!p.public && S.add.addr !== 'none', managed: !!p.managed, port: p.public ? 3000 : null, reaches: [] })),
		todo: [{ t: 'Listens on PORT, on all addresses', done: true }, { t: 'Answers GET /healthz quickly', done: true }].concat(rd.leftOut.filter((lo) => lo.todo && !S.add.keep[lo.id]).map((lo) => ({ t: lo.todo, done: false }))),
		exceptions: keptOut.map((lo) => ({ id: lo.id, t: 'Runs its own ' + lo.name, standard: lo.why })),
	}
	const web = app.parts.find((p) => p.kind === 'web')
	if (web) web.reaches = app.parts.filter((p) => ['db', 'cache', 'search'].includes(p.kind)).map((p) => p.id)
	const proxy = app.parts.find((p) => p.kind === 'proxy')
	if (proxy && web) { proxy.public = true; proxy.reaches = [web.id]; web.public = false }
	S.apps.push(app)
	const rp = S.repos.find((r) => r.id === id); if (rp) rp.added = id
	S.deployments.unshift({ id: 'd-' + Math.floor(4000 + Math.random() * 500), app: id, status: 'live', commit: 'e4b1a07', msg: 'First deploy', at: S.add.dep.at, took: (Date.now() - S.add.dep.at) / 1000, by: 'you', step: 99, log: [] })
	log(S.me.name, 'added', name, 'on ' + S.add.server + ', the Stackstead way')
	S.add.phase = 'live'
	toast(name + ' is live', 'https://' + app.address)
	render()
}
// On GitHub: the app is made and the set-up is offered; the first build runs on GitHub.
function addMadeView() {
	const name = nameOf()
	return `<header><h1 class="h1 row-flex" style="gap:12px">${ic('okc', 'lg ok-t')}${esc(name)} is made</h1>
		<p class="lead">It builds on GitHub. Add the workflow to the repository and merge it, and the next push builds and deploys it. Its ready-made parts start with the first run of the workflow.</p></header>
		<div class="row-flex" style="gap:8px;margin-top:16px"><button class="btn" data-act="addSetUp" data-a="Opened a pull request">Open the pull request</button><button class="btn ghost" data-act="addSetUp" data-a="The file is shown here">Show the file</button></div>
		<p style="margin-top:14px"><a class="btn" href="#/apps">Open ${esc(name)}</a></p>`
}

function addDeployView() {
	const D = S.add.dep, name = nameOf(), id = S.add.repo
	const isLive = S.add.phase === 'live'
	const a = appOf(id)
	const rows = D.steps.map(([t], i) => {
		const done = isLive || i < D.step
		const at = !isLive && i === D.step
		const time = D.stepAt[i + 1] ? dur((D.stepAt[i + 1] - D.stepAt[i]) / 1000) : at ? dur((Date.now() - D.stepAt[i]) / 1000) : ''
		return `<div class="dstep ${done ? 'done' : at ? 'at' : ''}">${done ? ic('okc', 'ok-t') : at ? ic('spin', 'spin brand-t') : ic('minus', 'muted')}<span>${esc(t)}</span><time>${time}</time></div>`
	}).join('')
	return `<header><h1 class="h1 row-flex" style="gap:12px">${isLive ? ic('okc', 'lg ok-t') + esc(name) + ' is live' : 'Deploying ' + esc(name)}</h1>
		<p class="lead">${isLive ? `In ${dur((Date.now() - D.at) / 1000)}, on ${esc(S.add.server)}.` : 'On ' + esc(S.add.server) + '. You can leave this page; it carries on.'}</p></header>
	<div style="max-width:720px;margin-top:26px">
		<div class="dsteps" style="margin-left:0">${rows}</div>
		<div class="term" style="margin-top:14px;height:220px">${D.log.slice(-8).map((l) => `<div class="ln"><span>${esc(l)}</span></div>`).join('')}</div>
		${isLive ? `<div class="sec" style="margin-top:30px">
			<div class="row-flex" style="gap:10px">
				<a class="btn primary" href="#/app/${id}">${ic('arrow')}Open ${esc(name)}</a>
				${a && a.parts.some((p) => p.public) ? `<button class="btn" data-act="openSite" data-a="${esc(a.address)}">${ic('external')}${esc(a.address)}</button>` : ''}
				<button class="btn ghost" data-act="addAnother">Add another app</button>
			</div>
			${a && a.todo.some((t) => !t.done) ? `<div class="sugg" style="margin-top:22px">${ic('list')}<div class="w"><b>${esc(name)}’s To do: ${a.todo.filter((t) => !t.done).length}</b><span>${esc(a.todo.find((t) => !t.done).t)}</span></div><a class="btn sm" href="#/app/${id}/way-2">Open</a></div>` : ''}
			${a && a.exceptions.length ? `<div class="sugg" style="margin-top:12px;background:var(--warn-soft)">${ic('flag', 'warn-t')}<div class="w"><b>${plural(a.exceptions.length, 'exception')} kept</b><span>${esc(a.exceptions[0].t)}. Marked on ${esc(name)} and counted on Home.</span></div></div>` : ''}
		</div>` : `<button class="btn" style="margin-top:16px" data-act="addCancel">Cancel</button>`}
	</div>`
}
