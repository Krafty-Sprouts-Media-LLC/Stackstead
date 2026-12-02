// The V7 match check (owner, 2026-12-01: "the live page must be the drawing,
// exactly"). For each page listed in ./v7/, it opens the drawing
// (redesign/v7/index.html, served statically) and the live page on the dev
// seed, at 1536 and 1920 wide, and compares the computed styles of the page's
// key elements property by property. An element of the drawing is found by
// its CSS selector; its live twin carries the same name in `data-v7`. Any
// difference not listed as deliberate (with its reason) fails the check.
// It also saves side-by-side screenshots in e2e/out/ for the pull request.
//
// Run: DRAW=http://localhost:5320 LIVE=http://localhost:5173 node e2e/v7-match.mjs [page...]
import { mkdirSync } from 'node:fs'
import { chromium } from 'playwright-core'
import { PAGES } from './v7/pages.mjs'

const DRAW = process.env.DRAW ?? 'http://localhost:5320'
const LIVE = process.env.LIVE ?? 'http://localhost:5173'
const WIDTHS = [1536, 1920]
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
let failures = 0
const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : {})
// Signs in once and shares the session: the dev sign-in refuses many quick sign-ins in a row.
const first = await browser.newContext()
const ws = await signIn(await first.newPage()).catch((err) => {
	console.log(`✗ signing in to ${LIVE} failed: ${whatFailed(err)}`)
	process.exit(1)
})
const session = await first.storageState()
await first.close()
/** Compares one state of a page: every element, its words, icons and order. */
async function compare(pg, state, width, draw, live) {
	const tag = `${pg.name}${state.name ? ` [${state.name}]` : ''} @${width}`
	const seen = []
	for (const el of state.elements) {
		// `data` (with its reason): the box holds the dev seed's own data, not the drawing's sample,
		// so its words, icons and height follow that data; everything else is still compared.
		const props = [...PROPS, ...(el.props ?? [])].filter(
			(p) => !(el.skip ?? []).includes(p) && !(el.data && p === 'height'),
		)
		const extra = [...(el.place ? ['@top', '@left'] : []), ...(el.data ? [] : ['@text', '@icons'])]
		const lsel = el.live ?? `[data-v7="${el.name}"]`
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
			if (el.optional) console.log(`· ${tag} ${el.name}: in neither (${el.optional})`)
			else {
				failures++
				console.log(`✗ ${tag} ${el.name}: in neither page; the check names something that is not there`)
			}
			continue
		}
		if (!l && el.optional) {
			console.log(`· ${tag} ${el.name}: not compared (${el.optional})`)
			continue
		}
		if (!d || !l) {
			failures++
			console.log(`✗ ${tag} ${el.name}: ${!d ? 'not in the drawing' : 'not on the live page'}`)
			continue
		}
		if (!el.noOrder) seen.push({ name: el.name, d: d['@order'], l: l['@order'] })
		const diff = (d, l, label) => {
			for (const p of [...props, ...extra]) {
				if (d[p] === l[p] || !(p in d)) continue
				const why = pg.deliberate?.[`${el.name} ${p}`]
				if (why) continue
				failures++
				console.log(`✗ ${tag} ${label} ${p}: drawing ${JSON.stringify(d[p])} | live ${JSON.stringify(l[p])}`)
			}
		}
		diff(d, l, el.name)
		// `all`: every drawn match is compared, in turn, and there are as many on each page.
		if (el.all) {
			if (d['@count'] !== l['@count']) {
				failures++
				console.log(`✗ ${tag} ${el.name}: ${d['@count']} in the drawing, ${l['@count']} on the live page`)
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
		failures++
		console.log(`✗ ${tag} order: drawing ${byDraw.join(', ')}\n                live    ${byLive.join(', ')}`)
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

for (const pg of PAGES.filter((p) => only.length === 0 || only.includes(p.name))) {
	const states = [{ name: '', elements: pg.elements, widths: WIDTHS }, ...(pg.states ?? [])]
	// STATE=name compares only that state (while working on it); CI compares every one.
	const pick = process.env.STATE
	for (const state of states.filter((x) => pick === undefined || x.name === pick)) {
		for (const width of state.widths ?? WIDTHS) {
			const ctx = await browser.newContext({
				storageState: session,
				viewport: { width, height: 1000 },
				colorScheme: theme,
				locale: 'en-US',
				timezoneId: pg.timezone ?? 'America/New_York',
			})
			const screen = `${pg.name}${state.name ? ` [${state.name}]` : ''} @${width}`
			let step = 'start'
			try {
				const live = await ctx.newPage()
				if (pg.now) await live.clock.setFixedTime(pg.now())
				if (pg.routes) await pg.routes(live)
				// A state may answer differently (Playwright tries the last route first).
				if (state.routes) await state.routes(live)
				step = 'open the live page'
				await live.goto(`${LIVE}/${ws}${pg.live}`)
				await live.waitForTimeout(3000)
				step = 'prepareLive of the page'
				if (pg.prepareLive) await pg.prepareLive(live)
				step = 'prepareLive of the state'
				if (state.prepareLive) await state.prepareLive(live)
				const draw = await ctx.newPage()
				step = 'open the drawing'
				await draw.goto(`${DRAW}/v7/index.html${pg.draw}`)
				await draw.waitForTimeout(1500)
				step = 'prepareDraw of the page'
				if (pg.prepareDraw) await pg.prepareDraw(draw)
				step = 'prepareDraw of the state'
				if (state.prepareDraw) await state.prepareDraw(draw)
				await live.waitForTimeout(400)
				await draw.waitForTimeout(400)
				step = 'compare'
				await compare(pg, state, width, draw, live)
				// Whole-page pictures: both pages scroll inside the frame, so the frame is let grow first.
				const shot = `${pg.name}${state.name ? `-${state.name}` : ''}-${width}`
				step = 'the pictures'
				await unroll(draw, ['body', '.frame', '.main', '.scroll'])
				await unroll(live, ['body', '#root', '#root > div', 'main', 'main > div'])
				await draw.screenshot({ path: `${OUT}${shot}-drawing.png`, fullPage: true })
				await live.screenshot({ path: `${OUT}${shot}-live.png`, fullPage: true })
			} catch (err) {
				// A screen that cannot be prepared is one failure, named with its step and
				// what it waited for; the other screens are still compared.
				failures++
				console.log(`✗ ${screen}: ${step} failed: ${whatFailed(err)}`)
				for (const [i, p] of ctx.pages().entries())
					await p
						.screenshot({
							path: `${OUT}${pg.name}${state.name ? `-${state.name}` : ''}-${width}-failed-${i ? 'drawing' : 'live'}.png`,
						})
						.catch(() => {})
			}
			// A route still waiting on an answer that never ends (a log stream passed on with
			// route.fetch) would hold the close for ever: those are let go first.
			await ctx.unrouteAll({ behavior: 'ignoreErrors' })
			for (const p of ctx.pages()) await p.unrouteAll({ behavior: 'ignoreErrors' })
			const stuck = new Promise((go) => setTimeout(go, 20_000, 'stuck'))
			if ((await Promise.race([ctx.close(), stuck])) === 'stuck')
				console.log(`· ${pg.name} ${state.name} @${width}: the page took over 20 s to close; left open`)
		}
	}
}
await browser.close()
console.log(failures ? `\n${failures} differences` : 'Every element matches the drawing.')
process.exit(failures ? 1 : 0)
