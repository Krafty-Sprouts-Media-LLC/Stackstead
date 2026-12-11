// Every setting, as data. One line here is one line on screen.
//
// To add a setting, add a line to a section; to add a section, add an object.
// Search ("Find a setting", and Ctrl K) and "Only what I changed" pick new
// lines up by themselves. Fields of a line:
//   k        key, unique in its scope
//   label    what the person reads
//   type     switch | pick | number | text | action | info
//   def      the default: a value, or (thing) => value
//   opts     for pick: (thing) => [[value, label], ...]. Offer only what can apply:
//            no "2 CPUs" on a 1 vCPU server, no memory that does not fit.
//   apply    'now' | 'restart' | 'deploy'. 'deploy' waits in the changes bar.
//   tip      one or two plain sentences, shown in the ⓘ card with the default
//   get/put  read and write somewhere other than the thing's own settings
//   when     (thing) => false hides the line

const sizes = [128, 256, 384, 512, 768, 1024, 1536, 2048, 3072, 4096]
const secs = (...n) => n.map((x) => [x, x < 60 ? x + ' s' : x / 60 + ' min'])
const appSrv = (a) => srvOf(a.server)
const memOpts = (a, p) => sizes.filter((m) => m <= p.memLimit || (m - p.memLimit) * (p.kind === 'web' ? p.copies : 1) <= freeMb(appSrv(a))).filter((m) => m >= 128).map((m) => [m, fmtMb(m)])
const cpuOpts = (srv) => [[0, 'No limit'], [0.5, 'Half a CPU'], [1, '1 CPU'], [2, '2 CPUs'], [4, '4 CPUs']].filter((o) => o[0] <= srv.vcpu)
const tellOn = (k, label, def = true, tip) => ({ k, label, type: 'switch', def, apply: 'now', tip })

