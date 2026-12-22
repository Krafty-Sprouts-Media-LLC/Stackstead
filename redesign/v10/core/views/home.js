// Home: the whole installation as a control system. The headline is the state;
// live figures and one live line; what needs you, each with its cause and its
// fix chosen, done where it stands; what is happening now; where everything
// runs, with apps as the blocks and their parts inside; then the safety nets.

S.traffic = wander(sum(S.apps, (a) => a.rps), 1.2, 90)

// ---------------------------------------------------------------- the fixes (also used by the app page and the assistant)
function fixOOM(mb) {
	const a = appOf('telema'), p = partOf(a, 'worker')
	const old = p.memLimit
	p.memLimit = mb
	p.status = 'restarting'
	p.mem = 280
	S.fixed['p-oom'] = { text: 'The worker has ' + fmtMb(mb) + ' and restarted at ' + clock(Date.now()) + '. Jobs waiting in Redis are being worked through.' }
	log(S.me.name, 'gave Telema’s worker', fmtMb(mb), 'it restarted in 4 s')
	toast('Telema’s worker now has ' + fmtMb(mb), 'Restarting it, about 4 seconds. No deploy needed.', 'ok', () => { p.memLimit = old; p.status = 'failing'; delete S.fixed['p-oom']; render() })
	setTimeout(() => { p.status = 'running'; render() }, 2600)
	render()
}
function fixBuild() {
	const s = srvOf('apps-01')
	s.buildMb = 2048
	S.fixed['p-build'] = { text: 'Builds on apps-01 get 2 GB now. Beleteye is deploying again.' }
	log(S.me.name, 'gave builds on apps-01', '2 GB', 'and retried Beleteye')
	startDeploy('beleteye', { commit: '4c1e7b2', msg: 'Weekly digest emails (again, builds with 2 GB)', by: 'you' })
}
function cleanDisk(s) {
	const g = s.oldImagesGb || 0
	if (!g) { toast('Nothing to clear on ' + s.name, 'No old images or build leftovers.'); return }
	s.diskUsed = +(s.diskUsed - g).toFixed(1)
	s.oldImagesGb = 0
	if (s.id === 'apps-01') { s.status = 'ok'; S.fixed['p-disk'] = { text: 'Freed 9.4 GB. apps-01 is at ' + diskPct(s) + '%, full in about 9 weeks at this pace.' } }
	log(S.me.name, 'cleared old images on', s.name, g + ' GB freed')
	toast(g + ' GB freed on ' + s.name, 'Data and the images kept for rolling back were not touched.')
	render()
}
ACT.fixOOM = () => fixOOM(S.ui.fixPick['p-oom'] || 1024)
ACT.fixPick = (v) => { const [id, mb] = v.split(':'); S.ui.fixPick[id] = +mb; render() }
ACT.fixBuild = () => fixBuild()
ACT.cleanDisk = (id) => cleanDisk(srvOf(id))
ACT.updateNow = () => { if (S.updating) return; S.updating = 1; toast('Updating Stackstead to ' + control().latest, 'About a minute. Your apps keep running.', 'brand'); render() }
ACT.addTo = (sid) => { go('new/app'); setTimeout(() => { S.add.server = sid; S.add.from = sid; render() }, 0) }
ACT.homeRange = (r) => { S.ui.range = r; render() }

