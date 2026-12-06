// #837, a drawing for the owner (2026-12-06), built only after their OK: a
// database's linked parts, its users and its tunnel, as one group of the
// database's settings, "Who reaches it", in place of the three sections
// that sit after Parts & resources today. Opened from reach837.html only, so
// index.html (and the V7 match check) stays as it is.
//
// Where the references put these: Heroku lists a database's attachments
// (each app and the config var it gets) with its credentials beside them;
// Railway gives each service a reference variable to the database and its
// own Connect panel; Render keeps the connection strings and who may reach
// it on the database's own page. All three keep the who, the how and the
// from-where together on the database, not on the app: so does this.
{
	const users = SETTINGS.pdb.findIndex((s) => s.id === 'users')
	const userOf = (a, p) => a.id + '_' + p.id
	const seen = { web: '4 min ago', worker: '1 min ago', api: '9 min ago' }
	SETTINGS.pdb[users] = {
		id: 'users', name: 'Who reaches it', icon: 'users', lines: (t) => {
			const a = t.app, db = t.part
			const apps = a.parts.filter((x) => x.kind !== 'db' && x.kind !== 'cache' && x.kind !== 'files' && x.kind !== 'ext')
			const v = db.kind === 'cache' ? 'REDIS_URL' : 'DATABASE_URL'
			const linked = apps.filter((x) => (x.reaches || []).includes(db.id))
			return [
				// Each of the app's parts: whether it is linked, and the variable it gets.
				...apps.map((x) => ({
					k: 'link-' + x.id, label: x.name, type: 'pick', apply: 'deploy', def: (x.reaches || []).includes(db.id) ? v : 'none',
					opts: () => [[v, 'Gets ' + v], ['DB_URL', 'Gets DB_URL'], ['none', 'Not linked']],
					hint: (x.reaches || []).includes(db.id) ? 'Signs in as its own user, ' + userOf(a, x) : 'Not linked: it cannot reach ' + db.name,
					tip: 'The part gets the whole address in one variable, with a user of its own. Not linked takes the variable and its user away at the next deploy.',
				})),
				// Each linked part's own user.
				...(db.kind === 'db' ? linked.map((x) => ({
					k: 'pw-' + x.id, label: userOf(a, x), type: 'action', cta: 'Change password', hint: 'Signed in ' + (seen[x.id] || 'today'),
					run: () => confirmBox({ title: 'Change ' + userOf(a, x) + '’s password?', body: 'The new one is set in ' + db.name + ' and in ' + x.name + '’s ' + v + ' together, and ' + x.name + ' restarts with it. If ' + x.name + ' cannot sign in with it, the old one comes back.', cta: 'Change password', run: () => toast('Password changed', x.name + ' signed in with the new one.') }),
					tip: 'Only ' + x.name + ' uses this user. Changing it never touches another part’s.',
				})) : []),
				// From a computer.
				{ k: 'tunnel', label: 'Developers may connect from their computer', type: 'switch', apply: 'now', def: false, tip: 'A private tunnel for a database tool, opened from here and closed after an hour. Owners and admins always may; this lets developers too.' },
				{ k: 'open', label: 'Reach it from your computer', type: 'action', cta: 'Open a tunnel', hint: 'Closes by itself after an hour', run: () => toast('Tunnel open', 'localhost:55432 reaches ' + db.name + ' for an hour. Each opening is in Activity.', 'brand'), tip: 'You sign in as yourself, read only unless you choose otherwise. Each opening is kept in Activity.' },
			]
		},
	}
	S7_SAYS.pdb.users = 'The parts that reach it, each as its own user, and who may connect from a computer.'
}
