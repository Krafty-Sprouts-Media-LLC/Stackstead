// A restore's page (redesign/v10-refresh, #/restore/<app>), ready to apply: "What to
// put back" and "What Apply changes" (#1098, #1101). The live page is given a
// ready restore of Telema's PostgreSQL from the seed's storage, with its
// database and settings, so the rows the drawing shows are compared. The
// drawing's restore puts back the parts' data; the live one puts back the
// parts that were chosen, with "Its settings" saying what would change.
import { opens } from './opened.mjs'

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
		address: 'restore-telema.example.com',
		username: 'restore',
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
// database with its settings): only the parts' names, and what each row says they become, are the
// restore's own. The first row (a database in both) and the labels are compared word by word.
const NAME = 'the part’s name'
const VALUE = 'the restore’s own parts, by name'
const BACKUP =
	'the live page says “the backup’s”: a restore can come from any point, not only last night’s, so “last night’s” would be wrong for most'
const DOWN =
	'the server does not know how long Apply keeps the parts down (a deploy of each, with its own health check), so the live page says how it is done, not for how long'

/** #1101: the last line of every part shows whole, under nothing else. */
async function wholeLines(page) {
	const covered = await page.evaluate(() =>
		[...document.querySelectorAll('[data-match="todo"] p, [data-match="todo"] li')]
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
	{ name: 'h1', draw: '.h1', data: NAME },
	{ name: 'lead', draw: '.lead', data: BACKUP },
	{ name: 'steps', draw: '.restore82' },
	{ name: 'step', draw: '.restore82 .complete82' },
	{ name: 'step-now', draw: '.restore82 .now82' },
	{ name: 'restore-main', draw: '.cols > div', data: VALUE },
	{ name: 'restore-side', draw: '.side-col', data: VALUE },
	{ name: 'side-label', draw: '.side-col .lbl' },
	{ name: 'line', draw: '.lines .line', data: VALUE },
	{
		name: 'todo',
		draw: '.todo:first-child',
		live: '[data-match="todo"]:first-child',
		without: { draw: '.tt', live: '[data-match="todo-title"]' },
	},
	{ name: 'tick', draw: '.todo .tick', live: '[data-match="tick"]' },
	{ name: 'todo-title', draw: '.todo .tt', live: '[data-match="todo-title"]', data: NAME },
	{ name: 'put-back h2', draw: '.sec:has(.todo) > .h2', live: '[data-match="put-back"] h2' },
	{ name: 'apply-changes h2', draw: '.sec:has(.kv) > .h2', live: '[data-match="apply-changes"] h2' },
	{ name: 'kv', draw: '.kv', live: '[data-match="kv"]', all: true, data: VALUE },
	...[1, 2, 3, 4].map((n) => ({
		name: `kv-label ${n}`,
		draw: `.kv:nth-child(${n}) > span:first-child`,
		live: `[data-match="kv"]:nth-child(${n}) > dt`,
	})),
]

const deliberate = {
	'tick transition-duration': 'the live tick is not pressed: the parts are chosen when the restore starts',
	'todo @text': BACKUP,
	'todo-sub @text': BACKUP,
	'kv-label 3 @text': DOWN,
}

const page = (settings) => ({
	routes: routesWith(settings),
	prepareLive: async (p) => {
		await p.waitForSelector('[data-match="put-back"]')
		await wholeLines(p)
	},
	prepareDraw: async (p) => {
		await p.waitForTimeout(6500)
		await p.waitForSelector('.todo')
	},
	elements,
	deliberate,
})

export const restore7 = {
	name: 'restore',
	drawing: 'v10-refresh',
	draw: '#/restore/telema',
	live: '/backups/restores/r-ready',
	// The backup's settings differ from today's in two places.
	...page(CHANGED),
	states: [
		opens('dialog', 'discard', {
			draw: 'button:has-text("Discard")',
			live: 'button:has-text("Discard")',
			words: 'the live question names what is discarded',
		}),

		{ name: 'same settings', ...page([]) },
		{ name: 'settings not read', ...page(null) },
	],
}
