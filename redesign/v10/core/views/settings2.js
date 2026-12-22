// An app's Settings, second version (owner, 2026-11-29: "some of the
// options/settings/configurations were not properly built/organised ... the
// more we add more fields the more it gets worse"; "Yes, use the picker").
//
// The first version (tabSettings in views/apps.js, sections in settings.js)
// puts every part's settings into the app's sections with a "name:" prefix,
// and guesses one part as "the app". This version follows the study in
// redesign/README.md ("Settings: where every setting lives"):
//   - the same part picker as Variables, Deployments and Logs, with "The app"
//     first; each part has only its own groups;
//   - one home per setting: addresses on Domains, branch and previews in
//     Environments, backups on Backups; here a single line links there;
//   - each Danger zone holds only stop, protect and delete, one Delete each;
//   - no "Coming soon": what is not built is not drawn;
//   - a line can say where its value comes from ("From the workspace").
// Search and "Only what I changed" look at the app and every part at once.
// Opens at #/app/<app>/settings-2, a part at #/app/<app>/settings-2/<part>:<group>.

// ---------------------------------------------------------------- the things
/** A part's settings need its app too; one small object per part, kept. */
function s2Thing(a, p) {
	S.s2 = S.s2 || {}
	const id = a.id + '~' + p.id
	// Bingegy's worker roles (partsOf2) are drawn without sizes; give them the worker's.
	if (!p.external && p.memLimit == null) Object.assign(p, { memLimit: 512, mem: 240, copies: 1 })
	return (S.s2[id] ??= { id, app: a, part: p, name: p.name, set: {} })
}
/** The backup plan an app follows (the workspace's plans, made on Backups). */
const s2Plan = (a) => a.nightly10===false ? {name:'Off',what:'No automatic backups'} : a.nightly10 ? {name:'Nightly',what:sVal('workspace',S.workspace,backupLine82)} : (a.id === 'countlytics' ? { name: 'Every 6 hours', what: 'keep 4 a day for 7 days' } : { name: 'Nightly', what: '03:00, keep 7 daily and 4 weekly' })
/** The parts whose data is backed up; PostgreSQL also keeps every change. */
const s2Kept = (a) => a.parts.filter((p) => !p.external && (p.managed || p.diskGb))
const s2Pitr = (p) => p.kind === 'db' && p.managed && (p.engine10 ? p.engine10==='postgres' : /PostgreSQL/i.test(p.name+' '+p.tech))
/** Which kind of settings a part has. */
function s2Scope(p) {
	if (p.external) return 'pext'
	if (isCompute(p)) return 'pcode'
	if (p.managed) return 'pdb'
	return 'pdata'
}
const s2Danger = (what, stop, del) => ({ id: 'danger', name: 'Danger zone', icon: 'warn', lines: (t) => [
	{ k: 'protect', label: 'Protect from deletion', type: 'switch', def: what === 'database', apply: 'now', tip: 'Delete is hidden until this is off.' + (what === 'database' ? ' On by itself for a database.' : '') },
	...(stop ? [{ k: 'stop', label: 'Stop ' + t.name, type: 'action', cta: 'Stop', run: stop, tip: 'Its data and settings are kept. Start it again from its row on Overview.' }] : []),
	{ k: 'delete', label: 'Delete ' + t.name, type: 'action', cta: 'Delete', danger: true, when: (x) => !sVal(s2Scope(x.part), x, { k: 'protect', def: what === 'database' }), run: del },
] })
const s2StopPart = (t) => confirmBox({ title: 'Stop ' + t.name + '?', body: 'Only ' + esc(t.name) + ' stops; the rest of ' + esc(t.app.name) + ' keeps running.', cta: 'Stop ' + t.name, run: () => { t.part.status = 'stopped'; toast(t.name + ' stopped', 'Its data and settings are kept.'); render() } })
const s2DelPart = (t) => confirmBox({
	title: 'Delete ' + t.name + ' from ' + t.app.name + '?', tone: 'bad',
	body: t.part.managed || t.part.diskGb ? 'Its data goes with it. Its last backups are kept 7 days, in case. It is removed at the next deploy, so you can still discard it.' : 'It is removed at the next deploy, so you can still discard it.',
	cta: 'Delete ' + t.name,
	run: () => { stage(t.app.id, 'del.' + t.part.id, 'Remove ' + t.name, 'at the next deploy'); toast(t.name + ' is removed at the next deploy', 'Discard it in the changes bar if you change your mind.', 'brand'); render() },
})

