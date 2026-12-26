// The match check (owner, 2026-12-01: "the live page must be the drawing,
// exactly"). For each page listed in ./match/pages.mjs, it opens the drawing its spec names
// (redesign/v10 or redesign/v10-refresh, served as files) and the live page on the dev
// seed, at 1440, 1920 and 390 wide, and compares the computed styles of the page's
// key elements property by property. An element of the drawing is found by
// its CSS selector; its live twin carries the same name in `data-match`. Any
// difference not listed as deliberate (with its reason) fails the check.
// What a page opens (its menus, side panels and questions) is compared too: ./match/opened.mjs.
// It also saves side-by-side screenshots in e2e/out/ for the pull request.
//
// Run: DRAW=http://localhost:5320 LIVE=http://localhost:5173 node e2e/match.mjs [page...]
// SCREENS=3 compares three screens at once (CI does); without it, one after another.
import { mkdirSync } from 'node:fs'
import { chromium } from 'playwright-core'
import { PAGES } from './match/pages.mjs'
import { drawingPage, widthsOf } from './match/select.mjs'

const DRAW = process.env.DRAW ?? 'http://localhost:5320'
const LIVE = process.env.LIVE ?? 'http://localhost:5173'
const OUT = new URL('./out/', import.meta.url).pathname
mkdirSync(OUT, { recursive: true })

/** The properties compared on every element (each page may add or drop some per element). */
export const PROPS = [
	'display',
	'position',
	'top',
	'font-family',
	'font-size',
	'font-weight',
	'font-style',
	'letter-spacing',
	'line-height',
	'text-align',
	'text-transform',
	'white-space',
	'color',
	'background-color',
	'opacity',
	'padding-top',
	'padding-right',
	'padding-bottom',
	'padding-left',
	'margin-top',
	'margin-right',
	'margin-bottom',
	'margin-left',
	'row-gap',
	'column-gap',
	'border-top-width',
	'border-right-width',
	'border-bottom-width',
	'border-left-width',
	'border-top-color',
	'border-bottom-color',
	'border-top-left-radius',
	'border-bottom-right-radius',
	'box-shadow',
	'grid-template-columns',
	'align-items',
	'justify-content',
	'flex-wrap',
	'height',
	'min-height',
	'max-width',
	'overflow-x',
	'overflow-y',
	'transition-duration',
	'transition-property',
]

/**
 * Values that are the same thing written two ways, and only those. The font:
 * the drawing names Geist (from Google Fonts), the dashboard bundles the same
 * face as "Geist Variable". In a left-to-right page, left is start. A border's
 * colour is not compared where the border is not drawn, and `top` only where
 * the box is placed (it does nothing otherwise). Nothing else is evened out:
 * an empty shadow layer, a minimum height of auto against 0px, or a duration
 * written twice is a difference.
 */
function normal(styles) {
	const out = { ...styles }
	if ('font-family' in out)
		out['font-family'] = out['font-family']
			.split(',')[0]
			.replaceAll('"', '')
			.replace(/ Variable$/, '')
			.trim()
	if (out['text-align'] === 'left') out['text-align'] = 'start'
	if (!['sticky', 'absolute', 'fixed'].includes(out.position)) delete out.top
	for (const side of ['top', 'bottom'])
		if (out[`border-${side}-width`] === '0px') delete out[`border-${side}-color`]
	return out
}

/** Signs in to the dev seed (Local development offers a sign-in without a password). */
async function signIn(page) {
	await page.goto(`${LIVE}/`)
	await page.waitForURL(/./)
	await page.waitForTimeout(1500)
	if (new URL(page.url()).pathname.startsWith('/signin')) {
		await page.getByRole('button', { name: /^Sign in as/ }).click()
		await page.waitForURL((u) => !u.pathname.startsWith('/signin'))
	}
	await page.waitForURL((u) => !['', 'signin'].includes(u.pathname.split('/')[1]))
	await page.waitForTimeout(800)
	return new URL(page.url()).pathname.split('/')[1]
}

/** Lets a page's scrolling boxes grow to their content, for a whole-page picture. */
async function unroll(page, selectors) {
	await page.evaluate((sels) => {
		for (const sel of sels)
			for (const el of document.querySelectorAll(sel)) {
				el.style.height = 'auto'
				el.style.overflow = 'visible'
			}
		for (const el of document.querySelectorAll('.h-svh, .h-full')) {
			el.style.height = 'auto'
			el.style.overflow = 'visible'
		}
	}, selectors)
}

