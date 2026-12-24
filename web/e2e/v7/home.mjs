// The Overview: Home for a workspace that has deployed, held to v10 since #2046 step 3
// (redesign/v10 overview.js VIEWS.home, views.js, performance.js, design.css, panels.css, with
// ?now=1; built in routes/home/HomePage.tsx, overview-panels.tsx, overview-performance.tsx).
// The dev seed's apps, servers, problems and activity are its own, not the drawing's sample,
// and it has no traffic: the Performance figures say so and draw no line.
import { opens } from './opened.mjs'

const SEED = "the dev seed's own apps, servers, problems and activity, not the drawing's sample"
const NO_TRAFFIC = 'the dev seed sends no traffic, so no line is drawn and its figures say so'
/** The page's sides and top are the shell's, shared by every page: those not rebuilt yet keep v7's, so they do not move here. */
const SIDES = "the page's sides and top are the shell's (v7's gutter), shared with the pages not rebuilt yet"
/** The drawing's Customize keeps a person's own order in the browser: #2091 lists it as not decided, so it is not built. */
const CUSTOMIZE =
	'no Customize beside New: #2091 lists it as not decided ("Pinned apps, saved log searches, Customize ... Decide")'
/** Columns that share the page's width: the same columns, a few pixels narrower on the shell's wider sides. */
const WIDTH = ['grid-template-columns']

export const home = {
	name: 'home',
	drawing: 'v10',
	draw: '#/',
	live: '',
	prepareLive: (p) => p.waitForSelector('[data-v7="queue"]', { timeout: 30000 }),
	states: [
		opens('side', 'pinned apps', {
			draw: '[aria-label="Manage pinned apps"]',
			live: '[aria-label="Manage pinned apps"]',
			words: 'the seed’s own apps and servers, not the drawing’s',
			widths: [1440],
			foot: false,
			deliberate: {
				'side-head position': 'the heading stays above what scrolls in both',
				'side-title row-gap': 'one line of words',
				'side-title column-gap': 'one line of words',
			},
		}),
		opens('menu', 'create', {
			draw: '.create8',
			live: '[data-v7="create"]',
			words: 'the seed’s own apps and servers, not the drawing’s',
		}),
	],
	elements: [
		{ name: 'title', draw: '.title8', place: true },
		{ name: 'live', draw: '.title8 .live8', optional: 'a phone shows no Live, in both' },
		{ name: 'create', draw: '.title8 .create8' },
		{ name: 'totals', data: SEED, draw: '.numbers81', skip: WIDTH },
		{ name: 'total', data: SEED, draw: '.numbers81 > a' },
		{ name: 'perf', data: SEED, draw: '.perf8' },
		{ name: 'perf-head', draw: '.perf8 > header' },
		{ name: 'metrics', data: NO_TRAFFIC, draw: '.metrics8', skip: WIDTH },
		{ name: 'metric-on', data: NO_TRAFFIC, draw: '.metrics8 button[aria-pressed=true]' },
		{ name: 'metric', data: NO_TRAFFIC, draw: '.metrics8 button[aria-pressed=false]' },
		{ name: 'graph', data: NO_TRAFFIC, draw: '.graph8', optional: NO_TRAFFIC },
		{ name: 'perf-foot', data: NO_TRAFFIC, draw: '.perf8 footer' },
		{ name: 'queue', data: SEED, draw: '.queue8' },
		{ name: 'queue-head', data: SEED, draw: '.queue8 > header' },
		{
			name: 'amount',
			data: SEED,
			draw: '.queue8 h2 .amount8',
			live: '[data-v7="queue"] [data-v7="amount"]',
			// Its one column is as wide as its count's digits.
			skip: WIDTH,
		},
		{ name: 'jump', draw: '.queue8 > header .jump8', live: '[data-v7="queue"] [data-v7="jump"]' },
		{ name: 'issues', data: SEED, draw: '.issues8' },
		{ name: 'advice', data: 'the dev seed has no suggestion: it links to the alerts', draw: '.advice8' },
		{ name: 'inventory', data: SEED, draw: '.inventory8' },
		{ name: 'inventory-head', data: SEED, draw: '.inventory8 > header' },
		{ name: 'row-labels', draw: '.inventory8 .row8.labels8', skip: WIDTH },
		{ name: 'row', data: SEED, draw: '.inventory8 .row8:not(.labels8)', skip: WIDTH },
		{ name: 'timeline', data: SEED, draw: '.timeline8' },
		{ name: 'moment', data: SEED, draw: '.timeline8 li' },
		{ name: 'fleet', data: SEED, draw: '.fleet8' },
		{ name: 'server', data: SEED, draw: '.fleet8 article' },
		{ name: 'load', data: SEED, draw: '.fleet8 .load8', skip: WIDTH },
	],
	deliberate: {
		'title @top': SIDES,
		'title @left': SIDES,
		'title @text': CUSTOMIZE,
		'title @icons': CUSTOMIZE,
		'create @text':
			'the refreshed v10 names it Create, as the bar does; this page is held to the older drawing',
		'create transition-duration':
			"the dashboard's shared colour fade (transition-colors, 0.15s) in place of the drawing's per-piece timings",
		'create transition-property':
			"the dashboard's shared colour fade (transition-colors, 0.15s) in place of the drawing's per-piece timings",
		'perf-head @text': 'no 30 day range: the overview answers 1h, 24h and 7d (#2108)',
		'perf-head height':
			'without the 30 day choice the range switch fits beside the heading on a phone, so the row is one line',
	},
}