SETTINGS.app2 = [
	{ id: 'general', name: 'General', icon: 'gear', lines: [
		{ k: 'name', label: 'Name', type: 'text', apply: 'now', get: (a) => a.name, put: (a, v) => (a.name = v || a.name), tip: 'What everyone sees. Its address and its id do not change with it.' },
		{ k: 'what', label: 'What it is', type: 'text', apply: 'now', get: (a) => a.what, put: (a, v) => (a.what = v), empty: 'Not said', tip: 'One line, shown under its name on Apps.' },
		{ k: 'server', label: 'Runs on', type: 'info', value: (a) => srvOf(a.server).name, tip: 'Moving an app to another server is on its server’s page, under Move an app here.' },
	] },
	{ id: 'code', name: 'Code & build', icon: 'branch', lines: (a) => {
		const image = (a.source || 'repo') === 'image'
		const out = [{ k: 'source', label: 'Comes from', type: 'info', value: image ? a.image + ':' + a.tag : a.repo, tip: 'One build for every part that runs code: the parts differ only in how they start (each part’s How it runs).' }]
		if (!image) out.push(
			{ k: 'branch', label: 'Branch', type: 'action', cta: 'Open Environments', hint: 'Production: ' + (a.branch || 'main'), run: (a) => go('app/' + a.id + '/environments'), tip: 'Branches and previews live on Environments, one per environment.' },
			{ k: 'where', label: 'Where it builds', type: 'pick', apply: 'now', def: 'github', opts: () => [['github', 'On GitHub'], ['server', 'On this server']], tip: 'On GitHub, the images are built there and this server only runs them. On this server, it builds them itself on every push.' },
			{ k: 'auto', label: 'Deploy on every push', type: 'switch', def: true, apply: 'now', tip: 'Off means it changes only when you press Deploy.' },
			{ k: 'checks', label: "Wait for GitHub's checks", type: 'switch', def: true, apply: 'now', tip: 'If the repository runs tests on GitHub, deploy only once they pass.' },
			{ k: 'buildOn', label: 'Builds run on', type: 'pick', apply: 'now', def: 'here', opts: (a) => [['github','GitHub'],['here', 'Its own server'], ...hosts().filter((h) => h.id !== a.server && h.vcpu > 1).map((h) => [h.id, h.name])], tip: 'Building elsewhere keeps this server calm. Servers with one CPU are not offered.' },
			{ k: 'cache', label: 'Build cache', type: 'action', cta: 'Clear', run: (a) => toast('Build cache cleared', 'The next build of ' + a.name + ' starts clean.'), tip: 'Clear it when a build behaves strangely.' },
		)
		else out.push(
			{ k: 'newer', label: 'When a new version is out', type: 'pick', def: 'tell', apply: 'now', opts: (a) => [['tell', 'Tell me, I deploy'], ['same', 'Deploy new ' + (a.tag || '1') + '.x by itself'], ['never', 'Do not look']], tip: 'A new major version always waits for you.' },
			{ k: 'login', label: 'Registry login', type: 'info', value: 'None: a public image', hint: 'From the workspace', tip: 'Logins are kept once, in the workspace’s settings, and picked here.' },
		)
		out.push({ k: 'ci', label: 'Deploy from CI', type: 'action', cta: 'Show the step', run: a=>openCi10(a), tip: 'For a repository that builds its own image in GitHub Actions.' })
		return out
	} },
	{ id: 'deploys', name: 'Deploy behaviour', icon: 'rocket', lines: [
		{ k: 'release', label: 'Release command', type: 'text', mono: true, def: '', empty: 'None', apply: 'deploy', tip: 'Runs once per deploy, after a snapshot of the databases and before visitors move over. The place for migrations.' },
		{ k: 'zero', label: 'No downtime', type: 'switch', def: true, apply: 'now', tip: 'The new version starts beside the old one; visitors move once it is healthy.' },
		{ k: 'snap', label: 'Back up its databases first', type: 'switch', def: true, apply: 'now', tip: 'A snapshot before the release command, so a bad migration can be undone.' },
		{ k: 'bad', label: 'If it turns bad after going live', type: 'pick', def: 'back', apply: 'now', opts: () => [['back', 'Go back by itself'], ['tell', 'Tell me only']], tip: 'Watched for its first 10 minutes.' },
		{ k: 'kept', label: 'Versions kept to roll back to', type: 'pick', def: 5, apply: 'now', opts: () => [[3, '3'], [5, '5'], [10, '10']] },
		{ k: 'replace', label: 'A newer push replaces an older one', type: 'switch', def: true, apply: 'now' },
		{ k: 'hold', label: 'Hold deploys', type: 'pick', def: 'no', apply: 'now', opts: () => [['no', 'Not held'], ['1h', 'For 1 hour'], ['9', 'Until 09:00'], ['me', 'Until I say']], tip: 'Pushes wait instead of deploying. Times are yours (' + tzOffset() + ').' },
		{ k: 'group', label: 'Deploy group', type: 'action', cta: 'Change', hint: 'In telema', run: () => ACT.gpOpen(), tip: 'Parts built from one image deploy together, with one release step (migrations) and, if you like, watching the registry for new tags.' },
	] },
	// Backups (owner, 2026-11-29): plans are the workspace's, made on Backups;
	// each app follows one, with the parts it includes. Here: which, and a link.
	{ id: 'backups', name: 'Backups', icon: 'shield', lines: (a) => {
		const kept = s2Kept(a)
		return [
			{ k: 'plan', label: 'Follows', type: 'action', cta: 'Change on Backups', hint: s2Plan(a).name + ': ' + s2Plan(a).what, run: () => go('backups'), tip: 'Plans are made once for the workspace, on Backups. Each app follows one.' },
			{ k: 'incl', label: 'Includes', type: 'info', value: kept.length ? kept.map((p) => p.name).join(', ') : 'Nothing to back up', tip: 'Parts that keep data. Which ones are chosen on Backups, with the plan.' },
			...(kept.some(s2Pitr) ? [{ k: 'pitr', label: 'Every change', type: 'info', value: 'PostgreSQL, any second back', tip: 'Alongside the plan, PostgreSQL saves every change as it happens.' }] : []),
		]
	} },
	{ id: 'notify', name: 'Notifications', icon: 'bell', lines: [
		{ k: 'nwhere', label: 'Its outages go to', type: 'info', value: 'Krafty Ops on Telegram, and email', hint: 'From the workspace', tip: 'Where alerts go is set once for the workspace.' },
		{ k: 'less', label: 'This app matters less', type: 'switch', def: false, apply: 'now', tip: 'Its outages wait for the morning instead of waking you. Data at risk still wakes.' },
		{ k: 'stg', label: 'Its staging copy', type: 'pick', def: 'quiet', apply: 'now', opts: () => [['quiet', 'Quiet until morning'], ['loud', 'As loud as production']] },
	] },
	{ id: 'parts', name: 'Its parts', icon: 'layers', custom: 'parts', lines: [] },
	{ id: 'danger', name: 'Danger zone', icon: 'warn', lines: [
		{ k: 'protect', label: 'Protect from deletion', type: 'switch', def: false, apply: 'now', tip: 'Delete is hidden until this is off.' },
		{ k: 'stop', label: 'Stop every part', type: 'action', cta: 'Stop', run: (a) => confirmBox({ title: 'Stop ' + a.name + '?', body: 'Its parts stop; its data, settings and address are kept.', cta: 'Stop ' + a.name, run: () => { a.parts.forEach((p) => (p.status = 'stopped')); toast(a.name + ' stopped', 'Start it again from its page.'); render() } }), tip: 'Keeps its data and settings.' },
		{ k: 'delete', label: 'Delete the app and its parts', type: 'action', cta: 'Delete', danger: true, when: (a) => !sVal('app2', a, { k: 'protect', def: false }), run: (a) => confirmBox({ title: 'Delete ' + a.name + '?', tone: 'bad', body: 'All its parts go, ' + esc(a.parts.map((p) => p.name).join(', ')) + ', in one step: all or nothing. The last backups are kept 7 days. Your repository is not touched.', cta: 'Delete ' + a.name, run: () => { S.apps = S.apps.filter((x) => x !== a); toast(a.name + ' deleted', 'Its backups are kept 7 days.'); go('apps') } }), tip: 'One Delete, whatever parts it has. To remove one part, pick it above.' },
	] },
]

