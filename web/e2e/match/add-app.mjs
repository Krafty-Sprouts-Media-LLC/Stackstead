// Add an app, held to the refreshed v10 (redesign/v10-refresh sources.js, creation.js, creation.css;
// built in routes/apps/AddAppPage.tsx): Source, with the repositories GitHub shares, and Configure,
// what Stackstead read in Happy beside its Summary. The live page is given the drawing's
// repositories and its reading of Happy, as the control server sends a proposal.

const REPOS = [
	['iamkingsleyf/Happy', 1],
	['Krafty-Sprouts-Media-LLC/plantnimals', 2],
	['iamkingsleyf/SISE', 3],
	['iamkingsleyf/ImagePressor', 4],
]

/** Happy as the control server reads it (internal/apps Proposal): the drawing's words, its `code` in backticks. */
const HAPPY = {
	repo: { installationId: 1, repoId: 1, fullName: 'iamkingsleyf/Happy', defaultBranch: 'main' },
	name: 'Happy',
	found: [
		'A Compose file with 2 services: `app` and `nginx`',
		'The Dockerfile in `app/`, not at the top',
		'Express on Node 20, answering on port `3000`, with a `HEALTHCHECK` on `/healthz`',
		'`nginx/` is built `FROM nginx` with its own `nginx.conf`',
		'`.env.example` with 7 variables',
	],
	parts: [
		{
			name: 'Happy',
			kind: 'build',
			what: 'Express, built from `app/Dockerfile`, answers on port 3000',
			dockerfile: 'app/Dockerfile',
			context: 'app',
			port: 3000,
			memoryMb: 256,
			public: true,
		},
		{
			name: 'nginx',
			kind: 'left-out',
			what: "Left out. Stackstead's proxy does this job, once, for every app.",
			dockerfile: 'nginx/Dockerfile',
			memoryMb: 64,
			public: false,
			did: [
				"Compression: Stackstead's proxy (zstd and gzip)",
				"Security headers: Stackstead's proxy, unless Happy sends its own",
				"40 MB uploads: Happy's address gets a 40 MB limit",
				"Cache headers: Happy's To do: set them in Express",
				'Blocks hidden files: Happy does not serve them',
				'Health answer: Happy answers /healthz already',
			],
		},
	],
	variables: [
		{
			name: 'FAL_KEY',
			state: 'need',
			required: true,
			note: 'Your Fal.ai key. Happy cannot make images without it.',
		},
		{ name: 'PORT', state: 'set', note: '3000, from the Dockerfile' },
		{ name: 'PUBLIC_URL', state: 'set', note: 'Its address' },
		{ name: 'SESSION_SECRET', state: 'set', note: 'Made for it' },
		{ name: 'NODE_ENV', state: 'default', note: 'production' },
		{ name: 'NGINX_MEMORY_LIMIT', state: 'out', note: 'nginx is left out' },
		{ name: 'STACK_SLUG', state: 'out', note: 'Only Dokploy used it' },
	],
	todo: ['Set cache headers for images and CSS in Express (nginx did this)'],
}

/** The drawing's servers (the v7 drawing, data.js), with each one's room for new apps there (#2050):
 * its memory less what it uses and the margin; a 1 GB server is all margin. */
const SERVERS = [
	{ id: 'apps-01', name: 'apps-01', spec: '8 vCPU, 16 GB', freeMb: 7855 },
	{ id: 'apps-02', name: 'apps-02', spec: '4 vCPU, 8 GB', freeMb: 1748 },
	{ id: 'test-01', name: 'test-01', spec: '1 vCPU, 1 GB', freeMb: 0 },
].map((s) => ({ ...s, needMb: 256, fits: true, why: '', addressDomain: 'kraftysprouts.app' }))

/** The servers as the control server lists them: the drawing's, by id, as Home sends one (?server=test-01). */
const LISTED = [
	['apps-01', 8, 16],
	['apps-02', 4, 8],
	['test-01', 1, 1],
].map(([id, cpuCount, gb]) => ({
	id,
	name: id,
	hostname: id,
	os: 'Ubuntu 24.04',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '1.7.0',
	cpuCount,
	memTotalBytes: gb * 2 ** 30,
	diskTotalBytes: 25 * 2 ** 30,
	lastSeenAt: null,
	createdAt: '2026-11-01T00:00:00Z',
	status: 'online',
	statusSentence: 'Online.',
	latest: null,
}))

async function routes(p) {
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/servers$/, (r) =>
		r.request().method() === 'GET' ? r.fulfill({ json: { servers: LISTED } }) : r.fallback(),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/github\/repositories$/, (r) =>
		r.fulfill({
			json: {
				repositories: REPOS.map(([fullName, repoId]) => ({
					installationId: 1,
					repoId,
					fullName,
					defaultBranch: 'main',
					private: false,
				})),
			},
		}),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/apps\/proposal\?/, (r) =>
		r.fulfill({ json: { proposal: HAPPY, servers: SERVERS, takenNames: [] } }),
	)
}

async function openHappyLive(p) {
	await p.waitForSelector('#repo-search')
	await p.click('[data-match="repo"]:has-text("Happy")')
	await p.waitForSelector('[data-match="go"]')
	await p.evaluate(() => window.scrollTo(0, 0))
}

const SEED = "the drawing's own sample, and its words for the same thing"

/** Each block's own space: the dashboard's one block, 24px at the sides. */
const sides = (...names) =>
	Object.fromEntries(
		names.flatMap((n) =>
			['padding-top', 'padding-right', 'padding-bottom', 'padding-left'].map((k) => [
				`${n} ${k}`,
				"the dashboard's block: one space for every page",
			]),
		),
	)

export const addApp = {
	name: 'add-app',
	drawing: 'v10-refresh',
	draw: '#/new/app',
	live: '/new/app',
	routes,
	prepareLive: (p) => p.waitForSelector('#repo-search'),
	elements: [
		{ name: 'h1', draw: '.head10 h1' },
		{ name: 'add-step', draw: '.steps10 li[aria-current]', data: SEED },
		{ name: 'code', draw: '.source10', data: SEED },
	],
	deliberate: Object.fromEntries(
		['font-size', 'line-height', 'letter-spacing'].map((k) => [
			`h1 ${k}`,
			'on a phone every page has one heading size',
		]),
	),
	states: [
		{
			name: 'Happy read',
			elements: [
				{ name: 'found', draw: '.sections10 > .block10', data: SEED },
				{ name: 'runs', draw: '.sections10 > .block10:has(#servers10)', data: SEED },
			],
			prepareLive: openHappyLive,
			prepareDraw: async (p) => {
				await p.waitForSelector('.repo10')
				await p.click('.repo10:has-text("Happy")')
				await p.waitForSelector('#add-sum .btn', { timeout: 15000 })
			},
		},
	],
}

Object.assign(addApp.deliberate, sides('found', 'runs'))
