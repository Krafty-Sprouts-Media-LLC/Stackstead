// An app's Metrics (redesign/v7/views/metrics7.js, .m7-* in redesign/v7/app.css).
// The drawing's numbers wander at random each time it opens, so the live page
// is given steady numbers of the same shape (Telema's four parts, a web part on
// the web, Worker failing, Failed over 1%, one spike that went back). Only the
// digits are waived (`numbers`): the words, icons, sizes, colours and order of
// every box are compared, in Live, 24 hours, 7 days and Against yesterday.
import { NAMES, NOW } from './deploys-data.mjs'
import { DEPLOYS } from './metrics-deploys.mjs'

const NUMBERS = 'the drawing draws random numbers each time it opens; the live page shows steady ones'

/** A steady series of n points around base. */
const wave = (n, base, spread) => Array.from({ length: n }, (_, i) => base + spread * Math.sin(i / 3))

/** True in the state where no request failed (the drawing with Worker's memory fixed). */
let healthy = false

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
		const req = wave(n, 6.1 * step, 6.1 * step * 0.15)
		// The drawing always shows one spike outside Live, at 60% of the range, that went back.
		if (range !== '1h') req[Math.floor(n * 0.6)] = 6.1 * step * 2.4
		Object.assign(out, {
			requests: { sum: req, before: wave(n, 5.8 * step, 5.8 * step * 0.15) },
			r5xx: { sum: req.map((r) => (healthy ? 0 : r * 0.012)) },
			r4xx: { sum: req.map(() => 0) },
			p50Ms: { avg: wave(n, 64, 7) },
			p95Ms: { avg: wave(n, 255, 30), peak: wave(n, 300, 30) },
		})
	}
	return out
}

