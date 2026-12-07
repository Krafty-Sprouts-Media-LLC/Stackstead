// Sample data for comparing live screens with the v6 drawing (#811): the
// same workspace, apps and parts as redesign/v6/data.js, in the API's shapes,
// so both pictures show the same things. answer(method, path) gives a reply
// ({ body } or { text }, with an optional status) or null when it has none.

const WS = 'w1'
const ago = (min) => new Date(Date.now() - min * 60_000).toISOString()
const MB = 1024 * 1024

/** Teme, as the drawing has it: Web, ofelia (an exception), two PostgreSQL, Valkey. */
const TEME = {
	id: 'p-teme',
	name: 'Teme',
	slug: 'teme',
	description: 'Laravel CMS with a React admin',
	createdAt: ago(60 * 24 * 40),
	environments: [
		{
			id: 'e-teme',
			name: 'production',
			production: true,
			serverId: 'srv-apps-01',
			serverName: 'apps-01',
			gitBranch: 'main',
			services: [
				{
					id: 's-web',
					name: 'web',
					kind: 'app',
					status: 'running',
					image: 'stackstead/teme',
					tag: '91ab77e',
					groupId: 'g-teme',
				},
				{
					id: 's-cron',
					name: 'ofelia',
					kind: 'app',
					status: 'running',
					image: 'mcuadros/ofelia',
					tag: 'latest',
					groupId: null,
				},
				{
					id: 's-pg',
					name: 'postgres',
					kind: 'database',
					status: 'running',
					image: 'postgres',
					tag: '18',
					groupId: null,
				},
				{
					id: 's-pg2',
					name: 'analytics',
					kind: 'database',
					status: 'running',
					image: 'postgres',
					tag: '18',
					groupId: null,
				},
				{
					id: 's-cache',
					name: 'valkey',
					kind: 'database',
					status: 'running',
					image: 'valkey/valkey',
					tag: '8',
					groupId: null,
				},
			],
		},
	],
}

const MAP = {
	environment: { id: 'e-teme', name: 'production', serverId: 'srv-apps-01', serverName: 'apps-01' },
	environments: [{ id: 'e-teme', name: 'production' }],
	parts: [
		{
			id: 's-web',
			name: 'web',
			kind: 'app',
			role: 'web',
			replicas: 1,
			status: 'running',
			port: 8080,
			public: true,
			domains: ['temecms.com'],
			memBytes: 300 * MB,
			limitBytes: 512 * MB,
			cpuPct: 5,
			reaches: ['s-pg', 's-pg2', 's-cache'],
		},
		{
			id: 's-cron',
			name: 'ofelia',
			kind: 'app',
			role: 'job',
			replicas: 1,
			status: 'running',
			port: 0,
			public: false,
			domains: [],
			memBytes: 18 * MB,
			limitBytes: 64 * MB,
			cpuPct: 0.4,
			reaches: [],
			exception: 'Runs its own cron container (ofelia)',
		},
		{
			id: 's-pg',
			name: 'postgres',
			kind: 'database',
			role: 'database',
			replicas: 1,
			status: 'running',
			port: 5432,
			public: false,
			domains: [],
			memBytes: 260 * MB,
			limitBytes: 512 * MB,
			cpuPct: 2,
			reaches: [],
		},
		{
			id: 's-pg2',
			name: 'analytics',
			kind: 'database',
			role: 'database',
			replicas: 1,
			status: 'running',
			port: 5432,
			public: false,
			domains: [],
			memBytes: 120 * MB,
			limitBytes: 256 * MB,
			cpuPct: 1,
			reaches: [],
		},
		{
			id: 's-cache',
			name: 'valkey',
			kind: 'database',
			role: 'cache',
			replicas: 1,
			status: 'running',
			port: 6379,
			public: false,
			domains: [],
			memBytes: 40 * MB,
			limitBytes: 128 * MB,
			cpuPct: 1,
			reaches: [],
		},
	],
}

const ME = {
	user: {
		id: 'u1',
		email: 'kingsley@example.com',
		name: 'Kingsley Felix',
		instanceAdmin: true,
		totpEnabled: true,
	},
	workspaces: [{ id: WS, name: 'Krafty Sprouts Media', role: 'owner' }],
}

