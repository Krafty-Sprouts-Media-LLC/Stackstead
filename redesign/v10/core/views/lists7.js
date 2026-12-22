// The workspace's lists, V7 (#1039): Apps, Alerts, Backups, Activity and every
// app's Deployments. The same parts as v6, in the shapes the owner approved:
// a line of numbers under the title, one table with lined-up columns, what
// needs you as flat strips first. The first versions show with ?list=6.

const OLD7 = { apps: VIEWS.apps, alerts: VIEWS.alerts, backups: VIEWS.backups, activity: VIEWS.activity, deployments: VIEWS.deployments }
const list6 = () => location.search.includes('list=6')
const sum7 = (cells) => `<dl class="d7-sum sv7-sum">${cells.map(([k, v, cls]) => `<div><dt>${k}</dt><dd class="num ${cls || ''}">${v}</dd></div>`).join('')}</dl>`

// ---------------------------------------------------------------- apps
VIEWS.apps = () => {
	if (list6()) return OLD7.apps()
	const q = S.ui.appQ.trim().toLowerCase()
	const needs = S.apps.filter((a) => appState(a).tone === 'warn' || openProblems().some((p) => p.app === a.id))
	const exc = S.apps.filter((a) => a.exceptions.length)
	let list = S.ui.appFilter === 'needs' ? needs : S.ui.appFilter === 'exc' ? exc : S.apps
	if (q) list = list.filter((a) => (a.name + ' ' + a.what + ' ' + a.parts.map((p) => p.name).join(' ') + ' ' + a.server).toLowerCase().includes(q))
	list = list.slice().sort((x, y) => (needs.includes(y) - needs.includes(x)) || y.rps - x.rps)
	return `<header class="row-flex" style="justify-content:space-between;align-items:flex-end;gap:12px">
			<div><h1 class="h1">Apps</h1><p class="lead">Each app is everything it needs to run: its code, its databases, its files.</p></div>
			<a class="btn primary" href="#/new/app">${ic('plus')}Add an app</a>
		</header>
		${sum7([['Apps', S.apps.length], ['Parts', sum(S.apps, (a) => a.parts.length)], ['Requests a minute', live('rpm')], ['Needs you', needs.length, needs.length ? 'bad-t' : '']])}
		<div class="v7-bar" style="margin-top:22px">
			${segHTML('appFilter', [['all', 'All'], ['needs', 'Needs you', ` <span class="tag bad num" style="height:17px">${needs.length}</span>`], ['exc', 'Exceptions', ` <span class="tag warn num" style="height:17px">${exc.length}</span>`]], S.ui.appFilter)}
			<label class="searchbox v7-find">${ic('search', 'sm')}<input id="appq" class="input" placeholder="Find an app or a part" value="${esc(S.ui.appQ)}" data-in="appQ"></label>
		</div>
		<div class="tb7" style="--cols:minmax(220px,1.6fr) minmax(170px,1.2fr) 100px 110px minmax(120px,1fr) 100px 30px;margin-top:14px">
			<div class="tb7-h" aria-hidden="true"><span>App</span><span>State</span><span>Server</span><span>Requests</span><span>Memory</span><span>Deployed</span><span></span></div>
			${list.map((a) => {
				const st = appState(a), d = depsOf(a.id)[0], dep = running().some((x) => x.app === a.id)
				return `<a class="tb7-r" href="#/app/${a.id}">
					<span class="tb7-n">${monoTile(a, 'xs')}<span><b>${esc(a.name)}</b><small>${a.parts.map((p) => `<span class="${p.status === 'failing' ? 'bad-t' : ''}">${esc(p.name)}</span>`).join(' · ')}</small></span></span>
					<span>${dep ? stateHTML({ tone: 'live', word: 'Deploying' }) : stateHTML(st)}${a.exceptions.length ? ` <span class="tag warn" data-tip="${esc(a.exceptions[0].t)}">${ic('flag', 'sm')}</span>` : ''}</span>
					<span>${esc(a.server)}</span>
					<span class="num"><b>${live('arpm', a.id)}</b> <span class="muted">a min</span></span>
					<span class="tb7-bar"><span class="num">${live('amem', a.id)} <span class="muted">of ${fmtMb(appLimit(a))}</span></span>${meter((appMem(a) / appLimit(a)) * 100)}</span>
					<span>${d ? agoText(d.at) : '<span class="muted">Never</span>'}</span>
					<span class="tb7-a">${ic('right', 'sm muted')}</span>
				</a>`
			}).join('') || `<p class="empty" style="padding:18px">No app matches. <a class="link" href="#/new/app">Add one</a></p>`}
		</div>`
}

