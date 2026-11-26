// Alerts, Backups, Deployments, Activity, Settings, and the page for an address
// that leads nowhere.

/** Outages and data at risk wake someone; the rest is read today. */
const ALERT_WAKE_IDS = ['p-oom', 'r1']
const alertLevelTag = (id) => (ALERT_WAKE_IDS.includes(id) ? '<span class="tag bad" style="margin-left:6px">Wake me</span>' : '<span class="tag warn" style="margin-left:6px">Tell me today</span>')

VIEWS.alerts = () => {
	const open = openProblems()
	const fixed = S.problems.filter((p) => S.fixed[p.id])
	return `<header><h1 class="h1">Alerts</h1><p class="lead">${open.length ? plural(open.length, 'thing') + ' need' + (open.length === 1 ? 's' : '') + ' you, each with its cause and its fix.' : 'Nothing needs you.'}</p></header>
	<section class="sec" style="margin-top:22px"><h2 class="h2">Open <span class="sub num">${open.length}</span></h2>${open.map((p) => problemHTML(p).replace(esc(p.title) + '</a>', esc(p.title) + '</a>' + alertLevelTag(p.id))).join('') || '<p class="empty">All clear.</p>'}</section>
	${S.suggestions.length ? `<section class="sec"><h2 class="h2">Waiting for your OK ${hint('Changes the assistant would make. Nothing happens until you press Approve; what you approve is in Activity.')}</h2>${S.suggestions.map((s) => `<div class="sugg" style="margin-top:10px">${ic('sparkle')}<div class="w"><b>${esc(s.title)}</b><span>${esc(s.why)}</span></div><button class="btn ghost sm" data-act="decline" data-a="${s.id}">Not now</button><button class="btn brand sm" data-act="approve" data-a="${s.id}">Approve</button></div>`).join('')}</section>` : ''}
	<section class="sec"><h2 class="h2">Ended</h2>
		<div class="lines" style="margin-top:6px">${fixed.map((p) => `<div class="line">${ic('okc', 'ok-t')}<div style="flex:1"><b style="font-weight:500">${esc(p.title)}</b>${alertLevelTag(p.id)}<p class="small muted">${esc(S.fixed[p.id].text)}</p></div><span class="small muted">today</span></div>`).join('')}${S.alertsDone.map((x) => `<div class="line">${ic('okc', 'muted')}<div style="flex:1;min-width:0"><b style="font-weight:500">${esc(x.title)}</b>${alertLevelTag(x.id)}<p class="small muted">${esc(x.how)} Lasted ${x.took}.</p></div><span class="small muted" style="white-space:nowrap">${when(x.at)}</span></div>`).join('')}</div>
	</section>
	<section class="sec"><div class="sec-h"><h2 class="h2">What raises an alert</h2><a class="more-link" href="#/settings/notify">Where they go ${ic('arrow', 'sm')}</a></div>
		<div class="lines">${[['An app or a part is down', 'After 3 failed checks, a minute apart'], ['A deploy failed', 'At once'], ['A part runs out of memory or keeps restarting', 'After the 2nd time in an hour'], ['A disk passes 80%', 'With when it will be full'], ['A backup or a scheduled job failed or was missed', 'At once'], ['A certificate will not renew', '14 days before it ends']].map(([w, h]) => `<div class="kv"><span style="color:var(--ink)">${w}</span><span class="muted" style="font-weight:400">${h}</span></div>`).join('')}</div>
		<p class="small muted" style="margin-top:8px">To email and Telegram. Quiet from 23:00 to 07:00 your time (${tzOffset()}), except when something is down. Each app can change its own under Settings, Notifications.</p>
	</section>`
}