/** The memory sizes offered for a fix: the current one shown struck, then the next ones that fit. */
function memChoices(a, p) {
	const free = freeMb(srvOf(a.server))
	return [384, 512, 768, 1024, 2048, 3072].filter((m) => m >= p.memLimit && (m === p.memLimit || m - p.memLimit <= free)).slice(0, 4)
}
function problemHTML(pr) {
	const done = S.fixed[pr.id]
	const a = pr.app ? appOf(pr.app) : null
	const icon = done ? ic('okc', 'ok-t') : pr.tone === 'bad' ? ic('alert', 'bad-t') : ic('warn', 'warn-t')
	const cause = pr.cause.replace('{t}', clock(pr.at))
	if (done) return `<div class="prob done">${icon}<div><p class="t">${esc(pr.title.replace('runs out of memory', 'has room now').replace('stopped at Build', 'is being retried').replace('is 81% full', 'has room again'))}</p><p class="c">${esc(done.text)}</p></div></div>`
	let acts = ''
	if (pr.kind === 'memory') {
		const p = partOf(a, pr.part)
		const pick = S.ui.fixPick[pr.id] || 1024
		acts = `<span class="small muted">Give it</span>${segHTML('fixPick', memChoices(a, p).map((m) => [pr.id + ':' + m, fmtMb(m), m === 1024 ? '<span class="tag brand" style="height:17px;font-size:10.5px">suggested</span>' : '']), pr.id + ':' + pick, 'sm').replace(`data-a="${pr.id}:${p.memLimit}" class="`, `data-a="${pr.id}:${p.memLimit}" data-tip="What it has now" class="cur `)}
			<button class="btn primary sm" data-act="fixOOM">Apply and restart</button>`
	}
	if (pr.kind === 'build') acts = `<button class="btn primary sm" data-act="fixBuild">${ic('refresh')}Give builds 2 GB and retry</button><a class="btn ghost sm" href="#/app/beleteye/deployments">See the log</a>`
	if (pr.kind === 'disk') acts = `<button class="btn primary sm" data-act="cleanDisk" data-a="apps-01">${ic('broom')}Clear 9.4 GB of old images</button>`
	return `<div class="prob">${icon}<div style="min-width:0">
			<p class="t">${a ? `<a href="#/app/${a.id}" class="ulink" style="text-decoration:none;color:inherit">${esc(pr.title)}</a>` : `<a href="#/server/${pr.server}" style="color:inherit">${esc(pr.title)}</a>`}</p>
			<p class="c">${esc(cause)}</p></div>
		<div class="acts">${acts}<button class="btn ghost sm ai" data-act="ask" data-a="${esc(pr.ask)}" data-tip="The assistant reads the cause">${ic('sparkle')}Ask why</button></div>
	</div>`
}

// ---------------------------------------------------------------- live bits
BIND.rpm = () => fmtNum(sum(S.apps, (a) => a.rps) * 60)
BIND.failpct = () => (0.18 + Math.sin(Date.now() / 9000) * 0.04).toFixed(2)
BIND.p50 = () => String(Math.round(84 + Math.sin(Date.now() / 7000) * 6))
BIND.elapsed = (id) => { const d = S.deployments.find((x) => x.id === id); return d ? dur((Date.now() - d.at) / 1000) : '' }
BIND.runbar = (id) => {
	const d = S.deployments.find((x) => x.id === id)
	if (!d) return ''
	const n = STEP_NAMES.length
	const p = d.lines ? Math.round((d.shown / Math.max(1, d.lines[d.step].length)) * 100) : 30
	return `<div class="steps">${STEP_NAMES.map((_, i) => `<i class="${i < d.step ? 'done' : i === d.step ? 'at' : ''}" style="--p:${p}%"></i>`).join('')}</div>
		<p class="small muted" style="margin-top:6px">${esc(STEP_NAMES[d.step])}, step ${d.step + 1} of ${n}</p>`
}
BIND.hcpu = (id) => { const s = srvOf(id); return `<span>CPU</span>${meter(s.cpu)}<b class="num">${Math.round(s.cpu)}%</b>` }
BIND.hmem = (id) => { const s = srvOf(id); return `<span>Memory</span>${meter(memPct(s))}<b class="num">${memPct(s)}%</b>` }
BIND.hdisk = (id) => { const s = srvOf(id); return `<span>Disk</span>${meter(diskPct(s))}<b class="num">${diskPct(s)}%</b>` }

