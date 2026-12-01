// An app's Metrics (redesign/v7/views/metrics7.js, .m7-* in redesign/v7/app.css).
// The drawing's numbers wander at random each time it opens, so the live page
// is given steady numbers of the same shape (Telema's four parts, a web part on
// the web, Worker failing); the boxes that show a number are marked as data,
// their words beside the numbers, sizes, colours and order are compared.
import { DEPLOYS, NAMES, NOW } from './deploys-data.mjs'

const NUMBERS = 'the drawing draws random numbers each time it opens; the live page shows steady ones'

/** A steady series of n points around base. */
const wave = (n, base, spread) => Array.from({ length: n }, (_, i) => base + spread * Math.sin(i / 3))

function metrics(name, range) {
	const n = 60
	const step = range === '7d' ? 6300 : range === '24h' ? 900 : 60
	const end = NOW().getTime()
	const times = Array.from({ length: n }, (_, i) => new Date(end - (n - 1 - i) * step * 1000).toISOString())
	const mb = 1024 * 1024
	const limit = { web: 512, worker: 512, pg: 512, redis: 128 }[name] * mb
	const mem = { web: 410, worker: 506, pg: 220, redis: 48 }[name] * mb
	const cpu = { web: 7, worker: 11, pg: 3, redis: 1 }[name]
	const out = {
		range,
		stepSeconds: step,
		times,
		cpu: { avg: wave(n, cpu, cpu * 0.15), peak: wave(n, cpu * 1.3, cpu * 0.2) },
		mem: { avg: wave(n, mem, mem * 0.03), peak: wave(n, mem, mem * 0.03) },
		memLimitBytes: limit,
		deaths:
			name === 'worker'
				? [0, 1, 2].map((i) => ({ at: new Date(end - (i + 1) * 600_000).toISOString(), exitCode: 137 }))
				: [],
	}
	if (name === 'web') {
		const req = wave(n, 6.1 * (step / 1), 6.1 * step * 0.15)
		Object.assign(out, {
			requests: { sum: req, before: wave(n, 5.8 * step, 5.8 * step * 0.15) },
			r5xx: { sum: req.map((r) => r * 0.01) },
			r4xx: { sum: req.map(() => 0) },
			p50Ms: { avg: wave(n, 64, 7) },
			p95Ms: { avg: wave(n, 255, 30), peak: wave(n, 300, 30) },
		})
	}
	return out
}

/** Serves steady numbers under the seed's own part ids, with the drawing's part names. */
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
			// Worker is failing in the drawing: it stops on its memory.
			if (inside && o.name === 'Worker' && typeof o.status === 'string') o.status = 'crashed'
			for (const v of Object.values(o)) walk(v, inside)
		}
		walk(body, false)
		return body
	}
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/(projects|services)(\/|\?|$)/, async (r) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		const ct = res.headers()['content-type'] ?? ''
		if (!ct.includes('json')) return r.fulfill({ response: res })
		r.fulfill({ response: res, json: rename(await res.json()) })
	})
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/([^/]+)\/metrics/, (r) => {
		const u = new URL(r.request().url())
		const id = u.pathname.match(/services\/([^/]+)\/metrics/)[1]
		const name = Object.entries(ids).find(([, v]) => v === id)?.[0] ?? 'web'
		r.fulfill({ json: metrics(name, u.searchParams.get('range') ?? '1h') })
	})
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/environments\/[^/]+\/deploys/, (r) =>
		// The drawing's Live is its last two minutes, with no deploy in them; the live page's Live is
		// the last hour, so the deploys of that hour are left out to show the same.
		r.fulfill({
			json: {
				deploys: DEPLOYS.filter((d) => Date.parse(d.startedAt ?? d.createdAt) < NOW().getTime() - 3_600_000),
			},
		}),
	)
}