// ---------------------------------------------------------------- alerts
VIEWS.alerts = () => {
	if (list6()) return OLD7.alerts()
	const open = openProblems()
	const fixed = S.problems.filter((p) => S.fixed[p.id])
	const ended = [...fixed.map((p) => ({ t: p.title, how: S.fixed[p.id].text, at: Date.now(), id: p.id, ok: true })), ...S.alertsDone.map((x) => ({ t: x.title, how: x.how + ' Lasted ' + x.took + '.', at: x.at, id: x.id }))]
	return `<header><h1 class="h1">Alerts</h1><p class="lead">${open.length ? plural(open.length, 'thing') + ' need' + (open.length === 1 ? 's' : '') + ' you, each with its cause and its fix.' : 'Nothing needs you.'}</p></header>
		${sum7([['Open', open.length, open.length ? 'bad-t' : ''], ['Wake me', open.filter((p) => ALERT_WAKE_IDS.includes(p.id)).length], ['Waiting for your OK', S.suggestions.length], ['Ended, 7 days', ended.length]])}
		<div class="v7c" style="margin-top:24px">
			${open.length ? `<div class="h7-strips">${open.map((p) => `<section class="v7c-alert is-${p.tone === 'bad' ? 'bad' : 'warn'}">${problemHTML(p).replace(esc(p.title) + '</a>', esc(p.title) + '</a>' + alertLevelTag(p.id))}</section>`).join('')}</div>` : `<p class="v7c-fine">${dotFor('ok')}<b>All clear.</b><span>Stackstead is watching every app and server.</span></p>`}
			${S.suggestions.length ? `<section><div class="sec-h"><h2 class="h2">Waiting for your OK <span class="sub num">${S.suggestions.length}</span></h2></div><div class="h7-strips">${S.suggestions.map((s) => `<section class="h7-sugg">${ic('sparkle', 'brand-t')}<div><p class="t">${esc(s.title)}</p><p class="c">${esc(s.why)}</p></div><button class="btn ghost sm" data-act="decline" data-a="${s.id}">Not now</button><button class="btn primary sm" data-act="approve" data-a="${s.id}">Approve</button></section>`).join('')}</div></section>` : ''}
			<div class="v7-grid v7c-grid">
				<section>
					<div class="sec-h"><h2 class="h2">Ended <span class="sub num">${ended.length}</span></h2></div>
					<div class="tb7" style="--cols:minmax(0,1fr) 130px 120px">
						<div class="tb7-h" aria-hidden="true"><span>What</span><span>How loud</span><span>When</span></div>
						${ended.map((x) => `<div class="tb7-r"><span class="tb7-n">${ic('okc', x.ok ? 'ok-t' : 'muted')}<span><b>${esc(x.t)}</b><small>${esc(x.how)}</small></span></span><span>${ALERT_WAKE_IDS.includes(x.id) ? '<span class="tag bad">Wake me</span>' : '<span class="tag warn">Tell me today</span>'}</span><span>${x.ok ? 'Today' : when(x.at)}</span></div>`).join('')}
					</div>
				</section>
				<aside class="v7-side"><section>
					<div class="sec-h"><h2 class="h2">What raises an alert</h2><a class="more-link" href="#/settings/notify">Where they go ${ic('arrow', 'sm')}</a></div>
					<ul class="al7-rules">${[['An app or a part is down', 'After 3 failed checks, a minute apart'], ['A deploy failed', 'At once'], ['A part runs out of memory or keeps restarting', 'The 2nd time in an hour'], ['A disk passes 80%', 'With when it will be full'], ['A backup or a scheduled job failed or was missed', 'At once'], ['A certificate will not renew', '14 days before it ends']].map(([w, h]) => `<li><b>${w}</b><span>${h}</span></li>`).join('')}</ul>
					<p class="small muted" style="margin-top:10px">To email and Telegram. Quiet from 23:00 to 07:00 your time, except when something is down. Each app can change its own in Settings, Notifications.</p>
				</section></aside>
			</div>
		</div>`
}

