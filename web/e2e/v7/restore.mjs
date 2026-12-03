// A restore's page (redesign/v7/views/restore.js), ready to apply: "What to
// put back" and "What Apply changes" (#1098, #1101). The live page is given a
// ready restore of Telema's PostgreSQL from the seed's storage, with its
// database and settings, so the rows the drawing shows are compared. The
// drawing's restore puts back the parts' data; the live one puts back the
// parts that were chosen, with "Its settings" saying what would change.

/** A ready restore of Telema's database and settings, under the seed's own ids. */
function readyRestore(pg, storage, settings) {
	const t = new Date(Date.now() - 18 * 3600e3).toISOString()
	return {
		id: 'r-ready',
		serviceId: pg,
		storageId: storage,
		pointAt: t,
		parts: ['database', 'settings'],
		state: 'ready',
		copies: { [pg]: 'copy-pg' },
		checks: [{ name: 'pg restored without errors', ok: true, detail: '42 tables, 18,204 rows.' }],
		address: '',
		username: '',
		error: '',
		createdAt: t,
		updatedAt: t,
		members: ['pg'],
		alsoAffected: [],
		deploys: [],
		point: 'backup',
		settings,
	}
}

const CHANGED = [
	{ kind: 'settings', target: 'memoryBytes', change: 'changed', before: '536870912', after: '402653184' },
	{ kind: 'settings', target: 'database.version', change: 'changed', before: '18', after: '17' },
]

const routesWith = (settings) => async (page) => {
	await page.goto(`${process.env.LIVE ?? 'http://localhost:5173'}/signin`)
	const ws = await page.evaluate(() =>
		fetch('/api/v1/me')
			.then((r) => r.json())
			.then((m) => m.workspaces?.[0]?.id ?? m.workspaceId),
	)
	const projects = await page.evaluate(
		(w) => fetch(`/api/v1/workspaces/${w}/projects`).then((r) => r.json()),
		ws,
	)
	const st = await page.evaluate(
		(w) => fetch(`/api/v1/workspaces/${w}/backups/storages`).then((r) => r.json()),
		ws,
	)
	// Telema's PostgreSQL: the first part named pg under the project named Telema.
	const find = (o, inTelema) => {
		if (Array.isArray(o)) return o.map((x) => find(x, inTelema)).find(Boolean)
		if (!o || typeof o !== 'object') return undefined
		if (inTelema && o.name === 'pg' && typeof o.id === 'string') return o.id
		const here = inTelema || o.name === 'Telema'
		return Object.values(o)
			.map((v) => find(v, here))
			.find(Boolean)
	}
	const pg = find(projects, false)
	const storage = (st.storages ?? st)[0]?.id
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/backups\/restores\/r-ready$/, (r) =>
		r.fulfill({ json: readyRestore(pg, storage, settings) }),
	)
}

// The parts differ (the drawing puts back Telema's PostgreSQL and Redis, the seed's restore one
// database with its settings), so each row's words are the restore's own.
const PARTS = 'the restore’s own parts, each said in its own words'
const KV = 'the restore’s own parts and point'

/** #1101: the last line of every part shows whole, under nothing else. */
async function wholeLines(page) {
	const covered = await page.evaluate(() =>
		[...document.querySelectorAll('[data-v7="todo"] p, [data-v7="todo"] li')]
			.filter((el) => {
				const r = el.getBoundingClientRect()
				const at = document.elementFromPoint(r.left + 2, r.bottom - 2)
				return at && !el.contains(at) && !at.contains(el)
			})
			.map((el) => el.textContent),
	)
	if (covered.length) throw new Error(`lines under something else: ${covered.join(' | ')}`)
}

const elements = [
	{
		name: 'put-back',
		draw: '.sec:has(.todo)',
		live: '[data-v7="put-back"]',
		hide: { draw: ':scope > *', live: ':scope > *' },
	},
	{ name: 'put-back h2', draw: '.sec:has(.todo) > .h2', live: '[data-v7="put-back"] h2' },
	{ name: 'todo', draw: '.todo', live: '[data-v7="todo"]', all: true, data: PARTS },
	{ name: 'tick', draw: '.todo .tick', live: '[data-v7="tick"]' },
	{ name: 'todo-title', draw: '.todo .tt', live: '[data-v7="todo-title"]', data: PARTS },
	{ name: 'todo-sub', draw: '.todo .small', live: '[data-v7="todo-sub"]', data: PARTS },
	{ name: 'apply-changes h2', draw: '.sec:has(.kv) > .h2', live: '[data-v7="apply-changes"] h2' },
	{ name: 'kv', draw: '.kv', live: '[data-v7="kv"]', all: true, data: KV },
]

const page = (settings) => ({
	routes: routesWith(settings),
	prepareLive: async (p) => {
		await p.waitForSelector('[data-v7="put-back"]')
		await wholeLines(p)
	},
	prepareDraw: async (p) => {
		await p.waitForTimeout(6500)
		await p.waitForSelector('.todo')
	},
	elements,
})

export const restore7 = {
	name: 'restore',
	draw: '#/restore/telema',
	live: '/backups/restores/r-ready',
	// The backup's settings differ from today's in two places.
	...page(CHANGED),
	states: [
		{ name: 'same settings', ...page([]) },
		{ name: 'settings not read', ...page(null) },
	],
}
