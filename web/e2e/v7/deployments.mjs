// An app's Deployments (redesign/v7/views/deploys7.js, .d7-* in redesign/v7/app.css).
// The live page is given the drawing's own deploys (./deploys-data.mjs), so
// every word, height and column is compared, in each drawn state.
import { filtered, NAMES, NOW, TRIGGERS } from './deploys-data.mjs'

/** Serves the drawing's deploys to the live page, under the seed's own part ids, with the drawing's part names. */
async function routes(page) {
	// The page is still blank here: open the dashboard first so the fetch has an origin.
	await page.goto(`${process.env.LIVE ?? 'http://localhost:5173'}/signin`)
	const me = await page.evaluate(() => fetch('/api/v1/me').then((r) => r.json()))
	const myId = me.user?.id ?? me.id
	const ids = {}
	const rename = (body) => {
		const walk = (o) => {
			if (Array.isArray(o)) return o.forEach(walk)
			if (!o || typeof o !== 'object') return
			if (typeof o.name === 'string' && NAMES[o.name] && typeof o.id === 'string') {
				ids[o.name] = o.id
				o.name = NAMES[o.name]
			}
			for (const v of Object.values(o)) walk(v)
		}
		walk(body)
		return body
	}
	const withIds = (body) => {
		let s = JSON.stringify(body)
		for (const [k, id] of Object.entries(ids)) s = s.replaceAll(`"draw-${k}"`, JSON.stringify(id))
		return JSON.parse(s)
	}
	// Playwright tries the last route first: the general one goes first.
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/(projects|services)(\/|\?|$)/, async (r) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		const ct = res.headers()['content-type'] ?? ''
		if (!ct.includes('json')) return r.fulfill({ response: res })
		r.fulfill({ response: res, json: rename(await res.json()) })
	})
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/environments\/[^/]+\/deploys/, (r) =>
		r.fulfill({
			json: withIds({
				deploys: filtered(
					r
						.request()
						.url()
						.replace(
							/part=([^&]+)/,
							(_, id) => `part=${Object.entries(ids).find(([, v]) => v === id)?.[0] ?? id}`,
						),
					myId,
				),
			}),
		}),
	)
	await page.route(/\/api\/v1\/workspaces\/[^/]+\/environments\/[^/]+\/triggers/, (r) =>
		r.fulfill({ json: withIds(TRIGGERS) }),
	)
}

/** The chosen line. */
const ON = '[data-v7="d7-row"][aria-pressed="true"]'

/** Picks a deploy by its time: the drawing by its id, the live page by its line. */
/**
 * #842: every event time is written by when(), as the drawing's own when() (app.js) writes it ("today 21:20");
 * this page of the drawing has its times typed by hand in 12-hour form ("9:20 PM"). Rows are picked by the 24-hour time.
 */
const TIMES =
	'every event time is written as the drawing’s own when() writes it (today 21:20, #842); this page’s drawing types its times by hand as 9:20 PM'

const pick = (id, when) => ({
	prepareDraw: (p) => p.click(`.d7-row[data-a="${id}"]`),
	prepareLive: (p) => p.locator('[data-v7="d7-row"]', { hasText: when }).first().click(),
})

const top = [
	{ name: 'd7', draw: '.d7', place: true },
	{ name: 'd7-top', draw: '.d7-top' },
	{ name: 'd7-now', draw: '.d7-now' },
	{ name: 'd7-now-k', draw: '.d7-now .k' },
	{ name: 'd7-now-v', draw: '.d7-now .v' },
	{ name: 'd7-since', draw: '.d7-since' },
	{ name: 'd7-src', draw: '.d7-now .src' },
	{ name: 'd7-sum', draw: '.d7-sum' },
	{ name: 'd7-sum-cell', draw: '.d7-sum > div' },
	{ name: 'd7-sum-dt', draw: '.d7-sum dt' },
	{ name: 'd7-sum-dd', draw: '.d7-sum dd' },
	{ name: 'btn-primary', draw: '.d7-top .btn.primary' },
	{ name: 'd7-grid', draw: '.d7-grid' },
	{ name: 'd7-bar', draw: '.d7-bar' },
	{ name: 'seg', draw: '.d7-bar .seg' },
	{ name: 'seg-on', draw: '.d7-bar .seg button.on' },
	{ name: 'seg-btn', draw: '.d7-bar .seg button:not(.on)' },
	{ name: 'd7-state', draw: '#d2-state' },
	{ name: 'd7-table', draw: '.d7-table' },
	{ name: 'd7-head', draw: '.d7-head' },
]

