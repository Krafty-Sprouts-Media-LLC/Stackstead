// The sidebar, V7 (#1039; the owner, 2026-11-30: "its sidebar redesign i asked").
// Same frame and place; what is in it, rethought:
//   - what you work on is in it, not only where it is: your apps, each with
//     its state, and your servers, the control server among them with its
//     Update; the "control-01" row at the bottom goes;
//   - one row for Find and New, so the list starts higher;
//   - the groups say what they hold: Apps, Servers, then the workspace's own
//     pages; "Infrastructure", "Watching" and a "Help" group of one go;
//   - nothing twice: the Assistant stays in the top bar (and Ctrl J), so its
//     sidebar row goes; Settings sits with your name at the foot.
// The first sidebar shows with ?side=6 in the address.

ACT.sideMore = (k) => { S.ui.sideMore = S.ui.sideMore || {}; S.ui.sideMore[k] = !S.ui.sideMore[k]; chrome() }

function sideV7() {
	const probs = openProblems().length
	const runs = running()
	const ar = area()
	const navA = (to, icon, label, extra = '') => `<a href="#/${to}" class="${ar === (to || 'home') ? 'on' : ''}">${ic(icon)}<span>${label}</span>${extra}</a>`
	const more = S.ui.sideMore || {}
	const curApp = R.name === 'app' ? R.id : null
	const curSrv = R.name === 'server' ? R.id : null

	// Apps: the ones that need you first, then the rest by name; five shown.
	const apps = [...S.apps].sort((x, y) => needsYou(y) - needsYou(x) || x.name.localeCompare(y.name))
	const showA = more.apps && !V8 ? apps : apps.slice(0, 5)
	const appRow = (a) => {
		const n = needsYou(a), st = appState(a), dep = runs.some((d) => d.app === a.id)
		const mark = dep ? `<span class="s7m live" data-tip="Deploying">${ic('spin', 'sm')}</span>` : n ? `<span class="count bad num" data-tip="${n} ${n === 1 ? 'thing needs' : 'things need'} you">${n}</span>` : `<span class="s7m">${dotFor(st.tone)}</span>`
		return `<a href="#/app/${a.id}" class="s7i ${curApp === a.id ? 'on' : ''}">${monoTile(a, 'xs')}<span>${esc(a.name)}</span>${mark}</a>`
	}

	// Servers: the control server first, then the others.
	const c = control()
	const srvRow = (s) => {
		const isC = s === c
		const upd = isC && c.version !== c.latest && !S.updating
		const pct = isC ? null : memPct(s)
		const mark = isC && S.updating ? `<span class="s7m live" data-b="updpct:">${Math.round(S.updating)}%</span>` : upd ? '<span class="tag brand">Update</span>' : pct != null && pct >= 85 ? `<span class="s7m warn-t num" data-tip="Memory set aside">${pct}%</span>` : `<span class="s7m">${dotFor(srvUnreachable(s) ? 'bad' : s.status === 'warn' ? 'warn' : 'ok')}</span>`
		return `<a href="#/server/${s.id}" class="s7i ${curSrv === s.id ? 'on' : ''}"><span class="s7ic">${ic('server', 'sm')}</span><span>${esc(s.name)}${isC ? '<small>Control</small>' : ''}</span>${mark}</a>`
	}
	const servers = [c, ...hosts()]

	return `
		<div class="ws s7ws">
			<span class="logo">${LOGO}</span><span style="min-width:0;flex:1;text-align:left"><b>${esc(S.workspace.name)}</b><span>Stackstead, self-hosted</span></span>
		</div>
		<div class="s7top">
			<button class="find" data-act="palette">${ic('search', 'sm')}<span class="fl">Find</span><span class="kbd">Ctrl K</span></button>
			<div class="rel">
				<button class="btn primary icon s7new" data-act="menu" data-a="new" aria-label="New" data-tip="New: an app, a server, a database">${ic('plus')}</button>
				${S.ui.menu === 'new' ? `<div class="menu" style="right:0;top:42px;width:260px">
					<a href="#/new/app" data-act="closeMenu">${ic('apps')}<span>App<small>From a GitHub repository</small></span></a>
					<a href="#/new/server" data-act="closeMenu">${ic('server')}<span>Server<small>Join one with a single command</small></span></a>
					<button data-act="newDb">${ic('database')}<span>Database for an app<small>PostgreSQL, Redis, Valkey</small></span></button>
				</div>` : ''}
			</div>
		</div>
		<nav class="nav s7nav" aria-label="Main">
			${navA('', 'home', 'Home')}
			${navA('deployments', 'rocket', 'Deployments', runs.length ? `<span class="count brand num">${runs.length}</span>` : '')}
			${navA('alerts', 'bell', 'Alerts', probs ? `<span class="count bad num">${probs}</span>` : '')}

			<div class="s7h"><a href="#/apps" class="${ar === 'apps' && !curApp ? 'on' : ''}">Apps <span class="num">${S.apps.length}</span></a></div>
			${showA.map(appRow).join('')}
			${apps.length > 5 ? (V8
				// v8 (apps at scale): the rest of the list is the Apps page, never unfolded here.
				? `<a class="s7more" href="#/apps">All ${apps.length} apps ${ic('arrow', 'sm')}</a>`
				: `<button class="s7more" data-act="sideMore" data-a="apps">${more.apps ? 'Fewer' : 'All ' + apps.length + ' apps'}</button>`) : ''}

			<div class="s7h"><a href="#/servers" class="${ar === 'servers' && !curSrv ? 'on' : ''}">Servers <span class="num">${servers.length}</span></a></div>
			${servers.map(srvRow).join('')}

			<div class="s7h"><span>Workspace</span></div>
			${navA('backups', 'shield', 'Backups')}
			${navA('addresses', 'globe', 'Addresses')}
			${navA('activity', 'list', 'Activity')}
		</nav>
		<div class="side-foot s7foot">
			<span class="avatar">${S.me.initials}</span>
			<span style="min-width:0;flex:1"><b>${esc(S.me.name)}</b><span>${S.me.role}</span></span>
			<a class="btn ghost icon sm ${ar === 'settings' ? 'on' : ''}" href="#/settings" aria-label="Settings" data-tip="Settings">${ic('gear')}</a>
		</div>`
}