const GB = 1024 * MB
const SERVERS = [
	{
		id: 'srv-apps-01',
		name: 'apps-01',
		hostname: 'apps-01',
		status: 'online',
		publicIp: '203.0.113.24',
		memTotalBytes: 16 * GB,
		diskTotalBytes: 160 * GB,
		cpuCount: 8,
		lastSeenAt: ago(0),
		agentVersion: '1.3.3',
		latest: {
			cpuPct: 23,
			memUsedBytes: 6.6 * GB,
			diskUsedBytes: 129 * GB,
			// What Stackstead itself uses here (#781): the memory sentence names it apart.
			own: [
				{ name: 'helper', memBytes: 60 * MB },
				{ name: 'proxy', memBytes: 40 * MB },
				{ name: 'docker', memBytes: 180 * MB },
			],
		},
		statusSentence: 'Online',
	},
	{
		id: 'srv-apps-02',
		name: 'apps-02',
		hostname: 'apps-02',
		status: 'online',
		publicIp: '203.0.113.57',
		memTotalBytes: 8 * GB,
		diskTotalBytes: 160 * GB,
		cpuCount: 4,
		lastSeenAt: ago(0),
		agentVersion: '1.3.3',
		latest: { cpuPct: 31, memUsedBytes: 3.1 * GB, diskUsedBytes: 71 * GB },
		statusSentence: 'Online',
	},
	// Joined two hours ago, nothing on it (Home's "has nothing on it" note, #1039).
	{
		id: 'srv-test-01',
		name: 'test-01',
		hostname: 'test-01',
		status: 'online',
		publicIp: '203.0.113.31',
		memTotalBytes: 1 * GB,
		diskTotalBytes: 25 * GB,
		cpuCount: 1,
		lastSeenAt: ago(0),
		createdAt: ago(120),
		agentVersion: '1.3.3',
		latest: { cpuPct: 2, memUsedBytes: 0.2 * GB, diskUsedBytes: 3 * GB },
		statusSentence: 'Online',
	},
]
const DEPLOYS = [
	{
		id: 'd-3099',
		serviceIds: ['s-web'],
		serviceNames: ['web'],
		projectId: 'p-teme',
		projectName: 'Teme',
		environmentId: 'e-teme',
		environmentName: 'production',
		environmentProduction: true,
		trigger: 'git',
		tag: '91ab77e',
		commit: '91ab77e' + '0'.repeat(33),
		commitMessage: 'Theme support in the editor',
		status: 'succeeded',
		startedBy: 'a push to main',
		createdAt: ago(60 * 33),
		startedAt: ago(60 * 33),
		finishedAt: ago(60 * 33 - 2.4),
	},
]
const NOTES = [
	{ id: 'n1', kind: 'todo', text: 'Listens on PORT, on all addresses', doneAt: ago(900) },
	{ id: 'n2', kind: 'todo', text: 'Move schedule:run into a Scheduled part, then drop ofelia', doneAt: null },
	{ id: 'n3', kind: 'exception', text: 'Runs its own cron container (ofelia)', part: 'ofelia', doneAt: null },
]
const COVERAGE = ['postgres', 'analytics', 'valkey'].map((name, i) => ({
	serviceId: ['s-pg', 's-pg2', 's-cache'][i],
	name,
	kind: 'database',
	engine: i < 2 ? 'postgres' : 'redis',
	projectId: 'p-teme',
	project: 'Teme',
	env: 'production',
	policyId: 'pol',
	policy: 'kept 14 nights in R2',
	state: 'covered',
	reason: '',
	parts: [],
	lastOk: ago(60 * 3),
	sqliteHint: false,
}))
const WEB = {
	...TEME.environments[0].services[0],
	environmentId: 'e-teme',
	projectId: 'p-teme',
	settings: { port: 8080, replicas: 1, health: { kind: 'http', path: '/healthz', timeout: '5s' } },
	liveSettings: null,
	createdAt: ago(60 * 24 * 40),
	source: { active: 'git', git: { fullName: 'Krafty-Sprouts-Media-LLC/temecms' } },
}
const VARS = [
	...['APP_KEY', 'APP_URL', 'DB_PASSWORD'].map((name) => ({ name, source: 'service', secret: true })),
	...[
		'DATABASE_URL',
		'REDIS_URL',
		'PORT',
		'STACKSTEAD_ENV',
		'STACKSTEAD_APP',
		'STACKSTEAD_PART',
		'APP_ENV',
	].map((name) => ({ name, source: 'automatic', value: 'x' })),
].slice(0, 8)

/** The repositories GitHub shares, as v6's Add an app lists them. */
const REPOS = [
	['iamkingsleyf/Happy', 2],
	['Krafty-Sprouts-Media-LLC/plantnimals', 3],
	['iamkingsleyf/SISE', 4],
	['iamkingsleyf/ImagePressor', 5],
].map(([fullName, repoId]) => ({
	installationId: 1,
	repoId,
	fullName,
	defaultBranch: 'main',
	private: false,
}))

/** SISE, read as the drawing reads it (redesign/v6 data.js READS.sise). */
const SISE = {
	repo: { installationId: 1, repoId: 4, fullName: 'iamkingsleyf/SISE', defaultBranch: 'main' },
	name: 'SISE',
	found: [
		'A Compose file with 3 services: `app`, `redis`, `nginx`',
		'The Dockerfile in `app/`',
		'Express on Node 22 with sharp, answering on port `3000`',
		'`.env.example` with 6 variables',
	],
	parts: [
		{
			name: 'app',
			kind: 'build',
			what: 'Express with sharp, built from `app/Dockerfile`, port 3000',
			dockerfile: 'app/Dockerfile',
			context: 'app',
			port: 3000,
			memoryMb: 384,
			public: true,
		},
		{
			name: 'redis',
			kind: 'database',
			what: 'Run by Stackstead',
			engine: 'redis',
			version: '8',
			memoryMb: 128,
			public: false,
		},
		{
			name: 'nginx',
			kind: 'left-out',
			what: "Stackstead's proxy does this job, once, for every app.",
			memoryMb: 64,
			public: false,
			did: ['It compressed what it sent', 'It cached resized images'],
		},
	],
	variables: [
		{ name: 'BING_API_KEY', state: 'need', note: 'Search results come from it' },
		{ name: 'REDIS_URL', state: 'set', note: 'From Redis 8' },
		{ name: 'PORT', state: 'set', note: '3000' },
		{ name: 'PUBLIC_URL', state: 'set', note: 'Its address' },
		{ name: 'MAX_WIDTH', state: 'default', note: '2400' },
		{ name: 'NGINX_HOST', state: 'out', note: 'nginx is left out' },
	],
	todo: ['Send Cache-Control for resized images from Express (nginx cached them)'],
}
const FITS = [
	{
		id: 'srv-apps-01',
		name: 'apps-01',
		spec: '8 vCPU, 16 GB',
		freeMb: 4700,
		needMb: 512,
		fits: true,
		why: 'Fits.',
	},
	{
		id: 'srv-apps-02',
		name: 'apps-02',
		spec: '4 vCPU, 8 GB',
		freeMb: 384,
		needMb: 512,
		fits: false,
		why: 'Does not fit: SISE needs about 512 MB.',
	},
]

/** A part's figures over the last hour, a gentle wave, as the drawing's charts show. */
function metrics(base, limitMb, web) {
	const n = 60
	const times = Array.from({ length: n }, (_, i) => new Date(Date.now() - (n - i) * 60_000).toISOString())
	const wave = (b, a, k = 0) => Array.from({ length: n }, (_, i) => +(b + a * Math.sin(i / 6 + k)).toFixed(2))
	return {
		range: '1h',
		stepSeconds: 60,
		times,
		cpu: { avg: wave(base / 60, 1.2), peak: wave(base / 50, 1.6) },
		mem: { avg: wave(base * MB, 8 * MB, 1), peak: wave(base * 1.1 * MB, 8 * MB, 1) },
		memLimitBytes: limitMb * MB,
		...(web
			? {
					requests: { sum: wave(140, 25, 2) },
					r4xx: { sum: wave(2, 1) },
					r5xx: { sum: wave(0.1, 0.1) },
					p50Ms: { avg: wave(64, 8) },
					p95Ms: { avg: wave(180, 30), peak: wave(240, 40) },
				}
			: {}),
		deaths: [],
	}
}

