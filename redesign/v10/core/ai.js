// The assistant: a panel from anywhere (sidebar, top bar, Ctrl J), knowing the
// page you are on; also reached where it helps most: "Ask why" on a problem,
// "Explain" on a failed deploy or a log line, and suggestions it makes itself.
// Anything it would change is a button that waits for you; what you approve is
// recorded in Activity as approved by you. In the demo the answers are written
// in advance from the sample data.

S.ai = { open: false, tab: 'ask', msgs: [], busy: false }

function openAI(q) {
	S.ai.open = true
	S.ai.tab = 'ask'
	S.ui.palette = false
	chrome()
	if (q) askAI(q)
	setTimeout(() => $('#ai-input')?.focus(), 40)
}
ACT.ai = () => { if (S.ai.open) { S.ai.open = false; chrome() } else openAI() }
ACT.aiClose = () => { S.ai.open = false; chrome() }
ACT.aiTab = (t) => { S.ai.tab = t; drawAI() }
ACT.ask = (q) => openAI(q)
ACT.aiSend = () => { const el = $('#ai-input'); if (el && el.value.trim()) { askAI(el.value.trim()); el.value = '' } }
ENTER.ai = () => ACT.aiSend()

function aiSuggestions() {
	if (R.name === 'app') {
		const a = appOf(R.id)
		if (!a) return []
		// On Metrics it reads the charts in the range shown (V7, owner 2026-11-30).
		if (R.tab === 'metrics') return ['What changed in ' + a.name + '’s charts, and why?', 'Did the last deploy make ' + a.name + ' slower?', 'Is ' + a.name + ' sized right for its traffic?']
		const out = []
		if (a.parts.some((p) => p.status === 'failing')) out.push('Why does the ' + a.name + ' worker keep running out of memory?')
		if (depsOf(a.id)[0]?.status === 'failed') out.push('Why did the ' + a.name + ' deploy fail?')
		out.push('How is ' + a.name + ' doing?')
		if (a.todo.some((t) => !t.done)) out.push('How do I finish ' + a.name + "'s To do?")
		return out.slice(0, 3)
	}
	if (R.name === 'server') return R.id === 'control-01' ? ['Should I update Stackstead now?', 'Is the control server healthy?'] : ['What fills the disk on ' + R.id + '?', 'Can ' + R.id + ' take another app?']
	if (R.name === 'new' && R.id === 'app') return ['Which server should my next app go on?', 'Why leave nginx out?']
	if (R.name === 'settings' || R.tab === 'settings') return ['Which settings should I change?', 'What does "No downtime" do?']
	return ['What needs me today?', 'Which server should my next app go on?', 'What is the Stackstead way?']
}

