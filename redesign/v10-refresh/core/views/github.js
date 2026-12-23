// Back from GitHub (#811, 2026-11-28; the connections study, 2026-11-14;
// v3/connect-git.html; the live GitHubLanding). Where GitHub sends you after
// making the app or adding an account, in its four endings: the app made, an
// account added, waiting for an organisation's owner, and not finished. Each
// says what GitHub granted or why it stopped, and leads back to where you
// started (Add an app, or Settings, GitHub). A row of links steps through the
// endings (the drawing's own).

const GH_ENDS = [['made', 'App made'], ['added', 'Account added'], ['waiting', 'Waiting for an owner'], ['failed', 'Did not finish']]

VIEWS.github = (r) => {
	const k = GH_ENDS.some((e) => e[0] === r.id) ? r.id : 'added'
	const back = `<a class="btn primary" href="#/new/app">Back to Add an app</a>`
	const steps = `<nav aria-label="Drawing: the endings" class="row-flex small" style="gap:4px 12px;margin-bottom:18px;color:var(--ink-3)"><span>Drawing:</span>${GH_ENDS.map(([p, n]) => `<a href="#/github/${p}" style="${p === k ? 'color:var(--ink);font-weight:500' : ''}">${n}</a>`).join('')}</nav>`
	const granted = `<div class="lines" style="margin-top:6px">
		<div class="kv"><span>It may read</span><span>Code, and commit checks</span></div>
		<div class="kv"><span>It may write</span><span>Checks and deployments, to show a deploy on GitHub</span></div>
		<div class="kv"><span>Nothing else</span><span style="font-weight:400" class="muted">No issues, no settings, no other repositories</span></div>
	</div>`
	const body = {
		made: `<div class="sugg" style="background:var(--ok-soft)">${ic('okc', 'ok-t')}<div class="w"><b>GitHub is connected</b><span>The GitHub app <b>stackstead-kraftysprouts</b> was made for this control server.</span></div></div>
			<section class="sec" style="margin-top:28px"><h2 class="h2">What GitHub granted ${hint('Read back from GitHub, not what was asked for. Stackstead asks only for these.')}</h2>${granted}</section>
			<section class="sec"><h2 class="h2">Next: whose code</h2><p class="muted" style="margin-top:6px">Add your account and the organisations whose code your apps build. On GitHub you choose which repositories it may read.</p>
				<div class="row-flex" style="margin-top:14px;gap:8px"><button class="btn primary" data-act="ghAdd">${ic('github')}Add an account on GitHub</button><a class="btn ghost" href="#/settings/github">Later</a></div></section>`,
		added: `<div class="sugg" style="background:var(--ok-soft)">${ic('okc', 'ok-t')}<div class="w"><b>iamkingsleyf was added</b><span>GitHub shares 4 repositories with this workspace. Pushes to them can now deploy by themselves.</span></div></div>
			<section class="sec" style="margin-top:28px"><div class="sec-h"><h2 class="h2">The repositories it shares <span class="sub num">4</span></h2><a class="more-link" data-act="ghChange">Change on GitHub ${ic('external', 'sm')}</a></div>
				<div class="lines">${[['iamkingsleyf/Happy', 'Laravel, updated 2 days ago'], ['iamkingsleyf/SISE', 'Next.js, updated today'], ['iamkingsleyf/ImagePressor', 'Node, updated last week'], ['Krafty-Sprouts-Media-LLC/plantnimals', 'Astro, updated yesterday']].map(([n, w]) => `<div class="line" style="min-height:46px">${ic('github', 'muted')}<div style="flex:1;min-width:0"><b class="mono" style="font-weight:500">${esc(n)}</b><p class="small muted">${esc(w)}</p></div></div>`).join('')}</div>
				<p class="small muted" style="margin-top:8px">Missing one? Add it to the app's access on GitHub; it shows here within a minute.</p></section>
			<div class="row-flex" style="margin-top:22px;gap:8px">${back}<a class="btn ghost" href="#/settings/github">Settings, GitHub</a></div>`,
		waiting: `<div class="sugg">${ic('clock', 'brand-t')}<div class="w"><b>Waiting for an owner of Krafty-Sprouts-Media-LLC</b><span>GitHub asked the organisation’s owners to approve the app. Once one does, it shows here by itself; you can leave this page.</span></div></div>
			<section class="sec" style="margin-top:28px"><h2 class="h2">While you wait</h2>
				<p class="muted" style="margin-top:6px">Ask an owner to open GitHub, Settings, GitHub Apps, Pending requests, and approve <b style="font-weight:500;color:var(--ink-2)">stackstead-kraftysprouts</b>. Your own account’s repositories can be added now.</p>
				<p class="wait small" style="margin-top:12px"><span class="radar"></span>Checking every minute.</p></section>
			<div class="row-flex" style="margin-top:22px;gap:8px">${back}<button class="btn ghost" data-act="ghAdd">Add my own account</button></div>`,
		failed: `<div class="sugg" style="background:var(--bad-soft)">${ic('alert').replace('<svg ', '<svg style="color:var(--bad)" ')}<div class="w"><b>Connecting GitHub did not finish</b><span>The link GitHub sent back had already been used or was more than an hour old, so nothing was saved. Nothing changed on GitHub either.</span></div></div>
			<section class="sec" style="margin-top:28px"><h2 class="h2">Other reasons it stops</h2>
				<div class="lines" style="margin-top:6px">
					<div class="kv"><span>You pressed Cancel on GitHub</span><span style="font-weight:400" class="muted">Nothing was made; try again when ready</span></div>
					<div class="kv"><span>The app’s name was taken</span><span style="font-weight:400" class="muted">Names are unique on GitHub; Stackstead offers another</span></div>
					<div class="kv"><span>GitHub could not reach this server</span><span style="font-weight:400" class="muted">It needs HTTPS at control.kraftysprouts.com</span></div>
				</div></section>
			<div class="row-flex" style="margin-top:22px;gap:8px"><button class="btn primary" data-act="ghAdd">Try again</button><a class="btn ghost" href="#/new/app">Back to Add an app</a></div>`,
	}[k]
	return `${steps}<header><h1 class="h1">Back from GitHub</h1><p class="lead">You started this from Add an app.</p></header><div style="margin-top:22px;max-width:680px">${body}</div>`
}
ACT.ghAdd = () => toast('This would open GitHub', 'To install the app on your account or an organisation.', 'brand')
ACT.ghChange = () => toast('This would open GitHub', 'The app’s repository access, where you add or remove repositories.', 'brand')