/** The last hour of Teme's output, as the drawing's Logs tab shows it. */
function projectLogs() {
	const said = [
		['s-web', 'GET /healthz 200 1ms'],
		['s-web', 'GET /api/projects/7/tasks?status=ready 200 28ms'],
		['s-cache', 'DB saved on disk'],
		['s-web', 'slow query 812ms: select * from tasks where list_id = $1', 'warn'],
		['s-web', 'POST /api/tasks 201 34ms'],
		['s-pg', 'automatic vacuum of table "public.tasks"'],
		['s-cron', 'schedule:run ran 2 commands'],
		['s-web', 'PATCH /api/tasks/9131 200 19ms'],
	]
	const lines = Array.from({ length: 40 }, (_, i) => {
		const [serviceId, text, level] = said[i % said.length]
		return {
			at: ago(i * 0.4),
			stream: level ? 'stderr' : 'stdout',
			text,
			container: `${serviceId}-1`,
			level,
			serviceId,
			cursor: `c${i}`,
		}
	})
	const buckets = Array.from({ length: 30 }, (_, i) => ({
		at: ago(60 - i * 2),
		matches: 3 + ((i * 7) % 9),
		errors: i === 13 || i === 25 ? 6 : 0,
	}))
	const counts = ['s-web', 's-cron', 's-pg', 's-pg2', 's-cache'].map((serviceId, i) => ({
		serviceId,
		errors: 0,
		warnings: [0, 0, 2, 2, 3][i],
		matches: 10,
	}))
	return { lines, buckets, counts, missing: [] }
}

/** One server's page: apps-01 in full, and its last minutes of readings. */
const SERVER = {
	...SERVERS[0],
	os: 'Ubuntu',
	osVersion: '24.04',
	arch: 'x86_64',
	// The drawing's "03:00 your time": the next 03:00 on this machine's clock.
	securityUpdates: { on: true, nextAt: new Date(new Date().setHours(27, 0, 0, 0)).toISOString() },
	createdAt: ago(60 * 24 * 17),
	terminalsOn: true,
	builds: {
		limits: { cpu: 2, memoryBytes: 2 * GB, cacheBytes: 10 * GB, slots: 1 },
		defaults: { cpu: 2, memoryBytes: 2 * GB, cacheBytes: 10 * GB, slots: 1 },
		cacheUsedBytes: 3 * GB,
		running: [],
	},
}
function serverMetrics() {
	const n = 60
	const times = Array.from({ length: n }, (_, i) => ago(n - i))
	const w = (base, amp, i) => base + amp * Math.sin(i / 5) + (i % 4)
	return {
		range: '1h',
		stepSeconds: 60,
		times,
		cpuPct: times.map((_, i) => w(22, 3, i)),
		memUsedBytes: times.map((_, i) => (6.5 + 0.1 * Math.sin(i / 6)) * GB),
		diskUsedBytes: times.map(() => 129 * GB),
		load1: times.map((_, i) => w(1.6, 0.3, i)),
		netRxBps: times.map((_, i) => w(4, 1, i) * 1024 * 1024),
		netTxBps: times.map((_, i) => w(2, 0.5, i) * 1024 * 1024),
		memTotalBytes: 16 * GB,
		diskTotalBytes: 160 * GB,
		fullInDays: 21,
	}
}

/** Home's overview (internal/api/overview_handlers.go): traffic and each part's memory. */
function overview() {
	const n = 60
	const times = Array.from({ length: n }, (_, i) => ago(n - i))
	const wave = (base, amp, i) => Math.round(base + amp * Math.sin(i / 4) + (i % 7) * 0.6)
	const mb = (x) => x * 1024 * 1024
	return {
		range: '1h',
		stepSeconds: 60,
		times,
		traffic: {
			requests: times.map((_, i) => wave(1900, 60, i)),
			r5xx: times.map((_, i) => (i % 9 === 0 ? 5 : 3)),
			p50Ms: times.map((_, i) => wave(86, 6, i)),
		},
		lastMinute: { requests: 1935, failedPct: 0.21, p50Ms: 86 },
		certificates: {
			count: 6,
			notValid: 0,
			nextRenewAt: new Date(Date.now() + 41 * 86_400_000).toISOString(),
		},
		// The same hours yesterday (the dashboard asks with compare=day).
		before: {
			requests: times.map((_, i) => wave(1820, 60, i + 3)),
			r5xx: times.map((_, i) => (i % 9 === 0 ? 4 : 2)),
			p50Ms: times.map((_, i) => wave(90, 6, i + 2)),
		},
		servers: [
			{
				id: 'srv-apps-01',
				apps: [
					{
						projectId: 'p-teme',
						name: 'Teme',
						parts: [
							['s-web', 'web', 'app', 412, 1024],
							['s-cron', 'ofelia', 'app', 18, 128],
							['s-pg', 'postgres', 'database', 380, 1024],
							['s-pg2', 'analytics', 'database', 210, 512],
							['s-cache', 'valkey', 'database', 64, 256],
						].map(([serviceId, name, kind, mem, limit]) => ({
							serviceId,
							name,
							kind,
							status: 'running',
							memBytes: mb(mem),
							limitBytes: mb(limit),
						})),
					},
				],
			},
		],
	}
}

/** Home's Now: the latest lines of Activity, as v6 draws them. */
const ACTIVITY = [
	[4, 'github', 'GitHub', 'deploy.start', 'started a deploy of biobele', 'push to main, f3a90c1', 'biobele'],
	[
		21,
		'system',
		'Stackstead',
		'service.restart',
		"restarted Teme's web",
		'out of memory, the 3rd time',
		"Teme's web",
	],
	[30, 'github', 'GitHub', 'deploy.start', 'started a deploy of Beleteye', '', 'Beleteye'],
	[41, 'user', 'You', 'server.add', 'added the server apps-01', '', 'apps-01'],
	[135, 'user', 'You', 'deploy.start', 'deployed Teme', '', 'Teme'],
	[190, 'system', 'Stackstead', 'alert.raise', 'raised an alert on apps-01', '', 'apps-01'],
].map(([min, actorKind, actorLabel, action, summary, tag = '', thing = ''], i) => ({
	id: i + 1,
	at: ago(min),
	actorKind,
	actorLabel,
	action,
	targetKind: 'project',
	targetId: 'p-teme',
	summary,
	thing,
	tag,
	detail: null,
}))

