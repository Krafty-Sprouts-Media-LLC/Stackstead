// An app's Logs (redesign/v7/views/logs7.js, .l7-* in redesign/v7/app.css).
// The live page is given the drawing's own lines (./logs-data.mjs), so every
// word, count and bar is compared.
import { NAMES, NOW } from './deploys-data.mjs'
import { page, STOPPED } from './logs-data.mjs'

/** Serves the drawing's lines under the seed's own part ids, with the drawing's part names. */
/** Lines that came after the drawing's last one, served while Live is paused. */
let more = 0

async function routes(p) {
	more = 0
	const ids = {}
	// Only Telema's parts: other apps of the seed have parts of the same names.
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
	// Playwright tries the last route first: the general one goes first.
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/(projects|services)(\/|\?|$)/, async (r) => {
		if (r.request().method() !== 'GET') return r.continue()
		const res = await r.fetch()
		const ct = res.headers()['content-type'] ?? ''
		if (!ct.includes('json')) return r.fulfill({ response: res })
		r.fulfill({ response: res, json: rename(await res.json()) })
	})
	const qOf = (r) => new URL(r.request().url()).searchParams.get('q') ?? ''
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/projects\/[^/]+\/logs\?/, (r) =>
		r.fulfill({ json: withIds(page(undefined, qOf(r), more)) }),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/projects\/[^/]+\/logs\/stopped/, (r) =>
		r.fulfill({ json: withIds(STOPPED) }),
	)
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/([^/]+)\/logs\?/, (r) => {
		const id = r
			.request()
			.url()
			.match(/services\/([^/]+)\/logs/)[1]
		r.fulfill({ json: withIds(page(partOf(id), qOf(r), more)) })
	})
	// Live follows each part's stream (#962): the lines that came after the drawing's last one
	// arrive on it; the stream closes after them and comes back, as a dropped stream does.
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/([^/]+)\/logs\/stream/, (r) => {
		const part = partOf(
			r
				.request()
				.url()
				.match(/services\/([^/]+)\/logs/)[1],
		)
		const had = new Set(page(part, '', 0).lines.map((l) => l.at + l.text))
		const fresh = page(part, '', more).lines.filter((l) => !had.has(l.at + l.text))
		const body = [
			'retry: 500',
			'',
			...fresh.flatMap((l) => ['event: line', `data: ${JSON.stringify(l)}`, '']),
		].join('\n')
		r.fulfill({ status: 200, headers: { 'content-type': 'text/event-stream' }, body: `${body}\n` })
	})
	// Around: the drawing shows the lines of the same part near the one chosen; here, all of them.
	await p.route(/\/api\/v1\/workspaces\/[^/]+\/services\/([^/]+)\/logs\/around/, (r) => {
		const id = r
			.request()
			.url()
			.match(/services\/([^/]+)\/logs/)[1]
		r.fulfill({ json: withIds(page(partOf(id))) })
	})
}

/** The heading over a stopped copy's lines: its own words are compared on l7-sep alone. */
const SEP = { draw: '.l7-sep', live: '[data-v7="l7-sep"]' }
const FS1 = '.l7-rail > .l7-fs:nth-of-type(1)'
const FS2 = '.l7-rail > .l7-fs:nth-of-type(2)'
const PLAIN = '.l7-line:not(.is-error):not(.old)'
const ERR = '.l7-line.is-error:not(.old)'
const WARN = '.l7-line.is-warn:not(.old)'