const rows = [
	{ name: 'd7-row', draw: '.d7-row.on', live: ON },
	{
		name: 'd7-ic',
		draw: '.d7-row.on .d7-ic',
		live: '[data-v7="d7-row"][aria-pressed="true"] [data-v7="d7-ic"]',
	},
	{ name: 'd7-ver', draw: '.d7-row .d7-ver' },
	{ name: 'd7-st', draw: '.d7-row .d7-st' },
	// The live deploy's state, a "Live now" tag, on a later line (so not in the order).
	{
		name: 'd7-st-live',
		draw: '.d7-row .d7-st:has(.tag)',
		live: '[data-v7="d7-st"]:has(span)',
		noOrder: true,
	},
	{ name: 'd7-ps', draw: '.d7-row .d7-ps' },
	{ name: 'd7-p', draw: '.d7-row .d7-p' },
	{ name: 'd7-by', draw: '.d7-row .d7-by' },
	{ name: 'd7-at', draw: '.d7-row .d7-at' },
	{ name: 'd7-took', draw: '.d7-row .d7-took' },
]

const detail = [
	{ name: 'd7-detail', draw: '.d7-detail' },
	{ name: 'd7-dh', draw: '.d7-dh', optional: 'the heading shows only beside the list' },
	{ name: 'd7-dt', draw: '.d7-dt', optional: 'the heading shows only beside the list' },
	{ name: 'd7-dm', draw: '.d7-dm', optional: 'the heading shows only beside the list' },
	{ name: 'd7-steps', draw: '.d7-steps' },
	{ name: 'd7-tail', draw: '.d7-tail' },
	{ name: 'd7-term', draw: '.d7-tail .term' },
	{ name: 'd7-acts', draw: '.d7-acts' },
	{ name: 'btn-ghost-sm', draw: '.d7-acts a.btn.ghost.sm' },
]

const trig = [
	{ name: 'd7-trig', draw: '.d7-trig' },
	{ name: 'd7-trig-h', draw: '.d7-trig .h2' },
	{ name: 'd7-trig-note', draw: '.d7-trig .sec-h .small' },
	{
		name: 'd7-trig-table',
		draw: '.d7-trig .d2tl',
		data: "the log's last column is the server's own sentence",
	},
	{ name: 'd7-trig-th', draw: '.d7-trig .d2tl th' },
	{ name: 'd7-trig-td', draw: '.d7-trig .d2tl td' },
]

const where = (els, scope) =>
	els.map((e) => ({
		...e,
		draw: `${scope} ${e.draw}`,
		live: `[data-v7="${scope === '.d7-side' ? 'd7-side' : 'd7-inline'}"] ${e.live ?? `[data-v7="${e.name}"]`}`,
	}))

