// Servers, V7 (#1039): one server's page (the control server's too, with its
// update), the list of servers, and the settings layout every scope shares.
// The shapes are the ones the owner approved on an app: problems as one flat
// strip, four charts with the range, a table of what runs here beside what
// fills the disk, the facts as one strip; settings as Settings V7 lays them
// out. The first versions show with ?srv=6 in the address.

// ---------------------------------------------------------------- settings, any scope
/** Settings V7's layout for a scope with no parts: a rail of groups, every group on one page. */
function settingsPane7(scope, thing, base, secId, extra = {}, intro = '') {
	const all = SETTINGS[scope]
	const q = S.ui.sFind.trim().toLowerCase()
	const wide = !!q || S.ui.sOnly
	const changedIn = (sec) => (sec.custom ? 0 : sLines(scope, thing, sec).filter((l) => sChanged(scope, thing, l)).length)
	const total = sum(all, changedIn)
	const key = scope + '|' + (secId || '')
	if (S.ui.s7At !== key) { S.ui.s7At = key; afterRender.push(() => { const el = secId && document.getElementById('s7-' + secId); if (el) el.scrollIntoView({ block: 'start' }); s7Spy() }) } else afterRender.push(s7Spy)
	const says = (sec) => sec.tip || ''
	const body = all.map((sec) => {
		let rows
		if (sec.custom) { if (wide) return ''; rows = extra[sec.custom] ? extra[sec.custom]() : '' }
		else {
			let ls = sLines(scope, thing, sec)
			if (q) ls = ls.filter((l) => (l.label + ' ' + (l.tip || '') + ' ' + sec.name).toLowerCase().includes(q))
			if (S.ui.sOnly) ls = ls.filter((l) => sChanged(scope, thing, l))
			if (!ls.length) return ''
			rows = ls.map((l) => sLine(scope, thing, sec, l)).join('')
		}
		return `<section class="s7-sec ${sec.id === 'danger' ? 'is-danger' : ''}" id="s7-${sec.id}" data-sec="${sec.id}">
			<div class="s7-head"><h2 class="h2">${esc(sec.name)}</h2>${says(sec) ? `<p>${esc(says(sec))}</p>` : ''}</div>
			<div class="s7-card">${rows}</div>
		</section>`
	}).join('') || `<p class="empty">${S.ui.sOnly && !q ? 'Everything here is still on its default.' : 'No setting called that.'}${q ? ` <button class="link" data-act="askSetting" data-a="${esc(q)}">Ask the assistant</button>` : ''}</p>`
	return `<div class="s7">
		<aside class="s7-rail" aria-label="Settings">
			<label class="searchbox">${ic('search', 'sm')}<input id="sfind" class="input" placeholder="Find a setting" value="${esc(S.ui.sFind)}" data-in="sFind" aria-label="Find a setting"></label>
			<button class="s7-only" data-act="sOnly" aria-pressed="${!!S.ui.sOnly}"><span class="sw ${S.ui.sOnly ? 'on' : ''}" aria-hidden="true"></span>Only what I changed${total ? `<span class="tag brand num">${total}</span>` : ''}</button>
			<nav class="s7-things ${wide ? 'is-dim' : ''}"><div class="s7-gs flat">${all.map((sec) => `<button class="s7-g ${sec.id === 'danger' ? 'danger' : ''}" data-act="s7Go" data-a="${sec.id}" data-sec="${sec.id}">${ic(sec.icon, 'sm')}<span style="margin-left:8px">${esc(sec.name)}</span>${changedIn(sec) ? '<span class="chg"></span>' : ''}</button>`).join('')}</div></nav>
		</aside>
		<div class="s7-main">${intro ? `<header class="s7-top">${intro}</header>` : ''}${body}</div>
	</div>`
}