/** The answer to a question: steps it takes, then the answer, then what it offers to do. */
function aiAnswer(q) {
	const t = q.toLowerCase()
	const oomFixed = S.fixed['p-oom']
	if (/worker|memory|oom/.test(t) && /telema|worker/.test(t)) return {
		steps: ["Read the worker's last 3 stops", 'Lined them up with the jobs that were running', 'Checked the room on apps-01'],
		text: oomFixed ? "The worker now has 1 GB and has not stopped since. Its largest job, clustering list 2207, peaks at about 610 MB."
			: "Each stop came while <code>keywords.cluster</code> was working on list 2207 (24,118 keywords). It holds the whole list in memory, about 480 MB, and the worker's own 60 MB pushes it over 512 MB. 1 GB covers it with room to spare; apps-01 has " + fmtMb(freeMb(srvOf('apps-01'))) + " free. For good, the job should read keywords in pages, so I can add that to Telema's To do.",
		actions: oomFixed ? [] : [
			{ label: 'Give the worker 1 GB', icon: 'check', run: () => fixOOM(1024), change: ['gave Telema’s worker 1 GB of memory', 'Telema'] },
			{ label: 'Add it to the To do', icon: 'list', run: () => { appOf('telema').todo.push({ t: 'keywords.cluster reads keywords in pages, not the whole list', done: false, why: 'Keeps the worker under its memory limit on big lists.' }); toast('Added to Telema’s To do', 'On the Stackstead way tab.'); render() } },
		],
	}
	if (/beleteye|deploy.*fail|build|heap/.test(t)) return {
		steps: ['Read the build log of 4c1e7b2', 'Compared it with the last build that worked', 'Checked how much memory builds get on apps-01'],
		text: S.fixed['p-build'] ? 'Builds on apps-01 now get 2 GB, and the retry went live.' : "The build ran out of memory at <code>next build</code>: <code>JavaScript heap out of memory</code> at 1,011 MB. Builds on apps-01 get 1 GB. This commit added the digest email templates, which grew the bundle by 38%. Giving builds 2 GB fixes it; apps-01 can spare that while a build runs. Nothing is wrong with the code.",
		actions: S.fixed['p-build'] ? [] : [{ label: 'Give builds 2 GB and retry', icon: 'refresh', run: () => fixBuild(), change: ['raised the build memory on apps-01 to 2 GB and retried', 'Beleteye'] }],
	}
	if (/disk|fill|apps-01.*full|clean/.test(t)) return {
		steps: ['Measured what is on apps-01’s disk', 'Checked which images anything still uses'],
		text: S.fixed['p-disk'] ? 'apps-01 is at ' + diskPct(srvOf('apps-01')) + '% now; the clean-up freed 9.4 GB.' : 'apps-01 holds 129.6 GB of 160. The apps’ data is 61 GB (Bingegy’s files are the largest, 14 GB), images kept for rolling back are 22 GB, logs 6 GB, and <b>9.4 GB is old images nothing uses</b>. Clearing them takes it to about 75% and buys roughly 7 weeks at this week’s pace. Data and the images kept for rolling back are never touched.',
		actions: S.fixed['p-disk'] ? [] : [{ label: 'Clear 9.4 GB of old images', icon: 'broom', run: () => cleanDisk(srvOf('apps-01')), change: ['cleared old images on', 'apps-01'] }],
	}
	if (/needs me|today|what.*need/.test(t)) {
		const ps = openProblems()
		return {
			steps: ['Looked at every server, app, deploy and backup'],
			text: ps.length ? ps.length + (ps.length === 1 ? ' thing needs' : ' things need') + ' you: ' + ps.map((p) => p.title.replace(/^./, (c) => c.toLowerCase())).join('; ') + '. Each has its fix on Home. ' + (S.suggestions.length ? 'And one suggestion of mine waits for your OK.' : '') : 'Nothing needs you. Everything is running and last night’s backups all finished.',
			actions: ps.slice(0, 2).map((p) => ({ label: 'Open: ' + p.title.split(' ').slice(0, 3).join(' '), icon: 'arrow', run: () => go(p.app ? 'app/' + p.app : 'server/' + p.server) })),
		}
	}
	if (/next app|which server|another app|take another/.test(t)) return {
		steps: ['Checked the room on each server'],
		text: 'For a small app with no database (Happy, ImagePressor, SISE), <b>test-01</b>: it is empty and has ' + fmtMb(freeMb(srvOf('test-01'))) + ' for apps. Anything with a database or Next.js goes on <b>apps-01</b> (' + fmtMb(freeMb(srvOf('apps-01'))) + ' free). apps-02 is nearly full (' + fmtMb(freeMb(srvOf('apps-02'))) + ' free) since biobele’s media worker joined it.',
		actions: [{ label: 'Add an app', icon: 'plus', run: () => go('new/app') }],
	}
	if (/nginx|stackstead way|standard|to ?do/.test(t)) {
		const a = R.name === 'app' ? appOf(R.id) : null
		return {
			steps: ['Read the app standard'],
			text: "Stackstead does each platform job once, the same for every app: HTTPS and routing, compression and security headers, upload limits, health checks, copies and rollbacks, backups, logs and alerts. So an app doesn't bring its own nginx, cron container or backup sidecar. What only the app can do (its cache headers, a quick <code>/healthz</code>, stopping cleanly on SIGTERM, listening on <code>PORT</code>) becomes its To do. Keeping something non-standard is allowed; it is then marked as an exception and counted on Home." + (a ? ' ' + a.name + ' has ' + plural(a.todo.filter((x) => !x.done).length, 'To do') + ' left and ' + plural(a.exceptions.length, 'exception') + '.' : ''),
			actions: a ? [{ label: 'Open its Stackstead way', icon: 'compass', run: () => go('app/' + a.id + '/way-2') }] : [],
		}
	}
	if (/slow query|index/.test(t)) return {
		steps: ['Read the slow query', 'Looked at the tasks table in PostgreSQL 18'],
		text: 'tasks has 1.2 million rows and no index on <code>list_id</code>, so each list page reads the whole table (812 ms). An index makes it about 3 ms. Adding it takes a few seconds and does not lock writes when made CONCURRENTLY. It belongs in the app’s migrations, so it is a To do, or I can add it now in the database.',
		actions: [
			{ label: 'Add the index now', icon: 'database', run: () => toast('Index added', 'CREATE INDEX CONCURRENTLY tasks_list_id_idx: 4.1 s. List pages now answer in about 3 ms.'), change: ['added an index to', 'Telema’s PostgreSQL'] },
			{ label: 'Add to the To do', icon: 'list', run: () => { appOf('telema').todo.push({ t: 'Add an index on tasks.list_id in a migration', done: false }); toast('Added to Telema’s To do') } },
		],
	}
	if (/killed|out of memory at/.test(t)) return aiAnswer('telema worker memory')
	if (/how is (.+) doing/.test(t)) {
		const a = S.apps.find((x) => t.includes(x.name.toLowerCase())) || appOf('telema')
		const st = appState(a)
		return { steps: ['Read its parts, deploys and requests'], text: a.name + ' is ' + st.word.toLowerCase() + '. ' + fmtNum(a.rps * 60) + ' requests in the last minute, half answered within ' + (40 + a.name.length * 4) + ' ms. Its ' + plural(a.parts.length, 'part') + ' use ' + fmtMb(appMem(a)) + ' of the ' + fmtMb(appLimit(a)) + ' they may. ' + (liveDep(a.id) ? 'Live version ' + liveDep(a.id).commit + ', deployed ' + agoText(liveDep(a.id).at) + '.' : ''), actions: [] }
	}
	if (/update/.test(t)) return { steps: ['Read the release notes of ' + control().latest], text: control().version === control().latest ? 'Stackstead is up to date.' : control().latest + ' fixes two things you would notice: deploys that wait for GitHub checks now time out after 30 minutes, and the proxy keeps request ids. Updating takes about a minute; apps keep running. Nothing in it needs you first.', actions: control().version === control().latest ? [] : [{ label: 'Update now', icon: 'refresh', run: () => ACT.updateNow() }] }
	if (/setting|no downtime|change/.test(t)) return { steps: ['Compared each setting with how the app is used'], text: '"No downtime" starts the new version beside the old one and moves visitors only once it answers its health check, so a deploy is never seen. Most apps need nothing changed: the defaults are chosen from the repository. The one I would change: Telema’s worker memory (512 MB is too little for big lists).', actions: [] }
	return { steps: ['Looked at what I can see'], text: 'I can see your servers, apps and their parts, deploys, logs, metrics and backups, and the page you are on. I never see secret values. Try asking why something failed, where an app should go, or what fills a disk.', actions: [] }
}