/**
 * The first drawn element a selector finds: its computed styles, its words
 * (white space run together), its icons (each svg's shapes, tag and
 * attributes, in order) and where it falls in the page's order.
 */
async function stylesOf(page, selector, props, index = 0, without = null, hide = null) {
	return page.evaluate(
		([sel, ps, at, wo, hd]) => {
			// The drawn matches: the drawing keeps hidden twins (a detail under its row and beside the list).
			const drawn = [...document.querySelectorAll(sel)].filter((x) => x.getClientRects().length > 0)
			const el = drawn[at]
			if (!el) return null
			// `hide`: these boxes inside it are left out of everything (words, icons, sizes).
			const gone = hd ? [...el.querySelectorAll(hd)] : []
			for (const h of gone) h.style.setProperty('display', 'none', 'important')
			// `without`: the words of these boxes inside it are left out (compared on their own element).
			const hidden = wo ? [...el.querySelectorAll(wo)] : []
			for (const h of hidden) h.style.setProperty('display', 'none', 'important')
			const text = (el.innerText ?? '').replace(/\s+/g, ' ').trim()
			for (const h of hidden) h.style.removeProperty('display')
			const cs = getComputedStyle(el)
			const r = el.getBoundingClientRect()
			const icons = [...el.querySelectorAll('svg')]
				.filter((g) => g.getClientRects().length > 0)
				.map((g) =>
					[...g.children]
						.map(
							(c) =>
								`${c.tagName}(${[...c.attributes]
									.filter((a) => a.name !== 'class')
									.map((a) => `${a.name}=${a.value}`)
									.sort()
									.join(' ')})`,
						)
						.join(''),
				)
			const out = {
				...Object.fromEntries(ps.map((p) => [p, cs.getPropertyValue(p)])),
				'@text': text,
				'@count': drawn.length,
				'@icons': icons.join(' | ') || 'none',
				// Where it sits on the screen, for the elements that place a page (place: true).
				'@top': `${Math.round(r.top)}px`,
				'@left': `${Math.round(r.left)}px`,
				// Its place in the page, to check the elements come in the drawn order.
				'@order': [...document.querySelectorAll('*')].indexOf(el),
			}
			for (const h of gone) h.style.removeProperty('display')
			return out
		},
		[selector, props, index, without, hide],
	)
}

const theme = process.env.THEME ?? 'light'
const only = process.argv.slice(2)
// A name that is not a page (a stale one from CI's shard list) must stop the run, not compare nothing and pass.
const unknown = only.filter((n) => !PAGES.some((p) => p.name === n))
if (unknown.length) {
	console.log(`✗ no such page: ${unknown.join(', ')} (pages: ${PAGES.map((p) => p.name).join(', ')})`)
	process.exit(1)
}
const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : {})
// Signs in once and shares the session: the dev sign-in refuses many quick sign-ins in a row.
const first = await browser.newContext()
const ws = await signIn(await first.newPage()).catch((err) => {
	console.log(`✗ signing in to ${LIVE} failed: ${whatFailed(err)}`)
	process.exit(1)
})
const session = await first.storageState()
await first.close()
/**
 * Compares one state of a page: every element, its words, icons and order. Each difference is counted in
 * `found.failures`, and what there is to say goes in `found.lines`.
 */
