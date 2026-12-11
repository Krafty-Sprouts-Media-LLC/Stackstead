// An app's Deployments, V7, plainer (#1794; the design the owner approved on
// 2026-12-11). It replaces the split list-and-detail of #1039 with five things
// in plain words:
//   - Live now says what each part runs ("postgres runs PostgreSQL 18 (image
//     postgres:18-trixie)") and when a push to main deploys by itself;
//     Roll back and Deploy now sit beside it;
//   - a deploy that is going is a strip: progress, the step in words, Watch
//     it, Cancel;
//   - Earlier deploys are grouped by day, with All / Code / Settings filters;
//     each row has a title in words, what started it, its parts as chips, the
//     time, how long it took, and Live now / Replaced / Failed;
//   - one footnote explains Replaced and says times are in the viewer's zone;
//   - "What asked for a deploy" and its digests are gone: each row's second
//     line says what started it. A row opens its deployment (views/deploy.js).
// Opens at #/app/<app>/deployments. The sample is Telema's, as the design drew it.

/** The steps a running deploy shows, in words (the design's six). */
const D7_STEPS = ['getting the images', 'backing up the databases', 'starting postgres', 'starting redis', 'checking they answer', 'moving visitors over']

/**
 * Telema's deploys as the design drew them, newest first. `facts` and `steps`
 * are what the deployment page (views/deploy.js) says of each; `kind` is
 * which filter it belongs to (code or settings).
 */