/** One address checked for 30 days. */
const UPTIME = [
	{
		id: 'u1',
		address: 'temecms.com',
		path: '/',
		word: '',
		serviceId: 's-web',
		serviceName: 'web',
		certExpiresAt: new Date(Date.now() + 64 * 86400000).toISOString(),
		state: 'up',
		lastAt: ago(1),
		lastStatus: 200,
		lastMs: 120,
		lastError: null,
		days: Array.from({ length: 30 }, (_, i) => ({
			day: ago((30 - i) * 1440).slice(0, 10),
			upShare: i === 12 ? 0.9995 : 1,
			slowestMs: 300,
		})),
	},
]

/** Last nights' backups, every one done. */
const BACKUP_RUNS = ['s-pg', 's-pg2', 's-cache'].flatMap((serviceId, k) =>
	Array.from({ length: 14 }, (_, night) => ({
		id: `r-${serviceId}-${night}`,
		serviceId,
		service: ['postgres', 'analytics', 'valkey'][k],
		storageId: 'st1',
		storage: 'R2',
		part: ['postgres', 'analytics', 'valkey'][k],
		status: 'succeeded',
		reason: '',
		snapshotId: `snap-${night}`,
		bytes: 40 * 1024 * 1024,
		kept: true,
		trigger: 'schedule',
		queuedAt: ago(night * 1440 + 6 * 60),
		startedAt: ago(night * 1440 + 6 * 60),
		finishedAt: ago(night * 1440 + 6 * 60 - 2),
	})),
)

/** Exact paths first, then patterns. */
/** Open and ended alerts, as v6's Alerts draws them. */
const ALERTS = [
	{
		id: 'al1',
		kind: 'disk_filling',
		subjectKind: 'server',
		subjectId: 'srv-apps-01',
		serviceId: null,
		name: 'apps-01',
		severity: 'action',
		state: 'open',
		openedAt: ago(190),
		resolvedAt: null,
		snoozedUntil: null,
		snoozedTillResolved: false,
		title: 'apps-01 disk is 81% full',
		what: 'It grew 4.1 GB this week; full in about 21 days.',
		matters: 'A full disk stops deploys and can crash databases.',
		todo: 'Clear old images nothing uses.',
		detail: '',
		link: '/w1/servers/apps-01',
	},
	{
		id: 'al2',
		kind: 'oom',
		subjectKind: 'service',
		subjectId: 's-web',
		serviceId: 's-web',
		name: 'web',
		severity: 'outage',
		state: 'open',
		openedAt: ago(21),
		resolvedAt: null,
		snoozedUntil: null,
		snoozedTillResolved: false,
		title: "Teme's web runs out of memory",
		what: 'Stopped 3 times since 09:26, each time at its 1 GB limit.',
		matters: 'Visitors get errors while it restarts.',
		todo: 'Give it more memory, or find what grows.',
		detail: '',
		link: '/w1/apps/teme',
		// The fix drawn in place (#850): the sizes apps-01 has room for, as the drawing's strip shows.
		fix: {
			kind: 'memory',
			serviceId: 's-web',
			service: 'web',
			serverId: 'srv-apps-01',
			server: 'apps-01',
			currentMb: 512,
			sizes: [{ mb: 512, current: true }, { mb: 768 }, { mb: 1024, suggested: true }, { mb: 2048 }],
		},
	},
	{
		id: 'al4',
		kind: 'deploy-failed',
		subjectKind: 'service',
		subjectId: 's-web',
		serviceId: 's-web',
		name: 'web',
		severity: 'outage',
		state: 'open',
		openedAt: ago(100),
		resolvedAt: null,
		snoozedUntil: null,
		snoozedTillResolved: false,
		title: "Teme's deploy stopped at Build",
		what: 'The build ran out of memory.',
		matters: 'The version before it keeps running.',
		todo: 'Give builds more memory, then retry.',
		detail: '',
		link: '/w1/apps/teme/deployments',
		cause: {
			strength: 'likely',
			text: 'The build ran out of memory.',
			short: 'the build ran out of memory',
			facts: [],
			held: false,
		},
		// The fix drawn in place (#850): builds on apps-01 raised to 2 GB, then the deploy again.
		fix: {
			kind: 'build-memory',
			serviceId: 's-web',
			service: 'web',
			serverId: 'srv-apps-01',
			server: 'apps-01',
			currentMb: 1024,
			toMb: 2048,
		},
	},
	{
		id: 'al3',
		kind: 'deploy_failed',
		subjectKind: 'service',
		subjectId: 's-web',
		serviceId: 's-web',
		name: 'web',
		severity: 'action',
		state: 'resolved',
		openedAt: ago(60 * 26),
		resolvedAt: ago(60 * 25),
		snoozedUntil: null,
		snoozedTillResolved: false,
		title: "Teme's deploy failed at Build",
		what: 'The next deploy went live.',
		matters: '',
		todo: '',
		detail: '',
		link: '/w1/apps/teme/deployments',
	},
]

