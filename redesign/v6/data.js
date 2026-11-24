// Stackstead demo v6: the sample installation.
// The app names, their parts and their variable names are the owner's real
// projects (redesign/real-inventory.md). Servers, addresses, numbers and times
// are sample values. Nothing here talks to a real server.
//
// The unit is the APP. An app owns its parts (web, worker, databases, files);
// lists show apps, and the parts sit inside them.

const T0 = Date.now()
const MIN = 60000, HOUR = 3600000, DAY = 86400000
const ago = (ms) => T0 - ms
/** Last night's backup run: 02:00 in the viewer's own time zone. */
const LAST_NIGHT = (() => { const d = new Date(T0); d.setHours(2, 0, 0, 0); if (d.getTime() > T0) d.setDate(d.getDate() - 1); return d.getTime() })()
const rnd = (a, b) => a + Math.random() * (b - a)
const clamp = (v, a, b) => Math.max(a, Math.min(b, v))

/** A believable history for a live number: it wanders around `base`. */
function wander(base, spread, n = 60) {
	const out = []
	let v = base
	for (let i = 0; i < n; i++) {
		v = clamp(v + rnd(-spread, spread), base * 0.5, base * 1.6)
		out.push(+v.toFixed(2))
	}
	return out
}

/** One part of an app. kind: web | worker | db | cache | search | files | job | proxy */
function part(id, name, kind, o = {}) {
	const p = Object.assign({
		id, name, kind, tech: '', status: 'running', copies: 1, running: 1,
		memLimit: 256, mem: 120, cpu: 2, diskGb: 0, port: null, public: false,
		reaches: [], managed: false, external: false, restarts: 0,
	}, o)
	p.hist = { cpu: wander(p.cpu, Math.max(0.6, p.cpu * 0.18)), mem: wander(p.mem, Math.max(4, p.mem * 0.03)) }
	return p
}

function dep(id, app, status, commit, msg, at, took, by = 'push', extra = {}) {
	return Object.assign({ id, app, status, commit, msg, at, took, by, step: 99, log: [] }, extra)
}

