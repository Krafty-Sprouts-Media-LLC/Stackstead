// The frame every page sits in, held to the refreshed v10 (redesign/v10-refresh navigation.js, drawers.js,
// drawers.css, workspace.js top8; #2046): the workspace menu folded to its strip, the
// app's own column and the top bar, compared on an app's Deployments tab. The page inside the
// frame (the app's header and tabs) is still v7's until step 4, and is compared there.

const SEED = "the dev seed's own apps, counts and person, not the drawing's sample"
/** How a hover fades in: the dashboard's one colour transition (0.15s), not the drawing's per-piece timings. */
const FADE =
	"the dashboard's shared colour fade (transition-colors, 0.15s) in place of the drawing's per-piece timings"
const PHONE_WORDS = 'on a phone the button shows its icon alone, and keeps its words for the screen reader'

export const frame = {
	name: 'frame',
	drawing: 'v10-refresh',
	draw: '#/app/telema/deployments',
	live: '/apps/telema/deployments',
	// The column lists the page's own sections once the page has handed them over. The pointer
	// rests on the page, not on the folded menu, which would open over the page (in both).
	prepareLive: async (page) => {
		await page.locator('[data-match="item-on"]').waitFor({ state: 'attached', timeout: 15_000 })
		await page.mouse.move(page.viewportSize().width - 20, 600)
		await page.waitForTimeout(500)
	},
	prepareDraw: async (page) => {
		await page.mouse.move(page.viewportSize().width - 20, 600)
		await page.waitForTimeout(800)
	},
	elements: [
		// The workspace menu, folded to its strip beside the app's column.
		{ name: 'side', data: SEED, draw: '.global82' },
		{ name: 'brand', draw: '.global82 .brand8' },
		{ name: 'add', draw: '.global82 .add82' },
		{ name: 'rail', data: SEED, draw: '.global82 nav.rail8' },
		{ name: 'nav-a', draw: '.global82 .rail8 > a:not([aria-current]):not(.pin8)' },
		{ name: 'nav-on', draw: '.global82 .rail8 > a[aria-current="page"]' },
		{ name: 'pins-h', draw: '.global82 .rail8 h3' },
		{ name: 'pin', data: SEED, draw: '.global82 .pin8:not([aria-current])' },
		{ name: 'foot', data: SEED, draw: '.global82 .foot8' },
		{ name: 'person', data: SEED, draw: '.global82 .person8' },
		// The app's own column.
		{ name: 'local', data: SEED, draw: '.local82' },
		{ name: 'back', draw: '.local82 .back82' },
		{ name: 'switch', data: SEED, draw: '.local82 .switch82' },
		{ name: 'item', draw: '.local82 .item82:not([aria-current]):not(.part82)' },
		{ name: 'item-on', data: SEED, draw: '.local82 .item82[aria-current="page"]' },
		{ name: 'local-h', data: 'it says "Change it" since #2463 (redesign/app-settings)', draw: '.local82 h3' },
		{ name: 'host', data: SEED, draw: '.local82 .host82' },
		// The top bar.
		{ name: 'top', data: SEED, draw: '.top' },
		{ name: 'tool', draw: '.top > .tool8:first-child' },
		{ name: 'org', data: SEED, draw: '.top .org8' },
		{ name: 'crumbs', data: SEED, draw: '.top .trail8', optional: 'a phone has no trail, in both' },
		{ name: 'search', draw: '.top .search8' },
		{ name: 'kbd', draw: '.top .search8 kbd', optional: 'a phone shows no key hint, in both' },
		{ name: 'ask', draw: '.top .ask8' },
	],
	deliberate: {
		'add color': 'white, as every lit row of the menu',
		'nav-on background-color':
			'a dark run keeps the deeper violet: white words on the light one are hard to read',
		'pins-h padding-right': 'the + lines up with the marks under it',
		'top row-gap': 'one pixel closer, so a longer workspace name fits a phone',
		'top column-gap': 'one pixel closer, so a longer workspace name fits a phone',
		'pins-h @icons':
			'a + opens the list to pin from, as v8 drew it: a pin beside the words did not read as a button (#2141)',
		...Object.fromEntries(
			[
				'side',
				'add',
				'nav-a',
				'nav-on',
				'pin',
				'back',
				'switch',
				'item',
				'item-on',
				'host',
				'tool',
				'org',
				'search',
				'ask',
			]
				.flatMap((n) => [`${n} transition-duration`, `${n} transition-property`])
				.map((k) => [k, FADE]),
		),
		'brand @icons':
			"Stackstead's mark has the same three shapes; their colours are tokens (fill-logo-1 to 3), not colours written in the markup",
		'person min-height': 'the menu that opens from it (a button, where the drawing has a link) sets its own',
		'kbd margin-left':
			'the hint stands at the box’s right end in both; the space before it follows the width of the words',
		'search @text': PHONE_WORDS,
		'ask @text': PHONE_WORDS,
	},
}