function askAI(q) {
	if (S.ai.busy) return
	S.ai.msgs.push({ who: 'me', text: q })
	const a = aiAnswer(q)
	const m = { who: 'it', steps: [], text: '', actions: [], done: false }
	S.ai.msgs.push(m)
	S.ai.busy = true
	S.ai.tab = 'ask'
	drawAI(true)
	let i = 0
	const next = () => {
		if (i < a.steps.length) { m.steps.push(a.steps[i++]); drawAI(true); setTimeout(next, 480) }
		else { m.text = a.text; m.actions = a.actions || []; m.done = true; S.ai.busy = false; drawAI(true) }
	}
	setTimeout(next, 280)
}
ACT.aiDo = (k) => {
	const [mi, ai] = k.split('.').map(Number)
	const act = S.ai.msgs[mi]?.actions[ai]
	if (!act || act.done) return
	act.done = true
	act.run()
	if (act.change) log('Assistant', act.change[0], act.change[1], 'approved by ' + S.me.name)
	drawAI()
}
ACT.approve = (id) => {
	const s = S.suggestions.find((x) => x.id === id)
	if (!s) return
	S.suggestions = S.suggestions.filter((x) => x !== s)
	const a = appOf(s.app), p = partOf(a, s.part)
	p.memLimit = 1536
	p.status = 'restarting'
	setTimeout(() => { p.status = 'running'; render() }, 2400)
	log('Assistant', 'gave Countlytics’ PostgreSQL 1.5 GB', 'Countlytics', 'approved by ' + S.me.name)
	toast('Countlytics’ PostgreSQL now has 1.5 GB', 'It restarted in a few seconds. apps-02 has ' + fmtMb(freeMb(srvOf('apps-02'))) + ' left.', 'ok', () => { p.memLimit = 1024; render() })
	render()
}
ACT.decline = (id) => { S.suggestions = S.suggestions.filter((x) => x.id !== id); toast('Declined', 'It will not suggest this again for 30 days.'); render() }
ACT.explainDep = (id) => { const d = S.deployments.find((x) => x.id === id); openAI(d ? 'Why did the ' + appOf(d.app).name + ' deploy fail?' : 'What happened in the deploy ' + id + '?') }
ACT.explainLog = (text) => openAI('Explain this log line: ' + text)