window.makeData = function () {
	return {
		workspace: { name: 'Krafty Sprouts Media', short: 'KS', domain: 'kraftysprouts.app' },
		me: { name: 'Kingsley Felix', first: 'Kingsley', initials: 'KF', role: 'Owner' },

		// ------------------------------------------------------------ servers
		servers: [
			{ id: 'control-01', name: 'control-01', role: 'control', provider: 'Hetzner', plan: 'CAX11', region: 'Helsinki', arch: 'Arm',
				vcpu: 2, ramMb: 4096, diskGb: 40, sysMb: 1180, diskUsed: 12.4, cpu: 9, net: 0.4, os: 'Ubuntu 24.04', ip: '203.0.113.10',
				version: '0.6.0-rc.3', latest: '0.6.0-rc.4', since: ago(19 * DAY), status: 'ok' },
			{ id: 'apps-01', name: 'apps-01', role: 'server', provider: 'Hetzner', plan: 'CCX33', region: 'Helsinki', arch: 'x86',
				vcpu: 8, ramMb: 16384, diskGb: 160, sysMb: 900, diskUsed: 129.6, cpu: 23, net: 6.1, os: 'Ubuntu 24.04', ip: '203.0.113.24',
				since: ago(17 * DAY), status: 'warn', oldImagesGb: 9.4, buildMb: 1024, latency: 4 },
			{ id: 'apps-02', name: 'apps-02', role: 'server', provider: 'Hetzner', plan: 'CPX31', region: 'Falkenstein', arch: 'x86',
				vcpu: 4, ramMb: 8192, diskGb: 160, sysMb: 640, diskUsed: 71.2, cpu: 31, net: 3.4, os: 'Ubuntu 24.04', ip: '203.0.113.57',
				since: ago(12 * DAY), status: 'ok', oldImagesGb: 2.1, buildMb: 2048, latency: 21 },
			{ id: 'test-01', name: 'test-01', role: 'server', provider: 'Hetzner', plan: 'CX22', region: 'Helsinki', arch: 'x86',
				vcpu: 1, ramMb: 1024, diskGb: 25, sysMb: 380, diskUsed: 3.1, cpu: 2, net: 0.1, os: 'Ubuntu 24.04', ip: '203.0.113.88',
				since: ago(38 * MIN), status: 'ok', oldImagesGb: 0, buildMb: 512, latency: 3 },
		],

		// ------------------------------------------------------------ apps
		apps: [
			{
				id: 'telema', name: 'Telema', what: 'Project workspace: tasks and keywords', fw: 'Next.js', mono: 'N', hue: 222,
				repo: 'Krafty-Sprouts-Media-LLC/Telema', branch: 'main', server: 'apps-01', address: 'telema.kraftysprouts.app', rps: 6.1,
				parts: [
					part('web', 'Web', 'web', { tech: 'Next.js 16', port: 3000, public: true, copies: 2, running: 2, memLimit: 512, mem: 410, cpu: 7, reaches: ['pg', 'redis', 'files'] }),
					part('worker', 'Worker', 'worker', { tech: 'The same build, BullMQ', memLimit: 512, mem: 506, cpu: 11, status: 'failing', restarts: 3, reaches: ['pg', 'redis', 'files'] }),
					part('pg', 'PostgreSQL 18', 'db', { tech: 'Run by Stackstead, 18.1', managed: true, port: 5432, memLimit: 512, mem: 220, cpu: 3, diskGb: 3.1 }),
					part('redis', 'Redis 8', 'cache', { tech: 'Run by Stackstead, 8.2', managed: true, port: 6379, memLimit: 128, mem: 48, cpu: 1, diskGb: 0.2 }),
					part('files', 'Files', 'files', { tech: 'Cloudflare R2, off the server', external: true, memLimit: 0, mem: 0, cpu: 0 }),
				],
				todo: [
					{ t: 'Listens on PORT, on all addresses', done: true },
					{ t: 'Answers GET /healthz quickly', done: true },
					{ t: 'Worker stops cleanly on SIGTERM: call worker.close() before exiting', done: false, why: 'Today a deploy can cut a job in half.' },
					{ t: 'Run prisma migrate deploy as the release command, not when the app starts', done: false, why: 'Two copies starting at once both try to migrate.' },
				],
				exceptions: [],
			},
			{
				id: 'bingegy', name: 'Bingegy', what: 'TV and movie tracker', fw: 'Next.js', mono: 'B', hue: 280,
				repo: 'Krafty-Sprouts-Media-LLC/Bingegy', branch: 'main', server: 'apps-01', address: 'bingegy.com', rps: 4.2,
				parts: [
					part('web', 'Web', 'web', { tech: 'Next.js and Hono', port: 3000, public: true, memLimit: 768, mem: 520, cpu: 6, reaches: ['pg', 'redis', 'search', 'files'] }),
					part('pg', 'PostgreSQL 18', 'db', { tech: 'Run by Stackstead, with pgvector', managed: true, port: 5432, memLimit: 1024, mem: 610, cpu: 4, diskGb: 8.4 }),
					part('redis', 'Redis 8', 'cache', { tech: 'Run by Stackstead', managed: true, port: 6379, memLimit: 128, mem: 61, cpu: 1 }),
					part('search', 'Meilisearch', 'search', { tech: 'A plain part, its folder backed up', port: 7700, memLimit: 512, mem: 340, cpu: 2, diskGb: 2.6 }),
					part('files', 'Files', 'files', { tech: 'RustFS, a plain part', port: 9000, memLimit: 256, mem: 96, cpu: 1, diskGb: 14.2 }),
				],
				todo: [
					{ t: 'Listens on PORT, on all addresses', done: true },
					{ t: 'Answers GET /healthz quickly', done: true },
					{ t: 'Set cache headers for poster images in Hono (nginx used to)', done: false },
				],
				exceptions: [],
			},
			{
				id: 'beleteye', name: 'Beleteye', what: 'Web app with background jobs', fw: 'Next.js', mono: 'Be', hue: 160,
				repo: 'Krafty-Sprouts-Media-LLC/Beleteye', branch: 'main', server: 'apps-01', address: 'beleteye.com', rps: 1.8,
				parts: [
					part('web', 'Web', 'web', { tech: 'Next.js 15', port: 3000, public: true, memLimit: 512, mem: 330, cpu: 4, reaches: ['pg', 'redis'] }),
					part('worker', 'Worker', 'worker', { tech: 'The same build, BullMQ', memLimit: 384, mem: 190, cpu: 3, reaches: ['pg', 'redis'] }),
					part('pg', 'PostgreSQL 18', 'db', { tech: 'Run by Stackstead', managed: true, port: 5432, memLimit: 512, mem: 240, cpu: 2, diskGb: 1.9 }),
					part('redis', 'Redis 8', 'cache', { tech: 'Run by Stackstead', managed: true, port: 6379, memLimit: 128, mem: 30, cpu: 1 }),
				],
				todo: [{ t: 'Listens on PORT, on all addresses', done: true }, { t: 'Answers GET /healthz quickly', done: true }, { t: 'Stops cleanly on SIGTERM', done: true }],
				exceptions: [],
			},
			{
				id: 'teme', name: 'Teme', what: 'Laravel CMS with a React admin', fw: 'Laravel', mono: 'Te', hue: 12,
				repo: 'Krafty-Sprouts-Media-LLC/temecms', branch: 'main', server: 'apps-01', address: 'temecms.com', rps: 2.3,
				parts: [
					part('web', 'Web', 'web', { tech: 'PHP 8.4, Laravel 12', port: 8080, public: true, memLimit: 512, mem: 300, cpu: 5, reaches: ['pg', 'pg2', 'cache'] }),
					part('cron', 'ofelia', 'job', { tech: 'A cron container, kept as an exception', memLimit: 64, mem: 18, cpu: 0.4, reaches: ['web'] }),
					part('pg', 'PostgreSQL 18', 'db', { tech: 'Run by Stackstead, content', managed: true, port: 5432, memLimit: 512, mem: 260, cpu: 2, diskGb: 4.4 }),
					part('pg2', 'PostgreSQL 18', 'db', { tech: 'Run by Stackstead, analytics', managed: true, port: 5432, memLimit: 256, mem: 120, cpu: 1, diskGb: 1.2 }),
					part('cache', 'Valkey 8', 'cache', { tech: 'Run by Stackstead', managed: true, port: 6379, memLimit: 128, mem: 40, cpu: 1 }),
				],
				todo: [
					{ t: 'Listens on PORT, on all addresses', done: true },
					{ t: 'Move schedule:run into a Scheduled part, then drop ofelia', done: false, why: 'Stackstead alerts when a scheduled run fails or is missed; ofelia does not.' },
				],
				exceptions: [{ id: 'ofelia', t: 'Runs its own cron container (ofelia)', standard: 'Scheduled jobs are parts Stackstead runs, with alerts when one fails or is missed.' }],
			},
			{
				id: 'almanica', name: 'almanica', what: 'US seasonal "near me" reference', fw: 'Next.js', mono: 'a', hue: 96,
				repo: 'Krafty-Sprouts-Media-LLC/almanica', branch: 'main', server: 'apps-01', address: 'almanica.com', rps: 3.4,
				parts: [part('web', 'Web', 'web', { tech: 'Next.js 16, static pages', port: 3000, public: true, memLimit: 384, mem: 210, cpu: 3 })],
				todo: [{ t: 'Listens on PORT, on all addresses', done: true }, { t: 'Answers GET /healthz quickly', done: true }],
				exceptions: [],
			},
			{
				id: 'biribo', name: 'Biribo', what: 'Internal finance and BI', fw: 'Next.js', mono: 'Bi', hue: 196,
				repo: 'Krafty-Sprouts-Media-LLC/Biribo', branch: 'main', server: 'apps-01', address: 'biribo.kraftysprouts.app', rps: 0.3,
				parts: [
					part('web', 'Web', 'web', { tech: 'Next.js 16', port: 3000, public: true, memLimit: 512, mem: 260, cpu: 2, reaches: ['pg'] }),
					part('pg', 'PostgreSQL 17', 'db', { tech: 'Run by Stackstead', managed: true, port: 5432, memLimit: 512, mem: 180, cpu: 1, diskGb: 0.8 }),
				],
				todo: [{ t: 'Listens on PORT, on all addresses', done: true }, { t: 'Answers GET /healthz quickly', done: false }],
				exceptions: [],
			},
			{
				id: 'searchtura', name: 'Searchtura', what: 'Search tool', fw: 'Express', mono: 'S', hue: 38,
				repo: 'iamkingsleyf/Searchtura', branch: 'main', server: 'apps-01', address: 'searchtura.com', rps: 0.9,
				parts: [
					part('nginx', 'nginx', 'proxy', { tech: 'Its own proxy, kept as an exception', port: 80, public: true, memLimit: 64, mem: 12, cpu: 0.5, reaches: ['app'] }),
					part('app', 'App', 'web', { tech: 'Express on Node 22', port: 3000, memLimit: 256, mem: 120, cpu: 2 }),
				],
				todo: [{ t: 'Set cache headers for /static in Express (nginx does it today)', done: false }, { t: 'Then switch off "Keep its own nginx"', done: false }],
				exceptions: [{ id: 'nginx', t: 'Runs its own nginx in front of the app', standard: "Stackstead's proxy does HTTPS, compression, security headers and the upload limit." }],
			},
			{
				id: 'pinney', name: 'Pinney', what: 'App with a worker', fw: 'React', mono: 'P', hue: 330,
				repo: 'Krafty-Sprouts-Media-LLC/Pinney', branch: 'main', server: 'apps-01', address: 'pinney.app', rps: 0.7,
				parts: [
					part('web', 'Web', 'web', { tech: 'React and Node', port: 3000, public: true, memLimit: 384, mem: 190, cpu: 2, reaches: ['pg'] }),
					part('worker', 'Worker', 'worker', { tech: 'Calls the Anthropic API', memLimit: 256, mem: 120, cpu: 1, reaches: ['pg'] }),
					part('pg', 'PostgreSQL 17', 'db', { tech: 'Run by Stackstead', managed: true, port: 5432, memLimit: 512, mem: 150, cpu: 1, diskGb: 0.6 }),
				],
				todo: [{ t: 'Listens on PORT, on all addresses', done: true }],
				exceptions: [],
			},
			{
				id: 'countlytics', name: 'Countlytics', what: 'Analytics for publishers, no cookies', fw: 'Next.js', mono: 'C', hue: 250,
				repo: 'Krafty-Sprouts-Media-LLC/Countlytics', branch: 'main', server: 'apps-02', address: 'countlytics.com', rps: 11.4,
				parts: [
					part('web', 'Web', 'web', { tech: 'Next.js 16', port: 3000, public: true, memLimit: 768, mem: 540, cpu: 8, reaches: ['ch', 'pg'] }),
					part('ch', 'ClickHouse', 'db', { tech: 'A plain part, its folder backed up', port: 8123, memLimit: 2048, mem: 1460, cpu: 12, diskGb: 22.6 }),
					part('pg', 'PostgreSQL 18', 'db', { tech: 'Run by Stackstead', managed: true, port: 5432, memLimit: 1024, mem: 880, cpu: 4, diskGb: 3.8 }),
				],
				todo: [{ t: 'Listens on PORT, on all addresses', done: true }, { t: 'Answers GET /healthz quickly', done: true }],
				exceptions: [],
			},
			{
				id: 'biobele', name: 'biobele', what: 'One article in; graphics, posts, videos out', fw: 'Next.js', mono: 'bb', hue: 140,
				repo: 'Krafty-Sprouts-Media-LLC/biobele', branch: 'main', server: 'apps-02', address: 'biobele.com', rps: 0.6,
				parts: [
					part('web', 'Web', 'web', { tech: 'Next.js 16', port: 3000, public: true, memLimit: 512, mem: 280, cpu: 3, reaches: ['pg', 'files'] }),
					part('light', 'Light worker', 'worker', { tech: 'Graphics and posts', memLimit: 512, mem: 300, cpu: 6, reaches: ['pg', 'files'] }),
					part('media', 'Media worker', 'worker', { tech: 'Video and audio (ffmpeg)', memLimit: 1536, mem: 980, cpu: 22, reaches: ['pg', 'files'] }),
					part('pg', 'PostgreSQL 18', 'db', { tech: 'Run by Stackstead', managed: true, port: 5432, memLimit: 512, mem: 230, cpu: 1, diskGb: 2.2 }),
					part('files', 'Files', 'files', { tech: 'Cloudflare R2, off the server', external: true, memLimit: 0, mem: 0, cpu: 0 }),
				],
				todo: [{ t: 'Listens on PORT, on all addresses', done: true }, { t: 'Media worker stops cleanly on SIGTERM', done: false }],
				exceptions: [],
			},
			// An app from a ready-made image, not a repository (gap 3, 2026-11-24).
			{
				id: 'kuma', name: 'Uptime Kuma', what: 'Status checks for the team, from a ready-made image', fw: 'Image', mono: 'UK', hue: 168,
				source: 'image', image: 'louislam/uptime-kuma', tag: '1', branch: '', server: 'apps-02', address: 'status.kraftysprouts.app', rps: 0.2,
				parts: [
					part('web', 'Web', 'web', { tech: 'louislam/uptime-kuma:1, from Docker Hub', port: 3001, public: true, memLimit: 256, mem: 110, cpu: 1, diskGb: 0.3 }),
				],
				todo: [],
				exceptions: [],
			},
		],

		// ------------------------------------------------------------ variables (Telema's in full; the rest made from a pattern)
		vars: {
			telema: [
				{ k: 'DATABASE_URL', from: 'stackstead', note: 'From PostgreSQL 18', secret: true, v: 'postgres://telema:••••@telema-pg:5432/telema' },
				{ k: 'REDIS_URL', from: 'stackstead', note: 'From Redis 8', secret: true, v: 'redis://telema-redis:6379' },
				{ k: 'PUBLIC_URL', from: 'stackstead', note: 'Its address', v: 'https://telema.kraftysprouts.app' },
				{ k: 'PORT', from: 'stackstead', note: 'Each part with a port', v: '3000' },
				{ k: 'STACKSTEAD_APP', from: 'stackstead', note: 'Who it is', v: 'telema' },
				{ k: 'STACKSTEAD_PART', from: 'stackstead', note: 'web or worker, per part', v: 'web' },
				{ k: 'STACKSTEAD_ENVIRONMENT', from: 'stackstead', note: 'Which copy', v: 'production' },
				{ k: 'AUTH_SECRET', from: 'stackstead', note: 'Made for it, 48 characters', secret: true, v: 'k3H9••••••••••••••••Qz' },
				{ k: 'GOOGLE_CLIENT_ID', from: 'you', v: '58213-telema.apps.googleusercontent.com' },
				{ k: 'GOOGLE_CLIENT_SECRET', from: 'you', secret: true, v: 'GOCSPX-••••••••••••' },
				{ k: 'S3_ENDPOINT', from: 'you', v: 'https://<account>.r2.cloudflarestorage.com' },
				{ k: 'S3_BUCKET', from: 'you', v: 'telema-files' },
				{ k: 'S3_ACCESS_KEY_ID', from: 'you', secret: true, v: '6f1c••••••••' },
				{ k: 'S3_SECRET_ACCESS_KEY', from: 'you', secret: true, v: '••••••••••••' },
				{ k: 'LOG_LEVEL', from: 'default', v: 'info' },
				{ k: 'QUEUE_CONCURRENCY', from: 'default', v: '4' },
				{ k: 'ZEPTOMAIL_TOKEN', from: 'empty', secret: true, v: '', note: 'Email is off until it has a value' },
			],
		},

		// ------------------------------------------------------------ deployments
		deployments: [
			dep('d-3120', 'biobele', 'running', 'f3a90c1', 'Podcast intros in two voices', ago(52 * 1000), 0, 'push', { step: 1, pace: 3 }),
			dep('d-3118', 'beleteye', 'failed', '4c1e7b2', 'Weekly digest emails', ago(26 * MIN), 74, 'push', { failedAt: 'Build' }),
			dep('d-3115', 'telema', 'live', 'a41c9e2', 'Add keyword clusters', ago(2.2 * HOUR), 161, 'you'),
			dep('d-3112', 'countlytics', 'live', '0c7d4aa', 'Group referrers by domain', ago(3.1 * HOUR), 96, 'push'),
			dep('d-3110', 'beleteye', 'live', '9be03f1', 'Faster dashboard load', ago(9 * HOUR), 88, 'push'),
			dep('d-3104', 'bingegy', 'live', 'e19f03b', 'Watchlist sync with Trakt', ago(22 * HOUR), 132, 'push'),
			dep('d-3101', 'telema', 'done', '9be03f2', 'Faster keyword search', ago(26 * HOUR), 158, 'you'),
			dep('d-3099', 'teme', 'live', '91ab77e', 'Theme support in the editor', ago(1.4 * DAY), 143, 'push'),
			dep('d-3095', 'almanica', 'live', 'b8e6f12', 'Winter pages for 2026', ago(2 * DAY), 61, 'push'),
			dep('d-3090', 'telema', 'done', '77d1a0c', 'Move uploads to Files', ago(3 * DAY), 185, 'push'),
			dep('d-3088', 'searchtura', 'live', 'c02de55', 'Better snippets', ago(4 * DAY), 52, 'push'),
			dep('d-3084', 'biribo', 'live', '33f0c1d', 'Monthly P&L view', ago(5 * DAY), 77, 'you'),
			dep('d-3080', 'pinney', 'live', '18ce4b0', 'Retry Anthropic calls', ago(6 * DAY), 69, 'push'),
			dep('d-3077', 'telema', 'failed', 'c3e2b98', 'Bump Next.js to 16.3', ago(7 * DAY), 72, 'push', { failedAt: 'Build' }),
			dep('d-3070', 'biobele', 'live', '2d7e911', 'Square video crops', ago(7.5 * DAY), 204, 'push'),
		],

		// ------------------------------------------------------------ what needs a person
		problems: [
			{ id: 'p-oom', tone: 'bad', app: 'telema', part: 'worker', at: ago(41 * MIN), kind: 'memory',
				title: "Telema's worker runs out of memory",
				cause: 'Stopped 3 times since {t}, each time at its 512 MB limit while clustering keywords. Jobs wait in Redis until it is back.',
				ask: 'Why does the Telema worker keep running out of memory?' },
			{ id: 'p-build', tone: 'bad', app: 'beleteye', at: ago(26 * MIN), kind: 'build',
				title: "Beleteye's deploy stopped at Build",
				cause: '"JavaScript heap out of memory" during next build: builds on apps-01 get 1 GB. The previous version is still live.',
				ask: 'Why did the Beleteye deploy fail?' },
			{ id: 'p-disk', tone: 'warn', server: 'apps-01', at: ago(7 * HOUR), kind: 'disk',
				title: 'apps-01 disk is 81% full',
				cause: 'It grew 4.1 GB this week; full in about 21 days. 9.4 GB is old images nothing uses.',
				ask: 'What fills the disk on apps-01?' },
		],

		suggestions: [
			{ id: 's-cpg', app: 'countlytics', part: 'pg', title: "Give Countlytics' PostgreSQL 1.5 GB", why: 'It sat at 82 to 91% of its 1 GB every evening this week and slowed reports at 19:00. apps-02 has room.', at: ago(6 * HOUR) },
		],

		alertsDone: [
			{ id: 'r1', tone: 'bad', title: 'almanica stopped answering', at: ago(2 * DAY), took: '2 min', how: 'It restarted by itself after 3 failed health checks.' },
			{ id: 'r2', tone: 'warn', title: 'Bingegy answered slowly', at: ago(3 * DAY), took: '18 min', how: 'Meilisearch was re-indexing. It ended by itself.' },
			{ id: 'r3', tone: 'warn', title: 'Certificate for temecms.com renewed late', at: ago(9 * DAY), took: '1 h', how: "Let's Encrypt was rate-limiting; the second try worked." },
		],

		activity: [
			{ who: 'GitHub', what: 'started a deploy of', thing: 'biobele', at: ago(52 * 1000), note: 'push to main, f3a90c1' },
			{ who: 'Stackstead', what: 'restarted', thing: "Telema's worker", at: ago(18 * MIN), note: 'out of memory, the 3rd time' },
			{ who: 'GitHub', what: 'started a deploy of', thing: 'Beleteye', at: ago(27 * MIN), note: 'it stopped at Build' },
			{ who: 'Kingsley Felix', what: 'added the server', thing: 'test-01', at: ago(38 * MIN), note: '1 vCPU, 1 GB, Helsinki' },
			{ who: 'Kingsley Felix', what: 'deployed', thing: 'Telema', at: ago(2.2 * HOUR), note: 'a41c9e2, took 2 min 41 s' },
			{ who: 'Stackstead', what: 'backed up', thing: '14 databases and 5 folders', at: LAST_NIGHT + 14 * MIN, note: 'to Cloudflare R2, 6.2 GB' },
			{ who: 'Stackstead', what: 'raised an alert on', thing: 'apps-01', at: LAST_NIGHT + 5 * HOUR, note: 'disk 81% full' },
			{ who: 'Stackstead', what: 'renewed the certificate for', thing: 'bingegy.com', at: ago(1.2 * DAY), note: 'valid 90 days' },
		],

		backups: { store: 'Cloudflare R2', bucket: 'ksm-stackstead', usedGb: 61.3, at: '02:00', keep: 14, lastAt: LAST_NIGHT },

		// Add an app: what GitHub shares. `added` points at an app already here.
		repos: [
			{ id: 'happy', name: 'Happy', full: 'iamkingsleyf/Happy', lang: 'JavaScript', pushed: ago(20 * HOUR), what: 'Express, Dockerfile in app/, its own nginx' },
			{ id: 'plantnimals', name: 'plantnimals', full: 'Krafty-Sprouts-Media-LLC/plantnimals', lang: 'TypeScript', pushed: ago(3 * DAY), what: 'Next.js, PostgreSQL, Redis, Meilisearch' },
			{ id: 'sise', name: 'SISE', full: 'iamkingsleyf/SISE', lang: 'JavaScript', pushed: ago(6 * DAY), what: 'Express with sharp, Redis, its own nginx' },
			{ id: 'imagepressor', name: 'ImagePressor', full: 'iamkingsleyf/ImagePressor', lang: 'JavaScript', pushed: ago(12 * DAY), what: 'Express with sharp' },
			{ id: 'telema', name: 'Telema', full: 'Krafty-Sprouts-Media-LLC/Telema', lang: 'TypeScript', pushed: ago(2.2 * HOUR), added: 'telema' },
			{ id: 'bingegy', name: 'Bingegy', full: 'Krafty-Sprouts-Media-LLC/Bingegy', lang: 'TypeScript', pushed: ago(22 * HOUR), added: 'bingegy' },
			{ id: 'countlytics', name: 'Countlytics', full: 'Krafty-Sprouts-Media-LLC/Countlytics', lang: 'TypeScript', pushed: ago(3 * HOUR), added: 'countlytics' },
			{ id: 'temecms', name: 'temecms', full: 'Krafty-Sprouts-Media-LLC/temecms', lang: 'PHP', pushed: ago(1.4 * DAY), added: 'teme' },
		],

		people: [
			{ name: 'Kingsley Felix', email: 'kingsley@kraftysprouts.com', role: 'Owner', twoStep: true },
			{ name: 'Tamuno Briggs', email: 'tamuno@kraftysprouts.com', role: 'Developer', twoStep: false },
		],
	}
}