// ---------------------------------------------------------------- backups
VIEWS.backups = () => {
	if (list6()) return OLD7.backups()
	const withData = S.apps.filter((a) => a.parts.some((p) => p.managed || p.diskGb))
	const noData = S.apps.filter((a) => !withData.includes(a))
	const total = sum(withData, (a) => sum(a.parts, (p) => p.diskGb || 0))
	return `<header class="row-flex" style="justify-content:space-between;align-items:flex-end;gap:12px">
			<div><h1 class="h1">Backups</h1><p class="lead">Every night at ${S.backups.at} your time, to ${esc(S.backups.store)}, kept ${S.backups.keep} nights.</p></div>
			<a class="btn" href="#/settings/backups">${ic('gear', 'sm')}Schedule and storage</a>
		</header>
		${sum7([['Last night', 'All finished', 'ok-t'], ['Apps backed up', withData.length], ['Their data', fmtGb(total)], ['In R2', fmtGb(S.backups.usedGb)]])}
		<div class="bk7-top">
			<div class="bk7-nights"><p class="lbl">The last 14 nights</p><div class="nights" style="gap:4px">${Array.from({ length: 14 }, (_, i) => `<i style="width:16px;height:30px" data-tip="${when(Date.now() - (14 - i) * DAY).replace(/ \d\d:\d\d$/, '')}: all ${withData.length} finished"></i>`).join('')}</div><p class="small muted">None missed. Last night every one finished by ${clock(S.backups.lastAt + 14 * MIN)}.</p></div>
			<div class="bk7-test">${ic('okc', 'ok-t')}<div><p class="t">Restore test passed, 3 days ago</p><p class="c">Telema’s PostgreSQL was restored into a throwaway copy, opened, and its 4 tables counted. Next in 4 days.</p></div></div>
		</div>
		<section style="margin-top:28px">
			<div class="sec-h"><h2 class="h2">What is backed up <span class="sub num">${withData.length}</span></h2></div>
			<div class="tb7" style="--cols:minmax(200px,1.3fr) minmax(200px,1.6fr) 110px 110px 250px">
				<div class="tb7-h" aria-hidden="true"><span>App</span><span>What</span><span>Last night</span><span>Size</span><span></span></div>
				${withData.map((a) => `<div class="tb7-r">
					<a class="tb7-n" href="#/app/${a.id}">${monoTile(a, 'xs')}<span><b>${esc(a.name)}</b></span></a>
					<span>${a.parts.filter((p) => p.managed || p.diskGb).map((p) => esc(p.name)).join(', ')}${a.parts.some((p) => p.kind === 'db' && p.managed && /PostgreSQL/.test(p.name)) ? '<small class="muted" style="display:block">PostgreSQL also keeps every change</small>' : ''}</span>
					<span>${S.bk[a.id] ? `<span class="tb7-bar"><span class="num">${Math.round(S.bk[a.id])}%</span>${meter(S.bk[a.id], 'brand')}</span>` : `${ic('check', 'sm ok-t')} ${clock(S.backups.lastAt + (a.name.length % 9) * MIN)}`}</span>
					<span class="num">${fmtMb(sum(a.parts, (p) => p.diskGb || 0) * 180)}</span>
					<span class="tb7-a"><button class="btn ghost sm" data-act="bkNow" data-a="${a.id}">Back up now</button><button class="btn ghost sm" data-act="bkRestore" data-a="${a.id}">Restore</button>${a.parts.some((p) => p.kind === 'db' && p.managed) ? `<button class="btn ghost icon sm" data-act="bkDownload" data-a="${a.id}" aria-label="Download a dump" data-tip="Download last night’s as a plain pg_dump file">${ic('download', 'sm')}</button>` : ''}</span>
				</div>`).join('')}
			</div>
			${noData.length ? `<p class="small muted" style="margin-top:10px">Nothing to back up for ${noData.map((a) => esc(a.name)).join(', ')}: they keep no data on the server.</p>` : ''}
		</section>`
}

