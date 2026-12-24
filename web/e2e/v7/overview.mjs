// An app's Overview, held to v10 since #2046 step 4a (redesign/v10 overview.js tabOverview, orbit.js,
// orbit-topology.js, orbit.css, design.css, navigation.css .warning82, with ?now=1; built in
// routes/apps/AppPage.tsx, app-architecture.tsx, orbit.tsx, part-inspector.tsx, overview-blocks.tsx,
// copies-fold.tsx and app-performance.tsx). Its v7 spec (version c, #1165) is retired with it.
// The dev seed's Telema is its own: its parts, alerts, figures and links are not the drawing's
// sample, and it has no traffic, so Performance draws no line and says so.
import { opens } from './opened.mjs'

const SEED = "the dev seed's own Telema (its parts, problems and figures), not the drawing's sample"
const NO_TRAFFIC = 'the dev seed sends no traffic, so no line is drawn and its figures say so'
/** Columns that share the page's width: the same columns, a few pixels apart on the shell's wider sides. */
const WIDTH = ['grid-template-columns']
/** The page's sides and top are the shell's, shared with the pages not rebuilt yet. */
const SIDES = "the page's sides and top are the shell's (v7's gutter), shared with the pages not rebuilt yet"

/** The drawing's copies menu stands inside the app's name and takes its letters from it; every menu here is one. */
const MENU = Object.fromEntries(
	['menu font-size', 'menu letter-spacing', 'menu line-height', 'menu item letter-spacing'].map((k) => [
		k,
		'every menu has the same letters',
	]),
)

/** The seed's Telema has one copy, and a switch needs two: its staging is added to the answer. */
const twoCopies = (p) =>
	p.route(/\/projects$/, async (r) => {
		const res = await r.fetch()
		const body = await res.json()
		const app = body.projects.find((x) => x.name === 'Telema')
		app.environments.push({ ...app.environments[0], id: 'staging', name: 'staging', production: false })
		await r.fulfill({ response: res, json: body })
	})

export const overview = {
	name: 'overview',
	drawing: 'v10',
	draw: '#/app/telema',
	live: '/apps/telema',
	prepareLive: (p) => p.waitForSelector('[data-v7="architecture"]', { timeout: 30000 }),
	states: [
		opens('menu', 'copies', {
			draw: '[aria-label^="Which copy"]',
			live: '[aria-label^="Which copy"]',
			words: SEED,
			routes: twoCopies,
			deliberate: MENU,
		}),
		opens('side', 'switch app', {
			draw: '[aria-label^="Switch app"]',
			live: '[aria-label^="Switch app"]',
			words: SEED,
			widths: [1440],
			foot: false,
		}),
		opens('menu', 'more', {
			draw: '[aria-label="More"]',
			live: '[aria-label="More"]',
			words: 'the seed’s own apps and servers, not the drawing’s',
		}),
	],
	elements: [
		{ name: 'app-head', data: SEED, draw: '.app-head', place: true },
		{ name: 'h1', data: SEED, draw: '.app-head .h1' },
		{ name: 'app-meta', data: SEED, draw: '.app-meta' },
		{
			name: 'warning',
			optional: 'shows only while the dev seed has a problem; its first checks may not have raised one yet',
			data: SEED,
			draw: '.warning82',
			// Its colour is its problem's: the seed's first is a site that is down (red), the drawing's a memory limit (amber).
			skip: ['background-color', 'color'],
		},
		{ name: 'pair', data: SEED, draw: '.dash8 > .pair8', skip: WIDTH },
		{ name: 'architecture', data: SEED, draw: '.architecture81' },
		{ name: 'architecture-head', data: SEED, draw: '.architecture81 > header' },
		{ name: 'orbit', data: SEED, draw: '.orbit82' },
		{ name: 'orbit-visitors', data: NO_TRAFFIC, draw: '.incoming82' },
		{
			name: 'orbit-part',
			data: SEED,
			draw: '.orbit82 .endpoint82',
			// The drawing's first part is its failing Worker, ringed red; the seed's first is not failing.
			skip: ['border-top-color', 'border-bottom-color', 'box-shadow'],
		},
		{ name: 'part', data: SEED, draw: '.part81' },
		{ name: 'part-head', data: SEED, draw: '.part81 > header' },
		// It sits at the panel's foot: how far down follows the seed's own Architecture beside it.
		{ name: 'part-foot', data: SEED, draw: '.part81 > footer', skip: ['margin-top'] },
		{ name: 'quick', data: SEED, draw: '.quick81' },
		{ name: 'copies', data: SEED, draw: '.fold81' },
		{ name: 'perf', data: NO_TRAFFIC, draw: '.perf8' },
		{ name: 'perf-head', draw: '.perf8 > header' },
		{ name: 'timeline', data: SEED, draw: '.timeline8' },
		{ name: 'timeline-head', data: SEED, draw: '.timeline8 > header' },
	],
	deliberate: {
		'app-head @top': SIDES,
		'app-head @left': SIDES,
		'warning grid-template-columns': SIDES,
		'architecture min-height':
			"a panel in the pair's grid: its own min-height is the grid's (0), the drawing's flex column's is auto; both fill the row",
		'architecture-head padding-left':
			"the dashboard's one panel heading (components/panel.tsx: 16px sides on a phone); the drawing tightens Architecture's alone to 13px",
		'architecture-head padding-right':
			"the dashboard's one panel heading (components/panel.tsx: 16px sides on a phone); the drawing tightens Architecture's alone to 13px",
		'architecture-head row-gap':
			"the dashboard's one panel heading (components/panel.tsx), shared by every panel",
		'architecture-head column-gap':
			"the dashboard's one panel heading (components/panel.tsx), shared by every panel",
		'orbit-visitors max-width':
			"Visitors never wraps: with no traffic said beside it, the seed's is short enough for any width",
		'perf-head height':
			"the dashboard's one panel heading (components/panel.tsx), 57px on a phone, where the drawing's wraps its range to 62px",
	},
}