/** Serves steady numbers under the seed's own part ids, with the drawing's part names. */
async function routes(p) {
	healthy = false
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
			const ours = inside || Object.values(ids).includes(o.id)
			if (named && ours) o.name = NAMES[o.name]
			// Worker is failing in the drawing: it stops on its memory.
			if (ours && o.name === 'Worker' && typeof o.status === 'string') o.status = 'crashed'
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
/** A drawn line's own properties. */
const LINE = ['fill', 'stroke', 'stroke-width', 'stroke-dasharray', 'stroke-opacity', 'fill-opacity']
const BAD_ROW = '.m7-row:has(.m7-rs a)'
const BAD = '.m7-card.is-bad'
const NOTE = 'the Failed note stays general: the server keeps no per-route numbers ("All on /api/clusters")'
const TECH = 'a part says what it does; the drawing says its framework, which the server does not know'
const LIVE_AXIS = 'Live is the last hour on the live page (one point a minute), not the last 2 minutes'

/** The cards, the failing Failed card, and the deploy marks: compared in every range. */
const cards = (axis) => [
	{ name: 'm7-cards', draw: '.m7-cards', numbers: NUMBERS },
	{ name: 'm7-card', draw: '.m7-card:not(.is-bad)', numbers: NUMBERS },
	{ name: 'm7-card-h', draw: '.m7-card:not(.is-bad) header', numbers: NUMBERS },
	{ name: 'm7-k', draw: '.m7-card .k' },
	{ name: 'm7-v', draw: '.m7-card:not(.is-bad) .v', numbers: NUMBERS },
	{ name: 'm7-plot', draw: '.m7-card:not(.is-bad) .m7-plot', numbers: NUMBERS },
	{ name: 'chart', draw: '.m7-card:not(.is-bad) .chart', numbers: NUMBERS },
	{ name: 'axis', draw: '.m7-card .chart .axis', numbers: NUMBERS, ...(axis ? {} : { noOrder: true }) },
	{ name: 'm7-marks', draw: '.m7-card:not(.is-bad) .m7-marks', numbers: NUMBERS },
	{ name: 'm7-legend', draw: '.m7-legend' },
	{
		name: 'line',
		draw: '.m7-card:not(.is-bad) .chart svg path:last-of-type',
		live: '[data-v7="m7-card"] [data-v7="chart"] svg path:last-of-type',
		props: LINE,
		noOrder: true,
	},
	{
		name: 'area',
		draw: '.m7-card:not(.is-bad) .chart svg path:first-of-type',
		live: '[data-v7="m7-card"] [data-v7="chart"] svg path:first-of-type',
		props: LINE,
		noOrder: true,
	},
	{ name: 'm7-card-bad', draw: BAD, numbers: NUMBERS, noOrder: true },
	{ name: 'm7-k-bad', draw: `${BAD} .k`, live: '[data-v7="m7-card-bad"] [data-v7="m7-k"]', noOrder: true },
	{
		name: 'm7-v-bad',
		draw: `${BAD} .v`,
		live: '[data-v7="m7-card-bad"] [data-v7="m7-v"]',
		numbers: NUMBERS,
		noOrder: true,
	},
	{ name: 'm7-n-bad', draw: `${BAD} .n`, live: '[data-v7="m7-card-bad"] [data-v7="m7-n"]', noOrder: true },
	{
		name: 'm7-plot-bad',
		draw: `${BAD} .m7-plot`,
		live: '[data-v7="m7-card-bad"] [data-v7="m7-plot"]',
		numbers: NUMBERS,
		noOrder: true,
	},
	{
		name: 'line-bad',
		draw: `${BAD} .chart svg path:last-of-type`,
		live: '[data-v7="m7-card-bad"] [data-v7="chart"] svg path:last-of-type',
		props: LINE,
		noOrder: true,
	},
	{
		name: 'area-bad',
		draw: `${BAD} .chart svg path:first-of-type`,
		live: '[data-v7="m7-card-bad"] [data-v7="chart"] svg path:first-of-type',
		props: LINE,
		noOrder: true,
	},
	{
		name: 'm7-marks-bad',
		draw: `${BAD} .m7-marks`,
		live: '[data-v7="m7-card-bad"] [data-v7="m7-marks"]',
		numbers: NUMBERS,
		noOrder: true,
	},
]

/** The spike strip and its button (not in Live: the drawing draws its spike over a day or a week). */
const spike = [
	{ name: 'm7-spike', draw: '.m7-spike', numbers: NUMBERS },
	{ name: 'm7-spike-btn', draw: '.m7-spike .btn' },
]

/** Every part's row, the failing one with its red memory, red restarts and "Its logs". */
const rows = [
	{ name: 'm7-table', draw: '.m7-table', numbers: NUMBERS },
	{ name: 'm7-head', draw: '.m7-head' },
	{ name: 'm7-row', draw: `${ROW}:not(:has(.m7-rs a))`, numbers: NUMBERS },
	{ name: 'm7-part', draw: `${ROW} .m7-part`, numbers: NUMBERS },
	{ name: 'm7-nm', draw: `${ROW} .m7-part .nm` },
	{ name: 'm7-tech', draw: `${ROW} .m7-part .tech` },
	{ name: 'm7-m', draw: `${ROW} .m7-m`, numbers: NUMBERS },
	{ name: 'm7-rs', draw: `${ROW} .m7-rs`, numbers: NUMBERS },
	{ name: 'm7-row-bad', draw: BAD_ROW, numbers: NUMBERS },
	{
		name: 'm7-mem',
		draw: `${BAD_ROW} .m7-m:nth-child(3) b`,
		live: '[data-v7="m7-row-bad"] [data-v7="m7-mem"]',
		numbers: NUMBERS,
	},
	{
		name: 'm7-mem-line',
		draw: `${BAD_ROW} .m7-m:nth-child(3) .chart svg path:last-of-type`,
		live: '[data-v7="m7-row-bad"] [data-v7="m7-m"]:nth-child(3) svg path:last-of-type',
		props: LINE,
		noOrder: true,
	},
	{
		name: 'm7-mem-limit',
		draw: `${BAD_ROW} .m7-m:nth-child(3) .chart svg line`,
		live: '[data-v7="m7-row-bad"] [data-v7="m7-m"]:nth-child(3) svg line',
		props: LINE,
		noOrder: true,
	},
	{
		name: 'm7-rs-n',
		draw: `${BAD_ROW} .m7-rs b`,
		live: '[data-v7="m7-row-bad"] [data-v7="m7-rs-n"]',
		numbers: NUMBERS,
	},
	{ name: 'm7-logs', draw: `${BAD_ROW} .m7-rs a` },
]

const range = (label) => ({
	prepareDraw: (p) => p.click(`.m7-bar .seg:not(.sm) button:nth-child(${label === '24 hours' ? 2 : 3})`),
	prepareLive: (p) => p.getByRole('radio', { name: label }).click(),
})

export const metrics7 = {
	name: 'metrics',
	draw: '#/app/telema/metrics',
	live: '/apps/telema/metrics',
	now: NOW,
	routes,
	deliberate: {
		'm7 @top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
		'm7-n-bad @text': NOTE,
		'm7-card-bad @text': `${NOTE}; ${LIVE_AXIS}`,
		'm7-part @text': TECH,
		'm7-row @text': TECH,
		'm7-row-bad @text': TECH,
		'm7-table @text': `${TECH}; ${LIVE_AXIS}`,
		'm7-tech @text': TECH,
		'm7-sec2 @text': `${TECH}; the note says how long the server keeps points`,
		'm7-note @text':
			'how long points are kept is said as the server keeps them (7 days a minute, 30 days an hour)',
		'axis @text': LIVE_AXIS,
		'failed @text': LIVE_AXIS,
		'm7-plot-bad @text': LIVE_AXIS,
		'm7 @text': `${LIVE_AXIS}; ${TECH}; ${NOTE}; the note says how long the server keeps points`,
		'm7-sec @text': `${LIVE_AXIS}; ${NOTE}`,
		'm7-cards @text': `${LIVE_AXIS}; ${NOTE}`,
		'm7-card @text': LIVE_AXIS,
		'm7-plot @text': LIVE_AXIS,
		'chart @text': LIVE_AXIS,
	},
	elements: [
		{ name: 'm7', draw: '.m7', place: true, numbers: NUMBERS },
		{ name: 'm7-bar', draw: '.m7-bar' },
		{ name: 'seg', draw: '.m7-bar .seg' },
		{ name: 'btn-ask', draw: '.m7-bar .btn.ai' },
		{ name: 'm7-hint', draw: '.m7-bar > .small', numbers: NUMBERS },
		{ name: 'm7-sec', draw: '.m7-sec', numbers: NUMBERS },
		{ name: 'h2', draw: '.m7-sec .h2' },
		...cards(true),
		{ name: 'm7-sec2', draw: '.m7-sec:last-child', numbers: NUMBERS },
		{ name: 'more-link', draw: '.m7-sec .more-link' },
		...rows,
		{ name: 'm7-note', draw: '.m7-sec:last-child > .small' },
	],
	states: [
		{
			// No failed request: the Failed card is well, its line the lighter grey on the fill colour.
			name: 'healthy',
			prepareDraw: (p) =>
				p.evaluate(() => {
					S.fixed['p-oom'] = true
					render()
				}),
			prepareLive: async (p) => {
				healthy = true
				await p.reload()
				await p.waitForSelector('[data-v7="m7-cards"] > :nth-child(2) [data-v7="chart"] svg path', {
					state: 'attached',
				})
			},
			elements: [
				{
					name: 'failed',
					draw: '.m7-cards > .m7-card:nth-child(2)',
					live: '[data-v7="m7-cards"] > :nth-child(2)',
					numbers: NUMBERS,
				},
				{
					name: 'failed-k',
					draw: '.m7-cards > .m7-card:nth-child(2) .k',
					live: '[data-v7="m7-cards"] > :nth-child(2) [data-v7="m7-k"]',
				},
				{
					name: 'failed-v',
					draw: '.m7-cards > .m7-card:nth-child(2) .v',
					live: '[data-v7="m7-cards"] > :nth-child(2) [data-v7="m7-v"]',
					numbers: NUMBERS,
				},
				{
					name: 'failed-n',
					draw: '.m7-cards > .m7-card:nth-child(2) .n',
					live: '[data-v7="m7-cards"] > :nth-child(2) [data-v7="m7-n"]',
				},
				{
					name: 'failed-line',
					draw: '.m7-cards > .m7-card:nth-child(2) .chart svg path:last-of-type',
					live: '[data-v7="m7-cards"] > :nth-child(2) [data-v7="chart"] svg path:last-of-type',
					props: LINE,
				},
				{
					name: 'failed-area',
					draw: '.m7-cards > .m7-card:nth-child(2) .chart svg path:first-of-type',
					live: '[data-v7="m7-cards"] > :nth-child(2) [data-v7="chart"] svg path:first-of-type',
					props: LINE,
				},
			],
		},
		{
			name: '24h',
			...range('24 hours'),
			elements: [
				{ name: 'm7-bar', draw: '.m7-bar' },
				{ name: 'seg', draw: '.m7-bar .seg:not(.sm)' },
				...cards(),
				...spike,
				...rows,
			],
		},
		{
			name: '7d',
			...range('7 days'),
			elements: [{ name: 'm7-bar', draw: '.m7-bar' }, ...cards(), ...spike],
		},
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
				...cards(),
				...spike,
			],
		},
		{
			name: 'narrow',
			widths: [1024],
			elements: [
				{ name: 'm7-cards', draw: '.m7-cards', numbers: NUMBERS },
				{ name: 'm7-card', draw: '.m7-card:not(.is-bad)', numbers: NUMBERS },
				...rows.filter((r) => r.name !== 'm7-head'),
			],
		},
	],
}