const rail = [
	{ name: 'l7', draw: '.l7', place: true, without: SEP },
	{ name: 'l7-rail', draw: '.l7-rail' },
	{ name: 'l7-when', draw: '.l7-rail > .input' },
	{ name: 'l7-fs', draw: FS1 },
	{ name: 'l7-cap', draw: `${FS1} .l7-cap` },
	{ name: 'l7-f-on', draw: `${FS1} .l7-f.on` },
	{ name: 'l7-f', draw: `${FS1} .l7-f:not(.on)`, all: true },
	{ name: 'l7-f-dot', draw: `${FS1} .l7-f:not(.on) i`, live: '[data-v7="l7-f"] i' },
	{ name: 'l7-f-nm', draw: `${FS1} .l7-f:not(.on) .nm`, live: '[data-v7="l7-f"] span:first-of-type' },
	{ name: 'l7-f-e', draw: `${FS1} .l7-f:not(.on) .e`, live: '[data-v7="l7-f"] span:nth-of-type(2)' },
	{ name: 'l7-f-n', draw: `${FS1} .l7-f:not(.on) .n`, live: '[data-v7="l7-f"] span:last-of-type' },
	{ name: 'l7-fs2', draw: FS2 },
	{ name: 'l7-cap-level', draw: `${FS2} .l7-cap` },
	{ name: 'l7-level-on', draw: `${FS2} .l7-f.on` },
	{ name: 'l7-level', draw: `${FS2} .l7-f:not(.on)`, all: true },
	{ name: 'l7-note', draw: '.l7-note' },
]

const top = [
	{ name: 'l7-panel', draw: '.l7-panel', without: SEP },
	{ name: 'l7-top', draw: '.l7-top' },
	{ name: 'l7-q', draw: '.l7-q' },
	{ name: 'l7-q-input', draw: '.l7-q .input' },
	{ name: 'btn-ask', draw: '.l7-top .btn.ai' },
	{ name: 'l7-div', draw: '.l7-div' },
	{ name: 'btn-copy', draw: '.l7-top .btn.icon' },
	{ name: 'btn-log', draw: '.l7-top .btn[data-a="log"]' },
	{ name: 'btn-csv', draw: '.l7-top .btn[data-a="csv"]' },
	{ name: 'l7-chart', draw: '.l7-chart' },
	{ name: 'l7-bar', draw: '.l7-chart button' },
	{ name: 'l7-axis', draw: '.l7-axis' },
]

const lines = [
	{ name: 'l7-box', draw: '.l7-box', without: SEP },
	{ name: 'l7-sep', draw: '.l7-sep' },
	{ name: 'l7-line-old', draw: '.l7-line.old', all: true },
	{ name: 'l7-line-err', draw: ERR, all: true },
	{ name: 'l7-line', draw: PLAIN, all: true },
	{ name: 'l7-t', draw: `${PLAIN} .t`, live: '[data-v7="l7-line"] [data-v7="l7-t"]' },
	{ name: 'l7-p', draw: `${PLAIN} .p`, live: '[data-v7="l7-line"] [data-v7="l7-p"]' },
	{ name: 'l7-m', draw: `${PLAIN} .m`, live: '[data-v7="l7-line"] [data-v7="l7-m"]' },
	{ name: 'l7-m-err', draw: `${ERR} .m`, live: '[data-v7="l7-line-err"] [data-v7="l7-m"]' },
	{ name: 'l7-lv-err', draw: `${ERR} .lv`, live: '[data-v7="l7-line-err"] [data-v7="l7-lv"]', all: true },
	{ name: 'l7-lv-warn', draw: `${WARN} .lv`, live: '[data-v7="l7-line"] [data-v7="l7-lv"]', all: true },
	{ name: 'l7-a', draw: `${PLAIN} .a`, live: '[data-v7="l7-line"] [data-v7="l7-a"]' },
	{
		name: 'l7-a-btn',
		draw: `${PLAIN} .a button`,
		live: '[data-v7="l7-line"] [data-v7="l7-a"] button',
	},
]

const foot = [
	{ name: 'l7-foot', draw: '.l7-foot' },
	{ name: 'l7-tg', draw: '.l7-tg:not(.on)' },
	{ name: 'l7-tg-on', draw: '.l7-tg.on' },
]

