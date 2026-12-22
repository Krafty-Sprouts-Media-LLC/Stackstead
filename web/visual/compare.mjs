// Live against the v6 drawing (or, with --v7, the v7 drawing), one screen at a time (#811). For a screen in
// screens.mjs it opens the live dashboard (the Vite dev server, with the
// API answered from fixtures.mjs, so no control server is needed) and the
// drawing (redesign/v6 served as files), at desktop and phone widths; saves
// both pictures side by side in redesign/shots/compare; and measures the
// matching elements (font size and weight, colour, padding, gap, size), so a
// wrong token, class or size shows as a number, not a guess.
//
//   node visual/compare.mjs <screen> [--live http://localhost:5173] [--v6 http://localhost:5320/v6/index.html]
//
// Requests the fixtures do not answer are listed, so a screen's data can be
// completed. Chromium comes from Playwright's own install (ms-playwright),
// or CHROMIUM=<path to chrome>.
import { existsSync, mkdirSync, readdirSync } from 'node:fs'
import { homedir } from 'node:os'
import { join, resolve } from 'node:path'
import { chromium } from 'playwright-core'
import { fitFrame, liveFrame } from '../e2e/v7/frame-fit.mjs'
import { answer } from './fixtures.mjs'
import { drawingProblem, SCREENS } from './screens.mjs'

const args = process.argv.slice(2)
const flag = (n, d) => {
	const i = args.indexOf(`--${n}`)
	return i >= 0 ? args[i + 1] : d
}
const name = args.find((a) => !a.startsWith('--') && !args[args.indexOf(a) - 1]?.startsWith('--'))
const screen = SCREENS[name]
if (!screen) {
	console.error(`Which screen? One of: ${Object.keys(SCREENS).join(', ')}`)
	process.exit(2)
}
// A screen run against the wrong drawing would measure nothing: say so and stop (#1508 item 7).
const wrongDrawing = drawingProblem(name, args.includes('--v7'))
if (wrongDrawing) {
	console.error(wrongDrawing)
	process.exit(2)
}
const LIVE = flag('live', 'http://localhost:5173')
const V6 = flag('v6', `http://localhost:5320/${args.includes('--v7') ? 'v7' : 'v6'}/index.html`)
// V7 (#1039): the drawing is redesign/v7, at the widths the owner reviews at, and
// --strict fails on any measured difference not listed in the screen's `allow`.
const V7 = args.includes('--v7')
const STRICT = args.includes('--strict')
const WIDTHS = (flag('widths', V7 ? '1536,1920' : '1440,390') ?? '').split(',').map(Number)
const OUT = resolve(import.meta.dirname, '../../redesign/shots/compare')
mkdirSync(OUT, { recursive: true })

/** The newest Chromium Playwright installed, unless CHROMIUM says where. */
function chrome() {
	if (process.env.CHROMIUM) return process.env.CHROMIUM
	const root = join(
		homedir(),
		process.platform === 'win32' ? 'AppData/Local/ms-playwright' : '.cache/ms-playwright',
	)
	const dirs = existsSync(root)
		? readdirSync(root)
				.filter((d) => /^chromium-\d+$/.test(d))
				.sort()
		: []
	for (const d of dirs.reverse()) {
		for (const p of [
			'chrome-win64/chrome.exe',
			'chrome-win/chrome.exe',
			'chrome-linux/chrome',
			'chrome-linux64/chrome',
		]) {
			if (existsSync(join(root, d, p))) return join(root, d, p)
		}
	}
	throw new Error('No Chromium found: set CHROMIUM to a chrome executable.')
}

/** What the measurer reads from one element. */
const PROPS = [
	'fontSize',
	'fontWeight',
	'lineHeight',
	'letterSpacing',
	'color',
	'backgroundColor',
	'paddingTop',
	'paddingLeft',
	'gap',
	'borderRadius',
	'width',
	'height',
	// What V7 is held to as well: every side, the type, the edges and the layout.
	'paddingRight',
	'paddingBottom',
	'marginTop',
	'marginBottom',
	'fontFamily',
	'borderTopWidth',
	'borderTopColor',
	'boxShadow',
	'display',
	'rowGap',
	'columnGap',
	'gridTemplateColumns',
	'opacity',
]