S.bk = {}
ACT.bkNow = (id) => {
	if (S.bk[id]) return
	S.bk[id] = 1
	const step = () => { S.bk[id] = Math.min(100, S.bk[id] + rnd(9, 20)); if (S.bk[id] >= 100) { delete S.bk[id]; toast(appOf(id).name + ' backed up', 'Now, to R2. Kept 14 nights like the nightly ones.'); render(); return } render(); setTimeout(step, 450) }
	render(); setTimeout(step, 450)
}
ACT.bkRestore = (id) => {
	const a = appOf(id)
	S.ui.restoreTo = 'test'
	confirmBox({
		title: 'Restore ' + a.name + ' from last night?', cta: 'Restore into a test copy',
		body: 'Last night’s backup, from ' + clock(S.backups.lastAt) + '. Into a test copy first: it opens beside the live one at <b>restore-' + a.id + '.kraftysprouts.app</b>, so you can look before anything changes. Replacing the live data is one more step from there, after a snapshot.',
		run: () => { toast('Restoring into a test copy', 'About 2 minutes. It appears under ' + a.name + ' as an environment.', 'brand'); log(S.me.name, 'restored a test copy of', a.name, 'from last night') },
	})
}
ACT.bkDownload = (id) => { const a = appOf(id); toast('Downloading ' + a.id + '-pg-' + new Date().toISOString().slice(0, 10) + '.dump', 'A plain pg_dump file: load it with pg_restore anywhere.') }
VIEWS.backups = () => {
	const withData = S.apps.filter((a) => a.parts.some((p) => p.managed || p.diskGb))
	const noData = S.apps.filter((a) => !withData.includes(a))
	const total = sum(withData, (a) => sum(a.parts, (p) => p.diskGb || 0))
	return `<header><h1 class="h1">Backups</h1><p class="lead">Every night at ${S.backups.at} your time, to ${esc(S.backups.store)}, kept ${S.backups.keep} nights. Last night every one finished by ${clock(S.backups.lastAt + 14 * MIN)}.</p></header>
	<section style="margin-top:24px" class="row-flex">
		<div class="nights" style="gap:4px">${Array.from({ length: 14 }, (_, i) => `<i style="width:16px;height:30px" data-tip="${when(Date.now() - (14 - i) * DAY).replace(/ \d\d:\d\d$/, '')}: all ${withData.length} finished"></i>`).join('')}</div>
		<span class="small muted" style="margin-left:8px">14 nights, none missed. ${fmtGb(S.backups.usedGb)} in R2.</span>
	</section>
	<div class="sugg" style="margin-top:18px;background:var(--ok-soft)">${ic('okc', 'ok-t')}<div class="w"><b>Restore test passed, 3 days ago</b><span>Telema’s PostgreSQL was restored into a throwaway copy, opened, and its 4 tables counted. Next in 4 days.</span></div></div>
	<section class="sec"><div class="sec-h"><h2 class="h2">What is backed up <span class="sub">${withData.length} apps, ${fmtGb(total)}</span></h2><a class="more-link" href="#/settings/backups">Schedule and storage ${ic('arrow', 'sm')}</a></div>
		<div class="lines">${withData.map((a) => `<div class="line" style="flex-wrap:wrap">${monoTile(a, 'sm')}
			<div style="flex:1;min-width:200px"><a href="#/app/${a.id}"><b>${esc(a.name)}</b></a><p class="small muted">${a.parts.filter((p) => p.managed || p.diskGb).map((p) => p.name + (p.diskGb ? ' ' + fmtGb(p.diskGb) : '')).join(', ')}</p></div>
			${S.bk[a.id] ? `<span style="width:160px">${meter(S.bk[a.id], 'brand')}</span><span class="small muted num">${Math.round(S.bk[a.id])}%</span>` : `<span class="small muted hide-s">${clock(S.backups.lastAt + (a.name.length % 9) * MIN)}, ${fmtMb(sum(a.parts, (p) => p.diskGb || 0) * 180)}</span>`}
			<span class="row-flex" style="gap:4px"><button class="btn ghost sm" data-act="bkNow" data-a="${a.id}">Back up now</button><button class="btn ghost sm" data-act="bkRestore" data-a="${a.id}">Restore</button>${a.parts.some((p) => p.kind === 'db' && p.managed) ? `<button class="btn ghost icon sm" data-act="bkDownload" data-a="${a.id}" aria-label="Download a dump" data-tip="Download last night’s as a plain pg_dump file">${ic('download')}</button>` : ''}</span>
		</div>`).join('')}</div>
		${noData.length ? `<p class="small muted" style="margin-top:10px">Nothing to back up for ${noData.map((a) => a.name).join(', ')}: they keep no data on the server.</p>` : ''}
	</section>`
}

