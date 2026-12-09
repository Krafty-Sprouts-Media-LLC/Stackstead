// The frame every V7 page sits in (redesign/v7 app.css: .side, the V7 sidebar
// .s7*, .top, .page) and an app's header and tabs (.app-head, .tabs), compared
// on an app's Deployments tab (merged in #1165; corrected here).
/** An app's tile takes its hue from its name in the dashboard; the drawing's sample apps carry a hue of their own. */
const HUE = "The hue follows the app (from its name); the drawing's sample app has its own."

// When the open app sits behind "All N apps" the check opens the list (prepareLive), so the rows
// after the first come in another place and the button reads "Fewer"; the order is left to the other elements.
const OPENED = true
const OPENED_WHY =
	'the open app was behind "All N apps" on this seed, so the check opened the list: the button then reads Fewer'

const SEED = "the dev seed's own apps, servers, counts and person, not the drawing's sample"

export const frame = {
	name: 'frame',
	draw: '#/app/telema/deployments',
	live: '/apps/telema/deployments',
	// The sidebar lists only its first few apps (side-lists.tsx APPS_SHOWN, those needing you first),
	// so on a seed where several apps need you the open one can sit behind "All N apps": open the
	// full list when the open app's row is not there, then wait for it. The sidebar also marks the
	// open app (s7i-on) only once its name and id are known, a moment after the page is up.
	prepareLive: async (page) => {
		const on = page.locator('[data-v7="s7i-on"]')
		// Give the row a moment to appear on its own: the open app's name may still be loading.
		const there = await on.waitFor({ timeout: 8_000 }).then(
			() => true,
			() => false,
		)
		if (!there) {
			await page.locator('[data-v7="s7more"]').click({ timeout: 15_000 })
			await on.waitFor({ timeout: 15_000 })
		}
	},
	elements: [
		{ name: 'side', data: SEED, draw: '.side' },
		{ name: 's7ws', draw: '.s7ws' },
		{ name: 'logo', draw: '.s7ws .logo' },
		{ name: 'ws-name', draw: '.s7ws b' },
		{ name: 'ws-sub', draw: '.s7ws span span' },
		{ name: 's7top', draw: '.s7top' },
		{ name: 'find', draw: '.s7top .find' },
		{ name: 'kbd', draw: '.s7top .kbd' },
		{ name: 's7nav', data: SEED, draw: '.s7nav' },
		{ name: 'nav-a', draw: '.s7nav > a:not(.on)' },
		{
			name: 'count-brand',
			draw: '.s7nav .count.brand',
			optional: 'shows only while a deploy runs; the dev seed has none running',
			skip: ['grid-template-columns'],
		},
		{ name: 's7h', draw: '.s7nav .s7h' },
		{ name: 's7i', data: SEED, draw: '.s7nav a.s7i:not(.on)' },
		{ name: 's7i-on', data: SEED, draw: '.s7nav a.s7i.on', noOrder: OPENED },
		{ name: 'tile-xs', data: SEED, draw: '.s7i .mono-tile.xs' },
		{
			name: 'count-err',
			data: SEED,
			draw: '.s7nav > a .count.bad',
			optional:
				"the dev seed's open alerts are backup problems, which show amber since #1637, so no red count shows",
			skip: ['grid-template-columns', 'margin-left'],
		},
		// A count is as wide as its number: the seed's numbers are not the drawing's.
		{ name: 'count-row', data: SEED, draw: '.s7i .count.bad', skip: ['grid-template-columns'] },
		{
			name: 's7m',
			draw: '.s7i .s7m:not(.live)',
			optional: 'every app on the dev seed needs you, so none shows its state dot',
		},
		{ name: 's7more', draw: '.s7more', noOrder: OPENED },
		{ name: 's7foot', data: SEED, draw: '.s7foot' },
		{ name: 'top', data: SEED, draw: '.top' },
		{ name: 'crumbs', draw: '.crumbs' },
		{
			name: 'livepill',
			draw: '.livepill',
			optional: 'shows only while a deploy runs; the dev seed has none running',
		},
		{ name: 'page', data: SEED, draw: '.page' },
		{ name: 'app-head', data: SEED, draw: '.app-head', place: true },
		{ name: 'app-id', data: SEED, draw: '.app-id' },
		{ name: 'tile-lg', data: SEED, draw: '.app-id .mono-tile.lg' },
		{ name: 'h1', data: SEED, draw: '.app-id .h1' },
		{ name: 'app-meta', data: SEED, draw: '.app-meta' },
		{ name: 'btn-ai', draw: '.app-head .btn.ghost.ai' },
		{ name: 'btn', draw: '.app-head .row-flex > .btn:not(.ghost)' },
		{ name: 'btn-icon', draw: '.app-head .btn.icon' },
		{ name: 'tabs', draw: '.tabs', place: true },
		{ name: 'tab', draw: '.tabs a:not(.on)' },
		{ name: 'tab-on', draw: '.tabs a.on' },
	],
	deliberate: {
		's7more @text': OPENED_WHY,
		'tile-lg background-color': HUE,
		'tile-lg color': HUE,
		'tile-xs background-color': HUE,
		'tile-xs color': HUE,
	},
}
