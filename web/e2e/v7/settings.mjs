// An app's Settings (redesign/v7/views/settings7.js tabSettings7, .s7-* in
// redesign/v7/app.css): one rail with the app and its parts and the groups of
// the open one, every group on one page, each a heading and a line on the left
// and its rows on a card on the right.

import { NAMES } from './deploys-data.mjs'

/** The seed's Telema parts carry the drawing's names (web is Web, pg is PostgreSQL 18). */
async function routes(p) {
	const ids = new Set()
	const rename = (o, telema) => {
		if (Array.isArray(o)) {
			for (const x of o) rename(x, telema)
			return
		}
		if (!o || typeof o !== 'object') return
		const inside = telema || o.slug === 'telema'
		const named = typeof o.name === 'string' && NAMES[o.name] && typeof o.kind === 'string'
		if (named && inside) ids.add(o.id)
		if (named && (inside || ids.has(o.id))) o.name = NAMES[o.name]
		for (const v of Object.values(o)) rename(v, inside)
	}
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/(projects|services)(\/|\?|$)/, async (r) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		if (!(res.headers()['content-type'] ?? '').includes('json')) return r.fulfill({ response: res })
		const body = await res.json()
		rename(body, false)
		r.fulfill({ response: res, json: body })
	})
}

/** The app's tile on the rail: the drawing's says its framework (N), the live one the app's initials. */
const TILE = { draw: '.s7-t .mono-tile', live: '[data-v7="s7-t"] [data-v7="tile-xs"]' }

/** Why a group's lines differ from the drawing's, by its live id. */
const WHY = {
	code: 'the seed runs a ready-made image, so its lines are the image, its version and its registry login; the drawing builds from GitHub',
	copies:
		'previews are not built (Stackstead does not run them yet), so only the Copies line is drawn, and the group is named Copies; the seed has one copy',
	deploys:
		'the deploy group, release step and registry watching open in one side panel, as v6 built them; the drawing lists them as lines',
	backups: 'the seed’s plan and its point-in-time window are its own',
	notify:
		'the seed has no channel on, so it says so and offers the limits; the drawing’s workspace has Telegram on',
	danger:
		'only deleting the app is built; Protect from deletion and Stop every part are not, so they are not drawn',
	parts: 'a part says what it does, not its framework, and the seed’s parts have their own memory and state',
}
/** Why a part's group or heading differs, by element. */
const PART = {
	tech: 'a part says what it does and its memory, not its framework (the server does not know it), and the seed’s state is its own',
	run: 'How it runs also names the part and who it runs as, which the drawing keeps elsewhere',
	health: 'the health check is chosen from how it answers (a path, the port, a command), as v6 built it',
	size: 'the seed has no memory reading for its copies, and Copies shows as a stepper',
	visitors:
		'only what is built is drawn: its addresses and the largest upload; the rest of the drawing’s lines are not built',
	danger: 'only deleting is built; Protect from deletion and Stop are not, so they are not drawn',
	engine:
		'the engine, its exact version, its major version and its extensions are each a line, as built; the drawing folds them in one',
	users:
		'who reaches it lists the linked parts, each one’s user and the tunnel, as built; the drawing has one line each',
	backups: 'the seed’s plan and its point-in-time window are its own',
	nomem:
		'a database keeps its memory and CPU on How it runs no more: it has no Memory group it cannot keep (#1032 ruling), so the rail has one group fewer',
}
const partWaivers = {
	...Object.fromEntries(['web', 'db'].flatMap((x) => [[`s7-top-${x} @text`, PART.tech]])),
	...Object.fromEntries(
		[
			['run', 'run'],
			['health', 'health'],
			['size', 'size'],
			['visitors', 'visitors'],
			['danger', 'danger'],
			['engine', 'engine'],
			['users', 'users'],
			['backups', 'backups'],
		].flatMap(([id, why]) =>
			['s7-sec', 's7-card', 's7-head'].flatMap((n) =>
				['height', '@text', '@icons'].map((p) => [`${n}-${id} ${p}`, PART[why]]),
			),
		),
	),
	's7-sec-find height': PART.size,
	's7-head-find height': PART.size,
	// The drawing finds PostgreSQL 18's Memory & CPU after Worker's, so Worker's is not its last group.
	's7-sec-find border-bottom-width': PART.nomem,
	's7-sec-find border-bottom-color': PART.nomem,
	's7-things-db height': PART.nomem,
	's7-gs-db height': PART.nomem,
	's7-gs-db @text': PART.nomem,
	's7-things-db @text': PART.nomem,
}
const waive = (id, props) => Object.fromEntries(props.map((x) => [x, WHY[id]]))

const WHOLE = 'the whole page; its groups are compared one by one below'
/** The app's groups, drawing id then live id, in order. */
const GROUPS = [
	['general', 'general'],
	['code', 'code'],
	['previews', 'copies'],
	['deploys', 'deploys'],
	['backups', 'backups'],
	['notify', 'notify'],
	['parts', 'parts'],
	['danger', 'danger'],
]