VIEWS.deployments = () => {
	const runs = running()
	return `<header><h1 class="h1">Deployments</h1><p class="lead">Every app, newest first. Times in your time zone (${tzOffset()}).</p></header>
	<div style="margin-top:14px">${S.deployments.slice(0, 20).map((d) => depRow(d, false, true)).join('')}</div>`
}

VIEWS.activity = () => `<header><h1 class="h1">Activity</h1><p class="lead">Who did what. Kept 90 days. Times in your time zone (${tzOffset()}).</p></header>
	<div class="lines" style="margin-top:18px">${S.activity.map((e) => `<div class="line" style="align-items:flex-start">${e.who === 'Assistant' || (e.note || '').includes('approved') ? ic('sparkle', 'brand-t') : e.who === 'Stackstead' ? `<span class="logo" style="width:22px;height:22px;border-radius:7px">${LOGO}</span>` : e.who === 'GitHub' ? ic('github') : `<span class="avatar" style="width:22px;height:22px;font-size:9.5px">${e.who.split(' ').map((x) => x[0]).join('').slice(0, 2)}</span>`}
		<div style="flex:1;min-width:0"><p><b style="font-weight:500">${esc(e.who)}</b> ${esc(e.what)} <b style="font-weight:500">${esc(e.thing)}</b></p><p class="small muted">${esc(e.note || '')}</p></div><span class="small muted" style="white-space:nowrap">${when(e.at)}</span></div>`).join('')}</div>`

VIEWS.settings = (r) => `<header><h1 class="h1">Settings</h1><p class="lead">The workspace, its people, and where alerts go. Each app, server and the control server has its own Settings tab.</p></header>
	<div style="margin-top:24px">${settingsPane('workspace', S.workspace, 'settings', r.id, { people: peopleHTML })}</div>`
function peopleHTML() {
	return `<div class="lines" style="margin-top:6px">${S.people.map((p) => `<div class="line"><span class="avatar">${p.name.split(' ').map((x) => x[0]).join('')}</span><div style="flex:1;min-width:0"><b style="font-weight:500">${esc(p.name)}</b><p class="small muted">${esc(p.email)}</p></div>${p.twoStep ? '<span class="tag ok">Two-step on</span>' : '<span class="tag warn" data-tip="Developers can still deploy; owners must use it">Two-step off</span>'}<span class="small" style="width:80px;text-align:right">${p.role}</span></div>`).join('')}</div>
		<div class="row-flex" style="margin-top:12px"><input class="input" id="invite" style="max-width:300px" placeholder="name@kraftysprouts.com"><button class="btn" data-act="invite">Invite</button></div>`
}
ACT.invite = () => { const v = $('#invite').value.trim(); if (!v.includes('@')) return $('#invite').focus(); toast('Invitation sent to ' + v, 'As a Developer: can deploy and read logs, cannot delete.'); $('#invite').value = '' }

VIEWS.notfound = () => `<div class="empty" style="padding-top:80px"><p class="h2" style="justify-content:center">Nothing lives at this address</p><p style="margin-top:8px">It may have been removed, or the link was mistyped.</p><p style="margin-top:16px"><a class="btn" href="#/">Back to Home</a></p></div>`
VIEWS.new.narrow = false