window.SETTINGS = {
	app: [
		// Code & build (gap 3, 2026-11-24): an app comes from its GitHub repository or
		// from a ready-made image (nginx, Uptime Kuma, a vendor's app). The first line
		// says which; the lines under it follow. Deploy from CI is the deploy token's
		// home (the owner's ruling, 2026-11-23).
		{ id: 'code', name: 'Code & build', icon: 'branch', lines: (a) => {
			const image = (a.source || 'repo') === 'image'
			const out = [
				{ k: 'source', label: 'Comes from', type: 'pick', apply: 'deploy', get: (x) => x.source || 'repo', put: (x, v) => (x.source = v), def: () => (a._src ??= a.source || 'repo'), opts: () => [['repo', 'Its GitHub repository'], ['image', 'A ready-made image']], tip: 'Its own code, built by Stackstead from GitHub; or an image someone else publishes, such as nginx or Uptime Kuma, run as it is.' },
			]
			if (!image) out.push(
				{ k: 'repo', label: 'Repository', type: 'text', mono: true, apply: 'deploy', get: (a) => a.repo, put: (a, v) => (a.repo = v), tip: 'The GitHub repository Stackstead builds this app from.' },
				{ k: 'branch', label: 'Branch', type: 'text', mono: true, apply: 'deploy', get: (a) => a.branch, put: (a, v) => (a.branch = v), def: 'main', tip: 'Pushes to this branch are what get deployed.' },
				{ k: 'auto', label: 'Deploy on every push', type: 'switch', def: true, apply: 'now', tip: 'Every push to its branch deploys by itself. Off means it changes only when you press Deploy.' },
				{ k: 'checks', label: "Wait for GitHub's checks", type: 'switch', def: true, apply: 'now', tip: 'If the repository runs tests on GitHub, deploy only once they pass.' },
				{ k: 'release', label: 'Release command', type: 'text', mono: true, def: '', empty: 'None', apply: 'deploy', tip: 'Runs once per deploy, after a snapshot of the database and before visitors move over. The place for database changes (migrations).' },
				{ k: 'buildOn', label: 'Builds run on', type: 'pick', apply: 'now', def: 'here', opts: (a) => [['here', 'Its own server'], ...hosts().filter((h) => h.id !== a.server && h.vcpu > 1).map((h) => [h.id, h.name])], tip: 'Builds use a lot of CPU and memory for a minute or two. Building elsewhere keeps this server calm. Servers with one CPU are not offered.' },
				{ k: 'cache', label: 'Build cache', type: 'action', cta: 'Clear', run: (a) => toast('Build cache cleared', 'The next build of ' + a.name + ' starts clean.'), tip: 'Builds reuse what did not change. Clear it when a build behaves strangely.' },
			)
			else out.push(
				{ k: 'image', label: 'Image', type: 'text', mono: true, apply: 'deploy', get: (a) => a.image, put: (a, v) => (a.image = v), tip: 'Its name as the registry gives it, without the tag: louislam/uptime-kuma on Docker Hub, ghcr.io/owner/app on GitHub.' },
				{ k: 'tag', label: 'Version (tag)', type: 'text', mono: true, apply: 'deploy', get: (a) => a.tag, put: (a, v) => (a.tag = v), tip: 'A version you name, such as 1 or 2.3.1, changes only when you change it. "latest" moves whenever the publisher pushes.' },
				{ k: 'login', label: 'Registry login', type: 'pick', apply: 'deploy', def: 'none', opts: () => [['none', 'None: a public image'], ['ghcr', 'ghcr.io, as krafty-bot'], ['add', 'Add a login…']], tip: 'Only a private image needs one. Each login is tested with a test image, and its token is never shown again.' },
				{ k: 'listen', label: 'Listens on', type: 'info', value: (a) => (a.parts.find((p) => p.public)?.port ?? 'No port') + ', read from the image', tip: 'Read from the image itself (what it declares it listens on), so visitors reach the right port. If the app listens elsewhere, change it on the part.' },
				{ k: 'newer', label: 'When a new version is out', type: 'pick', def: 'tell', apply: 'now', opts: (a) => [['tell', 'Tell me, I deploy'], ['same', 'Deploy new ' + (a.tag || '1') + '.x by itself'], ['never', 'Do not look']], tip: 'Stackstead checks the registry every hour. A new major version always waits for you: it can change how the app stores its data.' },
			)
			out.push({ k: 'ci', label: 'Deploy from CI', type: 'action', cta: 'Show the step', run: (a) => confirmBox({
				title: 'Deploy ' + a.name + ' from GitHub Actions',
				body: 'Put this deploy token in the repository’s secrets as <b>STACKSTEAD_TOKEN</b>; it may deploy ' + esc(a.name) + ' and nothing else. Then add this step after your image is pushed:<pre class="mono small" style="margin-top:10px;white-space:pre-wrap;background:var(--sunken);padding:10px 12px;border-radius:10px">- name: Deploy to Stackstead\n  run: >\n    curl -fsS -X POST https://control.kraftysprouts.app/api/v1/deploy\n    -H "Authorization: Bearer ${{ secrets.STACKSTEAD_TOKEN }}"\n    -d \'{"tag":"${{ github.sha }}"}\'</pre>The step waits for the deploy and fails the run if it fails.',
				cta: 'Make the token and copy it', run: () => toast('Token made and copied', 'Shown once. Paste it into the repository’s secrets as STACKSTEAD_TOKEN.'),
			}), tip: 'For a repository that builds its own image in GitHub Actions: one secret and one step. No id to copy from the address bar.' })
			return out
		} },
		{ id: 'parts', name: 'Parts & resources', icon: 'layers', lines: (a) => {
			const out = []
			const srv = appSrv(a)
			for (const p of a.parts) {
				if (p.external) { out.push({ k: p.id + '.ext', label: p.name, type: 'info', value: p.tech, tip: 'Not on the server, so it has no memory or CPU here. Stackstead gives the app its variables.' }); continue }
				out.push({ k: p.id + '.mem', label: p.name + ': memory', type: 'pick', apply: 'restart', part: p, get: () => p.memLimit, put: (x, v) => (p.memLimit = v), def: () => (p._def ??= p.memLimit), opts: () => memOpts(a, p), tip: 'The most memory ' + p.name + ' may use; above it, it is restarted. Only sizes that fit on ' + srv.name + ' are offered (' + fmtMb(freeMb(srv)) + ' free).' })
				if (p.kind === 'web') out.push({ k: p.id + '.copies', label: p.name + ': copies', type: 'number', apply: 'now', min: 1, max: () => p.copies + Math.max(0, Math.floor(freeMb(srv) / p.memLimit)), get: () => p.copies, put: (x, v) => { p.copies = v; p.running = v }, def: () => (p._defc ??= p.copies), tip: 'More copies share the visitors and keep it up if one stops. Each copy uses its memory limit, so the most offered is what fits.' })
				if (p.kind === 'db' && p.managed) {
					out.push({ k: p.id + '.version', label: p.name + ': version', type: 'info', value: p.tech.replace('Run by Stackstead, ', 'PostgreSQL '), tip: 'Owners change it. A new major version is tried on a copy first: the same rows, the same answers, and how long it took. Only then the real one, with the old data kept for 7 days.' })
					out.push({ k: p.id + '.users', label: p.name + ': users', type: 'action', cta: 'Change password', value: a.id + '_web · signed in', run: () => toast('Changing ' + a.id + '_web’s password', 'Set in the database and ' + a.name + ' together; the old one comes back if ' + a.name + ' cannot sign in.', 'brand'), tip: 'Each linked app has its own user. Change password sets it in the database and the app together, and puts the old one back if the app cannot sign in.' })
				}
				if (isCompute(p)) out.push({ k: p.id + '.cpu', label: p.name + ': CPU limit', type: 'pick', apply: 'restart', part: p, def: 0, opts: () => cpuOpts(srv), tip: 'The most CPU it may use, so one busy part cannot slow its neighbours. ' + srv.name + ' has ' + plural(srv.vcpu, 'CPU') + ', so nothing above that is offered.' })
			}
			out.push({ k: 'addDb', label: 'Add a database to ' + a.name, type: 'action', cta: 'Add PostgreSQL or Redis', run: () => toast('In the full build', 'The new part is created on ' + srv.name + ' and its URL variable is added to ' + a.name + '.', 'brand') })
			return out
		} },
		{ id: 'health', name: 'Health & restarts', icon: 'pulse', lines: [
			{ k: 'path', label: 'Health check path', type: 'text', mono: true, def: '/healthz', apply: 'deploy', tip: 'A path that answers 200 quickly when the app can serve. A new version takes visitors only once it does.' },
			{ k: 'wait', label: 'Wait for a new version at most', type: 'pick', def: 300, apply: 'now', opts: () => secs(60, 300, 900), tip: 'If the new version is not healthy by then, the deploy stops and the version before stays.' },
			{ k: 'later', label: 'If it stops answering later', type: 'pick', def: 'restart', apply: 'now', opts: () => [['restart', 'Restart it'], ['tell', 'Tell me only']], tip: 'Checked every minute after it went live.' },
			{ k: 'grace', label: 'Time to finish before stopping', type: 'pick', def: 30, apply: 'restart', opts: () => secs(10, 30, 60, 300), tip: 'On SIGTERM a part gets this long to finish what it is doing and close connections.' },
		] },
		{ id: 'addresses', name: 'Addresses', icon: 'globe', lines: [
			{ k: 'domains', label: 'Its addresses', type: 'action', cta: 'Open Domains', run: (a) => go('app/' + a.id + '/domains'), tip: 'Add, remove and check addresses on the Domains tab.' },
			{ k: 'https', label: 'Send http to https', type: 'switch', def: true, apply: 'now', tip: 'Visitors who type http are sent to https.' },
			{ k: 'upload', label: 'Largest upload', type: 'pick', def: 100, apply: 'now', opts: () => [[10, '10 MB'], [40, '40 MB'], [100, '100 MB'], [1024, '1 GB'], [0, 'No limit']], tip: "The largest request a visitor can send. Stackstead's proxy enforces it, so the app needs no nginx for it." },
			{ k: 'timeout', label: 'Give up on a request after', type: 'pick', def: 60, apply: 'now', opts: () => secs(30, 60, 300), tip: 'Requests slower than this are cut off with a 504.' },
			{ k: 'cf', label: 'Behind Cloudflare', type: 'switch', def: false, apply: 'now', tip: "Turn on when Cloudflare sits in front, so visitors' real addresses are logged." },
			{ k: 'lock', label: 'Password on the whole site', type: 'switch', def: false, apply: 'now', tip: 'Asks for a user name and password before anything loads. Handy for a test copy.' },
		] },
		{ id: 'deploys', name: 'Deploy behaviour', icon: 'rocket', lines: [
			{ k: 'zero', label: 'No downtime', type: 'switch', def: true, apply: 'now', tip: 'The new version starts beside the old one, and visitors move only once it is healthy.' },
			{ k: 'snap', label: 'Back up its databases first', type: 'switch', def: true, apply: 'now', tip: 'A snapshot before the release command runs, so a bad migration can be undone.' },
			{ k: 'bad', label: 'If it turns bad after going live', type: 'pick', def: 'back', apply: 'now', opts: () => [['back', 'Go back by itself'], ['tell', 'Tell me only']], tip: 'If the new version starts failing in its first 10 minutes, go back to the one before.' },
			{ k: 'kept', label: 'Versions kept to roll back to', type: 'pick', def: 5, apply: 'now', opts: () => [[3, '3'], [5, '5'], [10, '10']], tip: 'How many earlier images are kept on the server for a one-click rollback.' },
			{ k: 'replace', label: 'A newer push replaces an older one', type: 'switch', def: true, apply: 'now', tip: 'If you push twice quickly, only the newest is deployed.' },
			{ k: 'hold', label: 'Hold deploys', type: 'pick', def: 'no', apply: 'now', opts: () => [['no', 'Not held'], ['1h', 'For 1 hour'], ['9', 'Until 09:00'], ['me', 'Until I say']], tip: 'Pushes wait instead of deploying, for example during a launch. Times are yours (' + tzOffset() + ').' },
			{ k: 'group', label: 'Deploy group', type: 'action', cta: 'Change', hint: 'In telema', run: () => ACT.gpOpen(), tip: 'Parts built from one image deploy together, with one release step (migrations) and, if you like, watching the registry for new tags.' },
			{ k: 'previews', label: 'A copy for each pull request', type: 'switch', def: false, apply: 'now', tip: 'Each pull request gets its own copy at its own address, removed when it closes.' },
		] },
		{ id: 'jobs', name: 'Scheduled jobs', icon: 'clock', lines: [
			{ k: 'jobsList', label: 'Jobs', type: 'info', value: (a) => (a.id === 'teme' ? 'schedule:run every minute, in ofelia (an exception)' : 'None yet'), tip: 'Jobs run as parts Stackstead starts on a schedule, with an alert when one fails or is missed.' },
			{ k: 'addJob', label: 'Add a scheduled job', type: 'action', cta: 'Add a job', run: () => toast('In the full build', 'A command and a time; it runs from the same build as Web.', 'brand') },
			{ k: 'overlap', label: 'If a job is still running when the next is due', type: 'pick', def: 'skip', apply: 'now', opts: () => [['skip', 'Skip the new run'], ['both', 'Run both']], tip: 'What happens when a run takes longer than the gap between runs.' },
			{ k: 'zone', label: 'Job times are in', type: 'pick', def: () => tzName(), apply: 'now', opts: () => [[tzName(), 'Your time zone (' + tzOffset() + ')'], ['UTC', 'UTC']], tip: 'The time zone the schedule is read in. Defaults to yours, so "09:00" means your nine o’clock.' },
		] },
		{ id: 'notify', name: 'Notifications', icon: 'bell', lines: [
			{ k: 'nwhere', label: 'Where its outages go now', type: 'info', value: 'An outage of this app reaches Krafty Ops on Telegram and email to kingsley@kraftysprouts.com, at any hour.' },
			{ k: 'less', label: 'This app matters less', type: 'switch', def: false, apply: 'now', tip: 'Its outages wait for the morning instead of waking you. Data at risk still wakes.' },
			{ k: 'tell', label: 'Also tell', type: 'info', value: 'Nobody added', tip: 'People added here hear this app’s alerts by their own choice.' },
			{ k: 'prod', label: 'Production is', type: 'pick', def: 'production', apply: 'now', opts: () => [['production', 'production'], ['staging', 'staging']] },
			{ k: 'stg', label: 'staging copy', type: 'pick', def: 'quiet', apply: 'now', opts: () => [['quiet', 'Quiet (waits for the morning)'], ['loud', 'As loud as production']] },
			{ k: 'limits', label: 'Your own limits', type: 'info', value: 'Requests above 580 a minute for 5 minutes, Tell me today', tip: 'Add one from a spike on the Metrics tab (Suggest an alert), or here.' },
		] },
		{ id: 'danger', name: 'Danger zone', icon: 'warn', lines: [
			{ k: 'protect', label: 'Protect from deletion', type: 'switch', def: false, apply: 'now', tip: 'Delete is hidden until this is turned off.' },
			{ k: 'stop', label: 'Stop every part', type: 'action', cta: 'Stop', run: (a) => confirmBox({ title: 'Stop ' + a.name + '?', body: 'Its parts stop; its data, settings and address are kept. Visitors see a "back soon" page.', cta: 'Stop ' + a.name, run: () => { a.parts.forEach((p) => (p.status = 'stopped')); toast(a.name + ' stopped', 'Start it again from its page.'); render() } }), tip: 'Keeps its data and settings.' },
			{ k: 'delete', label: 'Delete ' + 'it', type: 'action', cta: 'Delete', danger: true, when: (a) => !sVal('app', a, { k: 'protect', def: false }), run: (a) => confirmBox({ title: 'Delete ' + a.name + '?', tone: 'bad', body: 'Its parts and their data go. The last backups are kept 7 days, in case. Your repository is not touched.', cta: 'Delete ' + a.name, run: () => { S.apps = S.apps.filter((x) => x !== a); toast(a.name + ' deleted', 'Its backups are kept 7 days.'); go('apps') } }), tip: 'Your repository is not touched.' },
		] },
	],

	server: [
		{ id: 'disk', name: 'Disk & clean-up', icon: 'broom', lines: [
			{ k: 'auto', label: 'Clean up by itself', type: 'switch', def: true, apply: 'now', tip: 'Removes images and build leftovers nothing uses. Never touches data, volumes or the images kept for rolling back.' },
			{ k: 'at', label: 'When the disk passes', type: 'pick', def: 80, apply: 'now', opts: () => [[70, '70%'], [80, '80%'], [90, '90%']], tip: 'The clean-up runs when the disk is fuller than this.' },
			{ k: 'logs', label: 'Keep logs for', type: 'pick', def: 14, apply: 'now', opts: () => [[7, '7 days'], [14, '14 days'], [30, '30 days']], tip: 'What apps print is kept this long, then removed.' },
			{ k: 'now', label: 'Clean up now', type: 'action', cta: 'Clean up', run: (s) => cleanDisk(s), tip: 'The same clean-up, at once.' },
		] },
		{ id: 'proxy', name: 'Proxy & certificates', icon: 'lock', lines: [
			{ k: 'h3', label: 'HTTP/3', type: 'switch', def: true, apply: 'now', tip: 'Faster first loads on phones. Falls back to HTTP/2 by itself.' },
			{ k: 'zip', label: 'Compression', type: 'info', value: 'zstd and gzip, for every app', tip: 'Done once by the proxy, so apps do not bring their own nginx for it.' },
			{ k: 'hdr', label: 'Security headers', type: 'info', value: 'On, unless an app sends its own', tip: 'X-Content-Type-Options, X-Frame-Options, Referrer-Policy and HSTS. An app’s own header wins.' },
			{ k: 'certs', label: 'Certificates', type: 'info', value: "Let's Encrypt, renewed 30 days early", tip: 'Issued when an address is added, renewed by itself.' },
		] },
		{ id: 'security', name: 'Security', icon: 'shield', lines: [
			{ k: 'fw', label: 'Firewall', type: 'switch', def: true, apply: 'now', tip: 'Only 22, 80 and 443 are open, plus the helper’s port to the control server.' },
			{ k: 'upd', label: 'Security updates', type: 'pick', def: 'night', apply: 'now', opts: () => [['night', 'Install by themselves at 03:00'], ['tell', 'Tell me, I install']], tip: 'At 03:00 in your time zone (' + tzOffset() + '). A restart, when one is needed, waits for you.' },
			{ k: 'ssh', label: 'SSH sign-in', type: 'pick', def: 'keys', apply: 'now', opts: () => [['keys', 'Keys only'], ['both', 'Keys and passwords']], tip: 'Passwords over SSH are the commonest way in for attackers.' },
		] },
		{ id: 'builds', name: 'Builds', icon: 'hammer', lines: [
			{ k: 'here', label: 'Builds run here', type: 'switch', def: (s) => s.vcpu > 1, apply: 'now', tip: 'A server with one CPU builds slowly and starves its apps meanwhile, so builds go elsewhere by default.' },
			{ k: 'mem', label: 'Memory for a build', type: 'pick', apply: 'now', get: (s) => s.buildMb, put: (s, v) => (s.buildMb = v), def: (s) => (s._db ??= s.buildMb), opts: (s) => [512, 1024, 2048, 4096].filter((m) => m <= s.ramMb / 2).map((m) => [m, fmtMb(m)]), tip: 'Next.js builds of large apps can need 2 GB. At most half the server is offered, so its apps keep running.' },
			{ k: 'par', label: 'Builds at the same time', type: 'pick', def: (s) => Math.min(2, s.vcpu), apply: 'now', opts: (s) => [1, 2, 3, 4].filter((n) => n <= s.vcpu).map((n) => [n, String(n)]), tip: 'No more than the server has CPUs.' },
			{ k: 'terms', label: 'Terminals on this server', type: 'switch', def: true, apply: 'now', tip: 'Off closes the server’s terminal and every app’s terminal on it, for everyone, owners too.' },
		] },
		{ id: 'danger', name: 'Danger zone', icon: 'warn', lines: [
			{ k: 'reboot', label: 'Restart the server', type: 'action', cta: 'Restart', run: (s) => confirmBox({ title: 'Restart ' + s.name + '?', body: 'Its apps stop for about a minute and come back by themselves.', cta: 'Restart', run: () => toast(s.name + ' is restarting', 'About a minute. Its apps come back by themselves.') }) },
			{ k: 'remove', label: 'Remove it from Stackstead', type: 'action', cta: 'Remove', danger: true, run: (s) => confirmBox({ title: 'Remove ' + s.name + '?', tone: 'bad', body: appsOn(s.id).length ? 'Its ' + plural(appsOn(s.id).length, 'app') + ' must move first. Stackstead offers where each fits.' : 'Nothing runs on it. The helper is removed; the machine itself is not deleted at the provider.', cta: 'Remove', run: () => toast('In the full build', 'The helper is removed and the server leaves the list.', 'brand') }) },
		] },
	],

	control: [
		{ id: 'updates', name: 'Updates', icon: 'refresh', lines: [
			{ k: 'auto', label: 'New versions', type: 'pick', def: 'tell', apply: 'now', opts: () => [['tell', 'Tell me, I update'], ['night', 'Install by themselves at night']], tip: 'Updating takes about a minute; apps keep running throughout.' },
			{ k: 'chan', label: 'Which versions', type: 'pick', def: 'pre', apply: 'now', opts: () => [['stable', 'Releases only'], ['pre', 'Releases and pre-releases']], tip: 'Pre-releases (rc) get features first.' },
			{ k: 'now', label: 'Update now', type: 'action', cta: 'Update', when: () => control().version !== control().latest, run: () => ACT.updateNow(), tip: 'Installs ' + control().latest + '.' },
		] },
		{ id: 'address', name: 'Address & signing in', icon: 'key', lines: [
			{ k: 'addr', label: 'Its address', type: 'text', mono: true, def: 'control.kraftysprouts.app', apply: 'now', tip: 'Where you open the dashboard. HTTPS is set up by itself.' },
			{ k: '2fa', label: 'Two-step sign-in', type: 'pick', def: 'owners', apply: 'now', opts: () => [['all', 'Everyone'], ['owners', 'Owners'], ['none', 'Nobody']], tip: 'Who must use a code from an app as well as a password.' },
		] },
		{ id: 'kept', name: 'What is kept', icon: 'box', lines: [
			{ k: 'act', label: 'Activity', type: 'pick', def: 90, apply: 'now', opts: () => [[30, '30 days'], [90, '90 days'], [365, '1 year']], tip: 'Who did what, and when.' },
			{ k: 'met', label: 'Metrics', type: 'pick', def: 30, apply: 'now', opts: () => [[7, '7 days'], [30, '30 days'], [90, '90 days']], tip: 'CPU, memory, requests and the rest, for the charts.' },
		] },
		{ id: 'own', name: 'Its own backup', icon: 'shield', lines: [
			{ k: 'on', label: 'Back up Stackstead itself', type: 'switch', def: true, apply: 'now', tip: 'Its database and settings, so a new control server can take over.' },
			{ k: 'at', label: 'At', type: 'pick', def: '03:30', apply: 'now', opts: () => [['01:30', '01:30'], ['03:30', '03:30'], ['05:30', '05:30']], tip: 'In your time zone (' + tzOffset() + ').' },
		] },
	],

	workspace: [
		{ id: 'general', name: 'General', icon: 'gear', lines: [
			{ k: 'name', label: 'Workspace name', type: 'text', apply: 'now', get: () => S.workspace.name, put: (x, v) => (S.workspace.name = v), def: 'Krafty Sprouts Media', tip: 'Shown at the top of the sidebar and in alerts.' },
			{ k: 'domain', label: 'Address for new apps', type: 'text', mono: true, def: 'kraftysprouts.app', apply: 'now', tip: 'A new app gets name.kraftysprouts.app with HTTPS the moment it is live. Its own domain can be added any time.' },
			{ k: 'tz', label: 'Times are shown in', type: 'pick', def: 'local', apply: 'now', opts: () => [['local', 'Your time zone: ' + tzName() + ' (' + tzOffset() + ')'], ['UTC', 'UTC']], tip: 'Every time on every page, read from your browser. Logs keep UTC underneath.' },
		] },
		{ id: 'people', name: 'People', icon: 'users', custom: 'people', lines: [] },
		{ id: 'git', name: 'GitHub', icon: 'github', lines: [
			{ k: 'gh', label: 'Connected', type: 'info', value: 'Krafty-Sprouts-Media-LLC and iamkingsleyf', tip: 'Through the Stackstead GitHub App. It reads only the repositories you shared with it.' },
			{ k: 'ghAdd', label: 'Share more repositories', type: 'action', cta: 'Open GitHub', run: () => toast('This opens GitHub', 'Links to live sites are off in the demo.', 'brand') },
		] },
		{ id: 'notify', name: 'Where alerts go', icon: 'bell', lines: [
			{ k: 'where', label: 'Where an outage goes now', type: 'info', value: 'An outage reaches Krafty Ops on Telegram and email to kingsley@kraftysprouts.com, at any hour.' },
			{ k: 'tg', label: 'Telegram: Krafty Ops', type: 'info', value: 'To the Krafty Ops group · Tested' },
			{ k: 'tgLv', label: 'Krafty Ops hears', type: 'pick', def: 'wt', apply: 'now', opts: () => [['wt', 'Wake me and Tell me today'], ['w', 'Only Wake me'], ['all', 'Everything, even Just keep it']], tip: 'Wake me: outages and data at risk, at any hour. Tell me today: a failed deploy, slow requests. Just keep it: on the Alerts page only.' },
			{ k: 'mail', label: 'Mail service', type: 'action', cta: 'Change', tip: 'smtp.zeptomail.com, from Stackstead <alerts@kraftysprouts.com> · Tested. Sends alerts to people and to Other addresses.', run: () => toast('The mail form opens beside the page', 'Saving sends you a test.', 'brand') },
			{ k: 'others', label: 'Other addresses', type: 'text', def: '', apply: 'now', tip: 'A shared inbox, for example. A change sends a test.' },
			{ k: 'who', label: 'Who gets email', type: 'info', value: 'Owners and admins: Everything. Developers and viewers: Only what is mine.', tip: 'Each person can change their own under Your account.' },
			{ k: 'slack', label: 'Slack', type: 'switch', def: false, apply: 'now', tip: 'Connect a channel to turn it on.' },
			{ k: 'quiet', label: 'Quiet hours', type: 'pick', def: '23', apply: 'now', opts: () => [['off', 'None'], ['23', '23:00 to 07:00'], ['22', '22:00 to 08:00']], tip: 'Starts at 23:00. In ' + tzName() + '. Tell me today waits for one morning message; Wake me still comes.' },
		] },
		{ id: 'ai', name: 'Assistant', icon: 'sparkle', lines: [
			{ k: 'prov', label: 'Provider', type: 'pick', def: 'anthropic', apply: 'now', opts: () => [['anthropic', 'Anthropic'], ['openai', 'OpenAI'], ['off', 'Off']], tip: 'Your own key, stored sealed on the control server.' },
			{ k: 'may', label: 'It may, by itself', type: 'pick', def: 'ask', apply: 'now', opts: () => [['ask', 'Nothing: it always asks'], ['safe', 'Restarts and clean-ups'], ['read', 'Only read']], tip: 'Anything else it would change waits under Assistant, Waiting, for your Approve.' },
			{ k: 'logs', label: 'It reads logs', type: 'switch', def: true, apply: 'now', tip: 'To explain failures. Secret values are never sent to it.' },
		] },
		{ id: 'backups', name: 'Backups', icon: 'shield', lines: [
			{ k: 'store', label: 'Kept in', type: 'info', value: 'Cloudflare R2, ksm-stackstead, encrypted', tip: 'Off the servers, so a lost server does not take its backups with it.' },
			{ k: 'at', label: 'Every night at', type: 'pick', def: '02:00', apply: 'now', opts: () => [['01:00', '01:00'], ['02:00', '02:00'], ['03:00', '03:00']], tip: 'In your time zone (' + tzOffset() + ').' },
			{ k: 'keep', label: 'Kept for', type: 'pick', def: 14, apply: 'now', opts: () => [[7, '7 nights'], [14, '14 nights'], [30, '30 nights']], tip: 'Older backups are removed after this.' },
			{ k: 'test', label: 'Test a restore', type: 'pick', def: 'week', apply: 'now', opts: () => [['week', 'Every week'], ['month', 'Every month'], ['never', 'Never']], tip: 'Restores the newest backup into a throwaway copy and checks it opens. A backup never tested is a hope.' },
		] },
		{ id: 'way', name: 'The Stackstead way', icon: 'compass', lines: [
			{ k: 'propose', label: 'Add an app proposes the standard shape', type: 'switch', def: true, apply: 'now', tip: 'Anything doing a job Stackstead does (its own nginx, cron or backup containers) is left out by default, with a switch to keep it.' },
			{ k: 'count', label: 'Count exceptions on Home', type: 'switch', def: true, apply: 'now', tip: 'An app that keeps something non-standard is marked, and counted on Home, so it is never the quiet default.' },
			{ k: 'guide', label: 'The guide', type: 'action', cta: 'Read it', run: () => go('app/telema/way'), tip: 'What Stackstead does for every app, and what each app does itself.' },
		] },
		{ id: 'account', name: 'Your account', icon: 'users', lines: [
			{ k: 'theme', label: 'Colours', type: 'pick', apply: 'now', get: () => S.ui.theme, put: (x, v) => { if (v !== S.ui.theme) ACT.theme() }, def: 'light', opts: () => [['light', 'Light'], ['dark', 'Dark']], tip: 'Also on the moon button at the top.' },
			{ k: 'alerts', label: 'Alerts by email', type: 'pick', def: 'all', apply: 'now', opts: () => [['all', 'Everything'], ['wake', 'Only what wakes me'], ['mine', 'Only what is mine'], ['none', 'None']], tip: 'Your role starts you at Everything (owners and admins) or Only what is mine.' },
			{ k: 'twostep', label: 'Two-step sign-in', type: 'info', value: 'On, with an authenticator app', tip: 'Required for owners.' },
		] },
	],
}