export const deployments = {
	name: 'deployments',
	draw: '#/app/telema/deployments',
	live: '/apps/telema/deployments',
	now: NOW,
	routes,
	// The drawing's clock is its own: 9:25 PM in its sample, as the live page's is.
	prepareDraw: (p) => p.evaluate(() => {}),
	// At 1920 the chosen deploy opens beside the list; at 1536 under its row.
	elements: [
		...top,
		...rows,
		{ name: 'd7-side', draw: '.d7-side', optional: 'beside the list only from 1240px of room' },
		{ name: 'd7-inline', draw: '.d7-inline', optional: 'under its row only below 1240px of room' },
		...detail,
		{ name: 'd7-step-ok', draw: '.d7-steps li.is-ok' },
		{ name: 'd7-step-m-ok', draw: '.d7-steps li.is-ok .m' },
		{ name: 'd7-step-run', draw: '.d7-steps li.is-run' },
		{ name: 'd7-step-m-run', draw: '.d7-steps li.is-run .m' },
		{ name: 'd7-step-wait', draw: '.d7-steps li.is-wait' },
		{ name: 'd7-step-m-wait', draw: '.d7-steps li.is-wait .m' },
		{ name: 'btn-cancel', draw: '.d7-acts > .btn.sm:not(.ghost)' },
		...trig,
	],
	states: [
		{
			name: 'inline',
			widths: [1280],
			elements: [
				...rows,
				{ name: 'd7-inline', draw: '.d7-inline' },
				...where(
					detail.filter((d) => !d.optional),
					'.d7-inline',
				),
			],
		},
		{
			name: 'failed',
			...pick('d3', '20:42'),
			elements: [
				{ name: 'd7-row', draw: '.d7-row.on', live: ON },
				...detail,
				{ name: 'd7-why', draw: '.d7-why' },
				{ name: 'd7-step-bad', draw: '.d7-steps li.is-bad' },
				{ name: 'd7-step-m-bad', draw: '.d7-steps li.is-bad .m' },
				{ name: 'btn-explain', draw: '.d7-acts .btn.ai' },
			],
		},
		{
			name: 'partly',
			...pick('d5', '21:15'),
			elements: [
				{ name: 'd7-row', draw: '.d7-row.on', live: ON },
				...detail,
				{ name: 'd7-why', draw: '.d7-why' },
				{ name: 'btn-roll', draw: '.d7-acts [data-act="d2Back"]' },
			],
		},
		{
			name: 'rolled-back',
			...pick('d6', '21:20'),
			elements: [
				{ name: 'd7-row', draw: '.d7-row.on', live: ON },
				...detail,
				{ name: 'd7-step-ok', draw: '.d7-steps li.is-ok' },
			],
		},
		{
			name: 'built',
			...pick('d2', '20:05'),
			elements: [
				{ name: 'd7-row', draw: '.d7-row.on', live: ON },
				{ name: 'd7-msg', draw: '.d7-row.on .d7-ver .msg', live: `${ON} [data-v7="d7-msg"]` },
				...detail,
				{ name: 'd7-why', draw: '.d7-why' },
			],
		},
		{
			name: 'confirm',
			prepareDraw: async (p) => {
				await p.click('.d7-row[data-a="d5"]')
				await p.click('.d7-detail:visible [data-act="d2Back"]')
			},
			prepareLive: async (p) => {
				await p.locator('[data-v7="d7-row"]', { hasText: '21:15' }).first().click()
				await p.getByRole('button', { name: 'Roll back to this' }).first().click()
			},
			elements: [
				{ name: 'd7-confirm', draw: '.d7-confirm' },
				{ name: 'd7-confirm-q', draw: '.d7-confirm p' },
				{ name: 'd7-confirm-dl', draw: '.d7-confirm dl' },
				{ name: 'd7-confirm-row', draw: '.d7-confirm dl div' },
				{ name: 'd7-confirm-dt', draw: '.d7-confirm dt' },
				{ name: 'd7-confirm-dd', draw: '.d7-confirm dd' },
				{ name: 'd7-confirm-go', draw: '.d7-confirm .btn.primary' },
				{ name: 'd7-confirm-no', draw: '.d7-confirm .btn.ghost' },
			],
		},
		{
			name: 'empty',
			prepareDraw: (p) =>
				p.evaluate(() => {
					S.ui.d2Part = 'redis'
					S.ui.d2State = 'failed'
					render()
				}),
			prepareLive: async (p) => {
				await p.locator('[data-v7="d7-bar"]').getByText('Redis 8', { exact: true }).click()
				await p.locator('[data-v7="d7-state"]').selectOption('failed')
			},
			elements: [
				{ name: 'd7-table', draw: '.d7-table' },
				{ name: 'd7-head', draw: '.d7-head' },
				{ name: 'd7-empty', draw: '.d7-table .empty' },
			],
		},
	],
	deliberate: {
		'd7-row @text': TIMES,
		'd7-detail @text': TIMES,
		'd7-dh @text': TIMES,
		'd7-dm @text': TIMES,
		'd7-why @text': TIMES,
		'd7-dt @text': TIMES,
		'd7-confirm @text': TIMES,
		'd7-confirm-q @text': TIMES,
		'd7 @text': TIMES,
		'd7-top @text': TIMES,
		'd7-now @text': TIMES,
		'd7-now-v @text': TIMES,
		'd7-since @text': TIMES,
		'd7-grid @text': TIMES,
		'd7-table @text': TIMES,
		'd7-trig @text': TIMES,
		'd7-trig-note @text': TIMES,
		'd7-trig-td @text': TIMES,
		'd7-by overflow-x':
			"A person's email is longer than the By column (the drawing's names are short: You, Registry); it ends in … instead of running into At. Needs the owner's OK.",
		'd7-by overflow-y': "The same: the cut-off text is clipped. Needs the owner's OK.",
	},
}
