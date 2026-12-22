// The first run: Home for a workspace with no app yet, held to v10 since #2046 step 3
// (redesign/v10 core/views/home-empty7.js, welcome.css .hello11 and .todo11, with ?now=1;
// built in routes/home/FirstRun.tsx, #1801). The dev
// seed has apps, so the live page is given an empty workspace by faking its API:
// one server that has joined, no project, no deployment (the owner's case,
// Tecky Planet). That is the state the drawing shows: step 1 ticked, step 2 the
// one to do, step 3 waiting. The signed-in person is the seed's owner, so the
// app step has its button.

/** One server that has joined and reports in, as the Servers API gives it. */
const SERVER = {
	id: 'sv-draw',
	name: 'tecky-01',
	hostname: 'tecky-01',
	os: 'ubuntu',
	osVersion: '24.04',
	arch: 'amd64',
	agentVersion: '0.1.0',
	cpuCount: 2,
	memTotalBytes: 4 * 1024 ** 3,
	diskTotalBytes: 80 * 1024 ** 3,
	lastSeenAt: new Date().toISOString(),
	createdAt: new Date(Date.now() - 6 * 60_000).toISOString(),
	status: 'online',
	statusSentence: 'Online.',
	latest: {
		at: new Date().toISOString(),
		cpuPct: 2,
		memUsedBytes: 0.4 * 1024 ** 3,
		diskUsedBytes: 3 * 1024 ** 3,
		load1: 0.05,
	},
}

/** Answers the three lists Home reads to tell an empty workspace: servers, projects, deployments. */
async function routes(p, servers = [SERVER]) {
	const json = (body) => (r) => (r.request().method() === 'GET' ? r.fulfill({ json: body }) : r.continue())
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/servers(\?|$)/, json({ servers }))
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/projects(\?|$)/, json({ projects: [] }))
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/deployments(\?|$)/, json({ deployments: [] }))
	// Home reads the alerts too; the seed's open ones are not this workspace's.
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/alerts(\?|$)/, json({ alerts: [] }))
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/alerts\/count(\?|$)/, json({ open: 0, outage: 0 }))
}

const STEP = (state) => `[data-v7="step"][data-state="${state}"]`
const DONE = '.todo11 li.done11'
const NOW = '.todo11 li.now11'
const WAIT = '.todo11 li:not(.done11):not(.now11)'

/** The step's own parts, in one state. */
const step = (name, draw, live) => [
	{ name: `step-${name}`, draw, live: STEP(live) },
	{ name: `step-n-${name}`, draw: `${draw} .num11`, live: `${STEP(live)} [data-v7="step-n"]` },
	{ name: `step-t-${name}`, draw: `${draw} h2`, live: `${STEP(live)} [data-v7="step-t"]` },
	{ name: `step-c-${name}`, draw: `${draw} div > p`, live: `${STEP(live)} [data-v7="step-c"]` },
]

/** The page's sides and top are the shell's, shared by every page: those not rebuilt yet keep v7's. */
const SIDES = "the page's sides and top are the shell's (v7's gutter), shared with the pages not rebuilt yet"
/** The sides that follow the page's width (cqi): the shell's wider sides leave the page a few pixels narrower. */
const PAGE_WIDE = "the sides follow the page's own width, a few pixels narrower inside the shell's v7 gutter"
const LAYERS =
	"the layers' colours are tokens (logo-3, logo-2, layers-top), not colours written in the markup"
const BUTTON =
	"buttons have 9px corners, as HANDOFF.md's step 1 sets them; the drawing's primary button has 8px"

export const homeEmpty7 = {
	name: 'home-empty',
	drawing: 'v10',
	draw: '#/home-empty',
	live: '',
	routes,
	// The first run shows once the three lists have answered.
	prepareLive: (p) => p.waitForSelector('[data-v7="first"]', { timeout: 30000 }),
	elements: [
		{ name: 'first', draw: '.first11', place: true },
		{ name: 'hello', draw: '.hello11' },
		{ name: 'hello-h', draw: '.hello11 h1' },
		{ name: 'hello-p', draw: '.hello11 p' },
		{ name: 'prog', draw: '.prog11' },
		{ name: 'todo', draw: '.todo11' },
		...step('done', DONE, 'done'),
		...step('now', NOW, 'now'),
		...step('wait', WAIT, 'wait'),
		{ name: 'badge', draw: `${DONE} .badge8`, live: `${STEP('done')} [data-v7="badge"]` },
		{ name: 'step-btn', draw: `${NOW} > .btn` },
		{ name: 'step-note', draw: `${WAIT} > small` },
	],
	// Before the first server has joined: step 1 is the one to do, the app step waits for it.
	states: [
		{
			name: 'no-server',
			draw: '&empty=none#/home-empty',
			routes: (p) => routes(p, []),
			elements: [
				{ name: 'first', draw: '.first11', place: true },
				{ name: 'prog', draw: '.prog11' },
				...step('now', NOW, 'now'),
				{ name: 'step-btn', draw: `${NOW} > .btn` },
				...step('wait', WAIT, 'wait'),
				{ name: 'step-note', draw: `${WAIT} > small` },
			],
		},
	],
	deliberate: {
		'first @top': SIDES,
		'first @left': SIDES,
		'first margin-right': SIDES,
		'first margin-left': SIDES,
		'hello padding-left': PAGE_WIDE,
		'hello padding-right': PAGE_WIDE,
		'step-done padding-left': PAGE_WIDE,
		'step-done padding-right': PAGE_WIDE,
		'step-now padding-left': PAGE_WIDE,
		'step-now padding-right': PAGE_WIDE,
		'step-wait padding-left': PAGE_WIDE,
		'step-wait padding-right': PAGE_WIDE,
		'first @icons': LAYERS,
		'hello @icons': LAYERS,
		'step-btn border-top-left-radius': BUTTON,
		'step-btn border-bottom-right-radius': BUTTON,
	},
}