// ============================================================ the engine
function scopeThing(scope, id) {
	if (scope === 'app') return appOf(id)
	if (scope === 'server' || scope === 'control') return srvOf(id)
	return S.workspace
}
function sLines(scope, thing, sec) {
	const ls = typeof sec.lines === 'function' ? sec.lines(thing) : sec.lines
	return ls.filter((l) => !l.when || l.when(thing))
}
function sDef(thing, l) { return typeof l.def === 'function' ? l.def(thing) : l.def }
function sVal(scope, thing, l) {
	if (l.get) return l.get(thing)
	thing.set = thing.set || {}
	return l.k in thing.set ? thing.set[l.k] : sDef(thing, l)
}
function sChanged(scope, thing, l) { return ['switch', 'pick', 'number', 'text'].includes(l.type) && l.def !== undefined && sVal(scope, thing, l) !== sDef(thing, l) }
function sOpts(thing, l) { return l.opts ? l.opts(thing) : [] }
function sLabel(thing, l, v) {
	if (l.type === 'switch') return v ? 'On' : 'Off'
	if (l.type === 'pick') { const o = sOpts(thing, l).find((x) => x[0] === v); return o ? o[1] : String(v) }
	if (v === '' || v == null) return l.empty || 'Empty'
	return String(v)
}
function sPut(scope, thing, l, v) {
	const old = sVal(scope, thing, l)
	if (old === v) return
	const put = (x) => { if (l.put) l.put(thing, x); else { thing.set = thing.set || {}; thing.set[l.k] = x } }
	put(v)
	const label = sLabel(thing, l, v)
	if (scope === 'app' && l.apply === 'deploy') {
		stage(thing.id, 'set.' + l.k, l.label, label)
		const list = S.pending[thing.id]
		list[list.length - 1].undo = () => put(old)
	} else if (l.apply === 'restart' && l.part) {
		const p = l.part
		p.status = 'restarting'
		toast(l.label + ': ' + label, 'Restarting ' + p.name + ' to apply it. No deploy needed.', 'ok', () => { put(old); render() })
		setTimeout(() => { if (p.status === 'restarting') { p.status = 'running'; render() } }, 2600)
	} else toast(l.label + ': ' + label, 'Saved. Applies at once.', 'ok', () => { put(old); render() })
	render()
}