FLOAT.app = (id) => {
	const a = appOf(id)
	if (!a) return ''
	const st = appState(a)
	return `<div class="row-flex" style="gap:8px;flex-wrap:nowrap">${monoTile(a, 'sm')}<b style="flex:1">${esc(a.name)}</b>${stateHTML(st)}</div>
		<div style="margin-top:8px">${a.parts.map((p) => `<div class="prt">${ic(partIcon(p), 'sm')}<span>${esc(p.name)}</span><span class="muted num">${p.external ? 'off the server' : fmtMb(p.mem) + ' of ' + fmtMb(partMem(p))}</span></div>`).join('')}</div>
		<p class="tiny muted" style="margin-top:6px">Click to open. ${fmtMb(appLimit(a))} limits on ${esc(a.server)}.</p>`
}

function laneHTML(s) {
	const w = (mb) => (mb / s.ramMb) * 100
	const apps = appsOn(s.id).slice().sort((x, y) => appLimit(y) - appLimit(x))
	const deploying = new Set(running().map((d) => d.app))
	return `<div class="lane" role="list" aria-label="The apps on ${s.name}, by their memory limits">
		<span class="sys" style="width:${w(s.sysMb)}%" data-tip="System and Stackstead's helper, ${fmtMb(s.sysMb)}"></span>
		${apps.map((a) => {
			const parts = a.parts.filter((p) => !p.external)
			return `<a class="ap" role="listitem" href="#/app/${a.id}" style="--h:${a.hue};flex:0 1 ${w(appLimit(a))}%" data-float="app|${a.id}" aria-label="${esc(a.name)}">
				${parts.map((p) => `<i class="${['db', 'cache', 'search', 'files'].includes(p.kind) ? 'db' : ''} ${p.status === 'failing' ? 'bad' : ''} ${deploying.has(a.id) && isCompute(p) ? 'live' : ''}" style="flex:${partMem(p)}"></i>`).join('')}
				${w(appLimit(a)) > 9 ? `<span class="nm">${esc(a.name)}</span>` : ''}
			</a>`
		}).join('')}
		<span class="free"></span>
	</div>`
}

