// Home for a workspace with no app yet (redesign/v7/views/home-empty7.js, .h7e-*
// in redesign/v7/app.css; built in routes/home/FirstRun.tsx, #1801). The dev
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

const STEP = (state) => `[data-v7="h7e-step"][data-state="${state}"]`
const DONE = '.h7e-step.is-done'
const NOW = '.h7e-step.is-now'
const WAIT = '.h7e-step:not(.is-done):not(.is-now)'

export const homeEmpty7 = {
	name: 'home-empty',
	draw: '#/home-empty',
	live: '',
	routes,
	// The guide shows once the three lists have answered.
	prepareLive: (p) => p.waitForSelector('[data-v7="h7e"]', { timeout: 30000 }),
	elements: [
		{ name: 'h7e', draw: '.h7e', place: true },
		{ name: 'h7-head', draw: '.h7e .h7-head' },
		{ name: 'h7-say', draw: '.h7e .h7-say' },
		{ name: 'h7-say-sub', draw: '.h7e .h7-say span' },
		{ name: 'h7e-lead', draw: '.h7e .h7-head .lead' },
		{ name: 'h7e-steps', draw: '.h7e-steps' },
		{ name: 'h7e-step-done', draw: DONE, live: STEP('done') },
		{ name: 'h7e-step-now', draw: NOW, live: STEP('now') },
		{ name: 'h7e-step-wait', draw: WAIT, live: STEP('wait') },
		{ name: 'h7e-n-done', draw: `${DONE} .h7e-n`, live: `${STEP('done')} [data-v7="h7e-n"]` },
		{ name: 'h7e-n-now', draw: `${NOW} .h7e-n`, live: `${STEP('now')} [data-v7="h7e-n"]` },
		{ name: 'h7e-n-wait', draw: `${WAIT} .h7e-n`, live: `${STEP('wait')} [data-v7="h7e-n"]` },
		{ name: 'h7e-t-done', draw: `${DONE} .h7e-t`, live: `${STEP('done')} [data-v7="h7e-t"]` },
		{ name: 'h7e-t-now', draw: `${NOW} .h7e-t`, live: `${STEP('now')} [data-v7="h7e-t"]` },
		{ name: 'h7e-c', draw: `${NOW} .h7e-c`, live: `${STEP('now')} [data-v7="h7e-c"]` },
		{ name: 'h7e-a-done', draw: `${DONE} .h7e-a`, live: `${STEP('done')} [data-v7="h7e-a"]` },
		{ name: 'h7e-a-now', draw: `${NOW} .h7e-a`, live: `${STEP('now')} [data-v7="h7e-a"]` },
		{ name: 'h7e-ok', draw: '.h7e-ok' },
		{ name: 'h7e-btn', draw: `${NOW} .h7e-a .btn` },
		{ name: 'h7e-note', draw: `${WAIT} .h7e-note` },
	],
	// Before the first server has joined: step 1 is the one to do, the app step waits for it.
	states: [
		{
			name: 'no-server',
			draw: '?empty=none#/home-empty',
			routes: (p) => routes(p, []),
			elements: [
				{ name: 'h7e', draw: '.h7e', place: true },
				{ name: 'h7e-steps', draw: '.h7e-steps' },
				{ name: 'h7e-step-now', draw: NOW, live: STEP('now') },
				{ name: 'h7e-n-now', draw: `${NOW} .h7e-n`, live: `${STEP('now')} [data-v7="h7e-n"]` },
				{ name: 'h7e-t-now', draw: `${NOW} .h7e-t`, live: `${STEP('now')} [data-v7="h7e-t"]` },
				{ name: 'h7e-c', draw: `${NOW} .h7e-c`, live: `${STEP('now')} [data-v7="h7e-c"]` },
				{ name: 'h7e-a-now', draw: `${NOW} .h7e-a`, live: `${STEP('now')} [data-v7="h7e-a"]` },
				{ name: 'h7e-btn', draw: `${NOW} .h7e-a .btn` },
				{ name: 'h7e-step-wait', draw: WAIT, live: STEP('wait') },
				{ name: 'h7e-n-wait', draw: `${WAIT} .h7e-n`, live: `${STEP('wait')} [data-v7="h7e-n"]` },
				{ name: 'h7e-note', draw: `${WAIT} .h7e-note` },
			],
		},
	],
	deliberate: {},
}