// Clicks and typing on a settings line: "scope|thing|key|value".
function sFind(arg) {
	const [scope, id, k, ...rest] = arg.split('|')
	const thing = scopeThing(scope, id)
	for (const sec of SETTINGS[scope]) for (const l of sLines(scope, thing, sec)) if (l.k === k) return { scope, thing, l, v: rest.join('|') }
	return {}
}
ACT.sToggle = (a) => { const { scope, thing, l } = sFind(a); sPut(scope, thing, l, !sVal(scope, thing, l)) }
ACT.sPick = (a) => { const { scope, thing, l, v } = sFind(a); const o = sOpts(thing, l).find((x) => String(x[0]) === v); if (o) sPut(scope, thing, l, o[0]) }
INPUT.sSelect = (val, el) => ACT.sPick(el.dataset.a + '|' + val)
ACT.sStep = (a) => {
	const { scope, thing, l, v } = sFind(a)
	const max = typeof l.max === 'function' ? l.max(thing) : l.max ?? 99
	const n = clamp(sVal(scope, thing, l) + +v, l.min ?? 0, max)
	sPut(scope, thing, l, n)
}
ACT.sReset = (a) => { const { scope, thing, l } = sFind(a); sPut(scope, thing, l, sDef(thing, l)) }
ACT.sAction = (a) => { const { thing, l } = sFind(a); l.run(thing) }
ACT.sEdit = (a) => { S.ui.sEdit = a; render(); setTimeout(() => { const el = $('#sedit'); if (el) { el.focus(); el.select() } }, 20) }
ACT.sEditCancel = () => { S.ui.sEdit = null; render() }
ACT.sEditSave = () => { const el = $('#sedit'); const { scope, thing, l } = sFind(S.ui.sEdit); S.ui.sEdit = null; sPut(scope, thing, l, el.value.trim()); render() }
ENTER.sedit = () => ACT.sEditSave()
INPUT.sFind = (v) => { S.ui.sFind = v; render() }
ACT.sOnly = () => { S.ui.sOnly = !S.ui.sOnly; render() }