// ---------------------------------------------------------------- the screen
VIEWS.home = () => {
	const ps = openProblems()
	const n = ps.length
	const head = n ? 'Running. ' + (n === 1 ? 'One thing needs you.' : n + ' things need you.') : 'Everything is running.'
	const parts = sum(S.apps, (a) => a.parts.length)
	const runs = running()
	const r = S.ui.range
	const tdata = r === 'live' ? () => S.traffic : () => history('traffic', 24, 3, r)
	const exc = S.apps.filter((a) => a.exceptions.length)
	const todoLeft = sum(S.apps, (a) => a.todo.filter((t) => !t.done).length)
	const following = S.apps.filter((a) => !a.exceptions.length && !a.todo.some((t) => !t.done)).length
	const nights = 14
	const test01 = srvOf('test-01')

	return `
	<header class="row-flex" style="align-items:flex-end;justify-content:space-between;gap:16px">
		<div>
			<h1 class="h1 row-flex" style="gap:12px">${n ? ic('warn', 'lg warn-t') : ic('okc', 'lg ok-t')}${head}</h1>
			<p class="lead">${S.apps.length} apps with ${parts} parts on ${hosts().length} servers answered <b class="num">${live('rpm')}</b> requests in the last minute.</p>
		</div>
		${segHTML('homeRange', [['live', 'Live'], ['24h', '24 hours'], ['7d', '7 days']], r)}
	</header>

	<section style="margin-top:28px">
		<div class="figs">
			<div class="fig"><p class="lbl"><span class="dot live" style="width:6px;height:6px"></span>Requests, last minute</p><p class="v num">${live('rpm')}</p><p class="n ok-t">6% above this time yesterday</p></div>
			<div class="fig"><p class="lbl">Failed ${hint('Answers of 500 and above, across every app.')}</p><p class="v num">${live('failpct')}<small>%</small></p><p class="n">Most on Telema’s /api/clusters</p></div>
			<div class="fig"><p class="lbl">Half answer within ${hint('The median time to answer, across every app. The slowest app is named under it.')}</p><p class="v num">${live('p50')}<small>ms</small></p><p class="n">Slowest: Countlytics, 210 ms</p></div>
			<div class="fig"><p class="lbl">Up, last 30 days</p><p class="v num">99.98<small>%</small></p><p class="n">almanica, 2 min, ${when(Date.now() - 2 * DAY)}</p></div>
		</div>
		<div style="margin-top:18px">${chart('traffic', tdata, { h: 84, axis: rangeAxis(r), fmt: (v) => fmtNum(v * 60) + ' a minute', at: rangeAt(r) })}</div>
	</section>

	<div class="cols sec" style="margin-top:36px">
		<section>
			<h2 class="h2">For you <span class="sub num">${n}</span></h2>
			<div style="margin-top:2px">
				${S.problems.map(problemHTML).join('')}
				${S.suggestions.map((s) => `<div class="sugg" style="margin-top:12px">${ic('sparkle')}<div class="w"><b>${esc(s.title)}</b><span>${esc(s.why)}</span></div><button class="btn ghost sm" data-act="decline" data-a="${s.id}">Not now</button><button class="btn brand sm" data-act="approve" data-a="${s.id}">Approve</button></div>`).join('')}
				${appsOn('test-01').length ? '' : `<div class="prob idea">${ic('server', 'brand-t')}<div><p class="t">test-01 joined ${agoText(test01.since)} and has nothing on it</p><p class="c">1 vCPU and 1 GB: room for a small app like Happy or ImagePressor. Builds for it run on apps-01.</p></div><div class="acts"><button class="btn sm" data-act="addTo" data-a="test-01">${ic('plus')}Add its first app</button></div></div>`}
			</div>
		</section>
		<section>
			<h2 class="h2">Now</h2>
			<div style="margin-top:12px">
				${runs.map((d) => `<div class="now-run"><div class="row-flex" style="justify-content:space-between"><a href="#/app/${d.app}/deployments"><b>${esc(appOf(d.app).name)}</b> <span class="muted">is deploying ${esc(d.commit)}</span></a><span class="mono small muted">${live('elapsed', d.id)}</span></div>${live('runbar', d.id)}<button class="ulink small" style="margin-top:4px" data-act="cancelDep" data-a="${d.id}">Cancel</button></div>`).join('')}
				${S.activity.slice(0, 6).map((e) => `<div class="ev"><time>${clock(e.at)}</time><span><span class="muted">${esc(e.who === S.me.name ? 'You' : e.who)} ${esc(e.what)}</span> <b style="font-weight:500">${esc(e.thing)}</b></span></div>`).join('')}
				<a class="more-link" href="#/activity" style="margin-top:6px">All activity ${ic('arrow', 'sm')}</a>
			</div>
		</section>
	</div>

	<section class="sec">
		<div class="sec-h"><h2 class="h2">Where everything runs ${hint('Each server, with one block per app sized by its parts’ memory limits. The stripes inside a block are its parts; databases are darker. Point at a block for its parts; click to open the app.')}</h2><a class="btn sm" href="#/new/server">${ic('plus')}Server</a></div>
		<div class="fleet">
			<div class="host">
				<a class="host-name" href="#/server/control-01"><span class="mono-tile sm" style="--h:222;background:var(--ink);color:var(--bg)">${LOGO.replace('<svg', '<svg width="15" height="15"')}</span><span><b>control-01</b><span>Runs Stackstead</span></span></a>
				<div><div class="lane ctl-lane"><span class="sys" style="width:${(control().sysMb / control().ramMb) * 100}%"></span></div><p class="lane-names"><span class="muted">Stackstead ${esc(control().version)}, its database, the dashboard</span></p></div>
				<div class="host-nums"><div data-b="hcpu:control-01">${BIND.hcpu('control-01')}</div></div>
			</div>
			${hosts().map((s) => `<div class="host">
				<a class="host-name" href="#/server/${s.id}">${dotFor(s.status)}<span><b>${s.name}</b><span>${placeOf(s, ', ')}${s.vcpu} vCPU, ${fmtMb(s.ramMb)}</span></span></a>
				<div>${laneHTML(s)}
					<p class="lane-names">${appsOn(s.id).map((a) => `<a href="#/app/${a.id}" data-float="app|${a.id}">${a.parts.some((p) => p.status === 'failing') ? dotFor('bad') : running().some((d) => d.app === a.id) ? dotFor('live') : ''}${esc(a.name)} <span class="pc">${a.parts.length}</span></a>`).join('') || `<button class="link" data-act="addTo" data-a="${s.id}">Empty. Add its first app</button>`}
					<span class="muted">${fmtMb(freeMb(s))} free</span></p></div>
				<div class="host-nums"><div data-b="hcpu:${s.id}">${BIND.hcpu(s.id)}</div><div data-b="hmem:${s.id}">${BIND.hmem(s.id)}</div><div data-b="hdisk:${s.id}">${BIND.hdisk(s.id)}</div></div>
			</div>`).join('')}
		</div>
	</section>

	<section class="sec" style="display:grid;grid-template-columns:repeat(auto-fit,minmax(230px,1fr));gap:36px">
		<div>
			<div class="sec-h"><h2 class="h2">The Stackstead way ${hint('Stackstead does the platform’s jobs once for every app (HTTPS, compression, headers, health, backups, logs). Each app does its own part; what is left is its To do. Keeping something non-standard makes it an exception.')}</h2></div>
			<div class="way-score">${ring(following, S.apps.length)}<div><p><b class="num">${following} of ${S.apps.length}</b> apps follow it fully</p><p class="small muted">${todoLeft} To do left across apps</p></div></div>
			<div style="margin-top:10px">${exc.map((a) => `<a class="row-flex small" style="padding:4px 0;flex-wrap:nowrap" href="#/app/${a.id}/way-2">${ic('flag', 'sm warn-t')}<span><b style="font-weight:500">${esc(a.name)}</b> <span class="muted">${esc(a.exceptions[0].t.toLowerCase())}</span></span></a>`).join('')}</div>
		</div>
		<div>
			<div class="sec-h"><h2 class="h2">Backups</h2><a class="more-link" href="#/backups">All ${ic('arrow', 'sm')}</a></div>
			<div class="nights" aria-label="Last 14 nights">${Array.from({ length: nights }, (_, i) => `<i data-tip="${when(Date.now() - (nights - i) * DAY).replace(/ \d\d:\d\d$/, '')}: all finished"></i>`).join('')}</div>
			<p class="small muted" style="margin-top:8px">Last night every database and folder was backed up by ${clock(S.backups.lastAt + 14 * MIN)}. Next at ${S.backups.at}.</p>
		</div>
		<div>
			<div class="sec-h"><h2 class="h2">Stackstead</h2></div>
			${S.updating ? `<p>Updating to ${esc(control().latest)}</p><div style="margin-top:8px">${meter(S.updating, 'brand')}</div>` : control().version !== control().latest ? `<p><b>${esc(control().latest)}</b> <span class="muted">is ready; you run ${esc(control().version)}</span></p><button class="btn sm" style="margin-top:8px" data-act="updateNow">${ic('refresh')}Update now</button><button class="btn ghost sm ai" style="margin-top:8px" data-act="ask" data-a="Should I update Stackstead now?">${ic('sparkle')}What changes?</button>` : `<p>Up to date, ${esc(control().version)}</p>`}
			<p class="small muted" style="margin-top:8px">Certificates: next renews in 41 days, by itself.</p>
		</div>
	</section>

	<p class="tiny muted" style="margin-top:56px">Times are in your time zone, ${esc(tzName())} (${tzOffset()}). A demo: the apps and their parts are the real ones; servers, numbers and times are made up.</p>`
}

function ring(n, of) {
	const r = 22, c = 2 * Math.PI * r
	return `<svg class="ring" viewBox="0 0 54 54" aria-hidden="true"><circle class="bgc" cx="27" cy="27" r="${r}"/><circle class="fgc" cx="27" cy="27" r="${r}" stroke-dasharray="${c}" stroke-dashoffset="${c * (1 - n / Math.max(1, of))}"/></svg>`
}