SETTINGS.pcode = [
	{ id: 'run', name: 'How it runs', icon: 'play', lines: (t) => {
		const p = t.part, out = []
		out.push({ k: 'cmd', label: 'Start command', type: 'text', mono: true, apply: 'deploy', def: p.kind === 'worker' ? 'npm run worker' : '', empty: 'The image’s own', tip: 'Parts built from the same code differ here. Empty runs what the image says.' })
		if (p.kind === 'web') out.push({ k: 'port', label: 'Listens on', type: 'text', mono: true, apply: 'deploy', get: () => String(p.port ?? ''), put: (x, v) => (p.port = +v || p.port), tip: 'Given to it as PORT. Visitors are sent here.' })
		if (p.kind === 'job') out.push(
			{ k: 'when', label: 'Runs', type: 'pick', def: 'min', apply: 'deploy', opts: () => [['min', 'Every minute'], ['hour', 'Every hour'], ['day', 'Daily at 03:00']] },
			{ k: 'overlap', label: 'If the last run is still going', type: 'pick', def: 'skip', apply: 'now', opts: () => [['skip', 'Skip this run'], ['both', 'Run both']] },
		)
		out.push({ k: 'grace', label: 'Time to finish before stopping', type: 'pick', def: 30, apply: 'restart', part: p, opts: () => secs(10, 30, 60, 300), tip: 'On SIGTERM it gets this long to finish and close connections.' })
		return out
	} },
	{ id: 'health', name: 'Health & restarts', icon: 'pulse', lines: (t) => [
		...(t.part.kind === 'web' ? [{ k: 'path', label: 'Health check path', type: 'text', mono: true, def: '/healthz', apply: 'deploy', tip: 'A new version takes visitors only once this answers 200.' }] : []),
		{ k: 'wait', label: 'Wait for a new version at most', type: 'pick', def: 300, apply: 'now', opts: () => secs(60, 300, 900) },
		{ k: 'later', label: 'If it stops answering later', type: 'pick', def: 'restart', apply: 'now', opts: () => [['restart', 'Restart it'], ['tell', 'Tell me only']] },
	] },
	{ id: 'size', name: 'Memory, CPU & copies', icon: 'cpu', lines: (t) => {
		const p = t.part, a = t.app, srv = srvOf(a.server)
		return [
			{ k: 'mem', label: 'Memory', type: 'pick', apply: 'restart', part: p, get: () => p.memLimit, put: (x, v) => (p.memLimit = v), def: () => (p._def ??= p.memLimit), opts: () => memOpts(a, p), hint: 'Uses ' + fmtMb(p.mem) + ' now', tip: 'Above it, it is restarted. Only sizes that fit on ' + srv.name + ' (' + fmtMb(freeMb(srv)) + ' free).' },
			{ k: 'cpu', label: 'CPU limit', type: 'pick', apply: 'restart', part: p, def: 0, opts: () => cpuOpts(srv), tip: srv.name + ' has ' + plural(srv.vcpu, 'CPU') + '.' },
			...(p.kind === 'web' ? [{ k: 'copies', label: 'Copies', type: 'number', apply: 'now', min: 1, max: () => p.copies + Math.max(0, Math.floor(freeMb(srv) / p.memLimit)), get: () => p.copies, put: (x, v) => { p.copies = v; p.running = v }, def: () => (p._defc ??= p.copies), tip: 'More copies share the visitors. Each uses its memory limit.' }] : []),
		]
	} },
	{ id: 'visitors', name: 'Visitors', icon: 'globe', lines: (t) => t.part.public ? [
		{ k: 'domains', label: 'Its addresses', type: 'action', cta: 'Open Addresses', hint: t.app.address, run: (x) => go('app/' + x.app.id + '/domains'), tip: 'Addresses are added and checked on Addresses.' },
		{ k: 'https', label: 'Send http to https', type: 'switch', def: true, apply: 'now' },
		{ k: 'upload', label: 'Largest upload', type: 'pick', def: 100, apply: 'now', opts: () => [[10, '10 MB'], [100, '100 MB'], [1024, '1 GB'], [0, 'No limit']], tip: "Stackstead's proxy enforces it, so no nginx is needed for it." },
		{ k: 'timeout', label: 'Give up on a request after', type: 'pick', def: 60, apply: 'now', opts: () => secs(30, 60, 300) },
		{ k: 'cf', label: 'Behind Cloudflare', type: 'switch', def: false, apply: 'now', tip: "Logs visitors' real addresses." },
		{ k: 'lock', label: 'Password on the whole site', type: 'switch', def: false, apply: 'now' },
	] : [
		{ k: 'private', label: 'Visitors', type: 'info', value: 'None: only ' + t.app.name + '’s parts reach it', tip: 'A part gets visitors when it is the one listening for the app’s address.' },
	] },
	s2Danger('part', s2StopPart, s2DelPart),
]