function sControl(scope, thing, l) {
	const id = (thing.id || 'ws')
	const a = `${scope}|${id}|${l.k}`
	const v = l.type === 'info' || l.type === 'action' ? null : sVal(scope, thing, l)
	if (l.type === 'switch') return sw(v, 'sToggle', a, l.label)
	if (l.type === 'pick') {
		const opts = sOpts(thing, l)
		const short = opts.length <= 4 && opts.every((o) => o[1].length <= 13)
		if (short) return segHTML('sPick', opts.map((o) => [a + '|' + o[0], o[1]]), a + '|' + v, 'sm')
		return `<select class="select" data-ch="sSelect" data-a="${esc(a)}" aria-label="${esc(l.label)}">${opts.map((o) => `<option value="${esc(o[0])}" ${o[0] === v ? 'selected' : ''}>${esc(o[1])}</option>`).join('')}</select>`
	}
	if (l.type === 'number') {
		const max = typeof l.max === 'function' ? l.max(thing) : l.max ?? 99
		return `<span class="stepper"><button class="btn ghost icon sm ${v <= (l.min ?? 0) ? 'off' : ''}" data-act="sStep" data-a="${a}|-1" aria-label="Fewer" data-tip="Fewer">${ic('minus')}</button><b class="num">${v}</b><button class="btn ghost icon sm ${v >= max ? 'off' : ''}" data-act="sStep" data-a="${a}|1" aria-label="More" data-tip="${v >= max ? 'No room for another on this server' : 'More'}">${ic('plus')}</button></span>`
	}
	if (l.type === 'text') {
		if (S.ui.sEdit === a) return `<span class="row-flex" style="flex-wrap:nowrap"><input id="sedit" class="input ${l.mono ? 'mono' : ''}" style="width:240px;height:32px" value="${esc(v)}" data-enter="sedit" aria-label="${esc(l.label)}"><button class="btn sm primary" data-act="sEditSave">Save</button><button class="btn sm ghost" data-act="sEditCancel">Cancel</button></span>`
		return `<span class="valtxt ${l.mono ? 'mono' : ''} ${v === '' ? 'muted' : ''}">${esc(v === '' ? l.empty || 'Empty' : v)}</span><button class="link small" data-act="sEdit" data-a="${a}">Change</button>`
	}
	if (l.type === 'action') return `<button class="btn sm ${l.danger ? 'danger' : ''}" data-act="sAction" data-a="${a}">${esc(l.cta)}</button>`
	if (l.type === 'info') return `<span class="valtxt" style="white-space:normal;text-align:right">${esc(typeof l.value === 'function' ? l.value(thing) : l.value)}</span>`
	return ''
}
function applyWord(l) { return l.apply === 'deploy' ? 'Waits for the next deploy, with the other changes' : l.apply === 'restart' ? 'Applies with a restart of that part, no deploy' : l.apply === 'now' ? 'Applies at once' : '' }
function sLine(scope, thing, sec, l) {
	const a = `${scope}|${thing.id || 'ws'}|${l.k}`
	const changed = sChanged(scope, thing, l)
	const defTxt = l.def !== undefined && l.type !== 'action' && l.type !== 'info' ? 'Default: ' + sLabel(thing, l, sDef(thing, l)) : ''
	return `<div class="sline" id="set-${sec.id}-${esc(l.k)}">
		<div class="sl"><span>${esc(l.label)}${l.tip ? hint(l.tip, [defTxt, applyWord(l)].filter(Boolean).join('. ')) : ''}${changed ? '<span class="chgdot" data-tip="Changed from the default"></span>' : ''}</span>${l.hint ? `<span class="sh">${esc(l.hint)}</span>` : ''}</div>
		<div class="sv">${changed ? `<button class="small muted ulink" data-act="sReset" data-a="${a}">Reset</button>` : ''}${sControl(scope, thing, l)}</div>
	</div>`
}
/** The settings screen of any thing: sections on the left, one line per setting. */
function settingsPane(scope, thing, base, secId, extra = {}) {
	const all = SETTINGS[scope]
	const q = S.ui.sFind.trim().toLowerCase()
	const wide = !!q || S.ui.sOnly
	const cur = all.find((s) => s.id === secId) || all[0]
	const shown = wide ? all : [cur]
	const changedIn = (sec) => sLines(scope, thing, sec).filter((l) => sChanged(scope, thing, l)).length
	const total = sum(all, changedIn)
	let body = ''
	for (const sec of shown) {
		if (sec.custom) { if (!wide) body += `<section class="sset"><h2 class="h2">${esc(sec.name)}</h2>${extra[sec.custom] ? extra[sec.custom]() : ''}</section>`; continue }
		let ls = sLines(scope, thing, sec)
		if (q) ls = ls.filter((l) => (l.label + ' ' + (l.tip || '') + ' ' + sec.name).toLowerCase().includes(q))
		if (S.ui.sOnly) ls = ls.filter((l) => sChanged(scope, thing, l))
		if (!ls.length) continue
		body += `<section class="sset"><h2 class="h2 ${sec.id === 'danger' ? 'bad-t' : ''}" style="margin-bottom:4px">${esc(sec.name)}</h2><div>${ls.map((l) => sLine(scope, thing, sec, l)).join('')}</div></section>`
	}
	if (!body) body = `<p class="empty">${S.ui.sOnly && !q ? 'Everything here is still on its default.' : 'No setting called that.'}${q ? ` <button class="link" data-act="askSetting" data-a="${esc(q)}">Ask the assistant</button>` : ''}</p>`
	return `<div class="row-flex" style="gap:14px 22px">
			<label class="searchbox" style="width:min(300px,100%)">${ic('search', 'sm')}<input id="sfind" class="input" placeholder="Find a setting" value="${esc(S.ui.sFind)}" data-in="sFind" aria-label="Find a setting"></label>
			<button class="row-flex" style="gap:9px;font-size:13.5px;color:var(--ink-2)" data-act="sOnly"><span class="sw ${S.ui.sOnly ? 'on' : ''}" aria-hidden="true"></span>Only what I changed ${total ? `<span class="tag brand num">${total}</span>` : ''}</button>
		</div>
		<div class="set-wrap">
			<nav class="snav" aria-label="Sections" style="${wide ? 'opacity:.45' : ''}">${all.map((sec) => `<a href="#/${base}/${sec.id}" class="${!wide && sec === cur ? 'on' : ''} ${sec.id === 'danger' ? 'danger' : ''}">${ic(sec.icon)}<span>${esc(sec.name)}</span>${changedIn(sec) ? '<span class="chg"></span>' : ''}</a>`).join('')}</nav>
			<div style="min-width:0;max-width:700px">${body}</div>
		</div>`
}
ACT.askSetting = (q) => openAI('Where is the setting for "' + q + '"?')

/** Settings that match a search, for Ctrl K: the current app first, then the rest. */
function settingHits(q) {
	const out = []
	const scan = (scope, thing, base, where) => {
		for (const sec of SETTINGS[scope]) {
			if (sec.custom) continue
			for (const l of sLines(scope, thing, sec)) if ((l.label + ' ' + sec.name).toLowerCase().includes(q)) out.push({ g: 'Settings', icon: 'sliders', t: l.label, s: where + ', ' + sec.name, run: () => { S.ui.flash = sec.id + '-' + l.k; go(base + '/' + sec.id) } })
		}
	}
	const a = R.name === 'app' && appOf(R.id) ? appOf(R.id) : appOf('telema')
	scan('app', a, 'app/' + a.id + '/settings', a.name)
	const sv = R.name === 'server' && srvOf(R.id) && R.id !== 'control-01' ? srvOf(R.id) : srvOf('apps-01')
	scan('server', sv, 'server/' + sv.id + '/settings', sv.name)
	scan('control', control(), 'server/control-01/settings', 'control-01')
	scan('workspace', S.workspace, 'settings', 'Workspace')
	return out.slice(0, 12)
}