const D7_DEPLOYS = [
	{ id: 'x5', day: 'Today', kind: 'settings', state: 'done', title: 'New memory and CPU for redis', why: 'You changed its memory and CPU', parts: ['redis'], at: '05:02', took: '6 s',
		started: 'today 05:02, by you', on: 'biokposerver', runs: ['redis runs', 'Redis 8, from the image <span class="mono">redis:8</span>'], changed: 'memory 192 MB → 256 MB, CPU 0.25 → 0.5',
		said: 'You gave redis more memory and CPU (memory 192 MB → 256 MB, CPU 0.25 → 0.5). Stackstead started a new copy of it with the new size, checked it answered, then stopped the old one. Nothing else changed: same image, same data.',
		steps: [['Got the image', 'redis:8 was made ready on the server.', '05:02:00'], ['Started a new copy with the new size', 'It started and answered its health check.', '05:02:01'], ['Moved over to the new copy', 'The old one is kept for a moment in case you roll back.', '05:02:02'], ['Stopped the old copies', 'They were given time to finish what they were doing.', '05:02:02']],
		log: [['05:02:00', 'Using redis:8 (already here)'], ['05:02:00', 'Starting redis with 256 MB and 0.5 CPU'], ['05:02:01', 'redis answered on 6379'], ['05:02:02', 'Moving redis to the new copy'], ['05:02:02', 'Stopping the old copies of redis (up to 1m0s each)'], ['05:02:02', 'Done']] },
	{ id: 'x4', day: 'Today', kind: 'settings', state: 'done', title: 'New memory and CPU for postgres', why: 'You changed its memory and CPU', parts: ['postgres'], at: '05:02', took: '9 s',
		started: 'today 05:02, by you', on: 'biokposerver', runs: ['postgres runs', 'PostgreSQL 18, from the image <span class="mono">postgres:18-trixie</span>'], changed: 'memory 384 MB → 512 MB, CPU 0.5 → 1',
		said: 'You gave postgres more memory and CPU (memory 384 MB → 512 MB, CPU 0.5 → 1). Stackstead started a new copy of it with the new size, checked it answered, then stopped the old one. Nothing else changed: same image, same data.',
		steps: [['Got the image', 'postgres:18-trixie was made ready on the server.', '05:02:00'], ['Started a new copy with the new size', 'It started and answered its health check.', '05:02:05'], ['Moved over to the new copy', 'The old one is kept for a moment in case you roll back.', '05:02:07'], ['Stopped the old copies', 'They were given time to finish what they were doing.', '05:02:09']],
		log: [['05:02:00', 'Using postgres:18-trixie (already here)'], ['05:02:00', 'Starting postgres with 512 MB and 1 CPU'], ['05:02:05', 'postgres answered on 5432'], ['05:02:07', 'Moving postgres to the new copy'], ['05:02:09', 'Stopping the old copies of postgres (up to 1m0s each)'], ['05:02:09', 'Done']] },
	{ id: 'x3', day: 'Today', kind: 'code', state: 'live', title: 'fix(move): name the export where today’s Telema keeps it', why: 'You pressed Deploy · code 6045517', parts: ['web', 'worker'], at: '04:26', took: '43 s',
		started: 'today 04:26, by you', on: 'biokposerver', runs: ['web and worker run', 'your code, <span class="mono">6045517</span>'], changed: null,
		said: 'You pressed Deploy. Stackstead built your code at 6045517, started new copies of web and worker, checked they answered, then moved visitors over. Nothing was lost.',
		steps: [['Built your code', 'Commit 6045517 was built into one image for web and worker.', '04:26:00'], ['Started new copies', 'web and worker started and answered their health checks.', '04:26:30'], ['Moved visitors over', 'Visitors now reach the new copies.', '04:26:42'], ['Stopped the old copies', 'They were given up to 1 minute to finish what they were doing.', '04:26:43']],
		log: [['04:26:00', 'Building 6045517'], ['04:26:28', 'Image built'], ['04:26:30', 'Starting web and worker'], ['04:26:41', 'web answered GET /healthz 200'], ['04:26:42', 'Moving visitors to 6045517'], ['04:26:43', 'Done']] },
	{ id: 'x2', day: 'Yesterday', kind: 'code', state: 'done', title: 'fix(move): name the export where today’s Telema keeps it', why: 'A push to main, after GitHub’s checks passed · code 6045517', parts: ['web', 'worker'], at: '20:28', took: '1 min 28 s',
		started: 'yesterday 20:28, by a push to main', on: 'biokposerver', runs: ['web and worker run', 'your code, <span class="mono">6045517</span>'], changed: null,
		said: 'A push to main started this deploy once GitHub’s checks passed. Stackstead built your code at 6045517, started new copies of web and worker, checked they answered, then moved visitors over.',
		steps: [['Waited for GitHub’s checks', 'Every check passed.', '20:28:00'], ['Built your code', 'Commit 6045517 was built into one image for web and worker.', '20:28:20'], ['Started new copies', 'web and worker started and answered their health checks.', '20:29:05'], ['Moved visitors over', 'Visitors now reach the new copies.', '20:29:27']],
		log: [['20:28:00', 'Waiting for the checks of 6045517 on GitHub: test, lint'], ['20:28:20', 'Every check passed'], ['20:29:05', 'Starting web and worker'], ['20:29:27', 'Done']] },
	{ id: 'x1', day: 'Yesterday', kind: 'code', state: 'done', title: 'First deploy of every part', why: 'You pressed Deploy · code 09b93d5', parts: ['postgres', 'redis', 'web', 'worker'], at: '19:52', took: '2 min 04 s',
		started: 'yesterday 19:52, by you', on: 'biokposerver', runs: ['web and worker run', 'your code, <span class="mono">09b93d5</span>'], changed: null,
		said: 'You pressed Deploy for the first time. Stackstead started postgres and redis, built your code at 09b93d5, started web and worker, then moved visitors over.',
		steps: [['Got the images', 'postgres:18-trixie and redis:8 were downloaded.', '19:52:00'], ['Started postgres and redis', 'Both answered their health checks.', '19:52:40'], ['Built your code', 'Commit 09b93d5 was built into one image for web and worker.', '19:53:10'], ['Moved visitors over', 'Visitors now reach web and worker.', '19:54:04']],
		log: [['19:52:00', 'Pulling postgres:18-trixie and redis:8'], ['19:52:40', 'postgres answered on 5432'], ['19:53:10', 'Building 09b93d5'], ['19:54:04', 'Done']] },
]
const D7_STATE = { live: ['ok', 'Live now'], done: ['', 'Replaced'], failed: ['bad', 'Failed'] }

/** The deploy a deployment page shows (views/deploy.js). */
const d7Find = (id) => D7_DEPLOYS.find((d) => d.id === id)

ACT.d7Filter = (f) => { S.ui.d7Filter = f; render() }
ACT.d7Watch = () => { S.ui.d7Step = (S.ui.d7Step || 4) >= D7_STEPS.length ? 1 : (S.ui.d7Step || 4) + 1; render() }
ACT.d7Req = () => { S.ui.d7Req = !S.ui.d7Req; render() }
ACT.d7Cancel = () => toast('Cancelling', 'What is live now keeps running.')

// The trigger log (documented in deploy-from-ci): every request to deploy, closed until asked for.
const D7_REQ = [
	['Registry', 'Ignored', 'ignored: tag v3.0.0 does not match v2.*', 'Nov 6 at 09:00', null],
	['CI', 'Deployed', 'deployed v2.3.1', 'Nov 6 at 10:00', 'x4'],
]