const ROW = '.m7-row'
const cards = [
	{ name: 'm7-cards', draw: '.m7-cards', data: NUMBERS },
	{ name: 'm7-card', draw: '.m7-card:not(.is-bad)', data: NUMBERS },
	{ name: 'm7-card-h', draw: '.m7-card:not(.is-bad) header', data: NUMBERS },
	{ name: 'm7-k', draw: '.m7-card .k' },
	{ name: 'm7-v', draw: '.m7-card:not(.is-bad) .v', data: NUMBERS },
	{ name: 'm7-plot', draw: '.m7-card:not(.is-bad) .m7-plot', data: NUMBERS },
	{ name: 'chart', draw: '.m7-card:not(.is-bad) .chart', data: NUMBERS },
	{ name: 'axis', draw: '.m7-card .chart .axis', data: 'Live is the last hour on the live page' },
	{ name: 'm7-legend', draw: '.m7-legend' },
]

export const metrics7 = {
	name: 'metrics',
	draw: '#/app/telema/metrics',
	live: '/apps/telema/metrics',
	now: NOW,
	routes,
	elements: [
		{ name: 'm7', draw: '.m7', place: true, data: NUMBERS },
		{ name: 'm7-bar', draw: '.m7-bar' },
		{ name: 'seg', draw: '.m7-bar .seg' },
		{ name: 'btn-ask', draw: '.m7-bar .btn.ai' },
		{ name: 'm7-hint', draw: '.m7-bar > .small' },
		{ name: 'm7-sec', draw: '.m7-sec', data: NUMBERS },
		{ name: 'h2', draw: '.m7-sec .h2' },
		...cards,
		{ name: 'm7-sec2', draw: '.m7-sec:last-child', data: NUMBERS },
		{ name: 'more-link', draw: '.m7-sec .more-link' },
		{ name: 'm7-table', draw: '.m7-table', data: NUMBERS },
		{ name: 'm7-head', draw: '.m7-head' },
		{ name: 'm7-row', draw: ROW, data: NUMBERS },
		{
			name: 'm7-part',
			draw: `${ROW} .m7-part`,
			data: 'a part says what it does; the drawing says its framework, which the server does not know',
		},
		{ name: 'm7-nm', draw: `${ROW} .m7-part .nm` },
		{
			name: 'm7-tech',
			draw: `${ROW} .m7-part .tech`,
			data: 'a part says what it does; the drawing says its framework, which the server does not know',
		},
		{ name: 'm7-m', draw: `${ROW} .m7-m`, data: NUMBERS },
		{ name: 'm7-rs', draw: `${ROW} .m7-rs`, data: NUMBERS },
		{
			name: 'm7-note',
			draw: '.m7-sec:last-child > .small',
			data: 'how long numbers are kept is said as the server keeps them (7 days a minute, 30 days an hour)',
		},
	],
	states: [
		{
			name: 'against',
			prepareDraw: async (p) => {
				await p.click('.m7-bar .seg button:nth-child(2)')
				await p.click('.m7-bar .seg.sm button:nth-child(2)')
			},
			prepareLive: async (p) => {
				await p.getByRole('radio', { name: '24 hours' }).click()
				await p.getByRole('radio', { name: 'Against yesterday' }).click()
			},
			elements: [
				{ name: 'seg', draw: '.m7-bar .seg.sm', live: '[data-v7="m7-bar"] > [data-v7="seg"]:nth-of-type(2)' },
				...cards.filter((c) => c.name !== 'axis'),
			],
		},
		{
			name: 'narrow',
			widths: [1024],
			elements: [
				{ name: 'm7-cards', draw: '.m7-cards', data: NUMBERS },
				{ name: 'm7-card', draw: '.m7-card:not(.is-bad)', data: NUMBERS },
				{ name: 'm7-table', draw: '.m7-table', data: NUMBERS },
				{ name: 'm7-row', draw: ROW, data: NUMBERS },
				{ name: 'm7-part', draw: `${ROW} .m7-part`, data: NUMBERS },
				{ name: 'm7-m', draw: `${ROW} .m7-m`, data: NUMBERS },
			],
		},
		{
			name: '24h',
			prepareDraw: (p) => p.click('.m7-bar .seg button:nth-child(2)'),
			prepareLive: (p) => p.getByRole('radio', { name: '24 hours' }).click(),
			elements: [
				{ name: 'm7-bar', draw: '.m7-bar' },
				{ name: 'seg', draw: '.m7-bar .seg:not(.sm)' },
				...cards.filter((c) => c.name !== 'axis'),
				{ name: 'm7-marks', draw: '.m7-card:not(.is-bad) .m7-marks', data: NUMBERS },
			],
		},
	],
}