/** What Stackstead reads in each repository offered in Add an app. */
window.READS = {
	happy: {
		found: [
			['A Compose file with 2 services: <code>app</code> and <code>nginx</code>'],
			['The Dockerfile in <code>app/</code>, not at the top'],
			['Express on Node 20, answering on port <code>3000</code>, with a <code>HEALTHCHECK</code> on <code>/healthz</code>'],
			['<code>nginx/</code> is built <code>FROM nginx</code> with its own <code>nginx.conf</code>'],
			['<code>.env.example</code> with 7 variables'],
		],
		parts: [
			{ id: 'app', name: 'Happy', kind: 'web', line: 'Express, built from <code>app/Dockerfile</code>, answers on port 3000', mem: 256, public: true },
		],
		leftOut: [
			{ id: 'nginx', name: 'nginx', mem: 64, why: "Stackstead's proxy does this job, once, for every app.",
				lines: [
					['gzip on', 'Compression', 'proxy', "Stackstead's proxy (zstd and gzip)"],
					['add_header X-Frame-Options …', 'Security headers', 'proxy', "Stackstead's proxy, unless Happy sends its own"],
					['client_max_body_size 40m', '40 MB uploads', 'address', "Happy's address gets a 40 MB limit"],
					['expires 30d (images, css)', 'Cache headers', 'todo', "Happy's To do: set them in Express"],
					['location ~ /\\. { deny all; }', 'Blocks hidden files', 'none', 'Happy does not serve them'],
					['location /healthz', 'Health answer', 'none', 'Happy answers /healthz already'],
				],
				todo: 'Set cache headers for images and CSS in Express (nginx did this)' },
		],
		vars: [
			{ k: 'FAL_KEY', to: 'need', note: 'Your Fal.ai key. Happy cannot make images without it.' },
			{ k: 'PORT', to: 'set', note: '3000, from the Dockerfile' },
			{ k: 'PUBLIC_URL', to: 'set', note: 'Its address' },
			{ k: 'SESSION_SECRET', to: 'set', note: 'Made for it' },
			{ k: 'NODE_ENV', to: 'default', note: 'production' },
			{ k: 'NGINX_MEMORY_LIMIT', to: 'out', note: 'nginx is left out' },
			{ k: 'STACK_SLUG', to: 'out', note: 'Only Dokploy used it' },
		],
		data: false,
	},
	plantnimals: {
		found: [
			['A Compose file with 5 services'],
			['The Dockerfile at the top; <code>web</code> is built from it'],
			['Next.js 16, answering on port <code>3000</code>'],
			['<code>postgres:18</code>, <code>redis:8</code> and <code>getmeili/meilisearch</code>'],
			['<code>pg-backup</code>: a container that copies the database every night'],
			['<code>.env.example</code> with 12 variables'],
		],
		parts: [
			{ id: 'web', name: 'Web', kind: 'web', line: 'Next.js 16, built from <code>Dockerfile</code>, answers on port 3000', mem: 512, public: true },
			{ id: 'pg', name: 'PostgreSQL 18', kind: 'db', line: 'Run by Stackstead: backed up nightly, upgrades offered when safe', mem: 512, managed: true },
			{ id: 'redis', name: 'Redis 8', kind: 'cache', line: 'Run by Stackstead', mem: 128, managed: true },
			{ id: 'search', name: 'Meilisearch', kind: 'search', line: 'A plain part; its folder is backed up', mem: 512 },
		],
		leftOut: [
			{ id: 'pg-backup', name: 'pg-backup', mem: 64, why: 'Stackstead backs up PostgreSQL every night, off the server, and tests the restore.',
				lines: [['cron 0 3 * * *  pg_dump', 'Nightly copy of the database', 'stackstead', "Stackstead's backups, kept 14 nights in R2"]] },
		],
		vars: [
			{ k: 'MEILI_MASTER_KEY', to: 'set', note: 'Made for it, shared with Meilisearch' },
			{ k: 'DATABASE_URL', to: 'set', note: 'From PostgreSQL 18' },
			{ k: 'REDIS_URL', to: 'set', note: 'From Redis 8' },
			{ k: 'MEILI_HOST', to: 'set', note: 'From Meilisearch' },
			{ k: 'PUBLIC_URL', to: 'set', note: 'Its address' },
			{ k: 'PORT', to: 'set', note: '3000' },
			{ k: 'REVALIDATE_SECRET', to: 'set', note: 'Made for it' },
			{ k: 'NEXT_PUBLIC_GA_ID', to: 'empty', note: 'Analytics stay off until it has a value' },
			{ k: 'LOG_LEVEL', to: 'default', note: 'info' },
			{ k: 'BACKUP_SCHEDULE', to: 'out', note: 'pg-backup is left out' },
			{ k: 'BACKUP_KEEP_DAYS', to: 'out', note: 'pg-backup is left out' },
			{ k: 'POSTGRES_PASSWORD', to: 'set', note: 'Made for it, sealed' },
		],
		data: true,
	},
	sise: {
		found: [
			['A Compose file with 3 services: <code>app</code>, <code>redis</code>, <code>nginx</code>'],
			['The Dockerfile in <code>app/</code>'],
			['Express on Node 22 with sharp, answering on port <code>3000</code>'],
			['<code>.env.example</code> with 6 variables'],
		],
		parts: [
			{ id: 'app', name: 'SISE', kind: 'web', line: 'Express with sharp, built from <code>app/Dockerfile</code>, port 3000', mem: 384, public: true },
			{ id: 'redis', name: 'Redis 8', kind: 'cache', line: 'Run by Stackstead', mem: 128, managed: true },
		],
		leftOut: [
			{ id: 'nginx', name: 'nginx', mem: 64, why: "Stackstead's proxy does this job, once, for every app.",
				lines: [
					['gzip on', 'Compression', 'proxy', "Stackstead's proxy"],
					['proxy_cache images', 'Image cache', 'todo', "SISE's To do: send Cache-Control from Express"],
				],
				todo: 'Send Cache-Control for resized images from Express (nginx cached them)' },
		],
		vars: [
			{ k: 'BING_API_KEY', to: 'need', note: 'Search results come from it' },
			{ k: 'REDIS_URL', to: 'set', note: 'From Redis 8' },
			{ k: 'PORT', to: 'set', note: '3000' },
			{ k: 'PUBLIC_URL', to: 'set', note: 'Its address' },
			{ k: 'MAX_WIDTH', to: 'default', note: '2400' },
			{ k: 'NGINX_HOST', to: 'out', note: 'nginx is left out' },
		],
		data: false,
	},
	imagepressor: {
		found: [
			['No Compose file; one Dockerfile at the top'],
			['Express with sharp, answering on port <code>8080</code>'],
			['<code>.env.example</code> with 3 variables'],
		],
		parts: [{ id: 'app', name: 'ImagePressor', kind: 'web', line: 'Express with sharp, built from <code>Dockerfile</code>, port 8080', mem: 256, public: true }],
		leftOut: [],
		vars: [
			{ k: 'PORT', to: 'set', note: '8080, from the Dockerfile' },
			{ k: 'PUBLIC_URL', to: 'set', note: 'Its address' },
			{ k: 'QUALITY', to: 'default', note: '82' },
		],
		data: false,
	},
}
