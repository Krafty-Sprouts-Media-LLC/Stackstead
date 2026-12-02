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

const entries = () =>
	ENV.map(([name, o], i) => ({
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
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/environments\/[^/]+\/variables$/, (r) =>
		r.request().method() === 'GET' ? r.fulfill({ json: withIds({ variables: entries() }) }) : r.continue(),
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

export const variables7 = {
	name: 'variables',
	draw: '#/app/telema/variables',
	live: '/apps/telema/variables',
	now: NOW,
	routes,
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
				{ name: 'v7-env-note', draw: '.v7v > .small' },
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