async function compare(pg, state, width, draw, live, found) {
	const say = (line) => found.lines.push(line)
	const tag = `${pg.name}${state.name ? ` [${state.name}]` : ''} @${width}`
	const seen = []
	for (const el of state.elements) {
		// `data` (with its reason): the box holds the dev seed's own data, not the drawing's sample,
		// so its words, icons and height follow that data; everything else is still compared.
		const props = [...PROPS, ...(el.props ?? [])].filter(
			(p) => !(el.skip ?? []).includes(p) && !(el.data && p === 'height'),
		)
		const extra = [...(el.place ? ['@top', '@left'] : []), ...(el.data ? [] : ['@text', '@icons'])]
		const lsel = el.live ?? `[data-match="${el.name}"]`
		// `without` (or `except`): the words of these boxes inside are left out; they are compared on their own.
		el.without ??= el.except
		const d0 = await stylesOf(draw, el.draw, props, 0, el.without?.draw, el.hide?.draw)
		const l0 = await stylesOf(live, lsel, props, 0, el.without?.live, el.hide?.live)
		// `numbers` (with its reason): the box shows numbers from data; its digits are left out of
		// its words, which are compared with everything else (icons, height, styles).
		// Its drawn lines are data too, so each svg is compared by its shapes (their tags), and a
		// line's colours by its own element with `props` (fill, stroke).
		const mask = (x) =>
			x && el.numbers
				? {
						...x,
						'@text': x['@text'].replace(/\d[\d.,:]*/g, '#'),
						'@icons': x['@icons'].replace(/var\([^)]*\)/g, 'v').replace(/\([^)]*\)/g, ''),
					}
				: x
		const d = d0 && mask(normal(d0))
		const l = l0 && mask(normal(l0))
		if (!d && !l) {
			if (el.optional) say(`· ${tag} ${el.name}: in neither (${el.optional})`)
			else {
				found.failures++
				say(`✗ ${tag} ${el.name}: in neither page; the check names something that is not there`)
			}
			continue
		}
		if (!l && el.optional) {
			say(`· ${tag} ${el.name}: not compared (${el.optional})`)
			continue
		}
		if (!d || !l) {
			found.failures++
			say(`✗ ${tag} ${el.name}: ${!d ? 'not in the drawing' : 'not on the live page'}`)
			continue
		}
		if (!el.noOrder) seen.push({ name: el.name, d: d['@order'], l: l['@order'] })
		const diff = (d, l, label) => {
			for (const p of [...props, ...extra]) {
				if (d[p] === l[p] || !(p in d)) continue
				const why = state.deliberate?.[`${el.name} ${p}`] ?? pg.deliberate?.[`${el.name} ${p}`]
				if (why) continue
				found.failures++
				say(`✗ ${tag} ${label} ${p}: drawing ${JSON.stringify(d[p])} | live ${JSON.stringify(l[p])}`)
			}
		}
		diff(d, l, el.name)
		// `all`: every drawn match is compared, in turn, and there are as many on each page.
		if (el.all) {
			if (d['@count'] !== l['@count']) {
				found.failures++
				say(`✗ ${tag} ${el.name}: ${d['@count']} in the drawing, ${l['@count']} on the live page`)
			}
			for (let i = 1; i < Math.min(d['@count'], l['@count']); i++) {
				const di = await stylesOf(draw, el.draw, props, i, el.without?.draw, el.hide?.draw)
				const li = await stylesOf(live, lsel, props, i, el.without?.live, el.hide?.live)
				diff(mask(normal(di)), mask(normal(li)), `${el.name} #${i + 1}`)
			}
		}
	}
	// The order: the elements found in both come in the same order in each.
	const byDraw = [...seen].sort((a, b) => a.d - b.d).map((x) => x.name)
	const byLive = [...seen].sort((a, b) => a.l - b.l).map((x) => x.name)
	if (byDraw.join() !== byLive.join()) {
		found.failures++
		say(`✗ ${tag} order: drawing ${byDraw.join(', ')}\n                live    ${byLive.join(', ')}`)
	}
}