function drawAI() {
	const root = $('#ai-root')
	if (!S.ai.open) { root.innerHTML = ''; return }
	const body = S.ai.tab === 'ask' ? aiChat() : aiWaiting()
	const sugg = aiSuggestions()
	const draft = $('#ai-input')?.value || ''
	const hadFocus = document.activeElement && document.activeElement.id === 'ai-input'
	root.innerHTML = `<aside class="aipanel" aria-label="Assistant">
		<div class="ai-h">${ic('sparkle')}<b>Assistant</b>
			<div class="seg sm" style="margin-left:6px">${[['ask', 'Ask'], ['waiting', 'Waiting' + (S.suggestions.length ? ' (' + S.suggestions.length + ')' : '')]].map(([v, l]) => `<button data-act="aiTab" data-a="${v}" class="${S.ai.tab === v ? 'on' : ''}">${l}</button>`).join('')}</div>
			<span class="grow" style="flex:1"></span>
			<button class="btn ghost icon sm" data-act="aiClose" aria-label="Close the assistant" data-tip="Close (Esc)">${ic('x')}</button>
		</div>
		<div class="ai-body" id="ai-scroll">${body}</div>
		${S.ai.tab === 'ask' ? `<div class="ai-foot">
			<div class="chips">${sugg.map((q) => `<button data-act="ask" data-a="${esc(q)}" ${S.ai.busy ? 'disabled' : ''}>${esc(q)}</button>`).join('')}</div>
			<form onsubmit="return false"><input id="ai-input" class="input" placeholder="Ask about your apps and servers" data-enter="ai" autocomplete="off" aria-label="Ask the assistant"><button class="btn brand icon" data-act="aiSend" aria-label="Send" data-tip="Send">${ic('send')}</button></form>
		</div>` : ''}
	</aside>`
	const inp = $('#ai-input')
	if (inp) { inp.value = draft; if (hadFocus) inp.focus() }
	const sc = $('#ai-scroll'); if (sc) sc.scrollTop = sc.scrollHeight
}
function aiChat() {
	if (!S.ai.msgs.length) {
		const where = crumbs().map((c) => c[0]).join(' / ')
		return `<div style="color:var(--ink-2);line-height:1.6"><p>I can see your servers, apps, deploys, logs and backups, and that you are on <b>${esc(where)}</b>.</p><p class="muted" style="margin-top:8px">I never see secret values. When I would change something, I show it as a button and wait for you.</p></div>`
	}
	return S.ai.msgs.map((m, mi) => m.who === 'me' ? `<div class="msg me">${esc(m.text)}</div>` : `<div style="display:grid;gap:8px">
		${m.steps.map((st, k) => `<div class="ai-step">${m.done || k < m.steps.length - 1 ? ic('check', 'ok-t') : ic('spin', 'spin brand-t')}<span>${esc(st)}</span></div>`).join('')}
		${!m.done && !m.steps.length ? `<div class="ai-step">${ic('spin', 'spin brand-t')}<span>Looking</span></div>` : ''}
		${m.text ? `<div class="msg it">${m.text}</div>` : ''}
		${m.actions.length ? `<div class="row-flex" style="gap:6px">${m.actions.map((a, ai) => `<button class="btn sm ${ai ? '' : 'brand'} ${a.done ? 'off' : ''}" data-act="aiDo" data-a="${mi}.${ai}">${ic(a.done ? 'check' : a.icon)}${esc(a.done ? 'Done' : a.label)}</button>`).join('')}</div>` : ''}
	</div>`).join('')
}
function aiWaiting() {
	return `<p class="small muted">Changes I would make, waiting for your OK. What I may do by myself is in Settings, Assistant.</p>` + (S.suggestions.length ? S.suggestions.map((s) => `<div class="ai-card"><b>${esc(s.title)}</b><p class="small" style="color:var(--ink-2);margin-top:4px">${esc(s.why)}</p><div class="row-flex" style="margin-top:10px;gap:6px"><button class="btn sm brand" data-act="approve" data-a="${s.id}">Approve</button><button class="btn sm ghost" data-act="decline" data-a="${s.id}">Decline</button><span class="tiny muted" style="margin-left:auto">${agoText(s.at)}</span></div></div>`).join('') : '<p class="empty">Nothing is waiting for you.</p>')
}
window.drawAI = drawAI