// ---------------------------------------------------------------- one server
const UPD_STEPS = [['Download ' , 12], ['Back up its own database', 35], ['Restart the control server', 70], ['Check every server’s helper', 100]]
BIND.upd7 = () => {
	const c = control(), p = S.updating || 0
	return UPD_STEPS.map(([n, at], i) => {
		const prev = i ? UPD_STEPS[i - 1][1] : 0
		const st = p >= at ? 'ok' : p >= prev ? 'run' : 'wait'
		return `<li class="is-${st}"><span class="m">${ic(st === 'ok' ? 'check' : st === 'run' ? 'spin' : 'clock', 'sm ' + (st === 'ok' ? 'ok-t' : st === 'run' ? 'brand-t spin' : 'muted'))}</span>${n === 'Download ' ? 'Download ' + esc(c.latest) : esc(n)}</li>`
	}).join('')
}
BIND.updpct = () => Math.round(S.updating || 0) + '%'

function srv7Cards(s) {
	const r = S.ui.range
	const fullIn = s.id === 'apps-01' ? (S.fixed['p-disk'] ? 'about 9 weeks' : 'about 21 days') : 'months'
	const card = (o) => `<article class="v7c-card ${o.bad ? 'is-bad' : ''}"><p class="k">${o.k}</p><p class="v num">${o.v}</p>${o.d ? `<span class="v7c-d ${o.warn ? 'is-bad' : ''}">${o.d}</span>` : '<span class="v7c-d"> </span>'}${o.chart}</article>`
	const ch = (id, get, o) => chart(id + r, get, { h: 64, at: rangeAt(r), ...o })
	return `<section class="v7c-how">
		<div class="sec-h"><h2 class="h2">How it is doing</h2>${segHTML('homeRange', [['live', 'Live'], ['24h', '24 hours'], ['7d', '7 days']], r, 'sm')}</div>
		<div class="v7c-charts">
			${card({ k: 'CPU', v: `<span data-b="scpu:${s.id}">${BIND.scpu(s.id)}</span><small>of ${s.vcpu} CPUs</small>`, d: 'Steady', chart: ch('s7c-' + s.id, () => history('scpu' + s.id, s.cpu, 3, r === 'live' ? 'live' : r), { color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => Math.round(v) + '%' }) })}
			${card({ k: 'Memory in use', v: `<span data-b="smem:${s.id}">${BIND.smem(s.id)}</span><small>of ${fmtMb(s.ramMb)}</small>`, d: V9 ? `${fmtMb(freeMb(s))} room for new apps, by real use` : `${fmtMb(freeMb(s))} free to set aside`, chart: ch('s7m-' + s.id, () => history('smem' + s.id, usedMb(s), usedMb(s) * 0.03, r === 'live' ? 'live' : r), { color: 'var(--ink-2)', fill: 'var(--fill)', max: s.ramMb * 1.05, limit: s.ramMb, fmt: fmtMb }) })}
			${card({ k: 'Disk', v: `${diskPct(s)}<small>% of ${s.diskGb} GB</small>`, d: `Full in ${fullIn}`, warn: diskPct(s) >= 80, bad: diskPct(s) >= 80, chart: ch('s7d-' + s.id, () => history('sdisk' + s.id, s.diskUsed, 0.4, r === 'live' ? '24h' : r), { color: diskPct(s) >= 80 ? 'var(--warn)' : 'var(--ink-2)', fill: 'var(--fill)', max: s.diskGb, limit: s.diskGb * 0.9, fmt: (v) => fmtGb(v) }) })}
			${card({ k: 'Network', v: `<span data-b="snet:${s.id}">${BIND.snet(s.id)}</span>`, d: 'In and out', chart: ch('s7n-' + s.id, () => history('snet' + s.id, s.net, 0.6, r === 'live' ? 'live' : r), { fmt: (v) => v.toFixed(1) + ' MB/s' }) })}
		</div>
	</section>`
}