async function measure(page, sel) {
	return page.evaluate(
		([s, props]) => {
			// "selector @2": the third match, for a row among several.
			const nth = s.match(/^(.*) @(\d+)$/)
			const el = nth ? document.querySelectorAll(nth[1])[Number(nth[2])] : document.querySelector(s)
			if (!el) return null
			const cs = getComputedStyle(el)
			const r = el.getBoundingClientRect()
			const out = {}
			for (const p of props)
				out[p] =
					p === 'boxShadow'
						? // Tailwind writes its empty layers too; only the drawn ones count.
							cs[p]
								.split(/,(?![^(]*\))/)
								.map((x) => x.trim())
								.filter((x) => !/^rgba\(0, 0, 0, 0\)/.test(x))
								.join(', ') || 'none'
						: p === 'fontFamily'
							? // Geist is Geist: the package names its variable file "Geist Variable".
								cs[p]
									.split(',')[0]
									.replace(/ Variable|"/g, '')
									.trim()
							: p === 'borderTopColor'
								? cs.borderTopWidth === '0px'
									? '-'
									: cs[p]
								: p === 'width'
									? `${Math.round(r.width)}px`
									: p === 'height'
										? `${Math.round(r.height)}px`
										: cs[p]
			out.text = (el.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 40)
			return out
		},
		[sel, PROPS],
	)
}

const browser = await chromium.launch({ executablePath: chrome() })
const unknown = new Set()
const rows = []
for (const width of WIDTHS) {
	const height = width > 500 ? 1000 : 844
	// The live dashboard, its API answered by the fixtures.
	const live = await browser.newPage({ viewport: { width, height }, colorScheme: 'light' })
	// LOGS=1 prints the live page's errors, to find why a screen does not draw.
	if (process.env.LOGS) {
		live.on('pageerror', (e) => console.log('PAGEERROR', e.stack))
		live.on('console', (m) => m.type() === 'error' && console.log('CONSOLE', m.text()))
	}
	await live.route('**/api/v1/**', async (route) => {
		const req = route.request()
		const url = new URL(req.url())
		// A screen may answer some calls its own way first (signed out, say).
		const a = screen.answer?.(req.method(), url.pathname) ?? answer(req.method(), url.pathname + url.search)
		if (!a) {
			unknown.add(`${req.method()} ${url.pathname}`)
			return route.fulfill({
				status: 404,
				contentType: 'application/json',
				body: '{"error":"not in the fixtures"}',
			})
		}
		return route.fulfill({
			status: a.status ?? 200,
			contentType: a.text != null ? 'text/plain' : 'application/json',
			body: a.text ?? JSON.stringify(a.body),
		})
	})
	// A screen may set up the page first (a WebSocket the dashboard opens on load, say).
	if (screen.liveSetup) await screen.liveSetup(live)
	await live.goto(LIVE + screen.live, { waitUntil: 'networkidle' })
	if (screen.liveReady) await live.waitForSelector(screen.liveReady, { timeout: 10000 }).catch(() => {})
	if (screen.liveSteps) await screen.liveSteps(live)
	await live.waitForTimeout(800)
	// The live frame is v10's since #2046 step 2; a v7 drawing's frame takes its room before the compare.
	const frame = V7 ? await liveFrame(live) : null
	await unfold(live)
	await live.screenshot({ path: join(OUT, `${name}-live-${width}.png`), fullPage: true })

	// The drawing.
	const v6 = await browser.newPage({ viewport: { width, height }, colorScheme: 'light' })
	await v6.goto(V6 + screen.v6, { waitUntil: 'networkidle' })
	await v6.waitForTimeout(900)
	if (frame?.top) await fitFrame({ evaluate: async () => frame }, v6)
	if (screen.v6Steps) await screen.v6Steps(v6)
	await unfold(v6)
	await v6.screenshot({ path: join(OUT, `${name}-v6-${width}.png`), fullPage: true })

	for (const [label, liveSel, v6Sel, opts] of screen.pairs ?? []) {
		const allowed = (p) =>
			screen.allow?.includes(`${label}.${p}`) || screen.allow?.includes(`${width}:${label}.${p}`)
		// Words only: every element the selector finds, in order (`each`), or one attribute of the first (`attr`),
		// such as the placeholder or the words of a hint.
		// `skip`: a word one side has on purpose and the other has not, left out of that side's list, by name
		// (the reason goes beside it in the screen). `same`: a word that differs on purpose, read as one on both sides.
		const waive = (items, side) =>
			items
				.filter((w) => !(opts?.skip ?? []).some((s) => s.side === side && s.text === w))
				.map((w) => {
					const s = (opts?.same ?? []).find((e) => e[side] === w)
					return s ? `[same: ${s.why}]` : w
				})
		if (opts?.each || opts?.attr) {
			const read = (page, sel) =>
				page.evaluate(
					([s, each, attr]) => {
						const els = [...document.querySelectorAll(s)]
						if (!els.length) return null
						const one = (e) =>
							(attr ? (e.getAttribute(attr) ?? '') : e.textContent || '').trim().replace(/\s+/g, ' ')
						return (each ? els : els.slice(0, 1)).map(one)
					},
					[sel, !!opts.each, opts.attr ?? ''],
				)
			const rx = await read(live, liveSel)
			const ry = await read(v6, v6Sel)
			const xs = rx ? waive(rx, 'live') : null
			const ys = ry ? waive(ry, 'drawing') : null
			// Nothing left on one side after its named exceptions, and nothing on the other: the same.
			if ((!xs || !xs.length) && (!ys || !ys.length) && (xs || ys)) continue
			const x = xs ? xs.join(' | ') : '(missing)'
			const y = ys ? ys.join(' | ') : '(missing)'
			if (x !== y) rows.push({ width, element: label, property: 'text', live: x, drawing: y })
			continue
		}
		const a = await measure(live, liveSel)
		const b = await measure(v6, v6Sel)
		// The words are compared only where the pair says so: the drawing's sample data differs.
		for (const p of opts?.text ? [...PROPS, 'text'] : PROPS) {
			let x = a?.[p] ?? '(missing)'
			let y = b?.[p] ?? '(missing)'
			if (p === 'text') {
				x = waive([x], 'live')[0] ?? ''
				y = waive([y], 'drawing')[0] ?? ''
			}
			if (x !== y && !allowed(p)) rows.push({ width, element: label, property: p, live: x, drawing: y })
		}
	}
	await live.close()
	await v6.close()
}
await browser.close()

console.log(`Pictures: ${OUT}/${name}-{live,v6}-{${WIDTHS.join(',')}}.png`)
if (unknown.size) console.log(`\nNot in the fixtures (answered 404):\n  ${[...unknown].sort().join('\n  ')}`)
if (rows.length) {
	console.log(`\nDifferences (${rows.length}):`)
	for (const r of rows)
		console.log(`  ${r.width}px  ${r.element}  ${r.property}: live ${r.live}  |  drawing ${r.drawing}`)
} else if (screen.pairs?.length) console.log('\nNo measured differences.')
if (STRICT && rows.length) process.exit(1)

/** Lets a page that scrolls inside a box (both dashboards do) grow to its full height, for a full-page picture. */
async function unfold(page) {
	await page.evaluate(() => {
		for (const el of [document.documentElement, document.body, ...document.querySelectorAll('*')]) {
			const cs = getComputedStyle(el)
			if (/(auto|scroll)/.test(cs.overflowY) && el.scrollHeight > el.clientHeight + 1) {
				el.style.overflowY = 'visible'
				el.style.height = 'auto'
				el.style.maxHeight = 'none'
			}
			if (cs.height === `${window.innerHeight}px` || /100(d|s)?vh/.test(el.style.height)) {
				el.style.height = 'auto'
				el.style.minHeight = `${window.innerHeight}px`
			}
		}
	})
	await page.waitForTimeout(300)
}