SETTINGS.pdb = [
	{ id: 'engine', name: 'Engine & version', icon: 'database', lines: (t) => [
		{ k: 'version', label: 'Version', type: 'info', value: t.part.version10||t.part.name, hint: t.part.tech, tip: 'A new major version is tried on a copy first; the old data is kept 7 days.' },
		...(t.part.cache10 ? [
			{ k: 'dataLimit', label: 'Data memory limit', type: 'info', value: t.part.cache10.maxMb ? t.part.cache10.maxMb + ' MB' : 'No limit' },
			{ k: 'policy', label: 'Eviction policy', type: 'info', value: t.part.cache10.policy },
			{ k: 'persistence', label: 'Persistence', type: 'info', value: {none:'None',aof:'Every write',rdb:'Periodic snapshots'}[t.part.cache10.persistence] },
		] : []),
		{ k: 'upgrade', label: 'Upgrade preview', type: 'action', cta: 'Try on a copy', run: t=>openTrial10(t) },
	] },
	{ id: 'size', name: 'Memory & CPU', icon: 'cpu', lines: (t) => {
		const p = t.part, a = t.app, srv = srvOf(a.server)
		return [
			{ k: 'mem', label: 'Memory', type: 'pick', apply: 'restart', part: p, get: () => p.memLimit, put: (x, v) => (p.memLimit = v), def: () => (p._def ??= p.memLimit), opts: () => memOpts(a, p), hint: 'Uses ' + fmtMb(p.mem) + ' now' },
			{ k: 'cpu', label: 'CPU limit', type: 'pick', apply: 'restart', part: p, def: 0, opts: () => cpuOpts(srv) },
			...(p.diskGb ? [{ k: 'disk', label: 'Data on disk', type: 'info', value: p.diskGb + ' GB' }] : []),
		]
	} },
	{ id: 'users', name: 'Who reaches it', icon: 'users', lines: (t) => {
		const by = t.app.parts.filter((x) => (x.reaches || []).includes(t.part.id))
		return [
			{ k: 'by', label: 'Reached by', type: 'info', value: by.length ? by.map((x) => x.name).join(', ') : 'Nothing yet', tip: 'Each linked app has its own user; its address arrives as a variable.' },
			...(t.part.kind === 'db' ? [{ k: 'pw', label: t.app.id + '_web', type: 'action', cta: 'Change password', hint: 'Signed in', run: () => toast('Changing the password', 'Set in the database and ' + t.app.name + ' together.', 'brand'), tip: 'The old one comes back if the app cannot sign in.' }] : []),
			{ k: 'tunnel', label: 'Reach it from your computer', type: 'action', cta: tunnel10(t)?'View tunnel':'Open a tunnel', run: t=>openTunnel10(t) },
		]
	} },
	{ id: 'backups', name: 'Backups', icon: 'shield', lines: (t) => [
		{ k: 'bk', label: 'Backed up', type: 'action', cta: 'Open Backups', hint: 'In ' + t.app.name + '’s plan, ' + s2Plan(t.app).name + (s2Pitr(t.part) ? ', plus every change' : ''), run: () => go('backups'), tip: s2Pitr(t.part) ? 'With the plan’s copies, every change is saved as it happens, so it can go back to any second.' : 'Copied with the rest of ' + t.app.name + ', as its plan says.' },
	] },
	s2Danger('database', s2StopPart, s2DelPart),
]

