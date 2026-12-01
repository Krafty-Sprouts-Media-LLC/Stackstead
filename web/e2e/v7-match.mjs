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
 * Values that are the same thing written two ways. The font: the drawing names
 * Geist (from Google Fonts), the dashboard bundles the same face as "Geist
 * Variable", so only the first family is compared, without " Variable". A
 * border's colour counts only where the border is drawn. Tailwind writes a
 * shadow with empty layers around the real one; the empty ones are dropped.
 */
function normal(styles) {
	const out = { ...styles }
	if ('font-family' in out)
		out['font-family'] = out['font-family'].split(',')[0].replaceAll('"', '').replace(/ Variable$/, '').trim()
	// In a left-to-right page, start is left.
	if (out['text-align'] === 'left') out['text-align'] = 'start'
	// An item's automatic least height is nothing unless it is a flex or grid item with content
	// wider than it; the drawing's blocks report 0px where the dashboard's flex items report auto.
	if (out['min-height'] === 'auto') out['min-height'] = '0px'
	// One duration given for every property is the same as that duration once.
	if ('transition-duration' in out) out['transition-duration'] = [...new Set(out['transition-duration'].split(', '))].join(', ')
	// In a grid, flex-start is start (Chrome writes it "flow-start").
	for (const k of ['align-items', 'justify-content'])
		if (out[k] === 'flex-start' || out[k] === 'flow-start') out[k] = 'start'
	// Where a box sits only matters when it is placed (sticky or absolute).
	if (!['sticky', 'absolute', 'fixed'].includes(out.position)) delete out.top
	for (const side of ['top', 'bottom'])
		if (out[`border-${side}-width`] === '0px') delete out[`border-${side}-color`]
	if ('box-shadow' in out) {
		const layers = out['box-shadow'].split(/,(?![^(]*\))/).map((l) => l.trim())
		const real = layers.filter((l) => !/^rgba\(0, 0, 0, 0\) 0px 0px 0px 0px$/.test(l))
		out['box-shadow'] = real.length ? real.join(', ') : 'none'
	}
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

/** The computed styles of the first element a selector finds, or null. */
async function stylesOf(page, selector, props) {
	return page.evaluate(
		([sel, ps]) => {
			// The first match that is drawn: the drawing keeps hidden twins (a detail under its row and beside the list).
			const el = [...document.querySelectorAll(sel)].find((x) => x.getClientRects().length > 0)
			if (!el) return null
			const cs = getComputedStyle(el)
			const r = el.getBoundingClientRect()
			return {
				...Object.fromEntries(ps.map((p) => [p, cs.getPropertyValue(p)])),
				// Where it sits on the screen, for the elements that place a page (place: true).
				'@top': `${Math.round(r.top)}px`,
				'@left': `${Math.round(r.left)}px`,
			}
		},
		[selector, props],
	)
}

const theme = process.env.THEME ?? 'light'
const only = process.argv.slice(2)
const browser = await chromium.launch(process.env.CHROME ? { executablePath: process.env.CHROME } : {})
let failures = 0
for (const pg of PAGES.filter((p) => only.length === 0 || only.includes(p.name))) {
	for (const width of WIDTHS) {
		const ctx = await browser.newContext({ viewport: { width, height: 1000 }, colorScheme: theme })
		const live = await ctx.newPage()
		const ws = await signIn(live)
		await live.goto(`${LIVE}/${ws}${pg.live}`)
		await live.waitForTimeout(3000)
		if (pg.prepareLive) await pg.prepareLive(live)
		const draw = await ctx.newPage()
		await draw.goto(`${DRAW}/v7/index.html${pg.draw}`)
		await draw.waitForTimeout(1500)
		if (pg.prepareDraw) await pg.prepareDraw(draw)
		for (const el of pg.elements) {
			const props = PROPS.filter((p) => !(el.skip ?? []).includes(p))
			const placed = el.place ? ['@top', '@left'] : []
			const d0 = await stylesOf(draw, el.draw, props)
			const l0 = await stylesOf(live, el.live ?? `[data-v7="${el.name}"]`, props)
			const d = d0 && normal(d0)
			const l = l0 && normal(l0)
			if (!d && !l) continue
			if (!l && el.optional) {
				console.log(`· ${pg.name} @${width} ${el.name}: not compared (${el.optional})`)
				continue
			}
			if (!d || !l) {
				failures++
				console.log(`✗ ${pg.name} @${width} ${el.name}: ${!d ? 'not in the drawing' : 'not on the live page'}`)
				continue
			}
			for (const p of [...props, ...placed]) {
				if (d[p] === l[p] || !(p in d)) continue
				const why = pg.deliberate?.[`${el.name} ${p}`]
				if (why) continue
				failures++
				console.log(`✗ ${pg.name} @${width} ${el.name} ${p}: drawing ${d[p]} | live ${l[p]}`)
			}
		}
		// Whole-page pictures: both pages scroll inside the frame, so the frame is let grow first.
		await unroll(draw, ['body', '.frame', '.main', '.scroll'])
		await unroll(live, ['body', '#root', '#root > div', 'main', 'main > div'])
		await draw.screenshot({ path: `${OUT}${pg.name}-${width}-drawing.png`, fullPage: true })
		await live.screenshot({ path: `${OUT}${pg.name}-${width}-live.png`, fullPage: true })
		await ctx.close()
	}
}
await browser.close()
console.log(failures ? `\n${failures} differences` : 'Every element matches the drawing.')
process.exit(failures ? 1 : 0)
