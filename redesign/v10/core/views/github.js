// Back from GitHub: where GitHub sends you after making the app or adding an account, in its
// four endings, as web/src/routes/settings/GitHubLanding.tsx has them. The row on top steps
// through the endings; it is the drawing's own.
const GH_ENDS = [['made', 'App made'], ['added', 'Account added'], ['waiting', 'Waiting for an owner'], ['failed', 'Did not finish']]
const GH_APP = '<code>stackstead-kraftysprouts</code>'

VIEWS.github = (r) => {
	const k = GH_ENDS.some((e) => e[0] === r.id) ? r.id : 'added'
	const git = (label, cls = '') => `<a class="btn ${cls}" href="#/settings/git">${label}</a>`
	const app = (cls) => `<a class="btn ${cls}" href="#/new/app">Add an app</a>`
	const add = (label, cls = '') => `<button class="btn ${cls}" data-act="ghAdd">${ic('github')}${label}</button>`
	const rows = (l) => facts10(l)
	const shared = [['iamkingsleyf/Happy', 'main, private'], ['iamkingsleyf/SISE', 'main, private'], ['iamkingsleyf/ImagePressor', 'main, public'], ['Krafty-Sprouts-Media-LLC/plantnimals', 'main, private']]
	const E = {
		made: ['ok', 'okc', 'GitHub is connected', `The GitHub app ${GH_APP} was made for this control server.`, 'From connecting GitHub to this control server.',
			block10('users', 'Next: whose code', '<p>Add your account and the organisations whose code your apps build. On GitHub you choose which repositories it may read.</p>') +
			block10('shield', 'What it asks GitHub for', rows([['It may read', 'Code, and commit statuses'], ['It may write', 'Checks and deployments, to show a deploy on GitHub'], ['Nothing else', 'No issues, no settings, no repositories you do not share']])),
			add('Add an account on GitHub', 'primary') + git('Later')],
		added: ['ok', 'okc', 'The account was added', `GitHub shares ${shared.length} repositories with this workspace. Pushes to them can now deploy by themselves.`, 'From adding an account on GitHub.',
			block10('github', 'The repositories it shares', shared.map(([n, w]) => `<div class="flex10 repo11">${ic('box')}<div><b>${esc(n)}</b><small>${w}</small></div></div>`).join('') + '<p class="note10">Missing one? Add it to the app’s access on GitHub; it shows here within a minute.</p>', amount8(shared.length)),
			app('primary') + git('Settings, GitHub')],
		waiting: ['live', 'clock', 'Waiting for an owner of the organisation', 'GitHub asked the organisation’s owners to approve the app. Once one does, it shows in Settings, GitHub by itself; you can leave this page.', 'From adding an organisation on GitHub.',
			block10('users', 'While you wait', `<p>Ask an owner to open GitHub, Settings, GitHub Apps, Pending requests, and approve ${GH_APP}. Your own account’s repositories can be added now.</p>`),
			git('Settings, GitHub', 'primary') + add('Add my own account')],
		failed: ['bad', 'alert', 'Connecting GitHub did not finish', 'Nothing was saved, and nothing changed on GitHub.', 'From connecting GitHub.',
			block10('info', 'Other reasons it stops', rows([['You pressed Cancel on GitHub', 'Nothing was made; try again when ready'], ['The app’s name was taken', 'Names are unique on GitHub; replacing it makes another'], ['GitHub could not reach this server', 'It needs HTTPS at control.kraftysprouts.app']])),
			git('Try again from Settings, GitHub', 'primary') + app('')],
	}[k]
	const [tone, icon, title, text, lead, body, acts] = E
	return `<div class="start10 land11">
		<nav class="draw11" aria-label="Drawing: the endings"><b>Drawing</b>${GH_ENDS.map(([p, n]) => `<a href="#/github/${p}" ${p === k ? 'aria-current="page"' : ''}>${n}</a>`).join('')}</nav>
		<header class="head10"><div><h1>Back from GitHub</h1><p>${lead}</p></div></header>
		<section class="surface10 end11" role="${tone === 'bad' ? 'alert' : 'status'}"><div class="link11 ${tone}" aria-hidden="true"><span>${brand8}</span><i>${ic(icon)}</i><span>${ic('github')}</span></div>
			<h2>${title}</h2><p>${text}</p><div class="acts11">${acts}</div></section>
		<div class="sections10">${body}</div></div>`
}
ACT.ghAdd = () => toast('This would open GitHub', 'To install the app on your account or an organisation.', 'brand')