SETTINGS.pdata = [
	{ id: 'image', name: 'Image & version', icon: 'box', lines: (t) => [{ k: 'img', label: 'Runs', type: 'info', value: t.part.tech }] },
	{ id: 'size', name: 'Memory & CPU', icon: 'cpu', lines: (t) => SETTINGS.pdb[1].lines(t) },
	{ id: 'backups', name: 'Backups', icon: 'shield', lines: (t) => SETTINGS.pdb[3].lines(t) },
	s2Danger('part', s2StopPart, s2DelPart),
]

SETTINGS.pext = [
	{ id: 'where', name: 'Where it is', icon: 'globe', lines: (t) => [
		{ k: 'where', label: 'Where it is', type: 'info', value: t.part.tech, tip: 'Not on the server, so it has no memory or CPU here.' },
		{ k: 'vars', label: 'How ' + t.app.name + ' reaches it', type: 'action', cta: 'Open Variables', run: (x) => go('app/' + x.app.id + '/variables'), tip: 'Its keys are variables, set on Variables.' },
	] },
	s2Danger('part', null, s2DelPart),
]

// ---------------------------------------------------------------- the engine, extended
// settings.js knows app, server, control and workspace; parts are added here.
{
	const thingFor = scopeThing
	scopeThing = function (scope, id) {
		if (scope === 'app2') return appOf(id)
		if (scope in { pcode: 1, pdb: 1, pdata: 1, pext: 1 }) return S.s2?.[id]
		return thingFor(scope, id)
	}
	// A part's change that waits for a deploy says which part, in the changes bar.
	const putFor = sPut
	sPut = function (scope, thing, l, v) {
		const ofPart = scope in { pcode: 1, pdb: 1, pdata: 1, pext: 1 }
		if ((scope === 'app2' || ofPart) && l.apply === 'deploy') {
			const old = sVal(scope, thing, l)
			if (old === v) return
			const put = (x) => { if (l.put) l.put(thing, x); else thing.set[l.k] = x }
			put(v)
			const a = ofPart ? thing.app : thing
			stage(a.id, 'set.' + thing.id + '.' + l.k, (ofPart ? thing.name + ' · ' : '') + l.label, sLabel(thing, l, v))
			const c = S.pending[a.id].find((x) => x.key === 'set.' + thing.id + '.' + l.k)
			c.undo = () => put(old)
			return render()
		}
		return putFor(scope === 'app2' ? 'app' : scope, thing, l, v)
	}
}

