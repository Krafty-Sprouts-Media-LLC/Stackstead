// Moving in from Dokploy (#811, 2026-11-28; the moving-in study, #229; the
// approved Phase 6 design and v3/import-dokploy-2.html). Two pages:
// #/moves: your moves, and connecting to a Dokploy (reading only).
// #/move/<id>: one move, its five steps on one page: Connect, The report,
// Copied and checked, Switching (one service at a time, with its DNS records,
// and Switch back for 7 days), Let Dokploy go. Done steps fold to one line;
// the step you are on is open. Dokploy keeps running untouched throughout.
// Reached from Add an app, Comes from: From Dokploy.

const MOVE_STEPS = ['Connect', 'The report', 'Copied and checked', 'Switching', 'Let Dokploy go']

/** The moves of the drawing: Happy is moving now, biobele moved last week. */
function movesData() {
	if (S.moves) return S.moves
	S.moves = [
		{
			id: 'happy', name: 'Happy', project: 'happy', from: 'dokploy.kraftysprouts.com', to: 'apps-02', step: 3, at: Date.now() - 3 * HOUR, by: S.me.name,
			fingerprint: 'SHA256:q3Vx…T8wE',
			report: [
				['moves', 'happy-web', 'Built from GitHub, iamkingsleyf/Happy, as Dokploy did'],
				['moves', 'happy-uploads', 'A volume, 2.4 GB, copied as it is'],
				['change', 'happy-worker', 'Dokploy built it with Nixpacks; it keeps Dokploy’s last build until its next push'],
				['change', 'happy-db', 'MariaDB 11 in a Compose stack becomes a part Stackstead runs, with the same names and password'],
				['you', 'nginx in front', 'Set a 40 MB upload limit; Stackstead’s proxy does it now, per address'],
				['behind', 'old-uploads', 'A volume nothing has used since August, 1.1 GB: left behind'],
				['behind', 'happy-cron', 'A container that runs php artisan schedule:run: Stackstead runs scheduled jobs itself'],
			],
			copied: [['happy-db', '412 MB', '18 tables, 96,204 rows'], ['happy-uploads', '2.4 GB', '8,812 files']],
			services: [
				{ name: 'happy-web', domain: 'happy.ng', temp: 'happy-web.apps-02.kraftysprouts.app', state: 'switched', at: Date.now() - 40 * MIN },
				{ name: 'happy-api', domain: 'api.happy.ng', temp: 'happy-api.apps-02.kraftysprouts.app', state: 'ready' },
			],
		},
		{ id: 'biobele', name: 'biobele', project: 'biobele', from: 'dokploy.kraftysprouts.com', to: 'apps-02', step: 5, at: Date.now() - 8 * DAY, by: S.me.name },
	]
	return S.moves
}

ACT.moveConnect = () => { toast('Reading the Dokploy', 'Only reading: nothing on it changes.', 'brand'); go('move/happy') }
ACT.moveReport = () => toast('Report downloaded', 'happy-move-report.pdf: every item, its grade and why.')
ACT.moveSwitch = (v) => {
	const [id, name] = v.split('|')
	const s = movesData().find((m) => m.id === id).services.find((x) => x.name === name)
	confirmBox({
		title: 'Switch ' + s.domain + ' to Stackstead?',
		body: 'Its DNS record is shortened to 60 seconds first, then pointed at apps-02 and checked. Visitors move within a minute or two. ' + name + ' on Dokploy keeps running: <b>Switch back</b> undoes this for 7 days.',
		cta: 'Switch',
		run: () => { s.state = 'switched'; s.at = Date.now(); toast(s.domain + ' points here now', 'Checked from outside: it answers from apps-02.'); render() },
	})
}
ACT.moveBack = (v) => {
	const [id, name] = v.split('|')
	const s = movesData().find((m) => m.id === id).services.find((x) => x.name === name)
	confirmBox({ title: 'Switch ' + s.domain + ' back to Dokploy?', body: 'Its DNS record points at Dokploy again. Anything written on Stackstead since the switch stays on Stackstead; it is not copied back.', cta: 'Switch back', run: () => { s.state = 'ready'; render() } })
}
ACT.moveLetGo = (id) => {
	const m = movesData().find((x) => x.id === id)
	confirmBox({
		title: 'Let Dokploy go?',
		body: 'Removed: the SSH line Stackstead used, the move’s keys, and the Dokploy API key. <b>Dokploy itself is not touched</b>: stop or delete ' + esc(m.project) + ' there when you are sure. The report stays in Activity.',
		cta: 'Let it go',
		run: () => { m.step = 5; render() },
	})
}
ACT.moveSkip = (v) => toast('Left behind', v.split('|')[1] + ' stays on Dokploy only.')

