// Add an app (redesign/v7/views/add-app.js): step 1, "Where its code is" with
// the repositories GitHub shares, and step 2, what Stackstead read in Happy and
// would make of it, beside its Summary. The live page is given the drawing's
// repositories and the drawing's reading of Happy (READS.happy in
// redesign/v7/data.js), as the control server sends a proposal, and the
// drawing's servers, choosing test-01 as the drawing does.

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

/** The drawing's servers (redesign/v7/data.js), with what each has free there. */
const SERVERS = [
	{ id: 'apps-01', name: 'apps-01', spec: '8 vCPU, 16 GB', freeMb: 9216 },
	{ id: 'apps-02', name: 'apps-02', spec: '4 vCPU, 8 GB', freeMb: 4608 },
	{ id: 'test-01', name: 'test-01', spec: '1 vCPU, 1 GB', freeMb: 644 },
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

/** Opens Happy and waits until it is read (the drawing reads its five lines 420ms apart). */
async function openHappyDraw(p) {
	await p.waitForSelector('#addq')
	await p.click('a.repo[data-a="happy"]')
	await p.waitForSelector('#add-sum .go-btn', { timeout: 15000 })
	await p.waitForTimeout(900)
	await p.evaluate(() => document.querySelector('.scroll, .main')?.scrollTo?.(0, 0))
}
async function openHappyLive(p) {
	await p.waitForSelector('#repo-search')
	await p.click('[data-v7="repo"]:has-text("Happy")')
	await p.waitForSelector('[data-v7="go"]')
	await p.evaluate(() => window.scrollTo(0, 0))
}

// The live repositories come from GitHub without what the drawing adds to each (what it
// is, when it was pushed, whether it is already here): only their names are compared.
const REPO_DATA =
	'GitHub sends a repository’s name and default branch; what it is and when it was pushed are not kept, so the line shows its branch where the drawing has its last push'

const step1 = [
	{ name: 'h1', draw: 'header .h1' },
	{ name: 'lead', draw: 'header .lead' },
	{ name: 'from', draw: 'header p.small' },
	{ name: 'code h2', draw: 'section > .h2', live: '[data-v7="code"] > h2' },
	{ name: 'code seg', draw: 'section .seg', live: '[data-v7="code"] [data-v7="seg"]' },
	{ name: 'code seg-on', draw: 'section .seg button.on', live: '[data-v7="code"] [data-v7="seg-on"]' },
	{ name: 'searchbox', draw: '.searchbox', live: 'label:has(> #repo-search)' },
	{ name: 'search input', draw: '#addq', live: '#repo-search' },
	{ name: 'repo', draw: '.repo-list .line', data: REPO_DATA },
	{
		name: 'repo 2',
		draw: '.repo-list .line:nth-child(2)',
		live: 'li:nth-child(2) > [data-v7="repo"]',
		data: REPO_DATA,
	},
	{ name: 'repo name', draw: '.repo-list .line b', live: '[data-v7="repo"] b' },
	{ name: 'repo full', draw: '.repo-list .line b + .mono', live: '[data-v7="repo"] b + span' },
]

const P = '#add-proposal > section'
// What a left-out part did: the server says each thing and where it goes, not the line of its config it read.
const DID =
	'the server says what a left-out part did and where it goes now, not the line of nginx.conf it read (the drawing’s code above each)'
const ADDR =
	'its address on the chosen server: the drawing names it after the repository, the live page after its part'
const step2 = [
	{ name: 'h1', draw: 'header .h1' },
	{ name: 'lead', draw: 'header .lead' },
	{ name: 'code h2', draw: '.a-grid section > .h2', live: '[data-v7="code"] > h2' },
	{ name: 'repo-chosen', draw: '.a-grid section > .line' },
	{ name: 'found h2', draw: 'section.sec:has(.found) > .h2', live: '[data-v7="found"] > h2' },
	{
		name: 'found',
		draw: 'section.sec:has(.found)',
		live: '[data-v7="found"]',
		hide: { draw: ':scope > *', live: ':scope > *' },
	},
	// The drawing's lines grow in one by one as it reads (.found div's animation): their opacity is the animation's.
	{ name: 'found-line', draw: '.found > div', all: true, skip: ['opacity'] },
	{ name: 'parts h2', draw: `${P}:nth-child(1) > .h2`, live: '[data-v7="parts"] > h2' },
	{
		name: 'parts',
		draw: `${P}:nth-child(1)`,
		live: '[data-v7="parts"]',
		hide: { draw: ':scope > *', live: ':scope > *' },
	},
	{
		name: 'part',
		draw: `${P}:nth-child(1) .a-part`,
		all: true,
		without: { draw: '.seg', live: '[data-v7="seg"]' },
	},
	{ name: 'pi', draw: `${P}:nth-child(1) .a-part .pi`, live: '[data-v7="part"] > span:first-child' },
	{ name: 'part-line', draw: `${P}:nth-child(1) .a-part p.small`, live: '[data-v7="part-line"]' },
	{
		name: 'mem seg',
		draw: `${P}:nth-child(1) .a-part .seg`,
		live: '[data-v7="part"] [data-v7="seg"]',
		data: 'the sizes offered follow what the chosen server has free',
	},
	{ name: 'left-out h2', draw: `${P}:nth-child(2) > .h2`, live: '[data-v7="left-out"] > h2' },
	{
		name: 'out',
		draw: `${P}:nth-child(2) .a-part`,
		live: '[data-v7="out"]',
		without: { draw: '.out-box', live: '[data-v7="out-box"]' },
		// Its height is the box of what nginx did below it, whose lines are the server's own (DID): compared as out-box.
		skip: ['height'],
	},
	{ name: 'out-box', draw: '.out-box', data: DID },
	{ name: 'out-row', draw: '.out-row', all: true, data: DID },
	{
		name: 'out-job',
		draw: '.out-row:first-child > span:first-child > .small',
		live: '[data-v7="out-row"]:first-child > span:first-child > span',
		data: DID,
	},
	{
		name: 'out-where',
		draw: '.out-row:first-child > span:last-child',
		live: '[data-v7="out-row"]:first-child > span:last-child',
	},
	{ name: 'runs h2', draw: `${P}:has(.srv-pick) > .h2`, live: '[data-v7="runs"] > h2' },
	{ name: 'srv', draw: '.srv', all: true, data: 'what each server has free follows the apps on it' },
	{
		name: 'srv-on',
		draw: '.srv.on',
		live: '[data-v7="srv"][aria-pressed="true"]',
		data: 'what the server has free',
	},
	{ name: 'address h2', draw: `${P}:nth-child(4) > .h2`, live: '[data-v7="address"] > h2' },
	{ name: 'address seg', draw: `${P}:nth-child(4) .seg`, live: '[data-v7="address"] [data-v7="seg"]' },
	{ name: 'addr-line', draw: `${P}:nth-child(4) p.row-flex`, data: ADDR },
	{ name: 'needs h2', draw: `${P}:has(.vgroup) > .h2`, live: '[data-v7="needs"] > h2' },
	{ name: 'tally', draw: `${P}:has(.vgroup) > p.small` },
	{ name: 'vrow', draw: '.vrow', all: true },
	{ name: 'show-all', draw: `${P}:has(.vgroup) .ulink` },
	{ name: 'where h2', draw: `${P}:has(.where-pick) > .h2`, live: '[data-v7="where"] > h2' },
	{ name: 'decided h2', draw: `${P}:has(.sline) > .h2`, live: '[data-v7="decided"] > h2' },
	{ name: 'sline', draw: '.sline', all: true },
	{ name: 'sum', draw: '.a-sum', hide: { draw: ':scope > *', live: ':scope > *' } },
	{ name: 'sum h2', draw: '.a-sum > .h2', live: '[data-v7="sum"] > h2' },
	// Each line of the Summary by its name; the live one also says the release step (#1195), after Memory.
	...[
		['Parts', 1, 1],
		['Server', 2, 2],
		['Memory', 3, 3],
		['Address', 4, 5],
		['Variables', 5, 6],
		['To do', 6, 7],
	].map(([k, d, l]) => ({
		name: `kv ${k}`,
		draw: `.a-sum .kv:nth-child(${d})`,
		live: `[data-v7="kv"]:nth-child(${l})`,
		...(k === 'Address' ? { data: ADDR } : {}),
	})),
	{ name: 'go', draw: '.go-btn' },
	{ name: 'go-note', draw: '.a-sum > p.small' },
]

/** The first deploy of Happy, as the control server sends it: running its build, or live. */
function deployRoutes(done) {
	return async (p) => {
		const base = /\/api\/v1\/workspaces\/[^/]+/
		const t0 = new Date(Date.now() - 9000).toISOString()
		const now = new Date().toISOString()
		const step = (key, state) => ({
			key,
			state,
			startedAt: t0,
			runAt: state === 'waiting' ? null : t0,
			finishedAt: state === 'succeeded' ? now : null,
		})
		await p.route(new RegExp(`${base.source}/apps$`), (r) =>
			r.fulfill({
				json: { projectId: 'p-happy', groupId: 'g-happy', databaseIds: [], services: { Happy: 's-happy' } },
			}),
		)
		await p.route(new RegExp(`${base.source}/groups/g-happy/deploy$`), (r) =>
			r.fulfill({ json: { deploymentId: 'dep-happy' } }),
		)
		await p.route(new RegExp(`${base.source}/deployments/dep-happy$`), (r) =>
			r.fulfill({
				json: {
					id: 'dep-happy',
					trigger: 'dashboard',
					tag: 'main',
					status: done ? 'succeeded' : 'running',
					failedStep: null,
					reason: null,
					startedBy: 'Kingsley Felix',
					createdAt: t0,
					startedAt: t0,
					finishedAt: done ? now : null,
					source: 'git',
					commit: 'e4b1a07',
					label: '',
					groupId: 'g-happy',
					serviceId: null,
					serviceIds: ['s-happy'],
					log: '',
					environmentId: 'e-happy',
					environmentName: 'production',
					projectId: 'p-happy',
					serverName: 'test-01',
					groupName: 'Happy',
					services: [{ id: 's-happy', name: 'Happy' }],
					images: {},
				},
			}),
		)
		await p.route(new RegExp(`${base.source}/deployments/dep-happy/steps$`), (r) =>
			r.fulfill({
				json: {
					steps: done
						? ['clone', 'build', 'start', 'switch'].map((k) => step(k, 'succeeded'))
						: [
								step('clone', 'succeeded'),
								step('build', 'running'),
								step('start', 'waiting'),
								step('switch', 'waiting'),
							],
				},
			}),
		)
		await p.route(new RegExp(`${base.source}/deployments/dep-happy/steps/[^/]+/log`), (r) =>
			r.fulfill({
				contentType: 'text/plain',
				body: '#1 load build definition from app/Dockerfile\n#4 FROM node:22-alpine\n',
			}),
		)
	}
}

/** Fills FAL_KEY and presses Deploy; with `live`, waits until the drawing's deploy is live. */
const deployDraw = (live) => async (p) => {
	await openHappyDraw(p)
	await p.fill('#v-FAL_KEY', 'fal-key')
	// The first deploy is compared on this server: On GitHub shows the set-up instead.
	await p.click('.where-pick input[data-a="server"]')
	await p.click('#add-sum .go-btn')
	await p.waitForSelector('.dstep.at')
	if (live) await p.waitForSelector('.h1 .ok-t', { timeout: 30000 })
	else await p.waitForTimeout(1500)
}
const deployLive = (live) => async (p) => {
	await openHappyLive(p)
	await p.fill('#var-FAL_KEY', 'fal-key')
	await p.click('input[name="build-where"][aria-label="On this server"]')
	await p.click('[data-v7="go"]')
	await p.waitForSelector(live ? 'h1 svg' : '[data-v7="dstep"]')
	await p.waitForTimeout(500)
}

// The steps are the control server's (Get the code, Build, Start and check, Go live), not the drawing's
// sample words, and the log is the running step's own.
const STEPS = 'the steps are the control server’s own, in its words (Deployments names them the same)'
const deploying = [
	{ name: 'h1', draw: 'header .h1', data: 'the name typed: “Deploying Happy”' },
	{ name: 'lead', draw: 'header .lead' },
	// The running step and one not started yet; their times are each step's own.
	{
		name: 'dstep-at',
		draw: '.dstep.at',
		live: '[data-v7="dstep"]:has([data-glyph="spin"])',
		data: STEPS,
		skip: ['grid-template-columns'],
	},
	{
		name: 'dstep-wait',
		draw: '.dstep:not(.at):not(.done)',
		live: '[data-v7="dstep"]:has([data-glyph="minus"])',
		data: STEPS,
		skip: ['grid-template-columns'],
	},
	{ name: 'term', draw: '.term', data: 'the log is the build’s own' },
	{ name: 'cancel', draw: '.btn[data-act="addCancel"]' },
]
const live = [
	{ name: 'h1', draw: 'header .h1' },
	{ name: 'lead', draw: 'header .lead', data: 'how long it took' },
	// The times are each step's own.
	{ name: 'dstep', draw: '.dstep', data: STEPS, skip: ['grid-template-columns'] },
	{ name: 'open', draw: '.sec .btn.primary' },
	{ name: 'site', draw: '.sec .btn:not(.primary):not(.ghost)', data: ADDR },
	{ name: 'another', draw: '.btn.ghost[data-act="addAnother"]' },
	{ name: 'sugg', draw: '.sugg' },
	{ name: 'sugg-open', draw: '.sugg .btn' },
]

/** test-01, chosen from Home, has 200 MB free: too little for Happy's 256 MB. */
const SMALL = SERVERS.map((s) => (s.id === 'test-01' ? { ...s, freeMb: 100, fits: false } : s))
const smallRoutes = (p) =>
	p.route(/\/api\/v1\/workspaces\/[^/]+\/apps\/proposal\?/, (r) =>
		r.fulfill({ json: { proposal: HAPPY, servers: SMALL, takenNames: [] } }),
	)
const tooSmall = [
	{ name: 'runs h2', draw: `${P}:has(.srv-pick) > .h2`, live: '[data-v7="runs"] > h2' },
	{ name: 'srv', draw: '.srv', all: true, data: 'what each server has free follows the apps on it' },
	{
		name: 'srv-on',
		draw: '.srv.on',
		live: '[data-v7="srv"][aria-pressed="true"]',
		data: 'what the server has free',
	},
	{ name: 'passed', draw: `${P}:has(.srv-pick) p.warn-t` },
	{
		name: 'kv Server',
		draw: '.a-sum .kv:nth-child(2)',
		live: '[data-v7="kv"]:nth-child(2)',
		// apps-01 is chosen here; what it has left after follows the apps on it, as on its card (#1619).
		data: 'what the server has left after',
	},
]

export const addApp7 = {
	name: 'add-app',
	draw: '#/new/app',
	live: '/new/app?server=test-01',
	routes,
	prepareLive: (p) => p.waitForSelector('#repo-search'),
	// As Home's "Add its first app" on test-01 opens it (ACT.addTo), which the live page has as ?server=test-01.
	prepareDraw: async (p) => {
		await p.waitForSelector('#addq')
		await p.evaluate(() => ACT.addTo('test-01'))
		await p.waitForSelector('header p.small')
	},
	elements: step1,
	deliberate: {
		// The free memory Where it runs counts (what the apps on it are set to) comes with the proposal,
		// once a repository is read; step 1 has only the server's list, so it says vCPU and memory.
		'from @text':
			'its vCPU and memory; what it has free is said under Where it runs, once the repository is read',
		// No page sends ?server= from Home yet, so it does not say where it was chosen.
		'passed @text': '“was chosen”, not “from Home”: no page links here with a server yet',
		// What is not built is not drawn (owner, 2026-12-04): Add an app reads a GitHub repository; an image
		// and a Compose file are added on an app's Settings, not here.
		'code seg @text':
			'An image and A Compose file are not built on Add an app, so they are not offered (no Coming soon)',
		// #895: a variable the Compose file requires says so, with the file's own reason, as Needed.
		'vrow @text': 'a required variable is marked Needed, with why the app cannot start without it (#895)',
		'vrow height': 'the Needed mark and its reason take a line (#895)',
		// #1616: a secret value shows dots, with an eye to show it (the owner asked for it).
		'vrow @icons': 'a secret value has an eye to show and hide it (#1616)',
		// #803: Decided for you says On or Off: it is not chosen here, only later in the app's Settings.
		'sline @text': 'On or Off in words, and where it is changed later: not chosen on this page (#803)',
		'sline #2 @text': 'On in words: not chosen on this page (#803)',
		'sline #3 @text': 'Off in words: not chosen on this page (#803)',
		// The drawing says “1 still need you”; one variable needs, two need.
		'kv Variables @text': 'one variable still needs you: the drawing’s “need” is a slip',
		// #803: a long variable name wraps inside the button, never past it.
		'go white-space': 'a long variable name wraps inside the button (#803)',
		// The bundled face (Geist Variable) sets a bold name beside a tag 1.6px taller than the drawing's
		// Geist from Google Fonts: the same markup on Home measures 22.6px against 21px on one machine.
		'part height':
			'the font: a bold name beside a tag is 1.6px taller in Geist Variable (Home shows the same)',
		'sugg height': 'the font: its bold line is 0.5px taller in Geist Variable (Home shows the same)',
		// #803: never "ready" while a value is still missing.
		'go-note @text': 'never “Everything else is ready” while a value is still missing (#803)',
	},
	states: [
		{
			name: 'Happy read',
			elements: step2,
			prepareLive: openHappyLive,
			prepareDraw: openHappyDraw,
		},
		{
			name: 'too small',
			elements: tooSmall,
			routes: smallRoutes,
			prepareLive: openHappyLive,
			// Room for the system only: 100 MB free on test-01, as the live proposal says, less than
			// Happy's 128 MB booking (#1619).
			prepareDraw: async (p) => {
				await p.evaluate(() => {
					srvOf('test-01').sysMb = 924
				})
				await openHappyDraw(p)
			},
		},
		{
			name: 'deploying',
			elements: deploying,
			routes: deployRoutes(false),
			prepareLive: deployLive(false),
			prepareDraw: deployDraw(false),
		},
		{
			name: 'live',
			elements: live,
			routes: deployRoutes(true),
			prepareLive: deployLive(true),
			prepareDraw: deployDraw(true),
		},
	],
}
