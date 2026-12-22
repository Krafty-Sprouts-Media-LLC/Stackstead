// An app's Variables, version b (redesign/v7/views/vars7.js tabVars7b, .v7-* in
// redesign/v7/app.css). The live page is given the drawing's own variables
// (Telema's, from vars2.js v2List), under the seed's part ids, so every word,
// row and button is compared.
import { NAMES, NOW } from './deploys-data.mjs'

/** The drawing's variables, as GET .../environments/{id}/variables sends them. */
const ENV = [
	['GOOGLE_CLIENT_ID', { set: false }],
	['GOOGLE_CLIENT_SECRET', { set: false, secret: true }],
	['BETTER_AUTH_SECRET', { secret: true }],
	['BETTER_AUTH_URL', { value: 'https://telema.kraftysprouts.app' }],
	['S3_ENDPOINT', { value: 'https://4f1a….r2.cloudflarestorage.com' }],
	['S3_BUCKET', { value: 'telema-files', pending: 'changed' }],
	['S3_ACCESS_KEY_ID', { secret: true }],
	['S3_SECRET_ACCESS_KEY', { secret: true }],
	['LOG_LEVEL', { value: 'info' }],
	['LOG_LEVEL', { value: 'debug', part: 'worker' }],
	['TELEMA_PROCESS', { value: 'worker', part: 'worker' }],
	['S3_REGION', { value: 'auto', fromExample: true }],
	['ZEPTOMAIL_SMTP_PORT', { value: '587', fromExample: true }],
	['ZEPTOMAIL_FROM_NAME', { value: 'Telema', fromExample: true }],
]

/** Values saved on the live page during a state, by name (the drawing keeps its own). */
let saved = {}

const entries = () =>
	ENV.map(([name, o0], i) => ({
		name,
		o: saved[name] && !o0.part ? { ...o0, value: saved[name], pending: 'changed' } : o0,
		i,
	})).map(({ name, o, i }) => ({
		id: `var-${i}`,
		name,
		serviceId: o.part ? `draw-${o.part}` : null,
		scope: o.part ? 'part' : 'all',
		secret: !!o.secret,
		set: o.set ?? true,
		...(o.secret ? {} : { value: o.value ?? '' }),
		...(o.fromExample ? { fromExample: true } : {}),
		...(o.pending ? { pending: o.pending } : {}),
		version: 1,
	}))

/** What Stackstead sets each part that runs code (read only). */
const AUTO = (part) => [
	{ name: 'DATABASE_URL', source: 'automatic', secret: true },
	{ name: 'REDIS_URL', source: 'automatic', secret: true },
	{ name: 'PUBLIC_URL', source: 'automatic', value: 'https://telema.kraftysprouts.app' },
	...(part === 'web' ? [{ name: 'PORT', source: 'automatic', value: '3000' }] : []),
	{ name: 'STACKSTEAD_APP', source: 'automatic', value: 'telema' },
]

async function routes(p) {
	saved = {}
	const ids = {}
	const rename = (body) => {
		const walk = (o, telema) => {
			if (Array.isArray(o)) {
				for (const x of o) walk(x, telema)
				return
			}
			if (!o || typeof o !== 'object') return
			const inside = telema || o.slug === 'telema'
			const named = typeof o.name === 'string' && NAMES[o.name] && typeof o.id === 'string'
			if (named && typeof o.kind === 'string' && inside) ids[o.name] = o.id
			if (named && (inside || Object.values(ids).includes(o.id))) o.name = NAMES[o.name]
			for (const v of Object.values(o)) walk(v, inside)
		}
		walk(body, false)
		return body
	}
	const withIds = (body) => {
		let s = JSON.stringify(body)
		for (const [k, id] of Object.entries(ids)) s = s.replaceAll(`"draw-${k}"`, JSON.stringify(id))
		return JSON.parse(s)
	}
	const partOf = (id) => Object.entries(ids).find(([, v]) => v === id)?.[0]
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/(projects|services)(\/|\?|$)/, async (r) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		const ct = res.headers()['content-type'] ?? ''
		if (!ct.includes('json')) return r.fulfill({ response: res })
		r.fulfill({ response: res, json: rename(await res.json()) })
	})
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/environments\/[^/]+\/variables$/, (r) => {
		if (r.request().method() === 'GET') return r.fulfill({ json: withIds({ variables: entries() }) })
		const b = r.request().postDataJSON()
		saved[b.name] = b.value
		// A ${NAME} reference is filled in at deploy (#1197).
		return r.fulfill({ json: /\$\{/.test(b.value) ? { expand: true } : {} })
	})
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/variables\/var-2\/reveal$/, (r) =>
		r.fulfill({ json: { value: 'k2Jx9…' } }),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/environments\/[^/]+\/staged$/, (r) =>
		r.fulfill({
			json: {
				changes: [
					{
						id: 'var-5',
						kind: 'variable',
						serviceId: null,
						target: 'S3_BUCKET',
						change: 'changed',
						before: 'telema-local',
						after: 'telema-files',
					},
					// A value saved in a state waits for the next deploy, as the server stages it.
					...Object.entries(saved).map(([name, after]) => {
						const i = ENV.findIndex(([n, o]) => n === name && !o.part)
						return {
							id: `var-${i}`,
							kind: 'variable',
							serviceId: null,
							target: name,
							change: 'changed',
							before: ENV[i][1].value,
							after,
						}
					}),
				],
			},
		}),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/([^/]+)\/variables$/, (r) => {
		const id = r
			.request()
			.url()
			.match(/services\/([^/]+)\/variables/)[1]
		r.fulfill({ json: { variables: AUTO(partOf(id)) } })
	})
}