// ---------------------------------------------------------------- activity
VIEWS.activity = () => {
	if (list6()) return OLD7.activity()
	const who = S.ui.actWho || 'all'
	const people = [...new Set(S.activity.map((e) => e.who))]
	const list = S.activity.filter((e) => who === 'all' || e.who === who)
	const icon = (e) => (e.who === 'Assistant' || (e.note || '').includes('approved') ? ic('sparkle', 'sm brand-t') : e.who === 'Stackstead' ? `<span class="logo" style="width:22px;height:22px;border-radius:6px">${LOGO}</span>` : e.who === 'GitHub' ? ic('github', 'sm') : `<span class="avatar" style="width:22px;height:22px;font-size:9.5px">${e.who.split(' ').map((x) => x[0]).join('').slice(0, 2)}</span>`)
	return `<header><h1 class="h1">Activity</h1><p class="lead">Who did what. Kept 90 days. Times in your time zone (${tzOffset()}).</p></header>
		<div class="v7-bar" style="margin-top:22px">${segHTML('actWho', [['all', 'Everyone'], ...people.slice(0, 5).map((p) => [p, p === S.me.name ? 'You' : p])], who, 'sm')}</div>
		<div class="tb7" style="--cols:34px minmax(0,1fr) 150px;margin-top:14px">
			${list.map((e) => `<div class="tb7-r"><span>${icon(e)}</span><span class="ac7"><span><b>${esc(e.who === S.me.name ? 'You' : e.who)}</b> ${esc(e.what)} <b>${esc(e.thing)}</b></span>${e.note ? `<small>${esc(e.note)}</small>` : ''}</span><span class="num" style="text-align:right">${when(e.at)}</span></div>`).join('')}
		</div>`
}
ACT.actWho = (w) => { S.ui.actWho = w; render() }

// ---------------------------------------------------------------- every deploy
VIEWS.deployments = () => {
	if (list6()) return OLD7.deployments()
	const runs = running()
	const ds = S.deployments.slice(0, 20)
	const failed = ds.filter((d) => d.status === 'failed').length
	return `<header><h1 class="h1">Deployments</h1><p class="lead">Every app, newest first. Times in your time zone (${tzOffset()}).</p></header>
		${sum7([['Deploying now', runs.length, runs.length ? 'brand-t' : ''], ['Today', ds.filter((d) => Date.now() - d.at < DAY).length], ['Failed', failed, failed ? 'bad-t' : '']])}
		<div class="tb7" style="--cols:22px minmax(160px,1fr) minmax(200px,2fr) 120px 110px 110px;margin-top:22px">
			<div class="tb7-h" aria-hidden="true"><span></span><span>App</span><span>Version</span><span>State</span><span>By</span><span>When</span></div>
			${ds.map((d) => { const a = appOf(d.app); const word = { running: 'Deploying', failed: 'Failed', live: 'Live', done: 'Replaced', cancelled: 'Cancelled' }[d.status]; return `<a class="tb7-r" href="#/deploy/${d.id}">
				<span>${depIcon(d)}</span>
				<span class="tb7-n">${monoTile(a, 'xs')}<span><b>${esc(a.name)}</b></span></span>
				<span style="min-width:0;overflow:hidden;text-overflow:ellipsis;white-space:nowrap"><span class="mono">${esc(d.commit)}</span> ${esc(d.msg)}</span>
				<span class="${d.status === 'failed' ? 'bad-t' : d.status === 'live' ? 'ok-t' : d.status === 'running' ? 'brand-t' : ''}">${word}${d.status === 'running' ? ' ' + live('elapsed', d.id) : ''}</span>
				<span>${esc(d.by === 'you' ? 'You' : d.by === 'push' ? 'A push' : d.by || 'You')}</span>
				<span>${agoText(d.at)}</span>
			</a>` }).join('')}
		</div>`
}