const ROUTES = [
	['GET', '/api/v1/setup/status', () => ({ body: { needed: false } })],
	[
		'GET',
		`/api/v1/workspaces/${WS}/imports`,
		() => ({
			body: {
				moves: [
					{
						id: 'mv1',
						dokployUrl: 'dokploy.kraftysprouts.com',
						version: 'v0.24.2',
						projectName: 'Happy',
						state: 'copying',
						createdAt: ago(180),
						finishedAt: null,
					},
					{
						id: 'mv2',
						dokployUrl: 'dokploy.kraftysprouts.com',
						version: 'v0.24.2',
						projectName: 'biobele',
						state: 'finished',
						createdAt: ago(8 * 1440),
						finishedAt: ago(8 * 1440 - 90),
					},
				],
			},
		}),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/imports/mv1`,
		() => ({
			body: {
				id: 'mv1',
				dokployUrl: 'dokploy.kraftysprouts.com',
				version: 'v0.24.2',
				state: 'copying',
				projectName: 'Happy',
				projectId: 'p-happy',
				targetServerId: 'srv-apps-01',
				targetAddress: 'apps-01',
				createdAt: ago(180),
				hosts: [
					{
						serverId: 'main',
						name: 'dokploy',
						address: '198.51.100.7',
						port: 22,
						fingerprint: 'SHA256:q3Vx…T8wE',
						confirmedAt: ago(170),
						removeLine: 'sed -i …',
					},
				],
				items: [
					[
						'i1',
						'happy-web',
						'comes',
						'Built from GitHub, iamkingsleyf/Happy, as Dokploy did',
						'switched',
						's-web',
						0,
					],
					[
						'i2',
						'happy-db',
						'note',
						'MariaDB 11 in a Compose stack becomes a part Stackstead runs, with the same names and password',
						'copied',
						's-pg',
						412 * 1024 * 1024,
					],
					['i3', 'happy-uploads', 'comes', 'A volume, copied as it is', 'copied', 's-web', 2.4 * GB],
					[
						'i4',
						'old-uploads',
						'stays',
						'A volume nothing has used since August: left behind',
						'stays',
						null,
						0,
					],
				].map(([id, name, grade, note, state, serviceId, sizeBytes]) => ({
					id,
					key: id,
					kind: 'service',
					name,
					grade,
					note,
					state,
					becomes: '',
					domains: name === 'happy-web' ? ['happy.ng'] : null,
					serviceId,
					sizeBytes,
					copySeconds: 40,
					copiedAt: sizeBytes ? ago(120) : null,
					detail: '',
					counts: null,
					checkedAt: ago(110),
					dns: null,
					logs: null,
				})),
			},
		}),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/backups/restores/r1`,
		() => ({
			body: {
				id: 'r1',
				serviceId: 's-pg',
				storageId: 'st1',
				pointAt: ago(9 * 60),
				parts: ['database', 'volumes'],
				state: 'ready',
				copies: { 's-pg': 's-pg-restore' },
				checks: [
					{ name: 'postgres', ok: true, detail: 'its 4 tables opened and counted' },
					{ name: 'web', ok: true, detail: 'answered /healthz on the copy' },
				],
				address: 'restore-teme.apps-01.kraftysprouts.app',
				username: 'restore',
				error: '',
				createdAt: ago(3),
				updatedAt: ago(1),
				members: ['postgres'],
				alsoAffected: [],
			},
		}),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/checkins`,
		() => ({
			body: {
				checkins: [
					{
						id: 'c1',
						serviceId: null,
						name: 'Off-site copy of the backups',
						everyMinutes: 0,
						dailyAt: '03:00',
						timeZone: 'Africa/Lagos',
						graceMinutes: 30,
						graceUsedMinutes: 0,
						lastOkAt: ago(9 * 60),
						lastFailAt: null,
						state: 'ok',
					},
					{
						id: 'c2',
						serviceId: 's-web',
						name: 'Sitemap ping',
						everyMinutes: 360,
						dailyAt: '',
						timeZone: 'Africa/Lagos',
						graceMinutes: 30,
						graceUsedMinutes: 16,
						lastOkAt: ago(6 * 60 + 16),
						lastFailAt: null,
						state: 'missed',
					},
				],
			},
		}),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/backups/policies`,
		() => ({
			body: {
				policies: [
					{
						id: 'pol',
						name: 'Nightly',
						every: 'day',
						at: '02:00',
						keepHourly: 0,
						keepDaily: 14,
						keepWeekly: 0,
						keepMonthly: 0,
						storageIds: ['st1'],
						isDefault: true,
						services: 3,
					},
				],
			},
		}),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/backups/storages`,
		() => ({
			body: {
				storages: [
					{
						id: 'st1',
						name: 'Cloudflare R2',
						endpoint: 'https://example.r2.cloudflarestorage.com',
						bucket: 'stackstead',
						region: 'auto',
						prefix: '',
						accessKeyId: 'AKIA…',
						limitBytes: null,
						usedBytes: 61.3 * GB,
						checkedAt: ago(30),
						checkError: '',
						cleanupError: '',
						ready: true,
					},
				],
			},
		}),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/backups/tests`,
		() => ({
			body: {
				setting: 'week',
				next: new Date(Date.now() + 4 * 86400000).toISOString(),
				last: {
					part: 'database',
					app: 'Teme',
					label: 'PostgreSQL',
					state: 'passed',
					found: { tables: 4 },
					reason: '',
					endedAt: ago(3 * 1440),
				},
			},
		}),
	],
	['GET', /^\/api\/v1\/workspaces\/w1\/services\/s-pg2?\/pitr/, () => ({ body: { on: false } })],
	[
		'POST',
		`/api/v1/workspaces/${WS}/servers/join-codes`,
		() => ({
			body: {
				code: 'K7QD-M2XA-91RF',
				expiresAt: new Date(Date.now() + 3600_000).toISOString(),
				command: 'curl -fsSL https://control.example.com/join/K7QD-M2XA-91RF | sudo sh -s apps-02',
			},
		}),
	],
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/servers\/(apps-01|srv-apps-01)\/metrics/,
		() => ({ body: serverMetrics() }),
	],
	['GET', /^\/api\/v1\/workspaces\/w1\/servers\/(apps-01|srv-apps-01)$/, () => ({ body: SERVER })],
	// What fills apps-01's disk, as the drawing's sample has it (#845).
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/servers\/(apps-01|srv-apps-01)\/disk$/,
		() => ({
			body: {
				at: ago(0),
				appsData: 61 * GB,
				kept: 22 * GB,
				logs: 6 * GB,
				unused: 9.4 * GB,
				other: 11.6 * GB,
				otherName: 'Dokploy',
				buildCache: 0,
				backups: 0,
				canClear: true,
				clearable: [{ id: `sha256:${'a'.repeat(64)}`, name: 'ghcr.io/krafty/teme:v41', bytes: 9.4 * GB }],
			},
		}),
	],
	// Volumes nothing uses (#227): none, as the drawing has no such line.
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/servers\/(apps-01|srv-apps-01)\/volumes$/,
		() => ({ body: { at: ago(0), unused: [], held: [], kept: [] } }),
	],
	['GET', /^\/api\/v1\/workspaces\/w1\/overview/, () => ({ body: overview() })],
	// #837 Who reaches it: postgres is linked to web, which signs in as its own user.
	[
		'GET',
		'/api/v1/workspaces/w1/databases/s-pg/links',
		() => ({
			body: {
				links: [
					{
						serviceId: 's-web',
						name: 'web',
						variable: 'DATABASE_URL',
						plain: true,
						deployed: true,
						live: true,
						linkedAt: ago(30 * 1440),
					},
				],
			},
		}),
	],
	[
		'GET',
		'/api/v1/workspaces/w1/databases/s-pg/users',
		() => ({
			body: {
				users: [
					{
						serviceId: 's-web',
						appName: 'Teme',
						partName: 'web',
						ownAddress: false,
						changing: false,
						user: {
							id: 'u-web',
							databaseId: 's-pg',
							serviceId: 's-web',
							name: 'teme_web',
							active: true,
							madeAt: ago(30 * 1440),
							proofAt: ago(4),
							provedAt: ago(4),
							unlinkedAt: null,
						},
					},
				],
			},
		}),
	],
	['GET', /^\/api\/v1\/workspaces\/w1\/activity/, () => ({ body: { items: ACTIVITY } })],
	['GET', `/api/v1/workspaces/${WS}/uptime`, () => ({ body: { checks: UPTIME } })],
	['GET', /^\/api\/v1\/workspaces\/w1\/backups\/runs/, () => ({ body: { runs: BACKUP_RUNS } })],
	[
		'GET',
		`/api/v1/workspaces/${WS}/services/s-web/addresses`,
		() => ({
			body: {
				addresses: [
					{
						kind: 'own',
						id: 'dm1',
						host: 'temecms.com',
						forceHttps: true,
						wwwRedirect: true,
						dns: { state: 'points-here', records: ['A 203.0.113.24'] },
						cert: {
							host: 'temecms.com',
							issuer: "Let's Encrypt",
							notAfter: new Date(Date.now() + 64 * 86400000).toISOString(),
						},
					},
					{ kind: 'temporary', host: 'web.203-0-113-24.sslip.io', note: 'for testing' },
				],
			},
		}),
	],
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/services\/s-(cron|pg|pg2|cache)\/addresses/,
		() => ({ body: { addresses: [] } }),
	],
	['GET', /^\/api\/v1\/workspaces\/w1\/projects\/p-teme\/logs/, () => ({ body: projectLogs() })],
	[
		'GET',
		`/api/v1/workspaces/${WS}/environments/e-teme/variables`,
		() => ({
			body: {
				variables: [
					{ id: 'v1', name: 'APP_KEY', serviceId: 's-web', secret: true, set: true, version: 1 },
					{
						id: 'v2',
						name: 'APP_URL',
						serviceId: 's-web',
						secret: false,
						set: true,
						value: 'https://temecms.com',
						version: 1,
					},
					{
						id: 'v3',
						name: 'LOG_LEVEL',
						serviceId: null,
						secret: false,
						set: true,
						value: 'info',
						version: 1,
					},
					// A shared value one part overrides, one still empty, and one the example file gave (#975).
					{
						id: 'v4',
						name: 'LOG_LEVEL',
						serviceId: 's-cron',
						secret: false,
						set: true,
						value: 'debug',
						version: 1,
					},
					{ id: 'v5', name: 'GOOGLE_CLIENT_ID', serviceId: null, secret: false, set: false, version: 1 },
					{
						id: 'v6',
						name: 'MAX_WIDTH',
						serviceId: null,
						secret: false,
						set: true,
						value: '2400',
						fromExample: true,
						version: 1,
					},
				],
			},
		}),
	],
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/services\/s-(cron|pg|pg2|cache)\/variables/,
		() => ({ body: { variables: VARS.filter((v) => v.source === 'automatic').slice(0, 3) } }),
	],
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/services\/(s-[a-z0-9]+)\/metrics/,
		(p) => {
			const id = p.match(/services\/(s-[a-z0-9]+)/)[1]
			const part = MAP.parts.find((x) => x.id === id)
			return { body: metrics(part.memBytes / MB, part.limitBytes / MB, part.role === 'web') }
		},
	],
	['GET', `/api/v1/workspaces/${WS}/github/repositories`, () => ({ body: { repositories: REPOS } })],
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/apps\/proposal\?installationId=1&repoId=4/,
		() => ({ body: { proposal: SISE, servers: FITS } }),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/github`,
		() => ({ body: { connected: true, app: { slug: 'stackstead-ks', owner: 'krafty' }, installations: [] } }),
	],
	['GET', '/api/v1/me', () => ({ body: ME })],
	['GET', `/api/v1/workspaces/${WS}/projects`, () => ({ body: { projects: [TEME] } })],
	['GET', /^\/api\/v1\/workspaces\/w1\/projects\/p-teme\/map/, () => ({ body: MAP })],
	['GET', /^\/api\/v1\/workspaces\/w1\/projects\/[^/]+\/notes/, () => ({ body: { notes: NOTES } })],
	['GET', `/api/v1/workspaces/${WS}/servers`, () => ({ body: { servers: SERVERS } })],
	['GET', `/api/v1/workspaces/${WS}/deployments`, () => ({ body: { deployments: DEPLOYS } })],
	['GET', `/api/v1/workspaces/${WS}/backups/coverage`, () => ({ body: { services: COVERAGE } })],
	['GET', `/api/v1/workspaces/${WS}/services/s-web`, () => ({ body: WEB })],
	['GET', `/api/v1/workspaces/${WS}/services/s-web/deployments`, () => ({ body: { deployments: DEPLOYS } })],
	['GET', `/api/v1/workspaces/${WS}/services/s-web/triggers`, () => ({ body: { triggers: [] } })],
	// The app's deploys with a result per part (#901): running, live, partly failed, replaced, failed.
	['GET', /^\/api\/v1\/workspaces\/w1\/environments\/[^/]+\/deploys/, () => ({ body: APP_DEPLOYS })],
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/environments\/[^/]+\/triggers/,
		() => ({ body: { triggers: APP_TRIGGERS, registry: [] } }),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/services/s-cron`,
		() => ({
			body: {
				...WEB,
				id: 's-cron',
				name: 'ofelia',
				image: 'mcuadros/ofelia',
				tag: 'latest',
				settings: { replicas: 1, health: { kind: 'none', timeout: '5s' } },
				source: { active: 'registry', git: {} },
			},
		}),
	],
	...[
		['s-pg', 'postgres', 'postgres', '18'],
		['s-pg2', 'analytics', 'postgres', '18'],
		['s-cache', 'valkey', 'redis', '8'],
	].map(([id, name, engine, version]) => [
		'GET',
		`/api/v1/workspaces/${WS}/services/${id}`,
		() => ({
			body: {
				...WEB,
				id,
				name,
				kind: 'database',
				image: engine === 'redis' ? 'valkey/valkey' : 'postgres',
				tag: version,
				source: { active: 'registry', git: {} },
				settings: {
					replicas: 1,
					health: { kind: 'none', timeout: '5s' },
					database: {
						engine,
						version,
						extensions: [],
						redis: engine === 'redis' ? { policy: 'noeviction' } : undefined,
					},
				},
			},
		}),
	]),
	['GET', `/api/v1/workspaces/${WS}/services/s-cron/deployments`, () => ({ body: { deployments: [] } })],
	['GET', `/api/v1/workspaces/${WS}/services/s-cron/triggers`, () => ({ body: { triggers: [] } })],
	['GET', `/api/v1/workspaces/${WS}/services/s-web/variables`, () => ({ body: { variables: VARS } })],
	[
		'GET',
		/^\/api\/v1\/workspaces\/w1\/alerts(\?.*)?$/,
		(path) => {
			// Open and ended apart, as the API lists them: the open ones are what needs the person.
			const ended = path.includes('state=resolved')
			return { body: { alerts: ALERTS.filter((a) => (a.state === 'resolved') === ended) } }
		},
	],
	['GET', `/api/v1/workspaces/${WS}/alerts/count`, () => ({ body: { open: 2 } })],
	['GET', /^\/api\/v1\/workspaces\/w1\/environments\/[^/]+\/staged/, () => ({ body: { changes: [] } })],
	[
		'GET',
		`/api/v1/workspaces/${WS}/assistant/settings`,
		() => ({
			body: {
				keySet: false,
				on: false,
				installationOn: true,
				provider: '',
				model: '',
				capCents: 2000,
				spentMicros: 0,
				allKnown: true,
				models: { anthropic: ['claude-sonnet-5-5'], openrouter: [] },
				canChange: true,
			},
		}),
	],
	[
		'GET',
		`/api/v1/workspaces/${WS}/settings`,
		() => ({ body: { name: 'Krafty Sprouts Media', appDomain: 'kraftysprouts.app' } }),
	],
	['GET', '/api/v1/control', () => ({ body: { name: 'control-01', running: '1.3.3', newerReady: false } })],
	// A newer release on offer, so the control server's page shows its update strip (#1039).
	[
		'GET',
		'/api/v1/admin/updates',
		() => ({
			body: {
				running: '1.3.3',
				channel: 'final',
				checkedAt: ago(60),
				checkError: '',
				offer: {
					version: '1.3.4',
					channel: 'final',
					date: ago(600),
					changelog: 'Deploys no longer wait on GitHub checks.',
				},
				newest: '1.3.4',
				sourceSet: true,
				backupSet: true,
				days: [],
				hour: 3,
				timeZone: 'UTC',
				last: null,
			},
		}),
	],
	['GET', '/api/v1/instance/backup', () => ({ body: { coverage: { lastOk: ago(60 * 10) }, storage: null } })],
	// The control server's own machine and charts (#827), measured by itself: no provider, plan or region.
	[
		'GET',
		'/api/v1/admin/control/machine',
		() => ({
			body: {
				hostname: 'control-01',
				os: 'linux',
				osVersion: 'ubuntu 24.04',
				arch: 'amd64',
				cpuCount: 2,
				memTotalBytes: 4 * GB,
				diskTotalBytes: 80 * GB,
				latest: { at: ago(0), cpuPct: 8, memUsedBytes: 1.2 * GB, diskUsedBytes: 18 * GB, load1: 0.2 },
			},
		}),
	],
	[
		'GET',
		/^\/api\/v1\/admin\/control\/metrics/,
		() => {
			const m = serverMetrics()
			return {
				body: {
					...m,
					cpuPct: m.cpuPct.map((v) => v / 4),
					memUsedBytes: m.times.map((_, i) => (1.4 + 0.05 * Math.sin(i / 6)) * GB),
					diskUsedBytes: m.times.map(() => 18 * GB),
					memTotalBytes: 4 * GB,
					diskTotalBytes: 80 * GB,
					fullInDays: null,
				},
			}
		},
	],
	// The control server's Settings (its address, people, workspaces, AI clients and channels).
	[
		'GET',
		'/api/v1/admin/control',
		() => ({
			body: {
				primary: 'control.example.com',
				hosts: ['control.example.com'],
				publicUrl: 'https://control.example.com',
				tls: 'auto',
				helperUrl: 'wss://control.example.com:8443',
			},
		}),
	],
	[
		'GET',
		'/api/v1/admin/users',
		() => ({
			body: {
				users: [
					{
						id: 'u1',
						email: 'kingsley@example.com',
						totpEnabled: true,
						instanceAdmin: true,
						workspaces: 1,
						lastLoginAt: ago(60),
						createdAt: '',
					},
					{
						id: 'u2',
						email: 'ada@temecms.com',
						totpEnabled: false,
						instanceAdmin: false,
						workspaces: 1,
						lastLoginAt: null,
						createdAt: '',
					},
				],
			},
		}),
	],
	[
		'GET',
		'/api/v1/admin/workspaces',
		() => ({
			body: {
				workspaces: [{ id: 'w1', name: 'Harbour & Pine', owners: ['kingsley@example.com'], servers: 2 }],
			},
		}),
	],
	['GET', '/api/v1/instance/notifications/channels', () => ({ body: { channels: [] } })],
	[
		'GET',
		`/api/v1/workspaces/${WS}/mcp`,
		() => ({
			body: {
				installationEnabled: true,
				enabled: false,
				address: 'https://control.example.com/mcp',
				keys: [],
			},
		}),
	],
]

