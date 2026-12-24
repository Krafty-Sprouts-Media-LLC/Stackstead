// What a page opens: its menus, side panels and dialogs, compared as the page itself is (#2178). The
// check used to look at pages at rest, so a menu could be wrong for weeks. Each entry is a state of
// its page: the same button is pressed in the drawing and on the live page, and what opens is
// compared piece by piece. All three kinds are drawn once, so each has one list of pieces here.

/** Where each kind stands, in the refreshed v10 and on the live page. */
const BOX = {
	menu: { draw: '.menu', live: '[data-slot="dropdown-menu-content"]' },
	side: {
		draw: 'dialog[open]:is(#inspect8, #work10, #icon82, .detail10)',
		live: '[data-slot="sheet-content"]',
	},
	dialog: { draw: '.dlg', live: '[data-match="dlg"]' },
}

const PLACED = {
	/** Where the box sits is the button's place and the page's, compared on the page. */
	place: ['top', 'max-width', 'position', 'transition-duration', 'transition-property'],
}

const PIECES = {
	menu: (words) => [
		{ name: 'menu', ...BOX.menu, data: words, skip: [...PLACED.place, 'min-height'] },
		{
			name: 'menu item',
			draw: `${BOX.menu.draw} button`,
			live: `${BOX.menu.live} [role="menuitem"]`,
			data: words,
		},
	],
	side: (words, { foot = true } = {}) => [
		{ name: 'side', ...BOX.side, data: words, skip: PLACED.place },
		{
			name: 'side-head',
			draw: `${BOX.side.draw} :is(.slideHead10, #work10 > header)`,
			live: '[data-match="slide-head"]',
			data: words,
		},
		{
			name: 'side-title',
			draw: `${BOX.side.draw} :is(.slideHead10, #work10 > header) h2`,
			live: '[data-slot="sheet-title"]',
		},
		{
			name: 'side-body',
			draw: `${BOX.side.draw} :is(.slideBody10, .workBody10)`,
			live: '[data-match="slide-body"]',
			data: words,
		},
		...(foot
			? [
					{
						name: 'side-foot',
						draw: `${BOX.side.draw} .workFoot10`,
						live: '[data-match="slide-foot"]',
						data: words,
					},
				]
			: []),
	],
	dialog: (words) => [
		{ name: 'dlg', ...BOX.dialog, data: words, skip: PLACED.place },
		{ name: 'dlg-icon', draw: `${BOX.dialog.draw} .decision82` },
		{ name: 'dlg-h', draw: `${BOX.dialog.draw} h2`, data: words },
		{ name: 'dlg-p', draw: `${BOX.dialog.draw} p`, data: words },
		{ name: 'dlg-acts', draw: `${BOX.dialog.draw} .acts`, data: words },
	],
}

/** The same thing written two ways, in the pieces every panel shares. */
const SAME = {
	side: {
		'side row-gap': 'its three pieces touch in both',
		'side column-gap': 'its three pieces touch in both',
		'side-head position': 'the heading stays above what scrolls in both',
		'side-head top': 'the heading stays above what scrolls in both',
		'side-title row-gap': 'one line of words',
		'side-title column-gap': 'one line of words',
		'side-head justify-content': 'its closing button is pushed right in both',
		'side-title margin-top': 'the space stands on the title’s box',
		'side-body display': 'what a panel holds keeps its own space',
		'side-body row-gap': 'what a panel holds keeps its own space',
		'side-body column-gap': 'what a panel holds keeps its own space',
		'side-body min-height': 'it scrolls inside the panel in both',
		'side-foot justify-content': 'the last button is pushed right where there are two',
	},
	menu: {
		'menu box-shadow': 'the same two layers, written in the other order',
		'menu overflow-x': 'a menu longer than the screen scrolls',
		'menu overflow-y': 'a menu longer than the screen scrolls',
		'menu item position': 'nothing in it is placed',
	},
	dialog: {
		'dialog row-gap': 'a block in both',
	},
}

/** Presses `button` (a selector, or steps of them) and waits for what it opens. */
const press = (steps, box) => async (p) => {
	const all = [steps].flat()
	for (const [i, s] of all.entries()) {
		const button = p.locator(s).filter({ visible: true }).first()
		// The drawing redraws some buttons as its clock ticks, so one may never hold still for a mouse.
		await button
			.click({ timeout: 6000 })
			.catch(() => button.evaluate((el) => el.click(), null, { timeout: 6000 }))
		if (i < all.length - 1) await p.waitForTimeout(300)
	}
	await p.locator(box).filter({ visible: true }).last().waitFor({ timeout: 10_000 })
	// Past its slide or fade.
	await p.waitForTimeout(500)
}

/**
 * A state of a page: what one of its buttons opens. `words` says why the words inside are not
 * compared (the seed's own apps, say); leave it out and they are.
 */
export const opens = (
	kind,
	name,
	{ draw, live, at, routes, words, widths = [1440, 390], more = [], deliberate = {}, ...pieces },
) => ({
	name,
	drawing: 'v10-refresh',
	...(at ? { draw: at } : {}),
	...(routes ? { routes } : {}),
	widths,
	prepareDraw: press(draw, BOX[kind].draw),
	prepareLive: press(live, BOX[kind].live),
	elements: [...PIECES[kind](words, pieces), ...more],
	deliberate: { ...SAME[kind], ...deliberate },
})
