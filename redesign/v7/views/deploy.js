// One deployment, plainer (#1794; the design the owner approved on 2026-12-11).
// It replaces the steps-beside-a-log page of #811 with, top to bottom: a title
// and a sentence of what happened and what changed; the facts (started, took,
// on, what the part runs with its image explained, what changed); "What
// happened" as plain sentences with their times; the technical log, hidden
// until "Show the log", with Download; Deploy this again; Ask the assistant.
// Reached from each row of an app's Deployments (views/deploys7.js) at
// #/deploy/<id>. A deploy of the older sample (data.js) is told the same way.

/** The page's record: Telema's drawn deploys, else a deploy of the older sample put into the same words. */
function deployRecord(id) {
	const t = d7Find(id)
	if (t) return { ...t, app: 'telema', word: { live: ['ok', 'Done · running now'], done: ['', 'Done · replaced'], failed: ['bad', 'Failed'] }[t.state] }
	const d = S.deployments.find((x) => x.id === id)
	if (!d) return null
	const a = appOf(d.app)
	const by = d.by === 'you' ? 'you' : 'a push to ' + a.branch
	const state = { live: ['ok', 'Done · running now'], done: ['', 'Done · replaced'], failed: ['bad', 'Failed'], running: ['brand', 'Deploying'], cancelled: ['', 'Cancelled'] }[d.status]
	const parts = a.parts.filter((p) => isCompute(p) && p.kind !== 'proxy').map((p) => p.name.toLowerCase())
	const at = new Date(d.at)
	return { id: d.id, app: d.app, title: d.msg, word: state, parts, started: when(d.at) + ', by ' + by, took: dur(d.took), on: a.server,
		runs: [parts.join(' and ') + ' run', 'your code, <span class="mono">' + esc(d.commit) + '</span>'], changed: null,
		said: (d.status === 'failed' ? 'It stopped before it went live. The version before is still live. ' : '') + 'Stackstead built your code at ' + d.commit + ', started new copies of ' + parts.join(' and ') + ', checked they answered, then moved visitors over.',
		steps: [['Built your code', 'Commit ' + d.commit + ' was built into one image.', clock(d.at)], ['Started new copies', 'They answered their health checks.', clock(d.at + 30000)], ['Moved visitors over', 'Visitors now reach the new copies.', clock(d.at + 60000)]],
		log: deployLines(a, d).flat(2).map((x, i) => [clock(d.at + i * 4000), x]) }
}

ACT.depLog = () => { S.ui.depLog = !S.ui.depLog; render() }
ACT.depDownload = (id) => toast('Downloading ' + id + '.log', 'The whole log, secrets hidden.')
ACT.depAgain = () => toast('Deploying again', 'The same version goes out once more.')

VIEWS.deploy = (r) => {
	const d = deployRecord(r.id)
	if (!d) return VIEWS.notfound()
	const a = appOf(d.app)
	const open = !!S.ui.depLog
	return `<div class="d7p">
		<header class="d7p-head">
			<a class="small" href="#/app/${a.id}/deployments">← ${esc(a.name)} deployments</a>
			<div class="d7p-ttl"><h1 class="h1">${esc(d.title)}</h1><span class="tag ${d.word[0]}">${esc(d.word[1])}</span></div>
			<p class="d7p-said">${esc(d.said)}</p>
		</header>
		<dl class="d7p-facts">
			<div><dt>Started</dt><dd>${esc(d.started)}</dd></div>
			<div><dt>Took</dt><dd>${esc(d.took)}</dd></div>
			<div><dt>On</dt><dd>${esc(d.on)}</dd></div>
			<div><dt>${esc(d.runs[0])}</dt><dd>${d.runs[1]}</dd></div>
			${d.changed ? `<div><dt>What changed</dt><dd>${esc(d.changed)}</dd></div>` : ''}
		</dl>
		<section>
			<h2 class="h2">What happened</h2>
			<ol class="d7p-steps">${d.steps.map(([n, s, at]) => `<li><span class="m ok-t">${ic('check', 'sm')}</span><div class="b"><p class="n">${esc(n)}</p><p class="s">${esc(s)}</p></div><time>${esc(at)}</time></li>`).join('')}</ol>
		</section>
		<section>
			<div class="d7p-logbar">
				<div><h2 class="h2">The technical log</h2><p>Every line Stackstead wrote, for when something goes wrong. Times are in your time (${tzOffset()}).</p></div>
				<div class="acts"><button class="btn" data-act="depLog" aria-expanded="${open}">${open ? 'Hide the log' : 'Show the log'}</button><button class="btn" data-act="depDownload" data-a="${d.id}">${ic('download')}Download</button></div>
			</div>
			${open ? `<div class="term d7p-term">${d.log.map(([t, x]) => `<div class="ln"><span class="t">${esc(t)}</span><span>${esc(x)}</span></div>`).join('')}</div>` : ''}
		</section>
		<section class="d7p-acts"><button class="btn" data-act="depAgain">Deploy this again</button><button class="btn ai" data-act="explainDep" data-a="${d.id}">${ic('sparkle')}Ask the assistant about it</button></section>
	</div>`
}