// ---------------------------------------------------------------- the screen
/** Every target on this page: the app, then its parts. */
function s2Targets(a) {
	return [{ scope: 'app2', thing: a, name: a.name }, ...partsOf2(a).map((p) => ({ scope: s2Scope(p), thing: s2Thing(a, p), name: p.name }))]
}
const s2Changed = (tg) => sum(SETTINGS[tg.scope], (sec) => (sec.custom ? 0 : sLines(tg.scope, tg.thing, sec).filter((l) => sChanged(tg.scope, tg.thing, l)).length))

ACT.s2Pick = (id) => go('app/' + R.id + '/settings-2' + (id === 'all' ? '' : '/' + id))

function tabSettings2(a, r) {
	const [pid, secId] = (r.sub || '').split(':')
	const targets = s2Targets(a)
	const cur = (pid && targets.find((t) => t.thing.part?.id === pid)) || targets[0]
	const base = 'app/' + a.id + '/settings-2/' + (cur.scope === 'app2' ? '' : pid)
	const q = S.ui.sFind.trim().toLowerCase()
	const wide = !!q || S.ui.sOnly
	const all = SETTINGS[cur.scope]
	const sec = all.find((s) => s.id === secId) || all[0]
	const counts = Object.fromEntries(targets.slice(1).map((t) => [t.thing.part.id, s2Changed(t)]).filter(([, n]) => n).map(([k, n]) => [k, n + ' changed']))
	const total = sum(targets, s2Changed)

	// Search and "Only what I changed" look everywhere, each hit saying whose it is.
	const block = (tg, s, many) => {
		if (s.custom) return wide ? '' : `<section class="sset"><h2 class="h2">${esc(s.name)}</h2>${s2PartsList(a)}</section>`
		let ls = sLines(tg.scope, tg.thing, s)
		if (q) ls = ls.filter((l) => (l.label + ' ' + (l.tip || '') + ' ' + s.name + ' ' + tg.name).toLowerCase().includes(q))
		if (S.ui.sOnly) ls = ls.filter((l) => sChanged(tg.scope, tg.thing, l))
		if (!ls.length) return ''
		return `<section class="sset"><h2 class="h2 ${s.id === 'danger' ? 'bad-t' : ''}" style="margin-bottom:4px">${many ? `<span class="muted">${esc(tg.name)} · </span>` : ''}${esc(s.name)}</h2><div>${ls.map((l) => sLine(tg.scope, tg.thing, s, l)).join('')}</div></section>`
	}
	let body = wide ? targets.map((tg) => SETTINGS[tg.scope].map((s) => block(tg, s, true)).join('')).join('') : block(cur, sec, false)
	if (!body) body = `<p class="empty">${S.ui.sOnly && !q ? 'Everything in ' + esc(a.name) + ' is still on its default.' : 'No setting called that.'}${q ? ` <button class="link" data-act="askSetting" data-a="${esc(q)}">Ask the assistant</button>` : ''}</p>`

	const pick = partPick(partsOf2(a), cur.scope === 'app2' ? 'all' : pid, 's2Pick', counts, '', 'The app')
	return `<div class="row-flex" style="gap:12px 22px;justify-content:space-between">
			${pick}
			<div class="row-flex" style="gap:12px 18px">
				<label class="searchbox" style="width:min(260px,100%)">${ic('search', 'sm')}<input id="sfind" class="input" placeholder="Find a setting" value="${esc(S.ui.sFind)}" data-in="sFind" aria-label="Find a setting"></label>
				<button class="row-flex" style="gap:9px;font-size:13.5px;color:var(--ink-2)" data-act="sOnly"><span class="sw ${S.ui.sOnly ? 'on' : ''}" aria-hidden="true"></span>Only what I changed ${total ? `<span class="tag brand num">${total}</span>` : ''}</button>
			</div>
		</div>
		${!wide && cur.scope !== 'app2' ? `<p class="small muted" style="margin-top:12px">${esc(cur.name)}: ${esc(cur.thing.part.tech || '')}. Only its own settings; what the whole app shares is under <a class="link" href="#/app/${a.id}/settings-2">The app</a>.</p>` : ''}
		<div class="set-wrap">
			<nav class="snav" aria-label="Groups" style="${wide ? 'opacity:.45' : ''}">${all.map((s) => `<a href="#/${base}:${s.id}" class="${!wide && s === sec ? 'on' : ''} ${s.id === 'danger' ? 'danger' : ''}">${ic(s.icon)}<span>${esc(s.name)}</span>${!s.custom && sLines(cur.scope, cur.thing, s).some((l) => sChanged(cur.scope, cur.thing, l)) ? '<span class="chg"></span>' : ''}</a>`).join('')}</nav>
			<div style="min-width:0;max-width:700px">${body}</div>
		</div>`
}

/** The app's parts, each opening its own settings: no settings of theirs here. */
function s2PartsList(a) {
	const ps = partsOf2(a).map((p) => s2Thing(a, p).part)
	return `<p class="small muted" style="margin:4px 0 8px">Each part keeps its own settings. Pick one above, or here.</p>
		<div>${ps.map((p) => `<a class="sline" href="#/app/${a.id}/settings-2/${p.id}" style="text-decoration:none;color:inherit">
			<div class="sl"><span>${esc(p.name)}</span><span class="sh">${esc(p.tech || '')}</span></div>
			<div class="sv"><span class="valtxt muted">${p.external ? 'Off the server' : fmtMb(p.memLimit)}</span>${ic('arrow', 'sm')}</div></a>`).join('')}</div>
		<div class="row-flex" style="margin-top:12px"><button class="btn sm" data-act="s2AddPart">${ic('plus')}Add a part</button></div>`
}
ACT.s2AddPart = () => newPart10(appOf(R.id))