const ROW = '.v7-row'
/**
 * Left out of every comparison, each for its own reason (the owner's rule: what is not built is
 * not drawn):
 * - the drawing's Show on Stackstead's own secrets: the server cannot reveal them;
 * - the Mail switches under the table: built in Phase 10, after the drawing;
 * - when a part takes a changed address (PUBLIC_URL: "Worker takes a changed address at its next
 *   deploy", #1221), which the drawing does not say.
 */
const HIDE = {
	draw: '.v7-a:has(.v7-lock) [data-act="v2Show"]',
	live: '[data-v7="v7-mail"], [data-v7="v7-note-later"]',
}

/** The row of a variable, by its name. */
const row = (name) => `${ROW}:has([data-a="telema|${name}|all"])`
/** Its live twin. */
const liveRow = (name) => `[data-v7="v7-row"][data-name="${name}"]`

const REMOVE_IN_CHANGE =
	'Remove is inside Change, as the owner ruled (the drawing has no trash on a row), so the edit box has one more button'

export const variables7 = {
	name: 'variables',
	draw: '#/app/telema/variables',
	live: '/apps/telema/variables',
	now: NOW,
	routes,
	// The drawing's sample notes (why a variable is there) are taken out of its data: the server
	// keeps none, so a row says only what the server knows (where it comes from, its own value).
	prepareDraw: (p) =>
		p.evaluate(() => {
			for (const x of v2List(appOf('telema'))) delete x.note
			render()
		}),
	deliberate: {
		'v7v @top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
		'v7-edit @text': REMOVE_IN_CHANGE,
		'v7-edit min-height':
			'the drawing puts the edit box straight in the row grid (min-height auto); the live box sits in a cell of the same size, so the computed value reads 0px',
	},
	elements: [
		{ name: 'v7v', draw: '.v7v', place: true },
		{ name: 'v7-bar', draw: '.v7-bar' },
		{ name: 'v7-find', draw: '.v7-find' },
		{ name: 'v7-say', draw: '.v7-say' },
		{ name: 'v7v-main', draw: '.v7v-main' },
		{ name: 'v7-needs', draw: '.v7-needs' },
		{ name: 'v7-need', draw: '.v7-need', all: true },
		{ name: 'v7-table', draw: '.v7-table' },
		{ name: 'v7-head', draw: '.v7-head' },
		{ name: 'v7-addrow', draw: '.v7-addrow' },
		{ name: 'v7-group', draw: '.v7-group', all: true },
		{ name: 'v7-row', draw: ROW, all: true },
		{ name: 'v7-n', draw: `${ROW} .v7-n`, all: true },
		{ name: 'v7-nm', draw: `${ROW} .v7-n .nm`, all: true },
		{ name: 'v7-v', draw: `${ROW} .v7-v`, all: true },
		{ name: 'v7-w', draw: `${ROW} .v7-w`, all: true },
		{ name: 'v7-a', draw: `${ROW} .v7-a`, all: true },
	],
	states: [
		{
			name: 'env',
			prepareDraw: (p) => p.click('.v7-bar .seg.sm button:nth-child(2)'),
			prepareLive: (p) => p.getByRole('radio', { name: '.env file' }).click(),
			elements: [
				{ name: 'v7-bar', draw: '.v7-bar' },
				{ name: 'v7-env', draw: '.v7-env' },
				{ name: 'v7-env-h', draw: '.v7-env-h' },
				{ name: 'v7-ed', draw: '.v7-ed' },
				{ name: 'v7-env-f', draw: '.v7-env-f' },
				{ name: 'v7-env-note', draw: '.v7v > .v7-env + p.small' },
			],
		},
		{
			name: 'worker',
			prepareDraw: (p) => p.click('.v7-bar .seg:not(.sm) button:has-text("Worker")'),
			prepareLive: (p) => p.getByRole('radio', { name: 'Worker' }).click(),
			elements: [
				{ name: 'v7-say', draw: '.v7-say' },
				{ name: 'v7-group', draw: '.v7-group', all: true },
				{ name: 'v7-row', draw: ROW, all: true },
			],
		},
		{
			// A secret shown: its value in the row, and Hide (the reveal is recorded in Activity).
			name: 'revealed',
			prepareDraw: (p) => p.click(`${row('BETTER_AUTH_SECRET')} [data-act="v2Show"]`),
			prepareLive: async (p) => {
				await p.getByRole('button', { name: 'Show BETTER_AUTH_SECRET' }).click()
				await p.waitForTimeout(500)
			},
			elements: [
				{
					name: 'v7-row',
					draw: row('BETTER_AUTH_SECRET'),
					live: liveRow('BETTER_AUTH_SECRET'),
				},
			],
		},
		{
			// The Add row filled in, before Add.
			name: 'adding',
			prepareDraw: async (p) => {
				await p.fill('#v2-k', 'SENTRY_DSN')
				await p.fill('#v2-v', 'https://abc@sentry.io/1')
			},
			prepareLive: async (p) => {
				await p.getByRole('textbox', { name: 'Name' }).fill('SENTRY_DSN')
				await p.getByRole('textbox', { name: 'Value', exact: true }).fill('https://abc@sentry.io/1')
			},
			elements: [{ name: 'v7-addrow', draw: '.v7-addrow' }],
		},
		{
			// A row being changed: its box, Save and Cancel.
			name: 'editing',
			prepareDraw: (p) => p.click(`${row('BETTER_AUTH_URL')} [data-act="v2Edit"]`),
			prepareLive: (p) => p.getByRole('button', { name: 'Change BETTER_AUTH_URL' }).click(),
			elements: [{ name: 'v7-edit', draw: '.v7-edit' }],
		},
		{
			// A value with a ${NAME} reference, saved: the row shows it as typed (filled in at deploy).
			name: 'reference',
			prepareDraw: async (p) => {
				await p.click(`${row('S3_ENDPOINT')} [data-act="v2Edit"]`)
				await p.fill('#v2edit', '${BETTER_AUTH_URL}/files')
				await p.click('[data-act="v2Save"]')
			},
			prepareLive: async (p) => {
				await p.getByRole('button', { name: 'Change S3_ENDPOINT' }).click()
				await p.getByRole('textbox', { name: 'New value for S3_ENDPOINT' }).fill('${BETTER_AUTH_URL}/files')
				await p.getByRole('button', { name: 'Save' }).click()
				await p.waitForTimeout(800)
			},
			elements: [{ name: 'v7-row', draw: row('S3_ENDPOINT'), live: liveRow('S3_ENDPOINT') }],
		},
		{
			// A value that points at localhost: the row's warning line.
			name: 'localhost',
			prepareDraw: async (p) => {
				await p.click(`${row('S3_ENDPOINT')} [data-act="v2Edit"]`)
				await p.fill('#v2edit', 'http://localhost:9000')
				await p.click('[data-act="v2Save"]')
			},
			prepareLive: async (p) => {
				await p.getByRole('button', { name: 'Change S3_ENDPOINT' }).click()
				await p.getByRole('textbox', { name: 'New value for S3_ENDPOINT' }).fill('http://localhost:9000')
				await p.getByRole('button', { name: 'Save' }).click()
				await p.waitForTimeout(800)
			},
			elements: [
				{ name: 'v7-row', draw: row('S3_ENDPOINT'), live: liveRow('S3_ENDPOINT') },
				{ name: 'v7-warn', draw: `${row('S3_ENDPOINT')} .v7-warn` },
			],
		},
		{
			// Find with no match.
			name: 'empty',
			prepareDraw: (p) => p.fill('.v7-find input', 'NOTHING_LIKE_THIS'),
			prepareLive: (p) => p.getByRole('textbox', { name: 'Find a variable' }).fill('NOTHING_LIKE_THIS'),
			elements: [
				{ name: 'v7-table', draw: '.v7-table' },
				{ name: 'v7-empty', draw: '.v7-table .empty' },
			],
		},
		{
			name: 'narrow',
			widths: [800],
			elements: [
				{ name: 'v7-table', draw: '.v7-table' },
				{ name: 'v7-addrow', draw: '.v7-addrow' },
				{ name: 'v7-row', draw: ROW, all: true },
				{ name: 'v7-need', draw: '.v7-need', all: true },
			],
		},
	],
}

for (const el of [...variables7.elements, ...variables7.states.flatMap((s) => s.elements)]) el.hide = HIDE