export const logs = {
	name: 'logs',
	draw: '#/app/telema/logs',
	live: '/apps/telema/logs',
	now: NOW,
	routes,
	// Long lines wrap by default on the live page (#1050, the owner); the drawing opens with
	// wrapping off, so the live page is set the same way before it is compared.
	// The click may scroll the page to reach the button: it goes back to the top after.
	prepareLive: async (p) => {
		await p.getByRole('button', { name: 'Wrap long lines' }).click()
		await p.evaluate(() => {
			for (const e of document.querySelectorAll('*')) if (e.scrollTop) e.scrollTop = 0
		})
	},
	elements: [...rail, ...top, ...lines, ...foot],
	// The heading over a stopped copy's lines is the live sentence of #960 ("From Worker's copy 2,
	// which was replaced at 21:06:00"): the server does not say which deploy made the copy, which the
	// drawing's sample sentence names. Asked in the PR; every other word is compared.
	deliberate: {
		'l7 @top':
			"the app's heading is v10's since #2046 step 4a (one pixel taller); this tab's own page follows v10 in step 4b",
		'l7-sep @text': "a stopped copy's heading is #960's sentence; the server does not know the copy's deploy",
	},
	states: [
		// At 1100px of screen or less the rail goes over the lines; at 720px or less it folds again.
		...[
			['narrow', 1024],
			['phone', 700],
		].map(([name, w]) => ({
			name,
			widths: [w],
			elements: [
				// On a phone the app's header above wraps the seed's own words (not the drawing's), so
				// where the page starts is not compared there; it is at the wider widths.
				...rail
					.filter((e) => !['l7-cap', 'l7-cap-level', 'l7-note'].includes(e.name))
					.map((e) => (e.name === 'l7' && w < 721 ? { ...e, place: false } : e)),
				...top,
				...lines,
				...foot,
			],
		})),
		{
			// One part picked: its lines only, and the Level counts are that part's.
			name: 'part',
			prepareDraw: (p) => p.click(`${FS1} .l7-f:has-text("Worker")`),
			prepareLive: (p) => p.getByRole('button', { name: /^Worker,/ }).click(),
			elements: [
				{ name: 'l7-f-on', draw: `${FS1} .l7-f.on` },
				{ name: 'l7-f', draw: `${FS1} .l7-f:not(.on)`, all: true },
				{ name: 'l7-level-on', draw: `${FS2} .l7-f.on` },
				{ name: 'l7-level', draw: `${FS2} .l7-f:not(.on)`, all: true },
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
				{ name: 'l7-line-old', draw: '.l7-line.old', all: true },
				{ name: 'l7-line-err', draw: ERR, all: true, optional: 'Worker has no error line of its own' },
				{ name: 'l7-line', draw: PLAIN, all: true },
				{ name: 'l7-foot', draw: '.l7-foot' },
			],
		},
		{
			// Find: every count on the rail and under the lines follows the text found ("Every line" too).
			name: 'find',
			prepareDraw: async (p) => {
				await p.fill('.l7-q input', 'job')
				await p.press('.l7-q input', 'Enter')
				await p.evaluate(() => document.activeElement?.blur())
			},
			prepareLive: async (p) => {
				await p.fill('[data-v7="l7-q-input"]', 'job')
				await p.press('[data-v7="l7-q-input"]', 'Enter')
				await p.evaluate(() => document.activeElement?.blur())
				await p.waitForTimeout(800)
			},
			elements: [
				{ name: 'l7-q-input', draw: '.l7-q .input' },
				{ name: 'l7-f-on', draw: `${FS1} .l7-f.on` },
				{ name: 'l7-f', draw: `${FS1} .l7-f:not(.on)`, all: true },
				{ name: 'l7-level-on', draw: `${FS2} .l7-f.on` },
				{ name: 'l7-level', draw: `${FS2} .l7-f:not(.on)`, all: true },
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
				{ name: 'l7-line', draw: PLAIN, all: true },
				{ name: 'l7-foot', draw: '.l7-foot' },
			],
		},
		{
			// A part picked and text found together: "Every line" counts what both leave.
			name: 'part-find',
			prepareDraw: async (p) => {
				await p.click(`${FS1} .l7-f:has-text("Worker")`)
				await p.fill('.l7-q input', 'job')
				await p.press('.l7-q input', 'Enter')
				await p.evaluate(() => document.activeElement?.blur())
			},
			prepareLive: async (p) => {
				await p.getByRole('button', { name: /^Worker,/ }).click()
				await p.fill('[data-v7="l7-q-input"]', 'job')
				await p.press('[data-v7="l7-q-input"]', 'Enter')
				await p.evaluate(() => document.activeElement?.blur())
				await p.waitForTimeout(800)
			},
			elements: [
				{ name: 'l7-level-on', draw: `${FS2} .l7-f.on` },
				{ name: 'l7-level', draw: `${FS2} .l7-f:not(.on)`, all: true },
				{ name: 'l7-foot', draw: '.l7-foot' },
			],
		},
		{
			name: 'wrap',
			prepareDraw: (p) => p.click('.l7-tg:has-text("Wrap long lines")'),
			prepareLive: (p) => p.getByRole('button', { name: 'Wrap long lines' }).click(),
			elements: [
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
				{ name: 'l7-line', draw: PLAIN, all: true },
				{ name: 'l7-m', draw: `${PLAIN} .m`, live: '[data-v7="l7-line"] [data-v7="l7-m"]', all: true },
				{ name: 'l7-tg-on', draw: '.l7-tg.on', all: true },
			],
		},
		{
			name: 'no-times',
			prepareDraw: (p) => p.click('.l7-tg:has-text("Times")'),
			prepareLive: (p) => p.getByRole('button', { name: 'Times', exact: true }).click(),
			elements: [
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
				{ name: 'l7-line', draw: PLAIN, all: true },
				{ name: 'l7-line-err', draw: ERR, all: true },
				{ name: 'l7-tg', draw: '.l7-tg:not(.on)', all: true },
			],
		},
		{
			name: 'newest',
			prepareDraw: (p) => p.click('.l7-tg:has-text("Oldest first")'),
			prepareLive: (p) => p.getByRole('button', { name: 'Oldest first' }).click(),
			elements: [
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
				{ name: 'l7-line-old', draw: '.l7-line.old', all: true },
				{ name: 'l7-line', draw: PLAIN, all: true },
				{ name: 'l7-tg', draw: '.l7-tg:not(.on)', all: true },
			],
		},
		{
			// Live, paused: Follow, with the lines that came since.
			name: 'paused',
			prepareDraw: async (p) => {
				await p.selectOption('.l7-rail > .input', 'live')
				await p.click('.l7-top .btn[data-a="paused"]')
			},
			prepareLive: async (p) => {
				await p.selectOption('[data-v7="l7-when"]', 'live')
				await p.getByRole('button', { name: 'Pause' }).click()
				more = 3
				await p.getByText('3 new').waitFor({ timeout: 15_000 })
			},
			elements: [
				{ name: 'l7-top', draw: '.l7-top' },
				{ name: 'btn-pause', draw: '.l7-top .btn[data-a="paused"]' },
				{
					name: 'btn-pause-tag',
					draw: '.l7-top .btn[data-a="paused"] .tag',
					live: '[data-v7="btn-pause"] span',
				},
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
			],
		},
		{
			name: 'live',
			prepareDraw: (p) => p.selectOption('.l7-rail > .input', 'live'),
			prepareLive: (p) => p.selectOption('[data-v7="l7-when"]', 'live'),
			elements: [
				{ name: 'l7-top', draw: '.l7-top' },
				{ name: 'btn-pause', draw: '.l7-top .btn[data-a="paused"]' },
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
			],
		},
		{
			name: 'errors',
			prepareDraw: (p) => p.click(`${FS2} .l7-f:nth-of-type(2)`),
			prepareLive: (p) => p.getByRole('button', { name: /^Errors,/ }).click(),
			elements: [
				{ name: 'l7-level-on', draw: `${FS2} .l7-f.on` },
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
				{ name: 'l7-line-err', draw: ERR },
				{ name: 'l7-foot', draw: '.l7-foot' },
			],
		},
		{
			name: 'around',
			prepareDraw: (p) => p.click(`${PLAIN} .a button`),
			prepareLive: (p) =>
				p
					.locator('[data-v7="l7-line"]')
					.first()
					.hover()
					.then(() => p.locator('[data-v7="l7-line"] [data-v7="l7-a"] button').first().click()),
			elements: [
				{ name: 'l7-ctx', draw: '.l7-ctx' },
				{ name: 'l7-box', draw: '.l7-box', without: SEP },
			],
		},
	],
}