function d7Row(d) {
	const [tone, word] = D7_STATE[d.state]
	return `<li class="d7-row">
		<div class="d7-rt"><a class="d7-title" href="#/deploy/${d.id}">${esc(d.title)}</a><p class="d7-sub">${esc(d.why)}</p></div>
		<div class="d7-chips">${d.parts.map((p) => `<span class="d7-chip">${esc(p)}</span>`).join('')}</div>
		<span class="d7-at num">${esc(d.at)} · ${esc(d.took)}</span>
		<span class="tag ${tone}">${word}</span>
	</li>`
}

function tabDeploys7(a) {
	const f = S.ui.d7Filter || 'all'
	const shown = D7_DEPLOYS.filter((d) => f === 'all' || d.kind === f)
	const days = ['Today', 'Yesterday'].map((name) => [name, shown.filter((d) => d.day === name)]).filter(([, l]) => l.length)
	const step = S.ui.d7Step || 4
	return `<div class="d7">
		<section class="d7-live" aria-label="Live now">
			<div class="d7-lh">
				<div style="min-width:0">
					<p class="d7-lk">● Live now</p>
					<h2 class="d7-lt">fix(move): name the export where today’s Telema keeps it</h2>
					<p class="d7-lm">Your code at <span class="mono">6045517</span>, deployed today at 04:27 by you · took 43 s</p>
				</div>
				<div class="d7-la"><a class="btn" href="#/app/${a.id}/deployments">Roll back…</a><button class="btn primary">${ic('rocket')}Deploy now</button></div>
			</div>
			<dl class="d7-runs">
				<div><dt>web and worker run</dt><dd>your code, <span class="mono">6045517</span></dd></div>
				<div><dt>postgres runs</dt><dd>PostgreSQL 18 <span class="note">(image postgres:18-trixie)</span></dd></div>
				<div><dt>redis runs</dt><dd>Redis 8 <span class="note">(image redis:8)</span></dd></div>
				<div><dt>When you push to main</dt><dd>web and worker deploy by themselves, once GitHub’s checks pass</dd></div>
			</dl>
		</section>

		<section class="d7-going" aria-label="Deploying now">
			<div class="d7-gh">
				<div>
					<p class="d7-gt">Deploying now: new memory and CPU for postgres and redis</p>
					<p class="d7-gm">Started 19 s ago by you · step ${step} of ${D7_STEPS.length}: ${D7_STEPS[step - 1]}</p>
				</div>
				<div class="d7-ga"><button class="btn" data-act="d7Watch">Watch it</button><button class="btn" data-act="d7Cancel">Cancel</button></div>
			</div>
			<div class="d7-prog" role="progressbar" aria-valuemin="0" aria-valuemax="100" aria-valuenow="${Math.round(step / D7_STEPS.length * 100)}"><i style="width:${Math.round(step / D7_STEPS.length * 100)}%"></i></div>
			<p class="d7-gn">Visitors keep using the live version until the new copies pass their checks.</p>
		</section>

		<section aria-label="Earlier deploys">
			<div class="d7-hh">
				<h2 class="h2">Earlier deploys</h2>
				<div class="seg" role="radiogroup" aria-label="Which deploys">
					${[['all', 'All'], ['code', 'Code'], ['settings', 'Settings']].map(([id, l]) => `<button role="radio" aria-checked="${f === id}" class="${f === id ? 'on' : ''}" data-act="d7Filter" data-a="${id}">${l}</button>`).join('')}
				</div>
			</div>
			<ul class="d7-list" aria-label="Deploys">
				${days.map(([name, l]) => `<li class="d7-day"><h3>${name}</h3></li>${l.map(d7Row).join('')}`).join('') || '<li class="d7-empty">No deploys of this kind yet.</li>'}
			</ul>
			<p class="d7-foot">Replaced means a newer deploy took its place; you can roll back to it. Times are in your time (${tzOffset()}). Checks of GitHub that found nothing new are not listed.</p>
		</section>

		<section aria-label="Deploy requests">
			<div class="d7-hh d7-req-h">
				<h2 class="h2">Deploy requests</h2>
				<button class="btn ghost sm" aria-expanded="${!!S.ui.d7Req}" data-act="d7Req">${S.ui.d7Req ? 'Hide' : 'Show'} deploy requests</button>
			</div>
			${S.ui.d7Req ? `<ul class="d7-list">${D7_REQ.map(([from, out, why, at, dep]) => `<li class="d7-req-row"><span class="d7-req-from">${from}</span><span class="d7-req-out">${out}</span><span class="d7-req-why">${esc(why)}</span><span class="d7-req-at">${at}</span>${dep ? `<a href="#/deploy/${dep}">See the deployment</a>` : ''}</li>`).join('')}</ul><p class="d7-foot">Every request to deploy, from you, CI or the registry, and what happened. Checks that found nothing new are not listed. The last 500 are kept.</p>` : ''}
		</section>
	</div>`
}