const GRADE = { moves: ['ok', 'Moves as it is'], change: ['brand', 'Moves, with a change'], you: ['warn', 'Needs you'], behind: ['mute', 'Left behind'] }

VIEWS.moves = () => {
	const ms = movesData()
	return `<header><h1 class="h1">Moving in from Dokploy</h1><p class="lead">Your apps come over with their data, run on temporary addresses first, and switch one at a time. Dokploy keeps running until you let it go.</p></header>
	<section class="sec" style="margin-top:26px"><h2 class="h2">Your moves</h2>
		<div class="lines" style="margin-top:6px">${ms.map((m) => {
			const done = m.step >= 5
			const sw = (m.services || []).filter((s) => s.state === 'switched').length
			return `<a class="line" href="#/move/${m.id}">${monoTile({ hue: m.id === 'happy' ? 32 : 150, mono: m.name.slice(0, 2) }, 'sm')}<div style="flex:1;min-width:0"><b style="font-weight:500">${esc(m.name)}</b> <span class="small muted">from ${esc(m.from)}, to ${esc(m.to)}</span><p class="small muted">${done ? 'Moved ' + when(m.at) + '. Dokploy let go.' : MOVE_STEPS[m.step] + ': ' + sw + ' of ' + m.services.length + ' switched'}</p></div>${stateHTML(done ? { tone: 'ok', word: 'Done' } : { tone: 'live', word: 'Moving' })}${ic('right', 'muted')}</a>`
		}).join('')}</div>
	</section>
	<section class="sec"><h2 class="h2">Start a move ${hint('Stackstead only reads your Dokploy: it lists your projects and copies their data. It never changes or stops anything there.')}</h2>
		<div style="display:grid;gap:12px;margin-top:12px;max-width:520px">
			<label><p class="lbl">Dokploy’s address</p><input class="input" placeholder="https://dokploy.example.com" style="margin-top:6px"></label>
			<label><p class="lbl">API key ${hint('Make one in Dokploy under Settings, Profile, API. It is used only to read, and removed when you let Dokploy go.')}</p><input class="input mono" placeholder="Paste the key" style="margin-top:6px"></label>
			<div><button class="btn primary" data-act="moveConnect">Connect, reading only</button></div>
		</div>
		<p class="small muted" style="margin-top:12px">Coolify and CapRover come later. A Compose file is added from <a class="link" href="#/new/app">Add an app</a>.</p>
	</section>`
}

