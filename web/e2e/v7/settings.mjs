// An app's Settings (redesign/v7/views/settings7.js tabSettings7, .s7-* in
// redesign/v7/app.css): one rail with the app and its parts and the groups of
// the open one, every group on one page, each a heading and a line on the left
// and its rows on a card on the right.
//
// Compared piece by piece (owner's review of #1250): the rail's find box,
// "Only what I changed" and its switch, the things and groups; each group's
// heading words and its card's frame; then every line the drawing and the page
// share, its name on its own and its value on its own. Only a value that is the
// seed's own data is waived, by name. A drawn line that is not built, and a
// built line the drawing does not have, are named in NOT_BUILT and EXTRA.

/** The drawing's names of Telema's parts, by the seed's. */
const NAMES = { web: 'Web', worker: 'Worker', pg: 'PostgreSQL 18', redis: 'Redis 8' }

/** The seed's Telema parts carry the drawing's names (web is Web, pg is PostgreSQL 18). */
const routesWith = (mutate) => async (p) => {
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
		if (mutate && named && (inside || ids.has(o.id))) mutate(o)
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

/**
 * One setting changed and waiting for the next deploy, as the drawing's after
 * its No downtime switch is pressed: Web (the part that sets the app's deploys)
 * runs one copy at a time. Only the answer is changed; nothing is saved.
 */
const changedZero = (o) => {
	if (o.name !== 'Web' || !o.settings) return
	o.liveSettings = { ...(o.liveSettings ?? o.settings), oneCopyAtATime: !o.settings.oneCopyAtATime }
}
/** The drawing's switch for the same line. */
const pressZero = (p) => p.click('#set-deploys-zero .sv .sw, #set-deploys-zero .sv button')

/** The app's tile on the rail: the drawing's says its framework (N), the live one the app's initials. */
const TILE = { draw: '.s7-t .mono-tile', live: '[data-v7="s7-t"] [data-v7="tile-xs"]' }
const TILE_WHY =
	'the drawing’s app tile shows its framework’s letter; Stackstead shows the app’s initials (no framework is known)'

/** The rows inside a card, compared on their own; the card is compared as its frame. */
const ROWS = { draw: '.s7-card > *', live: '[data-v7="s7-card"] > *' }

/** Words that are the seed's own data, not the drawing's sample: waived on the value only. */
const DATA = {
	pvOff: 'the seed has previews off; the drawing’s Telema has them on',
	copies: 'the seed has one copy (production); the drawing’s Telema has two',
	source: 'the seed runs a ready-made image; the drawing’s Telema builds from GitHub',
	plan: 'the seed’s plan is its own (Every night, 02:00 UTC, 14 daily)',
	incl: 'the seed’s kept parts are its own (pg, redis, by their seed names)',
	pitr: 'the seed has no backup yet, so going back to any second starts after tonight’s',
	nwhere:
		'the seed has no channel on, so the sentence says nobody hears; the drawing’s workspace has Telegram on',
	group:
		'the seed’s app is in no deploy group; the drawing’s Telema is in one (#1805). The panel it opens is drawn in redesign/v7/views/group7.js and is not compared by this page',
	memory: 'the seed’s Web has no limit; the drawing’s shows its use now',
	domains: 'the seed’s Web has no address yet',
	bk: 'the seed’s plan and its point-in-time window are its own',
	grace: 'the seed’s Web keeps the time it was given',
	parts:
		'a part says what it does, not its framework (the server does not know it), and the seed’s memory and state are its own',
}

/**
 * The lines each page shares with the drawing: [drawing group, drawing key, live group, live key, value waiver].
 * A value waiver names DATA; without one the value is compared word for word.
 */
const APP = [
	['general', 'name', 'general', 'appName'],
	['general', 'what', 'general', 'what'],
	['general', 'server', 'general', 'server'],
	['code', 'source', 'code', 'source', 'source'],
	['code', 'ci', 'code', 'ci'],
	['previews', 'copies', 'copies', 'copies', 'copies'],
	// The preview rules (#1306, #1423): built as lines of Copies & previews. The seed has previews off,
	// so only the switch shows here; the state 'previews on' compares the rest.
	['previews', 'pv.on', 'copies', 'pv.on', 'pvOff'],
	['deploys', 'release', 'deploys', 'release'],
	['deploys', 'group', 'deploys', 'group', 'group'],
	['deploys', 'zero', 'deploys', 'zero'],
	['backups', 'plan', 'backups', 'plan', 'plan'],
	['backups', 'incl', 'backups', 'incl', 'incl'],
	['backups', 'pitr', 'backups', 'pitr-', 'pitr'],
	['notify', 'nwhere', 'notify', 'nWhere', 'nwhere'],
	['notify', 'less', 'notify', 'nLess'],
	['danger', 'delete', 'danger', 'deleteApp'],
]
/** Where the built preview rules say it otherwise than the drawing (#1306, decision 0019). */
const PV_WHY = {
	reset:
		'the built switch has a default (off), so a rule turned on offers Reset to it; the drawing’s switch has no default',
	outside:
		'built as From outside: a pull request from a fork, a bot or someone outside the workspace waits, not only a fork (decision 0019)',
	secrets:
		'built as Secret values, Only those you let into previews: secrets marked In previews on Variables reach a preview (decision 0019)',
}
const PV_DELIBERATE = {
	'V pv copies.pv.on @text': PV_WHY.reset,
	'L pv copies.pv.forks @text': PV_WHY.outside,
	'L pv copies.pv.secrets @text': PV_WHY.secrets,
	'V pv copies.pv.secrets @text': PV_WHY.secrets,
}

/** The preview rules with previews on (the state 'previews on'), as the drawing's Telema has them. */
const PV = [
	['previews', 'pv.on', 'copies', 'pv.on'],
	['previews', 'pv.from', 'copies', 'pv.from', 'copies'],
	['previews', 'pv.end', 'copies', 'pv.end'],
	['previews', 'pv.lock', 'copies', 'pv.lock'],
	['previews', 'pv.max', 'copies', 'pv.max'],
	['previews', 'pv.forks', 'copies', 'pv.forks'],
	['previews', 'pv.secrets', 'copies', 'pv.secrets'],
]
const WEB = [
	['run', 'cmd', 'run', 'command'],
	['run', 'port', 'run', 'port'],
	['run', 'grace', 'run', 'grace', 'grace'],
	['health', 'wait', 'health', 'wait'],
	['size', 'mem', 'size', 'memory', 'memory'],
	['size', 'cpu', 'size', 'cpu'],
	['size', 'copies', 'size', 'copies'],
	['visitors', 'domains', 'visitors', 'domains', 'domains'],
	['danger', 'delete', 'danger', 'deletePart'],
]
const DB = [['backups', 'bk', 'backups', 'bk', 'bk']]

/** Drawn lines that are not built, so not drawn on the live page (what is not built is not drawn). */
export const NOT_BUILT = {
	app: {
		code: 'branch, where (Where it builds, built as a line of its own with Change), auto, checks, buildOn, cache: the seed runs an image, and these are a GitHub build’s',
		previews: 'pv.parts, pv.sleep: not built (a preview copies every part; it does not sleep)',
		deploys: 'snap, bad, kept, replace, hold: not built',
		notify: 'stg: not built (Production is production says which copy wakes people)',
		danger: 'protect, stop: not built',
	},
	web: {
		health: 'path (built as Health check, chosen from how it answers), later: not built',
		visitors: 'https, upload, timeout, cf, lock: not built for this part',
		danger: 'protect, stop: not built',
	},
	db: {
		engine: 'version and upgrade: built as Engine, Exact version, Major version and Pgvector',
		users: 'by, pw: not built; tunnel is built as Allow developers to connect',
		size: 'copies: a database has no copies (its group is Memory & CPU, #1034)',
		danger: 'the drawing has no delete line, a database goes with the app (Protect and Stop are built)',
	},
}
/** Built lines the drawing does not have. */
export const EXTRA = {
	app: 'code: image, tag, login (an image’s); backups: now, last-<part> (#1096, backups inside the app); notify: nAddLimit, nPeople, nProd',
	web: 'run: partName, user, schedule; health: check; size: shm, books, volumes; visitors: ports, private (a short value with its words as a note, #1808)',
	db: 'engine: engine, exact-version, version, pgvector; users: tunnel; size: Memory & CPU (#1034); danger: deletePart',
}

/** Every line both share: its name and ⓘ (value hidden), then its value on its own. */
const lines = (pairs, at = '') =>
	pairs.flatMap(([dg, dk, lg, lk, why, opt]) => {
		const name = `${at}${lg}.${lk.replace(/-$/, '')}`
		const draw = `#s7-${dg} #set-${dg}-${dk.replace(/\./g, '\\.')}`
		const live = lk.endsWith('-')
			? `#s7-${lg} [id^="set-${lk}"]`
			: `#s7-${lg} #set-${lk.replace(/\./g, '\\.')}`
		const may = opt ? { optional: opt } : {}
		return [
			{
				name: `L ${name}`,
				draw,
				live,
				hide: { draw: '.sv', live: ':scope > span:nth-child(2)' },
				without: { draw: '.sh', live: '[data-v7="s7-sh"]' },
				...may,
			},
			// Its second line, when it has one (where a value comes from, or the value itself).
			{
				name: `H ${name}`,
				draw: `${draw} .sh`,
				live: `${live} [data-v7="s7-sh"]`,
				optional: 'it has no second line',
				...(why ? { data: DATA[why] } : {}),
			},
			{
				name: `V ${name}`,
				draw: `${draw} .sv`,
				live: `${live} > span:nth-child(2)`,
				...(why ? { data: DATA[why] } : {}),
				...may,
			},
		]
	})

/** A group: the section and card as frames (their rows hidden), the heading's words and line. */
const group = (d, l = d, at = '') => [
	{
		name: `${at}sec-${l}`,
		draw: `#s7-${d}`,
		live: `#s7-${l}`,
		hide: ROWS,
		without: { draw: '.s7-head', live: '[data-v7="s7-head"]' },
	},
	{ name: `${at}card-${l}`, draw: `#s7-${d} .s7-card`, live: `#s7-${l} [data-v7="s7-card"]`, hide: ROWS },
	{ name: `${at}h2-${l}`, draw: `#s7-${d} .s7-head .h2`, live: `#s7-${l} [data-v7="s7-head"] h2` },
	{ name: `${at}says-${l}`, draw: `#s7-${d} .s7-head p`, live: `#s7-${l} [data-v7="s7-head"] p` },
]

/** The rail: the find box, Only what I changed and its switch, the things and the groups of the one open. */
const rail = (at = '', skip = '') => {
	const gone = skip ? { draw: `.s7-g[data-sec="${skip}"]` } : undefined
	return [
		{
			name: `${at}s7-rail`,
			draw: '.s7-rail',
			live: '[data-v7="s7-rail"]',
			hide: { draw: '.s7-things', live: '[data-v7="s7-things"]' },
		},
		{ name: `${at}find`, draw: '.s7-rail .searchbox', live: '[data-v7="s7-rail"] > :first-child' },
		{
			name: `${at}find-input`,
			draw: '#sfind',
			live: '[data-v7="s7-rail"] input[aria-label="Find a setting"]',
		},
		{ name: `${at}s7-only`, draw: '.s7-only', live: '[data-v7="s7-only"]' },
		{ name: `${at}s7-sw`, draw: '.s7-only .sw', live: '[data-v7="s7-sw"]' },
		{
			name: `${at}s7-things`,
			draw: '.s7-things',
			live: '[data-v7="s7-things"]',
			without: {
				draw: `.mono-tile, .s7-g[data-sec="previews"]`,
				live: `[data-v7="tile-xs"], [data-v7="s7-g"][data-sec="copies"]`,
			},
			hide: gone,
		},
		{ name: `${at}s7-t`, draw: '.s7-t', live: '[data-v7="s7-t"]', without: TILE, all: true },
		{
			name: `${at}s7-tile`,
			draw: TILE.draw,
			live: TILE.live,
			optional: 'the app’s tile shows only while The app is listed',
			data: TILE_WHY,
		},
		{ name: `${at}s7-cap`, draw: '.s7-cap', live: '[data-v7="s7-cap"]' },
		{
			name: `${at}s7-gs`,
			draw: '.s7-gs',
			live: '[data-v7="s7-gs"]',
			without: { draw: '.s7-g[data-sec="previews"]', live: '[data-v7="s7-g"][data-sec="copies"]' },
			hide: gone,
		},
		{
			name: `${at}s7-g`,
			draw: `.s7-g:not([data-sec="previews"])${skip ? `:not([data-sec="${skip}"])` : ''}`,
			live: '[data-v7="s7-g"]:not([data-sec="copies"])',
			all: true,
		},
	]
}
/** The heading over the groups: its title (with the part's icon and state) and its line. */
const top = (at = '', part = false) => [
	{
		name: `${at}s7-top`,
		draw: '.s7-top',
		live: '[data-v7="s7-top"]',
		without: { draw: '.s7-sub, .s7-title', live: '[data-v7="s7-sub"], [data-v7="s7-title"]' },
	},
	{
		name: `${at}s7-title`,
		draw: '.s7-title',
		live: '[data-v7="s7-title"]',
		without: { draw: '.state', live: '[data-v7="s7-title"] > span:last-child' },
	},
	...(part
		? [
				{
					name: `${at}s7-state`,
					draw: '.s7-title .state',
					live: '[data-v7="s7-title"] > span:last-child',
					data: 'the seed’s part has its own state',
				},
				// What the part is opens its line: the drawing says its framework, Stackstead what it does.
				{ name: `${at}s7-sub`, draw: '.s7-sub', live: '[data-v7="s7-sub"]', data: DATA.parts },
				{ name: `${at}s7-sub-link`, draw: '.s7-sub a', live: '[data-v7="s7-sub"] a' },
			]
		: [{ name: `${at}s7-sub`, draw: '.s7-sub', live: '[data-v7="s7-sub"]' }]),
]

// The Memory group of the Web part. A database's or cache's own Memory & CPU (#1034) matches "memory" too,
// is not drawn, and comes first on the seed; it is left out so the drawn Web group is the one compared.
const WEB_SIZE = '[data-v7="s7-sec"][id$=":size"]:not([aria-label*="Memory & CPU"])'

const COPIES =
	'previews for pull requests are not built, so the group keeps its first name, Copies, and its line says only copies (item 3 of the review)'
const PARTS_WHY = DATA.parts

export const settings7 = {
	name: 'settings',
	draw: '#/app/telema/settings',
	live: '/apps/telema/settings',
	routes: routesWith(),
	deliberate: {
		's7 @top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
		...PV_DELIBERATE,
		'h2-copies @text': COPIES,
		'says-copies @text': COPIES,
		'says-copies height': COPIES,
		'sec-copies height': COPIES,
		...Object.fromEntries(
			['', 'web ', 'db '].flatMap((x) => [
				[`${x}s7-tile color`, TILE_WHY],
				[`${x}s7-tile background-color`, TILE_WHY],
			]),
		),
		// A second line that is the seed's data, or that the seed has none of, sets the line's height.
		'L backups.plan height': DATA.plan,
		'L web size.memory height': DATA.memory,
		'L web visitors.domains height': DATA.domains,
		'L db backups.bk height': DATA.bk,
		'find L memory height': DATA.memory,
		// The built lines before them that the drawing has not (EXTRA) or that are not built (NOT_BUILT).
		'L web run.command border-top-width': EXTRA.web,
		'L web danger.deletePart border-top-width': NOT_BUILT.web.danger,
		'L web danger.deletePart border-top-color': NOT_BUILT.web.danger,
		// Protect from deletion and Stop every part are not built, so Delete is the card's first line.
		'L danger.deleteApp border-top-width': NOT_BUILT.app.danger,
		'L danger.deleteApp border-top-color': NOT_BUILT.app.danger,
		// On a wide screen a card is as tall as its heading, and Copies' heading says less.
		'card-copies height': COPIES,
		's7-g-copies @text': COPIES,
		'L copies.copies height': COPIES,
	},
	elements: [
		{
			name: 's7',
			draw: '.s7',
			live: '[data-v7="s7"]',
			place: true,
			hide: { draw: '.s7-main, .s7-rail', live: '[data-v7="s7-main"], [data-v7="s7-rail"]' },
		},
		...rail(),
		{ name: 's7-g-copies', draw: '.s7-g[data-sec="previews"]', live: '[data-v7="s7-g"][data-sec="copies"]' },
		{
			name: 's7-main',
			draw: '.s7-main',
			live: '[data-v7="s7-main"]',
			hide: { draw: '.s7-sec', live: '[data-v7="s7-sec"]' },
		},
		...top(),
		...group('general'),
		...group('code'),
		...group('previews', 'copies'),
		...group('deploys'),
		...group('backups'),
		...group('notify'),
		...group('parts'),
		...group('danger'),
		...lines(APP),
		// #1096's lines (Back up now, each kept part's last backup) are not in the drawing: each is
		// compared in the shape of the group's drawn line (Includes), its words left to its tests.
		...['now', 'last-'].map((k) => ({
			name: `NEW backups.${k.replace(/-$/, '')}`,
			// A line after the card's first, so it has the drawn line's border above it.
			draw: '#s7-backups #set-backups-incl',
			noOrder: true,
			live: k.endsWith('-') ? '#s7-backups [id^="set-last-"]' : '#s7-backups #set-now',
			data: 'a line #1096 adds, not in the drawing: its row is the drawn line’s, its words its own',
		})),
		// The parts: each one's icon and name; what it is and its memory and state are the seed's.
		{
			name: 's7-part',
			draw: '.s7-part',
			live: '[data-v7="s7-part"]',
			all: true,
			hide: {
				draw: '.sh, .sv',
				live: ':scope > span:first-child > span:last-child, :scope > span:last-child',
			},
		},
		{
			name: 's7-part-what',
			draw: '.s7-part .sh',
			live: '[data-v7="s7-part"] > span:first-child > span:last-child',
			all: true,
			data: PARTS_WHY,
		},
		{
			name: 's7-part-value',
			draw: '.s7-part .sv',
			live: '[data-v7="s7-part"] > span:last-child',
			all: true,
			data: PARTS_WHY,
		},
		{ name: 's7-add', draw: '.s7-add', live: '[data-v7="s7-add"]' },
	],
	states: [
		{
			// Previews on, as the drawing's Telema has them: every built rule shows. Only the answer is changed.
			name: 'previews on',
			routes: async (p) => {
				await routesWith()(p)
				await p.route(/\/api\/v1\/workspaces\/[^/]+\/projects\/[^/]+\/previews$/, async (r) => {
					if (r.request().method() !== 'GET') return r.continue()
					const res = await r.fetch()
					const body = await res.json()
					r.fulfill({
						response: res,
						json: {
							...body,
							on: true,
							password: true,
							hasPassword: true,
							maxOpen: 3,
							outside: 'ask',
							keepDays: 0,
						},
					})
				})
			},
			prepareLive: (p) => p.locator('#s7-copies').scrollIntoViewIfNeeded(),
			prepareDraw: (p) => p.locator('#s7-previews').scrollIntoViewIfNeeded(),
			elements: lines(PV, 'pv '),
		},
		{
			// A part that runs code, opened from the rail.
			name: 'web',
			prepareDraw: (p) => p.click('.s7-t[href$="/settings/web"]'),
			prepareLive: (p) => p.click('[data-v7="s7-t"][href*="part=Web"]'),
			elements: [
				...rail('web '),
				...top('web ', true),
				...['run', 'health', 'size', 'visitors', 'danger'].flatMap((g) => group(g, g, 'web ')),
				...lines(WEB, 'web '),
			],
		},
		{
			// A database, opened from the rail: its Memory & CPU group (#1034) is on the rail like the drawing's.
			name: 'database',
			prepareDraw: (p) => p.click('.s7-t[href$="/settings/pg"]'),
			prepareLive: (p) => p.click('[data-v7="s7-t"][href*="part=PostgreSQL"]'),
			elements: [
				...rail('db '),
				...top('db ', true),
				...['engine', 'users', 'backups', 'danger'].flatMap((g) => group(g, g, 'db ')),
				...lines(DB, 'db '),
				// #1096's moments under the Backups lines: each row in the shape of the drawn line
				// (Backed up), its words (when, size, storage, state) the seed's own.
				{
					name: 'db moment',
					draw: '#s7-backups #set-backups-bk',
					live: '#s7-backups [data-v7="moment"]',
					noOrder: true,
					data: 'a backup moment #1096 adds; its words are the seed’s backups',
				},
				{
					name: 'db moment-sub',
					draw: '#s7-backups #set-backups-bk .sh',
					live: '#s7-backups [data-v7="moment"] [data-v7="s7-sh"]',
					noOrder: true,
					optional: 'the seed has no backup yet',
					data: 'its size and storage are the seed’s',
				},
			],
		},
		{
			// One setting changed: its line has the dot and Reset, its group on the rail the dot,
			// The app the count, and Only what I changed the count too.
			name: 'changed',
			routes: routesWith(changedZero),
			prepareDraw: pressZero,
			// The drawing scrolls to the switch to press it, so its group is the one marked.
			prepareLive: (p) => p.locator('#s7-deploys #set-zero').scrollIntoViewIfNeeded(),
			elements: [
				{ name: 'chg s7-only', draw: '.s7-only', live: '[data-v7="s7-only"]' },
				{ name: 'chg s7-t', draw: '.s7-t', live: '[data-v7="s7-t"]', without: TILE, all: true },
				{
					name: 'chg s7-g-deploys',
					draw: '.s7-g[data-sec="deploys"]',
					live: '[data-v7="s7-g"][data-sec="deploys"]',
				},
				{
					name: 'chg dot',
					draw: '.s7-g[data-sec="deploys"] .chg',
					live: '[data-v7="s7-g"][data-sec="deploys"] [aria-label="changed"]',
				},
				...lines([['deploys', 'zero', 'deploys', 'zero']], 'chg '),
				{
					name: 'chg line-dot',
					draw: '#set-deploys-zero .chgdot',
					live: '#s7-deploys #set-zero [aria-label="Changed from the default"]',
				},
			],
		},
		{
			// Only what I changed: the one changed line, its group named for whose it is.
			name: 'only',
			routes: routesWith(changedZero),
			prepareDraw: async (p) => {
				await pressZero(p)
				await p.click('.s7-only')
			},
			prepareLive: (p) => p.click('[data-v7="s7-only"]'),
			elements: [
				{ name: 'only s7-only', draw: '.s7-only', live: '[data-v7="s7-only"]' },
				{ name: 'only s7-sw', draw: '.s7-only .sw', live: '[data-v7="s7-sw"]' },
				{ name: 'only s7-things', draw: '.s7-things', live: '[data-v7="s7-things"]', without: TILE },
				...top('only '),
				{ name: 'only sec', draw: '.s7-sec', live: '[data-v7="s7-sec"]', all: true, hide: ROWS },
				{
					name: 'only h2',
					draw: '.s7-sec .s7-head .h2',
					live: '[data-v7="s7-sec"] [data-v7="s7-head"] h2',
					all: true,
				},
				{
					name: 'only line',
					draw: '.s7-sec .sline',
					live: '[data-v7="s7-sec"] [data-line]',
					all: true,
					hide: { draw: '.sv', live: ':scope > span:nth-child(2)' },
				},
			],
		},
		{
			// Only what I changed with nothing changed: the one sentence.
			name: 'nothing-changed',
			prepareDraw: (p) => p.click('.s7-only'),
			prepareLive: (p) => p.click('[data-v7="s7-only"]'),
			elements: [
				...top('none '),
				{ name: 'none empty', draw: '.s7-main .empty', live: '[data-v7="s7-empty"]' },
			],
		},
		{
			// Find a setting that is nowhere: the sentence and Ask the assistant.
			name: 'no-match',
			prepareDraw: (p) => p.fill('#sfind', 'zzzz'),
			prepareLive: (p) => p.fill('input[aria-label="Find a setting"]', 'zzzz'),
			elements: [
				...top('nomatch '),
				{ name: 'nomatch empty', draw: '.s7-main .empty', live: '[data-v7="s7-empty"]' },
				{ name: 'nomatch ask', draw: '.s7-main .empty .link', live: '[data-v7="s7-empty"] button' },
			],
		},
		{
			// Find a setting: every thing's groups, each named for whose it is; the rail dims.
			name: 'find',
			prepareDraw: (p) => p.fill('#sfind', 'memory'),
			prepareLive: (p) => p.fill('input[aria-label="Find a setting"]', 'memory'),
			elements: [
				{ name: 'find s7-things', draw: '.s7-things', live: '[data-v7="s7-things"]', without: TILE },
				...top('find '),
				// Web's Memory, CPU & copies, named for it, and its Memory line.
				{ name: 'find sec', draw: '#s7-Web-size', live: WEB_SIZE, hide: ROWS },
				{ name: 'find h2', draw: '#s7-Web-size .h2', live: `${WEB_SIZE} h2` },
				{
					name: 'find L memory',
					draw: '#s7-Web-size #set-size-mem',
					live: `${WEB_SIZE} #set-memory`,
					hide: { draw: '.sv', live: ':scope > span:nth-child(2)' },
					without: { draw: '.sh', live: '[data-v7="s7-sh"]' },
				},
			],
		},
		{
			name: 'narrow',
			widths: [800],
			elements: [
				{
					name: 'narrow s7-rail',
					draw: '.s7-rail',
					live: '[data-v7="s7-rail"]',
					hide: { draw: '.s7-things', live: '[data-v7="s7-things"]' },
				},
				{ name: 'narrow find', draw: '.s7-rail .searchbox', live: '[data-v7="s7-rail"] > :first-child' },
				{ name: 'narrow s7-only', draw: '.s7-only', live: '[data-v7="s7-only"]' },
				{ name: 'narrow s7-things', draw: '.s7-things', live: '[data-v7="s7-things"]', without: TILE },
				{ name: 'narrow s7-t', draw: '.s7-t', live: '[data-v7="s7-t"]', all: true, without: TILE },
			],
		},
	],
}