// The app's deploys with a result per part, as the second Deployments page reads them (#901).
const part = (serviceId, name, kind, deploymentId, state, tag, before = null) => ({
	serviceId,
	name,
	kind,
	deploymentId,
	state,
	version: {
		image: 'ghcr.io/krafty-sprouts-media-llc/teme',
		tag,
		digest: `sha256:${tag}0000000000000000000000000000000000000000000000000000000000000000`,
	},
	before,
	reason: null,
})
const APP_DEPLOYS = [
	{
		id: 'd7',
		deploymentIds: ['d7'],
		state: 'running',
		trigger: 'watch',
		startedBy: '',
		startedByUserId: null,
		createdAt: '2026-11-29T09:20:00Z',
		startedAt: '2026-11-29T09:20:02Z',
		finishedAt: null,
		tag: 'latest',
		source: 'registry',
		commit: '',
		commitMessage: '',
		label: '',
		rollbackOf: null,
		live: false,
		versionLive: false,
		failedStep: '',
		reason: '',
		steps: [{ deploymentId: 'd7', key: 'start', state: 'running' }],
		parts: [
			part('s-web', 'Web', 'app', 'd7', 'starting', '7c41f02'),
			part('s-cron', 'Worker', 'app', 'd7', 'waiting', '7c41f02'),
		],
	},
	{
		id: 'd6',
		deploymentIds: ['d6'],
		state: 'succeeded',
		trigger: 'dashboard',
		startedBy: 'Ada',
		startedByUserId: null,
		createdAt: '2026-11-29T09:00:00Z',
		startedAt: '2026-11-29T09:00:01Z',
		finishedAt: '2026-11-29T09:00:07Z',
		tag: 'latest',
		source: 'registry',
		commit: '',
		commitMessage: '',
		label: '',
		rollbackOf: { deployId: 'd4', deploymentId: 'd4', at: '2026-11-29T08:07:00Z' },
		live: true,
		versionLive: false,
		failedStep: '',
		reason: '',
		parts: [
			part('s-web', 'Web', 'app', 'd6', 'live', '3a9d0b1'),
			part('s-cron', 'Worker', 'app', 'd6', 'live', '3a9d0b1'),
		],
	},
	{
		id: 'd5',
		deploymentIds: ['d5'],
		state: 'partial',
		trigger: 'watch',
		startedBy: '',
		startedByUserId: null,
		createdAt: '2026-11-29T08:15:00Z',
		startedAt: '2026-11-29T08:15:01Z',
		finishedAt: '2026-11-29T08:15:39Z',
		tag: 'latest',
		source: 'registry',
		commit: '',
		commitMessage: '',
		label: '',
		rollbackOf: null,
		live: false,
		versionLive: false,
		failedStep: 'start',
		reason: '',
		parts: [
			part('s-web', 'Web', 'app', 'd5', 'live', '9f2e7aa'),
			{
				...part('s-cron', 'Worker', 'app', 'd5', 'failed', '9f2e7aa'),
				reason: 'health check failed',
				lastLines: [
					'Error: connect ECONNREFUSED 127.0.0.1:6379',
					'    at TCPConnectWrap.afterConnect (node:net:2083)',
				],
			},
		],
	},
	{
		id: 'd4',
		deploymentIds: ['d4'],
		state: 'succeeded',
		trigger: 'dashboard',
		startedBy: 'Ada',
		startedByUserId: null,
		createdAt: '2026-11-29T08:07:00Z',
		startedAt: '2026-11-29T08:07:01Z',
		finishedAt: '2026-11-29T08:07:43Z',
		tag: 'latest',
		source: 'registry',
		commit: '',
		commitMessage: '',
		label: '',
		rollbackOf: null,
		live: false,
		versionLive: false,
		failedStep: '',
		reason: '',
		parts: [
			part('s-web', 'Web', 'app', 'd4', 'kept', '3a9d0b1'),
			part('s-cron', 'Worker', 'app', 'd4', 'kept', '3a9d0b1'),
		],
	},
	{
		id: 'd3',
		deploymentIds: ['d3'],
		state: 'failed',
		trigger: 'dashboard',
		startedBy: 'Ada',
		startedByUserId: null,
		createdAt: '2026-11-29T07:42:00Z',
		startedAt: '2026-11-29T07:42:01Z',
		finishedAt: '2026-11-29T07:42:38Z',
		tag: 'latest',
		source: 'registry',
		commit: '',
		commitMessage: '',
		label: '',
		rollbackOf: null,
		live: false,
		versionLive: false,
		failedStep: 'start',
		reason: 'health check failed',
		lastLines: ['Error: P1001: Cannot reach database server at localhost:5432'],
		parts: [
			{
				...part('s-web', 'Web', 'app', 'd3', 'failed', '3a9d0b1'),
				reason: 'health check failed',
				lastLines: ['Error: P1001: Cannot reach database server at localhost:5432'],
			},
		],
	},
]
const APP_TRIGGERS = [
	{
		id: 't1',
		at: '2026-11-29T09:24:00Z',
		source: 'registry',
		outcome: 'deployed',
		reason: 'Started: a new latest (7c41f02)',
		deployId: 'd7',
		parts: [
			{ id: 's-web', name: 'Web' },
			{ id: 's-cron', name: 'Worker' },
		],
		startedBy: '',
	},
	{
		id: 't2',
		at: '2026-11-29T09:20:00Z',
		source: 'dashboard',
		outcome: 'deployed',
		reason: 'Rolled back to the 9:07 PM deploy',
		deployId: 'd6',
		parts: [
			{ id: 's-web', name: 'Web' },
			{ id: 's-cron', name: 'Worker' },
		],
		startedBy: 'Ada',
	},
]

export function answer(method, path) {
	const bare = path.split('?')[0]
	for (const [m, p, reply] of ROUTES) {
		if (m !== method) continue
		if (typeof p === 'string' ? p === bare : p.test(path)) return reply(path)
	}
	return null
}