function srv7Overview(s) {
	const apps = appsOn(s.id).slice().sort((x, y) => appLimit(y) - appLimit(x))
	const probs = S.problems.filter((p) => p.server === s.id)
	const disk = s.id === 'apps-01' ? [['Apps’ data', 61, 'var(--brand)'], ['Images kept for rolling back', 22, 'hsl(222 50% 70%)'], ['Logs', 6, 'var(--ink-3)'], ['Old images nothing uses', s.oldImagesGb, 'var(--warn)'], ['What Dokploy left', 11.6, 'var(--line-2)'], ['System', s.diskUsed - 61 - 22 - 6 - s.oldImagesGb - 11.6, 'var(--fill-2)']] : [['Apps’ data', s.diskUsed * 0.6, 'var(--brand)'], ['Images kept for rolling back', s.diskUsed * 0.2, 'hsl(222 50% 70%)'], ['Old images nothing uses', s.oldImagesGb, 'var(--warn)'], ['System', s.diskUsed * 0.2 - s.oldImagesGb, 'var(--fill-2)']]
	const fact = (k, v, n = '') => `<div><dt>${k}</dt><dd>${v}</dd>${n ? `<dd class="n">${n}</dd>` : ''}</div>`
	return `<div class="v7c">
		${probs.map((p) => `<section class="v7c-alert is-${S.fixed[p.id] ? 'done' : p.tone === 'bad' ? 'bad' : 'warn'}">${problemHTML(p)}</section>`).join('')}
		${srvUnreachable(s) ? `<section class="v7c-alert is-bad">${reachProblem(s)}</section>` : ''}
		${srv7Cards(s)}
		<div class="v7-grid v7c-grid">
			<section>
				<div class="sec-h"><h2 class="h2">What runs here <span class="sub num">${apps.length}</span></h2><button class="btn ghost sm" data-act="addTo" data-a="${s.id}">${ic('plus', 'sm')}Add an app here</button></div>
				<div class="tb7" style="--cols:minmax(160px,1.3fr) 90px minmax(160px,1.4fr) 70px 84px">
					<div class="tb7-h" aria-hidden="true"><span>App</span><span>Parts</span><span>${V9 ? 'Memory: uses · expected · cap' : 'Memory, used of set aside'}</span><span>Share</span><span></span></div>
					${apps.map((a) => {
						const pct = Math.round(((V9 ? appExpected(a) : appLimit(a)) / s.ramMb) * 100)
						return `<div class="tb7-r">
							<a class="tb7-n" href="#/app/${a.id}">${monoTile(a, 'xs')}<span><b>${esc(a.name)}</b>${needsYou(a) ? `<span class="count bad num" style="margin-left:6px">${needsYou(a)}</span>` : ''}</span></a>
							<span>${plural(a.parts.filter((p) => !p.external).length, 'part')}</span>
							${V9 ? `<span class="tb7-bar"><span class="num">${fmtMb(appMem(a))} · ${fmtMb(appExpected(a))} <span class="muted">· ${fmtMb(appLimit(a))}</span></span>${meter((appMem(a) / appExpected(a)) * 100)}</span>` : `<span class="tb7-bar"><span class="num">${fmtMb(appMem(a))} of ${fmtMb(appLimit(a))}</span>${meter((appMem(a) / appLimit(a)) * 100)}</span>`}
							<span class="num">${pct}%</span>
							<span class="tb7-a"><a class="btn ghost icon sm" href="#/app/${a.id}/logs" aria-label="Logs" data-tip="Its logs">${ic('logs', 'sm')}</a><div class="rel"><button class="btn ghost icon sm" data-act="menu" data-a="mv-${a.id}" aria-label="More">${ic('more')}</button>${S.ui.menu === 'mv-' + a.id ? `<div class="menu" style="right:0;top:34px"><p class="tiny muted" style="padding:4px 10px">Move to</p>${hosts().filter((h) => h.id !== s.id).map((h) => { const fits = freeMb(h) >= appLimit(a); return `<button class="${fits ? '' : 'dim'}" data-act="moveApp" data-a="${a.id}|${h.id}">${ic('arrow')}<span>${h.name}<small>${fits ? fmtMb(freeMb(h)) + ' free, fits' : 'Needs ' + fmtMb(appLimit(a)) + ', has ' + fmtMb(freeMb(h))}</small></span></button>` }).join('')}</div>` : ''}</div></span>
						</div>`
					}).join('') || `<p class="empty" style="padding:18px">Nothing runs here yet.</p>`}
				</div>
				${V9 ? `<p class="small muted" style="margin-top:10px"><span style="display:block">Room for new apps <b class="num" style="color:var(--ink)">${fmtMb(freeMb(s))}</b>: ${fmtMb(s.ramMb)} − ${fmtMb(s.sysMb)} for the system and builds − ${fmtMb(reservedMb(s) - s.sysMb)} the apps are expected to use. In use now ${fmtMb(usedMb(s))}.</span><span style="display:block">Expected follows each part's real use, adjusted every night without a restart (last 03:10, <a class="link" href="#/activity">Activity</a>). A part can grow to its cap while the server has memory spare.</span></p>` : ''}<p class="small muted" style="margin-top:10px;${V9 ? 'display:none' : ''}"><span style="display:block">Set aside ${fmtMb(reservedMb(s) - s.sysMb).replace(/ GB$/, s.ramMb >= 1000 && reservedMb(s) - s.sysMb >= 1000 ? '' : ' GB')} of ${fmtMb(s.ramMb)} · in use ${fmtMb(usedMb(s))}</span><span style="display:block">${fmtMb(Math.max(1024, s.ramMb / 10))} kept free for the system and builds.</span></p>
			</section>
			<aside class="v7-side">
				<section>
					<div class="sec-h"><h2 class="h2">What fills the disk</h2>${s.oldImagesGb ? `<button class="btn sm" data-act="cleanDisk" data-a="${s.id}">${ic('broom', 'sm')}Clear ${s.oldImagesGb} GB</button>` : ''}</div>
					<div class="sv7-disk">${disk.filter((d) => d[1] > 0).map(([n, g, c]) => `<i style="flex:0 0 ${(g / s.diskGb) * 100}%;background:${c}" data-tip="${esc(n)}: ${fmtGb(g)}"></i>`).join('')}</div>
					<ul class="sv7-legend">${disk.filter((d) => d[1] > 0).map(([n, g, c]) => `<li><i style="background:${c}"></i><span>${esc(n)}</span><span class="num">${fmtGb(g)}</span></li>`).join('')}<li class="free"><i></i><span>Free</span><span class="num">${fmtGb(s.diskGb - s.diskUsed)}</span></li></ul>
					<p class="small muted" style="margin-top:8px">The clean-up never touches data, volumes or the images kept for rolling back. What Dokploy left is not Stackstead’s to delete.</p>
				</section>
			</aside>
		</div>
		<section class="v7c-made"><h2 class="h2">What it is</h2><dl class="v7c-facts">
			${fact('Provider', `${esc(s.provider)} ${esc(s.plan)}`, `${esc(s.region)}, joined ${when(s.since)}`)}
			${fact('Machine', `${s.vcpu} vCPU, ${fmtMb(s.ramMb)}`, `${s.diskGb} GB disk, ${esc(s.arch)}`)}
			${fact('System', esc(s.os), 'Security updates at 03:00 your time')}
			${fact('Security', 'Firewall on, SSH keys only', `<a class="link" href="#/server/${s.id}/settings/security">Change</a>`)}
			${fact('Builds', sVal('server', s, SETTINGS.server[3].lines[0]) ? 'Run here, ' + fmtMb(s.buildMb) + ' each' : 'Run on apps-01', `<a class="link" href="#/server/${s.id}/settings/builds">Change</a>`)}
			${fact('Backups', 'The server itself needs none', 'Its apps’ data goes to R2 nightly')}
		</dl></section>
	</div>`
}

function ctl7Overview(s) {
	const upd = s.version !== s.latest
	const strip = S.updating
		? `<section class="sv7-upd is-run"><div class="sv7-upd-h">${ic('refresh', 'brand-t')}<div><p class="t">Updating Stackstead to ${esc(s.latest)} <span class="num" data-b="updpct:">${BIND.updpct()}</span></p><p class="c">About a minute. Your apps keep running; this page reconnects by itself.</p></div></div>
			<ol class="d7-steps sv7-steps" data-b="upd7:">${BIND.upd7()}</ol></section>`
		: upd ? `<section class="sv7-upd"><div class="sv7-upd-h">${ic('refresh', 'brand-t')}<div><p class="t">Stackstead ${esc(s.latest)} is ready</p><p class="c">You run ${esc(s.version)}. It fixes deploys that waited on GitHub’s checks for ever, and the proxy keeps request ids. About a minute; your apps keep running.</p></div>
			<span class="spacer"></span><button class="btn ghost sm ai" data-act="ask" data-a="Should I update Stackstead now?">${ic('sparkle', 'sm')}What changes?</button><button class="btn primary sm" data-act="updateNow">Update now</button></div></section>`
		: `<p class="v7c-fine">${dotFor('ok')}<b>Stackstead is up to date.</b><span>${esc(s.version)}, checked an hour ago. <a class="link" href="#/server/${s.id}/settings/updates">How updates arrive</a></span></p>`
	const fact = (k, v, n = '') => `<div><dt>${k}</dt><dd>${v}</dd>${n ? `<dd class="n">${n}</dd>` : ''}</div>`
	return `<div class="v7c">
		${strip}
		${srv7Cards(s)}
		<section>
			<div class="sec-h"><h2 class="h2">Servers it looks after <span class="sub num">${hosts().length}</span></h2><a class="btn ghost sm" href="#/new/server">${ic('plus', 'sm')}Add a server</a></div>
			<div class="tb7" style="--cols:minmax(160px,1.2fr) minmax(150px,1fr) 130px 110px 90px 40px">
				<div class="tb7-h" aria-hidden="true"><span>Server</span><span>State</span><span>Helper</span><span>Answers in</span><span>Apps</span><span></span></div>
				${hosts().map((h) => `<div class="tb7-r">
					<a class="tb7-n" href="#/server/${h.id}"><span class="s7ic">${ic('server', 'sm')}</span><span><b>${esc(h.name)}</b><small>${esc(h.provider)} ${esc(h.plan)}, ${esc(h.region)}</small></span></a>
					<span>${srvUnreachable(h) ? stateHTML({ tone: 'bad', word: 'Visitors cannot reach it' }) : stateHTML({ tone: h.status, word: h.status === 'warn' ? 'Disk ' + diskPct(h) + '% full' : 'Healthy' })}</span>
					<span class="num">${esc(s.version)}</span>
					<span class="num">${h.latency} ms</span>
					<span class="num">${appsOn(h.id).length}</span>
					<a class="tb7-a" href="#/server/${h.id}" aria-label="Open">${ic('right', 'sm muted')}</a>
				</div>`).join('')}
			</div>
		</section>
		<section class="v7c-made"><h2 class="h2">What it is</h2><dl class="v7c-facts">
			${fact('Stackstead', esc(s.version), upd ? esc(s.latest) + ' is ready' : 'Up to date')}
			${fact('Address', '<span class="mono">control.kraftysprouts.app</span>', 'HTTPS, renewed by itself')}
			${fact('Its own database', 'PostgreSQL 18, 1.4 GB', 'Apps, settings, history')}
			${fact('Its own backup', 'Last night, 03:30', 'To R2, kept 30 days · <a class="link" href="#/backups">Backups</a>')}
			${fact('Machine', `${esc(s.provider)} ${esc(s.plan)}`, `${s.vcpu} vCPU, ${fmtMb(s.ramMb)}, ${esc(s.region)}`)}
			${fact('Runs only Stackstead', 'No apps', 'A busy app can never slow the dashboard')}
		</dl></section>
	</div>`
}

function srv7Terminal(s) {
	const key = 'srv/' + s.id, T = term(key)
	if (!T.lines.length) T.lines.push({ c: 't', t: 'A shell on ' + s.name + ' as the stackstead user. Type help.' })
	afterRender.push(() => { const el = $('#term-in'); if (el) { el.focus({ preventScroll: true }); const b = $('#termbox'); if (b) b.scrollTop = b.scrollHeight } })
	const tries = [['docker ps', 'What runs here'], ['df -h', 'Disk'], ['free -m', 'Memory'], ['uptime', 'Load and uptime']]
	return `<div class="l7 t7">
		<aside class="l7-rail">
			<div class="sv7-warn">${ic('warn', 'sm warn-t')}<p>This is the server itself, under every app on it. What you do here goes around Stackstead, and nothing undoes it. Owners only.</p></div>
			<div class="l7-fs"><p class="l7-cap">Try</p>${tries.map(([c, w]) => `<button class="t7-try" data-act="t7Type" data-a="${esc(c)}"><code>${esc(c)}</code><span>${esc(w)}</span></button>`).join('')}</div>
			<p class="l7-note">Everything typed here is written to Activity. Terminals can be switched off in this server’s Settings, Security.</p>
		</aside>
		<section class="t7-panel">
			<div class="t7-top"><span class="t7-who">${ic('server', 'sm')}<b>${esc(s.name)}</b></span><span class="t7-st">${T.ended ? '<span class="off">○</span> Session ended' : '<span class="on">●</span> Connected · closes after 15 minutes without input'}</span><span class="spacer"></span><button class="t7-b" data-act="t7Clear" data-a="${key}">Clear</button>${T.ended ? '' : `<button class="t7-b" data-act="endSrvTerm" data-a="${key}">End</button>`}</div>
			<div class="t7-box" id="termbox" data-act="focusTerm">${T.lines.map((l) => `<div class="${l.c || ''}" style="white-space:pre-wrap">${esc(l.t)}</div>`).join('')}<div class="t7-in"><span class="g">stackstead@${esc(s.name)}:~$ </span><input id="term-in" data-enter="srvterm" data-key="${key}" autocomplete="off" spellcheck="false" aria-label="Command"></div></div>
		</section>
	</div>`
}

const server6 = VIEWS.server
VIEWS.server = (r) => {
	if (location.search.includes('srv=6')) return server6(r)
	const s = srvOf(r.id)
	if (!s) return VIEWS.notfound()
	const isCtl = s.role === 'control'
	// The control server has one more tab: its own Activity, the installation's (ctlact7.js, #1331).
	const tabs = isCtl ? [...SRV_TABS.slice(0, 2), ['activity', 'Activity'], ...SRV_TABS.slice(2)] : SRV_TABS
	const tab = tabs.some((t) => t[0] === r.tab) ? r.tab : 'overview'
	const noReach = srvUnreachable(s)
	const parts = [
		['Helper', 'ok', isCtl ? 'Stackstead ' + s.version : 'Connected, ' + s.latency + ' ms'],
		['Docker', 'ok', '28.1'],
		['Proxy', noReach ? 'bad' : 'ok', noReach ? 'Not reachable on 80 and 443' : 'Answers from outside'],
		['Firewall', 'ok', 'ufw: 22, 80, 443'],
		['Updates', 'ok', 'Installed last night'],
	]
	const state = noReach ? { tone: 'bad', word: 'Running, but visitors cannot reach it' } : S.updating && isCtl ? { tone: 'live', word: 'Updating' } : { tone: s.status, word: s.status === 'warn' ? 'Running, disk ' + diskPct(s) + '% full' : 'Healthy' }
	const body = tab === 'terminal' ? srv7Terminal(s) : tab === 'activity' ? ctl7Activity() : tab === 'settings' ? settingsPane7(isCtl ? 'control' : 'server', s, 'server/' + s.id + '/settings', r.sub) : isCtl ? ctl7Overview(s) : srv7Overview(s)
	return `
	<header class="app-head">
		<div class="app-id">${isCtl ? `<span class="logo" style="width:46px;height:46px;border-radius:13px">${LOGO}</span>` : `<span class="mono-tile lg" style="--h:220">${ic('server')}</span>`}<div style="min-width:0">
			<h1 class="h1">${esc(s.name)} ${stateHTML(state)}</h1>
			<p class="app-meta"><span>${isCtl ? 'Control server, runs Stackstead ' + esc(s.version) : plural(appsOn(s.id).length, 'app')}</span><span>${esc(s.provider)} ${esc(s.plan)}, ${esc(s.region)}</span><button class="mono" data-act="copy" data-what="Address" data-a="${s.ip}">${s.ip} ${ic('copy', 'sm')}</button></p>
			<p class="sv7-parts">${parts.map(([n, t, w]) => `<span>${dotFor(t)}<b>${n}</b><span class="muted">${w}</span></span>`).join('')}</p>
		</div></div>
		<div class="row-flex" style="gap:8px">
			<button class="btn ghost ai" data-act="ask" data-a="${isCtl ? 'Is the control server healthy?' : 'What fills the disk on ' + s.name + '?'}">${ic('sparkle')}<span class="lbl-s">Ask</span></button>
			${isCtl && s.version !== s.latest && !S.updating ? `<button class="btn primary" data-act="updateNow">${ic('refresh')}Update to ${esc(s.latest)}</button>` : ''}
		</div>
	</header>
	<nav class="tabs">${tabs.map(([k, l]) => `<a href="#/server/${s.id}${k === 'overview' ? '' : '/' + k}" class="${tab === k ? 'on' : ''}">${l}</a>`).join('')}</nav>
	<div class="tab-body">${body}</div>`
}

// ---------------------------------------------------------------- the list
const servers6 = VIEWS.servers
VIEWS.servers = () => {
	if (location.search.includes('srv=6')) return servers6()
	const c = control()
	const all = [c, ...hosts()]
	const setAside = sum(hosts(), (h) => reservedMb(h)), ram = sum(hosts(), (h) => h.ramMb)
	return `<header class="row-flex" style="justify-content:space-between;align-items:flex-end;gap:12px">
			<div><h1 class="h1">Servers</h1><p class="lead">The control server runs Stackstead; your apps run on the others.</p></div>
			<a class="btn primary" href="#/new/server">${ic('plus')}Add a server</a>
		</header>
		<dl class="d7-sum sv7-sum">
			<div><dt>Servers</dt><dd class="num">${all.length}</dd></div>
			<div><dt>Apps</dt><dd class="num">${S.apps.length}</dd></div>
			<div><dt>Memory set aside</dt><dd class="num">${fmtMb(setAside)} <small class="muted">of ${fmtMb(ram)}</small></dd></div>
			<div><dt>Needs you</dt><dd class="num ${all.some((s) => s.status === 'warn' || srvUnreachable(s)) ? 'warn-t' : ''}">${all.filter((s) => s.status === 'warn' || srvUnreachable(s)).length}</dd></div>
		</dl>
		<div class="tb7" style="--cols:minmax(200px,1.4fr) minmax(170px,1.2fr) 70px minmax(110px,1fr) minmax(110px,1fr) minmax(110px,1fr) 40px;margin-top:22px">
			<div class="tb7-h" aria-hidden="true"><span>Server</span><span>State</span><span>Apps</span><span>CPU</span><span>Memory set aside</span><span>Disk</span><span></span></div>
			${all.map((s) => {
				const isC = s === c
				const st = srvUnreachable(s) ? { tone: 'bad', word: 'Visitors cannot reach it' } : isC && S.updating ? { tone: 'live', word: 'Updating' } : { tone: s.status, word: s.status === 'warn' ? 'Disk ' + diskPct(s) + '% full' : 'Healthy' }
				return `<div class="tb7-r">
					<a class="tb7-n" href="#/server/${s.id}">${isC ? `<span class="logo" style="width:22px;height:22px;border-radius:6px">${LOGO}</span>` : `<span class="s7ic">${ic('server', 'sm')}</span>`}<span><b>${esc(s.name)}</b><small>${isC ? 'Control, Stackstead ' + esc(s.version) : esc(s.provider) + ' ' + esc(s.plan) + ', ' + esc(s.region)}</small></span></a>
					<span>${stateHTML(st)}${isC && s.version !== s.latest && !S.updating ? ' <span class="tag brand">Update</span>' : ''}</span>
					<span class="num">${isC ? '<span class="muted">None</span>' : appsOn(s.id).length}</span>
					<span class="tb7-bar"><span class="num" data-b="scpu:${s.id}">${BIND.scpu(s.id)}</span>${meter(s.cpu)}</span>
					<span class="tb7-bar"><span class="num">${memPct(s)}%</span>${meter(memPct(s))}</span>
					<span class="tb7-bar"><span class="num ${diskPct(s) >= 80 ? 'warn-t' : ''}">${diskPct(s)}%</span>${meter(diskPct(s))}</span>
					<a class="tb7-a" href="#/server/${s.id}" aria-label="Open">${ic('right', 'sm muted')}</a>
				</div>`
			}).join('')}
		</div>`
}
