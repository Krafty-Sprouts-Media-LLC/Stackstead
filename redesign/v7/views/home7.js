// Home, V7 (#1039). v6's content in the shape the owner approved for an app's
// Overview: one sentence; what needs you as flat strips, first; four charts
// with the range; where everything runs beside what is happening now; the
// rest (the Stackstead way, backups, Stackstead itself) as one strip of facts.
// The first version shows with ?home=6 in the address.

const home6 = VIEWS.home
VIEWS.home = () => {
	if (location.search.includes('home=6')) return home6()
	const ps = openProblems(), n = ps.length
	const runs = running()
	const r = S.ui.range
	const parts = sum(S.apps, (a) => a.parts.length)
	const test01 = srvOf('test-01')
	const head = n ? `${S.apps.length} apps are running. <span>${n === 1 ? 'One thing needs you.' : n + ' things need you.'}</span>` : `Everything is running. <span>Nothing needs you.</span>`

	const strips = [
		...S.problems.map((p) => `<section class="v7c-alert is-${S.fixed[p.id] ? 'done' : p.tone === 'bad' ? 'bad' : 'warn'}">${problemHTML(p)}</section>`),
		...S.suggestions.map((s) => `<section class="h7-sugg">${ic('sparkle', 'brand-t')}<div><p class="t">${esc(s.title)}</p><p class="c">${esc(s.why)}</p></div><button class="btn ghost sm" data-act="decline" data-a="${s.id}">Not now</button><button class="btn primary sm" data-act="approve" data-a="${s.id}">Approve</button></section>`),
		...(appsOn('test-01').length ? [] : [`<section class="e7o">${ic('server', 'sm')}<p><b>test-01 joined ${agoText(test01.since)} and has nothing on it</b><span class="muted"> · 1 vCPU and 1 GB: room for a small app. Builds for it run on apps-01.</span></p><button class="btn sm" data-act="addTo" data-a="test-01">${ic('plus', 'sm')}Add its first app</button></section>`]),
	].join('')

	const card = (o) => `<article class="v7c-card ${o.bad ? 'is-bad' : ''}"><p class="k">${o.k}</p><p class="v num">${o.v}</p><span class="v7c-d ${o.warn ? 'is-bad' : ''}">${o.d}</span>${o.n ? `<p class="n">${o.n}</p>` : ''}${chart(o.id + r, o.get, { h: 64, at: rangeAt(r), ...o.c })}</article>`
	const charts = `<section class="v7c-how">
		<div class="sec-h"><h2 class="h2">How everything is doing</h2>${segHTML('homeRange', [['live', 'Live'], ['24h', '24 hours'], ['7d', '7 days']], r, 'sm')}</div>
		<div class="v7c-charts">
			${card({ k: 'Requests a minute, every app', v: live('rpm'), d: ic('trendUp', 'sm') + '6% above yesterday', id: 'h7-req', get: r === 'live' ? () => S.traffic : () => history('traffic', 24, 3, r), c: { fmt: (v) => fmtNum(v * 60) + ' a minute' } })}
			${card({ k: 'Failed', v: `${live('failpct')}<small>%</small>`, d: 'Most on Telema’s /api/clusters', warn: true, id: 'h7-err', get: () => history('h7err', 0.2, 0.08, r === 'live' ? '24h' : r), c: { color: 'var(--ink-3)', fill: 'var(--fill)', fmt: (v) => v.toFixed(2) + '%' } })}
			${card({ k: 'Half answer within', v: `${live('p50')}<small>ms</small>`, d: 'Slowest: Countlytics, 210 ms', id: 'h7-ms', get: () => history('h7ms', 86, 6, r === 'live' ? '24h' : r), c: { color: 'var(--ink-2)', fill: 'var(--fill)', fmt: (v) => Math.round(v) + ' ms' } })}
			${card({ k: 'Up, last 30 days', v: `99.98<small>%</small>`, d: `almanica, 2 min, ${when(Date.now() - 2 * DAY)}`, id: 'h7-up', get: () => history('h7up', 100, 0.01, '7d').map((v, i) => (i === 70 ? 99.2 : Math.min(100, v))), c: { color: 'var(--ok)', fill: 'var(--ok-soft)', max: 100.4, fmt: (v) => v.toFixed(2) + '% up' } })}
		</div>
	</section>`

	const fleet = `<section>
		<div class="sec-h"><h2 class="h2">Where everything runs <span class="sub num">${hosts().length + 1} servers</span> ${hint('Each server, with one block per app sized by the memory set aside for it. The stripes inside a block are its parts; databases are darker. Point at a block for its parts; click to open the app.')}</h2><a class="btn ghost sm" href="#/new/server">${ic('plus', 'sm')}Add a server</a></div>
		<div class="fleet">
			<div class="host">
				<a class="host-name" href="#/server/control-01"><span class="mono-tile sm" style="--h:222;background:var(--ink);color:var(--bg)">${LOGO.replace('<svg', '<svg width="15" height="15"')}</span><span><b>control-01</b><span>Runs Stackstead</span></span></a>
				<div><div class="lane ctl-lane"><span class="sys" style="width:${(control().sysMb / control().ramMb) * 100}%"></span></div><p class="lane-names"><span class="muted">Stackstead ${esc(control().version)}, its database, the dashboard</span></p></div>
				<div class="host-nums"><div data-b="hcpu:control-01">${BIND.hcpu('control-01')}</div></div>
			</div>
			${hosts().map((s) => `<div class="host">
				<a class="host-name" href="#/server/${s.id}">${dotFor(srvUnreachable(s) ? 'bad' : s.status)}<span><b>${s.name}</b><span>${s.region}, ${s.vcpu} vCPU, ${fmtMb(s.ramMb)}</span></span></a>
				<div>${laneHTML(s)}
					${(() => {
						// v8 (apps at scale): the apps that need you, then the biggest, up to 5, then "+N more";
						// and "free" says what it is: memory not yet set aside for any app.
						const all = appsOn(s.id)
						const bad = (a) => a.parts.some((p) => p.status === 'failing')
						const shown = V8 ? all.slice().sort((x, y) => bad(y) - bad(x) || appLimit(y) - appLimit(x)).slice(0, 5) : all
						const rest = all.length - shown.length
						const names = shown.map((a) => `<a href="#/app/${a.id}" data-float="app|${a.id}"><i class="sw" style="--h:${a.hue}" aria-hidden="true"></i>${bad(a) ? dotFor('bad') : running().some((d) => d.app === a.id) ? dotFor('live') : ''}${esc(a.name)} <span class="pc">${a.parts.length}</span></a>`).join('')
						return `<p class="lane-names">${names || `<button class="link" data-act="addTo" data-a="${s.id}">Empty. Add its first app</button>`}
							${rest > 0 ? `<a class="link" href="#/server/${s.id}">+ ${rest} more</a>` : ''}
							<span class="muted">${V8 ? fmtMb(freeMb(s)) + ' left to set aside' : fmtMb(freeMb(s)) + ' free'}</span></p>`
					})()}</div>
				<div class="host-nums"><div data-b="hcpu:${s.id}">${BIND.hcpu(s.id)}</div><div data-b="hmem:${s.id}">${BIND.hmem(s.id)}</div><div data-b="hdisk:${s.id}">${BIND.hdisk(s.id)}</div></div>
			</div>`).join('')}
		</div>
	</section>`

	const now = `<aside class="v7-side"><section>
		<div class="sec-h"><h2 class="h2">Now</h2><a class="more-link" href="#/activity">All activity ${ic('arrow', 'sm')}</a></div>
		${runs.map((d) => `<div class="h7-run"><div class="row-flex" style="justify-content:space-between;flex-wrap:nowrap;gap:10px"><a href="#/app/${d.app}/deployments"><b>${esc(appOf(d.app).name)}</b> <span class="muted">is deploying <span class="mono">${esc(d.commit)}</span></span></a><span class="mono small muted">${live('elapsed', d.id)}</span></div>${live('runbar', d.id)}</div>`).join('')}
		<ol class="v7-time">${S.activity.slice(0, 7).map((e) => `<li><span class="ic">${ic('dot' in ICONS ? 'dot' : 'check', 'sm muted')}</span><a href="#/activity"><b>${esc(e.thing)}</b><span>${esc(e.who === S.me.name ? 'You' : e.who)} ${esc(e.what.replace(/ (of|on|to|in)$/, ''))}</span></a><time>${clock(e.at)}</time></li>`).join('')}</ol>
	</section></aside>`

	const exc = S.apps.filter((a) => a.exceptions.length)
	const todoLeft = sum(S.apps, (a) => a.todo.filter((t) => !t.done).length)
	const following = S.apps.filter((a) => !a.exceptions.length && !a.todo.some((t) => !t.done)).length
	const c = control()
	const fact = (k, v, nn = '') => `<div><dt>${k}</dt><dd>${v}</dd>${nn ? `<dd class="n">${nn}</dd>` : ''}</div>`
	const facts = `<section class="v7c-made"><h2 class="h2">And the rest</h2><dl class="v7c-facts">
		${fact('Backups', 'Every night finished', `Last ${clock(S.backups.lastAt + 14 * MIN)}, next ${S.backups.at} · <a class="link" href="#/backups">Backups</a>`)}
		${fact('The Stackstead way', `${following} of ${S.apps.length} apps follow it`, `${todoLeft} To do left${exc.length ? ', ' + plural(exc.length, 'exception') : ''}`)}
		${fact('Stackstead', esc(c.version), S.updating ? 'Updating, ' + Math.round(S.updating) + '%' : c.version !== c.latest ? `${esc(c.latest)} is ready · <button class="link" data-act="updateNow">Update now</button>` : 'Up to date')}
		${fact('Certificates', 'All valid', 'Next renews in 41 days, by itself')}
		${fact('Apps and parts', `${S.apps.length} apps, ${parts} parts`, `On ${hosts().length} servers · <a class="link" href="#/apps">Apps</a>`)}
	</dl></section>`

	return `<div class="v7c h7">
		<header class="h7-head"><h1 class="h7-say">${head}</h1><p class="lead">Their ${parts} parts on ${hosts().length} servers answered <b class="num">${live('rpm')}</b> requests in the last minute.</p></header>
		${strips ? `<div class="h7-strips">${strips}</div>` : ''}
		${charts}
		<div class="v7-grid v7c-grid">${fleet}${now}</div>
		${facts}
	</div>`
}