/** An error's first line and, for a Playwright wait, the selector it waited for. */
function whatFailed(err) {
	// biome-ignore lint/suspicious/noControlCharactersInRegex: Playwright colours its call log.
	const text = String(err?.message ?? err).replace(/\x1b\[[0-9;]*m/g, '')
	const first = text.split('\n')[0]
	const waited = text.match(/waiting for (.+)/)?.[1]
	return waited && !first.includes(waited) ? `${first} (waiting for ${waited})` : first
}

/**
 * What is still waiting when a page stalls (issue 1352): the requests the page has sent and not had
 * an answer to, how long each has waited, and the last one sent. Every page of a screen is tracked.
 */
function track(page, label) {
	const pending = new Map()
	const t = { label, pending, last: null }
	page.on('request', (r) => {
		pending.set(r, Date.now())
		t.last = `${r.method()} ${r.url()}`
	})
	for (const ev of ['requestfinished', 'requestfailed']) page.on(ev, (r) => pending.delete(r))
	return t
}

/** How long a server takes to answer a plain request now, or why it did not. */
async function probe(url) {
	const t0 = Date.now()
	try {
		const res = await fetch(url, { signal: AbortSignal.timeout(10_000) })
		await res.arrayBuffer()
		return `${url} answered ${res.status} in ${Date.now() - t0} ms`
	} catch (err) {
		return `${url} did not answer in ${Date.now() - t0} ms (${err?.name ?? err})`
	}
}

/** The reason a stalled screen is reported with: both servers' response times and what each page waited for. */
async function stallReport(trackers, pg) {
	const lines = [await probe(`${LIVE}/`), await probe(`${DRAW}/${drawingPage(pg)}`)]
	for (const t of trackers) {
		const waiting = [...t.pending].map(([r, at]) => `${Math.round((Date.now() - at) / 1000)} s ${r.url()}`)
		lines.push(
			`${t.label}: last request ${t.last ?? 'none'}; ${waiting.length ? `still waiting ${waiting.join(', ')}` : 'nothing pending'}`,
		)
	}
	return lines.map((l) => `    ${l}`).join('\n')
}

const isTimeout = (err) =>
	err?.name === 'TimeoutError' || /Timeout \d+ms exceeded|timed out/i.test(String(err?.message ?? err))
const SCREEN_LIMIT_MS = 150_000

/** Loads a page as far as its own markup: a request to another site that hangs (a font) is not waited for. */
async function open(page, url) {
	await page.goto(url, { waitUntil: 'domcontentloaded' })
	await Promise.race([page.evaluate(() => document.fonts.ready), new Promise((go) => setTimeout(go, 8000))])
}

/**
 * One screen, once. Returns the step it stopped at and the error, or null when it went through.
 * Differences found by the compare are counted in `found`, not thrown.
 */
async function runScreen(page, state, width, screen, trackers, found) {
	// What a page opens may be drawn again in a later drawing than the page (e2e/match/opened.mjs).
	const pg = state.drawing ? { ...page, drawing: state.drawing } : page
	const ctx = await browser.newContext({
		storageState: session,
		viewport: { width, height: 1000 },
		colorScheme: theme,
		locale: 'en-US',
		timezoneId: pg.timezone ?? 'America/New_York',
	})
	let step = 'start'
	let failed = null
	const body = (async () => {
		const live = await ctx.newPage()
		trackers.push(track(live, 'live page'))
		if (pg.now) await live.clock.setFixedTime(pg.now())
		if (pg.routes) await pg.routes(live)
		// A state may answer differently (Playwright tries the last route first).
		if (state.routes) await state.routes(live)
		step = 'open the live page'
		await open(live, `${LIVE}/${ws}${pg.live}`)
		await live.waitForTimeout(3000)
		step = 'prepareLive of the page'
		if (pg.prepareLive) await pg.prepareLive(live)
		step = 'prepareLive of the state'
		if (state.prepareLive) await state.prepareLive(live)
		const draw = await ctx.newPage()
		trackers.push(track(draw, 'drawing'))
		step = 'open the drawing'
		await open(draw, `${DRAW}/${drawingPage(pg)}${state.draw ?? pg.draw}`)
		await draw.waitForTimeout(1500)
		step = 'prepareDraw of the page'
		if (pg.prepareDraw) await pg.prepareDraw(draw)
		step = 'prepareDraw of the state'
		if (state.prepareDraw) await state.prepareDraw(draw)
		await live.waitForTimeout(400)
		await draw.waitForTimeout(400)
		step = 'compare'
		await compare(pg, state, width, draw, live, found)
		// Whole-page pictures: both pages scroll inside the frame, so the frame is let grow first.
		const shot = `${pg.name}${state.name ? `-${state.name}` : ''}-${width}`
		step = 'the pictures'
		await unroll(draw, ['body', '.frame', '.main', '.scroll'])
		await unroll(live, ['body', '#root', '#root > div', 'main', 'main > div'])
		await draw.screenshot({ path: `${OUT}${shot}-drawing.png`, fullPage: true })
		await live.screenshot({ path: `${OUT}${shot}-live.png`, fullPage: true })
	})()
	// A step that never answers (a route held open, a wait without its own limit) must not hold the
	// whole run until the job's time limit: a screen gets SCREEN_LIMIT_MS and is then given up.
	let timer
	const limit = new Promise((_, no) => {
		timer = setTimeout(
			() =>
				no(
					Object.assign(new Error(`the screen took over ${SCREEN_LIMIT_MS / 1000} s`), {
						name: 'TimeoutError',
					}),
				),
			SCREEN_LIMIT_MS,
		)
	})
	try {
		await Promise.race([body, limit])
	} catch (err) {
		failed = { step, err }
		body.catch(() => {})
		for (const [i, p] of ctx.pages().entries())
			await p
				.screenshot({
					path: `${OUT}${pg.name}${state.name ? `-${state.name}` : ''}-${width}-failed-${i ? 'drawing' : 'live'}.png`,
					timeout: 5000,
				})
				.catch(() => {})
	}
	clearTimeout(timer)
	// A route still waiting on an answer that never ends (a log stream passed on with
	// route.fetch) would hold the close for ever: those are let go first.
	await ctx.unrouteAll({ behavior: 'ignoreErrors' }).catch(() => {})
	for (const p of ctx.pages()) await p.unrouteAll({ behavior: 'ignoreErrors' }).catch(() => {})
	const stuck = new Promise((go) => setTimeout(go, 20_000, 'stuck'))
	if ((await Promise.race([ctx.close().catch(() => {}), stuck])) === 'stuck')
		found.lines.push(`· ${screen}: the page took over 20 s to close; left open`)
	return failed
}

// Warm-up: the dev server turns each page's modules into files on first request, and may reload a
// page once when it finds a library it had not seen. Opening every live page once, before anything
// is compared, makes that happen here and not in the middle of a screen.
{
	const warm = await browser.newContext({ storageState: session })
	const p = await warm.newPage()
	for (const url of new Set(
		PAGES.filter((x) => only.length === 0 || only.includes(x.name)).map((x) => x.live),
	)) {
		const t0 = Date.now()
		await open(p, `${LIVE}/${ws}${url}`).catch((err) =>
			console.log(`· warm-up of ${url}: ${whatFailed(err)}`),
		)
		await p.waitForTimeout(800)
		if (Date.now() - t0 > 10_000)
			console.log(`· warm-up of ${url} took ${Math.round((Date.now() - t0) / 1000)} s`)
	}
	await warm.close()
}

// Every screen to compare, in the order of PAGES.
const screens = []
for (const pg of PAGES.filter((p) => only.length === 0 || only.includes(p.name))) {
	const states = [{ name: '', elements: pg.elements, widths: widthsOf(pg) }, ...(pg.states ?? [])]
	// STATE=name compares only that state (while working on it); CI compares every one.
	const pick = process.env.STATE
	for (const state of states.filter((x) => pick === undefined || x.name === pick))
		for (const width of state.widths ?? widthsOf(pg)) screens.push({ pg, state, width })
}

/** Compares one screen, once more when it timed out while it was being prepared, and returns what it found. */
async function checkScreen({ pg, state, width }) {
	const screen = `${pg.name}${state.name ? ` [${state.name}]` : ''} @${width}`
	let found = { failures: 0, lines: [] }
	let trackers = []
	let failed = await runScreen(pg, state, width, screen, trackers, found)
	// A screen that timed out while it was being prepared is tried once more, with the reason
	// printed; one that differs from the drawing, or fails any other way, is not retried.
	if (failed && isTimeout(failed.err) && !['compare', 'the pictures'].includes(failed.step)) {
		const why = await stallReport(trackers, pg)
		found = { failures: 0, lines: [...found.lines] }
		found.lines.push(
			`· ${screen}: ${failed.step} timed out (${whatFailed(failed.err)}); trying once more. Why:\n${why}`,
		)
		trackers = []
		failed = await runScreen(pg, state, width, screen, trackers, found)
	}
	if (failed) {
		// A screen that cannot be prepared is one failure, named with its step and
		// what it waited for; the other screens are still compared.
		found.failures++
		found.lines.push(`✗ ${screen}: ${failed.step} failed: ${whatFailed(failed.err)}`)
		if (isTimeout(failed.err)) found.lines.push(await stallReport(trackers, pg))
	}
	return found
}

// Most of a screen's time is waiting for its two pages to settle, so SCREENS of them are compared at
// once, each in its own browser context. What a screen says is printed together, when it is done.
const together = Math.max(1, Number(process.env.SCREENS) || 1)
const queue = [...screens]
let failures = 0
await Promise.all(
	Array.from({ length: together }, async () => {
		for (let next = queue.shift(); next; next = queue.shift()) {
			const found = await checkScreen(next)
			failures += found.failures
			if (found.lines.length) console.log(found.lines.join('\n'))
		}
	}),
)
await browser.close()
console.log(failures ? `\n${failures} differences` : 'Every element matches the drawing.')
process.exit(failures ? 1 : 0)