/** The rail and the heading of the thing open. */
const rail = (x, skip = '') => [
	{ name: `s7-things-${x}`, draw: '.s7-things', live: '[data-v7="s7-things"]', without: TILE },
	{ name: `s7-t-${x}`, draw: '.s7-t', live: '[data-v7="s7-t"]', without: TILE, all: true },
	{ name: `s7-gs-${x}`, draw: '.s7-gs', live: '[data-v7="s7-gs"]' },
	// A database has no Memory group (see PART.nomem): the rest are compared in turn.
	{
		name: `s7-g-${x}`,
		draw: skip ? `.s7-g:not([data-sec="${skip}"])` : '.s7-g',
		live: '[data-v7="s7-g"]',
		all: true,
	},
	{ name: `s7-top-${x}`, draw: '.s7-top', live: '[data-v7="s7-top"]' },
]
/** A part's groups, each compared on its heading and card. */
const groupsOf = (ids) =>
	ids.flatMap((id) => [
		{ name: `s7-sec-${id}`, draw: `#s7-${id}`, live: `#s7-${id}` },
		{ name: `s7-head-${id}`, draw: `#s7-${id} .s7-head`, live: `#s7-${id} [data-v7="s7-head"]` },
		{ name: `s7-card-${id}`, draw: `#s7-${id} .s7-card`, live: `#s7-${id} [data-v7="s7-card"]` },
	])

export const settings7 = {
	name: 'settings',
	draw: '#/app/telema/settings',
	live: '/apps/telema/settings',
	routes,
	deliberate: {
		// On a wide screen a group's heading is as tall as its card.
		...Object.fromEntries(
			['code', 'copies', 'deploys', 'notify', 'danger'].flatMap((id) =>
				Object.entries(waive(id, [`s7-sec-${id} height`, `s7-card-${id} height`, `s7-head-${id} height`])),
			),
		),
		...waive('copies', ['s7-head-copies height', 's7-head-copies @text', 's7-g-copies @text']),
		's7-rail @text': WHY.copies,
		's7-things @text': WHY.copies,
		's7-gs @text': WHY.copies,
		...partWaivers,
		...waive('backups', ['s7-sec-backups height', 's7-card-backups height', 's7-head-backups height']),
	},
	elements: [
		{ name: 's7', draw: '.s7', place: true, data: WHOLE },
		{ name: 's7-rail', draw: '.s7-rail', without: TILE },
		{ name: 's7-things', draw: '.s7-things', without: TILE },
		{ name: 's7-t', draw: '.s7-t', without: TILE, all: true },
		{ name: 's7-cap', draw: '.s7-cap' },
		{ name: 's7-gs', draw: '.s7-gs' },
		{
			name: 's7-g',
			draw: '.s7-g:not([data-sec="previews"])',
			live: '[data-v7="s7-g"]:not([data-sec="copies"])',
			all: true,
		},
		{ name: 's7-g-copies', draw: '.s7-g[data-sec="previews"]', live: '[data-v7="s7-g"][data-sec="copies"]' },
		{ name: 's7-main', draw: '.s7-main', data: WHOLE },
		{ name: 's7-top', draw: '.s7-top' },
		...GROUPS.flatMap(([d, l]) => [
			{ name: `s7-sec-${l}`, draw: `#s7-${d}`, live: `#s7-${l}`, ...(WHY[l] ? { data: WHY[l] } : {}) },
			{ name: `s7-head-${l}`, draw: `#s7-${d} .s7-head`, live: `#s7-${l} [data-v7="s7-head"]` },
			{
				name: `s7-card-${l}`,
				draw: `#s7-${d} .s7-card`,
				live: `#s7-${l} [data-v7="s7-card"]`,
				...(WHY[l] ? { data: WHY[l] } : {}),
			},
		]),
		{ name: 's7-part', draw: '.s7-part', all: true, data: WHY.parts },
		{ name: 's7-add', draw: '.s7-add' },
	],
	states: [
		{
			// A part that runs code, opened from the rail.
			name: 'web',
			prepareDraw: (p) => p.click('.s7-t[href$="/settings/web"]'),
			prepareLive: (p) => p.click('[data-v7="s7-t"][href*="part=Web"]'),
			elements: [...rail('web'), ...groupsOf(['run', 'health', 'size', 'visitors', 'danger'])],
		},
		{
			// A database, opened from the rail.
			name: 'database',
			prepareDraw: (p) => p.click('.s7-t[href$="/settings/pg"]'),
			prepareLive: (p) => p.click('[data-v7="s7-t"][href*="part=PostgreSQL"]'),
			elements: [...rail('db', 'size'), ...groupsOf(['engine', 'users', 'backups', 'danger'])],
		},
		{
			// Find a setting: every thing's groups, each named for whose it is; the rail dims.
			name: 'find',
			prepareDraw: (p) => p.fill('#sfind', 'memory'),
			prepareLive: (p) => p.fill('input[aria-label="Find a setting"]', 'memory'),
			elements: [
				{ name: 's7-things-find', draw: '.s7-things', live: '[data-v7="s7-things"]', without: TILE },
				// The parts that run code: their Memory, CPU & copies, named for each.
				{
					name: 's7-sec-find',
					draw: '#s7-Web-size, #s7-Worker-size',
					live: '[data-v7="s7-sec"][id$=":size"]',
					all: true,
					data: PART.size,
				},
				{
					name: 's7-head-find',
					draw: '#s7-Web-size .s7-head, #s7-Worker-size .s7-head',
					live: '[data-v7="s7-sec"][id$=":size"] [data-v7="s7-head"]',
					all: true,
				},
			],
		},
		{
			name: 'narrow',
			widths: [800],
			elements: [
				{ name: 's7-rail', draw: '.s7-rail' },
				{ name: 's7-things', draw: '.s7-things', without: TILE },
				{ name: 's7-t', draw: '.s7-t', all: true, without: TILE },
			],
		},
	],
}
