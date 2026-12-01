// The frame every V7 page sits in (redesign/v7 app.css: .side, the V7 sidebar
// .s7*, .top, .page) and an app's header and tabs (.app-head, .tabs), compared
// on an app's Deployments tab (merged in #1165; corrected here).
/** Heights and widths that follow the text in a box, not the design. */
const FLOW = ['height']

/** An app's tile takes its hue from its name in the dashboard; the drawing's sample apps carry a hue of their own. */
const HUE = 'The hue follows the app (from its name); the drawing\'s sample app has its own.'

export const frame = {
	name: 'frame',
	draw: '#/app/telema/deployments',
	live: '/apps/telema/deployments',
	elements: [
		{ name: 'side', draw: '.side', skip: FLOW },
		{ name: 's7ws', draw: '.s7ws' },
		{ name: 'logo', draw: '.s7ws .logo' },
		{ name: 'ws-name', draw: '.s7ws b' },
		{ name: 'ws-sub', draw: '.s7ws span span' },
		{ name: 's7top', draw: '.s7top' },
		{ name: 'find', draw: '.s7top .find' },
		{ name: 'kbd', draw: '.s7top .kbd' },
		{ name: 's7nav', draw: '.s7nav', skip: FLOW },
		{ name: 'nav-a', draw: '.s7nav > a:not(.on)' },
		{ name: 'count-brand', draw: '.s7nav .count.brand', skip: ['grid-template-columns'] },
		{ name: 's7h', draw: '.s7nav .s7h' },
		{ name: 's7i', draw: '.s7nav a.s7i:not(.on)' },
		{ name: 's7i-on', draw: '.s7nav a.s7i.on' },
		{ name: 'tile-xs', draw: '.s7i .mono-tile.xs' },
		{ name: 'count-err', draw: '.s7nav > a .count.bad', skip: ['grid-template-columns', 'margin-left'] },
		// A count is as wide as its number: the seed's numbers are not the drawing's.
		{ name: 'count-row', draw: '.s7i .count.bad', skip: ['grid-template-columns'] },
		{ name: 's7m', draw: '.s7i .s7m:not(.live)', optional: 'every app on the dev seed needs you, so none shows its state dot' },
		{ name: 's7more', draw: '.s7more' },
		{ name: 's7foot', draw: '.s7foot', skip: FLOW },
		{ name: 'top', draw: '.top' },
		{ name: 'crumbs', draw: '.crumbs' },
		{ name: 'livepill', draw: '.livepill' },
		{ name: 'page', draw: '.page', skip: FLOW },
		{ name: 'app-head', draw: '.app-head', skip: FLOW, place: true },
		{ name: 'app-id', draw: '.app-id', skip: FLOW },
		{ name: 'tile-lg', draw: '.app-id .mono-tile.lg' },
		{ name: 'h1', draw: '.app-id .h1' },
		{ name: 'app-meta', draw: '.app-meta', skip: FLOW },
		{ name: 'btn-ai', draw: '.app-head .btn.ghost.ai' },
		{ name: 'btn', draw: '.app-head .row-flex > .btn:not(.ghost)' },
		{ name: 'btn-icon', draw: '.app-head .btn.icon' },
		{ name: 'tabs', draw: '.tabs', place: true },
		{ name: 'tab', draw: '.tabs a:not(.on)' },
		{ name: 'tab-on', draw: '.tabs a.on' },
	],
	deliberate: {
		'tile-lg background-color': HUE,
		'tile-lg color': HUE,
		'tile-xs background-color': HUE,
		'tile-xs color': HUE,
	},
}
