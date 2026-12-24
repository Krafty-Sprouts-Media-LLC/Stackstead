// Moves from Dokploy, held to the refreshed v10 (redesign/v10-refresh migrations.js, workflows.css;
// built in routes/imports): the list of moves beside how one works, and one move while its services
// switch. The live pages are given the drawing's two moves, as the control server sends them; the
// drawing is a preview of a move and says so, the live page moves real data and says that instead.
import { opens } from './opened.mjs'

const at = new Date(Date.now() - 3 * 3600e3).toISOString()
const base = { dokployUrl: 'https://dokploy.kraftysprouts.com', version: 'v0.25.6', createdAt: at }

const MOVES = [
	{ ...base, id: 'happy', projectName: 'Happy', state: 'copying', finishedAt: null },
	{ ...base, id: 'biobele', projectName: 'biobele', state: 'finished', finishedAt: at },
]

const item = (id, name, domain, over) => ({
	id,
	key: `application:${id}`,
	kind: 'application',
	name,
	grade: 'comes',
	note: 'Built again from main.',
	state: 'copied',
	becomes: 'app',
	domains: domain ? [domain] : null,
	serviceId: `s-${id}`,
	sizeBytes: 0,
	copySeconds: 90,
	copiedAt: null,
	detail: '',
	counts: null,
	checkedAt: null,
	dns: null,
	logs: null,
	...over,
})

const HAPPY = {
	...base,
	id: 'happy',
	state: 'copying',
	projectName: 'Happy',
	projectId: null,
	targetServerId: 'apps-02',
	targetAddress: '203.0.113.57',
	hosts: [
		{
			serverId: 'main',
			name: "Dokploy's main server",
			address: '203.0.113.9',
			port: 22,
			fingerprint: 'SHA256:x',
			confirmedAt: at,
			removeLine: '',
		},
	],
	items: [
		item('web', 'happy-web', 'happy.ng', {
			state: 'switched',
			dns: [{ host: 'happy.ng', type: 'A', value: '203.0.113.57', done: true, seen: ['203.0.113.57'] }],
		}),
		item('api', 'happy-api', 'api.happy.ng', { copiedAt: at, sizeBytes: 412 * 2 ** 20 }),
	],
}

async function routes(p) {
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/imports$/, (r) =>
		r.request().method() === 'GET' ? r.fulfill({ json: { moves: MOVES } }) : r.fallback(),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/imports\/happy$/, (r) => r.fulfill({ json: HAPPY }))
}

const REAL = 'the drawing previews a move with sample data; the live page moves real data, and says so'
const LIST = 'a move is listed with when it started: the list does not carry its server'
const MORE = 'the live page has its own steps to switch: several services at once, and no switching back'

/** A block's space grows with the page (2.1% of its width), and the dashboard has one gutter for every page. */
const sides = (...names) =>
	Object.fromEntries(
		names.flatMap((n) =>
			['padding-top', 'padding-right', 'padding-bottom', 'padding-left'].map((k) => [
				`${n} ${k}`,
				'it follows the page’s width, and every page has one gutter',
			]),
		),
	)

const phone = Object.fromEntries(
	['font-size', 'line-height', 'letter-spacing'].map((k) => [
		`h1 ${k}`,
		'on a phone every page has one heading size',
	]),
)

export const moves = {
	name: 'moves',
	drawing: 'v10-refresh',
	draw: '#/moves',
	live: '/imports',
	routes,
	prepareLive: (p) => p.waitForSelector('[data-match="move"]'),
	prepareDraw: (p) => p.waitForSelector('.mvRow10'),
	states: [
		opens('side', 'start', {
			draw: 'button:has-text("Start a move")',
			live: 'button:has-text("Start a move")',
			words: REAL,
		}),
	],
	elements: [
		{ name: 'h1', draw: '.head10 h1' },
		{ name: 'lead', draw: '.head10 p' },
		{ name: 'move-grid', draw: '.moveGrid10', data: REAL },
		{ name: 'moves', draw: '.moveList10', data: LIST },
		{ name: 'moves-head', draw: '.moveList10 .mvTop10' },
		{ name: 'moves h2', draw: '.moveList10 h2', live: '[data-match="moves"] h2' },
		{ name: 'move', draw: '.moveList10 .mvRow10', all: true, data: LIST },
		{
			name: 'move-tile',
			draw: '.moveList10 .workIcon10',
			optional: 'a phone has no room for the tile',
		},
		{ name: 'move-name', draw: '.moveList10 .mvRow10 b', all: true },
		{
			name: 'badge',
			draw: '.moveList10 .badge8',
			live: '[data-match="moves"] [data-match="badge"]',
			data: LIST,
		},
		{ name: 'how', draw: '.moveGrid10 > aside', data: REAL },
		{ name: 'how h2', draw: '.moveGrid10 > aside h2', live: '[data-match="how"] h2' },
		{ name: 'unit', draw: '.mvUnit10', all: true, data: REAL },
		{ name: 'move-note', draw: '.hintFlow10', data: REAL },
	],
	deliberate: {
		...phone,
		...sides('moves-head', 'move', 'how'),
		'move-grid grid-template-columns': 'the same shares of a page whose gutter every page has',
		'move-grid align-items': 'start and flex-start are one place in a grid',
		'badge font-weight': 'one state badge for every page',
	},
}

export const move = {
	name: 'move',
	drawing: 'v10-refresh',
	draw: '#/move/happy',
	live: '/imports/happy',
	routes,
	prepareLive: (p) => p.waitForSelector('[data-match="service"]'),
	prepareDraw: (p) => p.waitForSelector('.mvService10'),
	states: [
		opens('dialog', 'switch', {
			draw: '.mvBar10 button:text-is("Switch")',
			live: ['button:has-text("Choose what to switch")', '[type="checkbox"]', 'button:has-text("Switch 1")'],
			words: MORE,
		}),
	],
	elements: [
		{ name: 'back', draw: '.backMoves10' },
		{ name: 'h1', draw: '.head10 h1' },
		{ name: 'lead', draw: '.head10 p', data: REAL },
		{ name: 'stage', draw: '.sections10 > section', data: MORE },
		{ name: 'stage-head', draw: '.sections10 > section > .mvTop10' },
		{ name: 'stage-lead', draw: '.sections10 > section > p' },
		{ name: 'move-progress', draw: '.mvProgress10' },
		{ name: 'service', draw: '.mvService10', all: true, data: MORE },
		{ name: 'dns', draw: '.dnsFlow10', data: MORE },
		{ name: 'move-bar', draw: '.mvBar10', data: MORE },
		{ name: 'report', draw: 'details.surface10', data: REAL },
		{ name: 'report-title', draw: 'details.surface10 > summary', data: REAL },
		{ name: 'progress', draw: '.moveGrid10 > aside', data: REAL },
		{ name: 'progress h2', draw: '.moveGrid10 > aside h2', live: '[data-match="progress"] h2' },
		{
			name: 'step',
			draw: '.moveGrid10 > aside .mvUnit10',
			live: '[data-match="progress"] [data-match="unit"]',
			all: true,
			data: 'the first step is named as the button that did it',
		},
		{ name: 'started', draw: '.moveGrid10 > aside .note10', data: REAL },
	],
	deliberate: {
		...phone,
		...sides('stage', 'report', 'progress'),
		'service display': 'the services are a list, read out as one',
	},
}