VIEWS.move = (r) => {
	const m = movesData().find((x) => x.id === r.id)
	if (!m) return VIEWS.notfound()
	if (!m.report) m.report = [], m.copied = [], m.services = []
	const allSwitched = m.services.length && m.services.every((s) => s.state === 'switched')
	const step = m.step
	const fold = (i, text) => `<div class="line" style="min-height:46px">${ic('okc', 'ok-t')}<div style="flex:1;min-width:0"><b style="font-weight:500">${MOVE_STEPS[i]}</b><p class="small muted">${text}</p></div></div>`
	const counts = Object.fromEntries(Object.keys(GRADE).map((g) => [g, m.report.filter((x) => x[0] === g).length]))
	const done = [
		fold(0, `${esc(m.from)}, reading only. ${esc(m.to)} copies over SSH from the Dokploy server, whose identity you confirmed (${esc(m.fingerprint || '')}); nothing was installed on it.`),
		fold(1, `${m.report.length} things: ${counts.moves} move as they are, ${counts.change} with a change, ${counts.you} needs you, ${counts.behind} left behind. <button class="link" data-act="moveReport">Download the report</button>`),
		fold(2, m.copied.map((c) => `${esc(c[0])} ${c[1]}`).join(', ') + ': the same on both sides. Running on temporary addresses.'),
	].slice(0, Math.min(step, 3))
	const report = step === 1 ? '' : ''
	const switching = step === 3 ? `<section class="sec" style="margin-top:22px"><h2 class="h2">Switching, one service at a time ${hint('Each address moves on its own. Its record is shortened first, so a mistake is short; then pointed here and checked from outside.')}</h2>
		<div class="lines" style="margin-top:6px">${m.services.map((s) => `<div class="line" style="flex-wrap:wrap">${s.state === 'switched' ? ic('okc', 'ok-t') : ic('globe', 'muted')}
			<div style="flex:1;min-width:220px"><b class="mono" style="font-weight:500">${esc(s.domain)}</b> <span class="small muted">${esc(s.name)}</span>
				<p class="small muted">${s.state === 'switched' ? 'Points here since ' + clock(s.at) + ', checked from outside. Dokploy’s copy still runs. Switch back until ' + when(s.at + 7 * DAY) + '.' : 'Runs here at <a class="link" data-act="openSite" data-a="' + esc(s.temp) + '">' + esc(s.temp) + '</a>. Look at it, then switch.'}</p>
				${s.state === 'switched' ? '' : `<p class="small" style="margin-top:6px">At your DNS host: <span class="mono">${esc(s.domain)}  A  203.0.113.42</span>, TTL 60. <span class="muted">Stackstead changes it itself when Cloudflare holds the domain.</span></p>`}
			</div>
			${s.state === 'switched' ? `<button class="btn ghost sm" data-act="moveBack" data-a="${m.id}|${esc(s.name)}">${ic('undo')}Switch back</button>` : `<button class="btn ghost sm" data-act="moveSkip" data-a="${m.id}|${esc(s.name)}">Leave behind</button><button class="btn primary sm" data-act="moveSwitch" data-a="${m.id}|${esc(s.name)}">Switch</button>`}
		</div>`).join('')}</div>
	</section>
	<section class="sec"><h2 class="h2" style="color:var(--ink-3)">Let Dokploy go</h2>
		<p class="${allSwitched ? '' : 'muted'}" style="margin-top:8px">${allSwitched ? 'Every service is switched. Remove the move’s keys and the API key; Dokploy itself is left as it is.' : 'Once every service is switched or left behind.'}</p>
		${allSwitched ? `<button class="btn" style="margin-top:10px" data-act="moveLetGo" data-a="${m.id}">Let Dokploy go</button>` : ''}
	</section>` : ''
	const letGone = step >= 5 ? `<div class="sugg" style="margin-top:18px;background:var(--ok-soft)">${ic('okc', 'ok-t')}<div class="w"><b>${esc(m.name)} moved in</b><span>Removed: the SSH line, the move’s keys and the Dokploy API key. Dokploy was left as it is. The report stays in Activity.</span></div></div>` : ''
	const reportList = step >= 1 ? `<section class="sec"><div class="sec-h"><h2 class="h2">The report <span class="sub num">${m.report.length}</span></h2><button class="more-link" data-act="moveReport">Download ${ic('download', 'sm')}</button></div>
		<div class="lines">${m.report.map(([g, what, why]) => `<div class="line" style="align-items:flex-start;min-height:44px"><span class="tag ${GRADE[g][0] === 'mute' ? '' : GRADE[g][0] === 'brand' ? 'brand' : GRADE[g][0]}" style="flex:none;margin-top:1px;width:132px;justify-content:center">${GRADE[g][1]}</span><div style="flex:1;min-width:0"><b style="font-weight:500">${esc(what)}</b><p class="small muted">${esc(why)}</p></div></div>`).join('')}</div>
	</section>` : ''
	const head = `<header><h1 class="h1" style="display:flex;align-items:center;gap:12px;flex-wrap:wrap">${esc(m.name)} from Dokploy ${stateHTML(step >= 5 ? { tone: 'ok', word: 'Done' } : { tone: 'live', word: MOVE_STEPS[step] })}</h1>
		<p class="lead">From ${esc(m.from)}, project ${esc(m.project)}, to ${esc(m.to)}. ${step >= 5 ? 'Moved; Dokploy was let go, left as it is.' : 'Dokploy keeps running until you let it go.'}</p></header>
	<div style="margin-top:18px;max-width:620px">
		<div class="steps">${MOVE_STEPS.map((_, i) => `<i class="${i < step ? 'done' : i === step ? 'at' : ''}" style="--p:45%"></i>`).join('')}</div>
		<div class="row-flex small muted" style="justify-content:space-between;margin-top:6px">${MOVE_STEPS.map((n, i) => `<span class="${i === step ? '' : 'hide-s'}" style="${i === step ? 'color:var(--ink);font-weight:500' : ''}">${n}</span>`).join('')}</div>
	</div>`
	const side = `<aside class="side-col">
		<div class="blk"><p class="lbl">From</p><p class="val">${esc(m.from)}</p><p class="note">Project ${esc(m.project)}, read with an API key</p></div>
		<div class="blk"><p class="lbl">To</p><p class="val">${esc(m.to)}</p><p class="note">As a new app, ${esc(m.name)}</p></div>
		<div class="blk"><p class="lbl">Started</p><p class="val">${esc(m.by)}, ${when(m.at)}</p><p class="note">Every step is in Activity</p></div>
		<div class="blk"><button class="btn ghost sm ai" data-act="ask" data-a="What is left in moving ${esc(m.name)}?">${ic('sparkle')}Ask about this move</button></div>
	</aside>`
	return `${head}${letGone}<div class="cols" style="margin-top:6px"><div style="min-width:0">
		${step < 5 ? `<div class="lines" style="margin-top:22px">${done.join('')}</div>` : ''}${switching}${reportList}${report}
	</div>${side}</div>`
}
