// Workspace Settings, V7 (#1039): the layout of Settings V7 (kept by the owner
// for apps): a rail of groups, every group on one page, a heading and a line on
// the left, its rows on a card on the right. People is a table with inviting
// as its first row. The first version shows with ?set=6 in the address.

const WS7_SAYS = {
	general: 'Its name, the address new apps get, and how times are shown.',
	people: 'Who can open this workspace, and what each may do.',
	git: 'The repositories Stackstead can build from.',
	notify: 'Where alerts go, and when they may wake someone.',
	ai: 'Which model answers, and what it may do by itself.',
	backups: 'Where every app’s backups are kept, when, and for how long.',
	way: 'What Stackstead expects of an app, and how exceptions show.',
	account: 'Yours only: colours, your email, signing in.',
}
SETTINGS.workspace.forEach((s) => { if (WS7_SAYS[s.id]) s.tip = WS7_SAYS[s.id] })
SETTINGS.workspace.find((s) => s.id === 'way').lines.forEach((l) => { if (l.k === 'guide') l.run = () => go('app/telema/way-2') })

ACT.ws7Invite = () => { const el = $('#ws7-invite'); const v = el.value.trim(); if (!v.includes('@')) return el.focus(); const role = $('#ws7-role').value; toast('Invitation sent to ' + v, role === 'Developer' ? 'As a Developer: can deploy and read logs, cannot delete.' : 'As ' + role + '.'); el.value = '' }

function people7() {
	return `<div class="ws7-invite">
			<input id="ws7-invite" type="email" aria-label="Email address to invite" class="input" placeholder="Invite: name@kraftysprouts.com" autocomplete="off">
			<select id="ws7-role" class="input" aria-label="Role"><option>Developer</option><option>Admin</option><option>Viewer</option></select>
			<button class="btn primary sm" data-act="ws7Invite">Invite</button>
		</div>
		${S.people.map((p) => `<div class="ws7-p">
			<span class="avatar">${p.name.split(' ').map((x) => x[0]).join('')}</span>
			<span class="ws7-pn"><b>${esc(p.name)}</b><span>${esc(p.email)}</span></span>
			<span>${p.twoStep ? '<span class="tag ok">Two-step on</span>' : '<span class="tag warn" data-tip="Developers can still deploy; owners must use it">Two-step off</span>'}</span>
			<span class="ws7-role">${p.role}</span>
		</div>`).join('')}
		<p class="small muted" style="padding:10px 0 14px">Owners can do everything. Admins everything but delete the workspace. Developers deploy and read logs. Viewers only look.</p>`
}

const settings6 = VIEWS.settings
VIEWS.settings = (r) => {
	if (location.search.includes('set=6')) return settings6(r)
	return `<header><h1 class="h1">Settings</h1><p class="lead">The workspace, its people, and where alerts go. Each app, server and the control server has its own Settings.</p></header>
		<div style="margin-top:6px">${settingsPane7('workspace', S.workspace, 'settings', r.id, { people: people7 })}</div>`
}
